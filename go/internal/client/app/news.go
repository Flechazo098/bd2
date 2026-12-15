package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// DefaultNewsURL is the bd2-news-monitor feed published next to the
// download site. BD2_NEWS_URL overrides it for local testing.
const DefaultNewsURL = "https://bd2.flechazo.xin/api/news?limit=20"

const (
	newsCacheTTL   = 5 * time.Minute
	newsTimeout    = 8 * time.Second
	newsMaxBody    = 512 * 1024
	newsMaxItems   = 50
	officialSite   = "www.browndust2.com"
	newsTitleLimit = 200
)

// NewsItem is one official news headline for the launcher list.
type NewsItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	PublishedAt string `json:"published_at"`
	URL         string `json:"url"`
}

// NewsFeed is what the page receives. Stale reports that Items came from an
// earlier successful fetch because the latest one failed.
type NewsFeed struct {
	OK        bool       `json:"ok"`
	Stale     bool       `json:"stale,omitempty"`
	Locale    string     `json:"locale,omitempty"`
	UpdatedAt string     `json:"updated_at,omitempty"`
	Items     []NewsItem `json:"items"`
}

type newsCache struct {
	mu      sync.Mutex
	entries map[string]*newsEntry
}

type newsEntry struct {
	mu      sync.Mutex
	feed    NewsFeed
	fetched time.Time
}

func newsURL(configured string) string {
	if configured != "" {
		return configured
	}
	if value := strings.TrimSpace(os.Getenv("BD2_NEWS_URL")); value != "" {
		return value
	}
	return DefaultNewsURL
}

func (c *newsCache) entry(locale string) *newsEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]*newsEntry)
	}
	if c.entries[locale] == nil {
		c.entries[locale] = &newsEntry{}
	}
	return c.entries[locale]
}

func (s *Studio) News(locale string) NewsFeed {
	locale = strings.ReplaceAll(strings.ToLower(locale), "_", "-")
	switch locale {
	case "en-us", "zh-cn", "zh-tw", "ja-jp", "ko-kr":
	default:
		locale = "en-us"
	}
	cache := s.news.entry(locale)
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.feed.OK && time.Since(cache.fetched) < newsCacheTTL {
		return cache.feed
	}
	ctx, cancel := context.WithTimeout(s.context(), newsTimeout)
	defer cancel()
	source, err := url.Parse(newsURL(s.options.NewsURL))
	var feed NewsFeed
	if err == nil {
		query := source.Query()
		query.Set("locale", locale)
		source.RawQuery = query.Encode()
		feed, err = fetchNews(ctx, s.newsClient, source.String())
		if err == nil && feed.Locale != locale {
			err = fmt.Errorf("expected news in %s, got %s", locale, feed.Locale)
		}
	}
	if err != nil {
		s.log().Warn("launcher news unavailable", "locale", locale, "error", err)
		if len(cache.feed.Items) > 0 {
			stale := cache.feed
			stale.Stale = true
			return stale
		}
		return NewsFeed{Locale: locale, Items: []NewsItem{}}
	}
	cache.feed, cache.fetched = feed, time.Now()
	return feed
}

func fetchNews(ctx context.Context, client *http.Client, source string) (NewsFeed, error) {
	if client == nil {
		client = &http.Client{Timeout: newsTimeout}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return NewsFeed{}, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return NewsFeed{}, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return NewsFeed{}, fmt.Errorf("news feed returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, newsMaxBody+1))
	if err != nil {
		return NewsFeed{}, err
	}
	if len(body) > newsMaxBody {
		return NewsFeed{}, errors.New("news feed response is too large")
	}
	var raw struct {
		Locale    string     `json:"locale"`
		UpdatedAt string     `json:"updated_at"`
		Items     []NewsItem `json:"items"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return NewsFeed{}, fmt.Errorf("decode news feed: %w", err)
	}
	feed := NewsFeed{OK: true, Locale: raw.Locale, UpdatedAt: raw.UpdatedAt, Items: make([]NewsItem, 0, len(raw.Items))}
	for _, item := range raw.Items {
		item.Title = strings.TrimSpace(item.Title)
		if item.ID == "" || item.Title == "" || officialNewsURL(item.URL) != nil {
			continue
		}
		if _, err := time.Parse(time.RFC3339, item.PublishedAt); err != nil {
			continue
		}
		if runes := []rune(item.Title); len(runes) > newsTitleLimit {
			item.Title = string(runes[:newsTitleLimit])
		}
		feed.Items = append(feed.Items, item)
		if len(feed.Items) == newsMaxItems {
			break
		}
	}
	return feed, nil
}

// officialNewsURL accepts only HTTPS pages on the official website, so the
// feed cannot make the launcher open arbitrary links.
func officialNewsURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" || parsed.Host != officialSite || parsed.User != nil {
		return errors.New("only official Brown Dust II website links can be opened")
	}
	return nil
}

// OpenNews opens an official news page in the default browser.
func (s *Studio) OpenNews(link string) error {
	if err := officialNewsURL(link); err != nil {
		return err
	}
	if s.host.OpenURL == nil {
		return errors.New("opening links is unavailable")
	}
	s.host.OpenURL(s.context(), link)
	return nil
}

package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFetchNewsKeepsOnlyOfficialLinks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"locale":"ko-kr","updated_at":"2026-11-12T00:00:00Z","items":[
			{"id":"1","title":" 업데이트 ","category":"update","published_at":"2026-11-11T01:00:00Z","url":"https://www.browndust2.com/ko-kr/news/view?id=1"},
			{"id":"2","title":"phish","category":"event","published_at":"2026-11-10T01:00:00Z","url":"https://evil.example/news"},
			{"id":"3","title":"plain http","category":"event","published_at":"2026-11-10T01:00:00Z","url":"http://www.browndust2.com/x"},
			{"id":"4","title":"bad date","category":"event","published_at":"yesterday","url":"https://www.browndust2.com/x"},
			{"id":"","title":"no id","category":"event","published_at":"2026-11-10T01:00:00Z","url":"https://www.browndust2.com/x"}]}`))
	}))
	defer server.Close()
	feed, err := fetchNews(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !feed.OK || feed.Locale != "ko-kr" || len(feed.Items) != 1 || feed.Items[0].Title != "업데이트" {
		t.Fatalf("unexpected feed: %+v", feed)
	}
}

func TestFetchNewsRejectsErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	if _, err := fetchNews(context.Background(), server.Client(), server.URL); err == nil {
		t.Fatal("expected HTTP error")
	}
}

func TestStudioNewsCachesAndFallsBack(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		if r.URL.Query().Get("locale") != "ko-kr" {
			http.Error(w, "not available", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"locale":"ko-kr","items":[{"id":"1","title":"t","category":"notice","published_at":"2026-11-11T01:00:00Z","url":"https://www.browndust2.com/ko-kr/news/view?id=1"}]}`))
	}))
	defer server.Close()
	studio := &Studio{ctx: context.Background(), options: Options{NewsURL: server.URL}, newsClient: server.Client()}
	if feed := studio.News("ko_kr"); !feed.OK || len(feed.Items) != 1 {
		t.Fatalf("first fetch: %+v", feed)
	}
	studio.News("ko_kr")
	if calls.Load() != 1 {
		t.Fatalf("cache was not used: %d calls", calls.Load())
	}
	entry := studio.news.entry("ko-kr")
	entry.fetched = entry.fetched.Add(-2 * newsCacheTTL)
	fail.Store(true)
	if other := studio.News("ja_jp"); other.OK || other.Stale || len(other.Items) != 0 || other.Locale != "ja-jp" {
		t.Fatalf("failed locale switch reused a different language: %+v", other)
	}
	feed := studio.News("ko_kr")
	if !feed.Stale || len(feed.Items) != 1 {
		t.Fatalf("expected stale fallback: %+v", feed)
	}
	empty := (&Studio{ctx: context.Background(), options: Options{NewsURL: server.URL}, newsClient: server.Client()}).News("ko_kr")
	if empty.OK || empty.Items == nil {
		t.Fatalf("failed first fetch must return an empty list: %+v", empty)
	}
}

func TestOpenNewsAllowsOnlyOfficialSite(t *testing.T) {
	var opened string
	studio := &Studio{ctx: context.Background(), host: NativeHost{OpenURL: func(_ context.Context, link string) { opened = link }}}
	for _, link := range []string{"https://evil.example/", "http://www.browndust2.com/", "javascript:alert(1)", "https://user@www.browndust2.com/"} {
		if err := studio.OpenNews(link); err == nil {
			t.Fatalf("%s should be rejected", link)
		}
	}
	if opened != "" {
		t.Fatalf("rejected link was opened: %s", opened)
	}
	if err := studio.OpenNews("https://www.browndust2.com/ko-kr/news/view?id=9"); err != nil || opened == "" {
		t.Fatalf("official link not opened: %v", err)
	}
}

func TestNewsLocalesHaveIndependentHeadlines(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		loc := r.URL.Query().Get("locale")
		if r.URL.Query().Get("limit") != "20" {
			t.Error("limit lost")
		}
		_, _ = fmt.Fprintf(w, `{"locale":"%[1]s","items":[{"id":"1","title":"%[1]s","category":"event","published_at":"2026-12-14T01:00:00Z","url":"https://www.browndust2.com/%[1]s/news/view?id=1"}]}`, loc)
	}))
	defer server.Close()
	studio := &Studio{ctx: t.Context(), options: Options{NewsURL: server.URL + "/api/news?limit=20"}, newsClient: server.Client()}
	for _, locale := range []string{"zh_cn", "zh_tw", "ja_jp", "ko_kr", "en_us", "zh_cn"} {
		want := strings.ReplaceAll(locale, "_", "-")
		feed := studio.News(locale)
		if !feed.OK || feed.Locale != want || len(feed.Items) != 1 || feed.Items[0].Title != want || !strings.Contains(feed.Items[0].URL, "/"+want+"/news/") {
			t.Fatalf("wrong locale for %s: %+v", locale, feed)
		}
	}
	if calls.Load() != 5 {
		t.Fatalf("requests=%d", calls.Load())
	}
}

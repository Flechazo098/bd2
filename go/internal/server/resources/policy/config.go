// Package resourcepolicy loads the server-authoritative client resource policy.
package resourcepolicy

import (
	"errors"
	"net"
	"net/url"
	"strings"

	commonconfig "bd2server/internal/common/config"
)

const (
	FileName              = "resources.json"
	ModeOfficial          = "official"
	ModeServer            = "server"
	OfficialServerDataURL = "https://dl.bd2.pmang.cloud/ServerData"
	OfficialGameDataURL   = "https://dl.bd2.pmang.cloud/GameData"
)

// Config is private server configuration. It contains no credentials, but it
// remains server-authoritative so a client cannot silently select resources
// that disagree with the server operator's policy.
type Config struct {
	Mode          string `json:"mode"`
	ServerDataURL string `json:"server_data_url,omitempty"`
	GameDataURL   string `json:"game_data_url,omitempty"`
}

// Public is the complete resource policy returned to a client. Versions come
// from the server's validated versions.json rather than client input.
type Public struct {
	Mode            string `json:"mode"`
	ServerDataURL   string `json:"server_data_url"`
	GameDataURL     string `json:"game_data_url"`
	BundleVersion   string `json:"bundle_version"`
	GameDataVersion string `json:"game_data_version"`
}

func Default() Config {
	return Config{
		Mode:          ModeOfficial,
		ServerDataURL: OfficialServerDataURL,
		GameDataURL:   OfficialGameDataURL,
	}
}

// Document is resources.json. Unknown fields and trailing JSON are rejected
// so a misspelled URL key cannot silently fall back to another CDN.
var Document = commonconfig.Document[Config]{
	Name:     "resources",
	FileName: FileName,
	Defaults: Default,
	Base:     func() Config { return Config{} },
	Decode:   commonconfig.DecodeOptions{DisallowUnknownFields: true, RejectTrailing: true},
	Schema: commonconfig.Schema{
		Title:   "config.resources.title",
		Summary: "config.resources.summary",
		Sections: []commonconfig.Section{{ID: "source", Title: "config.resources.section.source.title", Fields: []commonconfig.Field{
			{Path: "mode", Kind: commonconfig.KindString, Label: "config.resources.field.mode.label", Options: []commonconfig.Option{
				{Value: ModeOfficial, Label: "config.resources.field.mode.option.official.label", Help: "config.resources.field.mode.option.official.help"},
				{Value: ModeServer, Label: "config.resources.field.mode.option.server.label", Help: "config.resources.field.mode.option.server.help"},
			}},
			{Path: "server_data_url", Kind: commonconfig.KindString, Label: "config.resources.field.server_data_url.label", Format: "url", Placeholder: OfficialServerDataURL,
				When: &commonconfig.Condition{Path: "mode", In: []any{ModeServer}}, Help: "config.resources.field.server_data_url.help"},
			{Path: "game_data_url", Kind: commonconfig.KindString, Label: "config.resources.field.game_data_url.label", Format: "url", Placeholder: OfficialGameDataURL,
				When: &commonconfig.Condition{Path: "mode", In: []any{ModeServer}}, Help: "config.resources.field.game_data_url.help"},
		}}},
	},
	Rules: rules,
}

func Load(path string) (Config, error) { return Document.Load(path) }

func (c Config) Validate() error { return Document.Validate(c) }

func rules(c Config) commonconfig.Problems {
	var problems commonconfig.Problems
	switch c.Mode {
	case ModeOfficial:
		if c.ServerDataURL != "" && c.ServerDataURL != OfficialServerDataURL {
			problems.Add("server_data_url", commonconfig.RuleConflict, "official mode must use the versioned official resource origin")
		}
		if c.GameDataURL != "" && c.GameDataURL != OfficialGameDataURL {
			problems.Add("game_data_url", commonconfig.RuleConflict, "official mode must use the versioned official resource origin")
		}
	case ModeServer:
		if c.ServerDataURL == "" {
			problems.Add("server_data_url", commonconfig.RuleRequired, "is required in server mode")
		}
		if c.GameDataURL == "" {
			problems.Add("game_data_url", commonconfig.RuleRequired, "is required in server mode")
		}
	default:
		return problems
	}
	for _, origin := range [...]struct{ path, value string }{{"server_data_url", c.serverDataURL()}, {"game_data_url", c.gameDataURL()}} {
		if origin.value == "" {
			continue
		}
		if err := validateBaseURL(origin.value); err != nil {
			problems.Add(origin.path, commonconfig.RuleFormat, "%s", err.Error())
		}
	}
	return problems
}

func (c Config) Public(bundleVersion, gameDataVersion string) Public {
	return Public{
		Mode:            c.Mode,
		ServerDataURL:   c.serverDataURL(),
		GameDataURL:     c.gameDataURL(),
		BundleVersion:   bundleVersion,
		GameDataVersion: gameDataVersion,
	}
}

func (c Config) serverDataURL() string {
	if c.Mode == ModeOfficial && c.ServerDataURL == "" {
		return OfficialServerDataURL
	}
	return c.ServerDataURL
}

func (c Config) gameDataURL() string {
	if c.Mode == ModeOfficial && c.GameDataURL == "" {
		return OfficialGameDataURL
	}
	return c.GameDataURL
}

func validateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("must be an absolute HTTP(S) URL without credentials, query, or fragment")
	}
	if strings.HasSuffix(u.Path, "/") {
		return errors.New("must not have a trailing slash")
	}
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return errors.New("must use HTTPS outside loopback development")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

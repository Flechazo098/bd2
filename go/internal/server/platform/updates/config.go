// Package updates keeps the server informed about new releases and applies
// one when an operator asks: it checks the signed release manifest at a low
// rate, can pre-download and verify the server package, and switches versions
// only after warning players, closing logins, draining requests and saving.
// It never replaces code inside the running process; the next process start
// runs the new version and rolls the program back if that start fails.
package updates

import (
	"embed"
	"strings"
	"time"

	commonconfig "bd2server/internal/common/config"
	"bd2server/internal/common/i18n"
	"bd2server/internal/common/release"
)

const FileName = "updates.json"

// Install methods.
const (
	MethodNative = "native"
	MethodDocker = "docker"
	MethodNone   = "none"
)

type Config struct {
	Check              bool           `json:"check"`
	CheckInterval      string         `json:"check_interval"`
	Download           bool           `json:"download"`
	Method             string         `json:"method"`
	CountdownMinutes   int            `json:"countdown_minutes"`
	MaintenanceMinutes int            `json:"maintenance_minutes"`
	ManifestURL        string         `json:"manifest_url,omitempty"`
	ChangelogURLs      []string       `json:"changelog_urls,omitempty"`
	WebhookURL         string         `json:"webhook_url,omitempty"`
	Changelog          ChangelogFlags `json:"changelog"`
}

type ChangelogFlags struct {
	Notices bool `json:"notices"`
}

func Default() Config {
	return Config{
		Check: true, CheckInterval: "6h", Download: true, Method: MethodNative,
		CountdownMinutes: 10, MaintenanceMinutes: 5,

		Changelog: ChangelogFlags{Notices: true},
	}
}

var countdownMin, countdownMax = commonconfig.Range(0, 1440)
var downtimeMin, downtimeMax = commonconfig.Range(1, 1440)

var Document = commonconfig.Document[Config]{
	Name:     "updates",
	FileName: FileName,
	Defaults: Default,
	Decode:   commonconfig.DecodeOptions{DisallowUnknownFields: true, RejectTrailing: true},
	Schema: commonconfig.Schema{
		Title:   "config.updates.title",
		Summary: "config.updates.summary",
		Sections: []commonconfig.Section{
			{ID: "check", Title: "config.updates.section.check.title", Fields: []commonconfig.Field{
				{Path: "check", Kind: commonconfig.KindBool, Label: "config.updates.field.check.label", Help: "config.updates.field.check.help"},
				{Path: "check_interval", Kind: commonconfig.KindString, Label: "config.updates.field.check_interval.label", Format: "duration", Placeholder: "6h"},
				{Path: "download", Kind: commonconfig.KindBool, Label: "config.updates.field.download.label", Help: "config.updates.field.download.help"},
				{Path: "manifest_url", Kind: commonconfig.KindString, Label: "config.updates.field.manifest_url.label", Format: "url", Advanced: true, Help: "config.updates.field.manifest_url.help"},
				{Path: "changelog_urls", Kind: commonconfig.KindList, Label: "config.updates.field.changelog_urls.label", Format: "url", Advanced: true, Help: "config.updates.field.changelog_urls.help"},
				{Path: "changelog.notices", Kind: commonconfig.KindBool, Label: "config.updates.field.changelog.notices.label"},
			}},
			{ID: "install", Title: "config.updates.section.install.title", Fields: []commonconfig.Field{
				{Path: "method", Kind: commonconfig.KindString, Label: "config.updates.field.method.label", Options: []commonconfig.Option{
					{Value: MethodNative, Label: "config.updates.field.method.option.native.label", Help: "config.updates.field.method.option.native.help"},
					{Value: MethodDocker, Label: "config.updates.field.method.option.docker.label", Help: "config.updates.field.method.option.docker.help"},
					{Value: MethodNone, Label: "config.updates.field.method.option.none.label", Help: "config.updates.field.method.option.none.help"},
				}},
				{Path: "countdown_minutes", Kind: commonconfig.KindInteger, Label: "config.updates.field.countdown_minutes.label", Min: countdownMin, Max: countdownMax,
					Help: "config.updates.field.countdown_minutes.help"},
				{Path: "maintenance_minutes", Kind: commonconfig.KindInteger, Label: "config.updates.field.maintenance_minutes.label", Min: downtimeMin, Max: downtimeMax},
				{Path: "webhook_url", Kind: commonconfig.KindString, Label: "config.updates.field.webhook_url.label", Format: "url", Advanced: true, Help: "config.updates.field.webhook_url.help"},
			}},
		},
	},
	Rules: func(c Config) commonconfig.Problems {
		var problems commonconfig.Problems
		if interval, err := time.ParseDuration(c.CheckInterval); err != nil || interval < 10*time.Minute {
			problems = append(problems, commonconfig.Problem{Path: "check_interval", Rule: commonconfig.RuleFormat, Message: "check interval must be at least 10m, for example 6h"})
		}
		if c.CountdownMinutes > 0 && time.Duration(c.CountdownMinutes)*time.Minute < MinimumCountdown {
			problems = append(problems, commonconfig.Problem{Path: "countdown_minutes", Rule: commonconfig.RuleRange, Message: "countdown must be 0 (immediate maintenance) or at least 5 minutes"})
		}
		switch c.Method {
		case MethodNative, MethodDocker, MethodNone:
		default:
			problems = append(problems, commonconfig.Problem{Path: "method", Rule: commonconfig.RuleEnum, Message: "install method must be native, docker or none"})
		}
		for field, addresses := range map[string][]string{"manifest_url": {c.ManifestURL}, "changelog_urls": c.ChangelogURLs, "webhook_url": {c.WebhookURL}} {
			for _, address := range addresses {
				if address == "" && field != "changelog_urls" {
					continue
				}
				if _, err := release.Resolve(address, address); err != nil {
					problems = append(problems, commonconfig.Problem{Path: field, Rule: commonconfig.RuleFormat, Message: err.Error()})
				}
			}
		}
		return problems
	},
}

func (c Config) Interval() time.Duration {
	d, _ := time.ParseDuration(c.CheckInterval)
	return d
}

func (c Config) manifestURL() string {
	if c.ManifestURL != "" {
		return c.ManifestURL
	}
	return release.BuiltinChannel().ManifestURL
}

func (c Config) changelogURLs() []string {
	if len(c.ChangelogURLs) != 0 {
		return c.ChangelogURLs
	}
	return release.BuiltinChannel().ChangelogURLs
}

func (c Config) webhook() string {
	return strings.TrimSpace(c.WebhookURL)
}

//go:embed lang/*.json
var langFiles embed.FS

// texts holds the player-facing maintenance messages in every game language.
var texts = func() *i18n.Catalog {
	c, err := i18n.Load(langFiles, "lang")
	if err != nil {
		panic(err)
	}
	return c
}()

// maintenanceText translates key for a maintenance to version at at.
func maintenanceText(locale, key, version string, at time.Time, minutes int) string {
	return texts.Translate(locale, key, version, at.In(release.ChangelogZone).Format("01-02 15:04"), minutes)
}

package app

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"testing"
)

// Every locale must carry the same keys, and every key the page names
// statically must exist, so a language switch never shows raw keys.
func TestLauncherTranslationsCoverPage(t *testing.T) {
	locales := []string{"en_us", "ko_kr", "ja_jp", "zh_tw", "zh_cn"}
	tables := map[string]map[string]string{}
	for _, locale := range locales {
		raw, err := webFS.ReadFile("web/lang/" + locale + ".json")
		if err != nil {
			t.Fatal(err)
		}
		table := map[string]string{}
		if err := json.Unmarshal(raw, &table); err != nil {
			t.Fatalf("%s: %v", locale, err)
		}
		tables[locale] = table
	}
	for _, locale := range locales[1:] {
		if missing := diffKeys(tables["en_us"], tables[locale]); len(missing) > 0 {
			t.Errorf("%s is missing %v", locale, missing)
		}
		if extra := diffKeys(tables[locale], tables["en_us"]); len(extra) > 0 {
			t.Errorf("%s has keys not in en_us: %v", locale, extra)
		}
	}
	page, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`data-i18n="([^"]+)"|[:;]((?:launcher|update|download)\.[a-z_.]+)[;"]|t\('((?:launcher|update|download|backend)\.[a-z_.]+[a-z_])'\)`)
	for _, match := range pattern.FindAllStringSubmatch(string(page), -1) {
		key := match[1] + match[2] + match[3]
		if _, ok := tables["en_us"][key]; !ok {
			t.Errorf("page uses missing translation key %q", key)
		}
	}
	for _, category := range []string{"notice", "inspection", "event", "update", "shop", "issue"} {
		if _, ok := tables["en_us"]["launcher.news.category."+category]; !ok {
			t.Errorf("missing news category label %s", category)
		}
	}
}

func TestLauncherMediaIsEmbedded(t *testing.T) {
	for _, name := range []string{"web/bg-figure.webp", "web/bg-smoke.webp", "web/banner.jpg", "web/scene/valze.skel", "web/scene/valze.atlas", "web/scene/valze.webp"} {
		data, err := webFS.ReadFile(name)
		if err != nil || len(data) == 0 {
			t.Fatalf("%s is not embedded: %v", name, err)
		}
	}
}

// The story scene must bake from the embedded skeleton and land where the
// reference runtime puts it; the expected points were sampled from it.
func TestStorySceneBakes(t *testing.T) {
	raw, err := bakeStoryScene()
	if err != nil {
		t.Fatal(err)
	}
	if string(raw[:8]) != "BD2SCENE" {
		t.Fatalf("bad magic %q", raw[:8])
	}
	header := func(i int) uint32 { return binary.LittleEndian.Uint32(raw[8+i*4:]) }
	if header(0) != 1 || header(1) != sceneFPS || header(2) != 6031 || header(3) != 6892*3 || header(4) != 2 {
		t.Fatalf("header = %d %d %d %d %d", header(0), header(1), header(2), header(3), header(4))
	}
	cutFrames, loopFrames := header(10), header(13)
	if cutFrames != 81 || loopFrames != 120 {
		t.Fatalf("frames = %d, %d", cutFrames, loopFrames)
	}
	uvs := 48 + 12*2
	frames := uvs + 6031*2*4 + 6892*3*2
	if want := frames + int(cutFrames+loopFrames)*6031*2*4; len(raw) != want {
		t.Fatalf("size = %d, want %d", len(raw), want)
	}
	vertex := func(frame, index int) (float64, float64) {
		at := frames + (frame*6031+index)*8
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[at:]))), float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[at+4:])))
	}
	for _, want := range []struct {
		frame, index int
		x, y         float64
	}{
		{40, 2101, -1110.429, 257.661},
		{80, 3000, 81.083, -507.047},
		{81, 4500, -517.650, -86.943},
		{81 + 99, 2487, -1096.317, 265.010},
	} {
		if x, y := vertex(want.frame, want.index); math.Abs(x-want.x) > 0.01 || math.Abs(y-want.y) > 0.01 {
			t.Errorf("frame %d vertex %d = (%.3f, %.3f), want (%.3f, %.3f)", want.frame, want.index, x, y, want.x, want.y)
		}
	}
}

func diffKeys(a, b map[string]string) []string {
	var keys []string
	for key := range a {
		if _, ok := b[key]; !ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

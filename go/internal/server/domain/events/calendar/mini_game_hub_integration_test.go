//go:build integration

package calendar

import (
	"strings"
	"testing"

	"bd2server/internal/common/versionconfig"
)

// The 2026-11-11 official MiniGameHubInfo lists slot 6 (event 1711, NEW)
// before EventScheduleInfo publishes that event; the client skips such a slot.
// A slot naming a scheduled event of another type remains invalid.
func TestMiniGameHubAllowsUnpublishedEventsButNotOtherEventTypes(t *testing.T) {
	versions, err := versionconfig.Find()
	if err != nil {
		t.Fatal(err)
	}
	root := versions.Resolve("data/resources/GameData")
	set, err := LoadDirectory(versions.Resolve("schedules"), versions.GameVersion, versions.GameDataVersion)
	if err != nil {
		t.Fatal(err)
	}
	scheduled := map[uint64]bool{}
	var other uint64
	for _, v := range set.Events {
		scheduled[v.UID] = true
		if v.Type != 11 && v.UID != 0 && other == 0 {
			other = v.UID
		}
	}
	unpublished := false
	for _, h := range set.MiniGameHubs {
		unpublished = unpublished || !scheduled[h.EventUID]
	}
	if !unpublished {
		t.Fatal("captured calendar no longer has an unpublished mini game slot")
	}
	if err = set.ValidateDesign(root, versions.GameDataVersion); err != nil {
		t.Fatalf("official calendar with an upcoming mini game rejected: %v", err)
	}
	set.MiniGameHubs[0].EventUID = other
	if err = set.ValidateDesign(root, versions.GameDataVersion); err == nil || !strings.Contains(err.Error(), "non-minigame event") {
		t.Fatalf("slot naming event %d of another type accepted: %v", other, err)
	}
}

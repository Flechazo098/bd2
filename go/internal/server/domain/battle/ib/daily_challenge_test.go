package ib

import (
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
	"reflect"
	"testing"
)

// DailyShortcutLoopScrollItem matches current/cleared dungeons against the
// authored season list. An old season's run must not mark new dungeons active.
func TestDailyChallengeProjectsCurrentSeasonAndDropsPreviousSeasonProgress(t *testing.T) {
	period := Period{Season: 4, Open: true}
	s := &Service{design: &gamedata.IBDesign{Seasons: map[uint64][]uint64{4: {30, 10}, 5: {70, 50}}}, options: Options{Period: func(command.Context) (Period, error) { return period, nil }}, state: snapshot{Season: 4, Play: play{Dungeon: 30, Stage: 2}, Cleared: map[uint64]bool{10: true}}}
	// Parse repeated scalar values individually, preserving authored list order.
	decode := func() map[int][]uint64 {
		t.Helper()
		body, err := s.DailyChallengeInfo(command.Context{})
		if err != nil {
			t.Fatal(err)
		}
		fields := map[int][]uint64{}
		if err = wire.Walk(body, func(f wire.Field) error {
			value, _, err := wire.Varint(body[f.Start:f.End], f.Number)
			fields[f.Number] = append(fields[f.Number], value)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return fields
	}
	if got := decode(); !reflect.DeepEqual(got, map[int][]uint64{1: {30}, 2: {2}, 3: {10}, 4: {30, 10}}) {
		t.Fatalf("current-season summary: %v", got)
	}
	period.Season = 5
	if got := decode(); !reflect.DeepEqual(got, map[int][]uint64{4: {70, 50}}) {
		t.Fatalf("old progress leaked into new season: %v", got)
	}
	if s.state.Season != 4 || s.state.Play.Dungeon != 30 || !s.state.Cleared[10] {
		t.Fatal("summary mutated stored gameplay progress")
	}
}

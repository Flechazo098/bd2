package eventtasks

import (
	"testing"
	"time"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/domain/events"
	"bd2server/internal/server/domain/progression/conditions"
)

// Define_MissionConditionType separates a one-based opening day (1001) from
// the aggregate's own group (1002). IsComplete is a reward receipt in the
// native MissionPassPacket; reaching a target alone must not manufacture one.
func TestMissionCompletionsRespectDayGroupAndRewardReceipts(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	registry := events.NewRegistry()
	schedule := events.Schedule{UID: 1, Type: 4, ID: 10, Start: now.Add(-48 * time.Hour).UnixMilli(), End: now.Add(time.Hour).UnixMilli()}
	if err := registry.Replace([]events.Schedule{schedule}); err != nil {
		t.Fatal(err)
	}
	s := &Service{registry: registry, now: func() time.Time { return now }, design: &gamedata.EventTasksDesign{
		MissionGroups: map[uint64]gamedata.EventMissionGroup{10: {Type: 3, Groups: []uint64{20, 30}}},
		Missions: map[uint64]gamedata.EventTask{
			1: {ID: 1, Group: 20, Target: 1},
			2: {ID: 2, Group: 20, Target: 1},
			3: {ID: 3, Group: 30, Target: 1},
			4: {ID: 4, Group: 30, Type: conditions.DailyOpenEventMissionComplete, SubType: 1, Params: []uint64{0}, Target: 5},
			5: {ID: 5, Group: 30, Type: conditions.SameGroupEventMissionComplete, Target: 5},
		},
	}}
	s.init()
	s.state.Missions = map[string]*mission{
		"1/1": {Value: 1, Claimed: true},
		"1/2": {Value: 1},
		"1/3": {Value: 1, Claimed: true},
		"1/4": {Value: 5},
		"2/2": {Value: 1, Claimed: true},
	}
	ctx := command.Context{}
	if !s.reconcileMissionCompletions(ctx) || s.mission(schedule, 5).Value != 1 {
		t.Fatal("same-group aggregate must count only that group's claimed rewards")
	}
	// A preexisting aggregate at target does not count until its own claim.
	if s.mission(schedule, 4).Value != 5 || s.mission(schedule, 4).Claimed {
		t.Fatal("reconciliation changed a reward receipt or lowered progress")
	}
	s.mission(schedule, 4).Value = 0
	if !s.reconcileMissionCompletions(ctx) || s.mission(schedule, 4).Value != 1 {
		t.Fatal("target day must use its ordered group, exclude other schedules and unclaimed targets")
	}
	s.mission(schedule, 5).Claimed = true
	if s.reconcileMissionCompletions(ctx) || s.mission(schedule, 5).Value != 1 {
		t.Fatal("aggregate counted its own receipt or repeated reconciliation added progress")
	}
	s.mission(schedule, 4).Claimed = true
	if !s.reconcileMissionCompletions(ctx) || s.mission(schedule, 5).Value != 2 {
		t.Fatal("claiming a completed aggregate did not propagate to a dependent aggregate")
	}
	if s.reconcileMissionCompletions(ctx) {
		t.Fatal("unchanged dependent claims were counted twice")
	}
}

func TestMissionCompletionsExcludePreviousResetPeriod(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	registry := events.NewRegistry()
	schedule := events.Schedule{UID: 1, Type: 4, ID: 10, Start: now.Add(-48 * time.Hour).UnixMilli(), End: now.Add(48 * time.Hour).UnixMilli()}
	if err := registry.Replace([]events.Schedule{schedule}); err != nil {
		t.Fatal(err)
	}
	s := &Service{registry: registry, now: func() time.Time { return now }, design: &gamedata.EventTasksDesign{
		MissionGroups: map[uint64]gamedata.EventMissionGroup{10: {Type: 1, Groups: []uint64{20}}},
		Missions: map[uint64]gamedata.EventTask{
			1: {ID: 1, Group: 20, Target: 1},
			2: {ID: 2, Group: 20, Type: conditions.SameGroupEventMissionComplete, Target: 1},
		},
	}}
	s.init()
	s.state.Missions["1/1"] = &mission{Value: 1, Claimed: true, Period: "2026-10-25"}
	if s.reconcileMissionCompletions(command.Context{}) {
		t.Fatal("yesterday's claim completed today's aggregate")
	}
	s.state.Missions["1/1"] = &mission{Value: 1, Claimed: true, Period: "2026-10-26"}
	if !s.reconcileMissionCompletions(command.Context{}) || s.mission(schedule, 2).Value != 1 {
		t.Fatal("current-period claim did not complete aggregate")
	}
	now = now.Add(24 * time.Hour)
	if s.reconcileMissionCompletions(command.Context{}) || s.mission(schedule, 2).Value != 0 {
		t.Fatal("prior-period aggregate survived a daily reset")
	}
}

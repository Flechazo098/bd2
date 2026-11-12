package eventtasks

import (
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/domain/progression/conditions"
)

// Native IsComplete marks a received mission reward, rather than merely a
// reached progress target. Rebuild aggregate progress from these receipts so
// existing accounts and repeated queries do not depend on live claim events.
func (s *Service) reconcileMissionCompletions(ctx command.Context) bool {
	changed := false
	for _, schedule := range s.taskSchedules() {
		if schedule.Type != 4 || !s.active(schedule) {
			continue
		}
		group := s.design.MissionGroups[schedule.ID]
		period := s.missionPeriod(schedule)
		prefix := scheduleKey(schedule) + "/"
		var claimed conditions.CompletionCounts[uint64]
		for _, task := range s.design.Missions {
			if !s.availableTask(ctx, schedule, task) {
				continue
			}
			if progress := s.state.Missions[prefix+key(task.ID)]; progress != nil && progress.Period == period && progress.Claimed {
				claimed.Add(task.ID, task.Group)
			}
		}
		for _, task := range s.design.Missions {
			if !s.availableTask(ctx, schedule, task) {
				continue
			}
			source := task.Group
			switch task.Type {
			case conditions.DailyOpenEventMissionComplete:
				if group.Type != 3 || task.SubType == 0 || task.SubType > uint64(len(group.Groups)) {
					continue
				}
				source = group.Groups[task.SubType-1]
			case conditions.SameGroupEventMissionComplete:
			default:
				continue
			}
			value := min(claimed.CountExcluding(source, task.ID), missionTarget(task))
			previous := s.state.Missions[prefix+key(task.ID)]
			if value == 0 || previous != nil && previous.Period == period && previous.Value >= value {
				continue
			}
			s.mission(schedule, task.ID).Value = value
			changed = true
		}
	}
	return changed
}

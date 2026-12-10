package eventactions

import (
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/domain/events"
	"bd2server/internal/server/protocol/wire"
	"slices"
)

func (s *Service) DailyChallengeInfo(ctx command.Context) ([]byte, error) {
	var out []byte
	schedules := s.registry.List()
	slices.SortFunc(schedules, func(a, b events.Schedule) int {
		if a.Start > b.Start {
			return -1
		}
		if a.Start < b.Start {
			return 1
		}
		if a.UID < b.UID {
			return -1
		}
		if a.UID > b.UID {
			return 1
		}
		return 0
	})
	for _, schedule := range schedules {
		if schedule.Type != 20 || !s.active(schedule) {
			continue
		}
		group, ok := s.design.Row("TacticsBingoGroupTable", 3, schedule.ID)
		if !ok {
			continue
		}
		out = wire.AppendVarint(out, 1, group.V(1))
		cleared := slices.Clone(s.state.Tactics[schedule.UID])
		slices.Sort(cleared)
		for _, id := range cleared {
			out = wire.AppendVarint(out, 2, id)
		}
		var count uint64
		for _, stage := range s.design.Tables["TacticsBingoTable"] {
			if stage.V(4) == group.V(1) {
				count++
			}
		}
		return wire.AppendVarint(out, 3, count), nil
	}
	return out, nil
}

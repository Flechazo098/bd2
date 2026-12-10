package ib

import (
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
	"slices"
)

func (s *Service) DailyChallengeInfo(ctx command.Context) ([]byte, error) {
	period, err := s.options.Period(ctx)
	if err != nil {
		return nil, err
	}
	var out []byte
	if period.Season == s.state.Season {
		out = wire.AppendVarint(out, 1, s.state.Play.Dungeon)
		out = wire.AppendVarint(out, 2, s.state.Play.Stage)
		var cleared []uint64
		for id, yes := range s.state.Cleared {
			if yes {
				cleared = append(cleared, id)
			}
		}
		slices.Sort(cleared)
		for _, id := range cleared {
			out = wire.AppendVarint(out, 3, id)
		}
	}
	for _, id := range s.design.Seasons[period.Season] {
		out = wire.AppendVarint(out, 4, id)
	}
	return out, nil
}

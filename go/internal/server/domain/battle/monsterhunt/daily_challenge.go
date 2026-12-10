package monsterhunt

import (
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

func (s *Service) DailyChallengeInfo(ctx command.Context) ([]byte, error) {
	u, err := s.getUser(s.current())
	if err != nil {
		return nil, err
	}
	if !u.Played {
		return []byte{}, nil
	}
	rank, err := s.ranking(u)
	if err != nil {
		return nil, err
	}
	out := wire.AppendVarint(nil, 1, rank.Rank)
	out = wire.AppendDouble(out, 2, rank.Score)
	return wire.AppendDouble(out, 3, rank.TopPercent), nil
}

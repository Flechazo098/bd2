package roguelike

import (
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

func (s *Service) DailyChallengeInfo(ctx command.Context) ([]byte, error) {
	v, _, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	total, err := s.total(ctx, v)
	if err != nil {
		return nil, err
	}
	return wire.AppendVarint(nil, 1, total), nil
}

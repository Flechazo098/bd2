package castle

import (
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

func (s *Service) DailyChallengeInfo(ctx command.Context) ([]byte, []byte, error) {
	v, _, _, err := s.load(ctx)
	if err != nil {
		return nil, nil, err
	}
	return wire.AppendVarint(nil, 1, sum(v.TotalWarScores)), wire.AppendVarint(nil, 1, castleTotal(v)), nil
}

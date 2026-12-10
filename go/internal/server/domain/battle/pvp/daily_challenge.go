package pvp

import (
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

func (s *Service) DailyChallengeInfo(ctx command.Context) ([]byte, []byte, error) {
	if err := s.refreshProfile(ctx); err != nil {
		return nil, nil, err
	}
	infos := make([][]byte, 2)
	for i, mode := range []Mode{Mirror, Colosseum} {
		season, err := s.current(mode)
		if err != nil {
			return nil, nil, err
		}
		progress, err := s.progress(mode, season.ID)
		if err != nil {
			return nil, nil, err
		}
		rank, err := s.rank(mode, season.ID)
		if err != nil {
			return nil, nil, err
		}
		info := wire.AppendVarint(nil, 1, progress.VP)
		info = wire.AppendVarint(info, 2, rank.Rank)
		if mode == Colosseum {
			info = wire.AppendDouble(info, 3, rank.TopPercent)
		}
		infos[i] = info
	}
	return infos[0], infos[1], nil
}

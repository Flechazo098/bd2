package hunting

import (
	"bd2server/internal/common/util"
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
	"fmt"
	"math"
)

func (s *Service) dispatchMulti(ctx command.Context, request []byte, identity string, state dispatchState) ([]byte, error) {
	freeOnly, _, err := wire.Varint(request, 3)
	if err != nil || freeOnly > 1 {
		return nil, fmt.Errorf("hunting: invalid free AP flag")
	}
	type entry struct {
		design *gamedata.DispatchDesign
		count  uint64
	}
	var entries []entry
	seen := map[string]bool{}
	err = wire.Walk(request, func(f wire.Field) error {
		if f.Number != 2 {
			return nil
		}
		if f.Type != 2 || len(entries) >= 100 {
			return fmt.Errorf("hunting: invalid dispatch list")
		}
		group, _, e := wire.Varint(f.Value, 1)
		id, _, e2 := wire.Varint(f.Value, 2)
		count, _, e3 := wire.Varint(f.Value, 3)
		key := fmt.Sprintf("%d:%d", group, id)
		if e != nil || e2 != nil || e3 != nil || group == 0 || id == 0 || group > math.MaxInt32 || id > math.MaxInt32 || count == 0 || count > 20 || seen[key] {
			return fmt.Errorf("hunting: invalid or duplicate dispatch entry")
		}
		seen[key] = true
		d, e := s.dispatchLoad(group, id)
		if e != nil {
			return e
		}
		if err := s.validateDispatchStart(ctx, d, state); err != nil {
			return err
		}
		entries = append(entries, entry{d, count})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("hunting: empty dispatch list")
	}
	var rice, torch, count uint64
	var torchDesign *gamedata.DispatchDesign
	var sky bool
	for _, e := range entries {
		if e.design.AP == 0 || e.design.AP > math.MaxInt32/e.count {
			return nil, fmt.Errorf("hunting: dispatch AP overflow")
		}
		cost := e.design.AP * e.count
		if e.design.TypeGroup != 0 {
			sky = true
		}
		if e.design.TypeGroup != 0 && e.design.APType == 2 {
			torch += cost
			torchDesign = e.design
		} else {
			rice += cost
		}
		count += e.count
	}
	if rice > math.MaxInt32 || torch > math.MaxInt32 || (s.state.Free < rice && s.state.Bonus < rice-s.state.Free) || (freeOnly == 1 && s.state.Free < rice) {
		return nil, fmt.Errorf("hunting: insufficient hunting AP or AP overflow")
	}
	free := min(rice, s.state.Free)
	bonus := rice - free
	var costs []gamedata.Reward
	if free > 0 {
		costs = append(costs, gamedata.Reward{Type: 21, Count: free})
	}
	if bonus > 0 {
		costs = append(costs, gamedata.Reward{Type: 23, Count: bonus})
	}
	if torch > 0 {
		// Ask the existing economy for one allocation from the shared torch pool.
		design := *torchDesign
		design.AP = torch
		rows, err := s.dispatchCosts(ctx, &design, 1)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if freeOnly == 1 && r.Type == 33 && r.Count > 0 {
				return nil, fmt.Errorf("hunting: insufficient free torch AP")
			}
		}
		costs = append(costs, rows...)
	}
	var rewards []gamedata.BattleReward
	for _, e := range entries {
		rows, err := e.design.Roll(e.count, util.RandomUint64N)
		if err != nil {
			return nil, err
		}
		if e.design.TypeGroup != 0 {
			rows, err = s.dispatchBonus(e.design, rows)
			if err != nil {
				return nil, err
			}
		}
		rewards = append(rewards, rows...)
	}
	var bundle []byte
	if sky {
		grants := make([]gamedata.Reward, len(rewards))
		for i, r := range rewards {
			grants[i] = gamedata.Reward(r)
		}
		bundle, err = s.dispatchExchange(ctx, "dispatch:"+identity, costs, grants)
	} else {
		next := s.clone()
		next.Free -= free
		next.Bonus -= bonus
		if err = s.persist(ctx, next); err != nil {
			return nil, err
		}
		if err = s.recordAPSpent(ctx, rice); err != nil {
			return nil, err
		}
		bundle, err = s.dispatchGrant(ctx, "dispatch:"+identity, rewards)
	}
	if err != nil {
		return nil, err
	}
	if s.dispatchProgress != nil {
		if err := s.dispatchProgress(ctx, count); err != nil {
			return nil, err
		}
	}
	return wire.AppendBytes(nil, 1, bundle), nil
}

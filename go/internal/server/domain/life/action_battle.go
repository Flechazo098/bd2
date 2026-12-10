package life

import (
	"fmt"
	"math"
	"strings"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/protocol/wire"
)

func (s *Service) actionEnter(v *snapshot, req []byte) ([]byte, error) {
	stage, character := num(req, 2), num(req, 3)
	entry := string(msg(req, 4))
	a := v.Action
	if len(entry) == 0 || len(entry) > 128 || strings.TrimSpace(entry) != entry || !s.actionCharacterValid(character) || s.design.Row("LifeActionStageTable", stage) == nil || v.World == 0 {
		return nil, ErrInvalid
	}
	if id, ok := a.Entries[entry]; ok {
		battle := a.Battles[id]
		if battle == nil || battle.Stage != stage || battle.Character != character {
			return nil, ErrInvalid
		}
		return wire.AppendBytes(row(2, 1), 1, battle.Info), nil
	}
	if a.Pending != 0 {
		return nil, fmt.Errorf("%w: an action battle is pending", ErrInvalid)
	}
	if uint64(len(a.Artifacts)) >= num(s.design.Row("LifeActionDefaultTable", 0), 24) {
		return nil, fmt.Errorf("%w: action artifact inventory is full", ErrInvalid)
	}
	if previous := s.design.Row("LifeActionStageTable", stage-1); previous != nil {
		if progress := a.Stages[stage-1]; progress == nil || progress.Clears == 0 {
			return nil, fmt.Errorf("%w: action stage is locked", ErrInvalid)
		}
	}
	if a.Next >= math.MaxInt64 {
		return nil, ErrInvalid
	}
	battle := &actionBattle{ID: a.Next, Stage: stage, Character: character, Entered: s.options.Now().UnixMilli(), Rewards: map[string][]byte{}, BossRewards: map[string]bool{}}
	snapshot := row(1, 1, 2, character)
	management := s.actionCharacter(v, character)
	for _, skill := range messages(management, 2) {
		snapshot = wire.AppendBytes(snapshot, 3, skill)
	}
	for _, artifact := range messages(management, 3) {
		art := msg(artifact, 1)
		snapshot = wire.AppendBytes(snapshot, 4, row(1, num(artifact, 4), 2, num(art, 1), 3, num(art, 2)))
		snapshot = wire.AppendBytes(snapshot, 5, artifact)
	}
	for _, e := range s.actionCollectionEffects(v) {
		snapshot = wire.AppendBytes(snapshot, 6, e)
	}
	for _, e := range messages(management, 5) {
		snapshot = wire.AppendBytes(snapshot, 7, e)
	}
	for _, e := range s.actionObjectEffects(v) {
		snapshot = wire.AppendBytes(snapshot, 8, e)
	}
	info := wire.AppendBytes(row(1, battle.ID, 2, stage, 3, character), 4, snapshot)
	spawnCount := 0
	for _, spawn := range actionRows(s.design, "LifeActionSpawnTable") {
		if num(spawn, 7) != stage {
			continue
		}
		spawnCount++
		monsters, pools, weights := ints(spawn, 3), ints(spawn, 1), floatValues(spawn, 4)
		if len(monsters) == 0 || len(monsters) != len(pools) || len(monsters) != len(weights) {
			return nil, fmt.Errorf("%w: action spawn distribution", ErrInvalid)
		}
		pick, err := s.actionPick(weights)
		if err != nil {
			return nil, err
		}
		spawnInfo := row(1, num(spawn, 5), 2, monsters[pick])
		for _, pool := range actionRows(s.design, "LifeActionDropItemPoolTable") {
			if num(pool, 2) != pools[pick] {
				continue
			}
			probability := number(pool, 1)
			if probability < 0 || probability > 100 || math.IsNaN(probability) {
				return nil, ErrInvalid
			}
			roll, err := s.options.Sample(100000000)
			if err != nil {
				return nil, err
			}
			if roll >= 100000000 {
				return nil, ErrInvalid
			}
			if roll >= uint64(math.Round(probability*1e6)) {
				continue
			}
			types, ids, counts, ratios := ints(pool, 7), ints(pool, 5), ints(pool, 4), floatValues(pool, 6)
			if len(types) == 0 || len(types) != len(ids) || len(ids) != len(counts) || len(counts) != len(ratios) {
				return nil, ErrInvalid
			}
			selected, err := s.actionPick(ratios)
			if err != nil {
				return nil, err
			}
			key := fmt.Sprintf("%d:%d:%d:%d", battle.ID, num(spawn, 5), num(pool, 2), num(pool, 3))
			reward := wire.AppendString(row(2, types[selected], 3, ids[selected], 4, counts[selected]), 1, key)
			if counts[selected] == 0 || counts[selected] > math.MaxInt32 {
				return nil, ErrInvalid
			}
			if types[selected] == actionArtifactType {
				if counts[selected] != 1 {
					return nil, ErrInvalid
				}
				main, sub, err := s.actionRollArtifact(ids[selected])
				if err != nil {
					return nil, err
				}
				reward = wire.AppendBytes(reward, 5, main)
				for _, option := range sub {
					reward = wire.AppendBytes(reward, 6, option)
				}
			} else if types[selected] != actionMana && types[selected] != 64 && types[selected] != 65 && types[selected] != 66 {
				return nil, ErrInvalid
			}
			if _, duplicate := battle.Rewards[key]; duplicate {
				return nil, ErrInvalid
			}
			battle.Rewards[key] = reward
			if num(s.design.Row("LifeActionCharTable", monsters[pick]), 16) == 2 {
				battle.BossRewards[key] = true
			}
			spawnInfo = wire.AppendBytes(spawnInfo, 3, reward)
		}
		info = wire.AppendBytes(info, 5, spawnInfo)
	}
	if spawnCount == 0 {
		return nil, fmt.Errorf("%w: no action stage spawns", ErrInvalid)
	}
	battle.Info = info
	a.Next++
	a.Pending = battle.ID
	a.LastCharacter = character
	a.Battles[battle.ID] = battle
	a.Entries[entry] = battle.ID
	return wire.AppendBytes(nil, 1, info), nil
}

func (s *Service) actionEnd(v *snapshot, path string, req []byte) ([]byte, error) {
	field, recordField, source := 3, 2, uint64(1)
	aborted := path == "/LifeActionAbortedReward"
	if aborted {
		field, recordField, source = 4, 3, 2
	}
	battle := v.Action.Battles[num(req, field)]
	if battle == nil {
		return nil, ErrInvalid
	}
	response := func(replayed bool) []byte {
		var b []byte
		effectField := 3
		if aborted {
			b = row(1, 1, 3, boolNum(replayed))
			b = wire.AppendBytes(b, 2, battle.Settlement)
			effectField = 4
		} else {
			b = wire.AppendBytes(row(2, boolNum(replayed)), 1, battle.Settlement)
		}
		for _, e := range s.actionCollectionEffects(v) {
			b = wire.AppendBytes(b, effectField, e)
		}
		return b
	}
	if len(battle.Settlement) > 0 {
		return response(true), nil
	}
	records := messages(req, recordField)
	if len(records) > 1 || !aborted && len(records) != 1 {
		return nil, ErrInvalid
	}
	var record []byte
	if len(records) == 1 {
		record = records[0]
	}
	if err := wire.Walk(record, func(wire.Field) error { return nil }); err != nil {
		return nil, err
	}
	boss, defeat, play := num(record, 4), num(record, 5), num(record, 6)
	limit := num(s.design.Row("LifeActionDefaultTable", 0), 32) * 1000
	elapsed := s.options.Now().UnixMilli() - battle.Entered
	if boss > 1 || play > math.MaxInt32 || defeat > math.MaxInt32 || play > limit || elapsed < 0 || play > uint64(elapsed)+5000 || boss == 1 && (defeat == 0 || defeat > play) || boss == 0 && defeat != 0 {
		return nil, fmt.Errorf("%w: invalid action battle times", ErrInvalid)
	}
	acquired := messages(record, 7)
	seen := map[string]bool{}
	grant := row(1, 1)
	for _, keyBytes := range acquired {
		key := string(keyBytes)
		reward := battle.Rewards[key]
		if seen[key] || reward == nil || boss == 0 && battle.BossRewards[key] {
			return nil, fmt.Errorf("%w: invalid acquired action reward", ErrInvalid)
		}
		seen[key] = true
		item, artifact, err := s.actionGrant(v, reward)
		if err != nil {
			return nil, err
		}
		grant = wire.AppendBytes(grant, 2, item)
		if artifact != nil {
			grant = wire.AppendBytes(grant, 4, s.actionArtifactWire(artifact))
		}
	}
	progress := v.Action.Stages[battle.Stage]
	if progress == nil {
		progress = &actionStage{}
		v.Action.Stages[battle.Stage] = progress
	}
	first := false
	if boss == 1 {
		if progress.Clears == math.MaxInt32 {
			return nil, ErrInvalid
		}
		progress.Clears++
		if progress.Best == 0 || defeat < progress.Best {
			progress.Best = defeat
		}
		if !progress.Claimed {
			stage := s.design.Row("LifeActionStageTable", battle.Stage)
			rewards, err := costs(stage, 3, 2, 1, 1)
			if err != nil {
				return nil, err
			}
			for i, r := range rewards {
				reward := wire.AppendString(row(2, r.Type, 3, r.ID, 4, r.Count), 1, fmt.Sprintf("first:%d:%d", battle.Stage, i))
				item, artifact, err := s.actionGrant(v, reward)
				if err != nil {
					return nil, err
				}
				grant = wire.AppendBytes(grant, 3, item)
				if artifact != nil {
					grant = wire.AppendBytes(grant, 4, s.actionArtifactWire(artifact))
				}
			}
			// Unlock rewards expose furnishing recipes through LifeObjectGroupTable's stage requirement.
			unlockTypes, unlockIDs := ints(stage, 5), ints(stage, 4)
			if len(unlockTypes) != len(unlockIDs) {
				return nil, ErrInvalid
			}
			for i, typ := range unlockTypes {
				grant = wire.AppendBytes(grant, 3, wire.AppendString(row(2, typ, 3, unlockIDs[i], 4, 1), 1, fmt.Sprintf("unlock:%d:%d", battle.Stage, i)))
			}
			progress.Claimed = true
			first = true
		}
	}
	result := uint64(2)
	if boss == 1 {
		result = 1
	}
	settlement := row(1, battle.ID, 2, result, 4, source, 5, boolNum(first), 7, battle.Stage)
	settlement = wire.AppendBytes(settlement, 6, grant)
	battle.Settlement = settlement
	v.Action.Pending = 0
	v.Action.LastSettlement = battle.ID
	return response(false), nil
}
func (s *Service) actionGrant(v *snapshot, reward []byte) ([]byte, *actionArtifact, error) {
	typ, id, count := num(reward, 2), num(reward, 3), num(reward, 4)
	if count == 0 || count > math.MaxInt32 {
		return nil, nil, ErrInvalid
	}
	key := string(msg(reward, 1))
	item := wire.AppendString(row(2, typ, 3, id, 4, count), 1, key)
	if typ == actionArtifactType {
		if count != 1 {
			return nil, nil, ErrInvalid
		}
		a, err := s.actionAddArtifact(v, id, msg(reward, 5), messages(reward, 6), key)
		if err != nil {
			return nil, nil, err
		}
		return wire.AppendVarint(item, 5, a.Instance), a, nil
	}
	_, err := s.actionCosts(v, []gamedata.Reward{{Type: typ, ID: id, Count: count}}, false)
	return item, nil, err
}

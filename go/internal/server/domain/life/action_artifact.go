package life

import (
	"fmt"
	"math"
	"slices"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/protocol/wire"
)

func (s *Service) actionOption(group uint64, excluded map[uint64]bool) ([]byte, error) {
	var choices [][]byte
	var weights []float64
	for _, raw := range actionRows(s.design, "LifeActionArtifactOptionTable") {
		if num(raw, 3) == group && !excluded[num(raw, 7)] {
			choices = append(choices, raw)
			weights = append(weights, number(raw, 2))
		}
	}
	pick, err := s.actionPick(weights)
	if err != nil {
		return nil, err
	}
	raw := choices[pick]
	b := row(1, group, 2, num(raw, 5), 3, num(raw, 7), 5, num(raw, 1))
	b = wire.AppendDouble(b, 4, number(raw, 8))
	return wire.AppendDouble(b, 6, number(raw, 4)), nil
}
func (s *Service) actionRollArtifact(id uint64) ([]byte, [][]byte, error) {
	raw := s.design.Row("LifeActionArtifactTable", id)
	if raw == nil {
		return nil, nil, ErrInvalid
	}
	main, err := s.actionOption(num(raw, 9), nil)
	if err != nil {
		return nil, nil, err
	}
	var sub [][]byte
	excluded := map[uint64]bool{}
	for _, group := range ints(raw, 13) {
		option, err := s.actionOption(group, excluded)
		if err != nil {
			return nil, nil, err
		}
		sub = append(sub, option)
		excluded[num(option, 3)] = true
	}
	return main, sub, nil
}
func (s *Service) actionAddArtifact(v *snapshot, id uint64, main []byte, sub [][]byte, source string) (*actionArtifact, error) {
	if s.design.Row("LifeActionArtifactTable", id) == nil || v.Action.Next >= math.MaxInt64 {
		return nil, ErrInvalid
	}
	active := uint64(0)
	for _, a := range v.Action.Artifacts {
		if a.Active {
			active++
		}
	}
	a := &actionArtifact{Instance: v.Action.Next, ID: id, Main: main, Sub: sub, Active: active < num(s.design.Row("LifeActionDefaultTable", 0), 24), CollectionNew: !v.Action.Collection[id], Source: source}
	v.Action.Next++
	v.Action.Artifacts[a.Instance] = a
	v.Action.Collection[id] = true
	return a, nil
}
func (s *Service) actionPromote(v *snapshot) []uint64 {
	active := uint64(0)
	for _, a := range v.Action.Artifacts {
		if a.Active {
			active++
		}
	}
	limit := num(s.design.Row("LifeActionDefaultTable", 0), 24)
	var out []uint64
	for _, id := range sorted(v.Action.Artifacts) {
		a := v.Action.Artifacts[id]
		if active >= limit {
			break
		}
		if !a.Active {
			a.Active = true
			active++
			out = append(out, id)
		}
	}
	return out
}
func (s *Service) actionCanEquip(a *actionArtifact, character uint64) bool {
	if !a.Active || !s.actionCharacterValid(character) {
		return false
	}
	attack := num(s.design.Row("LifeActionArtifactTable", a.ID), 1)
	return attack == 2 || attack == num(s.design.Row("LifeActionCharTable", character), 1)
}
func (s *Service) actionArtifactApply(v *snapshot, path string, req []byte) ([]byte, error) {
	id := num(req, 2)
	a := v.Action.Artifacts[id]
	switch path {
	case "/LifeActionArtifactEquip":
		character := num(req, 3)
		if a == nil || !s.actionCanEquip(a, character) {
			return nil, ErrInvalid
		}
		affected := map[uint64]bool{character: true}
		if a.Character > 0 {
			affected[a.Character] = true
		}
		slot := num(s.design.Row("LifeActionArtifactTable", a.ID), 11)
		for _, old := range v.Action.Artifacts {
			if old.Character == character && old.Slot == slot {
				old.Character = 0
				old.Slot = 0
			}
		}
		a.Character = character
		a.Slot = slot
		return s.actionAffected(v, affected), nil
	case "/LifeActionArtifactUnequip":
		if a == nil || a.Character == 0 {
			return nil, ErrInvalid
		}
		character := a.Character
		a.Character = 0
		a.Slot = 0
		return s.actionAffected(v, map[uint64]bool{character: true}), nil
	case "/LifeActionArtifactSwap":
		ids := ints(req, 2)
		if len(ids) != 2 || ids[0] == ids[1] {
			return nil, ErrInvalid
		}
		a, b := v.Action.Artifacts[ids[0]], v.Action.Artifacts[ids[1]]
		if a == nil || b == nil || a.Character == 0 || b.Character == 0 || a.Character == b.Character || a.Slot != b.Slot || !s.actionCanEquip(a, b.Character) || !s.actionCanEquip(b, a.Character) {
			return nil, ErrInvalid
		}
		a.Character, b.Character = b.Character, a.Character
		return s.actionAffected(v, map[uint64]bool{a.Character: true, b.Character: true}), nil
	case "/LifeActionArtifactLock":
		if a == nil || num(req, 3) > 1 {
			return nil, ErrInvalid
		}
		a.Locked = num(req, 3) == 1
		return wire.AppendBytes(nil, 1, s.actionManagementArtifact(a)), nil
	case "/LifeActionArtifactUpgrade":
		count := num(req, 3)
		if a == nil || !a.Active || count == 0 {
			return nil, ErrInvalid
		}
		raw := s.design.Row("LifeActionArtifactTable", a.ID)
		maxLevel := num(raw, 10)
		if a.Level > maxLevel || count > maxLevel-a.Level {
			return nil, ErrInvalid
		}
		var required []gamedata.Reward
		for level := a.Level + 1; level <= a.Level+count; level++ {
			growth := s.design.Row("LifeActionArtifactGrowthTable", num(raw, 4), level)
			if growth == nil {
				return nil, ErrInvalid
			}
			cost, err := costs(growth, 5, 4, 3, 1)
			if err != nil {
				return nil, err
			}
			required = append(required, cost...)
			if n := num(growth, 6); n > 0 {
				required = append(required, gamedata.Reward{Type: num(growth, 8), ID: num(growth, 7), Count: n})
			}
		}
		paid, err := s.actionCosts(v, required, true)
		if err != nil {
			return nil, err
		}
		a.Level += count
		return appendActionFields(wire.AppendBytes(nil, 1, s.actionManagementArtifact(a)), 2, paid), nil
	case "/LifeActionArtifactSplit", "/LifeActionArtifactCombine":
		ids := ints(req, 2)
		if len(ids) == 0 || len(ids) > int(num(s.design.Row("LifeActionDefaultTable", 0), 24)) {
			return nil, ErrInvalid
		}
		seen := map[uint64]bool{}
		var grades []uint64
		for _, id := range ids {
			a := v.Action.Artifacts[id]
			if seen[id] || a == nil || !a.Active || a.Locked || a.Character != 0 {
				return nil, ErrInvalid
			}
			seen[id] = true
			grades = append(grades, num(s.design.Row("LifeActionArtifactTable", a.ID), 3))
		}
		var rewards []gamedata.Reward
		var paid []byte
		var output *actionArtifact
		if path == "/LifeActionArtifactSplit" {
			for _, grade := range grades {
				raw := s.design.Row("LifeActionArtifactSplitTable", grade)
				if raw == nil {
					return nil, ErrInvalid
				}
				rewards = append(rewards, gamedata.Reward{Type: num(raw, 4), ID: num(raw, 3), Count: num(raw, 2)})
			}
		} else {
			if len(ids) != 3 {
				return nil, ErrInvalid
			}
			slices.Sort(grades)
			var raw []byte
			for _, candidate := range actionRows(s.design, "LifeActionArtifactCombineTable") {
				if slices.Equal(grades, ints(candidate, 4)) {
					raw = candidate
					break
				}
			}
			if raw == nil {
				return nil, ErrInvalid
			}
			var err error
			paid, err = s.actionCosts(v, []gamedata.Reward{{Type: num(raw, 3), ID: num(raw, 2), Count: num(raw, 1)}}, true)
			if err != nil {
				return nil, err
			}
			grade, err := s.actionPick([]float64{number(raw, 5), number(raw, 6), number(raw, 7)})
			if err != nil {
				return nil, err
			}
			var choices []uint64
			for _, r := range actionRows(s.design, "LifeActionArtifactTable") {
				if num(r, 3) == uint64(grade+1) {
					choices = append(choices, num(r, 6))
				}
			}
			if len(choices) == 0 {
				return nil, ErrInvalid
			}
			pick, err := s.options.Sample(uint64(len(choices)))
			if err != nil {
				return nil, err
			}
			if pick >= uint64(len(choices)) {
				return nil, ErrInvalid
			}
			main, sub, err := s.actionRollArtifact(choices[pick])
			if err != nil {
				return nil, err
			}
			output = &actionArtifact{ID: choices[pick], Main: main, Sub: sub}
		}
		gained, err := s.actionCosts(v, rewards, false)
		if err != nil {
			return nil, err
		}
		var body []byte
		for _, id := range ids {
			delete(v.Action.Artifacts, id)
			body = wire.AppendVarint(body, 1, id)
		}
		for _, id := range s.actionPromote(v) {
			body = wire.AppendVarint(body, 5, id)
		}
		if output != nil {
			a, err := s.actionAddArtifact(v, output.ID, output.Main, output.Sub, fmt.Sprintf("combine:%d", v.Action.Next))
			if err != nil {
				return nil, err
			}
			body = wire.AppendBytes(body, 2, s.actionManagementArtifact(a))
			if a.CollectionNew {
				body = wire.AppendVarint(body, 6, a.ID)
			}
			for _, e := range s.actionCollectionEffects(v) {
				body = wire.AppendBytes(body, 7, e)
			}
		}
		body = appendActionFields(body, 3, paid)
		body = appendActionFields(body, 4, gained)
		return body, nil
	}
	return nil, ErrInvalid
}
func (s *Service) actionAffected(v *snapshot, characters map[uint64]bool) []byte {
	var b []byte
	for _, id := range sorted(characters) {
		b = wire.AppendBytes(b, 1, s.actionCharacter(v, id))
	}
	return b
}

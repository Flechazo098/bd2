package life

import "bd2server/internal/server/protocol/wire"

func (s *Service) actionInfoRequest(v *snapshot, req []byte) ([]byte, error) {
	ids := ints(req, 2)
	if len(ids) > 1 {
		return nil, ErrInvalid
	}
	b := s.actionInfo(v)
	if len(ids) == 1 {
		battle := v.Action.Battles[ids[0]]
		if battle == nil {
			return nil, ErrInvalid
		}
		if len(battle.Settlement) > 0 {
			b = wire.AppendBytes(b, 3, battle.Settlement)
		}
	} else if battle := v.Action.Battles[v.Action.LastSettlement]; battle != nil {
		b = wire.AppendBytes(b, 3, battle.Settlement)
	}
	return b, nil
}
func (s *Service) actionInfo(v *snapshot) []byte {
	a := v.Action
	status := row(1, a.Mana, 2, uint64(len(a.Artifacts)))
	active := uint64(0)
	for _, art := range a.Artifacts {
		if art.Active {
			active++
		}
	}
	status = wire.AppendVarint(status, 3, active)
	for _, id := range sorted(a.Collection) {
		if a.Collection[id] {
			status = wire.AppendVarint(status, 4, id)
		}
	}
	b := wire.AppendBytes(nil, 5, status)
	if battle := a.Battles[a.Pending]; battle != nil && len(battle.Settlement) == 0 {
		b = wire.AppendVarint(b, 1, battle.ID)
		b = wire.AppendBytes(b, 2, battle.Info)
	}
	for _, id := range sorted(a.Stages) {
		st := a.Stages[id]
		b = wire.AppendBytes(b, 4, row(1, id, 2, st.Clears, 3, boolNum(st.Claimed), 4, st.Best))
	}
	management := row(2, a.LastCharacter)
	characters := s.actionCharacters()
	if a.LastCharacter == 0 && len(characters) > 0 {
		management = row(2, characters[0])
	}
	for _, id := range characters {
		management = wire.AppendBytes(management, 3, s.actionCharacter(v, id))
	}
	for _, e := range s.actionCollectionEffects(v) {
		management = wire.AppendBytes(management, 4, e)
	}
	for _, e := range s.actionObjectEffects(v) {
		management = wire.AppendBytes(management, 5, e)
	}
	b = wire.AppendBytes(b, 10, management)
	for _, id := range sorted(a.Artifacts) {
		b = wire.AppendBytes(b, 11, s.actionManagementArtifact(a.Artifacts[id]))
	}
	return b
}
func boolNum(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}
func (s *Service) actionArtifactWire(a *actionArtifact) []byte {
	raw := s.design.Row("LifeActionArtifactTable", a.ID)
	b := row(1, a.Instance, 2, a.ID, 3, num(raw, 3), 4, a.Level, 7, boolNum(a.Active), 9, boolNum(a.CollectionNew))
	b = wire.AppendBytes(b, 5, a.Main)
	for _, o := range a.Sub {
		b = wire.AppendBytes(b, 6, o)
	}
	return wire.AppendString(b, 10, a.Source)
}
func (s *Service) actionManagementArtifact(a *actionArtifact) []byte {
	return wire.AppendBytes(row(2, boolNum(a.Locked), 3, a.Character, 4, a.Slot), 1, s.actionArtifactWire(a))
}
func (s *Service) actionCharacter(v *snapshot, id uint64) []byte {
	b := row(1, id)
	levels := s.actionSkills(v.Action, id)
	for _, group := range sorted(levels) {
		b = wire.AppendBytes(b, 2, row(1, group, 2, levels[group]))
	}
	sets := map[uint64]uint64{}
	for _, instance := range sorted(v.Action.Artifacts) {
		a := v.Action.Artifacts[instance]
		if a.Character == id {
			b = wire.AppendBytes(b, 3, s.actionManagementArtifact(a))
			set := num(s.design.Row("LifeActionArtifactTable", a.ID), 12)
			if set > 0 {
				sets[set]++
			}
		}
	}
	for _, set := range sorted(sets) {
		if sets[set] < 3 {
			continue
		}
		raw := s.design.Row("LifeActionArtifactSetTable", set)
		stats, calc, values := ints(raw, 5), ints(raw, 1), floatValues(raw, 7)
		if len(stats) != len(calc) || len(stats) != len(values) {
			continue
		}
		for i, stat := range stats {
			e := wire.AppendDouble(row(1, set, 2, stat, 4, calc[i]), 3, values[i])
			b = wire.AppendBytes(b, 5, e)
		}
	}
	return b
}
func (s *Service) actionCollectionEffects(v *snapshot) [][]byte {
	var effects [][]byte
	for _, id := range sorted(v.Action.Collection) {
		if !v.Action.Collection[id] {
			continue
		}
		buffID := num(s.design.Row("LifeActionArtifactTable", id), 2)
		buff := s.design.Row("LifeActionBuffTable", buffID)
		if buff == nil {
			continue
		}
		e := row(1, id, 2, num(buff, 5), 4, num(buff, 3), 5, buffID)
		effects = append(effects, wire.AppendDouble(e, 3, number(buff, 6)))
	}
	return effects
}
func (s *Service) actionObjectEffects(v *snapshot) [][]byte {
	var effects [][]byte
	for _, id := range sorted(v.Counts) {
		count := v.Counts[id]
		group := s.design.Row("LifeObjectGroupTable", id)
		if num(group, 13) == 3 {
			count = v.ActiveCounts[id]
		}
		if count == 0 {
			continue
		}
		for _, buffID := range ints(group, 1) {
			buff := s.design.Row("LifeActionBuffTable", buffID)
			if buff == nil {
				continue
			}
			e := row(1, id, 2, buffID, 3, num(buff, 5), 5, num(buff, 3))
			effects = append(effects, wire.AppendDouble(e, 4, number(buff, 6)*float64(count)))
		}
	}
	return effects
}
func (s *Service) actionFarmEffects(v *snapshot, path string, b []byte) []byte {
	field, valid := 0, 0
	switch path {
	case "/LifeWorldChoice", "/LifeWorldObjectUnplaceSave":
		field, valid = 3, 4
	case "/LifeWorldObjectPlaceSave":
		field, valid = 2, 3
	}
	if field > 0 {
		for _, e := range s.actionObjectEffects(v) {
			b = wire.AppendBytes(b, field, e)
		}
		b = wire.AppendVarint(b, valid, 1)
	}
	return b
}

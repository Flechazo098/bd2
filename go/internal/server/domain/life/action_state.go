package life

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

const actionMana = 73
const actionArtifactType = 74

var actionRoutes = map[string]int{
	"/LifeActionAbortedReward": 665, "/LifeActionBattleEnter": 667, "/LifeActionBattleEnd": 668,
	"/LifeActionSkillUpgrade": 671, "/LifeActionArtifactEquip": 672, "/LifeActionArtifactUnequip": 673,
	"/LifeActionArtifactSwap": 674, "/LifeActionArtifactLock": 675, "/LifeActionArtifactUpgrade": 676,
	"/LifeActionArtifactCombine": 677, "/LifeActionArtifactSplit": 678,
}

func init() {
	maps.Copy(routes, actionRoutes)
}

type actionState struct {
	Version                                            int
	Next, Mana, LastCharacter, Pending, LastSettlement uint64
	Skills                                             map[uint64]map[uint64]uint64
	Artifacts                                          map[uint64]*actionArtifact
	Collection                                         map[uint64]bool
	Stages                                             map[uint64]*actionStage
	Battles                                            map[uint64]*actionBattle
	Entries                                            map[string]uint64
}
type actionArtifact struct {
	Instance, ID, Level, Character, Slot uint64
	Main                                 []byte
	Sub                                  [][]byte
	Active, Locked, CollectionNew        bool
	Source                               string
}
type actionStage struct {
	Clears, Best uint64
	Claimed      bool
}
type actionBattle struct {
	ID, Stage, Character uint64
	Entered              int64
	Info, Settlement     []byte
	Rewards              map[string][]byte
	BossRewards          map[string]bool
}

func loadAction(ctx command.Context, v *snapshot) error {
	raw, found, err := ctx.State.LoadEntry("missions", "life_action", "core")
	if err != nil {
		return err
	}
	a := &actionState{}
	if found {
		if err := json.Unmarshal(raw, a); err != nil {
			return err
		}
		if a.Version != 1 || a.Next == 0 || a.Skills == nil || a.Artifacts == nil || a.Collection == nil || a.Stages == nil || a.Battles == nil || a.Entries == nil {
			return fmt.Errorf("life: invalid action state")
		}
	} else {
		a = &actionState{Version: 1, Next: 1, Skills: map[uint64]map[uint64]uint64{}, Artifacts: map[uint64]*actionArtifact{}, Collection: map[uint64]bool{}, Stages: map[uint64]*actionStage{}, Battles: map[uint64]*actionBattle{}, Entries: map[string]uint64{}}
	}
	v.Action = a
	return nil
}

func actionRows(c *gamedata.LifeCatalog, table string) [][]byte {
	keys := make([][3]uint64, 0, len(c.Tables[table]))
	for k := range c.Tables[table] {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b [3]uint64) int {
		for i := range a {
			if a[i] < b[i] {
				return -1
			}
			if a[i] > b[i] {
				return 1
			}
		}
		return 0
	})
	out := make([][]byte, 0, len(keys))
	for _, k := range keys {
		out = append(out, c.Tables[table][k])
	}
	return out
}
func floatValues(raw []byte, field int) []float64 {
	var out []float64
	_ = wire.Walk(raw, func(f wire.Field) error {
		if f.Number != field {
			return nil
		}
		if f.Type == 2 {
			for b := f.Value; len(b) >= 4; b = b[4:] {
				out = append(out, float64(math.Float32frombits(binary.LittleEndian.Uint32(b))))
			}
		}
		if f.Type == 5 {
			out = append(out, float64(math.Float32frombits(binary.LittleEndian.Uint32(f.Value))))
		}
		return nil
	})
	return out
}
func (s *Service) actionPick(weights []float64) (int, error) {
	var total uint64
	scaled := make([]uint64, len(weights))
	for i, w := range weights {
		if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 || w > 1e9 {
			return 0, fmt.Errorf("%w: invalid action weight", ErrInvalid)
		}
		scaled[i] = uint64(math.Round(w * 1e6))
		if scaled[i] > math.MaxUint64-total {
			return 0, ErrInvalid
		}
		total += scaled[i]
	}
	if total == 0 {
		return 0, fmt.Errorf("%w: empty action distribution", ErrInvalid)
	}
	sample, err := s.options.Sample(total)
	if err != nil {
		return 0, err
	}
	if sample >= total {
		return 0, ErrInvalid
	}
	for i, w := range scaled {
		if sample < w {
			return i, nil
		}
		sample -= w
	}
	return 0, ErrInvalid
}
func (s *Service) actionCharacters() []uint64 {
	var ids []uint64
	for _, raw := range actionRows(s.design, "LifeActionCharTable") {
		if num(raw, 16) == 0 {
			ids = append(ids, num(raw, 8))
		}
	}
	return ids
}
func (s *Service) actionSkills(a *actionState, character uint64) map[uint64]uint64 {
	levels := map[uint64]uint64{}
	for _, f := range []int{1, 2, 4, 6} {
		if group := num(s.design.Row("LifeActionCharSkillGroupTable", character), f); group > 0 {
			levels[group] = max(1, a.Skills[character][group])
		}
	}
	return levels
}
func (s *Service) actionCharacterValid(character uint64) bool {
	raw := s.design.Row("LifeActionCharTable", character)
	return character > 0 && raw != nil && num(raw, 16) == 0
}

func (s *Service) actionBalance(v *snapshot, typ, id uint64) uint64 {
	if typ == actionMana {
		return v.Action.Mana
	}
	if typ == 64 {
		return v.Coin
	}
	return v.Items[itemKey(typ, id)].Count
}
func (s *Service) actionCosts(v *snapshot, rewards []gamedata.Reward, spend bool) ([]byte, error) {
	totals := map[[2]uint64]uint64{}
	for _, r := range rewards {
		if r.Count == 0 {
			continue
		}
		key := [2]uint64{r.Type, r.ID}
		if r.Count > math.MaxInt32 || totals[key] > math.MaxInt32-r.Count {
			return nil, ErrInvalid
		}
		totals[key] += r.Count
	}
	keys := make([][2]uint64, 0, len(totals))
	for k := range totals {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b [2]uint64) int {
		if a[0] < b[0] || a[0] == b[0] && a[1] < b[1] {
			return -1
		}
		if a == b {
			return 0
		}
		return 1
	})
	var out []byte
	for _, k := range keys {
		count := totals[k]
		if k[0] != actionMana && k[0] != 64 && k[0] != 65 && k[0] != 66 {
			return nil, fmt.Errorf("%w: unsupported action economy type %d", ErrInvalid, k[0])
		}
		if k[0] == actionMana && k[1] != 0 {
			return nil, ErrInvalid
		}
		if spend {
			if s.actionBalance(v, k[0], k[1]) < count {
				return nil, ErrFunds
			}
			if k[0] == actionMana {
				v.Action.Mana -= count
			} else if err := s.spend(v, []gamedata.Reward{{Type: k[0], ID: k[1], Count: count}}); err != nil {
				return nil, err
			}
		} else {
			if k[0] == actionMana {
				if v.Action.Mana > math.MaxInt64-count {
					return nil, ErrInvalid
				}
				v.Action.Mana += count
			} else if _, err := s.grant(v, []gamedata.Reward{{Type: k[0], ID: k[1], Count: count}}); err != nil {
				return nil, err
			}
		}
		out = wire.AppendBytes(out, 1, row(1, k[0], 2, k[1], 3, count, 4, s.actionBalance(v, k[0], k[1])))
	}
	return out, nil
}
func appendActionFields(dst []byte, field int, encoded []byte) []byte {
	for _, m := range messages(encoded, 1) {
		dst = wire.AppendBytes(dst, field, m)
	}
	return dst
}

func (s *Service) actionApply(v *snapshot, path string, req []byte) ([]byte, error) {
	switch path {
	case "/LifeActionBattleEnter":
		return s.actionEnter(v, req)
	case "/LifeActionBattleEnd", "/LifeActionAbortedReward":
		return s.actionEnd(v, path, req)
	case "/LifeActionSkillUpgrade":
		character, group := num(req, 2), num(req, 3)
		if !s.actionCharacterValid(character) {
			return nil, ErrInvalid
		}
		levels := s.actionSkills(v.Action, character)
		level := levels[group]
		raw := s.design.Row("LifeActionSkillTable", group, level)
		if level == 0 || raw == nil || s.design.Row("LifeActionSkillTable", group, level+1) == nil {
			return nil, ErrInvalid
		}
		paid, err := s.actionCosts(v, []gamedata.Reward{{Type: num(raw, 10), ID: num(raw, 9), Count: num(raw, 8)}}, true)
		if err != nil {
			return nil, err
		}
		if v.Action.Skills[character] == nil {
			v.Action.Skills[character] = map[uint64]uint64{}
		}
		v.Action.Skills[character][group] = level + 1
		return appendActionFields(row(1, character, 2, group, 3, level+1), 4, paid), nil
	default:
		return s.actionArtifactApply(v, path, req)
	}
}

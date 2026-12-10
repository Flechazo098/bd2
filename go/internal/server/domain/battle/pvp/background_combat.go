package pvp

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"sort"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/protocol/wire"
)

const backgroundCombatVersion = 1

type BackgroundMatch struct {
	Mode                      Mode
	Season, Seed, FirstAttack uint64
	Attacker, Defender        PublishedSnapshot
}

type BackgroundOutcome struct {
	Result uint64
	Stats  *BattleStats
}

// EvaluateBackground runs the local arena's original, bounded tactics model.
// GameData base attributes, frozen progression and chosen skill order supply its
// inputs. Equipment option IDs are references, not resolved combat stats; only
// enhancement and populated options contribute readiness. These results cannot
// be replayed by the native client combat engine.
func EvaluateBackground(ctx context.Context, match BackgroundMatch, design *gamedata.CharacterStatDesign) (BackgroundOutcome, error) {
	if ctx == nil || design == nil || (match.Mode != Mirror && match.Mode != Colosseum) || match.FirstAttack > 2 {
		return BackgroundOutcome{}, fmt.Errorf("pvp: invalid background match")
	}
	if err := ctx.Err(); err != nil {
		return BackgroundOutcome{}, err
	}
	blue, err := backgroundTeam(ctx, match.Attacker.Snapshot, design)
	if err != nil {
		return BackgroundOutcome{}, err
	}
	red, err := backgroundTeam(ctx, match.Defender.Snapshot, design)
	if err != nil {
		return BackgroundOutcome{}, err
	}
	rng := backgroundRandom{match.Seed}
	first := match.FirstAttack
	if first == 0 {
		first = 1 + rng.next()%2
	}
	teams := [2][]backgroundUnit{blue, red}
	stats := &BattleStats{}
	for _, u := range blue {
		stats.AttackerMaxHP += u.maximum
	}
	for _, u := range red {
		stats.DefenderMaxHP += u.maximum
	}
	for round := range uint64(32) {
		stats.Turns = round + 1
		for side := range uint64(2) {
			own := (first - 1 + side) % 2
			enemy := 1 - own
			for i := range teams[own] {
				if err := ctx.Err(); err != nil {
					return BackgroundOutcome{}, err
				}
				u := &teams[own][i]
				if u.health == 0 {
					continue
				}
				target := backgroundTarget(*u, teams[enemy])
				if target < 0 {
					break
				}
				v := &teams[enemy][target]
				u.energy = min(u.energy+2, uint64(6))
				potency := uint64(100)
				if len(u.skills) > 0 && u.energy >= 3 {
					skill := u.skills[u.skillCursor%len(u.skills)]
					if u.priorityCursor < len(u.priority) {
						skill = u.priority[u.priorityCursor]
						u.priorityCursor++
					} else {
						u.skillCursor++
					}
					u.energy -= 3
					potency = 140 + 8*skill.level + 2*skill.potential
					if skill.burst > 0 && u.energy > 0 {
						potency += 12 * skill.burst
						u.energy--
					}
				}
				// Front cells intercept their lane and rear cells receive cover;
				// saved sequence controls the order of each team.
				damage := u.attack * potency / 100
				damage = damage * (90 + rng.next()%21) / 100
				if rng.next()%1000 < u.critical {
					damage = damage * 3 / 2
				}
				damage = max(uint64(1), damage*100/(100+v.guard))
				if v.position/5 > 0 {
					damage = max(uint64(1), damage*9/10)
				}
				v.health -= min(v.health, damage)
			}
		}
		if backgroundAlive(teams[0]) == 0 || backgroundAlive(teams[1]) == 0 {
			break
		}
	}
	for _, u := range teams[0] {
		stats.AttackerHP += u.health
	}
	for _, u := range teams[1] {
		stats.DefenderHP += u.health
	}
	stats.AttackerAlive, stats.DefenderAlive = backgroundAlive(teams[0]), backgroundAlive(teams[1])
	result := uint64(3)
	if stats.DefenderAlive == 0 && stats.AttackerAlive > 0 {
		result = 1
	} else if stats.AttackerAlive == 0 && stats.DefenderAlive > 0 {
		result = 2
	} else {
		// A bounded match is decided by surviving health share, with an exact
		// tie retained as a draw. All normalized sums fit this integer product.
		blueShare := stats.AttackerHP * stats.DefenderMaxHP
		redShare := stats.DefenderHP * stats.AttackerMaxHP
		if blueShare > redShare {
			result = 1
		} else if blueShare < redShare {
			result = 2
		}
	}
	return BackgroundOutcome{Result: result, Stats: stats}, nil
}

type backgroundSkill struct{ level, burst, potential uint64 }
type backgroundUnit struct {
	index, position, sequence, maximum, health, attack, guard, critical, energy uint64
	skills, priority                                                            []backgroundSkill
	skillCursor, priorityCursor                                                 int
}

// SplitMix64 keeps the local model independent of global RNG state.
type backgroundRandom struct{ state uint64 }

func (r *backgroundRandom) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	v := r.state
	v = (v ^ (v >> 30)) * 0xbf58476d1ce4e5b9
	v = (v ^ (v >> 27)) * 0x94d049bb133111eb
	return v ^ (v >> 31)
}

func backgroundAlive(team []backgroundUnit) uint64 {
	var n uint64
	for _, u := range team {
		if u.health > 0 {
			n++
		}
	}
	return n
}

func backgroundTarget(actor backgroundUnit, enemies []backgroundUnit) int {
	selected, best := -1, uint64(math.MaxUint64)
	for i, u := range enemies {
		if u.health == 0 {
			continue
		}
		lane := int64(actor.position%5) - int64(u.position%5)
		if lane < 0 {
			lane = -lane
		}
		score := uint64(lane)*100 + u.position/5*10
		if score < best || (score == best && u.position < enemies[selected].position) {
			selected, best = i, score
		}
	}
	return selected
}

func backgroundTeam(ctx context.Context, snapshot FullSnapshot, design *gamedata.CharacterStatDesign) ([]backgroundUnit, error) {
	if len(snapshot.FullDeck) == 0 || len(snapshot.FullDeck) > 1<<20 {
		return nil, fmt.Errorf("pvp: missing or oversized background snapshot")
	}
	var fields [6][][]byte
	if err := wire.Walk(snapshot.FullDeck, func(f wire.Field) error {
		if f.Number < 1 || f.Number > 5 {
			return nil
		}
		if f.Type != 2 || len(fields[f.Number]) >= 512 {
			return fmt.Errorf("pvp: malformed background snapshot")
		}
		fields[f.Number] = append(fields[f.Number], f.Value)
		return nil
	}); err != nil {
		return nil, err
	}
	if len(fields[1]) == 0 || len(fields[1]) > 32 || len(fields[2]) > 32 || len(fields[4]) > 160 {
		return nil, fmt.Errorf("pvp: background formation exceeds limits")
	}
	indexed := [4]map[uint64][]byte{}
	for field := 2; field <= 4; field++ {
		indexed[field-1] = map[uint64][]byte{}
		for _, raw := range fields[field] {
			id, err := scalar(raw, 1)
			if err != nil || id == 0 || indexed[field-1][id] != nil {
				return nil, fmt.Errorf("pvp: invalid background snapshot identity")
			}
			indexed[field-1][id] = raw
		}
	}
	collection, err := backgroundCollection(fields[5])
	if err != nil {
		return nil, err
	}
	var team []backgroundUnit
	seen, positions := map[uint64]bool{}, map[uint64]bool{}
	for _, raw := range fields[1] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		values := make([]uint64, 4)
		for i := range values {
			v, err := scalar(raw, i+1)
			if err != nil {
				return nil, err
			}
			values[i] = v
		}
		index, position, sequence, selected := values[0], values[1], values[2], values[3]
		char, costume := indexed[1][index], indexed[2][selected]
		owner, err := scalar(costume, 4)
		if err != nil || index == 0 || char == nil || costume == nil || owner != index || position >= 100 || seen[index] || positions[position] {
			return nil, fmt.Errorf("pvp: background formation has missing character, costume or invalid position")
		}
		seen[index], positions[position] = true, true
		level, err := scalar(char, 4)
		if err != nil || level == 0 || level > 1000 {
			return nil, fmt.Errorf("pvp: invalid background snapshot level")
		}
		chosen, err := backgroundCostume(costume)
		if err != nil {
			return nil, err
		}
		readiness := uint64(0)
		pieces := 0
		for _, equip := range fields[4] {
			binding, err := scalar(equip, 2)
			if err != nil {
				return nil, err
			}
			if binding != index {
				continue
			}
			pieces++
			base, found, err := wire.Bytes(equip, 5)
			if err != nil || !found || pieces > 5 {
				return nil, fmt.Errorf("pvp: invalid background equipment")
			}
			enhancement, err := scalar(base, 2)
			if err != nil || enhancement > 100 {
				return nil, fmt.Errorf("pvp: invalid background equipment enhancement")
			}
			options := 0
			for _, field := range []int{3, 4, 5} {
				rows, err := messages(base, field)
				if err != nil || len(rows) > 10 {
					return nil, fmt.Errorf("pvp: invalid background equipment options")
				}
				for _, option := range rows {
					group, groupErr := scalar(option, 1)
					id, idErr := scalar(option, 2)
					if groupErr != nil || idErr != nil || group == 0 || id == 0 {
						return nil, fmt.Errorf("pvp: invalid background equipment option reference")
					}
				}
				options += len(rows)
			}
			readiness += 3 + min(enhancement, uint64(15)) + uint64(min(options, 8))
		}
		// The units below are local model values, not claims about client HP,
		// ATK, equipment option magnitudes, or the selected costume's role.
		charID, err := scalar(char, 2)
		if err != nil {
			return nil, err
		}
		base, err := design.BaseStats(charID, level)
		if err != nil {
			return nil, err
		}
		if len(collection) != 0 {
			base = gamedata.AggregateStats(base, collection)
		}
		if base.Health <= 0 || math.IsNaN(base.Health) || math.IsNaN(base.Attack) || math.IsNaN(base.Magic) {
			return nil, fmt.Errorf("pvp: invalid background character attributes")
		}
		baseHP := uint64(min(base.Health, 1_000_000))
		baseOffense := uint64(min(max(base.Attack, base.Magic), 3000)) / 3
		level = min(level, uint64(100))
		maximum := 500 + level*40 + min(backgroundSqrt(baseHP), uint64(1000))*10 + readiness*12
		u := backgroundUnit{index: index, position: position, sequence: sequence, maximum: maximum, health: maximum,
			attack: 60 + level*6 + baseOffense + readiness*4 + chosen.level*8 + chosen.potential*2,
			guard:  10 + readiness/2, critical: 50 + min(chosen.potential*5, uint64(150))}
		for _, field := range []int{5, 6} {
			rows, err := messages(raw, field)
			if err != nil || len(rows) > 64 {
				return nil, fmt.Errorf("pvp: invalid background skill choices")
			}
			for _, row := range rows {
				skillIndex, err := scalar(row, 1)
				if err != nil {
					return nil, err
				}
				owned := indexed[2][skillIndex]
				owner, err := scalar(owned, 4)
				if err != nil || owned == nil || owner != index {
					return nil, fmt.Errorf("pvp: background skill is not owned by character")
				}
				skill, err := backgroundCostume(owned)
				if err != nil {
					return nil, err
				}
				burst, err := scalar(row, 2)
				if err != nil || burst > skill.burst {
					return nil, fmt.Errorf("pvp: background skill burst exceeds ownership")
				}
				skill.burst = burst
				if field == 5 {
					u.skills = append(u.skills, skill)
				} else {
					u.priority = append(u.priority, skill)
				}
			}
		}
		if len(u.skills) == 0 {
			u.skills = []backgroundSkill{chosen}
		}
		team = append(team, u)
	}
	sort.Slice(team, func(i, j int) bool {
		if team[i].sequence != team[j].sequence {
			return team[i].sequence < team[j].sequence
		}
		return team[i].position < team[j].position
	})
	return team, nil
}

func backgroundCollection(rows [][]byte) ([]gamedata.StatContribution, error) {
	var contributions []gamedata.StatContribution
	for _, row := range rows {
		stat, err := scalar(row, 1)
		if err != nil {
			return nil, err
		}
		if stat < 1 || stat > 6 {
			continue
		}
		var value float64
		if err := wire.Walk(row, func(field wire.Field) error {
			if field.Number == 2 && field.Type == 1 {
				value = math.Float64frombits(binary.LittleEndian.Uint64(field.Value))
			}
			return nil
		}); err != nil {
			return nil, err
		}
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 100_000 {
			return nil, fmt.Errorf("pvp: invalid background collection bonus")
		}
		contribution := gamedata.StatContribution{Stat: gamedata.Stat((stat + 1) / 2)}
		if stat%2 == 0 {
			contribution.Percent = value
		} else {
			contribution.Flat = value
		}
		contributions = append(contributions, contribution)
	}
	return contributions, nil
}

func backgroundCostume(raw []byte) (backgroundSkill, error) {
	level, err := scalar(raw, 3)
	burst, burstErr := scalar(raw, 10)
	potential, potentialErr := ints(raw, 8)
	locks, lockErr := ints(raw, 11)
	if err != nil || burstErr != nil || potentialErr != nil || lockErr != nil || level > 100 || burst > 100 || len(potential) > 256 || len(locks) > 256 {
		return backgroundSkill{}, fmt.Errorf("pvp: invalid background costume progression")
	}
	locked := map[uint64]bool{}
	for _, id := range locks {
		locked[id] = true
	}
	unlocked := map[uint64]bool{}
	for _, id := range potential {
		if id != 0 && !locked[id] {
			unlocked[id] = true
		}
	}
	return backgroundSkill{level: min(level, uint64(10)), burst: min(burst, uint64(5)), potential: min(uint64(len(unlocked)), uint64(30))}, nil
}

func backgroundSqrt(value uint64) uint64 {
	// Integer square root avoids platform floating-point variation.
	root, bit := uint64(0), uint64(1)<<62
	for bit > value {
		bit >>= 2
	}
	for bit != 0 {
		if value >= root+bit {
			value -= root + bit
			root = (root >> 1) + bit
		} else {
			root >>= 1
		}
		bit >>= 2
	}
	return root
}

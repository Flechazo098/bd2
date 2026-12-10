package gamedata

import (
	"fmt"
	"slices"
)

func loadEquipmentSelection(raw []byte, group *EquipmentGachaGroup) error {
	get := func(field int) uint64 {
		values, _ := packedInts(raw, field)
		if len(values) == 1 {
			return values[0]
		}
		return 0
	}
	if get(16) == 0 {
		return nil
	}
	group.SelectCount, group.SelectionChangeCount, group.SelectionRate = get(29), get(30), get(31)
	group.SelectionFromPity, group.SelectionOnlyPity = get(21) == 1, get(36) == 1
	if get(16) != 1 || group.SelectCount == 0 || group.SelectCount > 100 || group.SelectionRate > 100 {
		return fmt.Errorf("gamedata: malformed equipment selection group %d", group.ID)
	}
	return nil
}

func (g EquipmentGachaGroup) applySelection(pity bool, draw func(uint64) (uint64, error)) (bool, error) {
	if pity {
		return g.SelectionFromPity || g.SelectionOnlyPity, nil
	}
	if g.SelectionOnlyPity || g.SelectionRate == 0 {
		return false, nil
	}
	if g.SelectionRate == 100 {
		return true, nil
	}
	value, err := draw(100)
	return value < g.SelectionRate, err
}

func (c *EquipmentGachaCatalog) SelectionItems(group EquipmentGachaGroup) []uint64 {
	var result []uint64
	seen := map[uint64]bool{}
	for _, id := range []uint64{group.OneTimeGachaID, group.TenTimeGachaID} {
		for itemID, grade := range c.Gachas[id].Grades {
			if grade == 4 && c.equipment[itemID].CharacterGrade == 5 && !seen[itemID] {
				seen[itemID] = true
				result = append(result, itemID)
			}
		}
	}
	slices.Sort(result)
	return result
}

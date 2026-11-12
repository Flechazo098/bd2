package gamedata

import "fmt"

// ElementGacha restricts the authoritative reward pool using the character
// element, as GachaEachRateScrollItem does for subtype 2. Water is enum zero.
func (c *RegularGachaCatalog) ElementGacha(id, element uint64) (RegularGacha, error) {
	gacha, ok := c.Gacha(id)
	group, grouped := c.GroupForGacha(id)
	if !ok || !grouped || group.GachaSubType != 2 || !gacha.TicketOnly || element > 4 || gacha.RewardGroup != nil {
		return RegularGacha{}, fmt.Errorf("gamedata: invalid element gacha %d element=%d", id, element)
	}
	var err error
	gacha.Pool, err = gacha.conditionedPool(func(id uint64) (bool, error) {
		character, exists := c.characters[id]
		if !exists {
			return false, fmt.Errorf("gamedata: costume %d lacks character", id)
		}
		return character.Element == element, nil
	})
	if err != nil {
		return RegularGacha{}, err
	}
	if len(gacha.Pool) == 0 {
		return RegularGacha{}, fmt.Errorf("gamedata: empty element gacha %d element=%d", id, element)
	}
	return gacha, nil
}

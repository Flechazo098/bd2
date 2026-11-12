package gamedata

import (
	"reflect"
	"testing"
)

func TestElementGachaConditionsNestedWeightsAndDoesNotMutateCatalog(t *testing.T) {
	// Before filtering: costume 1 has mass 1/4 and costume 3 has mass 1/2.
	// Conditioning on water must produce a 1:2 ratio, although both surviving
	// parent branches originally had equal weights.
	pool := []WeightedCostume{
		{Weight: 1, Children: []WeightedCostume{{ID: 1, Weight: 1}, {ID: 2, Weight: 1}}},
		{Weight: 1, Children: []WeightedCostume{{ID: 3, Weight: 1}}},
	}
	c, err := NewRegularGachaCatalog(map[uint64]RegularGacha{1: {ID: 1, Count: 1, TicketOnly: true, TicketIDs: []uint64{9}, Pool: pool}}, map[uint64]CharacterDesign{1: {ID: 1, Element: 0}, 2: {ID: 2, Element: 1}, 3: {ID: 3, Element: 0}})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.AddGroupDesign(GachaGroupDesign{ID: 2, GachaSubType: 2, OneTimeGachaID: 1}, GachaFixedDesign{}); err != nil {
		t.Fatal(err)
	}
	g, err := c.ElementGacha(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	var choices []uint64
	for n := range uint64(3) {
		id, err := rollCostumeChoiceWith(g.Pool, func(total uint64) (uint64, error) {
			if total != 3 {
				t.Fatalf("conditioned total=%d, want 3", total)
			}
			return n, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		choices = append(choices, id)
	}
	if !reflect.DeepEqual(choices, []uint64{1, 3, 3}) {
		t.Fatalf("conditioned choices=%v", choices)
	}
	wantPool := []WeightedCostume{
		{Weight: 1, Children: []WeightedCostume{{ID: 1, Weight: 1}, {ID: 2, Weight: 1}}},
		{Weight: 1, Children: []WeightedCostume{{ID: 3, Weight: 1}}},
	}
	if !reflect.DeepEqual(c.Gachas[1].Pool, wantPool) {
		t.Fatal("element selection mutated shared catalog")
	}
	if _, err = c.ElementGacha(1, 2); err == nil {
		t.Fatal("empty eligible element accepted")
	}
}

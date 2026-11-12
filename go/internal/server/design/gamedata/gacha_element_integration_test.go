//go:build integration

package gamedata

import (
	"testing"

	"bd2server/internal/common/versionconfig"
)

// Independently queried 20261104152727: group1008 has subtype2, no point or
// fixed ID, gachas40/41 have counts1/10 and ticket1106, reward70011 has one
// weighted draw with 131 grade-five costumes. CharTable element counts below
// come from CostumeTable.UseUniqueCharId, including protobuf-default water0.
func TestCurrentGameDataElementGachaLoadsAndRepeatsOneRewardProgram(t *testing.T) {
	versions, err := versionconfig.Find()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := CloseDatabaseCache(); err != nil {
			t.Error(err)
		}
	})
	c, _, err := LoadActiveGachaForSchedules(versions.Resolve("data/resources/GameData"), versions.GameDataVersion, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	group, ok := c.Group(1008)
	if !ok || group.FixedID != 0 || group.PointCount != 0 || group.GachaSubType != 2 {
		t.Fatalf("element group=%+v", group)
	}
	for element, size := range []int{24, 30, 24, 30, 23} {
		for id, count := range map[uint64]int{40: 1, 41: 10} {
			g, err := c.ElementGacha(id, uint64(element))
			if err != nil {
				t.Fatal(err)
			}
			if !g.TicketOnly || g.PriceType != 0 || g.Price != 0 || len(g.TicketIDs) != 1 || g.TicketIDs[0] != 1106 || g.Count != count || len(g.Pool) != size {
				t.Fatalf("element%d gacha%d=%+v", element, id, g)
			}
			for _, entry := range g.Pool {
				ch, ok := c.Character(entry.ID)
				grade, graded := c.CostumeGrade(entry.ID)
				if !ok || ch.Element != uint64(element) || !graded || grade != 5 || entry.Weight != 1 {
					t.Fatalf("unexpected element pool entry=%+v character=%+v grade=%d", entry, ch, grade)
				}
			}
			roll, err := g.Roll()
			if err != nil || len(roll) != count {
				t.Fatalf("gacha%d produced %d results err=%v", id, len(roll), err)
			}
		}
	}
}

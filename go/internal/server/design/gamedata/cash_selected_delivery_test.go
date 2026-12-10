package gamedata

import (
	"bd2server/internal/server/protocol/wire"
	"reflect"
	"testing"
)

// RandomBoxTable.dropType separates manually opened inventory boxes from
// automatic reward containers. A selected reward is already a leaf of the
// custom package, whereas an ordinary purchase starts at its product container.
func TestSelectedCashRewardsKeepManualBoxesWhilePurchaseContainersOpen(t *testing.T) {
	group := wire.AppendVarint(nil, 2, 1)
	group = wire.AppendVarint(group, 6, 4)
	group = wire.AppendVarint(group, 5, 0)
	group = wire.AppendVarint(group, 4, 50)
	group = wire.AppendVarint(group, 8, 100)
	resolver := &CashRewardResolver{boxes: map[uint64]uint64{81: 91}, direct: map[uint64]bool{81: true}, groups: map[uint64][]byte{91: group}}
	input := []BattleReward{{Type: 9, ID: 81, Count: 2}}
	selected, err := resolver.ResolveSelectedDelivery(input)
	if err != nil || !reflect.DeepEqual(selected.Direct, input) || len(selected.Mail) != 0 {
		t.Fatalf("selected manual box changed: delivery=%v err=%v", selected, err)
	}
	product, err := resolver.ResolveDelivery(input)
	if err != nil || !reflect.DeepEqual(product.Direct, []BattleReward{{Type: 4, Count: 100}}) {
		t.Fatalf("product container was not opened: delivery=%v err=%v", product, err)
	}
}

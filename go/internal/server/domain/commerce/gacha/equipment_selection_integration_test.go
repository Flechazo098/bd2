//go:build integration

package gacha

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	"bd2server/internal/common/versionconfig"
	"bd2server/internal/server/design/gamedata"
	assets "bd2server/internal/server/domain/inventory"
	"bd2server/internal/server/domain/roster"
	"bd2server/internal/server/protocol/ownership"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/storage/stateio"
)

func TestEquipmentTwelvePickDrawUsesSavedChoices(t *testing.T) {
	v, err := versionconfig.Find()
	if err != nil {
		t.Fatal(err)
	}
	// December anniversary equipment banner from the official 20261209135352 GameData.
	const groupID = 10006
	root := v.Resolve("data/resources/GameData")
	catalog, err := gamedata.LoadEquipmentGachaGroups(root, v.GameDataVersion, []uint64{groupID})
	if err != nil {
		t.Fatal(err)
	}
	group, ok := catalog.Group(groupID)
	ids := catalog.SelectionItems(group)
	if !ok || group.SelectCount != 12 || len(ids) < 12 {
		t.Fatalf("equipment pool has %d selectable items, group=%+v", len(ids), group)
	}
	s, ctx := selectionService(t)
	s.wallet, err = assets.OpenWallet(ctx, stateio.RootStore{}, assets.Currency{FreeJewelry: 30000})
	if err != nil {
		t.Fatal(err)
	}
	equipment, err := assets.OpenEquipmentInventory(ctx, stateio.RootStore{})
	if err != nil {
		t.Fatal(err)
	}
	s.AttachEquipmentGacha(catalog, equipment)
	statistics, err := gamedata.LoadCollectionStatistics(root, v.GameDataVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AttachStatistics(statistics); err != nil {
		t.Fatal(err)
	}
	first := historyBuy(10, group.TenTimeGachaID)
	if _, _, _, err := s.Handle(ctx, "/GachaBuy", first); err == nil || s.wallet.Snapshot(ctx).FreeJewelry != 30000 {
		t.Fatalf("incomplete equipment selection charged balance or succeeded: %v", err)
	}
	var selections []roster.GachaSelection
	for i, id := range ids[:12] {
		selections = append(selections, roster.GachaSelection{GroupID: groupID, Slot: uint64(i), ItemID: id})
	}
	if code, _, handled, err := s.Handle(ctx, "/GachaSelectionSave", selectionRequest(selections)); code != 198 || !handled || err != nil {
		t.Fatalf("save equipment choices: code=%d error=%v", code, err)
	}
	if got := selectionInfo(t, s, ctx); !slices.Equal(got, selections) {
		t.Fatalf("saved equipment choices mismatch: %v", got)
	}
	var selectedWins int
	for i := uint64(0); i < 10; i++ {
		request := historyBuy(20+i, group.TenTimeGachaID)
		before := s.wallet.Snapshot(ctx).FreeJewelry
		_, response, _, err := s.Handle(ctx, "/GachaBuy", request)
		if err != nil {
			t.Fatal(err)
		}
		bundle, _, err := wire.Bytes(response, 1)
		if err != nil {
			t.Fatal(err)
		}
		granted := historyFields(t, bundle, 4)
		if len(granted) != 10 {
			t.Fatalf("expected ten equipment grants, got %d", len(granted))
		}
		if err := wire.Walk(response, func(f wire.Field) error {
			if f.Number == 4 {
				index, n := binary.Uvarint(f.Value)
				if f.Type != 0 || n <= 0 || index >= uint64(len(granted)) {
					t.Fatalf("selection index out of range: %d", index)
				}
				item, err := ownership.DecodeEquipment(granted[index])
				if err != nil || !slices.Contains(ids[:12], item.ID) {
					t.Fatalf("selection grants an unselected item: %d, %v", item.ID, err)
				}
				selectedWins++
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		balance := s.wallet.Snapshot(ctx).FreeJewelry
		if balance != before-2000 {
			t.Fatalf("ten-draw charged %d, want 2000", before-balance)
		}
		_, replay, _, err := s.Handle(ctx, "/GachaBuy", request)
		if err != nil || !bytes.Equal(response, replay) || s.wallet.Snapshot(ctx).FreeJewelry != balance {
			t.Fatalf("equipment draw replay changed reward or balance: %v", err)
		}
	}
	if selectedWins == 0 {
		t.Fatal("100 draws passed without a selected UR or UR pity reward")
	}
}

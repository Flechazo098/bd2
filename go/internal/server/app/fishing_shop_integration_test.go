//go:build integration

package app

import (
	"bytes"
	"encoding/json"
	"testing"

	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/domain/fishing"
)

func TestFishingShopSaleDoesNotReaddSoldFishToNativeInventory(t *testing.T) {
	factory, accounts := newIntegrationFactory(t)
	g := newSquareGameplay(t, factory, accounts[0])
	g.call("/FishingItemInfo", nil)
	var sold, retained uint64
	inventorySetup(t, g, func(ctx command.Context, _ *playerAssembly) {
		raw, found, err := ctx.State.LoadEntry("fishing", "state", "core")
		if err != nil || !found {
			t.Fatal("missing fishing inventory", err)
		}
		var saved map[string]json.RawMessage
		if err := json.Unmarshal(raw, &saved); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(saved["Next"], &sold); err != nil {
			t.Fatal(err)
		}
		retained = sold + 1
		items := []fishing.Item{
			{Index: sold, ID: 1, Count: 1, Size: 250},
			{Index: retained, ID: 1, Count: 1, Size: 750, Locked: true},
		}
		saved["Fish"], err = json.Marshal(items)
		if err != nil {
			t.Fatal(err)
		}
		saved["Next"], err = json.Marshal(retained + 1)
		if err != nil {
			t.Fatal(err)
		}
		raw, err = json.Marshal(saved)
		if err != nil {
			t.Fatal(err)
		}
		if err := ctx.State.PutEntry("fishing", "state", "core", raw); err != nil {
			t.Fatal(err)
		}
	})
	g.reopen()
	before := squareBalance(t, g, 54, 0)
	saleItem := appScalar(1, sold)
	saleItem = append(saleItem, appScalar(2, 1)...)
	saleItem = append(saleItem, appScalar(3, 1)...)
	saleItem = append(saleItem, appScalar(4, 1)...)
	sale := g.request("/FishingShopSell", appMessage(2, saleItem))
	body := g.execute(sale, false)
	bundles := appRows(body, 1)
	if len(bundles) != 1 {
		t.Fatalf("sale reward bundles=%d, want 1", len(bundles))
	}
	// The native sale callback removes requested indices, then adds FishInfo as rewards.
	if fish := appRows(bundles[0], 11); len(fish) != 0 {
		t.Fatalf("sale re-added %d fish through RewardInfoBundle.FishInfo", len(fish))
	}
	// Current FishingSellItemTable 1/1 pays 30 coins; size 250 has a 2x premium.
	if got := squareBalance(t, g, 54, 0); got != before+60 {
		t.Fatalf("fishing coins=%d, want %d", got, before+60)
	}
	g.reopen()
	if replay := g.execute(sale, false); !bytes.Equal(replay, body) {
		t.Fatal("reopened sale replay changed")
	}
	if got := squareBalance(t, g, 54, 0); got != before+60 {
		t.Fatalf("sale replay credited coins again: %d", got)
	}
	fish := appRows(g.call("/FishingItemInfo", nil), 1)
	if len(fish) != 1 || appValue(fish[0], 1) != retained {
		t.Fatalf("sale did not preserve exactly the unsold locked fish: %x", fish)
	}
}

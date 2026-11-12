//go:build integration

package app

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

// LocalText38037 sells every pending fish when auto-sale is selected. The
// current fish1 trap price30 and endpoint size premiums2 yield60coins per fish.
func TestFishingTrapAutoSaleUsesNativeCurrencyAndAtomicSettlement(t *testing.T) {
	factory, accounts := newIntegrationFactory(t)
	g := newSquareGameplay(t, factory, accounts[0])
	inventorySetup(t, g, func(ctx command.Context, p *playerAssembly) {
		if _, err := p.eventEconomy.Apply(ctx, "trap-boat-budget", nil, []gamedata.Reward{{Type: 54, Count: 1000}}); err != nil {
			t.Fatal(err)
		}
	})
	g.call("/FishingBoatUpgrade", nil)
	var fullCount uint64
	inventorySetup(t, g, func(ctx command.Context, p *playerAssembly) {
		raw, found, err := ctx.State.LoadEntry("fishing", "state", "core")
		if err != nil || !found {
			t.Fatal("missing fishing core", err)
		}
		var saved map[string]json.RawMessage
		if err = json.Unmarshal(raw, &saved); err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(saved["FishSlots"], &fullCount); err != nil || fullCount == 0 {
			t.Fatal("invalid fishing capacity", err)
		}
		var next uint64
		if err = json.Unmarshal(saved["Next"], &next); err != nil {
			t.Fatal(err)
		}
		now := time.Now().Unix()
		fish := make([]map[string]uint64, fullCount)
		for i := range fish {
			fish[i] = map[string]uint64{"Index": next + uint64(i), "ID": 1, "Count": 1, "Size": 250, "Time": uint64(now - 10000)}
		}
		saved["Fish"], err = json.Marshal(fish)
		if err != nil {
			t.Fatal(err)
		}
		saved["Next"], err = json.Marshal(next + fullCount)
		if err != nil {
			t.Fatal(err)
		}
		saved["Collection"], err = json.Marshal(map[string]map[string]int64{"1": {"Min": 250, "Max": 750, "Created": now - 10000}})
		if err != nil {
			t.Fatal(err)
		}
		raw, err = json.Marshal(saved)
		if err != nil {
			t.Fatal(err)
		}
		if err = ctx.State.PutEntry("fishing", "state", "core", raw); err != nil {
			t.Fatal(err)
		}
		raw, err = json.Marshal(map[string]any{"Version": 1, "Receipt": now - 7200, "Cursor": now, "Fish": []map[string]uint64{{"ID": 1, "Size": 250}, {"ID": 1, "Size": 750}}})
		if err != nil {
			t.Fatal(err)
		}
		if err = ctx.State.PutEntry("fishing", "state", "trap", raw); err != nil {
			t.Fatal(err)
		}
	})
	g.reopen()
	before := squareBalance(t, g, 54, 0)
	if body := g.call("/FishingTrapInfo", nil); len(appRows(body, 2)) != 2 || appValue(body, 3) != 6 {
		t.Fatal("saved pending trap did not resume")
	}
	g.execute(g.request("/FishingTrapCumulativeReward", nil), true)
	if len(appRows(g.call("/FishingTrapInfo", nil), 2)) != 2 || squareBalance(t, g, 54, 0) != before {
		t.Fatal("full-backpack rejection lost pending fish or credited currency")
	}
	failed := g.request("/FishingTrapCumulativeReward", appScalar(2, 1))
	bad := g.request("/ItemDump", appMessage(2, inventoryItem(999999, 1, 8, 1)))
	failed.Requests = append(failed.Requests, bad.Requests...)
	g.execute(failed, true)
	g.reopen()
	if len(appRows(g.call("/FishingTrapInfo", nil), 2)) != 2 || squareBalance(t, g, 54, 0) != before {
		t.Fatal("aborted sale consumed pending fish or credited coins")
	}
	claim := g.request("/FishingTrapCumulativeReward", appScalar(2, 1))
	body := g.execute(claim, false)
	if appValue(body, 5) != 6 || squareBalance(t, g, 54, 0) != before+120 {
		t.Fatal("trap auto-sale did not credit authored fishing coins/experience")
	}
	if uint64(len(appRows(g.call("/FishingItemInfo", nil), 1))) != fullCount {
		t.Fatal("auto-sale modified backpack fish")
	}
	info := appRows(g.call("/FishingInfo", nil), 1)
	if len(info) != 1 || appValue(info[0], 1) != 6 {
		t.Fatal("trap experience was only returned and not saved")
	}
	g.reopen()
	if replay := g.execute(claim, false); !bytes.Equal(replay, body) {
		t.Fatal("auto-sale replay changed")
	}
	if squareBalance(t, g, 54, 0) != before+120 || len(appRows(g.call("/FishingTrapInfo", nil), 2)) != 0 {
		t.Fatal("reopened sale duplicated currency or pending fish")
	}
	if g.owner.assembly.fishingService.Profile().Exp != 6 {
		t.Fatal("reopened fishing experience lost")
	}
}

func TestFishingChargeScheduleIsIncludedBeforeOpeningHarbor(t *testing.T) {
	factory, accounts := newIntegrationFactory(t)
	g := newSquareGameplay(t, factory, accounts[0])
	login := g.call("/LoginUser", nil)
	users := appRows(login, 1)
	if len(users) != 1 {
		t.Fatal("missing player")
	}
	// UserDBInfo.fishing_multi_ap=62; EElementType.FishingMultiTicket=55.
	tickets := appValue(users[0], 62)
	if tickets != 10 {
		t.Fatalf("current FishingDefaultTable0 actionPointCount=%d want10", tickets)
	}
	charge := g.call("/ChargeCostInfo", nil)
	matches := 0
	for _, info := range appRows(charge, 1) {
		items := appRows(info, 2)
		if len(items) != 1 {
			t.Fatal("invalid cost item")
		}
		if appValue(items[0], 3) != 55 {
			continue
		}
		matches++
		if appValue(items[0], 4) != tickets {
			t.Fatal("fishing charge balance disagrees with login")
		}
		stamp := time.UnixMilli(int64(appValue(info, 1))).UTC()
		now := time.Now().UTC()
		if stamp.Hour() != 0 || stamp.Minute() != 0 || stamp.Second() != 0 || now.Sub(stamp) < 0 || now.Sub(stamp) >= 24*time.Hour {
			t.Fatalf("invalid last charge timestamp %v", stamp)
		}
	}
	if matches != 1 {
		t.Fatalf("fishing schedules=%d want1", matches)
	}
	g.call("/FishingItemInfo", nil)
	g.call("/FishingInfo", nil)
}

// FishingDefaultTable supplies the unlock level and ticket; ContentOpenTable
// 20/1 checks that ticket independently of TrapRewardReceiptTime.
func TestFishingBoatUpgradeDeliversTrapUnlockAtDesignLevel(t *testing.T) {
	factory, accounts := newIntegrationFactory(t)
	g := newSquareGameplay(t, factory, accounts[0])
	d, err := factory.design.eventPlay.Row("FishingDefaultTable", 25, 0)
	if err != nil {
		t.Fatal(err)
	}
	level, _, err := wire.Varint(d, 20)
	if err != nil {
		t.Fatal(err)
	}
	ticket, _, err := wire.Varint(d, 21)
	if err != nil {
		t.Fatal(err)
	}
	if level <= 1 || ticket == 0 {
		t.Fatal("missing boat trap unlock design")
	}
	g.call("/LoginUser", nil)
	if g.itemCount(19, ticket) != 0 {
		t.Fatal("starter boat unlocked the trap")
	}
	inventorySetup(t, g, func(ctx command.Context, p *playerAssembly) {
		if _, err := p.eventEconomy.Apply(ctx, "trap-unlock-budget", nil, []gamedata.Reward{{Type: 54, Count: 1000000}}); err != nil {
			t.Fatal(err)
		}
	})
	var last []byte
	for g.owner.assembly.fishingService.Profile().BoatLevel < level {
		if g.itemCount(19, ticket) != 0 {
			t.Fatalf("boat level %d unlocked the trap before required level %d", g.owner.assembly.fishingService.Profile().BoatLevel, level)
		}
		last = g.call("/FishingBoatUpgrade", nil)
		if current := g.owner.assembly.fishingService.Profile().BoatLevel; current < level && (g.itemCount(19, ticket) != 0 || appValue(last, 2) != 0) {
			t.Fatalf("upgrade to boat level %d activated the trap before required level %d", current, level)
		}
	}
	if appValue(last, 2) == 0 || g.itemCount(19, ticket) != 1 {
		t.Fatal("unlocked boat did not activate the trap and permanent ticket")
	}
	var delivered uint64
	for _, bundle := range appRows(last, 3) {
		for _, item := range appRows(bundle, 1) {
			if appValue(item, 3) == 19 && appValue(item, 2) == ticket {
				delivered += appValue(item, 4)
			}
		}
	}
	if delivered != 1 {
		t.Fatalf("native upgrade reward delivered %d trap tickets, want 1", delivered)
	}
	g.reopen()
	g.call("/LoginUser", nil)
	g.call("/FishingBoatUpgrade", nil)
	g.call("/LoginUser", nil)
	if g.itemCount(19, ticket) != 1 {
		t.Fatal("upgrade or login duplicated the permanent unlock ticket")
	}
}

func TestFishingLoginReconcilesEligibleBoatWithoutTrapTicket(t *testing.T) {
	factory, accounts := newIntegrationFactory(t)
	g := newSquareGameplay(t, factory, accounts[0])
	d, err := factory.design.eventPlay.Row("FishingDefaultTable", 25, 0)
	if err != nil {
		t.Fatal(err)
	}
	ticket, _, err := wire.Varint(d, 21)
	if err != nil {
		t.Fatal(err)
	}
	if ticket == 0 {
		t.Fatal("missing trap ticket design")
	}
	g.call("/FishingInfo", nil)
	inventorySetup(t, g, func(ctx command.Context, p *playerAssembly) {
		raw, found, err := ctx.State.LoadEntry("fishing", "state", "core")
		if err != nil || !found {
			t.Fatal("missing fishing core", err)
		}
		var saved map[string]json.RawMessage
		if err := json.Unmarshal(raw, &saved); err != nil {
			t.Fatal(err)
		}
		var maxLevel uint64
		for _, boat := range p.design.eventPlay.Tables["FishingBoatTable"] {
			maxLevel = max(maxLevel, appValue(boat, 8))
		}
		saved["Boat"], err = json.Marshal(maxLevel)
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
	if g.itemCount(19, ticket) != 0 {
		t.Fatal("test account already owns trap ticket")
	}
	g.call("/LoginUser", nil)
	if g.itemCount(19, ticket) != 1 || appValue(g.call("/FishingTrapInfo", nil), 1) == 0 {
		t.Fatal("login did not restore the eligible boat's native trap access")
	}
	g.reopen()
	g.call("/LoginUser", nil)
	if g.itemCount(19, ticket) != 1 {
		t.Fatal("repeated login duplicated the restored trap ticket")
	}
}

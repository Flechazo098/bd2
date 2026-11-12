package inventory

import (
	"bytes"
	"testing"
	"time"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/storage/stateio"
)

func credentialFixture(t *testing.T) (command.Context, *Inventory, *ContentTickets) {
	t.Helper()
	ctx := command.Context{State: stateio.NewMemory()}
	items, err := OpenInventory(ctx, stateio.RootStore{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := items.AttachItemStacks(&gamedata.ItemStackDesign{Limits: map[[2]uint64]uint64{{8, 42}: 99}}); err != nil {
		t.Fatal(err)
	}
	tickets, err := NewContentTickets(items, map[uint64]uint64{1: 1, 2: 2, 3: 4})
	if err != nil {
		t.Fatal(err)
	}
	return ctx, items, tickets
}

func TestPermanentCredentialsRequireEligibilityAndRejectPaidTicketTypes(t *testing.T) {
	ctx, items, tickets := credentialFixture(t)
	if bundle, err := tickets.Ensure(ctx, 1, false); err != nil || len(bundle) != 0 || tickets.Has(ctx, 1) {
		t.Fatalf("ineligible gameplay issued a credential: %x %v", bundle, err)
	}
	for _, id := range []uint64{0, 2, 3, 99} {
		if _, err := tickets.Ensure(ctx, id, true); err == nil {
			t.Fatalf("ticket %d accepted by permanent issuer", id)
		}
	}
	if len(items.All(ctx)) != 0 {
		t.Fatal("rejected issuance changed inventory")
	}
	now := time.Now().UnixMilli()
	items.starter = []Item{{InvenIndex: 10, Type: 19, ID: 2, Count: 1, ExpiryTime: uint64(now - 10000)}}
	if tickets.Has(ctx, 2) {
		t.Fatal("expired subscription still grants content access")
	}
	items.starter[0].ExpiryTime = uint64(now + 3600000)
	if !tickets.Has(ctx, 2) {
		t.Fatal("valid paid subscription is not recognized")
	}
	items.starter[0].ID = 1
	if tickets.Has(ctx, 1) {
		t.Fatal("permanent credential accepted an invalid expiry")
	}
	if _, err := tickets.Ensure(ctx, 1, true); err == nil {
		t.Fatal("invalid permanent credential was silently treated as owned")
	}
}

func TestPermanentCredentialBatchDeduplicatesAndRestoresItsOriginalInstance(t *testing.T) {
	ctx, items, tickets := credentialFixture(t)
	first, err := tickets.EnsureAll(ctx, []uint64{1, 1, 1})
	if err != nil {
		t.Fatal(err)
	}
	granted, _, err := wire.Bytes(first, 1)
	if err != nil || len(granted) == 0 || len(items.All(ctx)) != 1 {
		t.Fatalf("batch did not issue one native item: %x %v", first, err)
	}
	original := items.All(ctx)[0]
	if original.Count != 1 || original.InvenIndex == 0 {
		t.Fatal("issued credential has no stable inventory identity")
	}
	if again, err := tickets.Ensure(ctx, 1, true); err != nil || len(again) != 0 {
		t.Fatalf("owned credential was regranted: %x %v", again, err)
	}
	if err := items.Consume(ctx, []Item{original}); err != nil {
		t.Fatal(err)
	}
	items, err = OpenInventory(ctx, stateio.RootStore{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tickets, err = NewContentTickets(items, map[uint64]uint64{1: 1})
	if err != nil {
		t.Fatal(err)
	}
	restored, err := tickets.EnsureAll(ctx, []uint64{1, 1})
	if err != nil || !bytes.Equal(first, restored) || len(items.All(ctx)) != 1 || items.All(ctx)[0].InvenIndex != original.InvenIndex {
		t.Fatalf("saved credential did not restore its original instance: %x %v", restored, err)
	}
	if again, err := tickets.EnsureAll(ctx, []uint64{1}); err != nil || len(again) != 0 {
		t.Fatal("restored credential was duplicated", err)
	}
}

func TestPermanentCredentialRestorationRejectsOccupiedInstance(t *testing.T) {
	ctx, items, tickets := credentialFixture(t)
	if _, err := tickets.Ensure(ctx, 1, true); err != nil {
		t.Fatal(err)
	}
	next := cloneOwnedSnapshot(items.owned)
	next.Items[0].Type, next.Items[0].ID = 8, 42
	if err := items.commitOwned(ctx, next); err != nil {
		t.Fatal(err)
	}
	items.owned = next
	if _, err := tickets.Ensure(ctx, 1, true); err == nil {
		t.Fatal("credential restored over another item with the same index")
	}
	if got := items.All(ctx); len(got) != 1 || got[0].Type != 8 || got[0].ID != 42 {
		t.Fatal("failed restoration changed the occupied item")
	}
}

func TestCredentialReconciliationUsesOnlyRecordedPermanentRewards(t *testing.T) {
	ctx, items, tickets := credentialFixture(t)
	rewards := []gamedata.BattleReward{{Type: 19, ID: 1, Count: 1}, {Type: 19, ID: 3, Count: 1}, {Type: 8, ID: 42, Count: 5}}
	granted, err := items.GrantOnce(ctx, "completed-quest:items", rewards)
	if err != nil {
		t.Fatal(err)
	}
	if err := items.Consume(ctx, granted); err != nil {
		t.Fatal(err)
	}
	if err := tickets.ReconcileGrants(ctx, []string{"uncompleted-quest:items"}); err != nil || tickets.Has(ctx, 1) {
		t.Fatal("missing historical receipt inferred an unearned ticket", err)
	}
	if err := tickets.ReconcileGrants(ctx, []string{"completed-quest:items", "completed-quest:items"}); err != nil {
		t.Fatal(err)
	}
	if got := items.All(ctx); len(got) != 1 || got[0].Type != 19 || got[0].ID != 1 || got[0].Count != 1 {
		t.Fatalf("reconciliation replayed a paid pass or unrelated quest rewards: %+v", got)
	}
}

package world

import (
	"testing"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/domain/inventory"
	"bd2server/internal/server/domain/roster"
	"bd2server/internal/server/domain/world/progress"
	"bd2server/internal/server/storage/stateio"
)

func TestWorldCredentialReconciliationRequiresMatchingHistoricalOwnership(t *testing.T) {
	ctx := command.Context{State: stateio.NewMemory()}
	items, err := inventory.OpenInventory(ctx, stateio.RootStore{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tickets, err := inventory.NewContentTickets(items, map[uint64]uint64{1: 1, 2: 1, 3: 1})
	if err != nil {
		t.Fatal(err)
	}
	collection, err := roster.OpenCollectionStore(ctx, stateio.RootStore{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	state := progress.NewStore()
	s := &Service{state: state, inventory: items, collection: collection,
		storyCatalog: &gamedata.StoryCatalog{Packs: map[int]gamedata.StoryPack{
			9: {ID: 9, BuyRewards: []gamedata.Reward{{Type: 19, ID: 3, Count: 1}}},
		}}, fieldPacks: map[int]gamedata.FieldPack{}}
	s.AttachContentTickets(tickets)
	for _, grant := range []struct {
		identity string
		ticket   uint64
	}{{questRewardIdentity(9, 7, 1) + ":items", 1}, {packPurchaseIdentity(9) + ":items", 2}} {
		granted, err := items.GrantOnce(ctx, grant.identity, []gamedata.BattleReward{{Type: 19, ID: grant.ticket, Count: 1}})
		if err != nil {
			t.Fatal(err)
		}
		if err := items.Consume(ctx, granted); err != nil {
			t.Fatal(err)
		}
	}
	if err := state.ClearQuest(ctx, 7, 9, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.ReconcileContentTickets(ctx); err != nil {
		t.Fatal(err)
	}
	if tickets.Has(ctx, 1) || tickets.Has(ctx, 2) || tickets.Has(ctx, 3) {
		t.Fatal("another difficulty, missing purchase marker, or new reward table issued credentials")
	}
	if err := state.ClearQuest(ctx, 7, 9, 1); err != nil {
		t.Fatal(err)
	}
	if err := collection.RecordGrantMarker(ctx, packPurchaseIdentity(9)); err != nil {
		t.Fatal(err)
	}
	if err := s.ReconcileContentTickets(ctx); err != nil {
		t.Fatal(err)
	}
	if !tickets.Has(ctx, 1) || !tickets.Has(ctx, 2) || tickets.Has(ctx, 3) {
		t.Fatal("matching saved receipts were ignored or current-table rewards were retroactively granted")
	}
	before := len(items.All(ctx))
	if err := s.ReconcileContentTickets(ctx); err != nil || len(items.All(ctx)) != before {
		t.Fatal("repeated ownership reconciliation duplicated credentials", err)
	}
}

package gacha

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	assets "bd2server/internal/server/domain/inventory"
	"bd2server/internal/server/domain/roster"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/storage/stateio"
)

func elementService(t *testing.T) (*Service, command.Context) {
	t.Helper()
	s, ctx := selectionService(t)
	chars := map[uint64]gamedata.CharacterDesign{}
	grades := map[uint64]uint64{}
	var pool []gamedata.WeightedCostume
	for element := range uint64(5) {
		id := 500 + element
		chars[id] = gamedata.CharacterDesign{ID: id, Element: element, HP: 10, CostumeMaxLevel: 5, OverflowItemType: 20, OverflowItemCount: 10}
		grades[id] = 5
		pool = append(pool, gamedata.WeightedCostume{ID: id, Weight: 1})
	}
	var err error
	s.regular, err = gamedata.NewRegularGachaCatalog(map[uint64]gamedata.RegularGacha{
		50: {ID: 50, Count: 1, TicketOnly: true, TicketIDs: []uint64{900}, Pool: pool, Grades: grades},
		51: {ID: 51, Count: 10, TicketOnly: true, TicketIDs: []uint64{900}, Pool: pool, Grades: grades},
	}, chars)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.regular.AddGroupDesign(gamedata.GachaGroupDesign{ID: 60, GachaType: 1, GachaSubType: 2, OneTimeGachaID: 50, TenTimeGachaID: 51}, gamedata.GachaFixedDesign{}); err != nil {
		t.Fatal(err)
	}
	s.inventory, err = assets.OpenInventory(ctx, stateio.RootStore{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.inventory.InitializeItems(ctx, []assets.Item{{InvenIndex: 80, Type: 8, ID: 900, Count: 100}}); err != nil {
		t.Fatal(err)
	}
	return s, ctx
}

func elementRequest(seq, id, element, count uint64) []byte {
	req := historyBuy(seq, id)
	if count != 0 {
		ticket := wire.AppendVarint(nil, 1, 80)
		ticket = wire.AppendVarint(ticket, 2, 900)
		ticket = wire.AppendVarint(ticket, 3, 8)
		ticket = wire.AppendVarint(ticket, 4, count)
		req = wire.AppendBytes(req, 4, ticket)
	}
	if element != 0 {
		req = wire.AppendVarint(req, 5, element)
	}
	return req
}

// The readable client enum is water=0 through dark=4. Subtype 2 has no
// GameData point or fixed-counter fields and consumes one ticket per result.
func TestElementDrawUsesSelectedElementExactTicketsAndDurableReplay(t *testing.T) {
	for element := range uint64(5) {
		t.Run(fmt.Sprint(element), func(t *testing.T) {
			s, ctx := elementService(t)
			req := elementRequest(1, 51, element, 10)
			_, response, _, err := s.Handle(ctx, "/GachaBuy", req)
			if err != nil {
				t.Fatal(err)
			}
			grant, ok := s.collection.Grant(s.requestIdentity(ctx, 51, 1))
			if !ok || len(grant.ViewCostumeIDs) != 10 {
				t.Fatalf("ten-draw receipt=%+v", grant)
			}
			for _, id := range grant.ViewCostumeIDs {
				if id != 500+element {
					t.Fatalf("element %d returned costume %d", element, id)
				}
			}
			if user := s.collection.GachaUser(60); user.TotalBuyCount != 10 || user.Point != 0 {
				t.Fatalf("gacha accounting=%+v", user)
			}
			if len(grant.GachaFixed) != 0 {
				t.Fatalf("unexpected pity updates=%+v", grant.GachaFixed)
			}
			if got := s.inventory.All(ctx); len(got) != 1 || got[0].Count != 90 {
				t.Fatalf("ticket balance=%+v", got)
			}
			if got := s.wallet.Snapshot(ctx); got.FreeJewelry != 0 || got.Jewelry != 0 {
				t.Fatalf("jewelry changed=%+v", got)
			}
			_, log, _, err := s.Handle(ctx, "/GachaLog", historyQuery(0))
			if err != nil {
				t.Fatal(err)
			}
			rows := historyFields(t, log, 1)
			if len(rows) != 1 || historyNumber(t, rows[0], 4) != 10 {
				t.Fatalf("history=%x", log)
			}
			s.collection, err = roster.OpenCollectionStore(ctx, stateio.RootStore{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			s.inventory, err = assets.OpenInventory(ctx, stateio.RootStore{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, replay, _, err := s.Handle(ctx, "/GachaBuy", req)
			if err != nil || !bytes.Equal(replay, response) {
				t.Fatalf("durable replay=%x err=%v", replay, err)
			}
			if got := s.inventory.All(ctx); len(got) != 1 || got[0].Count != 90 {
				t.Fatalf("replay consumed tickets=%+v", got)
			}
			if element == 0 {
				_, explicitWater, _, err := s.Handle(ctx, "/GachaBuy", wire.AppendVarint(req, 5, 0))
				if err != nil || !bytes.Equal(explicitWater, response) {
					t.Fatalf("explicit/default water replay differs: %v", err)
				}
			}
			if _, _, _, err = s.Handle(ctx, "/GachaBuy", elementRequest(1, 51, (element+1)%5, 10)); err == nil {
				t.Fatal("same sequence accepted a different element")
			}
			splitPayment := elementRequest(1, 51, element, 5)
			ticket, _, err := wire.Bytes(splitPayment, 4)
			if err != nil {
				t.Fatal(err)
			}
			splitPayment = wire.AppendBytes(splitPayment, 4, ticket)
			if _, _, _, err = s.Handle(ctx, "/GachaBuy", splitPayment); err == nil || !strings.Contains(err.Error(), "identity conflict") {
				t.Fatalf("same sequence accepted different valid payment: %v", err)
			}
			if got := s.inventory.All(ctx); len(got) != 1 || got[0].Count != 90 {
				t.Fatalf("conflicting replay consumed tickets=%+v", got)
			}
			_, after, _, err := s.Handle(ctx, "/GachaLog", historyQuery(0))
			if err != nil || !bytes.Equal(log, after) {
				t.Fatalf("replay changed history: err=%v", err)
			}
		})
	}
}

func TestElementSingleDrawAndInsufficientRepeatedStackPayment(t *testing.T) {
	s, ctx := elementService(t)
	if _, _, _, err := s.Handle(ctx, "/GachaBuy", elementRequest(1, 50, 0, 1)); err != nil {
		t.Fatal(err)
	}
	grant, ok := s.collection.Grant(s.requestIdentity(ctx, 50, 1))
	if !ok || len(grant.ViewCostumeIDs) != 1 || grant.ViewCostumeIDs[0] != 500 {
		t.Fatalf("single draw receipt=%+v", grant)
	}
	if got := s.inventory.All(ctx); len(got) != 1 || got[0].Count != 99 {
		t.Fatalf("single draw ticket cost=%+v", got)
	}
	if err := s.inventory.Consume(ctx, []assets.Item{{InvenIndex: 80, Type: 8, ID: 900, Count: 90}}); err != nil {
		t.Fatal(err)
	}
	req := elementRequest(2, 51, 0, 5)
	ticket, _, err := wire.Bytes(req, 4)
	if err != nil {
		t.Fatal(err)
	}
	req = wire.AppendBytes(req, 4, ticket)
	if _, _, _, err = s.Handle(ctx, "/GachaBuy", req); err == nil {
		t.Fatal("two references to a nine-ticket stack paid for ten draws")
	}
	if got := s.inventory.All(ctx); len(got) != 1 || got[0].Count != 9 {
		t.Fatalf("failed payment mutated stack=%+v", got)
	}
	if user := s.collection.GachaUser(60); user.TotalBuyCount != 1 {
		t.Fatalf("failed payment granted draws=%+v", user)
	}
}

func TestElementDrawRejectsInvalidSelectionOrPaymentBeforeMutation(t *testing.T) {
	for _, tc := range []struct {
		name string
		req  []byte
	}{
		{"missing tickets", elementRequest(1, 51, 0, 0)},
		{"partial tickets", elementRequest(1, 51, 0, 9)},
		{"too many tickets", elementRequest(1, 51, 0, 11)},
		{"none element", elementRequest(1, 51, 5, 10)},
		{"invalid element", elementRequest(1, 51, 99, 10)},
		{"free buy type", wire.AppendVarint(elementRequest(1, 51, 0, 10), 3, 0)},
		{"wrong ticket", wire.AppendBytes(historyBuy(1, 50), 4, wire.AppendVarint(wire.AppendVarint(wire.AppendVarint(wire.AppendVarint(nil, 1, 80), 2, 901), 3, 8), 4, 1))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, ctx := elementService(t)
			if _, _, _, err := s.Handle(ctx, "/GachaBuy", tc.req); err == nil {
				t.Fatal("invalid draw accepted")
			}
			if got := s.inventory.All(ctx); len(got) != 1 || got[0].Count != 100 {
				t.Fatalf("rejected request consumed tickets=%+v", got)
			}
			if got := s.collection.GachaUser(60); got.TotalBuyCount != 0 || got.Point != 0 {
				t.Fatalf("rejected draw updated accounting=%+v", got)
			}
			if _, ok := s.collection.Grant(s.requestIdentity(ctx, 51, 1)); ok {
				t.Fatal("rejected draw granted rewards")
			}
		})
	}
}

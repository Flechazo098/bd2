package commerce

import (
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	assets "bd2server/internal/server/domain/inventory"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/storage/stateio"
	"bytes"
	"fmt"
	"reflect"
	"testing"
	"time"
)

type customPackageBase struct {
	calls          int
	costs, rewards []gamedata.Reward
}

func (e *customPackageBase) Apply(_ command.Context, _ string, costs, rewards []gamedata.Reward) ([]byte, error) {
	e.calls++
	e.costs = append(e.costs, costs...)
	e.rewards = append(e.rewards, rewards...)
	return wire.AppendVarint(nil, 2, uint64(e.calls)), nil
}

type customPackageGraph struct{}

func (customPackageGraph) ResolveGranted(r []gamedata.BattleReward) ([]gamedata.BattleReward, error) {
	return r, nil
}
func (customPackageGraph) ResolveDelivery([]gamedata.BattleReward) (gamedata.CashDelivery, error) {
	return gamedata.CashDelivery{}, fmt.Errorf("test: custom package must not resolve the unselected product box")
}
func (customPackageGraph) ResolveSelectedDelivery(r []gamedata.BattleReward) (gamedata.CashDelivery, error) {
	return gamedata.CashDelivery{Direct: r}, nil
}

type customPackageMail struct {
	templates []uint64
	rewards   []gamedata.Reward
}

func (m *customPackageMail) IssueCashOnce(_ command.Context, _ string, template uint64, rewards []gamedata.Reward, _ time.Time) error {
	m.templates = append(m.templates, template)
	m.rewards = append(m.rewards, rewards...)
	return nil
}

// These synthetic IDs exercise the client contract; current 2.40.16 GameData
// has no CustomPackageTable rows. CashShopBuyPopupUI uses the first fixed
// reward and a 1-based chosen index; ChoicePopupUI also saves partial lists.
func customPackageFixture(t *testing.T) (*Service, command.Context, *customPackageBase, *customPackageMail) {
	t.Helper()
	ctx := command.Context{Identity: command.Identity{SessionID: "custom-test"}, State: stateio.NewMemory()}
	key := gamedata.CashProductKey{GroupID: 71, ProductID: 72, SaleGroup: 3}
	catalog := &Catalog{designs: map[gamedata.CashProductKey]gamedata.CashProductDesign{key: {Key: key, PriceType: 3, PriceCount: 7}}, custom: []gamedata.CustomPackageSlot{
		{GroupID: 71, ProductID: 72, SlotID: 1, SlotType: 1, Rewards: []gamedata.CustomPackageReward{{Reward: gamedata.Reward{Type: 4, Count: 10}}}},
		{GroupID: 71, ProductID: 72, SlotID: 2, SlotType: 2, Rewards: []gamedata.CustomPackageReward{{Reward: gamedata.Reward{Type: 17, ID: 91, Count: 20}, MailID: 8}, {Reward: gamedata.Reward{Type: 17, ID: 92, Count: 30}, MailID: 8}}},
	}}
	base := &customPackageBase{}
	mail := &customPackageMail{}
	items, err := assets.OpenInventory(ctx, stateio.RootStore{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	economy, err := NewEntitlementEconomy(ctx, stateio.RootStore{}, base, customPackageGraph{}, items, &gamedata.CashEntitlementDesign{})
	if err != nil {
		t.Fatal(err)
	}
	if err = economy.AttachCashMail(mail); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(ctx, catalog, stateio.RootStore{}, economy)
	if err != nil {
		t.Fatal(err)
	}
	return service, ctx, base, mail
}
func customSaveRequest(seq, index uint64) []byte {
	request := wire.AppendVarint(nil, 1, seq)
	request = wire.AppendVarint(request, 2, 71)
	request = wire.AppendVarint(request, 3, 72)
	request = wire.AppendVarint(request, 4, 3)
	if index > 0 {
		request = wire.AppendBytes(request, 5, wire.AppendVarint(wire.AppendVarint(nil, 1, 2), 2, index))
	}
	return request
}
func customBuyRequest(seq uint64) []byte {
	line := wire.AppendVarint(wire.AppendVarint(wire.AppendVarint(nil, 1, 72), 2, 3), 3, 2)
	return wire.AppendBytes(wire.AppendVarint(wire.AppendVarint(nil, 1, seq), 3, 71), 4, line)
}
func assertCustomSelection(t *testing.T, response []byte, index uint64) {
	t.Helper()
	entry, found, err := wire.Bytes(response, 1)
	if err != nil || !found {
		t.Fatalf("missing package selection: %x, %v", response, err)
	}
	for i, want := range []uint64{71, 72, 3} {
		if got, _, err := wire.Varint(entry, i+1); err != nil || got != want {
			t.Fatalf("package key field %d: got %d want %d, %v", i+1, got, want, err)
		}
	}
	choice, found, err := wire.Bytes(entry, 4)
	if err != nil || !found {
		t.Fatalf("missing chosen slot: %x, %v", entry, err)
	}
	for i, want := range []uint64{2, index} {
		if got, _, err := wire.Varint(choice, i+1); err != nil || got != want {
			t.Fatalf("selected slot field %d: got %d want %d, %v", i+1, got, want, err)
		}
	}
}
func TestCustomPackageSelectionPersistsAndPurchaseDeliversOnlySelectedRewardsOnce(t *testing.T) {
	s, ctx, base, mail := customPackageFixture(t)
	save := customSaveRequest(1, 2)
	code, reply, handled, err := s.Handle(ctx, "/CustomPackageSelectionSave", save)
	if err != nil || !handled || code != 689 {
		t.Fatalf("save: code=%d handled=%v err=%v", code, handled, err)
	}
	s, err = NewService(ctx, s.catalog, s.store, s.economy)
	if err != nil {
		t.Fatal(err)
	}
	code, info, handled, err := s.Handle(ctx, "/CustomPackageSelectionInfo", wire.AppendVarint(nil, 1, 2))
	if err != nil || !handled || code != 688 || !bytes.Equal(info, reply) {
		t.Fatalf("reopened selection: code=%d handled=%v info=%x saved=%x err=%v", code, handled, info, reply, err)
	}
	assertCustomSelection(t, info, 2)
	request := customBuyRequest(3)
	code, bought, handled, err := s.Handle(ctx, "/CashShopBuy", request)
	if err != nil || !handled || code != 61 {
		t.Fatalf("buy: code=%d handled=%v err=%v", code, handled, err)
	}
	if !reflect.DeepEqual(base.costs, []gamedata.Reward{{Type: 3, Count: 14}}) || !reflect.DeepEqual(base.rewards, []gamedata.Reward{{Type: 4, Count: 20}}) {
		t.Fatalf("debit/fixed grant: costs=%v rewards=%v", base.costs, base.rewards)
	}
	if !reflect.DeepEqual(mail.templates, []uint64{8}) || !reflect.DeepEqual(mail.rewards, []gamedata.Reward{{Type: 17, ID: 92, Count: 60}}) {
		t.Fatalf("selected mail: templates=%v rewards=%v", mail.templates, mail.rewards)
	}
	if _, _, _, err = s.Handle(ctx, "/CustomPackageSelectionSave", customSaveRequest(4, 1)); err != nil {
		t.Fatal(err)
	}
	s, err = NewService(ctx, s.catalog, s.store, s.economy)
	if err != nil {
		t.Fatal(err)
	}
	_, replayed, _, err := s.Handle(ctx, "/CashShopBuy", request)
	if err != nil || !bytes.Equal(replayed, bought) || base.calls != 1 || len(mail.templates) != 1 {
		t.Fatalf("purchase replay after reselection: calls=%d mails=%d err=%v", base.calls, len(mail.templates), err)
	}
	_, _, _, err = s.Handle(ctx, "/CustomPackageSelectionSave", customSaveRequest(1, 1))
	if err == nil {
		t.Fatal("conflicting selection sequence accepted")
	}
}

func TestCustomPackagePartialSelectionCannotPurchaseAndInvalidSelectionsDoNotReplaceSavedChoice(t *testing.T) {
	s, ctx, base, mail := customPackageFixture(t)
	if _, _, _, err := s.Handle(ctx, "/CustomPackageSelectionSave", customSaveRequest(1, 0)); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.Handle(ctx, "/CashShopBuy", customBuyRequest(2)); err == nil {
		t.Fatal("incomplete selection purchased")
	}
	if base.calls != 0 || len(mail.templates) != 0 {
		t.Fatal("incomplete selection charged or mailed rewards")
	}
	if _, _, _, err := s.Handle(ctx, "/CustomPackageSelectionSave", customSaveRequest(3, 2)); err != nil {
		t.Fatal(err)
	}
	_, before, _, err := s.Handle(ctx, "/CustomPackageSelectionInfo", wire.AppendVarint(nil, 1, 4))
	if err != nil {
		t.Fatal(err)
	}
	assertCustomSelection(t, before, 2)
	for _, request := range [][]byte{
		customSaveRequest(5, 3),
		wire.AppendBytes(customSaveRequest(6, 1), 5, wire.AppendVarint(wire.AppendVarint(nil, 1, 2), 2, 2)),
		wire.AppendBytes(customSaveRequest(7, 0), 5, wire.AppendVarint(wire.AppendVarint(nil, 1, 1), 2, 1)),
		wire.AppendBytes(customSaveRequest(8, 0), 5, wire.AppendVarint(wire.AppendVarint(nil, 1, 99), 2, 1)),
	} {
		if _, _, _, err = s.Handle(ctx, "/CustomPackageSelectionSave", request); err == nil {
			t.Fatalf("invalid selection accepted: %x", request)
		}
		_, after, _, err := s.Handle(ctx, "/CustomPackageSelectionInfo", wire.AppendVarint(nil, 1, 9))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("invalid save replaced valid selection: err=%v", err)
		}
	}
}

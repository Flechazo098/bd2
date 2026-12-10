//go:build integration

package app

import (
	"bytes"
	"context"
	"testing"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

// Current GameData's SkyWay normal goblin and fire dispatches each cost six AP;
// their rewards are the same six encounters covered by skyway_integration_test.
func TestHuntDispatchMultiSettlesBothAPPoolsAtomicallyAndReplaysAfterReopen(t *testing.T) {
	s := newSkyWayPlayerScenario(t)
	entry := func(id, count uint64) []byte {
		b := wire.AppendVarint(nil, 1, 2)
		b = wire.AppendVarint(b, 2, id)
		return wire.AppendVarint(b, 3, count)
	}
	multi := func(rows ...[]byte) []byte {
		b := s.request()
		for _, row := range rows {
			b = wire.AppendBytes(b, 2, row)
		}
		return b
	}
	s.call(t, "/SkyWayEnter", s.request(3004, 1, 10, 0))
	for _, monster := range []uint64{2001, 2002, 2003, 2004, 2006, 2005} {
		s.battle(t, monster, 9, 1)
	}
	before := s.assets(t)
	s.reject(t, "/HuntDispatchMulti", multi(entry(1, 2), entry(7, 2)))
	if s.assets(t) != before {
		t.Fatal("an ineligible later entry partially settled the first dispatch")
	}
	s.call(t, "/SkyWayEnter", s.request(3004, 3, 30, 0))
	for _, monster := range []uint64{4001, 4002, 4003, 4004, 4006, 4005} {
		s.battle(t, monster, 11, 1)
	}
	before = s.assets(t)
	request := multi(entry(1, 2), entry(7, 2))
	reply := s.call(t, "/HuntDispatchMulti", request)
	want := before
	want.gold += 26000
	want.rice -= 12
	want.torch -= 12
	want.crystal += 24
	if after := s.assets(t); after != want || len(appRows(reply, 1)) != 1 {
		t.Fatalf("multi dispatch assets %+v want %+v, reply %x", after, want, reply)
	}
	s.reject(t, "/HuntDispatchMulti", multi(entry(7, 1), entry(7, 1)))
	if s.assets(t) != want {
		t.Fatal("duplicate dispatch entries changed assets")
	}
	s.reopen(t)
	// Change the outer command identity to exercise the domain receipt itself.
	replayCommand := registryCommand(s.account, "multi-after-reopen", "/HuntDispatchMulti", request)
	replayCommand.Identity.SessionID = "skyway-client"
	replayed, err := s.owner.Execute(context.Background(), replayCommand)
	if err != nil || len(replayed.Responses) != 1 || !bytes.Equal(replayed.Responses[0].Body, reply) || s.assets(t) != want {
		t.Fatalf("persisted dispatch receipt replay changed assets or response: %v", err)
	}
	conflict := wire.AppendVarint(append([]byte(nil), request...), 3, 1)
	s.reject(t, "/HuntDispatchMulti", conflict)
	if s.assets(t) != want {
		t.Fatal("sequence conflict changed assets")
	}
	tx, err := s.owner.repository.BeginCommand(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	ctx := command.Context{Identity: command.Identity{AccountID: s.account, SessionID: "skyway-client"}, State: tx, InstanceIDs: s.factory.instanceIDs()}
	if _, err = s.owner.assembly.eventEconomy.Apply(ctx, "multi-bonus-torches", []gamedata.Reward{{Type: 32, Count: want.torch}}, []gamedata.Reward{{Type: 33, Count: 20}}); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	want.torch = 20
	freeOnly := wire.AppendVarint(multi(entry(7, 2)), 3, 1)
	s.reject(t, "/HuntDispatchMulti", freeOnly)
	if s.assets(t) != want {
		t.Fatal("free-only torch dispatch consumed bonus torches or granted rewards")
	}
	s.call(t, "/HuntDispatchMulti", multi(entry(7, 2)))
	want.torch -= 12
	want.crystal += 24
	if s.assets(t) != want {
		t.Fatal("bonus torch dispatch charged free torches or lost rewards")
	}
	read, err := s.owner.repository.BeginCommand(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = read.Rollback() }()
	ctx.State = read
	currencies, err := s.owner.assembly.eventEconomy.AdditionalCurrencies(ctx)
	if err != nil || currencies[36] != 0 || currencies[37] != 8 {
		t.Fatalf("torch balances free=%d bonus=%d, want 0 and 8, error=%v", currencies[36], currencies[37], err)
	}
}

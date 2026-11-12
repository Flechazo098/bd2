//go:build integration

package app

import (
	"bytes"
	"context"
	"testing"

	"bd2server/internal/server/domain/battle"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/storage/outbox"
)

func recordBytes(body []byte, field int) []byte {
	v, _, _ := wire.Bytes(body, field)
	return v
}

func recordCodeEvents(t *testing.T, g *puzzleGameplay) []outbox.Pending {
	t.Helper()
	tx, err := g.owner.repository.BeginCommand(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	pending, err := outbox.Read(tx, 128)
	if err != nil {
		t.Fatal(err)
	}
	var out []outbox.Pending
	for _, event := range pending {
		if event.Envelope.Event.Topic == battle.RecordCodeTopic {
			out = append(out, event)
		}
	}
	return out
}

// A 2.38.11 record code shares the owner's saved boss record with any player
// until the owner deletes it; a new save needs a new code while older codes
// keep the snapshot they shared.
func TestBattleRecordCodesShareSnapshotsAcrossAccounts(t *testing.T) {
	factory, accounts := newIntegrationFactory(t)
	shared, err := openSharedRuntime(context.Background(), factory.options, factory.design)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shared.store.Close() })
	factory.shared, factory.pvpSource = shared, shared.pvp
	a := newSquareGameplay(t, factory, accounts[0])
	b := newSquareGameplay(t, factory, accounts[1])
	stage := wire.AppendVarint(wire.AppendVarint(nil, 2, 8), 3, 10001)
	char := wire.AppendVarint(nil, 1, 300)
	history := wire.AppendBytes(nil, 1, wire.AppendBytes(wire.AppendVarint(nil, 1, 1), 2, char))
	turn := wire.AppendBytes(wire.AppendVarint(nil, 1, 1), 2, wire.AppendVarint(nil, 1, 300))
	history = wire.AppendBytes(history, 2, wire.AppendBytes(wire.AppendVarint(nil, 1, 1), 2, turn))
	a.call("/BattleRecordSave", wire.AppendVarint(wire.AppendBytes(append([]byte(nil), stage...), 4, history), 5, 900))
	created := a.call("/BattleRecordCodeCreate", stage)
	code, _, _ := wire.Bytes(created, 1)
	if len(code) == 0 || !bytes.Equal(recordBytes(a.call("/BattleRecordCodeCreate", stage), 1), code) {
		t.Fatalf("record code create %x was not stable", created)
	}
	info := a.call("/BattleRecordInfo", stage)
	if !bytes.Equal(recordBytes(info, 5), code) || len(appRows(info, 6)) != 1 || appValue(info, 100) != 0 {
		t.Fatalf("own record did not list its code: %x", info)
	}
	lookup := wire.AppendString(append([]byte(nil), stage...), 4, string(code))
	if found := b.call("/BattleRecordCodeInfo", lookup); len(recordBytes(found, 4)) != 0 {
		t.Fatal("code resolved before its publication was delivered")
	}
	for _, event := range recordCodeEvents(t, a) {
		if err = shared.Consume(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}
	found := b.call("/BattleRecordCodeInfo", lookup)
	if !bytes.Equal(recordBytes(found, 3), code) || !bytes.Equal(recordBytes(found, 4), history) || appValue(found, 5) != 900 {
		t.Fatalf("other player could not load the shared record: %x", found)
	}
	elsewhere := wire.AppendString(wire.AppendVarint(wire.AppendVarint(nil, 2, 23), 3, 97000), 4, string(code))
	if len(recordBytes(b.call("/BattleRecordCodeInfo", elsewhere), 4)) != 0 {
		t.Fatal("code resolved for another stage")
	}
	a.call("/BattleRecordSave", wire.AppendVarint(wire.AppendBytes(append([]byte(nil), stage...), 4, history), 5, 800))
	if info = a.call("/BattleRecordInfo", stage); len(recordBytes(info, 5)) != 0 || len(appRows(info, 6)) != 1 {
		t.Fatalf("new save kept the previous record's code: %x", info)
	}
	a.call("/BattleRecordCodeHistoryDelete", lookup)
	if info = a.call("/BattleRecordInfo", stage); len(appRows(info, 6)) != 0 {
		t.Fatal("deleted code stayed in history")
	}
	for _, event := range recordCodeEvents(t, a) {
		if err = shared.Consume(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}
	if len(recordBytes(b.call("/BattleRecordCodeInfo", lookup), 4)) != 0 {
		t.Fatal("deleted code still resolves")
	}
}

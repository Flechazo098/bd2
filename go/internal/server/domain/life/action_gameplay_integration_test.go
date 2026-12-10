//go:build integration

package life_test

import (
	"bytes"
	"sort"
	"testing"
	"time"

	"bd2server/internal/common/versionconfig"
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/protocol/wire"
)

// The installed current catalog exercises the real spawn/drop/option lists.
// Expected payouts count only issued reward IDs plus the first-clear table;
// static facts are separately inspected with tools/python/gamedata_db.py.
func TestCurrentLifeActionIssuedLootFirstClearAndReconnect(t *testing.T) {
	versions, err := versionconfig.Find()
	if err != nil {
		t.Fatal(err)
	}
	design, err := gamedata.LoadLifeCatalog(versions.Resolve("data/resources/GameData"), versions.GameDataVersion)
	if err != nil {
		t.Fatal(err)
	}
	g := scenario(t)
	g.d = design
	g.reopen()
	var worlds []uint64
	for k := range design.Tables["LifeWorldTable"] {
		worlds = append(worlds, k[0])
	}
	sort.Slice(worlds, func(i, j int) bool { return worlds[i] < worlds[j] })
	g.call("/LifeWorldChoice", proto(2, worlds[0]))
	info := g.call("/LifeActionInfo", nil)
	character := scalar(t, nested(t, info, 10), 2)
	var stages []uint64
	for k := range design.Tables["LifeActionStageTable"] {
		stages = append(stages, k[0])
	}
	sort.Slice(stages, func(i, j int) bool { return stages[i] < stages[j] })
	req := wire.AppendString(proto(2, stages[0], 3, character), 4, "current-catalog-action")
	battle := nested(t, g.call("/LifeActionBattleEnter", req), 1)
	battleID := scalar(t, battle, 1)
	if len(repeated(t, battle, 5)) == 0 {
		t.Fatal("current stage returned no spawns")
	}
	mana, artifacts := uint64(0), uint64(0)
	for _, spawn := range repeated(t, battle, 5) {
		for _, reward := range repeated(t, spawn, 3) {
			switch scalar(t, reward, 2) {
			case 73:
				mana += scalar(t, reward, 4)
			case 74:
				artifacts++
				if len(nested(t, reward, 5)) == 0 {
					t.Fatal("issued artifact lacks main option")
				}
			}
		}
	}
	first := design.Row("LifeActionStageTable", stages[0])
	types, counts := plainInts(t, first, 3), plainInts(t, first, 1)
	for i, typ := range types {
		if typ == 73 {
			mana += counts[i]
		}
	}
	if artifacts == 0 {
		t.Fatal("deterministic low samples did not exercise artifact issuance")
	}
	g.now = g.now.Add(time.Second)
	end := g.call("/LifeActionBattleEnd", child(proto(3, battleID), 2, actionRecord(t, battle, true)))
	settled := nested(t, end, 1)
	status := actionStatus(g)
	if scalar(t, status, 1) != mana || scalar(t, status, 2) != artifacts {
		t.Fatalf("current issued manifest settlement got %x, expected mana=%d artifacts=%d", status, mana, artifacts)
	}
	g.ctx.SessionID = "catalog-reconnect"
	g.reopen()
	replay := g.call("/LifeActionAbortedReward", proto(4, battleID))
	if scalar(t, replay, 3) != 1 || !bytes.Equal(nested(t, replay, 2), settled) {
		t.Fatal("reconnect did not return the original settlement")
	}
	if scalar(t, actionStatus(g), 1) != mana {
		t.Fatal("reconnect replay changed mana")
	}
}

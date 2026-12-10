package life_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/life"
	"bd2server/internal/server/protocol/wire"
)

// A deliberately small economy makes settlement replay and inventory overflow
// observable. Protocol/default-level rules are from the 2.40.16 extracted Proto,
// LifeActionPacket, and AvatarActionArtifactUpgradeUI; prices are fixture values.
func actionScenario(t *testing.T) *game {
	g := scenario(t)
	tables := map[string][][]byte{}
	for table, rows := range g.d.Tables {
		for _, raw := range rows {
			tables[table] = append(tables[table], raw)
		}
	}
	tables["LifeActionDefaultTable"] = [][]byte{proto(24, 3, 32, 3600)}
	tables["LifeActionCharTable"] = [][]byte{proto(8, 11), proto(8, 12), proto(8, 98, 16, 1), proto(8, 99, 16, 2)}
	tables["LifeActionCharSkillGroupTable"] = [][]byte{proto(3, 11, 4, 100), proto(3, 12, 4, 200)}
	tables["LifeActionSkillTable"] = [][]byte{proto(3, 100, 4, 1, 8, 100, 10, 73), proto(3, 100, 4, 2, 8, 200, 10, 73)}
	tables["LifeActionStageTable"] = [][]byte{proto(6, 1, 1, 500, 2, 0, 3, 73), proto(6, 2)}
	tables["LifeActionArtifactTable"] = [][]byte{proto(6, 111, 1, 2, 3, 1, 4, 1, 9, 1, 10, 10, 11, 1, 12, 1, 2, 201)}
	tables["LifeActionArtifactOptionTable"] = [][]byte{wire.AppendDouble(wire.AppendDouble(proto(3, 1, 5, 1, 7, 2), 2, 100), 8, 10)}
	tables["LifeActionArtifactGrowthTable"] = [][]byte{proto(1, 1, 2, 1, 3, 2, 4, 501, 5, 66, 6, 50, 8, 73)}
	tables["LifeActionArtifactSplitTable"] = [][]byte{proto(1, 1, 2, 100, 4, 73)}
	tables["LifeActionArtifactCombineTable"] = [][]byte{wire.AppendDouble(proto(8, 1, 1, 250, 3, 73, 4, 1, 4, 1, 4, 1), 5, 1)}
	tables["LifeActionBuffTable"] = [][]byte{wire.AppendDouble(proto(4, 201, 5, 1), 6, 5)}
	tables["LifeActionDropItemPoolTable"] = [][]byte{
		wire.AppendDouble(child(proto(2, 1, 3, 1, 4, 100, 5, 0, 7, 73), 6, []byte{0, 0, 200, 66}), 1, 100),
		wire.AppendDouble(child(proto(2, 1, 3, 2, 4, 1, 5, 111, 7, 74), 6, []byte{0, 0, 200, 66}), 1, 100),
	}
	for i := uint64(1); i <= 4; i++ {
		monster := uint64(99)
		if i == 1 {
			monster = 98
		}
		tables["LifeActionSpawnTable"] = append(tables["LifeActionSpawnTable"], child(proto(2, i, 5, i, 7, 1, 3, monster, 1, 1), 4, []byte{0, 0, 200, 66}))
	}
	var err error
	g.d, err = gamedata.NewLifeCatalog(tables)
	if err != nil {
		t.Fatal(err)
	}
	g.reopen()
	g.call("/LifeWorldChoice", proto(2, 91))
	return g
}
func actionRecord(t *testing.T, battle []byte, boss bool) []byte {
	t.Helper()
	record := proto(6, 1000)
	if boss {
		record = append(record, proto(4, 1, 5, 900)...)
	}
	for _, spawn := range repeated(t, battle, 5) {
		for _, reward := range repeated(t, spawn, 3) {
			key := nested(t, reward, 1)
			record = child(record, 7, key)
		}
	}
	return record
}
func actionEnter(g *game, key string) []byte {
	return nested(g.t, g.call("/LifeActionBattleEnter", wire.AppendString(proto(2, 1, 3, 11), 4, key)), 1)
}
func actionStatus(g *game) []byte      { return nested(g.t, g.call("/LifeActionInfo", nil), 5) }
func actionArtifacts(g *game) [][]byte { return repeated(g.t, g.call("/LifeActionInfo", nil), 11) }

func TestLifeActionSettlementEquipmentEconomyAndOverflow(t *testing.T) {
	g := actionScenario(t)
	g.fund("upgrade-material", 0, 2)
	battle := actionEnter(g, "first")
	id := scalar(t, battle, 1)
	g.now = g.now.Add(time.Second)
	end := g.call("/LifeActionBattleEnd", child(proto(3, id), 2, actionRecord(t, battle, true)))
	if scalar(t, nested(t, end, 1), 5) != 1 {
		t.Fatal("first clear was not claimed")
	}
	status := actionStatus(g)
	if scalar(t, status, 1) != 900 || scalar(t, status, 2) != 4 || scalar(t, status, 3) != 3 {
		t.Fatalf("settlement must pay drops plus first clear and retain excess artifacts: %x", status)
	}
	if _, err := g.request("/LifeActionBattleEnter", wire.AppendString(proto(2, 1, 3, 11), 4, "full")); !errors.Is(err, life.ErrInvalid) {
		t.Fatalf("full inventory entry: %v", err)
	}
	artifacts := actionArtifacts(g)
	first := scalar(t, nested(t, artifacts[0], 1), 1)
	second := scalar(t, nested(t, artifacts[1], 1), 1)
	if len(artifacts) != 4 {
		t.Fatalf("expected four artifacts including the overflow, got %d", len(artifacts))
	}
	oldestOverflow := scalar(t, nested(t, artifacts[3], 1), 1)
	if scalar(t, nested(t, artifacts[0], 1), 4) != 0 {
		t.Fatal("new artifact must start at enhancement +0")
	}
	g.call("/LifeActionSkillUpgrade", proto(2, 11, 3, 100))
	upgraded := nested(t, g.call("/LifeActionArtifactUpgrade", proto(2, first, 3, 1)), 1)
	if scalar(t, nested(t, upgraded, 1), 4) != 1 || scalar(t, actionStatus(g), 1) != 750 {
		t.Fatal("skill uses current cost; artifact uses next enhancement cost")
	}
	info := g.call("/LifeInfo", nil)
	if len(repeated(t, info, 3)) != 0 {
		t.Fatal("artifact enhancement did not consume the two fixture materials")
	}
	g.call("/LifeActionArtifactEquip", proto(2, first, 3, 11))
	g.call("/LifeActionArtifactEquip", proto(2, second, 3, 12))
	swapped := g.call("/LifeActionArtifactSwap", proto(2, first, 2, second))
	if len(repeated(t, swapped, 1)) != 2 {
		t.Fatal("swap must update both characters")
	}
	wantOwners := map[uint64]uint64{11: second, 12: first}
	for _, character := range repeated(t, swapped, 1) {
		id := scalar(t, character, 1)
		want, found := wantOwners[id]
		equipped := repeated(t, character, 3)
		if !found || len(equipped) != 1 || scalar(t, nested(t, equipped[0], 1), 1) != want {
			t.Fatal("swap did not exchange artifact ownership")
		}
		delete(wantOwners, id)
	}
	g.call("/LifeActionArtifactUnequip", proto(2, first))
	g.call("/LifeActionArtifactUnequip", proto(2, second))
	g.call("/LifeActionArtifactLock", proto(2, first, 3, 1))
	before := g.call("/LifeActionInfo", nil)
	if _, err := g.request("/LifeActionArtifactSplit", proto(2, first)); !errors.Is(err, life.ErrInvalid) {
		t.Fatalf("locked split: %v", err)
	}
	if !bytes.Equal(before, g.call("/LifeActionInfo", nil)) {
		t.Fatal("rejected split changed progress")
	}
	g.call("/LifeActionArtifactLock", proto(2, first))
	split := g.call("/LifeActionArtifactSplit", proto(2, first))
	if oldestOverflow == 0 || scalar(t, split, 5) != oldestOverflow || scalar(t, actionStatus(g), 3) != 3 {
		t.Fatal("free slot must activate the oldest overflow artifact")
	}
	var combine []byte
	for _, a := range actionArtifacts(g) {
		combine = append(combine, proto(2, scalar(t, nested(t, a, 1), 1))...)
	}
	g.call("/LifeActionArtifactCombine", combine)
	status = actionStatus(g)
	if scalar(t, status, 1) != 600 || scalar(t, status, 2) != 1 {
		t.Fatalf("split and combine balances differ: %x", status)
	}
	g.ctx.SessionID = "relogin"
	g.reopen()
	if scalar(t, actionStatus(g), 1) != 600 {
		t.Fatal("action progress did not survive reopen")
	}
	management := nested(t, g.call("/LifeActionInfo", nil), 10)
	if len(repeated(t, management, 4)) != 1 {
		t.Fatal("collection buff must persist through splitting its original artifact")
	}
	duplicate := g.call("/LifeActionAbortedReward", proto(4, id))
	if scalar(t, duplicate, 3) != 1 || scalar(t, actionStatus(g), 1) != 600 {
		t.Fatal("settlement replay paid a second time")
	}
	replay := g.call("/LifeActionBattleEnter", wire.AppendString(proto(2, 1, 3, 11), 4, "first"))
	if scalar(t, replay, 2) != 1 || !bytes.Equal(nested(t, replay, 1), battle) {
		t.Fatal("enter identity was not replayed across sessions")
	}
	battle = actionEnter(g, "second")
	g.now = g.now.Add(time.Second)
	g.call("/LifeActionBattleEnd", child(proto(3, scalar(t, battle, 1)), 2, actionRecord(t, battle, true)))
	if scalar(t, actionStatus(g), 1) != 1000 {
		t.Fatal("repeat clear paid the first clear again")
	}
}

func TestLifeActionRejectsUnissuedRewardsAndPreservesPendingBattle(t *testing.T) {
	g := actionScenario(t)
	if _, err := g.request("/LifeActionBattleEnter", wire.AppendString(proto(2, 2, 3, 11), 4, "locked")); !errors.Is(err, life.ErrInvalid) {
		t.Fatalf("locked stage: %v", err)
	}
	battle := actionEnter(g, "pending")
	id := scalar(t, battle, 1)
	before := g.call("/LifeActionInfo", nil)
	for _, record := range [][]byte{
		child(proto(6, 1000), 7, []byte("unissued")),
		child(child(proto(4, 1, 5, 900, 6, 1000), 7, nested(t, repeated(t, repeated(t, battle, 5)[0], 3)[0], 1)), 7, nested(t, repeated(t, repeated(t, battle, 5)[0], 3)[0], 1)),
		proto(4, 1, 5, 2000, 6, 1000), proto(6, 6000),
	} {
		if _, err := g.request("/LifeActionBattleEnd", child(proto(3, id), 2, record)); !errors.Is(err, life.ErrInvalid) {
			t.Fatalf("invalid record accepted: %x (%v)", record, err)
		}
		if !bytes.Equal(before, g.call("/LifeActionInfo", nil)) {
			t.Fatal("invalid record partially settled")
		}
	}
	g.ctx.SessionID = "resume"
	g.reopen()
	resumed := g.call("/LifeActionInfo", proto(2, id))
	if !bytes.Equal(nested(t, resumed, 2), battle) {
		t.Fatal("pending spawn manifest changed on relog")
	}
	g.call("/LifeActionAbortedReward", proto(4, id))
	if scalar(t, actionStatus(g), 1) != 0 || scalar(t, g.call("/LifeActionInfo", nil), 1) != 0 {
		t.Fatal("forfeiting without a record invented rewards or left battle pending")
	}
	battle = actionEnter(g, "partial-forfeit")
	g.now = g.now.Add(time.Second)
	record := proto(6, 1000)
	for _, reward := range repeated(t, repeated(t, battle, 5)[0], 3) {
		record = child(record, 7, nested(t, reward, 1))
	}
	g.call("/LifeActionAbortedReward", child(proto(4, scalar(t, battle, 1)), 3, record))
	status := actionStatus(g)
	if scalar(t, status, 1) != 100 || scalar(t, status, 2) != 1 {
		t.Fatal("forfeit must preserve collected ordinary monster loot without a first-clear bonus")
	}
	for _, stage := range repeated(t, g.call("/LifeActionInfo", nil), 4) {
		if scalar(t, stage, 2) != 0 || scalar(t, stage, 3) != 0 {
			t.Fatal("forfeit unlocked stage progression")
		}
	}
}

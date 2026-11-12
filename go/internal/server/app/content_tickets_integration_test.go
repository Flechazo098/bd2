//go:build integration

package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
)

func TestContentOpenKeepsNativePrerequisitesReplayAndCompletionIntegrity(t *testing.T) {
	g := profileGameplay(t)
	rules := g.owner.assembly.design.contentOpeningDesign
	request := appScalar(2, 1)
	g.execute(g.request("/ContentOpen", request), true)
	if g.itemCount(19, rules.Completion.TicketID) != 0 {
		t.Fatal("missing prerequisite still issued the completion credential")
	}
	profileGrant(g, gamedata.Reward{Type: 19, ID: rules.Prerequisite.TicketID, Count: 1})
	claim := g.request("/ContentOpen", request)
	response := g.execute(claim, false)
	var returned uint64
	for _, bundle := range appRows(response, 1) {
		for _, item := range appRows(bundle, 1) {
			if appValue(item, 3) == 19 && appValue(item, 2) == rules.Completion.TicketID {
				returned += appValue(item, 4)
			}
		}
	}
	if returned != 1 || g.itemCount(19, rules.Completion.TicketID) != 1 {
		t.Fatal("native ContentOpen response did not deliver exactly one completion credential")
	}
	g.reopen()
	if replay := g.execute(claim, false); !bytes.Equal(replay, response) || g.itemCount(19, rules.Completion.TicketID) != 1 {
		t.Fatal("ContentOpen retry changed its receipt or duplicated the ticket")
	}
	inventorySetup(t, g, func(ctx command.Context, p *playerAssembly) {
		items, err := p.ownedItems.SelectMutable(ctx, 19, rules.Completion.TicketID, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.ownedItems.Consume(ctx, items); err != nil {
			t.Fatal(err)
		}
		if _, err := p.ownedItems.GrantOnce(ctx, "invalid-completion-fixture", []gamedata.BattleReward{{Type: 19, ID: rules.Completion.TicketID, Count: 2}}); err != nil {
			t.Fatal(err)
		}
	})
	g.execute(g.request("/ContentOpen", request), true)
	if g.itemCount(19, rules.Completion.TicketID) != 2 {
		t.Fatal("invalid completion credential was rewritten during rejection")
	}
}

func TestContentOpenCredentialAndReceiptRollBackWithAccountBatch(t *testing.T) {
	g := profileGameplay(t)
	rules := g.owner.assembly.design.contentOpeningDesign
	profileGrant(g, gamedata.Reward{Type: 19, ID: rules.Prerequisite.TicketID, Count: 1})
	claim := g.request("/ContentOpen", appScalar(2, 1))
	invalid := g.request("/ItemDump", appMessage(2, inventoryItem(999999999, 1, 8, 1)))
	batch := claim
	batch.Requests = append(batch.Requests, invalid.Requests...)
	if failed := g.execute(batch, true); !bytes.Contains(failed, []byte("/ItemDump")) {
		t.Fatalf("batch did not reach the failing operation after ContentOpen: %s", failed)
	}
	g.reopen()
	if g.itemCount(19, rules.Completion.TicketID) != 0 {
		t.Fatal("failed account batch retained its completion credential")
	}
	s := &trapPlayerScenario{factory: g.factory, owner: g.owner, account: g.account}
	s.run(t, false, func(ctx command.Context, p *playerAssembly) {
		identity := fmt.Sprintf("content-ticket:%d", rules.Completion.TicketID)
		if p.ownedItems.WasGranted(identity) {
			t.Fatal("failed batch retained an in-memory credential grant marker after reopen")
		}
		for _, bucket := range []string{"granted", "grant_items", "grant_rewards"} {
			if _, found, err := ctx.State.LoadEntry("items", bucket, identity); err != nil || found {
				t.Fatalf("failed batch retained credential %s entry: found=%t err=%v", bucket, found, err)
			}
		}
		raw, err := p.gameplayStore.Load(ctx.State, "content_open")
		if err != nil {
			t.Fatal(err)
		}
		if raw != nil {
			var state struct {
				Receipts map[string]json.RawMessage `json:"receipts"`
			}
			if err := json.Unmarshal(raw, &state); err != nil || len(state.Receipts) != 0 {
				t.Fatalf("failed batch retained a ContentOpen receipt: %s %v", raw, err)
			}
		}
	})
	response := g.execute(claim, false)
	if g.itemCount(19, rules.Completion.TicketID) != 1 {
		t.Fatal("original request did not issue one credential after rollback")
	}
	g.reopen()
	if replay := g.execute(claim, false); !bytes.Equal(replay, response) || g.itemCount(19, rules.Completion.TicketID) != 1 {
		t.Fatal("successful retry lost its receipt or duplicated the credential")
	}
}

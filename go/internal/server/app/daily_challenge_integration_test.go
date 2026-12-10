//go:build integration

package app

import (
	"context"
	"testing"
)

func TestDailyChallengeInfoDispatchReturnsAllNativeSummaries(t *testing.T) {
	factory, accounts := newIntegrationFactory(t)
	g := newSquareGameplay(t, factory, accounts[0])
	reply, err := g.owner.Execute(context.Background(), g.request("/DailyChallengeInfo", nil))
	if err != nil || len(reply.Responses) != 1 || reply.Responses[0].PacketCode != 690 {
		t.Fatalf("daily challenge dispatch: %+v, %v", reply, err)
	}
	for field := 1; field <= 9; field++ {
		if got := len(appRows(reply.Responses[0].Body, field)); got != 1 {
			t.Fatalf("daily challenge field %d has %d summaries", field, got)
		}
	}
}

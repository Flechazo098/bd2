package life_test

import (
	"bytes"
	"errors"
	"testing"

	"bd2server/internal/server/domain/life"
)

// The native editor reads LifeObjectGroupTable.MinCount (field11). The
// experience module replaces its effective value and marks unplace field100.
func TestMinimumBuildingOverrideRemovesLastBuildingAndRefundsExactlyOnce(t *testing.T) {
	g := scenario(t)
	g.d.Tables["LifeObjectGroupTable"][[3]uint64{302}] = proto(6, 302, 13, 3, 8, 1, 10, 1, 11, 1)
	g.call("/LifeWorldChoice", proto(2, 91))
	g.fund("build-budget", 20, 8)
	g.build(302, 5, 6)
	selection := child(nil, 2, placement(302, 5, 6))
	for _, flag := range []uint64{0, 2} {
		if _, err := g.request("/LifeWorldObjectUnplaceSave", append(selection, proto(100, flag)...)); !errors.Is(err, life.ErrInvalid) {
			t.Fatalf("unplace with override=%d error=%v, want invalid operation", flag, err)
		}
	}
	before, err := g.s.Balance(g.ctx, 66, 501)
	if err != nil {
		t.Fatal(err)
	}
	if before != 5 {
		t.Fatalf("rejected requests changed materials: %d, want 5", before)
	}
	g.seq++
	request := append(proto(1, g.seq, 100, 1), selection...)
	_, body, handled, err := g.s.Handle(g.ctx, "/LifeWorldObjectUnplaceSave", request)
	if err != nil || !handled {
		t.Fatalf("override unplace: handled=%t error=%v", handled, err)
	}
	refunds := repeated(t, nested(t, body, 1), 1)
	var wood, coins uint64
	for _, item := range refunds {
		switch scalar(t, item, 3) {
		case 66:
			if scalar(t, item, 2) != 501 {
				t.Fatal("unexpected refunded material")
			}
			wood += scalar(t, item, 4)
		case 64:
			coins += scalar(t, item, 4)
		}
	}
	// The fixture's house costs three wood and no life coins.
	if wood != 3 || coins != 0 {
		t.Fatalf("refund wood=%d coins=%d, want 3/0", wood, coins)
	}
	g.reopen()
	_, replay, _, err := g.s.Handle(g.ctx, "/LifeWorldObjectUnplaceSave", request)
	if err != nil || !bytes.Equal(body, replay) {
		t.Fatalf("reopened unplace replay differs: %v", err)
	}
	if _, err := g.request("/LifeWorldObjectUnplaceSave", append(selection, proto(100, 1)...)); !errors.Is(err, life.ErrInvalid) {
		t.Fatalf("removed building could be removed again: %v", err)
	}
	for _, currency := range []struct{ typ, id, want uint64 }{{66, 501, 8}, {64, 0, 20}} {
		got, err := g.s.Balance(g.ctx, currency.typ, currency.id)
		if err != nil || got != currency.want {
			t.Fatalf("balance %d:%d=%d want=%d err=%v", currency.typ, currency.id, got, currency.want, err)
		}
	}
	if got := scalar(t, g.d.Row("LifeObjectGroupTable", 302), 11); got != 1 {
		t.Fatalf("override changed shared design minimum to %d", got)
	}
	g.build(302, 5, 6)
	if _, err := g.request("/LifeWorldObjectUnplaceSave", selection); !errors.Is(err, life.ErrInvalid) {
		t.Fatalf("subsequent request without override lost minimum protection: %v", err)
	}
}

func TestMinimumBuildingOverridePreservesNoneditableObjects(t *testing.T) {
	g := scenario(t)
	g.d.Tables["LifeObjectGroupTable"][[3]uint64{301}] = proto(6, 301, 13, 3, 8, 0, 11, 1)
	g.call("/LifeWorldChoice", proto(2, 91))
	request := append(child(nil, 2, placement(301, 2, 3)), proto(100, 1)...)
	if _, err := g.request("/LifeWorldObjectUnplaceSave", request); !errors.Is(err, life.ErrInvalid) {
		t.Fatalf("minimum override removed a noneditable object: %v", err)
	}
	info := g.call("/LifeInfo", nil)
	objects := repeated(t, nested(t, info, 1), 2)
	if len(objects) != 1 || scalar(t, objects[0], 6) != 301 {
		t.Fatal("rejected removal lost the noneditable default object")
	}
}

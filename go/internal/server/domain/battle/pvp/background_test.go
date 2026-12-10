package pvp

import (
	"errors"
	"testing"

	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/storage/stateio"
)

func TestBackgroundProtocolReportsIdleAndNeverAcceptsUnsimulatedRuns(t *testing.T) {
	s := &Service{profile: Profile{OwnerID: "owner"}}
	ctx := command.Context{Identity: command.Identity{AccountID: "owner", SessionID: "session"}, State: stateio.NewMemory()}
	for _, mode := range []uint64{6, 28} {
		request := wire.AppendVarint(nil, 1, 1)
		request = wire.AppendVarint(request, 2, mode)
		code, body, handled, err := s.Handle(ctx, "/BackgroundBattleStatus", request)
		if err != nil || !handled || code != 685 || len(body) != 0 {
			t.Fatalf("idle status: code=%d handled=%v body=%x error=%v", code, handled, body, err)
		}
		code, body, handled, err = s.Handle(ctx, "/BackgroundBattleRun", wire.AppendVarint(request, 3, 2))
		if !errors.Is(err, ErrBackgroundBattleUnavailable) || !handled || code != 684 || len(body) != 0 {
			t.Fatalf("run without evaluator: code=%d handled=%v body=%x error=%v", code, handled, body, err)
		}
		code, body, handled, err = s.Handle(ctx, "/BackgroundBattleCancel", request)
		if err == nil || !handled || code != 686 || len(body) != 0 {
			t.Fatalf("cancel without job: code=%d handled=%v body=%x error=%v", code, handled, body, err)
		}
	}
	ctx.AccountID = "other"
	request := wire.AppendVarint(wire.AppendVarint(nil, 1, 1), 2, 6)
	if _, _, _, err := s.Handle(ctx, "/BackgroundBattleStatus", request); err == nil {
		t.Fatal("background status accepted the wrong account")
	}
}

package hunting

import (
	"bytes"
	"fmt"
	"testing"

	"bd2server/internal/common/versionconfig"
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/storage/stateio"
)

// Synthetic cleared packs isolate the server's atomic batch and free-only
// contracts; the app integration test checks real current GameData payouts.
func TestMultiOrdinaryDispatchSharesAPBudgetAndHonorsFreeOnly(t *testing.T) {
	ctx := command.Context{Identity: command.Identity{AccountID: "owner", SessionID: "session"}, State: stateio.NewMemory()}
	granted, spent, progress := uint64(0), uint64(0), uint64(0)
	s := &Service{
		storage: stateio.RootStore{},
		state:   snapshot{Version: versionconfig.State(), Free: 8, Bonus: 10, Packs: map[string]packState{"1": {Highest: 1}}, Receipts: map[string]bool{}},
		dispatchLoad: func(group, id uint64) (*gamedata.DispatchDesign, error) {
			if group != 1 || id < 1 || id > 2 {
				return nil, fmt.Errorf("unknown design")
			}
			return &gamedata.DispatchDesign{Group: group, ID: id, Pack: 1, GroundID: 1, AP: 6, Rewards: []gamedata.BattleReward{{Type: 2, Count: 7}}}, nil
		},
		grant: func(_ command.Context, _ string, rewards []gamedata.Reward) ([]byte, error) {
			for _, r := range rewards {
				granted += r.Count
			}
			return []byte{8, 1}, nil
		},
		apSpent:          func(_ command.Context, n uint64) error { spent += n; return nil },
		dispatchProgress: func(_ command.Context, n uint64) error { progress += n; return nil },
	}
	request := wire.AppendVarint(nil, 1, 1)
	for _, id := range []uint64{1, 2} {
		row := wire.AppendVarint(nil, 1, 1)
		row = wire.AppendVarint(row, 2, id)
		row = wire.AppendVarint(row, 3, 1)
		request = wire.AppendBytes(request, 2, row)
	}
	freeOnly := wire.AppendVarint(append([]byte(nil), request...), 3, 1)
	if _, _, _, err := s.Handle(ctx, "/HuntDispatchMulti", freeOnly); err == nil {
		t.Fatal("free-only batch consumed bonus AP")
	}
	if s.state.Free != 8 || s.state.Bonus != 10 || granted != 0 || spent != 0 || progress != 0 {
		t.Fatal("rejected free-only batch changed state")
	}
	code, response, handled, err := s.Handle(ctx, "/HuntDispatchMulti", request)
	if err != nil || code != 683 || !handled {
		t.Fatalf("dispatch: code=%d handled=%v error=%v", code, handled, err)
	}
	if s.state.Free != 0 || s.state.Bonus != 6 || granted != 14 || spent != 12 || progress != 2 {
		t.Fatalf("batch used independent AP pools: free=%d bonus=%d granted=%d spent=%d progress=%d", s.state.Free, s.state.Bonus, granted, spent, progress)
	}
	_, replayed, _, err := s.Handle(ctx, "/HuntDispatchMulti", request)
	if err != nil || !bytes.Equal(replayed, response) || s.state.Bonus != 6 || granted != 14 || spent != 12 || progress != 2 {
		t.Fatalf("repeated batch changed state or response: %v", err)
	}
}

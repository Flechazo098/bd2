package pvp

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/storage/stateio"
)

// The turn draw is independent of challenge IDs and battle replay seeds.
func TestFirstAttackTeamUsesBothOutcomesAndPreservesAuthoredRules(t *testing.T) {
	for _, draw := range []uint64{0, 1} {
		team, err := firstAttackTeam(0, func(limit uint64) (uint64, error) {
			if limit != 2 {
				t.Fatalf("turn draw upper bound=%d, want 2", limit)
			}
			return draw, nil
		})
		if err != nil || team != draw+1 {
			t.Fatalf("draw %d: team=%d err=%v", draw, team, err)
		}
	}
	for _, rule := range []uint64{1, 2} {
		team, err := firstAttackTeam(rule, func(uint64) (uint64, error) {
			t.Fatal("fixed turn rule unexpectedly drew randomness")
			return 0, nil
		})
		if err != nil || team != rule {
			t.Fatalf("fixed rule %d: team=%d err=%v", rule, team, err)
		}
	}
	failure := errors.New("entropy unavailable")
	if _, err := firstAttackTeam(0, func(uint64) (uint64, error) { return 0, failure }); !errors.Is(err, failure) {
		t.Fatalf("entropy error was not propagated: %v", err)
	}
}

type challengeSource struct {
	Source
	candidates []PublishedSnapshot
	calls      int
}

func (s *challengeSource) Candidates(CandidateQuery) ([]PublishedSnapshot, error) {
	s.calls++
	return s.candidates, nil
}
func (s *challengeSource) Personal(ProgressQuery) (PersonalProgress, error) {
	return PersonalProgress{Found: true, VP: 1200}, nil
}
func (s *challengeSource) Ranking(RankQuery) ([]RankEntry, error) { return nil, nil }

// CmDirect sends no enemy before commitment, then starts with owner_index=0.
// CmChoice retains its native explicit selection flow for authored seasons.
func TestColosseumMatchingKeepsOpponentTurnSeedAndTicketAcrossReload(t *testing.T) {
	for _, matchType := range []uint64{0, 1} {
		t.Run(map[uint64]string{0: "direct", 1: "choice"}[matchType], func(t *testing.T) {
			ctx := command.Context{Identity: command.Identity{AccountID: "alice", SessionID: "s"}, State: stateio.NewMemory()}
			entry := func(index uint64) []byte {
				return wire.AppendVarint(wire.AppendVarint(wire.AppendVarint(nil, 1, index), 3, 1), 4, 100+index)
			}
			deck := entry(1)
			enemy := PublishedSnapshot{Profile: Profile{OwnerID: "bob", OwnerIndex: 2, Name: "Bob"}, Mode: Colosseum, Season: 1, Version: 1, VP: 1300,
				Snapshot: FullSnapshot{FullDeck: wire.AppendBytes(nil, 1, entry(2))}}
			other := PublishedSnapshot{Profile: Profile{OwnerID: "cara", OwnerIndex: 3, Name: "Cara"}, Mode: Colosseum, Season: 1, Version: 1, VP: 1400,
				Snapshot: FullSnapshot{FullDeck: wire.AppendBytes(nil, 1, entry(3))}}
			source := &challengeSource{candidates: []PublishedSnapshot{enemy, other}}
			spends := 0
			service := &Service{profile: Profile{OwnerID: "alice", OwnerIndex: 1}, source: source, now: func() time.Time { return time.UnixMilli(100) },
				rules: &Rules{Seasons: []Season{{Mode: Colosseum, ID: 1, Start: 1, End: 1000}}, Design: &gamedata.PvpDesign{
					ColosseumSeasons: map[uint64]uint64{1: 1}, ColosseumRules: map[uint64]map[uint64][]uint64{1: {1: {5, 5}, 2: {7}, 3: {matchType}, 4: {2}, 9: {3}, 13: {0}}}}},
				state:   state{Version: 1, Modes: map[Mode]*modeState{Colosseum: {Attack: formation{Version: 1, Deck: [][]byte{deck}, Snapshot: FullSnapshot{FullDeck: wire.AppendBytes(nil, 1, deck)}}, Progress: map[string]progress{}, Pending: map[string]pendingResult{}}}},
				balance: func(command.Context, uint64) (uint64, error) { return 3, nil },
				spend: func(_ command.Context, _ string, costs []gamedata.BattleReward) error {
					if len(costs) != 1 || costs[0].Type != 52 || costs[0].Count != 1 {
						t.Fatalf("matching ticket costs=%+v", costs)
					}
					spends++
					return nil
				},
			}
			matched, err := service.matching(ctx, Colosseum, nil)
			if err != nil {
				t.Fatal(err)
			}
			enemies, err := messages(matched, 3)
			if err != nil || matchType == 0 && len(enemies) != 0 || matchType == 1 && len(enemies) != 2 {
				t.Fatalf("matching type %d enemy disclosure=%x err=%v", matchType, enemies, err)
			}
			wantCandidates := 1
			if matchType == 1 {
				wantCandidates = 2
			}
			if got := len(service.state.Modes[Colosseum].Active.Candidates); got != wantCandidates {
				t.Fatalf("persisted %d candidates for matching type %d, want %d", got, matchType, wantCandidates)
			}
			turn, _ := scalar(matched, 4)
			if turn != 1 && turn != 2 {
				t.Fatalf("invalid first attack team %d", turn)
			}
			seed := service.state.Modes[Colosseum].Active.Seed
			source.candidates = nil
			// Reopen the saved state, then request IsReload=true with a new sequence.
			raw, _, err := ctx.State.LoadEntry("pvp", "state", "core")
			if err != nil || json.Unmarshal(raw, &service.state) != nil {
				t.Fatalf("cannot reopen issued challenge: %v", err)
			}
			repeated, err := service.matching(ctx, Colosseum, wire.AppendVarint(nil, 2, 1))
			if err != nil || !bytes.Equal(matched, repeated) || source.calls != 1 || spends != 1 {
				t.Fatalf("reload rematched or charged again: calls=%d spends=%d err=%v", source.calls, spends, err)
			}
			if _, err := service.start(ctx, Colosseum, wire.AppendVarint(nil, 2, 99)); err == nil {
				t.Fatal("caller replaced the committed opponent")
			}
			var selection []byte
			wantOwner, wantVP := uint64(2), uint64(1300)
			if matchType == 1 {
				if _, err := service.start(ctx, Colosseum, nil); err == nil {
					t.Fatal("choice matching accepted a missing selected owner")
				}
				selection = wire.AppendVarint(nil, 2, 3)
				wantOwner, wantVP = 3, 1400
			}
			started, err := service.start(ctx, Colosseum, selection)
			if err != nil {
				t.Fatal(err)
			}
			selected, err := messages(started, 3)
			if err != nil || len(selected) != 1 {
				t.Fatalf("start enemy=%x err=%v", selected, err)
			}
			owner, _ := scalar(selected[0], 1)
			vp, _ := scalar(selected[0], 4)
			battleSeed, _ := scalar(selected[0], 15)
			active := service.state.Modes[Colosseum].Active
			if owner != wantOwner || vp != wantVP || battleSeed != seed || active.FirstAttack != turn || !active.Started || active.Selected != wantOwner {
				t.Fatal("start changed the matched opponent, turn, score or replay seed")
			}
			if matchType == 1 {
				if _, err := service.start(ctx, Colosseum, wire.AppendVarint(nil, 2, 2)); err == nil {
					t.Fatal("started choice challenge switched to another matched candidate")
				}
			}
			if replay, err := service.start(ctx, Colosseum, selection); err != nil || !bytes.Equal(started, replay) || spends != 1 {
				t.Fatalf("start retry changed its result or charged again: %v", err)
			}
		})
	}
}

package pvp

import (
	"math"
	"testing"
	"time"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/storage/stateio"
)

type presetBuilder struct{ requests []FreezeRequest }

func (b *presetBuilder) Freeze(_ command.Context, r FreezeRequest) (FullSnapshot, error) {
	b.requests = append(b.requests, r)
	return FullSnapshot{}, nil
}

func presetValue(raw []byte, field int) uint64 { v, _ := scalar(raw, field); return v }

func mirrorPreset(slot uint64, name string) []byte {
	base := wire.AppendVarint(wire.AppendVarint(wire.AppendVarint(nil, 1, 1), 2, 2), 3, 1)
	skill := wire.AppendVarint(wire.AppendVarint(nil, 1, 101), 2, 1)
	deck := wire.AppendBytes(nil, 1, base)
	deck = wire.AppendVarint(deck, 2, 101)
	deck = wire.AppendBytes(deck, 4, skill)
	deck = wire.AppendBytes(deck, 5, skill)
	raw := wire.AppendString(nil, 1, name)
	raw = wire.AppendVarint(raw, 2, 7)
	raw = wire.AppendVarint(raw, 3, 1)
	raw = wire.AppendVarint(raw, 4, slot)
	return wire.AppendBytes(raw, 5, deck)
}

// 2.38.11 PvP presets keep separate attack and defense lists, each with its
// own GameData slot count, priced like normal presets, and are validated as
// mirror formations including costume skill order and priority skills.
func TestMirrorPresetsKeepAttackAndDefenseListsApart(t *testing.T) {
	design := func() *gamedata.PresetDesign {
		return &gamedata.PresetDesign{BaseCount: 5, Maximum: 10, PriceType: 4, Price: 2000, Icons: map[uint64]bool{7: true}}
	}
	builder := &presetBuilder{}
	var spent []gamedata.BattleReward
	s := &Service{
		rules:   &Rules{Seasons: []Season{{Mode: Mirror, ID: 1, Start: 0, End: math.MaxInt64}}, Design: &gamedata.PvpDesign{Presets: design(), MirrorPresets: [2]*gamedata.PresetDesign{design(), design()}}},
		profile: Profile{OwnerID: "alice"},
		source:  &progressSource{},
		builder: builder,
		spend: func(_ command.Context, _ string, costs []gamedata.BattleReward) error {
			spent = append(spent, costs...)
			return nil
		},
		now:   func() time.Time { return time.UnixMilli(100) },
		state: state{Version: 1, Modes: map[Mode]*modeState{Mirror: {Progress: map[string]progress{}, Pending: map[string]pendingResult{}}, Colosseum: {Progress: map[string]progress{}, Pending: map[string]pendingResult{}}}, PresetSlots: 5, MirrorPresetSlots: [2]uint64{5, 5}},
	}
	ctx := command.Context{Identity: command.Identity{AccountID: "alice", SessionID: "s"}, State: stateio.NewMemory()}
	call := func(path string, fields []byte) ([]byte, error) {
		return s.preset(ctx, path, append(wire.AppendVarint(nil, 1, 1), fields...))
	}
	if _, err := call("/PvpPresetSave", wire.AppendBytes(wire.AppendVarint(nil, 2, 0), 3, mirrorPreset(0, "A"))); err != nil {
		t.Fatal(err)
	}
	if len(builder.requests) != 1 || builder.requests[0].Mode != Mirror || len(builder.requests[0].Deck) != 1 {
		t.Fatalf("attack preset was not validated as a mirror formation: %+v", builder.requests)
	}
	if seq, _ := messages(builder.requests[0].Deck[0], 5); len(seq) != 1 {
		t.Fatal("costume skill order did not reach formation validation")
	}
	if priority, _ := messages(builder.requests[0].Deck[0], 6); len(priority) != 1 {
		t.Fatal("priority skills did not reach formation validation")
	}
	if _, err := call("/PvpPresetSave", wire.AppendBytes(wire.AppendVarint(nil, 2, 1), 3, mirrorPreset(4, "B"))); err != nil {
		t.Fatal(err)
	}
	info, err := call("/PvpPresetInfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	attack, _ := messages(info, 1)
	defense, _ := messages(info, 2)
	if len(attack) != 1 || len(defense) != 1 || presetValue(info, 3) != 5 || presetValue(info, 4) != 5 || presetValue(defense[0], 4) != 4 {
		t.Fatalf("preset info %x", info)
	}
	rename := wire.AppendVarint(nil, 2, 1)
	rename = wire.AppendString(rename, 3, "D")
	rename = wire.AppendVarint(wire.AppendVarint(wire.AppendVarint(rename, 4, 7), 5, 2), 6, 4)
	if _, err = call("/PvpPresetInfoChange", rename); err != nil {
		t.Fatal(err)
	}
	if _, err = call("/PvpPresetDelete", wire.AppendBytes(wire.AppendVarint(nil, 2, 0), 3, []byte{0})); err != nil {
		t.Fatal(err)
	}
	if _, err = call("/PvpPresetSlotAdd", wire.AppendVarint(wire.AppendVarint(nil, 2, 1), 3, 2)); err != nil {
		t.Fatal(err)
	}
	if len(spent) != 1 || spent[0].Type != 4 || spent[0].Count != 4000 || s.state.MirrorPresetSlots != [2]uint64{5, 7} {
		t.Fatalf("slot purchase spent %+v, slots %v", spent, s.state.MirrorPresetSlots)
	}
	info, _ = call("/PvpPresetInfo", nil)
	attack, _ = messages(info, 1)
	defense, _ = messages(info, 2)
	name, _, _ := wire.Bytes(defense[0], 1)
	if len(attack) != 0 || len(defense) != 1 || string(name) != "D" || presetValue(defense[0], 3) != 2 || presetValue(info, 4) != 7 {
		t.Fatalf("preset info after edits %x", info)
	}
	if _, err = call("/PvpPresetSave", wire.AppendBytes(wire.AppendVarint(nil, 2, 0), 3, mirrorPreset(5, "C"))); err == nil {
		t.Fatal("attack preset saved beyond its slots")
	}
	if _, err = call("/PvpPresetSave", wire.AppendBytes(wire.AppendVarint(nil, 2, 2), 3, mirrorPreset(0, "C"))); err == nil {
		t.Fatal("unknown deck type accepted")
	}
}

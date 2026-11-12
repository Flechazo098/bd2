package pvp

import (
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// presetBook is one independently sized list of stored formations. Colosseum
// has one; PvP has an attack and a defense list selected by the request's
// Define_CommonBattleDeckType, which shifts every later request field by one.
type presetBook struct {
	mode   Mode
	side   uint64
	bucket string
	slots  *uint64
	design *gamedata.PresetDesign
	// offset is added to the Colosseum request field numbers.
	offset int
}

func (s *Service) colosseumPresets() presetBook {
	return presetBook{mode: Colosseum, bucket: "presets", slots: &s.state.PresetSlots, design: s.rules.Design.Presets}
}

func (s *Service) mirrorPresets(side uint64) (presetBook, error) {
	if side > 1 {
		return presetBook{}, fmt.Errorf("pvp: invalid preset deck type")
	}
	return presetBook{mode: Mirror, side: side, bucket: [2]string{"mirror_attack_presets", "mirror_defense_presets"}[side], slots: &s.state.MirrorPresetSlots[side], design: s.rules.Design.MirrorPresets[side], offset: 1}, nil
}

func (s *Service) validatePreset(ctx command.Context, book presetBook, raw []byte) error {
	slot, e := scalar(raw, 4)
	if e != nil || slot >= *book.slots {
		return fmt.Errorf("pvp: preset slot unavailable")
	}
	name, _, e := wire.Bytes(raw, 1)
	if e != nil || !utf8.Valid(name) || utf8.RuneCount(name) > 32 {
		return fmt.Errorf("pvp: invalid preset name")
	}
	icon, e := scalar(raw, 2)
	if e != nil || icon != 0 && !book.design.Icons[icon] {
		return fmt.Errorf("pvp: invalid preset icon")
	}
	color, e := scalar(raw, 3)
	if e != nil || color > math.MaxInt32 {
		return fmt.Errorf("pvp: invalid preset color")
	}
	entries, e := messages(raw, 5)
	if e != nil {
		return e
	}
	var deck, contents [][]byte
	for _, entry := range entries {
		base, exists, e := wire.Bytes(entry, 1)
		if e != nil || !exists {
			return fmt.Errorf("pvp: missing preset character")
		}
		index, e := scalar(base, 1)
		if e != nil {
			return e
		}
		costume, e := scalar(entry, 2)
		if e != nil {
			return e
		}
		member := wire.AppendVarint(append([]byte(nil), base...), 4, costume)
		if book.mode == Mirror {
			// PvpPresetDeckDBInfo costume_seq 4 and priority_skill 5 are the
			// formation's PvpBattleUserDeckInfo fields 5 and 6.
			for from, to := range map[int]int{4: 5, 5: 6} {
				skills, e := messages(entry, from)
				if e != nil {
					return e
				}
				for _, skill := range skills {
					member = wire.AppendBytes(member, to, skill)
				}
			}
		}
		deck = append(deck, member)
		refs, e := messages(entry, 3)
		if e != nil {
			return e
		}
		item := wire.AppendVarint(nil, 1, index)
		for _, ref := range refs {
			slot, e := scalar(ref, 1)
			if e != nil {
				return e
			}
			equipment, e := scalar(ref, 2)
			if e != nil {
				return e
			}
			item = wire.AppendBytes(item, 2, wire.AppendVarint(wire.AppendVarint(nil, 1, equipment), 2, slot))
		}
		contents = append(contents, item)
	}
	season, e := s.current(book.mode)
	if e != nil {
		return e
	}
	if e = s.validateDeck(book.mode, season.ID, deck); e != nil {
		return e
	}
	// Preset storage never changes the live formation or publishes a defense.
	_, e = s.builder.Freeze(ctx, FreezeRequest{Mode: book.mode, Season: season.ID, Deck: deck, Contents: contents, Renew: false})
	return e
}

func (s *Service) listPresets(ctx command.Context, book presetBook) ([][]byte, error) {
	entries, e := ctx.State.ListEntries("pvp", book.bucket)
	if e != nil {
		return nil, e
	}
	slots := make([]int, 0, len(entries))
	for key := range entries {
		slot, e := strconv.Atoi(key)
		if e != nil || slot < 0 || uint64(slot) >= *book.slots {
			return nil, fmt.Errorf("pvp: corrupt preset slot")
		}
		slots = append(slots, slot)
	}
	sort.Ints(slots)
	out := make([][]byte, 0, len(slots))
	for _, slot := range slots {
		out = append(out, entries[strconv.Itoa(slot)])
	}
	return out, nil
}

func (s *Service) preset(ctx command.Context, path string, request []byte) ([]byte, error) {
	if path == "/PvpPresetInfo" {
		var out []byte
		for side := range uint64(2) {
			book, _ := s.mirrorPresets(side)
			presets, e := s.listPresets(ctx, book)
			if e != nil {
				return nil, e
			}
			out = addMessages(out, int(side)+1, presets)
		}
		out = wire.AppendVarint(out, 3, s.state.MirrorPresetSlots[0])
		return wire.AppendVarint(out, 4, s.state.MirrorPresetSlots[1]), nil
	}
	book := s.colosseumPresets()
	if path == "/ColosseumPresetInfo" {
		presets, e := s.listPresets(ctx, book)
		return addMessages(nil, 1, presets), e
	}
	if strings.HasPrefix(path, "/PvpPreset") {
		side, e := scalar(request, 2)
		if e != nil {
			return nil, e
		}
		if book, e = s.mirrorPresets(side); e != nil {
			return nil, e
		}
	}
	field := func(n int) int { return n + book.offset }
	switch path {
	case "/ColosseumPresetSave", "/PvpPresetSave":
		raw, exists, e := wire.Bytes(request, field(2))
		if e != nil || !exists {
			return nil, fmt.Errorf("pvp: missing preset")
		}
		if e = s.validatePreset(ctx, book, raw); e != nil {
			return nil, e
		}
		slot, _ := scalar(raw, 4)
		return nil, ctx.State.PutEntry("pvp", book.bucket, strconv.FormatUint(slot, 10), raw)
	case "/ColosseumPresetDelete", "/PvpPresetDelete":
		slots, e := ints(request, field(2))
		if e != nil {
			return nil, e
		}
		for _, slot := range slots {
			if slot >= *book.slots {
				return nil, fmt.Errorf("pvp: invalid delete slot")
			}
		}
		for _, slot := range slots {
			if _, e = ctx.State.DeleteEntry("pvp", book.bucket, strconv.FormatUint(slot, 10)); e != nil {
				return nil, e
			}
		}
		return nil, nil
	case "/ColosseumPresetInfoChange", "/PvpPresetInfoChange":
		slot, e := scalar(request, field(5))
		if e != nil || slot >= *book.slots {
			return nil, fmt.Errorf("pvp: unavailable preset slot")
		}
		raw, exists, e := ctx.State.LoadEntry("pvp", book.bucket, strconv.FormatUint(slot, 10))
		if e != nil {
			return nil, e
		}
		if !exists {
			raw = wire.AppendVarint(nil, 4, slot)
		}
		name, _, e := wire.Bytes(request, field(2))
		if e != nil {
			return nil, e
		}
		raw, exists, e = wire.ReplaceBytes(raw, 1, name)
		if e != nil {
			return nil, e
		}
		if !exists {
			raw = wire.AppendBytes(raw, 1, name)
		}
		for target := 2; target <= 3; target++ {
			value, e := scalar(request, field(target+1))
			if e != nil {
				return nil, e
			}
			raw, _, e = wire.ReplaceVarint(raw, target, value)
			if e != nil {
				return nil, e
			}
		}
		if e = s.validatePreset(ctx, book, raw); e != nil {
			return nil, e
		}
		return nil, ctx.State.PutEntry("pvp", book.bucket, strconv.FormatUint(slot, 10), raw)
	case "/ColosseumPresetSlotAdd", "/PvpPresetSlotAdd":
		count, e := scalar(request, field(2))
		d := book.design
		if e != nil || count == 0 || count > d.Maximum || *book.slots > d.Maximum-count || count > math.MaxUint64/d.Price {
			return nil, fmt.Errorf("pvp: invalid preset slot purchase")
		}
		seq, _ := scalar(request, 1)
		id := fmt.Sprintf("pvp:preset:%s:%s:%d", s.profile.OwnerID, ctx.SessionID, seq)
		if book.mode == Mirror {
			id = fmt.Sprintf("pvp:mirror-preset:%d:%s:%s:%d", book.side, s.profile.OwnerID, ctx.SessionID, seq)
		}
		if e = s.spend(ctx, id, []gamedata.BattleReward{{Type: d.PriceType, ID: d.PriceID, Count: d.Price * count}}); e != nil {
			return nil, e
		}
		*book.slots += count
		return nil, s.save(ctx)
	}
	return nil, fmt.Errorf("pvp: unknown preset operation")
}

package commerce

import (
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"slices"
)

type customSelection struct {
	Key   gamedata.CashProductKey `json:"key"`
	Slots map[uint64]uint64       `json:"slots"`
}
type customPackageState struct {
	Selections map[string]customSelection `json:"selections"`
	Receipts   map[string]purchaseReceipt `json:"receipts"`
}

func (s *Service) customSlots(key gamedata.CashProductKey) []gamedata.CustomPackageSlot {
	var out []gamedata.CustomPackageSlot
	for _, slot := range s.catalog.custom {
		if slot.GroupID == key.GroupID && slot.ProductID == key.ProductID {
			out = append(out, slot)
		}
	}
	slices.SortFunc(out, func(a, b gamedata.CustomPackageSlot) int {
		if a.SlotID < b.SlotID {
			return -1
		}
		if a.SlotID > b.SlotID {
			return 1
		}
		return 0
	})
	return out
}
func (s *Service) customLoad(ctx command.Context) (customPackageState, error) {
	v := customPackageState{Selections: map[string]customSelection{}, Receipts: map[string]purchaseReceipt{}}
	raw, err := s.store.Load(ctx.State, "commerce_custom_packages")
	if err != nil || raw == nil {
		return v, err
	}
	if err = json.Unmarshal(raw, &v); err != nil {
		return v, err
	}
	if v.Selections == nil || v.Receipts == nil {
		return v, fmt.Errorf("commerce: invalid custom package state")
	}
	for id, selection := range v.Selections {
		if id != skuKey(selection.Key) || selection.Slots == nil {
			return v, fmt.Errorf("commerce: invalid saved custom package selection")
		}
		if _, ok := s.catalog.Design(selection.Key); !ok {
			return v, fmt.Errorf("commerce: saved custom package product missing")
		}
		if err = s.validateCustomSelection(selection.Key, selection.Slots); err != nil {
			return v, err
		}
	}
	return v, nil
}
func (s *Service) validateCustomSelection(key gamedata.CashProductKey, selections map[uint64]uint64) error {
	slots := s.customSlots(key)
	if len(slots) == 0 {
		return fmt.Errorf("commerce: unknown custom package")
	}
	for id, index := range selections {
		valid := false
		for _, slot := range slots {
			if slot.SlotID == id && slot.SlotType == 2 && index > 0 && index <= uint64(len(slot.Rewards)) {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("commerce: invalid custom package slot/reward")
		}
	}
	return nil
}
func customSelectionWire(v customSelection) []byte {
	out := wire.AppendVarint(nil, 1, v.Key.GroupID)
	out = wire.AppendVarint(out, 2, v.Key.ProductID)
	out = wire.AppendVarint(out, 3, v.Key.SaleGroup)
	ids := make([]uint64, 0, len(v.Slots))
	for id := range v.Slots {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		slot := wire.AppendVarint(nil, 1, id)
		slot = wire.AppendVarint(slot, 2, v.Slots[id])
		out = wire.AppendBytes(out, 4, slot)
	}
	return out
}
func (s *Service) customHandle(ctx command.Context, path string, request []byte) (int, []byte, bool, error) {
	code := 688
	if path == "/CustomPackageSelectionSave" {
		code = 689
	}
	seq, ok, err := wire.Varint(request, 1)
	if err != nil || !ok || seq == 0 || seq > math.MaxInt32 {
		return code, nil, true, fmt.Errorf("commerce: invalid custom package sequence")
	}
	v, err := s.customLoad(ctx)
	if err != nil {
		return code, nil, true, err
	}
	if path == "/CustomPackageSelectionInfo" {
		ids := make([]string, 0, len(v.Selections))
		for id := range v.Selections {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		var out []byte
		for _, id := range ids {
			out = wire.AppendBytes(out, 1, customSelectionWire(v.Selections[id]))
		}
		return code, out, true, nil
	}
	if ctx.SessionID == "" {
		return code, nil, true, fmt.Errorf("commerce: custom package session required")
	}
	identity := fmt.Sprintf("custom-package:%x:%d", sha256.Sum256([]byte(ctx.SessionID)), seq)
	digest := fmt.Sprintf("%x", sha256.Sum256(request))
	if r, ok := v.Receipts[identity]; ok {
		if r.Digest != digest {
			return code, nil, true, fmt.Errorf("commerce: custom package sequence reused")
		}
		return code, append([]byte(nil), r.Response...), true, nil
	}
	key := gamedata.CashProductKey{}
	for i, target := range []*uint64{&key.GroupID, &key.ProductID, &key.SaleGroup} {
		*target, _, err = wire.Varint(request, i+2)
		if err != nil || *target > math.MaxInt32 {
			return code, nil, true, fmt.Errorf("commerce: invalid custom package product")
		}
	}
	if _, ok := s.catalog.Design(key); !ok {
		return code, nil, true, fmt.Errorf("commerce: unknown custom package product")
	}
	selections := map[uint64]uint64{}
	err = wire.Walk(request, func(f wire.Field) error {
		if f.Number != 5 {
			return nil
		}
		if f.Type != 2 {
			return fmt.Errorf("commerce: invalid custom package selection")
		}
		id, _, e := wire.Varint(f.Value, 1)
		if e != nil {
			return e
		}
		index, _, e := wire.Varint(f.Value, 2)
		if e != nil {
			return e
		}
		if _, duplicate := selections[id]; duplicate {
			return fmt.Errorf("commerce: duplicate custom package slot")
		}
		selections[id] = index
		return nil
	})
	if err == nil {
		err = s.validateCustomSelection(key, selections)
	}
	if err != nil {
		return code, nil, true, err
	}
	selection := customSelection{Key: key, Slots: selections}
	v.Selections[skuKey(key)] = selection
	out := wire.AppendBytes(nil, 1, customSelectionWire(selection))
	v.Receipts[identity] = purchaseReceipt{Digest: digest, Response: out}
	raw, err := json.Marshal(v)
	if err == nil {
		err = s.store.Save(ctx.State, "commerce_custom_packages", raw)
	}
	return code, out, true, err
}
func (s *Service) customRewards(ctx command.Context, key gamedata.CashProductKey, count uint64) ([]gamedata.CustomPackageReward, error) {
	state, err := s.customLoad(ctx)
	if err != nil {
		return nil, err
	}
	var rewards []gamedata.CustomPackageReward
	for _, slot := range s.customSlots(key) {
		index := uint64(1)
		if slot.SlotType == 2 {
			index = state.Selections[skuKey(key)].Slots[slot.SlotID]
		}
		if index == 0 || index > uint64(len(slot.Rewards)) {
			return nil, fmt.Errorf("commerce: custom package selection incomplete")
		}
		reward := slot.Rewards[index-1]
		if count == 0 || reward.Reward.Count > math.MaxInt32/count {
			return nil, fmt.Errorf("commerce: custom package reward overflow")
		}
		reward.Reward.Count *= count
		rewards = append(rewards, reward)
	}
	return rewards, nil
}

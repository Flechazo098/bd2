package inventory

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"

	"bd2server/internal/common/versionconfig"
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/storage/stateio"
)

// Currency uses the UserDBInfo currency fields: type 3 is free jewelry and
// type 4 is gold and type 12 is catalyst (天赋神药). Paid jewelry is persisted
// as well, although quest rewards in the audited tutorial range do not grant it.
type Currency struct {
	Gold                     uint64 `json:"gold"`
	FreeJewelry              uint64 `json:"free_jewelry"`
	Jewelry                  uint64 `json:"jewelry"`
	Catalyst                 uint64 `json:"catalyst"`
	Mileage                  uint64 `json:"mileage"`
	HopePowder               uint64 `json:"hope_powder"`
	EquipMileage             uint64 `json:"equip_mileage"`
	EquipMileageExchangeGage uint64 `json:"equip_mileage_exchange_gage"`
}

type walletSnapshot struct {
	Version string `json:"version"`
	Currency
	Granted map[string]bool `json:"-"`
	Spent   map[string]bool `json:"-"`
}

type Wallet struct {
	store stateio.ScopedEntryStore
	state walletSnapshot
}

func OpenWallet(ctx command.Context, store stateio.Store, initial Currency) (*Wallet, error) {
	entries, ok := store.(stateio.ScopedEntryStore)
	if !ok {
		return nil, errors.New("player: wallet store is nil")
	}
	s := &Wallet{store: entries, state: walletSnapshot{
		Version: versionconfig.State(), Currency: initial, Granted: map[string]bool{}, Spent: map[string]bool{},
	}}
	b, err := store.Load(ctx.State, "wallet")
	if err != nil {
		return nil, fmt.Errorf("player: load wallet: %w", err)
	}
	if b != nil {
		if err := stateio.RequireExactJSONObject(b, "version", "gold", "free_jewelry", "jewelry", "catalyst", "mileage", "hope_powder", "equip_mileage", "equip_mileage_exchange_gage"); err != nil {
			return nil, fmt.Errorf("player: incompatible wallet layout: %w", err)
		}
		var shape map[string]json.RawMessage
		if err := json.Unmarshal(b, &shape); err != nil {
			return nil, errors.New("player: malformed wallet state")
		}
		if _, ok := shape["granted"]; ok {
			return nil, errors.New("player: wallet grant ledger must use entries")
		}
		if _, ok := shape["spent"]; ok {
			return nil, errors.New("player: wallet spend ledger must use entries")
		}
		if err := json.Unmarshal(b, &s.state); err != nil || s.state.Version != versionconfig.State() {
			return nil, errors.New("player: malformed wallet state")
		}
	} else if err := stateio.RequireNoEntries(entries, ctx.State, "wallet", "granted", "spent"); err != nil {
		return nil, fmt.Errorf("player: invalid wallet storage: %w", err)
	}
	s.state.Granted, err = loadBoolEntries(ctx, entries, "wallet", "granted")
	if err != nil {
		return nil, err
	}
	s.state.Spent, err = loadBoolEntries(ctx, entries, "wallet", "spent")
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Wallet) EnsurePersisted(ctx command.Context) error {

	b, err := s.store.Load(ctx.State, "wallet")
	if err != nil {
		return err
	}
	if b != nil {
		return nil
	}
	return s.commit(ctx, cloneWallet(s.state))
}

func (s *Wallet) Snapshot(ctx command.Context) Currency {

	return s.state.Currency
}

func (s *Wallet) WasGranted(identity string) bool {

	return s.state.Granted[identity]
}

func (s *Wallet) CanSpendFreeJewelry(amount uint64) bool {

	return amount > 0 && s.state.FreeJewelry >= amount
}

func (s *Wallet) CanSpendGold(amount uint64) bool {

	return amount > 0 && s.state.Gold >= amount
}

// SpendGoldOnce covers the currency part of a GameData-defined class-up.
// Its identity is the old character instance/stage so an interrupted request
// cannot charge the same promotion a second time.
func (s *Wallet) SpendGoldOnce(ctx command.Context, identity string, amount uint64) (Currency, error) {
	if identity == "" || amount == 0 {
		return Currency{}, fmt.Errorf("player: invalid gold spend (identity_present=%t amount=%d)", identity != "", amount)
	}

	if s.state.Spent[identity] {
		return s.state.Currency, nil
	}
	if s.state.Gold < amount {
		return Currency{}, fmt.Errorf("player: insufficient gold (currency_type=4 have=%d required=%d)", s.state.Gold, amount)
	}
	next := cloneWallet(s.state)
	next.Gold -= amount
	next.Spent[identity] = true
	if err := s.commit(ctx, next, entry("spent", identity, []byte("true"))...); err != nil {
		return Currency{}, err
	}
	return next.Currency, nil
}

func (s *Wallet) WasSpent(identity string) bool {

	return s.state.Spent[identity]
}

func (s *Wallet) SpendFreeJewelryOnce(ctx command.Context, identity string, amount uint64) (Currency, error) {
	return s.spendJewelryOnce(ctx, identity, amount, false)
}

func (s *Wallet) SpendJewelryOnce(ctx command.Context, identity string, amount uint64) (Currency, error) {
	return s.spendJewelryOnce(ctx, identity, amount, true)
}

func (s *Wallet) SpendTotalJewelryOnce(ctx command.Context, identity string, amount uint64) (Currency, error) {
	if identity == "" || amount == 0 {
		return Currency{}, fmt.Errorf("player: invalid wallet spend (identity_present=%t amount=%d mode=total_jewelry)", identity != "", amount)
	}
	if s.state.Spent[identity] {
		return s.state.Currency, nil
	}
	next := cloneWallet(s.state)
	free := min(next.FreeJewelry, amount)
	paid := amount - free
	if next.Jewelry < paid {
		return Currency{}, fmt.Errorf("player: insufficient jewelry (currency_type=2 have=%d required=%d free_used=%d requested_total=%d)", next.Jewelry, paid, free, amount)
	}
	next.FreeJewelry -= free
	next.Jewelry -= paid
	next.Spent[identity] = true
	if err := s.commit(ctx, next, entry("spent", identity, []byte("true"))...); err != nil {
		return Currency{}, err
	}
	return next.Currency, nil
}

func (s *Wallet) spendJewelryOnce(ctx command.Context, identity string, amount uint64, paid bool) (Currency, error) {
	if identity == "" || amount == 0 {
		return Currency{}, fmt.Errorf("player: invalid wallet spend (identity_present=%t amount=%d paid=%t)", identity != "", amount, paid)
	}

	if s.state.Spent[identity] {
		return s.state.Currency, nil
	}
	next := cloneWallet(s.state)
	if paid {
		if next.Jewelry < amount {
			return Currency{}, fmt.Errorf("player: insufficient paid jewelry (currency_type=2 have=%d required=%d)", next.Jewelry, amount)
		}
		next.Jewelry -= amount
	} else {
		if next.FreeJewelry < amount {
			return Currency{}, fmt.Errorf("player: insufficient free jewelry (currency_type=3 have=%d required=%d)", next.FreeJewelry, amount)
		}
		next.FreeJewelry -= amount
	}
	next.Spent[identity] = true
	if err := s.commit(ctx, next, entry("spent", identity, []byte("true"))...); err != nil {
		return Currency{}, err
	}
	return next.Currency, nil
}

// Currencies implements account.CurrencyProvider.
func (s *Wallet) Currencies(ctx command.Context) (gold, freeJewelry, jewelry, mileage uint64) {
	c := s.Snapshot(ctx)
	return c.Gold, c.FreeJewelry, c.Jewelry, c.Mileage
}

func (s *Wallet) HopePowderBalance(ctx command.Context) uint64 { return s.Snapshot(ctx).HopePowder }

func (s *Wallet) CatalystBalance(ctx command.Context) uint64 { return s.Snapshot(ctx).Catalyst }

func (s *Wallet) CanSpendCatalyst(amount uint64) bool {

	return amount > 0 && s.state.Catalyst >= amount
}

func (s *Wallet) SpendCatalystOnce(ctx command.Context, identity string, amount uint64) (Currency, error) {
	if identity == "" || amount == 0 {
		return Currency{}, fmt.Errorf("player: invalid catalyst spend (identity_present=%t amount=%d)", identity != "", amount)
	}

	if s.state.Spent[identity] {
		return s.state.Currency, nil
	}
	if s.state.Catalyst < amount {
		return Currency{}, fmt.Errorf("player: insufficient catalyst (currency_type=12 have=%d required=%d)", s.state.Catalyst, amount)
	}
	next := cloneWallet(s.state)
	next.Catalyst -= amount
	next.Spent[identity] = true
	if err := s.commit(ctx, next, entry("spent", identity, []byte("true"))...); err != nil {
		return Currency{}, err
	}
	return next.Currency, nil
}

func (s *Wallet) EquipmentMileageBalances(ctx command.Context) (mileage, exchangeGage uint64) {
	c := s.Snapshot(ctx)
	return c.EquipMileage, c.EquipMileageExchangeGage
}

// RecordEquipmentSmelting converts the actually consumed refinement material
// into the official residual gauge and type-68 mileage currency.
func (s *Wallet) RecordEquipmentSmelting(ctx command.Context, materialCount, threshold, rewardCount uint64) (Currency, uint64, error) {
	if materialCount == 0 || threshold == 0 || rewardCount == 0 {
		return Currency{}, 0, fmt.Errorf("player: invalid equipment smelting mileage (material_count=%d threshold=%d reward_count=%d)", materialCount, threshold, rewardCount)
	}

	if s.state.EquipMileageExchangeGage >= threshold || math.MaxUint64-s.state.EquipMileageExchangeGage < materialCount {
		return Currency{}, 0, fmt.Errorf("player: invalid equipment smelting gauge (gauge=%d threshold=%d material_count=%d)", s.state.EquipMileageExchangeGage, threshold, materialCount)
	}
	next := cloneWallet(s.state)
	total := next.EquipMileageExchangeGage + materialCount
	exchanges := total / threshold
	earned := exchanges * rewardCount
	if exchanges != 0 && earned/exchanges != rewardCount || math.MaxUint64-next.EquipMileage < earned {
		return Currency{}, 0, fmt.Errorf("player: equipment mileage overflow (have=%d exchanges=%d reward_count=%d)", next.EquipMileage, exchanges, rewardCount)
	}
	next.EquipMileageExchangeGage = total % threshold
	next.EquipMileage += earned
	if err := s.commit(ctx, next); err != nil {
		return Currency{}, 0, err
	}
	return next.Currency, earned, nil
}

// GrantMileageOnce persists the type-20 currency produced when a duplicate
// costume is drawn after +5. The gacha grant identity makes recovery after a
// collection/wallet split commit safe and idempotent.
func (s *Wallet) GrantMileageOnce(ctx command.Context, identity string, amount uint64) (Currency, error) {
	if identity == "" || amount == 0 {
		return Currency{}, errors.New("player: invalid mileage grant")
	}

	if s.state.Granted[identity] {
		return s.state.Currency, nil
	}
	next := cloneWallet(s.state)
	if math.MaxUint64-next.Mileage < amount {
		return Currency{}, fmt.Errorf("player: mileage overflow (currency_type=20 have=%d amount=%d)", next.Mileage, amount)
	}
	next.Mileage += amount
	next.Granted[identity] = true
	if err := s.commit(ctx, next, entry("granted", identity, []byte("true"))...); err != nil {
		return Currency{}, err
	}
	return next.Currency, nil
}

func (s *Wallet) GrantHopePowderOnce(ctx command.Context, identity string, amount uint64) (Currency, error) {
	if identity == "" || amount == 0 {
		return Currency{}, errors.New("player: invalid hope powder grant")
	}

	if s.state.Granted[identity] {
		return s.state.Currency, nil
	}
	next := cloneWallet(s.state)
	if math.MaxUint64-next.HopePowder < amount {
		return Currency{}, fmt.Errorf("player: hope powder overflow (currency_type=22 have=%d amount=%d)", next.HopePowder, amount)
	}
	next.HopePowder += amount
	next.Granted[identity] = true
	if err := s.commit(ctx, next, entry("granted", identity, []byte("true"))...); err != nil {
		return Currency{}, err
	}
	return next.Currency, nil
}

// GrantQuestOnce applies only currency rewards and is idempotent by the same
// quest identity used by the entity stores. Unknown reward types are ignored;
// callers dispatch those to their owning inventory domain.
func (s *Wallet) GrantQuestOnce(ctx command.Context, identity string, rewards []gamedata.Reward) (Currency, error) {
	if identity == "" {
		return Currency{}, errors.New("player: missing wallet grant identity")
	}

	if s.state.Granted[identity] {
		return s.state.Currency, nil
	}
	next := cloneWallet(s.state)
	for _, reward := range rewards {
		switch reward.Type {
		case 2:
			if math.MaxUint64-next.Jewelry < reward.Count {
				return Currency{}, fmt.Errorf("player: paid jewelry overflow (currency_type=%d have=%d amount=%d)", reward.Type, next.Jewelry, reward.Count)
			}
			next.Jewelry += reward.Count
		case 3:
			if math.MaxUint64-next.FreeJewelry < reward.Count {
				return Currency{}, fmt.Errorf("player: free jewelry overflow (currency_type=%d have=%d amount=%d)", reward.Type, next.FreeJewelry, reward.Count)
			}
			next.FreeJewelry += reward.Count
		case 4:
			if math.MaxUint64-next.Gold < reward.Count {
				return Currency{}, fmt.Errorf("player: gold overflow (currency_type=%d have=%d amount=%d)", reward.Type, next.Gold, reward.Count)
			}
			next.Gold += reward.Count
		case 12:
			if math.MaxUint64-next.Catalyst < reward.Count {
				return Currency{}, fmt.Errorf("player: catalyst overflow (currency_type=%d have=%d amount=%d)", reward.Type, next.Catalyst, reward.Count)
			}
			next.Catalyst += reward.Count
		case 20:
			if math.MaxUint64-next.Mileage < reward.Count {
				return Currency{}, fmt.Errorf("player: mileage overflow (currency_type=%d have=%d amount=%d)", reward.Type, next.Mileage, reward.Count)
			}
			next.Mileage += reward.Count
		}
	}
	next.Granted[identity] = true
	if err := s.commit(ctx, next, entry("granted", identity, []byte("true"))...); err != nil {
		return Currency{}, err
	}
	return next.Currency, nil
}

func cloneWallet(in walletSnapshot) walletSnapshot {
	out := walletSnapshot{Version: in.Version, Currency: in.Currency, Granted: make(map[string]bool, len(in.Granted)), Spent: make(map[string]bool, len(in.Spent))}
	maps.Copy(out.Granted, in.Granted)
	maps.Copy(out.Spent, in.Spent)
	return out
}

func (s *Wallet) commit(ctx command.Context, next walletSnapshot, changes ...stateio.EntryMutation) error {
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := s.store.SaveWithEntries(ctx.State, "wallet", b, changes); err != nil {
		return fmt.Errorf("player: persist wallet: %w", err)
	}
	s.state = next
	return nil
}

package inventory

import (
	"fmt"
	"math"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
)

// ExchangeOnce applies a server-calculated cost and reward in one wallet save.
// The caller's account transaction also owns inventory and gameplay receipts.
func (s *Wallet) ExchangeOnce(ctx command.Context, identity string, costs, rewards []gamedata.Reward) error {
	if identity == "" {
		return fmt.Errorf("player: missing wallet exchange identity")
	}

	if s.state.Spent[identity] {
		return nil
	}
	next := cloneWallet(s.state)
	if err := exchangeCurrency(&next.Currency, costs, rewards); err != nil {
		return err
	}
	next.Spent[identity] = true
	return s.commit(ctx, next, entry("spent", identity, []byte("true"))...)
}

func (s *Wallet) CanExchange(ctx command.Context, costs, rewards []gamedata.Reward) error {
	c := s.Snapshot(ctx)
	return exchangeCurrency(&c, costs, rewards)
}

func exchangeCurrency(c *Currency, costs, rewards []gamedata.Reward) error {
	value := func(t uint64) *uint64 {
		switch t {
		case 2:
			return &c.Jewelry
		case 3:
			return &c.FreeJewelry
		case 4:
			return &c.Gold
		case 12:
			return &c.Catalyst
		case 20:
			return &c.Mileage
		case 22:
			return &c.HopePowder
		case 68:
			return &c.EquipMileage
		}
		return nil
	}
	for _, r := range costs {
		v := value(r.Type)
		if v == nil {
			return fmt.Errorf("player: invalid or insufficient currency %d (id=%d required=%d have=0 reason=unsupported_type)", r.Type, r.ID, r.Count)
		}
		if r.ID != 0 {
			return fmt.Errorf("player: invalid or insufficient currency %d (id=%d required=%d have=%d reason=nonzero_currency_id)", r.Type, r.ID, r.Count, *v)
		}
		if r.Count == 0 {
			return fmt.Errorf("player: invalid or insufficient currency %d (id=%d required=%d have=%d reason=zero_cost)", r.Type, r.ID, r.Count, *v)
		}
		if *v < r.Count {
			return fmt.Errorf("player: invalid or insufficient currency %d (id=%d required=%d have=%d reason=insufficient)", r.Type, r.ID, r.Count, *v)
		}
		*v -= r.Count
	}
	for _, r := range rewards {
		v := value(r.Type)
		if v == nil {
			return fmt.Errorf("player: invalid or overflowing currency %d (id=%d amount=%d have=0 reason=unsupported_type)", r.Type, r.ID, r.Count)
		}
		if r.ID != 0 {
			return fmt.Errorf("player: invalid or overflowing currency %d (id=%d amount=%d have=%d reason=nonzero_currency_id)", r.Type, r.ID, r.Count, *v)
		}
		if r.Count == 0 {
			return fmt.Errorf("player: invalid or overflowing currency %d (id=%d amount=%d have=%d reason=zero_reward)", r.Type, r.ID, r.Count, *v)
		}
		if *v > math.MaxInt64-r.Count || r.Count > math.MaxInt64 {
			return fmt.Errorf("player: invalid or overflowing currency %d (id=%d amount=%d have=%d reason=overflow)", r.Type, r.ID, r.Count, *v)
		}
		*v += r.Count
	}
	return nil
}

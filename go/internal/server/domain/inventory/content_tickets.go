package inventory

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

type PermanentTicketIssuer interface {
	Ensure(command.Context, uint64, bool) ([]byte, error)
}

// ContentTickets shares inventory ownership and grant receipts. Eligibility
// belongs to the gameplay caller; permanent purchase tickets are not freebies.
type ContentTickets struct {
	inventory *Inventory
	types     map[uint64]uint64
}

func NewContentTickets(inventory *Inventory, types map[uint64]uint64) (*ContentTickets, error) {
	if inventory == nil || len(types) == 0 {
		return nil, fmt.Errorf("inventory: missing content ticket dependencies")
	}
	return &ContentTickets{inventory: inventory, types: types}, nil
}

func (s *ContentTickets) Has(ctx command.Context, ticket uint64) bool {
	_, found := s.owned(ctx, ticket)
	return found
}

func (s *ContentTickets) owned(ctx command.Context, ticket uint64) (Item, bool) {
	typ, known := s.types[ticket]
	if !known {
		return Item{}, false
	}
	for _, item := range s.inventory.All(ctx) {
		if item.Type != 19 || item.ID != ticket || item.Count == 0 {
			continue
		}
		if typ == 1 && item.ExpiryTime != 0 {
			continue
		}
		if typ == 2 && item.ExpiryTime == 0 || item.ExpiryTime != 0 && item.ExpiryTime <= uint64(time.Now().UnixMilli()) {
			continue
		}
		return item, true
	}
	return Item{}, false
}

func (s *ContentTickets) Permanent(ticket uint64) bool { return s.types[ticket] == 1 }

func (s *ContentTickets) Ensure(ctx command.Context, ticket uint64, eligible bool) ([]byte, error) {
	if !eligible {
		return nil, nil
	}
	return s.EnsureAll(ctx, []uint64{ticket})
}

func (s *ContentTickets) EnsureAll(ctx command.Context, tickets []uint64) ([]byte, error) {
	if len(tickets) == 0 {
		return nil, nil
	}
	tickets = slices.Clone(tickets)
	slices.Sort(tickets)
	tickets = slices.Compact(tickets)
	wanted := make(map[uint64]bool, len(tickets))
	for _, ticket := range tickets {
		if !s.Permanent(ticket) {
			return nil, fmt.Errorf("inventory: ticket %d is not a permanent content credential", ticket)
		}
		wanted[ticket] = true
	}
	owned := make(map[uint64]Item)
	for _, item := range s.inventory.All(ctx) {
		if item.Type == 19 && item.Count > 0 && wanted[item.ID] {
			if item.ExpiryTime != 0 || item.InvenIndex == 0 || item.InvenIndex > math.MaxInt64 {
				return nil, fmt.Errorf("inventory: invalid permanent credential %d", item.ID)
			}
			owned[item.ID] = item
		}
	}
	var bundle []byte
	for _, ticket := range tickets {
		if _, found := owned[ticket]; found {
			continue
		}
		items, err := s.ensureMissing(ctx, ticket)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			bundle = wire.AppendBytes(bundle, 1, ItemWire(item))
		}
	}
	return bundle, nil
}

// ReconcileGrants accepts only identities whose gameplay ownership has been
// verified by the caller. Saved reward receipts, not today's reward tables,
// establish which permanent tickets were actually earned.
func (s *ContentTickets) ReconcileGrants(ctx command.Context, identities []string) error {
	var tickets []uint64
	for _, identity := range identities {
		for _, item := range s.inventory.GrantedItems(identity) {
			if item.Type == 19 && item.Count > 0 && s.Permanent(item.ID) {
				tickets = append(tickets, item.ID)
			}
		}
	}
	_, err := s.EnsureAll(ctx, tickets)
	return err
}

func (s *ContentTickets) ensureMissing(ctx command.Context, ticket uint64) ([]Item, error) {
	identity := "content-ticket:" + strconv.FormatUint(ticket, 10)
	if !s.inventory.WasGranted(identity) {
		return s.inventory.GrantOnce(ctx, identity, []gamedata.BattleReward{{Type: 19, ID: ticket, Count: 1}})
	}
	items := s.inventory.GrantedItems(identity)
	if len(items) != 1 || items[0].Type != 19 || items[0].ID != ticket || items[0].Count != 1 || items[0].ExpiryTime != 0 || items[0].InvenIndex == 0 || items[0].InvenIndex > math.MaxInt64 {
		return nil, fmt.Errorf("inventory: permanent credential %d grant receipt is incomplete", ticket)
	}
	next := cloneOwnedSnapshot(s.inventory.owned)
	for _, group := range [][]Item{s.inventory.starter, next.Items, next.Storage} {
		for _, item := range group {
			if item.InvenIndex == items[0].InvenIndex {
				return nil, fmt.Errorf("inventory: permanent credential %d instance is occupied", ticket)
			}
		}
	}
	next.Items = append(next.Items, items[0])
	err := s.inventory.commitOwned(ctx, next)
	if err != nil {
		return nil, err
	}
	s.inventory.owned = next
	return items, nil
}

func (s *ContentTickets) Bundle(ctx command.Context, ticket uint64) []byte {
	if item, owned := s.owned(ctx, ticket); owned {
		return wire.AppendBytes(nil, 1, ItemWire(item))
	}
	return nil
}

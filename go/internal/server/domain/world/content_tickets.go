package world

import (
	"slices"

	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/domain/inventory"
)

func (s *Service) AttachContentTickets(tickets *inventory.ContentTickets) { s.credentials = tickets }

func (s *Service) ReconcileContentTickets(ctx command.Context) error {
	if s.credentials == nil {
		return nil
	}
	var identities []string
	for _, quest := range s.state.AllClearedQuests() {
		identities = append(identities, questRewardIdentity(quest.PackID, quest.QuestID, quest.Difficulty)+":items")
	}
	if s.storyCatalog != nil {
		for id := range s.storyCatalog.Packs {
			if s.packPurchased(id) {
				identities = append(identities, packPurchaseIdentity(id)+":items")
			}
		}
	}
	for id := range s.fieldPacks {
		if s.packPurchased(id) {
			identities = append(identities, packPurchaseIdentity(id)+":items")
		}
	}
	slices.Sort(identities)
	return s.credentials.ReconcileGrants(ctx, slices.Compact(identities))
}

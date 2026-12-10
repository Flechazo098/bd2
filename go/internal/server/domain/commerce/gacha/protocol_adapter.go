package gacha

import (
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	assets "bd2server/internal/server/domain/inventory"
	"bd2server/internal/server/domain/roster"
	"bd2server/internal/server/protocol/wire"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

func (s *Service) Handle(ctx command.Context, path string, request []byte) (int, []byte, bool, error) {
	if path != "/GachaLog" && path != "/GachaInfo" && path != "/GachaBuy" && path != "/GachaMultiBuy" && path != "/GachaPointExchange" && path != "/GachaPointManualExchange" && path != "/GachaBuyPreview" && path != "/GachaBuyPreviewLock" && path != "/GachaSelectionSave" && path != "/CashShopPurchaseCountInfo" && path != "/CashShopBuy" {
		return 0, nil, false, nil
	}
	if ctx.SessionID == "" && path != "/GachaInfo" && path != "/CashShopPurchaseCountInfo" {
		return 0, nil, true, fmt.Errorf("gacha: %s requires an authenticated session", path)
	}
	seq, found, err := wire.Varint(request, 1)
	if err != nil || !found || seq == 0 {
		return 0, nil, true, fmt.Errorf("gacha: %s invalid sequence", path)
	}
	switch path {
	case "/GachaLog":
		return s.gachaHistory(ctx, request)
	case "/GachaInfo":
		return 145, s.gachaInfo(), true, nil
	case "/GachaBuyPreview":
		return s.preview(ctx, request)
	case "/GachaBuyPreviewLock":
		return s.lockPreview(ctx, request)
	case "/GachaBuy":
		return s.buy(ctx, request, seq)
	case "/GachaMultiBuy":
		return s.multiBuy(ctx, request, seq)
	case "/GachaPointExchange":
		return s.pointExchange(ctx, request, seq)
	case "/GachaPointManualExchange":
		return s.manualPointExchange(ctx, request, seq)
	case "/GachaSelectionSave":
		return s.saveSelection(ctx, request)
	case "/CashShopPurchaseCountInfo":
		var response []byte
		for _, count := range s.PurchaseCountDBInfos(ctx) {
			response = wire.AppendBytes(response, 1, count)
		}
		return 432, response, true, nil
	case "/CashShopBuy":
		return s.confirm(ctx, request)
	default:
		return 0, nil, false, nil
	}
}

// PurchaseCountDBInfos returns the same persisted cash-product purchase state
// used by /CashShopPurchaseCountInfo. LoginUser consumes this method too, so
// both protocol surfaces remain consistent after a restart.
func (s *Service) PurchaseCountDBInfos(ctx command.Context) [][]byte {
	products := []struct {
		group, id uint64
		bought    bool
	}{}
	if s.design != nil {
		_, infiniteBought := s.collection.Grant(s.infiniteGrant())
		products = append(products, struct {
			group, id uint64
			bought    bool
		}{s.design.ProductGroupID, s.design.ProductID, infiniteBought})
	}
	for _, group := range s.regular.Groups() {
		if group.CashProductGroupID == 0 || group.CashProductID == 0 {
			continue
		}
		_, bought := s.collection.Grant(fmt.Sprintf("cash-product:%d:%d", group.CashProductGroupID, group.CashProductID))
		products = append(products, struct {
			group, id uint64
			bought    bool
		}{group.CashProductGroupID, group.CashProductID, bought})
	}
	var result [][]byte
	for _, product := range products {
		if !product.bought {
			continue
		}
		count := wire.AppendVarint(nil, 1, product.group)
		count = wire.AppendVarint(count, 2, product.id)
		count = wire.AppendVarint(count, 4, 1)
		result = append(result, count)
	}
	return result
}

func (s *Service) saveSelection(ctx command.Context, request []byte) (int, []byte, bool, error) {
	var selections []roster.GachaSelection
	if err := wire.Walk(request, func(field wire.Field) error {
		if field.Number != 2 {
			return nil
		}
		if field.Type != 2 {
			return errors.New("gacha: invalid selection entry")
		}
		groupID, groupFound, err := wire.Varint(field.Value, 1)
		if err != nil || !groupFound {
			return errors.New("gacha: selection group missing")
		}
		slot, _, err := wire.Varint(field.Value, 2) // slot zero is omitted by protobuf
		if err != nil {
			return err
		}
		itemID, _, err := wire.Varint(field.Value, 3)
		if err != nil {
			return err
		}
		selections = append(selections, roster.GachaSelection{GroupID: groupID, Slot: slot, ItemID: itemID})
		return nil
	}); err != nil {
		return 198, nil, true, err
	}
	if len(selections) == 0 {
		return 198, nil, true, errors.New("gacha: empty selection")
	}
	groupID := selections[0].GroupID
	group, ok := s.regular.Group(groupID)
	var count, changeLimit uint64
	var itemIDs []uint64
	if ok && group.GachaType == 1 && group.GachaSubType == 1 {
		count, changeLimit = group.SelectCount, group.SelectionChangeCount
		for _, gachaID := range []uint64{group.OneTimeGachaID, group.TenTimeGachaID} {
			itemIDs = append(itemIDs, s.regular.FiveStarIDs(gachaID)...)
		}
	} else if s.equipmentCatalog != nil {
		if equipment, found := s.equipmentCatalog.Group(groupID); found {
			count, changeLimit = equipment.SelectCount, equipment.SelectionChangeCount
			if count != 0 {
				itemIDs = s.equipmentCatalog.SelectionItems(equipment)
			}
		}
	}
	if count == 0 {
		return 198, nil, true, fmt.Errorf("gacha: group %d does not support selection", groupID)
	}
	// The client clears an incomplete set with one GroupId-only message.
	if len(selections) == 1 && selections[0].Slot == 0 && selections[0].ItemID == 0 {
		if err := s.collection.SaveGachaSelections(ctx, groupID, nil, changeLimit); err != nil {
			return 198, nil, true, err
		}
		return 198, nil, true, nil
	}
	expected := int(count)
	if len(selections) != expected {
		return 198, nil, true, fmt.Errorf("gacha: group %d requires %d selections, got %d", groupID, expected, len(selections))
	}
	validItems := make(map[uint64]bool)
	for _, id := range itemIDs {
		validItems[id] = true
	}
	seenSlots := make(map[uint64]bool, len(selections))
	seenItems := make(map[uint64]bool, len(selections))
	for _, selection := range selections {
		if selection.GroupID != groupID || selection.Slot >= uint64(expected) || seenSlots[selection.Slot] || seenItems[selection.ItemID] || !validItems[selection.ItemID] {
			return 198, nil, true, fmt.Errorf("gacha: invalid 12PICK selection group=%d slot=%d item=%d", selection.GroupID, selection.Slot, selection.ItemID)
		}
		seenSlots[selection.Slot] = true
		seenItems[selection.ItemID] = true
	}
	if err := s.collection.SaveGachaSelections(ctx, groupID, selections, changeLimit); err != nil {
		return 198, nil, true, err
	}
	return 198, nil, true, nil
}

func (s *Service) lockPreview(ctx command.Context, request []byte) (int, []byte, bool, error) {
	if s.design == nil {
		return 175, nil, true, errors.New("gacha: infinite gacha is not scheduled")
	}
	eventIndex, found, err := wire.Varint(request, 2)
	if err != nil || !found || eventIndex == 0 {
		return 175, nil, true, errors.New("gacha: missing preview event index")
	}
	if err := s.collection.LockPreview(ctx, eventIndex); err != nil {
		return 175, nil, true, err
	}
	// no separate PacketCodeTypeProto member for the lock RPC.
	// It is a sub-operation of GachaBuyPreview and the client callback only
	// parses the empty response, so it uses the parent packet code.
	return 175, nil, true, nil
}

func (s *Service) multiBuy(ctx command.Context, request []byte, seq uint64) (int, []byte, bool, error) {
	const maxBatchSize = 256
	var ids []uint64
	appendID := func(id uint64) error {
		if id == 0 || id > 1<<31-1 || len(ids) >= maxBatchSize {
			return errors.New("gacha: invalid daily free batch ID or size")
		}
		ids = append(ids, id)
		return nil
	}
	if err := wire.Walk(request, func(field wire.Field) error {
		if field.Number != 2 {
			return nil
		}
		switch field.Type {
		case 0:
			id, n := binary.Uvarint(field.Value)
			if n <= 0 {
				return fmt.Errorf("%w: field %d varint is truncated", wire.ErrMalformed, field.Number)
			}
			return appendID(id)
		case 2:
			for packed := field.Value; len(packed) != 0; {
				id, n := binary.Uvarint(packed)
				if n <= 0 {
					return fmt.Errorf("%w: field %d packed varint is truncated", wire.ErrMalformed, field.Number)
				}
				if err := appendID(id); err != nil {
					return err
				}
				packed = packed[n:]
			}
			return nil
		default:
			return errors.New("gacha: invalid daily free batch ID wire type")
		}
	}); err != nil {
		return 146, nil, true, err
	}
	if len(ids) == 0 {
		return 146, nil, true, errors.New("gacha: empty daily free batch")
	}
	identity := fmt.Sprintf("multi-gacha:session:%s:seq:%d", s.loginIdentity(ctx), seq)
	var canonical []byte
	for _, id := range ids {
		canonical = binary.AppendUvarint(canonical, id)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(canonical))
	if response, found, err := s.collection.GachaBatchResponse(ctx, identity, digest); found || err != nil {
		return 146, response, true, err
	}
	// Validate the complete batch before a single allowance or reward changes.
	// Counts are accumulated per group so repeated IDs cannot evade the limit.
	day := dailyResetKey(s.now())
	requested := make(map[uint64]uint64)
	for _, id := range ids {
		groupID, allowance := uint64(0), uint64(0)
		if design, found := s.regular.Gacha(id); found {
			group, grouped := s.regular.GroupForGacha(id)
			if grouped && group.OneTimeGachaID == id && design.Count == 1 {
				groupID, allowance = group.ID, design.FreeCountDay
			}
		} else if s.equipmentCatalog != nil {
			if design, found := s.equipmentCatalog.Gacha(id); found && !design.TicketOnly && design.Count == 1 {
				if s.equipmentInventory == nil {
					return 146, nil, true, errors.New("gacha: equipment inventory not attached")
				}
				if group, grouped := s.equipmentCatalog.GroupForGacha(id); grouped && group.OneTimeGachaID == id {
					groupID, allowance = group.ID, design.FreeCountDay
				}
			}
		}
		var open bool
		var allowanceErr error
		allowance, open, allowanceErr = s.dailyAllowance(groupID, allowance, false)
		if allowanceErr != nil {
			return 146, nil, true, allowanceErr
		}
		if allowance == 0 || !open {
			return 146, nil, true, fmt.Errorf("gacha: unavailable daily free gacha %d", id)
		}
		requested[groupID]++
		used := s.collection.GachaDailyCount(day, groupID, 0)
		if used >= allowance || requested[groupID] > allowance-used {
			return 146, nil, true, fmt.Errorf("gacha: daily free batch exceeds allowance group=%d", groupID)
		}
	}
	var response []byte
	for slot, id := range ids {
		subrequest := wire.AppendVarint(wire.AppendVarint(nil, 1, seq), 2, id)
		slotIdentity := fmt.Sprintf("%s:slot:%d:id:%d", identity, slot, id)
		_, single, _, err := s.buyWithIdentity(ctx, subrequest, seq, slotIdentity)
		if err != nil {
			return 146, nil, true, fmt.Errorf("gacha: daily free batch slot %d: %w", slot, err)
		}
		result := wire.AppendVarint(nil, 1, id)
		if err := wire.Walk(single, func(field wire.Field) error {
			// Single-buy fields 1..5 correspond to multi-result fields 2..6.
			switch field.Type {
			case 0:
				value, n := binary.Uvarint(field.Value)
				if n <= 0 {
					return fmt.Errorf("%w: field %d varint is truncated", wire.ErrMalformed, field.Number)
				}
				result = wire.AppendVarint(result, field.Number+1, value)
			case 2:
				result = wire.AppendBytes(result, field.Number+1, field.Value)
			default:
				return errors.New("gacha: unexpected single-buy response wire type")
			}
			return nil
		}); err != nil {
			return 146, nil, true, err
		}
		response = wire.AppendBytes(response, 1, result)
	}
	if err := s.collection.RecordGachaBatch(ctx, identity, digest, response); err != nil {
		return 146, nil, true, err
	}
	return 146, response, true, nil
}

func (s *Service) buy(ctx command.Context, request []byte, seq uint64) (int, []byte, bool, error) {
	return s.buyWithIdentity(ctx, request, seq, "")
}

func (s *Service) buyWithIdentity(ctx command.Context, request []byte, seq uint64, identity string) (int, []byte, bool, error) {
	id, found, err := wire.Varint(request, 2)
	if err != nil || !found || id == 0 {
		return 146, nil, true, errors.New("gacha: missing gacha id")
	}
	buyType, _, err := wire.Varint(request, 3)
	if err != nil || buyType > 3 {
		return 146, nil, true, fmt.Errorf("gacha: unsupported buy type %d", buyType)
	}
	var tickets []assets.Item
	if err := wire.Walk(request, func(field wire.Field) error {
		if field.Number != 4 {
			return nil
		}
		if field.Type != 2 {
			return errors.New("gacha: invalid ticket info")
		}
		var item assets.Item
		var found bool
		var parseErr error
		if item.InvenIndex, found, parseErr = wire.Varint(field.Value, 1); parseErr != nil || !found {
			return errors.New("gacha: ticket inventory index missing")
		}
		item.ID, _, parseErr = wire.Varint(field.Value, 2)
		if parseErr != nil {
			return parseErr
		}
		item.Type, _, parseErr = wire.Varint(field.Value, 3)
		if parseErr != nil {
			return parseErr
		}
		item.Count, _, parseErr = wire.Varint(field.Value, 4)
		if parseErr != nil {
			return parseErr
		}
		if item.Type != 8 || item.Count == 0 {
			return errors.New("gacha: unsupported ticket")
		}
		tickets = append(tickets, item)
		return nil
	}); err != nil {
		return 146, nil, true, err
	}
	if s.first != nil && id == s.first.GachaID {
		return s.confirmFirstGacha(ctx, request, seq, buyType, tickets, identity)
	}
	design, ok := s.regular.Gacha(id)
	if !ok && s.equipmentCatalog != nil {
		if equipment, found := s.equipmentCatalog.Gacha(id); found {
			return s.buyEquipmentWithIdentity(ctx, seq, buyType, tickets, equipment, identity)
		}
	}
	if !ok {
		return 146, nil, true, fmt.Errorf("gacha: unsupported regular gacha id=%d", id)
	}
	group, knownGroup := s.regular.GroupForGacha(id)
	if !knownGroup {
		group = gamedata.GachaGroupDesign{ID: id, PointCount: 1}
	}
	if identity == "" {
		identity = s.requestIdentity(ctx, id, seq)
	}
	var elementDigest string
	if group.GachaSubType == 2 {
		element, _, parseErr := wire.Varint(request, 5)
		if parseErr != nil {
			return 146, nil, true, parseErr
		}
		design, err = s.regular.ElementGacha(id, element)
		if err != nil {
			return 146, nil, true, err
		}
		canonical := binary.AppendUvarint(nil, buyType)
		canonical = binary.AppendUvarint(canonical, element)
		var ticketCount uint64
		for _, ticket := range tickets {
			if ticket.Count > uint64(design.Count)-ticketCount {
				return 146, nil, true, errors.New("gacha: invalid element ticket count")
			}
			ticketCount += ticket.Count
			for _, value := range []uint64{ticket.InvenIndex, ticket.ID, ticket.Type, ticket.Count} {
				canonical = binary.AppendUvarint(canonical, value)
			}
		}
		if buyType != 1 || ticketCount != uint64(design.Count) {
			return 146, nil, true, errors.New("gacha: element draw requires exact ticket payment")
		}
		elementDigest = fmt.Sprintf("%x", sha256.Sum256(canonical))
		if response, found, replayErr := s.collection.GachaBatchResponse(ctx, identity+":response", elementDigest); found || replayErr != nil {
			return 146, response, true, replayErr
		}
	}
	grant, already := s.collection.Grant(identity)
	isDailyFree := buyType == 0 && design.Count == 1 && design.FreeCountDay != 0 && knownGroup
	var freeDailyLimit uint64
	if isDailyFree && !already {
		var open bool
		freeDailyLimit, open, err = s.dailyAllowance(group.ID, design.FreeCountDay, false)
		if err != nil {
			return 146, nil, true, err
		}
		if !open {
			return 146, nil, true, fmt.Errorf("gacha: daily free schedule is closed for group %d", group.ID)
		}
	}
	isDailyPaid := buyType == 2 && design.Count == 1 && design.DailyPayGachaCount != 0 && design.DailyPayGachaPriceCount != 0 && knownGroup
	var paidDailyLimit uint64
	if isDailyPaid && !already {
		var open bool
		paidDailyLimit, open, err = s.dailyAllowance(group.ID, design.DailyPayGachaCount, true)
		if err != nil {
			return 146, nil, true, err
		}
		if !open {
			return 146, nil, true, fmt.Errorf("gacha: daily paid schedule is closed for group %d", group.ID)
		}
	}
	isMoonrise := buyType == 3 && design.PriceType == 19 && design.PriceID != 0 && knownGroup && group.GachaSubType == 1 && group.SelectCount != 0 && group.CashProductID != 0
	completionGrant := fmt.Sprintf("special-gacha:%d:%d", group.ID, id)
	validOrdinary := buyType == 1 && (design.PriceType == 2 || design.PriceType == 3 || design.TicketOnly)
	if !isDailyFree && !isDailyPaid && !isMoonrise && !validOrdinary {
		priceType := uint64(0)
		priceType = design.PriceType
		return 146, nil, true, fmt.Errorf("gacha: unsupported regular gacha id=%d buyType=%d priceType=%d (server never substitutes diamonds for another currency)", id, buyType, priceType)
	}
	if buyType != 1 && len(tickets) != 0 {
		return 146, nil, true, errors.New("gacha: discounted or content-ticket draw cannot use ordinary gacha tickets")
	}
	for _, ticket := range tickets {
		allowed := slices.Contains(design.TicketIDs, ticket.ID)
		if !allowed {
			return 146, nil, true, fmt.Errorf("gacha: ticket %d is not valid for gacha %d", ticket.ID, id)
		}
	}
	if isMoonrise && !already {
		if _, completed := s.collection.Grant(completionGrant); completed {
			return 146, nil, true, errors.New("gacha: Moonrise product already drawn")
		}
	}
	var moonriseSelected []uint64
	if isMoonrise && !already {
		selections := s.collection.GachaSelections(group.ID)
		if len(selections) != int(group.SelectCount) {
			return 146, nil, true, fmt.Errorf("gacha: special selection group %d has %d choices, want %d", group.ID, len(selections), group.SelectCount)
		}
		moonriseSelected = make([]uint64, len(selections))
		for i, selection := range selections {
			moonriseSelected[i] = selection.ItemID
		}
	}
	var historyCost []byte
	stepUpGroupID, stepDesign, isStepUp := s.stepForGacha(id)
	if isStepUp && !already {
		completed := s.collection.StepUpProgress(stepUpGroupID)
		if completed+1 != stepDesign.Step {
			return 146, nil, true, fmt.Errorf("gacha: step-up group %d completed=%d cannot buy step=%d", stepUpGroupID, completed, stepDesign.Step)
		}
	}
	if !already {
		if group.BuyLimitCount != 0 && s.collection.GachaUser(group.ID).TotalBuyCount+uint64(design.Count) > group.BuyLimitCount {
			return 146, nil, true, fmt.Errorf("gacha: group %d buy limit %d exhausted", group.ID, group.BuyLimitCount)
		}
		day := dailyResetKey(s.now())
		var dailyLimit uint64
		if isDailyFree {
			dailyLimit = freeDailyLimit
		} else if isDailyPaid {
			dailyLimit = paidDailyLimit
		}
		if dailyLimit != 0 && s.collection.GachaDailyCount(day, group.ID, buyType) >= dailyLimit {
			return 146, nil, true, fmt.Errorf("gacha: daily draw exhausted group=%d buyType=%d", group.ID, buyType)
		}
		var ticketCount uint64
		for _, ticket := range tickets {
			if ticket.Count > uint64(design.Count)-ticketCount {
				return 146, nil, true, errors.New("gacha: invalid ticket count")
			}
			ticketCount += ticket.Count
		}
		if ticketCount > uint64(design.Count) || (buyType != 1 && ticketCount != 0) || (!design.TicketOnly && design.PriceType != 3 && ticketCount != 0) {
			return 146, nil, true, errors.New("gacha: invalid ticket count")
		}
		var roll []uint64
		var fixedStates []roster.GachaFixedState
		var selectionApplySortIDs []uint64
		if isMoonrise {
			roll, err = design.RollSpecialSelection(moonriseSelected)
			for i := uint64(0); i < s.regular.SpecialSelectionCount(id); i++ {
				selectionApplySortIDs = append(selectionApplySortIDs, i)
			}
		} else if fixed, found := s.regular.Fixed(group.FixedID); found && design.FixedCostumeID == 0 {
			var fixedResult gamedata.GachaFixedRoll
			var selected, normalSelected, pitySelected []uint64
			if group.GachaSubType == 1 {
				for _, choice := range s.collection.GachaSelections(group.ID) {
					selected = append(selected, choice.ItemID)
				}
			}
			if !group.UseSelectionOnlyFixedApply {
				normalSelected = selected
			}
			if group.IsSelectedFromPity || group.UseSelectionOnlyFixedApply {
				pitySelected = selected
			}
			roll, fixedResult, err = design.RollWithCostumeFixedSelection(s.collection.GachaFixedCount(group.FixedID, 0), s.collection.GachaFixedCount(group.FixedID, 1), fixed, normalSelected, pitySelected)
			if err == nil {
				fixedStates = costumeFixedStates(fixed, fixedResult)
				fixedStates = s.completeSharedFixedStates(fixed.ID, fixedStates)
				for _, sortID := range fixedResult.SelectionSorts {
					selectionApplySortIDs = append(selectionApplySortIDs, uint64(sortID))
				}
			}
		} else {
			roll, err = design.Roll()
		}
		if err != nil {
			return 146, nil, true, err
		}
		// Generate and validate the complete reward before mutating any cost
		// domain. The enclosing session transaction remains the final atomic
		// boundary, but deterministic business errors can no longer consume a
		// ticket or currency first.
		if len(tickets) != 0 {
			if s.inventory == nil {
				return 146, nil, true, errors.New("gacha: inventory not attached")
			}
			if err := s.inventory.CanConsume(ctx, tickets); err != nil {
				return 146, nil, true, err
			}
		}
		var moonriseCost []assets.Item
		if isMoonrise {
			if s.inventory == nil {
				return 146, nil, true, errors.New("gacha: inventory not attached")
			}
			moonriseCost, err = s.inventory.SelectMutable(ctx, design.PriceType, design.PriceID, design.Price)
			if err != nil {
				return 146, nil, true, err
			}
		}
		var charge uint64
		var chargePaid bool
		switch {
		case isDailyPaid:
			charge, chargePaid = design.DailyPayGachaPriceCount, true
		case !isDailyFree && !isMoonrise && !design.TicketOnly:
			remaining := uint64(design.Count) - ticketCount
			charge = design.Price / uint64(design.Count) * remaining
			chargePaid = design.PriceType == 2
		}
		var freeCharge, paidCharge uint64
		if charge != 0 {
			currency := s.wallet.Snapshot(ctx)
			if chargePaid && currency.Jewelry < charge {
				return 146, nil, true, errors.New("gacha: insufficient paid jewelry")
			}
			if chargePaid {
				paidCharge = charge
			} else {
				freeCharge = min(currency.FreeJewelry, charge)
				paidCharge = charge - freeCharge
				if currency.Jewelry < paidCharge {
					return 146, nil, true, errors.New("gacha: insufficient jewelry")
				}
			}
		}
		if len(tickets) != 0 {
			if err := s.inventory.Consume(ctx, tickets); err != nil {
				return 146, nil, true, err
			}
		}
		switch {
		case isDailyFree:
			// The daily allowance is the complete cost.
		case isDailyPaid:
			if _, err := s.wallet.SpendJewelryOnce(ctx, identity, charge); err != nil {
				return 146, nil, true, err
			}
		case isMoonrise:
			if err := s.inventory.Consume(ctx, moonriseCost); err != nil {
				return 146, nil, true, err
			}
		default:
			if charge != 0 {
				if chargePaid {
					if _, err := s.wallet.SpendJewelryOnce(ctx, identity, charge); err != nil {
						return 146, nil, true, err
					}
				} else {
					if _, err := s.wallet.SpendTotalJewelryOnce(ctx, identity, charge); err != nil {
						return 146, nil, true, err
					}
				}
			}
		}
		historyCost = append(historyConsumedTickets(tickets), historyConsumedTickets(moonriseCost)...)
		if freeCharge != 0 {
			historyCost = append(historyCost, historyConsumedTickets([]assets.Item{{Type: 3, Count: freeCharge}})...)
		}
		if paidCharge != 0 {
			historyCost = append(historyCost, historyConsumedTickets([]assets.Item{{Type: 2, Count: paidCharge}})...)
		}
		purchase := roster.GachaPurchase{Group: group, BuyType: buyType, Fixed: fixedStates, SelectionApplySortIDs: selectionApplySortIDs}
		if isMoonrise {
			purchase.CompletionGrant = completionGrant
		}
		if dailyLimit != 0 {
			purchase.DailyKey = day
			purchase.DailyLimit = dailyLimit
		}
		if isStepUp {
			purchase.StepUpGroupID = stepUpGroupID
			purchase.StepUpStep = stepDesign.Step
		}
		grant, err = s.collection.GrantRegularPurchase(ctx, identity, roll, s.regular, purchase)
		if err != nil {
			return 146, nil, true, err
		}
	}
	if err := s.creditOverflow(ctx, identity, grant); err != nil {
		return 146, nil, true, err
	}
	response := wire.AppendBytes(nil, 1, s.rewardBundle(grant))
	response = wire.AppendVarint(response, 2, grant.GachaPoint)
	for _, fixed := range grant.GachaFixed {
		response = wire.AppendBytes(response, 3, gachaFixedWire(fixed))
	}
	for _, sortID := range grant.SelectionApplySortIDs {
		response = wire.AppendVarint(response, 4, sortID)
	}
	if !already {
		if err := s.recordHistory(ctx, identity, group.ID, id, buyType, uint64(design.Count), group.GachaType, group.PickUpCostumeID, response, grant, historyCost); err != nil {
			return 146, nil, true, err
		}
	}
	if elementDigest != "" {
		if err := s.collection.RecordGachaBatch(ctx, identity+":response", elementDigest, response); err != nil {
			return 146, nil, true, err
		}
	}
	if !already && s.onDraw != nil {
		if err := s.onDraw(ctx, group.ID, uint64(design.Count)); err != nil {
			return 146, nil, true, fmt.Errorf("gacha: draw mission: %w", err)
		}
	}
	return 146, response, true, nil
}

// Scheduled equipment draws update GachaUser/GachaFixed accounting. Standalone
// ticket-only draws have no schedule group and persist only their idempotency
// marker plus the generated equipment instances.
func (s *Service) buyEquipmentWithIdentity(ctx command.Context, seq, buyType uint64, tickets []assets.Item, design gamedata.EquipmentGacha, identity string) (int, []byte, bool, error) {
	if s.equipmentInventory == nil {
		return 146, nil, true, errors.New("gacha: equipment inventory not attached")
	}
	isDailyFree := buyType == 0 && !design.TicketOnly && design.Count == 1 && design.FreeCountDay != 0
	isDailyPaid := buyType == 2 && !design.TicketOnly && design.Count == 1 && design.DailyPayGachaCount != 0 && design.DailyPayGachaPriceCount != 0
	if (buyType != 1 && !isDailyFree && !isDailyPaid) || (!design.TicketOnly && design.PriceType != 3) {
		return 146, nil, true, fmt.Errorf("gacha: unsupported equipment buy type %d", buyType)
	}
	if design.TicketOnly && len(tickets) == 0 {
		return 146, nil, true, errors.New("gacha: ticket-only equipment draw requires a ticket")
	}
	for _, ticket := range tickets {
		allowed := slices.Contains(design.TicketIDs, ticket.ID)
		if !allowed {
			return 146, nil, true, fmt.Errorf("gacha: ticket %d is not valid for equipment gacha %d", ticket.ID, design.ID)
		}
	}
	group, hasGroup := s.equipmentCatalog.GroupForGacha(design.ID)
	if !hasGroup && !design.TicketOnly {
		return 146, nil, true, fmt.Errorf("gacha: equipment gacha %d has no group", design.ID)
	}
	if (isDailyFree || isDailyPaid) && len(tickets) != 0 {
		return 146, nil, true, errors.New("gacha: discounted equipment draw cannot use tickets")
	}
	if identity == "" {
		identity = s.requestIdentity(ctx, design.ID, seq)
	}
	grant, already := s.collection.Grant(identity)
	var dailyLimit uint64
	if (isDailyFree || isDailyPaid) && !already {
		var open bool
		var err error
		base := design.FreeCountDay
		if isDailyPaid {
			base = design.DailyPayGachaCount
		}
		dailyLimit, open, err = s.dailyAllowance(group.ID, base, isDailyPaid)
		if err != nil {
			return 146, nil, true, err
		}
		if !open {
			return 146, nil, true, fmt.Errorf("gacha: daily equipment schedule is closed for group %d", group.ID)
		}
	}
	historyCost := historyConsumedTickets(tickets)
	var entries []assets.Equipment
	if already {
		for sort := 0; sort < design.Count; sort++ {
			entry, found := s.equipmentInventory.Granted(fmt.Sprintf("%s:equip:%d", identity, sort))
			if !found {
				return 146, nil, true, fmt.Errorf("gacha: equipment retry %s missing slot %d", identity, sort)
			}
			entries = append(entries, entry)
		}
	} else {
		if dailyLimit != 0 && s.collection.GachaDailyCount(dailyResetKey(s.now()), group.ID, buyType) >= dailyLimit {
			return 146, nil, true, fmt.Errorf("gacha: daily equipment draw exhausted group=%d", group.ID)
		}
		var selected []uint64
		if group.SelectCount != 0 {
			for _, choice := range s.collection.GachaSelections(group.ID) {
				if design.Grades[choice.ItemID] != 4 {
					return 146, nil, true, errors.New("gacha: selected equipment is absent from this draw")
				}
				selected = append(selected, choice.ItemID)
			}
			if uint64(len(selected)) != group.SelectCount {
				return 146, nil, true, fmt.Errorf("gacha: equipment group %d requires %d selections", group.ID, group.SelectCount)
			}
		}
		var ticketCount uint64
		for _, ticket := range tickets {
			if ticket.Count > uint64(design.Count)-ticketCount {
				return 146, nil, true, errors.New("gacha: invalid equipment ticket count")
			}
			ticketCount += ticket.Count
		}
		if ticketCount > uint64(design.Count) || (design.TicketOnly && ticketCount != uint64(design.Count)) {
			return 146, nil, true, errors.New("gacha: invalid equipment ticket count")
		}
		if ticketCount != 0 {
			if s.inventory == nil {
				return 146, nil, true, errors.New("gacha: inventory not attached")
			}
			if err := s.inventory.Consume(ctx, tickets); err != nil {
				return 146, nil, true, err
			}
		}
		if remain := uint64(design.Count) - ticketCount; remain != 0 && !isDailyFree {
			if design.TicketOnly {
				return 146, nil, true, errors.New("gacha: ticket-only equipment draw cannot use diamonds")
			}
			charge := design.Price / uint64(design.Count) * remain
			var freeCharge uint64
			if isDailyPaid {
				charge = design.DailyPayGachaPriceCount
				if _, err := s.wallet.SpendJewelryOnce(ctx, identity, charge); err != nil {
					return 146, nil, true, err
				}
			} else {
				freeCharge = min(s.wallet.Snapshot(ctx).FreeJewelry, charge)
				if _, err := s.wallet.SpendTotalJewelryOnce(ctx, identity, charge); err != nil {
					return 146, nil, true, err
				}
			}
			if freeCharge != 0 {
				historyCost = append(historyCost, historyConsumedTickets([]assets.Item{{Type: 3, Count: freeCharge}})...)
			}
			if paidCharge := charge - freeCharge; paidCharge != 0 {
				historyCost = append(historyCost, historyConsumedTickets([]assets.Item{{Type: 2, Count: paidCharge}})...)
			}
		}
		var fixed gamedata.EquipmentFixedDesign
		var priorSR, priorUR uint64
		if !design.TicketOnly {
			group, found := s.equipmentCatalog.GroupForGacha(design.ID)
			if !found {
				return 146, nil, true, errors.New("gacha: equipment group missing")
			}
			fixed, found = s.equipmentCatalog.FixedForGroup(group.ID)
			if !found {
				return 146, nil, true, errors.New("gacha: equipment fixed design missing")
			}
			priorSR = s.collection.GachaFixedCount(fixed.ID, 2)
			priorUR = s.collection.GachaFixedCount(fixed.ID, 3)
		}
		roll, state, err := design.RollWithSelection(priorSR, priorUR, fixed, group, selected)
		if err != nil {
			return 146, nil, true, err
		}
		var fixedStates []roster.GachaFixedState
		if !design.TicketOnly {
			fixedStates = []roster.GachaFixedState{{FixedID: fixed.ID, Type: 2, Count: state.SRCount, ApplySort: state.SRSort}, {FixedID: fixed.ID, Type: 3, Count: state.URCount, ApplySort: state.URSort}}
			fixedStates = s.completeSharedFixedStates(fixed.ID, fixedStates)
		}
		for sort, equipmentID := range roll {
			main, sub, private, err := s.equipmentCatalog.RollOptions(equipmentID)
			if err != nil {
				return 146, nil, true, err
			}
			entry := assets.Equipment{ID: equipmentID, SortID: uint64(sort), Rank: []uint64{0, 0, 0}}
			for _, o := range main {
				entry.MainOption = append(entry.MainOption, assets.EquipmentOption{GroupID: o.GroupID, ID: o.ID})
			}
			for _, o := range sub {
				entry.SubOption = append(entry.SubOption, assets.EquipmentOption{GroupID: o.GroupID, ID: o.ID})
			}
			if private != nil {
				entry.PrivateOption = &assets.EquipmentOption{GroupID: private.GroupID, ID: private.ID}
			}
			saved, err := s.equipmentInventory.GrantGeneratedOnce(ctx, fmt.Sprintf("%s:equip:%d", identity, sort), entry)
			if err != nil {
				return 146, nil, true, err
			}
			entries = append(entries, saved)
		}
		if design.TicketOnly {
			grant, err = s.collection.GrantEquipmentDraw(ctx, identity)
		} else {
			purchase := roster.GachaPurchase{Group: gamedata.GachaGroupDesign{ID: group.ID, PointCount: group.PointCount}, BuyType: buyType, Fixed: fixedStates, SelectionApplySortIDs: state.SelectionSorts}
			if dailyLimit != 0 {
				purchase.DailyKey, purchase.DailyLimit = dailyResetKey(s.now()), dailyLimit
			}
			grant, err = s.collection.GrantEquipmentPurchase(ctx, identity, uint64(len(entries)), purchase)
		}
		if err != nil {
			return 146, nil, true, err
		}
	}
	bundle := []byte{}
	for _, entry := range entries {
		bundle = wire.AppendBytes(bundle, 4, assets.EquipmentWire(entry))
	}
	response := wire.AppendBytes(nil, 1, bundle)
	response = wire.AppendVarint(response, 2, grant.GachaPoint)
	for _, fixed := range grant.GachaFixed {
		response = wire.AppendBytes(response, 3, gachaFixedWire(fixed))
	}
	for _, sortID := range grant.SelectionApplySortIDs {
		response = wire.AppendVarint(response, 4, sortID)
	}
	if !already {
		if err := s.recordHistory(ctx, identity, group.ID, design.ID, buyType, uint64(design.Count), 2, group.PickUpItemID, response, grant, historyCost); err != nil {
			return 146, nil, true, err
		}
	}
	if !already && s.onDraw != nil {
		if err := s.onDraw(ctx, group.ID, uint64(design.Count)); err != nil {
			return 146, nil, true, fmt.Errorf("gacha: equipment draw mission: %w", err)
		}
	}
	return 146, response, true, nil
}

func gachaFixedWire(fixed roster.GachaFixedState) []byte {
	info := wire.AppendVarint(nil, 1, fixed.FixedID)
	info = wire.AppendVarint(info, 2, fixed.Type)
	info = wire.AppendVarint(info, 3, fixed.Count)
	// ApplySortId is signed int32: -1 must be encoded explicitly, otherwise
	// proto3 defaults to slot 0 and falsely labels the first draw guaranteed.
	return wire.AppendVarint(info, 4, uint64(int64(fixed.ApplySort)))
}

func (s *Service) manualPointExchange(ctx command.Context, request []byte, seq uint64) (int, []byte, bool, error) {
	groupID, found, err := wire.Varint(request, 2)
	if err != nil || !found || groupID == 0 {
		return 188, nil, true, errors.New("gacha: missing point exchange group")
	}
	count, found, err := wire.Varint(request, 3)
	if err != nil || !found || count == 0 {
		return 188, nil, true, errors.New("gacha: invalid point exchange count")
	}
	group, ok := s.regular.Group(groupID)
	if !ok || group.PointCount == 0 {
		return 188, nil, true, fmt.Errorf("gacha: group %d does not support point exchange", groupID)
	}
	identity := fmt.Sprintf("gacha-point-manual:%s:%d:seq:%d", s.loginIdentity(ctx), groupID, seq)
	exchange, err := s.collection.ExchangeGachaPoint(ctx, identity, groupID, count)
	if err != nil {
		return 188, nil, true, err
	}
	if _, err := s.wallet.GrantHopePowderOnce(ctx, identity, exchange.Count); err != nil {
		return 188, nil, true, err
	}
	// Manual conversion grants account currency type 22, not a stackable
	// ItemDBInfo. The client's common reward handler applies RepaidCurrency.
	reward := wire.AppendVarint(nil, 2, 22)
	reward = wire.AppendVarint(reward, 3, exchange.Count)
	bundle := wire.AppendBytes(nil, 10, reward)
	return 188, wire.AppendBytes(nil, 1, bundle), true, nil
}

func (s *Service) pointExchange(ctx command.Context, request []byte, seq uint64) (int, []byte, bool, error) {
	groupID, found, err := wire.Varint(request, 2)
	if err != nil || !found || groupID == 0 {
		return 147, nil, true, errors.New("gacha: missing point exchange group")
	}
	selectedItemID, _, err := wire.Varint(request, 3)
	if err != nil {
		return 147, nil, true, errors.New("gacha: invalid point exchange selection")
	}
	if s.equipmentCatalog != nil {
		if group, ok := s.equipmentCatalog.Group(groupID); ok {
			return s.pointExchangeEquipment(ctx, group, selectedItemID, seq)
		}
	}
	group, ok := s.regular.Group(groupID)
	if !ok || group.GachaType != 1 || group.PickUpExchangeCost == 0 {
		return 147, nil, true, fmt.Errorf("gacha: group %d does not support costume point exchange", groupID)
	}
	costumeID := group.PickUpCostumeID
	if selectedItemID != 0 {
		selections := s.collection.GachaSelections(groupID)
		if len(selections) != 1 || selections[0].ItemID != selectedItemID {
			return 147, nil, true, fmt.Errorf("gacha: selection %d is not the saved pickup target for group %d", selectedItemID, groupID)
		}
		costumeID = selectedItemID
	}
	if costumeID == 0 {
		return 147, nil, true, fmt.Errorf("gacha: group %d has no pickup costume", groupID)
	}
	if _, ok := s.regular.Character(costumeID); !ok {
		return 147, nil, true, fmt.Errorf("gacha: pickup costume %d has no character design", costumeID)
	}
	identity := fmt.Sprintf("gacha-point-costume:%s:%d:%d:seq:%d", s.loginIdentity(ctx), groupID, costumeID, seq)
	grant, err := s.collection.GrantGachaPointCostume(ctx, identity, group, costumeID, s.regular)
	if err != nil {
		return 147, nil, true, err
	}
	if err := s.creditOverflow(ctx, identity, grant); err != nil {
		return 147, nil, true, err
	}
	return 147, wire.AppendBytes(nil, 1, s.rewardBundle(grant)), true, nil
}

func (s *Service) pointExchangeEquipment(ctx command.Context, group gamedata.EquipmentGachaGroup, selectedItemID, seq uint64) (int, []byte, bool, error) {
	if s.equipmentInventory == nil {
		return 147, nil, true, errors.New("gacha: equipment inventory not attached")
	}
	if group.ID == 0 || group.PickUpExchangeCost == 0 || group.PickUpItemID == 0 {
		return 147, nil, true, fmt.Errorf("gacha: group %d does not support equipment point exchange", group.ID)
	}
	// Non-selection equipment banners send the proto3 default zero. Refuse a
	// client-supplied item ID so the request cannot exchange points for an
	// arbitrary equipment design.
	if selectedItemID != 0 {
		return 147, nil, true, fmt.Errorf("gacha: equipment group %d does not support pickup selection", group.ID)
	}
	identity := fmt.Sprintf("gacha-point-equipment:%s:%d:%d:seq:%d", s.loginIdentity(ctx), group.ID, group.PickUpItemID, seq)
	equipmentIdentity := identity + ":equip"
	if _, already := s.collection.Grant(identity); already {
		entry, found := s.equipmentInventory.Granted(equipmentIdentity)
		if !found {
			return 147, nil, true, fmt.Errorf("gacha: equipment exchange retry %s is missing its instance", identity)
		}
		bundle := wire.AppendBytes(nil, 4, assets.EquipmentWire(entry))
		return 147, wire.AppendBytes(nil, 1, bundle), true, nil
	}
	if s.collection.GachaUser(group.ID).Point < group.PickUpExchangeCost {
		return 147, nil, true, errors.New("gacha: insufficient equipment pickup exchange point")
	}
	main, sub, private, err := s.equipmentCatalog.RollOptions(group.PickUpItemID)
	if err != nil {
		return 147, nil, true, err
	}
	entry := assets.Equipment{ID: group.PickUpItemID, Rank: []uint64{0, 0, 0}}
	for _, option := range main {
		entry.MainOption = append(entry.MainOption, assets.EquipmentOption{GroupID: option.GroupID, ID: option.ID})
	}
	for _, option := range sub {
		entry.SubOption = append(entry.SubOption, assets.EquipmentOption{GroupID: option.GroupID, ID: option.ID})
	}
	if private != nil {
		entry.PrivateOption = &assets.EquipmentOption{GroupID: private.GroupID, ID: private.ID}
	}
	saved, err := s.equipmentInventory.GrantGeneratedOnce(ctx, equipmentIdentity, entry)
	if err != nil {
		return 147, nil, true, err
	}
	if _, err := s.collection.GrantGachaPointEquipment(ctx, identity, group.ID, group.PickUpExchangeCost); err != nil {
		return 147, nil, true, err
	}
	bundle := wire.AppendBytes(nil, 4, assets.EquipmentWire(saved))
	return 147, wire.AppendBytes(nil, 1, bundle), true, nil
}

func (s *Service) preview(ctx command.Context, request []byte) (int, []byte, bool, error) {
	id, found, err := wire.Varint(request, 2)
	if err != nil || !found {
		return 0, nil, true, fmt.Errorf("gacha: unsupported preview id %d", id)
	}
	if s.first != nil && id == s.first.GachaID {
		return s.previewFirstGacha(ctx, request)
	}
	if s.design == nil {
		return 175, nil, true, errors.New("gacha: infinite gacha is not scheduled")
	}
	if _, bought := s.collection.Grant(s.infiniteGrant()); bought {
		return 175, nil, true, errors.New("gacha: infinite product already purchased")
	}
	if id != s.design.GachaID {
		return 0, nil, true, fmt.Errorf("gacha: unsupported preview id %d", id)
	}
	group, found, err := wire.Varint(request, 3)
	if err != nil || !found || group != s.design.ProductGroupID {
		return 0, nil, true, fmt.Errorf("gacha: unsupported preview product group %d", group)
	}
	product, found, err := wire.Varint(request, 4)
	if err != nil || !found || product != s.design.ProductID {
		return 0, nil, true, fmt.Errorf("gacha: unsupported preview product %d", product)
	}
	if s.previewEventIndex == 0 {
		return 0, nil, true, errors.New("gacha: infinite preview event is not configured")
	}
	roll, err := s.design.Roll()
	if err != nil {
		return 0, nil, true, err
	}
	if err := s.collection.SetPreview(ctx, s.previewEventIndex, roll); err != nil {
		return 0, nil, true, err
	}
	if s.onPreview != nil {
		if err := s.onPreview(ctx); err != nil {
			return 0, nil, true, fmt.Errorf("gacha: update preview mission: %w", err)
		}
	}
	var bundle []byte
	for i, costumeID := range roll {
		costume := wire.AppendVarint(nil, 2, costumeID)
		if i != 0 {
			costume = wire.AppendVarint(costume, 6, uint64(i))
		}
		bundle = wire.AppendBytes(bundle, 3, costume)
	}
	return 175, wire.AppendBytes(nil, 1, bundle), true, nil
}

func (s *Service) confirm(ctx command.Context, request []byte) (int, []byte, bool, error) {
	group, found, err := wire.Varint(request, 3)
	if err != nil || !found {
		return 0, nil, true, fmt.Errorf("gacha: unsupported cash product group %d", group)
	}
	var productID, saleGroup, buyCount uint64
	err = wire.Walk(request, func(field wire.Field) error {
		if field.Number != 4 {
			return nil
		}
		if field.Type != 2 || productID != 0 {
			return errors.New("gacha: invalid product list")
		}
		var parseErr error
		productID, found, parseErr = wire.Varint(field.Value, 1)
		if parseErr != nil || !found {
			return errors.New("gacha: product id missing")
		}
		saleGroup, _, parseErr = wire.Varint(field.Value, 2)
		if parseErr != nil {
			return parseErr
		}
		buyCount, found, parseErr = wire.Varint(field.Value, 3)
		if parseErr != nil || !found {
			return errors.New("gacha: buy count missing")
		}
		return nil
	})
	if err != nil {
		return 0, nil, true, err
	}
	if buyCount != 1 {
		return 0, nil, true, fmt.Errorf("gacha: unsupported product %d sale %d count %d", productID, saleGroup, buyCount)
	}
	for _, cashGroup := range s.regular.Groups() {
		if group != cashGroup.CashProductGroupID || productID != cashGroup.CashProductID || saleGroup != cashGroup.CashSalesGroup {
			continue
		}
		if len(cashGroup.CashRewards) == 0 {
			return 61, nil, true, errors.New("gacha: cash product rewards unavailable")
		}
		productGrant := fmt.Sprintf("cash-product:%d:%d", group, productID)
		ticketGrant := fmt.Sprintf("cash-product-reward:%d:%d:0", group, productID)
		if s.inventory == nil {
			return 61, nil, true, errors.New("gacha: inventory not attached")
		}
		items, err := s.inventory.GrantOnce(ctx, ticketGrant, cashGroup.CashRewards)
		if err != nil {
			return 61, nil, true, err
		}
		if err := s.collection.RecordGrantMarker(ctx, productGrant); err != nil {
			return 61, nil, true, err
		}
		if len(items) == 0 {
			items = s.inventory.GrantedItems(ticketGrant)
		}
		var bundle []byte
		for _, item := range items {
			bundle = wire.AppendBytes(bundle, 1, assets.ItemWire(item))
		}
		return 61, wire.AppendBytes(nil, 1, bundle), true, nil
	}
	if s.design == nil || group != s.design.ProductGroupID || productID != s.design.ProductID || saleGroup != s.design.SaleGroup {
		return 0, nil, true, fmt.Errorf("gacha: unsupported cash product group=%d product=%d", group, productID)
	}
	_, already := s.collection.Grant(s.infiniteGrant())
	grant, err := s.collection.ConfirmInfinite(ctx, s.infiniteGrant(), s.design)
	if err != nil {
		return 0, nil, true, err
	}
	if err := s.creditOverflow(ctx, s.infiniteGrant(), grant); err != nil {
		return 61, nil, true, err
	}
	response := wire.AppendBytes(nil, 1, s.rewardBundle(grant))
	if err := s.recordHistory(ctx, s.infiniteGrant(), s.design.GroupID, s.design.GachaID, 1, uint64(s.design.Count), 1, 0, response, grant, nil); err != nil {
		return 61, nil, true, err
	}
	if !already && s.onDraw != nil {
		if err := s.onDraw(ctx, s.design.GroupID, uint64(s.design.Count)); err != nil {
			return 61, nil, true, fmt.Errorf("gacha: draw mission: %w", err)
		}
	}
	return 61, response, true, nil
}

func (s *Service) rewardBundle(grant roster.CollectionGrant) []byte {
	var bundle []byte
	newCharacters := make(map[uint64]roster.Character, len(grant.CharacterIndices))
	for _, index := range grant.CharacterIndices {
		if character, found := s.collection.CharacterByIndex(index); found {
			newCharacters[character.ConnectPotentialCostume] = character
			bundle = wire.AppendBytes(bundle, 2, roster.CharacterWire(character))
		}
	}
	for _, index := range grant.CostumeIndices {
		if costume, found := s.collection.CostumeByIndex(index); found {
			bundle = wire.AppendBytes(bundle, 3, roster.CostumeWire(costume))
		}
	}
	for position, costumeID := range grant.ViewCostumeIDs {
		sortID := uint64(position)
		if len(grant.ViewCostumeSortIDs) == len(grant.ViewCostumeIDs) {
			sortID = grant.ViewCostumeSortIDs[position]
		}
		view := wire.AppendVarint(nil, 2, costumeID)
		view = wire.AppendVarint(view, 3, 11)
		view = wire.AppendVarint(view, 4, 1)
		bundle = wire.AppendBytes(bundle, 6, view)
		if character, found := newCharacters[costumeID]; found {
			charView := wire.AppendVarint(nil, 2, character.ID)
			charView = wire.AppendVarint(charView, 3, 6)
			charView = wire.AppendVarint(charView, 4, 1)
			if sortID != 0 {
				charView = wire.AppendVarint(charView, 6, sortID)
			}
			bundle = wire.AppendBytes(bundle, 6, charView)
		}
	}
	for _, upgrade := range grant.Upgrades {
		info := wire.AppendVarint(nil, 1, upgrade.InvenIndex)
		info = wire.AppendVarint(info, 2, 11)
		info = wire.AppendVarint(info, 3, upgrade.CostumeID)
		if upgrade.Before != 0 {
			info = wire.AppendVarint(info, 4, upgrade.Before)
		}
		info = wire.AppendVarint(info, 5, upgrade.After)
		if upgrade.SortID != 0 {
			info = wire.AppendVarint(info, 6, upgrade.SortID)
		}
		bundle = wire.AppendBytes(bundle, 9, info)
	}
	for _, exchange := range grant.Exchanges {
		item := wire.AppendVarint(nil, 2, exchange.ExchangeItemID)
		item = wire.AppendVarint(item, 3, exchange.ExchangeItemType)
		item = wire.AppendVarint(item, 4, exchange.ExchangeCount)
		item = wire.AppendVarint(item, 9, exchange.SortID)
		bundle = wire.AppendBytes(bundle, 1, item)
		info := wire.AppendVarint(nil, 1, exchange.OriginalItemType)
		info = wire.AppendVarint(info, 2, exchange.OriginalItemID)
		info = wire.AppendVarint(info, 3, exchange.OriginalCount)
		info = wire.AppendVarint(info, 4, exchange.ExchangeItemType)
		if exchange.ExchangeItemID != 0 {
			info = wire.AppendVarint(info, 5, exchange.ExchangeItemID)
		}
		info = wire.AppendVarint(info, 6, exchange.ExchangeCount)
		if exchange.SortID != 0 {
			info = wire.AppendVarint(info, 7, exchange.SortID)
		}
		bundle = wire.AppendBytes(bundle, 8, info)
	}
	return bundle
}

func (s *Service) gachaInfo() []byte {
	var out []byte
	infinitePurchased := false
	if s.design != nil {
		_, infinitePurchased = s.collection.Grant(s.infiniteGrant())
	}
	if s.schedule != nil {
		for _, entry := range s.schedule.Schedules {
			// The versioned seed is the public schedule, while availability of
			// the one-time infinite product is account state. Once the product
			// grant exists, publishing this group makes the client reopen the
			// preview flow even though the authoritative preview endpoint must
			// reject a second purchase.
			if infinitePurchased && entry.GroupID == s.design.GroupID {
				continue
			}
			if special, ok := s.regular.Group(entry.GroupID); ok && special.GachaSubType == 1 && special.CashProductID != 0 {
				if _, drawn := s.collection.Grant(fmt.Sprintf("special-gacha:%d:%d", special.ID, special.TenTimeGachaID)); drawn {
					continue
				}
			}
			schedule := wire.AppendVarint(nil, 1, entry.GroupID)
			schedule = wire.AppendVarint(schedule, 2, entry.StartTime)
			schedule = wire.AppendVarint(schedule, 3, entry.EndTime)
			if entry.FreeCountBonus {
				schedule = wire.AppendVarint(schedule, 4, 1)
			}
			if entry.CashCountBonus {
				schedule = wire.AppendVarint(schedule, 5, 1)
			}
			out = wire.AppendBytes(out, 1, schedule)
		}
		for _, entry := range s.schedule.StepUps {
			step := wire.AppendVarint(nil, 1, entry.GroupID)
			step = wire.AppendVarint(step, 2, entry.StartTime)
			step = wire.AppendVarint(step, 3, entry.EndTime)
			out = wire.AppendBytes(out, 7, step)
			if completed := s.collection.StepUpProgress(entry.GroupID); completed != 0 {
				user := wire.AppendVarint(nil, 1, entry.GroupID)
				user = wire.AppendVarint(user, 2, completed)
				out = wire.AppendBytes(out, 8, user)
			}
		}
	}
	for _, selection := range s.collection.AllGachaSelections() {
		info := wire.AppendVarint(nil, 1, selection.GroupID)
		if selection.Slot != 0 {
			info = wire.AppendVarint(info, 2, selection.Slot)
		}
		info = wire.AppendVarint(info, 3, selection.ItemID)
		out = wire.AppendBytes(out, 5, info)
	}
	for _, change := range s.collection.GachaSelectionChangeCounts() {
		info := wire.AppendVarint(nil, 1, change.GroupID)
		info = wire.AppendVarint(info, 2, change.Count)
		out = wire.AppendBytes(out, 6, info)
	}
	if s.design != nil && !infinitePurchased {
		preview := s.collection.LatestPreview()
		eventIndex, locked := s.collection.PreviewLock()
		if len(preview) == s.design.Count && eventIndex != 0 {
			var bundle []byte
			for sortID, costumeID := range preview {
				costume := wire.AppendVarint(nil, 2, costumeID)
				if sortID != 0 {
					costume = wire.AppendVarint(costume, 6, uint64(sortID))
				}
				bundle = wire.AppendBytes(bundle, 3, costume)
			}
			persisted := wire.AppendVarint(nil, 1, eventIndex)
			persisted = wire.AppendBytes(persisted, 8, bundle)
			if locked {
				persisted = wire.AppendVarint(persisted, 3, 1)
			}
			out = wire.AppendBytes(out, 9, persisted)
		}
	}
	for _, user := range s.collection.GachaUsersForDay(dailyResetKey(s.now())) {
		info := wire.AppendVarint(nil, 1, user.GroupID)
		info = wire.AppendVarint(info, 2, user.Point)
		info = wire.AppendVarint(info, 3, user.TotalBuyCount)
		info = wire.AppendVarint(info, 4, user.OneFreePickCount)
		info = wire.AppendVarint(info, 5, user.OneCashPickCount)
		info = wire.AppendVarint(info, 6, user.TenFreePickCount)
		info = wire.AppendVarint(info, 7, user.TenCashPickCount)
		info = wire.AppendVarint(info, 8, user.ExchangeItemCount)
		info = wire.AppendVarint(info, 9, user.ExchangeMileageCount)
		out = wire.AppendBytes(out, 2, info)
	}
	for _, fixed := range s.collection.GachaFixedStates() {
		out = wire.AppendBytes(out, 4, gachaFixedWire(fixed))
	}
	return out
}

func (s *Service) previewFirstGacha(ctx command.Context, request []byte) (int, []byte, bool, error) {
	if s.first == nil {
		return 175, nil, true, errors.New("gacha: first gacha is not configured")
	}
	if s.FirstGachaCompleted() {
		return 175, nil, true, errors.New("gacha: first gacha already completed")
	}
	for _, field := range []int{3, 4} {
		value, _, err := wire.Varint(request, field)
		if err != nil || value != 0 {
			return 175, nil, true, errors.New("gacha: first gacha preview cannot use a cash product")
		}
	}
	seq, found, err := wire.Varint(request, 1)
	if err != nil || !found || seq == 0 {
		return 175, nil, true, errors.New("gacha: invalid first gacha preview sequence")
	}
	session := s.loginIdentity(ctx)

	if previous, found := s.firstPreviews[session]; found && previous.sequence == seq {
		return 175, append([]byte(nil), previous.response...), true, nil
	}
	rewards, err := s.first.Roll()
	if err != nil {
		return 175, nil, true, err
	}
	preview := firstGachaPreview{sequence: seq, rewards: append([]gamedata.FirstGachaReward(nil), rewards...), equipment: make(map[int]assets.Equipment)}
	var bundle []byte
	for sortID, reward := range rewards {
		switch reward.Type {
		case 11:
			costume := wire.AppendVarint(nil, 2, reward.ID)
			if sortID != 0 {
				costume = wire.AppendVarint(costume, 6, uint64(sortID))
			}
			bundle = wire.AppendBytes(bundle, 3, costume)
		case 10:
			entry, err := firstGachaEquipment(s.first.EquipmentCatalog(), reward.ID, uint64(sortID))
			if err != nil {
				return 175, nil, true, err
			}
			preview.equipment[sortID] = entry
			bundle = wire.AppendBytes(bundle, 4, assets.EquipmentWire(entry))
		default:
			return 175, nil, true, fmt.Errorf("gacha: unsupported first reward type %d", reward.Type)
		}
	}
	preview.response = wire.AppendBytes(nil, 1, bundle)
	s.firstPreviews[session] = preview
	s.transientVersion++
	if s.onPreview != nil {
		if err := s.onPreview(ctx); err != nil {
			delete(s.firstPreviews, session)
			s.transientVersion++
			return 175, nil, true, fmt.Errorf("gacha: update first preview mission: %w", err)
		}
	}
	return 175, append([]byte(nil), preview.response...), true, nil
}

func (s *Service) confirmFirstGacha(ctx command.Context, _ []byte, seq, buyType uint64, tickets []assets.Item, explicitIdentity string) (int, []byte, bool, error) {
	if s.first == nil || s.equipmentInventory == nil {
		return 146, nil, true, errors.New("gacha: first gacha runtime is not attached")
	}
	if buyType != 1 || len(tickets) != 0 {
		return 146, nil, true, errors.New("gacha: first gacha requires normal free confirmation")
	}
	identity := explicitIdentity
	if identity == "" {
		identity = s.requestIdentity(ctx, s.first.GachaID, seq)
	}
	responseIdentity := identity + ":response"
	if response, found, err := s.collection.GachaBatchResponse(ctx, responseIdentity, firstGachaResponseDigest); found || err != nil {
		return 146, response, true, err
	}
	if s.FirstGachaCompleted() {
		return 146, nil, true, errors.New("gacha: first gacha already completed")
	}
	session := s.loginIdentity(ctx)

	preview, found := s.firstPreviews[session]

	if !found || len(preview.rewards) != s.first.Count {
		return 146, nil, true, errors.New("gacha: first gacha confirmation requires a preview")
	}
	var costumeIDs, costumeSortIDs []uint64
	var equipment []assets.Equipment
	for sortID, reward := range preview.rewards {
		switch reward.Type {
		case 11:
			costumeIDs = append(costumeIDs, reward.ID)
			costumeSortIDs = append(costumeSortIDs, uint64(sortID))
		case 10:
			candidate, ok := preview.equipment[sortID]
			if !ok || candidate.ID != reward.ID {
				return 146, nil, true, fmt.Errorf("gacha: first preview missing equipment slot %d", sortID)
			}
			saved, err := s.equipmentInventory.GrantGeneratedOnce(ctx, fmt.Sprintf("%s:first-equip:%d", identity, sortID), candidate)
			if err != nil {
				return 146, nil, true, err
			}
			equipment = append(equipment, saved)
		default:
			return 146, nil, true, fmt.Errorf("gacha: unsupported first reward type %d", reward.Type)
		}
	}
	grant, err := s.collection.GrantRegularPurchase(ctx, identity, costumeIDs, s.first.CostumeCatalog(), roster.GachaPurchase{
		Group: s.first.Group, BuyType: 1, RewardCount: uint64(s.first.Count), RewardSortIDs: costumeSortIDs,
	})
	if err != nil {
		return 146, nil, true, err
	}
	if err := s.creditOverflow(ctx, identity, grant); err != nil {
		return 146, nil, true, err
	}
	bundle := s.rewardBundle(grant)
	for _, entry := range equipment {
		bundle = wire.AppendBytes(bundle, 4, assets.EquipmentWire(entry))
	}
	response := wire.AppendBytes(nil, 1, bundle)
	if err := s.recordHistory(ctx, identity, s.first.Group.ID, s.first.GachaID, buyType, uint64(s.first.Count), s.first.Group.GachaType, s.first.Group.PickUpCostumeID, response, grant, nil); err != nil {
		return 146, nil, true, err
	}
	if err := s.collection.RecordGachaBatch(ctx, responseIdentity, firstGachaResponseDigest, response); err != nil {
		return 146, nil, true, err
	}
	if s.onDraw != nil {
		if err := s.onDraw(ctx, s.first.Group.ID, uint64(s.first.Count)); err != nil {
			return 146, nil, true, fmt.Errorf("gacha: draw mission: %w", err)
		}
	}
	if s.onPreview != nil {
		if err := s.onPreview(ctx); err != nil {
			return 146, nil, true, fmt.Errorf("gacha: update first gacha mission: %w", err)
		}
	}
	return 146, response, true, nil
}

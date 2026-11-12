package world

import (
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/domain/roster"
	"fmt"
)

func (s *Service) ApplyTalentWaypoint(ctx command.Context, _ string, _ roster.Character, rule gamedata.TalentUseRule, targets []uint64) ([]byte, error) {
	pack, _, _, err := s.TalentFieldContext(ctx)
	if err != nil {
		return nil, err
	}
	if rule.Class != 15 || len(targets) != 1 {
		return nil, fmt.Errorf("world: waypoint talent requires one destination map: pack=%d class=%d level=%d target_count=%d targets=%v", pack, rule.Class, rule.Level, len(targets), targets)
	}
	design, err := s.presentationSource.Waypoint(uint64(pack))
	if err != nil {
		return nil, fmt.Errorf("world: waypoint talent design pack=%d map=%d level=%d: %w", pack, targets[0], rule.Level, err)
	}
	for _, point := range design.Points {
		if point.MapID == targets[0] && s.decks.ActivatedWaypoint(uint64(pack), point.ID) && (len(rule.Values) > 0 && rule.Values[0] != 0 || point.SafeArea) {
			return nil, nil
		}
	}
	return nil, fmt.Errorf("world: waypoint talent destination unavailable: pack=%d map=%d class=%d level=%d values=%v waypoint_count=%d", pack, targets[0], rule.Class, rule.Level, rule.Values, len(design.Points))
}

func (s *Service) AttachTalentPackInfo(source func(ctx command.Context, _ int) ([]byte, error)) {
	s.talentPackInfo = source
}

func (s *Service) TalentFieldContext(ctx command.Context) (int, uint64, bool, error) {
	pack, err := s.CurrentPackID(ctx)
	if err != nil {
		return 0, 0, false, err
	}
	mapID, err := s.currentFieldMap(ctx, pack)
	if err != nil {
		return 0, 0, false, err
	}
	battle := s.battleActive != nil && s.battleActive(ctx)
	return pack, uint64(mapID), battle, nil
}

// Hidden packs deliberately suppress SaveUserPosition, so a calendar-authored
// initial map is authoritative until the client supplies a valid saved map.
// Ordinary pack starts live in GateSpotData assets, not QuestTable.MapId;
// guessing a quest target map would authorize interactions in another scene.
func (s *Service) currentFieldMap(ctx command.Context, pack int) (int, error) {
	if !s.packUnlocked(ctx, pack) {
		return 0, fmt.Errorf("%w: pack %d is unavailable", ErrInvalidRequest, pack)
	}
	if mapID, found, err := s.skyWayMap(ctx, pack); found || err != nil {
		return mapID, err
	}
	difficulty := s.questDifficulty(pack)
	saved, savedFound := s.state.Position()
	if savedFound && saved.PackID == pack && saved.Difficulty == difficulty && saved.Position.MapID > 0 {
		return saved.Position.MapID, nil
	}
	event, eventFound, err := s.resolveEventFieldPack(ctx, pack)
	if err != nil {
		return 0, fmt.Errorf("world: current scene event map pack=%d difficulty=%d: %w", pack, difficulty, err)
	} else if eventFound && event.InitialMapID > 0 {
		return int(event.InitialMapID), nil
	}
	return 0, fmt.Errorf("world: current scene map is not yet known: pack=%d difficulty=%d active_pack=%d persisted_active_pack=%d saved_position_present=%t saved_pack=%d saved_difficulty=%d saved_map=%d event_pack_found=%t event_initial_map=%d", pack, difficulty, s.activePack, s.state.ActivePackID(), savedFound, saved.PackID, saved.Difficulty, saved.Position.MapID, eventFound, event.InitialMapID)
}

package world

import (
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"fmt"
)

func (s *Service) ResolveRecruitNPC(ctx command.Context, npcID uint64, source *gamedata.Source, design *gamedata.RecruitDesign) (uint64, error) {
	pack, err := s.CurrentPackID(ctx)
	if err != nil {
		return 0, err
	}
	npc, err := source.RecruitNPC(pack, npcID)
	if err != nil {
		return 0, err
	}
	return s.resolveRecruitNPC(ctx, npc, design)
}

func (s *Service) resolveRecruitNPC(ctx command.Context, npc gamedata.RecruitNPC, design *gamedata.RecruitDesign) (uint64, error) {
	if design == nil || s.state == nil {
		return 0, fmt.Errorf("world: recruitment unavailable: scout=%d npc_map=%d design_available=%t state_available=%t", npc.ScoutID, npc.MapID, design != nil, s.state != nil)
	}
	pack, err := s.CurrentPackID(ctx)
	if err != nil {
		return 0, err
	}
	position, found := s.state.Position()
	if !found || position.PackID != pack || position.Position.MapID <= 0 || uint64(position.Position.MapID) != npc.MapID {
		return 0, fmt.Errorf("world: recruit NPC outside saved current map: current_pack=%d scout=%d npc_map=%d saved_position_present=%t saved_pack=%d saved_difficulty=%d saved_map=%d", pack, npc.ScoutID, npc.MapID, found, position.PackID, position.Difficulty, position.Position.MapID)
	}
	rule, found := design.Rules[npc.ScoutID]
	if !found || rule.Type != 0 || rule.PackID == 0 || !s.packCompleteFor(int(rule.PackID)) {
		return 0, fmt.Errorf("world: ordinary recruitment requires completed story pack: current_pack=%d scout=%d rule_found=%t rule_type=%d required_pack=%d", pack, npc.ScoutID, found, rule.Type, rule.PackID)
	}
	// QuestPacket treats main/sub quest NPC use separately. The local server
	// has one story difficulty and tracks active quest progress by pack; reject
	// a referenced active quest using the client's == / <= range branches.
	for i, quest := range npc.QuestRanges {
		kind, known := npc.QuestTypes[quest]
		if quest == 0 || !known || kind > 1 {
			continue
		}
		if kind == 0 && s.packCompleteFor(pack) {
			continue
		}
		quests, knownPack := s.questsFor(ctx, pack)
		if !knownPack {
			return 0, fmt.Errorf("world: recruit NPC quest pack unavailable: pack=%d scout=%d quest=%d quest_kind=%d", pack, npc.ScoutID, quest, kind)
		}
		for id := range quests {
			activeKind, known := npc.QuestTypes[uint64(id)]
			if !known || activeKind != kind {
				continue
			}
			if s.state.QuestCleared(id, pack) {
				continue
			}
			active := false
			if kind == 0 {
				active = s.canClear(ctx, pack, id)
			} else {
				_, active = s.state.QuestInPack(id, pack)
			}
			if !active {
				continue
			}
			match := uint64(id) == quest
			if npc.QuestEnableTypes[i] == 1 || npc.QuestEnableTypes[i] == 3 {
				match = quest <= uint64(id)
			}
			if match {
				return 0, fmt.Errorf("world: recruit NPC is used by active quest: pack=%d scout=%d active_quest=%d required_quest=%d quest_kind=%d enable_type=%d", pack, npc.ScoutID, id, quest, kind, npc.QuestEnableTypes[i])
			}
		}
	}
	return npc.ScoutID, nil
}

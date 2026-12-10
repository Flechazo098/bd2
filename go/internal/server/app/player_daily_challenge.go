package app

import (
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/domain/social"
	"bd2server/internal/server/protocol/wire"
	"context"
	"fmt"
	"math"
	"strconv"
	"time"
)

type dailyChallengeHandler struct{ player *playerAssembly }

func (h dailyChallengeHandler) Handle(ctx command.Context, path string, request []byte) (int, []byte, bool, error) {
	if path != "/DailyChallengeInfo" {
		return 0, nil, false, nil
	}
	const code = 690
	seq, ok, err := wire.Varint(request, 1)
	if err != nil || !ok || seq == 0 || seq > math.MaxInt32 {
		return code, nil, true, fmt.Errorf("daily challenge: invalid sequence")
	}
	p := h.player
	var fields [9][]byte
	if p.pvpService != nil {
		fields[0], fields[1], err = p.pvpService.DailyChallengeInfo(ctx)
		if err != nil {
			return code, nil, true, err
		}
	}
	fields[2], err = p.monsterHuntService.DailyChallengeInfo(ctx)
	if err != nil {
		return code, nil, true, err
	}
	fields[3], err = p.guildDailyChallenge(ctx)
	if err != nil {
		return code, nil, true, err
	}
	fields[4], err = p.rogueLikeService.DailyChallengeInfo(ctx)
	if err != nil {
		return code, nil, true, err
	}
	fields[5], err = p.eventActionsService.DailyChallengeInfo(ctx)
	if err != nil {
		return code, nil, true, err
	}
	fields[6], err = p.ibService.DailyChallengeInfo(ctx)
	if err != nil {
		return code, nil, true, err
	}
	fields[7], fields[8], err = p.castleService.DailyChallengeInfo(ctx)
	if err != nil {
		return code, nil, true, err
	}
	var response []byte
	// Presence clears the client's cached values when a season or membership ends.
	for i, info := range fields {
		response = wire.AppendBytes(response, i+1, info)
	}
	return code, response, true, nil
}

func (p *playerAssembly) guildDailyChallenge(ctx command.Context) ([]byte, error) {
	if p.shared == nil || p.shared.guild == nil {
		return nil, nil
	}
	cancellation := ctx.Cancellation
	if cancellation == nil {
		cancellation = context.Background()
	}
	account, err := p.shared.guild.Account(cancellation, ctx.AccountID)
	if err != nil {
		return nil, err
	}
	if account.GuildID == 0 {
		return nil, nil
	}
	out := wire.AppendVarint(nil, 1, 1)
	state, err := social.LoadRaidState(ctx.State)
	if err != nil {
		return nil, err
	}
	now := uint64(time.Now().UnixMilli())
	var season uint64
	for _, content := range p.options.calendars.RegularService.Contents {
		if content.ID == 6 && content.Current.StartMilliseconds <= now {
			season = content.Current.ID
			if content.Next.StartMilliseconds <= now && content.Next.StartMilliseconds > content.Current.StartMilliseconds {
				season = content.Next.ID
			}
			break
		}
	}
	member := state.Seasons[strconv.FormatUint(season, 10)]
	out = wire.AppendVarint(out, 2, member.HighestLevel)
	return wire.AppendVarint(out, 3, member.Score), nil
}

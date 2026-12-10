package hunting

import (
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"fmt"
	"strconv"
	"time"
)

type dispatchReceipt struct {
	Request, Response []byte
	Code              int
}
type dispatchJob struct {
	Group, ID, Count, Start, End, Free, Bonus uint64
	Rewards                                   []gamedata.BattleReward
	Runs                                      [][]gamedata.BattleReward
}
type dispatchState struct {
	Version  string                     `json:"version"`
	Jobs     map[string]dispatchJob     `json:"jobs"`
	Receipts map[string]dispatchReceipt `json:"receipts"`
}

func (s *Service) validateDispatchStart(ctx command.Context, d *gamedata.DispatchDesign, ds dispatchState) error {
	for _, active := range ds.Jobs {
		design, err := s.dispatchLoad(active.Group, active.ID)
		if err != nil {
			return err
		}
		if design.TypeGroup == d.TypeGroup {
			return fmt.Errorf("hunting: dispatch category already running")
		}
	}
	if d.TypeGroup != 0 {
		if s.dispatchEligibility == nil || s.dispatchCosts == nil || s.dispatchExchange == nil || s.dispatchBonus == nil {
			return fmt.Errorf("hunting: SkyWay dispatch runtime missing")
		}
		return s.dispatchEligibility(ctx, d)
	}
	if s.state.Packs[strconv.FormatUint(d.Pack, 10)].Highest < d.GroundID {
		return fmt.Errorf("hunting: dispatch requires cleared difficulty")
	}
	return nil
}

func (s *Service) AttachDispatchEligibility(check func(command.Context, *gamedata.DispatchDesign) error) {

	s.dispatchEligibility = check
}

func (s *Service) AttachSkyWayDispatch(costs func(command.Context, *gamedata.DispatchDesign, uint64) ([]gamedata.Reward, error), exchange func(command.Context, string, []gamedata.Reward, []gamedata.Reward) ([]byte, error), bonus func(*gamedata.DispatchDesign, []gamedata.BattleReward) ([]gamedata.BattleReward, error)) {
	s.dispatchCosts, s.dispatchExchange, s.dispatchBonus = costs, exchange, bonus
}
func (s *Service) AttachDispatchProgress(progress func(command.Context, uint64) error) {
	s.dispatchProgress = progress
}

// AttachAPSpent observes hunting AP a battle or a dispatch spends directly;
// exchanges through the event economy report their own costs.
func (s *Service) AttachAPSpent(spent func(command.Context, uint64) error) {
	s.apSpent = spent
}

func (s *Service) recordAPSpent(ctx command.Context, cost uint64) error {
	if s.apSpent == nil || cost == 0 {
		return nil
	}
	return s.apSpent(ctx, cost)
}

func dispatchPlayed(j dispatchJob, seconds uint64) uint64 {
	if seconds == 0 {
		return j.Count
	}
	now := uint64(time.Now().UnixMilli())
	if now <= j.Start {
		return 0
	}
	n := min((now-j.Start)/(seconds*1000), j.Count)
	return n
}

func dispatchCompletedRewards(j dispatchJob, n uint64) []gamedata.BattleReward {
	var out []gamedata.BattleReward
	for i := uint64(0); i < n && i < uint64(len(j.Runs)); i++ {
		out = append(out, j.Runs[i]...)
	}
	return out
}

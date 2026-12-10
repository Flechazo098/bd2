package pvp

import (
	"errors"
	"fmt"

	"bd2server/internal/server/domain/command"
)

// PrepareBackground runs on the account actor and freezes the next battle
// before the worker receives it. A retry uses the same battle and seed.
func (s *Service) PrepareBackground(ctx command.Context, ref BackgroundRef) (BackgroundWork, error) {
	job, season, err := s.activeBackground(ctx, ref)
	if err != nil || job == nil {
		return BackgroundWork{}, err
	}
	m := s.state.Modes[ref.Mode]
	if err := s.reconcile(); err != nil {
		return BackgroundWork{}, err
	}
	if len(m.Pending) >= backgroundPendingLimit {
		return BackgroundWork{}, ErrBackgroundBusy
	}
	if job.Pending == nil {
		current, err := s.progress(ref.Mode, job.Season)
		if err != nil {
			return BackgroundWork{}, err
		}
		rank, err := s.rank(ref.Mode, job.Season)
		if err != nil {
			return BackgroundWork{}, err
		}
		own := job.Formation
		own.VP, own.Rank, own.TopPercent = current.VP, rank.Rank, rank.TopPercent
		issued, err := s.issueChallenge(ref.Mode, season, own, m.Recent, true, job.Boost)
		var gameError *command.GameError
		if len(m.Recent) != 0 && errors.As(err, &gameError) {
			issued, err = s.issueChallenge(ref.Mode, season, own, nil, true, job.Boost)
		}
		if err != nil {
			if errors.As(err, &gameError) {
				return BackgroundWork{}, stopBackground(ctx, ref.Mode, job, backgroundInterrupted)
			}
			return BackgroundWork{}, err
		}
		issued.Selected = issued.Candidates[0].Profile.OwnerIndex
		job.Pending = issued
		if err := saveBackgroundJob(ctx, ref.Mode, job); err != nil {
			return BackgroundWork{}, err
		}
	}
	c := job.Pending
	return BackgroundWork{BattleIndex: c.BattleIndex, Match: BackgroundMatch{
		Mode: ref.Mode, Season: job.Season, Seed: c.Seed, FirstAttack: c.FirstAttack,
		Attacker: c.Attacker, Defender: c.Candidates[0],
	}}, nil
}


func (s *Service) activeBackground(ctx command.Context, ref BackgroundRef) (*backgroundJob, Season, error) {
	if ref.ID == 0 || (ref.Mode != Mirror && ref.Mode != Colosseum) || ctx.AccountID != s.profile.OwnerID || ctx.State == nil {
		return nil, Season{}, fmt.Errorf("pvp: invalid background job reference")
	}
	job, err := loadBackgroundJob(ctx, ref.Mode)
	if err != nil || job == nil || job.ID != ref.ID || job.State != backgroundRunning {
		return nil, Season{}, err
	}
	season, err := s.activeSeason(ref.Mode)
	if err != nil || season.ID != job.Season || job.Design != s.rules.Design.Version || job.Engine != backgroundCombatVersion {
		return nil, Season{}, stopBackground(ctx, ref.Mode, job, backgroundInterrupted)
	}
	return job, season, nil
}

// CompleteBackground returns whether the job has more battles. The actor
// transaction owns every effect of a successful settlement.
func (s *Service) CompleteBackground(ctx command.Context, result BackgroundResult) (bool, error) {
	job, season, err := s.activeBackground(ctx, result.BackgroundRef)
	if err != nil || job == nil {
		return false, err
	}
	if job.Pending == nil || job.Pending.BattleIndex != result.BattleIndex {
		return true, nil
	}
	if result.Outcome.Result == 0 {
		return false, stopBackground(ctx, result.Mode, job, backgroundInterrupted)
	}
	if result.Outcome.Result > 3 || result.Outcome.Stats == nil {
		return false, fmt.Errorf("pvp: invalid background combat outcome")
	}
	if err := s.RefreshTickets(ctx); err != nil {
		return false, err
	}
	costs, err := s.ticketCosts(ctx, result.Mode, season.ID, job.Boost, 1)
	if err != nil {
		return false, err
	}
	enough, err := s.canPayBackground(ctx, costs)
	if err != nil {
		return false, err
	}
	if !enough {
		return false, stopBackground(ctx, result.Mode, job, backgroundInterrupted)
	}
	acceptedAt := uint64(s.now().UnixMilli())
	if acceptedAt >= season.End {
		return false, stopBackground(ctx, result.Mode, job, backgroundInterrupted)
	}
	if len(costs) > 0 {
		if err := s.spend(ctx, "pvp:challenge:"+job.Pending.ID, costs); err != nil {
			return false, err
		}
	}
	settlement, err := s.settleChallenge(ctx, season, job.Pending, result.Outcome.Result, result.Outcome.Stats, acceptedAt, job.Engine)
	if err != nil {
		return false, err
	}
	if err := s.save(ctx); err != nil {
		return false, err
	}
	if err := saveBackgroundDelivery(ctx, result.Mode, costs, settlement.bundle); err != nil {
		return false, err
	}
	job.Completed++
	job.VP = settlement.vp
	switch result.Outcome.Result {
	case 1:
		job.Wins++
	case 2:
		job.Losses++
	}
	job.Pending = nil
	if job.Completed == job.Total {
		return false, stopBackground(ctx, result.Mode, job, backgroundCompleted)
	}
	return true, saveBackgroundJob(ctx, result.Mode, job)
}

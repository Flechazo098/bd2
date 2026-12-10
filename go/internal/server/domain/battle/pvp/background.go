package pvp

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

const (
	backgroundRunning = iota + 1
	backgroundCompleted
	backgroundInterrupted
	backgroundMaxBattles   = 100
	backgroundPendingLimit = 8
)

var backgroundCodes = map[string]int{
	"/BackgroundBattleRun": 684, "/BackgroundBattleStatus": 685, "/BackgroundBattleCancel": 686,
}

var (
	ErrBackgroundBattleUnavailable = errors.New("pvp: background battle scheduler unavailable")
	ErrBackgroundBusy              = errors.New("pvp: background battle queue is full")
)

type BackgroundRef struct {
	Mode Mode
	ID   uint64
}

type BackgroundWork struct {
	Match       BackgroundMatch
	BattleIndex uint64
}

type BackgroundResult struct {
	BackgroundRef
	BattleIndex uint64
	Outcome     BackgroundOutcome
}

type backgroundJob struct {
	ID, Season, Total, Completed, Wins, Losses, StartVP, VP, Boost uint64
	Design                                                         string
	Engine, State                                                  int
	Formation                                                      PublishedSnapshot `json:",omitzero"`
	Pending                                                        *challenge        `json:",omitempty"`
}

type backgroundDelivery struct {
	Session [32]byte
	Rewards []byte
	Costs   map[uint64]uint64
}

func (s *Service) AttachBackgroundQueue(enqueue func(command.Context, BackgroundRef) error) {
	s.enqueueBackground = enqueue
}

func (s *Service) handleBackground(ctx command.Context, path string, request []byte) ([]byte, error) {
	if ctx.AccountID != s.profile.OwnerID || ctx.State == nil {
		return nil, fmt.Errorf("pvp: player command ownership mismatch")
	}
	seq, err := scalar(request, 1)
	if err != nil || seq == 0 || seq > math.MaxInt32 || len(request) > 1<<20 {
		return nil, fmt.Errorf("pvp: invalid background request")
	}
	protocolMode, err := scalar(request, 2)
	mode := Mirror
	switch {
	case err != nil:
		return nil, err
	case protocolMode == 28:
		mode = Colosseum
	case protocolMode != 6:
		return nil, fmt.Errorf("pvp: unsupported background battle mode")
	}
	job, err := loadBackgroundJob(ctx, mode)
	if err != nil {
		return nil, err
	}
	switch path {
	case "/BackgroundBattleStatus":
		if job != nil && job.State != backgroundRunning {
			season, err := s.current(mode)
			if err != nil {
				return nil, err
			}
			if season.ID != job.Season {
				return backgroundStatus(ctx, mode, &backgroundJob{})
			}
		}
		return backgroundStatus(ctx, mode, job)
	case "/BackgroundBattleCancel":
		if job == nil {
			return nil, backgroundError(path, "no background battle")
		}
		if job.State == backgroundRunning {
			if err := stopBackground(ctx, mode, job, backgroundInterrupted); err != nil {
				return nil, err
			}
		}
		out := wire.AppendVarint(nil, 1, job.Total)
		out = wire.AppendVarint(out, 2, job.Completed)
		out = wire.AppendVarint(out, 3, job.Wins)
		out = wire.AppendVarint(out, 4, job.Losses)
		out = wire.AppendVarint(out, 5, job.StartVP)
		return wire.AppendVarint(out, 6, job.VP), nil
	default:
		return nil, s.startBackground(ctx, mode, job, request)
	}
}

func backgroundError(path, message string) error {
	return &command.GameError{PacketCode: backgroundCodes[path], ErrorType: 2, Message: "pvp: " + message}
}

func (s *Service) startBackground(ctx command.Context, mode Mode, job *backgroundJob, request []byte) error {
	const path = "/BackgroundBattleRun"
	count, err := scalar(request, 3)
	boost, boostErr := scalar(request, 4)
	if err != nil || boostErr != nil || count == 0 || count > backgroundMaxBattles || boost > math.MaxInt32 {
		return backgroundError(path, "invalid background battle count or boost")
	}
	if s.enqueueBackground == nil {
		return ErrBackgroundBattleUnavailable
	}
	if job != nil && job.State == backgroundRunning {
		return backgroundError(path, "background battle already running")
	}
	if mode == Colosseum && boost != 0 {
		return backgroundError(path, "golden arena does not accept a ticket boost")
	}
	boost = max(1, boost)
	if mode == Mirror && boost > s.rules.Design.Mirror.BoostMaximum {
		return backgroundError(path, "ticket boost exceeds maximum")
	}
	season, err := s.activeSeason(mode)
	if err != nil {
		return backgroundError(path, "season is not accepting battles")
	}
	m := s.state.Modes[mode]
	if m.Active != nil && m.Active.Season == season.ID {
		return backgroundError(path, "finish the active foreground battle first")
	}
	if len(m.Attack.Deck) == 0 || s.validateDeck(mode, season.ID, m.Attack.Deck) != nil {
		return backgroundError(path, "save a valid attack formation")
	}
	costs, err := s.ticketCosts(ctx, mode, season.ID, boost, count)
	if err != nil {
		return err
	}
	enough, err := s.canPayBackground(ctx, costs)
	if err != nil {
		return err
	}
	if !enough {
		return backgroundError(path, "insufficient battle tickets")
	}
	if err = s.refreshProfile(ctx); err != nil {
		return err
	}
	progress, err := s.progress(mode, season.ID)
	if err != nil {
		return err
	}
	own, err := s.own(mode, season.ID, m.Attack, progress)
	if err != nil {
		return err
	}
	id, err := randomID()
	if err != nil {
		return err
	}
	if err := s.enqueueBackground(ctx, BackgroundRef{Mode: mode, ID: id}); err != nil {
		if errors.Is(err, ErrBackgroundBusy) {
			return backgroundError(path, "background battle queue is full")
		}
		return err
	}
	if _, exists, err := ctx.State.LoadEntry("pvp", "background", "session"); err != nil {
		return err
	} else if !exists {
		session := sha256.Sum256([]byte(ctx.SessionID))
		if err := ctx.State.PutEntry("pvp", "background", "session", session[:]); err != nil {
			return err
		}
	}
	return saveBackgroundJob(ctx, mode, &backgroundJob{
		ID: id, Season: season.ID, Total: count, State: backgroundRunning, Boost: boost,
		Design: s.rules.Design.Version, Engine: backgroundCombatVersion, Formation: own, StartVP: progress.VP, VP: progress.VP,
	})
}

func (s *Service) canPayBackground(ctx command.Context, costs []gamedata.BattleReward) (bool, error) {
	for _, cost := range costs {
		balance, err := s.balance(ctx, cost.Type)
		if err != nil || balance < cost.Count {
			return false, err
		}
	}
	return true, nil
}

func loadBackgroundJob(ctx command.Context, mode Mode) (*backgroundJob, error) {
	raw, found, err := ctx.State.LoadEntry("pvp", "background", string(mode))
	if err != nil || !found {
		return nil, err
	}
	var job backgroundJob
	if err := json.Unmarshal(raw, &job); err != nil {
		return nil, err
	}
	return &job, nil
}

func saveBackgroundJob(ctx command.Context, mode Mode, job *backgroundJob) error {
	raw, err := json.Marshal(job)
	if err != nil {
		return err
	}
	return ctx.State.PutEntry("pvp", "background", string(mode), raw)
}

func stopBackground(ctx command.Context, mode Mode, job *backgroundJob, state int) error {
	job.State, job.Pending, job.Formation = state, nil, PublishedSnapshot{}
	return saveBackgroundJob(ctx, mode, job)
}

func backgroundStatus(ctx command.Context, mode Mode, job *backgroundJob) ([]byte, error) {
	if job == nil {
		return nil, nil
	}
	out := wire.AppendVarint(nil, 1, job.Total)
	out = wire.AppendVarint(out, 2, job.Completed)
	out = wire.AppendVarint(out, 3, uint64(job.State))
	out = wire.AppendVarint(out, 4, job.Wins)
	out = wire.AppendVarint(out, 5, job.Losses)
	out = wire.AppendVarint(out, 6, job.StartVP)
	out = wire.AppendVarint(out, 7, job.VP)
	delta, err := loadBackgroundDelivery(ctx, mode)
	if err != nil || delta == nil {
		return out, err
	}
	if delta.Session != sha256.Sum256([]byte(ctx.SessionID)) {
		return out, nil
	}
	if len(delta.Rewards) != 0 {
		out = wire.AppendBytes(out, 8, delta.Rewards)
	}
	for _, typ := range []uint64{15, 24, 52, 53} {
		if count := delta.Costs[typ]; count != 0 {
			row := wire.AppendVarint(nil, 3, typ)
			out = wire.AppendBytes(out, 9, wire.AppendVarint(row, 4, count))
		}
	}
	_, err = ctx.State.DeleteEntry("pvp", "background_delivery", string(mode))
	return out, err
}

func loadBackgroundDelivery(ctx command.Context, mode Mode) (*backgroundDelivery, error) {
	raw, found, err := ctx.State.LoadEntry("pvp", "background_delivery", string(mode))
	if err != nil || !found {
		return nil, err
	}
	var delta backgroundDelivery
	return &delta, json.Unmarshal(raw, &delta)
}

func saveBackgroundDelivery(ctx command.Context, mode Mode, costs []gamedata.BattleReward, bundle []byte) error {
	if len(costs) == 0 && len(bundle) == 0 {
		return nil
	}
	raw, found, err := ctx.State.LoadEntry("pvp", "background", "session")
	if err != nil || !found {
		return err
	}
	if len(raw) != sha256.Size {
		return errors.New("pvp: invalid background delivery session")
	}
	session := [sha256.Size]byte(raw)
	delta, err := loadBackgroundDelivery(ctx, mode)
	if err != nil {
		return err
	}
	if delta == nil || delta.Session != session || delta.Costs == nil {
		delta = &backgroundDelivery{Session: session, Costs: make(map[uint64]uint64)}
	}
	for _, cost := range costs {
		delta.Costs[cost.Type] += cost.Count
	}
	delta.Rewards = append(delta.Rewards, bundle...)
	raw, err = json.Marshal(delta)
	if err != nil {
		return err
	}
	return ctx.State.PutEntry("pvp", "background_delivery", string(mode), raw)
}

// BackgroundLogin starts a new client inventory view, which includes all
// committed balances. Only later settlements belong in status deltas.
func (s *Service) BackgroundLogin(ctx command.Context) error {
	if s.enqueueBackground == nil {
		return nil
	}
	for _, mode := range []Mode{Mirror, Colosseum} {
		if _, err := ctx.State.DeleteEntry("pvp", "background_delivery", string(mode)); err != nil {
			return err
		}
	}
	session := sha256.Sum256([]byte(ctx.SessionID))
	return ctx.State.PutEntry("pvp", "background", "session", session[:])
}

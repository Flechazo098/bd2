package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"bd2server/internal/server/domain/battle/pvp"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/runtime/player"
	"bd2server/internal/server/storage/shared"
)

const (
	backgroundQueueBucket      = "pvp.background_queue"
	backgroundQueueLimit       = 512
	backgroundDispatchInterval = 100 * time.Millisecond
)

type queuedBackgroundBattle struct {
	Account string
	pvp.BackgroundRef
}

func (j queuedBackgroundBattle) key() string {
	return fmt.Sprintf("%s:%s:%d", j.Account, j.Mode, j.ID)
}

type backgroundBattleScheduler struct {
	store         *shared.Store
	mu            sync.Mutex
	accounts      []string
	jobs          map[string][]queuedBackgroundBattle
	activeAccount string
	count         int
	wake          chan struct{}
	cancel        context.CancelFunc
	done          chan struct{}
}

func openBackgroundBattleScheduler(ctx context.Context, store *shared.Store) (*backgroundBattleScheduler, error) {
	s := &backgroundBattleScheduler{store: store, jobs: make(map[string][]queuedBackgroundBattle), wake: make(chan struct{}, 1)}
	err := store.View(ctx, func(tx *shared.Tx) error {
		cursor := ""
		for {
			rows, err := tx.Scan(backgroundQueueBucket, "", cursor, 128)
			if err != nil || len(rows) == 0 {
				return err
			}
			for _, row := range rows {
				var job queuedBackgroundBattle
				if err := json.Unmarshal(row.Value, &job); err != nil {
					return err
				}
				if job.Account == "" || job.ID == 0 || (job.Mode != pvp.Mirror && job.Mode != pvp.Colosseum) || row.Key != job.key() {
					return errors.New("invalid persisted background battle queue entry")
				}
				s.count++
				s.push(job)
				cursor = row.Key
			}
		}
	})
	return s, err
}

// Queue before committing the account command. The worker checks the account
// job through its actor, so an aborted account transaction leaves only an
// inert marker that the worker can discard, including after a restart.
func (s *backgroundBattleScheduler) enqueue(ctx command.Context, ref pvp.BackgroundRef) error {
	job := queuedBackgroundBattle{Account: ctx.AccountID, BackgroundRef: ref}
	s.mu.Lock()
	if s.count >= backgroundQueueLimit {
		s.mu.Unlock()
		return pvp.ErrBackgroundBusy
	}
	s.count++
	s.mu.Unlock()
	err := s.persist(ctx, job)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.count--
		return err
	}
	s.push(job)
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return nil
}

func (s *backgroundBattleScheduler) persist(ctx command.Context, job queuedBackgroundBattle) error {
	cancellation := ctx.Cancellation
	if cancellation == nil {
		cancellation = context.Background()
	}
	raw, err := json.Marshal(job)
	if err != nil {
		return err
	}
	return s.store.Update(cancellation, func(tx *shared.Tx) error {
		return tx.Put(backgroundQueueBucket, job.key(), raw)
	})
}

func (s *backgroundBattleScheduler) push(job queuedBackgroundBattle) {
	if len(s.jobs[job.Account]) == 0 && s.activeAccount != job.Account {
		s.accounts = append(s.accounts, job.Account)
	}
	s.jobs[job.Account] = append(s.jobs[job.Account], job)
}

func (s *backgroundBattleScheduler) start(registry *playerRegistry) {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.done = cancel, make(chan struct{})
	go func() {
		defer close(s.done)
		var lastWarning time.Time
		for ctx.Err() == nil {
			job, ok := s.next()
			if !ok {
				select {
				case <-ctx.Done():
					return
				case <-s.wake:
					continue
				}
			}
			started := time.Now()
			attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
			more, err := s.runBattle(attempt, registry, job)
			if err == nil && !more {
				err = s.store.Update(attempt, func(tx *shared.Tx) error {
					_, err := tx.Delete(backgroundQueueBucket, job.key())
					return err
				})
			}
			cancel()
			s.finish(job, more || err != nil)
			if err != nil && ctx.Err() == nil && !errors.Is(err, pvp.ErrBackgroundBusy) && time.Since(lastWarning) >= 10*time.Second {
				slog.Warn("background battle deferred", "account_id", job.Account, "mode", job.Mode, "error", err)
				lastWarning = time.Now()
			}
			delay := backgroundDispatchInterval - time.Since(started)
			if err != nil {
				delay = max(delay, time.Second/2)
			}
			if delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}
	}()
}

func (s *backgroundBattleScheduler) stop() {
	if s.cancel != nil {
		s.cancel()
		<-s.done
	}
}

func (s *backgroundBattleScheduler) next() (queuedBackgroundBattle, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.accounts) == 0 {
		return queuedBackgroundBattle{}, false
	}
	account := s.accounts[0]
	s.accounts[0] = ""
	s.accounts = s.accounts[1:]
	s.activeAccount = account
	jobs := s.jobs[account]
	job := jobs[0]
	jobs[0] = queuedBackgroundBattle{}
	s.jobs[account] = jobs[1:]
	return job, true
}

func (s *backgroundBattleScheduler) finish(job queuedBackgroundBattle, more bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if more {
		s.push(job)
	} else {
		s.count--
	}
	if len(s.jobs[job.Account]) == 0 {
		delete(s.jobs, job.Account)
	} else {
		s.accounts = append(s.accounts, job.Account)
	}
	s.activeAccount = ""
}

func (s *backgroundBattleScheduler) runBattle(ctx context.Context, registry *playerRegistry, job queuedBackgroundBattle) (bool, error) {
	raw, err := json.Marshal(job.BackgroundRef)
	if err != nil {
		return false, err
	}
	raw, err = executePlayerSystem(ctx, registry, job.Account, player.PrepareBackgroundBattle, raw)
	if err != nil || len(raw) == 0 {
		return false, err
	}
	var work pvp.BackgroundWork
	if err := json.Unmarshal(raw, &work); err != nil {
		return false, err
	}
	outcome, err := pvp.EvaluateBackground(ctx, work.Match, registry.factory.design.pictorialDesign.CharStats)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		slog.Warn("background battle interrupted", "account_id", job.Account, "mode", job.Mode, "battle_index", work.BattleIndex, "error", err)
	}
	result := pvp.BackgroundResult{BackgroundRef: job.BackgroundRef, BattleIndex: work.BattleIndex, Outcome: outcome}
	raw, err = json.Marshal(result)
	if err != nil {
		return false, err
	}
	raw, err = executePlayerSystem(ctx, registry, job.Account, player.CompleteBackgroundBattle, raw)
	return len(raw) != 0, err
}

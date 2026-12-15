package update

import (
	"context"
	"errors"
	"time"

	clientconfig "bd2server/internal/client/config"
)

// Busy reports a running download or installation; launches wait for it.
func (m *Manager) Busy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status.Busy != ""
}

func (m *Manager) stage(value, target string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.status.FailedStage == value {
		m.status.FailedStage, m.status.FailedTarget, m.status.Error = "", "", ""
	}
	m.status.Busy, m.status.Target = value, target
}

func (m *Manager) finish(err error) {
	m.mu.Lock()
	if err != nil && !errors.Is(err, errGameRunning) {
		m.status.FailedStage, m.status.FailedTarget, m.status.Error = m.status.Busy, m.status.Target, err.Error()
	}
	m.status.Busy, m.status.Target, m.status.Done, m.status.Total = "", "", 0, 0
	m.mu.Unlock()
	<-m.operation
}

func operationBusy() error {
	return errors.New("Another update operation is in progress") //nolint:staticcheck // ST1005: shown to players
}

func (m *Manager) begin(busy string) bool {
	select {
	case m.operation <- struct{}{}:
		m.stage(busy, "")
		return true
	default:
		return false
	}
}

// acquire waits for a running background operation, so an action the player
// asked for runs after it instead of failing.
func (m *Manager) acquire(ctx context.Context, busy string) error {
	select {
	case m.operation <- struct{}{}:
		m.stage(busy, "")
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run checks shortly after start and then every six hours, downloads what
// is newer, installs a downloaded plugin set wherever no game runs, and
// installs the rest as each game instance exits.
func (m *Manager) Run(ctx context.Context) {
	if !m.status.Enabled {
		return
	}
	check := time.NewTimer(3 * time.Second)
	defer check.Stop()
	watch := time.NewTicker(5 * time.Second)
	defer watch.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-check.C:
			if err := m.Refresh(ctx); err != nil && ctx.Err() == nil && !errors.Is(err, errGameRunning) {
				m.options.Logger.Warn("update failed", "stage", m.Status().FailedStage, "error", err)
			}
			check.Reset(6 * time.Hour)
		case <-watch.C:
			m.installGameUpdates(ctx)
			m.installWaiting()
		}
	}
}

// Refresh owns the operation until the plan is complete. A new launcher
// reads the manifest again after restart before installing its plugin set.
func (m *Manager) Refresh(ctx context.Context) (err error) {
	if m.options.Development {
		return errors.New("development builds use locally compiled updates")
	}
	if err = m.acquire(ctx, "checking"); err != nil {
		return err
	}
	defer func() { m.finish(err) }()
	if err = m.check(ctx); err != nil {
		return err
	}
	offers := m.Status()
	if offers.Launcher != nil {
		return m.download(ctx)
	}
	if offers.Plugins != nil {
		if err = m.download(ctx); err != nil {
			return err
		}
		m.stage("plugins", offers.Plugins.Version)
		if err = m.commitPlugins(); err != nil {
			return err
		}
	}
	return m.commitGames(ctx)
}

func (m *Manager) commitGames(ctx context.Context) error {
	games := m.instances()
	m.mu.Lock()
	clear(m.gamePending)
	m.status.Game = nil
	m.mu.Unlock()
	var first error
	var failedStage, failedTarget string
	for _, game := range games {
		if err := m.commitInstance(ctx, game); err != nil {
			if first == nil || errors.Is(first, errGameRunning) {
				first = err
				state := m.Status()
				failedStage, failedTarget = state.Busy, state.Target
			}
			if ctx.Err() != nil {
				break
			}
		}
	}
	if first != nil {
		m.stage(failedStage, failedTarget)
	}
	return first
}

func (m *Manager) commitInstance(ctx context.Context, game string) error {
	m.stage("settings", game)
	settings, err := clientconfig.Load(game)
	if err != nil {
		return err
	}
	if err := m.prepareGame(ctx, m.options.Client, game, settings.ServerOrigin); err != nil {
		return err
	}
	m.stage("settings", game)
	if err := m.configureGame(game); err != nil {
		return err
	}
	m.mu.Lock()
	retryPlugins := m.afterGame[game]
	m.mu.Unlock()
	if retryPlugins {
		m.stage("plugins", game)
		return m.ensurePlugins(game)
	}
	return nil
}

func (m *Manager) installGameUpdates(ctx context.Context) {
	m.mu.Lock()
	waiting := len(m.gamePending) != 0
	m.mu.Unlock()
	if !waiting {
		return
	}
	for _, game := range m.instances() {
		if running, err := m.gameRunning(game); err == nil && running {
			return
		}
	}
	if !m.begin("server") {
		return
	}
	err := m.commitGames(ctx)
	m.finish(err)
	if err != nil && !errors.Is(err, errGameRunning) && ctx.Err() == nil {
		m.options.Logger.Warn("deferred game update failed", "error", err)
	}
}

func (m *Manager) installWaiting() {
	m.mu.Lock()
	var games []string
	for game := range m.pending {
		games = append(games, game)
	}
	m.mu.Unlock()
	for _, game := range games {
		running, err := m.gameRunning(game)
		if running || !m.begin("plugins") {
			continue
		}
		m.stage("plugins", game)
		m.mu.Lock()
		pending := m.pending[game]
		delete(m.pending, game)
		m.mu.Unlock()
		if pending && err == nil {
			err = m.ensurePlugins(game)
		}
		if err != nil {
			m.options.Logger.Warn("plugin installation after game exit failed", "game", game, "error", err)
		} else if pending {
			m.mu.Lock()
			m.status.Message = message("update.plugins.applied_after_exit")
			m.mu.Unlock()
		}
		m.finish(err)
	}
}

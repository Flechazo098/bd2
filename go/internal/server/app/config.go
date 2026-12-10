package app

import (
	commonconfig "bd2server/internal/common/config"
	"bd2server/internal/common/release"
	"bd2server/internal/common/versionconfig"
	"bd2server/internal/server/design/gameconfig"
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/events/calendar"
	"bd2server/internal/server/domain/notice"
	"bd2server/internal/server/gateway/authconfig"
	"bd2server/internal/server/gateway/bootstrap"
	"bd2server/internal/server/platform/textmoderation"
	"bd2server/internal/server/platform/updates"
	resourcefetch "bd2server/internal/server/resources/fetch"
	"bd2server/internal/server/resources/policy"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

type configuration struct {
	logLevel           string
	logColor           string
	versionConfigPath  string
	authConfigPath     string
	resourceConfigPath string
	gameConfigPath     string
	listen             string
	dataDir            string
	gameDataVersion    string
	gameDataOrigin     string
	accountSeed        string
	playerSeed         string
	readonlySeed       string
	mailSeed           string
	mailGrantSpool     string
	stateDirectory     string
	deckSeed           string
	worldSeed          string
	devToolsConfig     string
	versions           versionconfig.Config
	compatibility      updateCompatibility
	calendars          *calendar.Set
	scheduleID         string
	gameRules          gameconfig.Config
	gameFile           *commonconfig.File[gameconfig.Config]
	authFile           *commonconfig.File[authconfig.Config]
	resourceFile       *commonconfig.File[resourcepolicy.Config]
	updateFile         *commonconfig.File[updates.Config]
	updates            updates.Config
	notices            *notice.Board
	serveArgs          []string
	textModerator      *textmoderation.Service
	authentication     authconfig.Config
	authRuntime        authconfig.Runtime
	publicResources    resourcepolicy.Public
	bootstrap          bootstrap.Config
	gameData           string
	verifiedGameData   gamedata.Result
}

func loadConfiguration(args []string) (result *configuration, loadErr error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	logLevel := fs.String("log-level", "", "log threshold: trace, debug, info, warn, error (default info)")
	logColor := fs.String("log-color", "", "level colors: auto, always, never (default auto)")
	versionConfigPath := fs.String("version-config", "", "repository versions.json override")
	authConfigPath := fs.String("authentication-config", "", "authentication.json path (default DATA_DIR/config/authentication.json)")
	resourceConfigPath := fs.String("resource-config", "", "resources.json path (default DATA_DIR/config/resources.json)")
	gameConfigPath := fs.String("game-config", "", "game.json path (default DATA_DIR/config/game.json)")
	updateConfigPath := fs.String("update-config", "", "updates.json path (default DATA_DIR/config/updates.json)")
	listen := fs.String("listen", "127.0.0.1:8080", "local listen address")
	dataDir := fs.String("data-dir", "", "server data directory (defaults beside the executable)")
	gameDataVersion := fs.String("game-data-version", "", "validated GameData version (defaults to versions.json)")
	gameDataOrigin := fs.String("game-data-origin", resourcepolicy.OfficialGameDataURL, "official GameData repair source override for development")
	accountSeed := fs.String("account-seed", "", "versioned local account seed")
	playerSeed := fs.String("player-seed", "", "versioned starter inventory and characters")
	readonlySeed := fs.String("readonly-seed", "", "versioned static protocol defaults")
	mailSeed := fs.String("mail-seed", "", "versioned starter mailbox")
	mailGrantSpool := fs.String("mail-grant-spool", "", "JSON spool for idempotent dynamic system mail (default DATA_DIR/mail-grants-spool.json)")
	stateDirectory := fs.String("state-dir", "", "player and shared state directory")
	deckSeed := fs.String("deck-seed", "", "versioned starter deck")
	worldSeed := fs.String("world-seed", "", "versioned starter world")
	devToolsConfig := fs.String("dev-tools-config", "", "development-tool settings JSON (defaults to DATA_DIR/dev-tools.json)")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if err := ConfigureLogging(os.Stderr, *logLevel, *logColor); err != nil {
		return nil, err
	}
	var versions versionconfig.Config
	var err error
	if *versionConfigPath == "" {
		versions, err = versionconfig.Find()
	} else {
		versions, err = versionconfig.Load(*versionConfigPath)
	}
	if err != nil {
		return nil, err
	}
	if *gameDataVersion == "" {
		*gameDataVersion = versions.GameDataVersion
	} else {
		// Preserve the development override as part of the effective process
		// configuration so state snapshots describe the GameData actually used.
		versions.GameDataVersion = *gameDataVersion
		if err := versions.Validate(); err != nil {
			return nil, fmt.Errorf("effective version config: %w", err)
		}
	}
	versionconfig.Use(versions)
	if *dataDir == "" {
		executable, executableErr := os.Executable()
		if executableErr != nil {
			return nil, fmt.Errorf("resolve server data directory: %w", executableErr)
		}
		*dataDir = filepath.Join(filepath.Dir(executable), "data")
	}
	*dataDir, err = filepath.Abs(filepath.Clean(*dataDir))
	if err != nil {
		return nil, fmt.Errorf("resolve server data directory: %w", err)
	}
	calendarDirectory, scheduleID, err := updates.ScheduleDirectory(*dataDir, versions.Resolve("schedules"), versions.GameVersion, versions.GameDataVersion)
	if err != nil {
		return nil, fmt.Errorf("select project calendars: %w", err)
	}
	calendars, err := calendar.LoadDirectory(calendarDirectory, versions.GameVersion, versions.GameDataVersion)
	if err != nil {
		return nil, fmt.Errorf("load project calendars: %w", err)
	}
	if calendars.RegularService == nil || calendars.MonsterHunt == nil || len(calendars.MonsterHunt.Seasons) == 0 {
		return nil, errors.New("project calendars require regular content and monster hunt schedules")
	}
	slog.Info("project calendars loaded", "directory", calendarDirectory, "revisions", calendars.Revisions, "events", len(calendars.Events))
	configDirectory := filepath.Join(*dataDir, "config")
	if *gameConfigPath == "" {
		*gameConfigPath = gameconfig.Document.Path(configDirectory)
	}
	gameFile, gameRules, err := gameconfig.Document.Open(*gameConfigPath)
	if err != nil {
		return nil, err
	}
	*gameConfigPath = gameFile.Path()
	if *authConfigPath == "" {
		*authConfigPath = authconfig.Document.Path(configDirectory)
	}
	authFile, authentication, err := authconfig.Document.Open(*authConfigPath)
	if err != nil {
		return nil, err
	}
	*authConfigPath = authFile.Path()
	authRuntime, err := authentication.ResolveEnvironment()
	if err != nil {
		return nil, err
	}
	defer func() {
		if result == nil {
			clear(authRuntime.MasterKey)
		}
	}()
	if *resourceConfigPath == "" {
		*resourceConfigPath = resourcepolicy.Document.Path(configDirectory)
	}
	resourceFile, resources, err := resourcepolicy.Document.Open(*resourceConfigPath)
	if err != nil {
		return nil, err
	}
	*resourceConfigPath = resourceFile.Path()
	if *updateConfigPath == "" {
		*updateConfigPath = updates.Document.Path(configDirectory)
	}
	updateFile, updateConfig, err := updates.Document.Open(*updateConfigPath)
	if err != nil {
		return nil, err
	}
	*devToolsConfig = resolveDevelopmentSettingsPath(*dataDir, *devToolsConfig)
	if *mailGrantSpool == "" {
		*mailGrantSpool = filepath.Join(*dataDir, "mail-grants-spool.json")
	}
	gameData := filepath.Join(*dataDir, "resources", "GameData")
	compatibility, err := loadUpdateCompatibility(versions)
	if err != nil {
		return nil, err
	}
	if resources.Mode == resourcepolicy.ModeServer && compatibility.fingerprint != nil && compatibility.fingerprint.RequireGameUpdate && compatibility.fingerprint.Game != nil {
		g := compatibility.fingerprint.Game
		root := updates.ResourceDirectory(*dataDir, *g)
		if _, ready := resourcefetch.Prepared(root, *g); !ready {
			if _, err := resourcefetch.Fetch(context.Background(), resourcefetch.Options{OutputRoot: root, Pinned: g}); err != nil {
				return nil, err
			}
		}
		gameData = filepath.Join(root, "GameData")
	}
	if *stateDirectory == "" {
		*stateDirectory = filepath.Join(*dataDir, "state")
	}

	seedRoot := versions.Resolve(versions.SeedDirectory)
	for target, name := range map[*string]string{
		accountSeed: "login_user.json", playerSeed: "starter_player.json", readonlySeed: "readonly.json",
		mailSeed: "mail.json", deckSeed: "decks.json", worldSeed: "world.json",
	} {
		if *target == "" {
			*target = filepath.Join(seedRoot, name)
		}
	}
	clientOrigin := "http://" + *listen
	if authentication.Mode == "oauth" {
		clientOrigin = strings.TrimSuffix(authentication.PublicURL, "/")
	}
	base := clientOrigin + "/game/"
	publicResources := resources.Public(versions.BundleVersion, *gameDataVersion)
	cfg := bootstrap.Config{
		BaseURL:     base,
		CDNURL:      publicResources.ServerDataURL,
		Version:     versions.GameVersion,
		BundleVer:   versions.BundleVersion,
		GameDataURL: publicResources.GameDataURL,
		GameDataVer: *gameDataVersion,
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	verifiedGameData, downloaded, err := gamedata.Ensure(context.Background(), nil, gameData, *gameDataVersion, *gameDataOrigin)
	if err != nil {
		return nil, fmt.Errorf("refuse to advertise unavailable or unverified GameData: %w", err)
	}
	if downloaded {
		slog.Info("repaired GameData from official CDN", "archive", verifiedGameData.ArchivePath, "entries", verifiedGameData.EntryCount)
	}
	if compatibility.fingerprint != nil && compatibility.fingerprint.RequireGameUpdate && compatibility.fingerprint.Game != nil {
		g := compatibility.fingerprint.Game
		if !release.Matches(verifiedGameData.ArchivePath, release.File{Size: g.DataBytes, SHA256: g.DataSHA256}) {
			return nil, errors.New("installed GameData differs from signed update fingerprint")
		}
	}
	if err := calendars.ValidateDesign(gameData, *gameDataVersion); err != nil {
		return nil, fmt.Errorf("validate project calendar GameData references: %w", err)
	}
	return &configuration{
		logLevel:           *logLevel,
		logColor:           *logColor,
		versionConfigPath:  *versionConfigPath,
		authConfigPath:     *authConfigPath,
		resourceConfigPath: *resourceConfigPath,
		gameConfigPath:     *gameConfigPath,
		listen:             *listen,
		dataDir:            *dataDir,
		gameDataVersion:    *gameDataVersion,
		gameDataOrigin:     *gameDataOrigin,
		accountSeed:        *accountSeed,
		playerSeed:         *playerSeed,
		readonlySeed:       *readonlySeed,
		mailSeed:           *mailSeed,
		mailGrantSpool:     *mailGrantSpool,
		stateDirectory:     *stateDirectory,
		deckSeed:           *deckSeed,
		worldSeed:          *worldSeed,
		devToolsConfig:     *devToolsConfig,
		versions:           versions, calendars: calendars, scheduleID: scheduleID, gameRules: gameRules, gameFile: gameFile, authFile: authFile, resourceFile: resourceFile, updateFile: updateFile, updates: updateConfig, notices: notice.NewBoard(nil), serveArgs: args, authentication: authentication, authRuntime: authRuntime, publicResources: publicResources, bootstrap: cfg, gameData: gameData, verifiedGameData: verifiedGameData,
		compatibility: compatibility,
	}, nil
}

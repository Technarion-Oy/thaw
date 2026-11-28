// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"sync"

	"thaw/internal/config"
	"thaw/internal/secrets"
	"thaw/internal/sysinfo"
)

// SettingsService exposes application configuration, feature flags,
// editor/notebook/session/file-watch preferences, logging preferences, and
// secret storage info as a Wails-bound service.
type SettingsService struct {
	app *App

	// Effective file-logging preferences (with IT-admin policy applied),
	// consulted by the OnQuery hook to decide whether to write SQL to thaw.log.
	logPrefsMu sync.RWMutex
	logPrefs   config.LogPrefs
}

// NewSettingsService creates a SettingsService backed by app.
func NewSettingsService(app *App) *SettingsService {
	return &SettingsService{app: app}
}

// GetAIConfig returns the persisted AI provider settings. The API key is read
// from the OS secure store (not config.json) and populated onto the returned
// struct so the Settings UI can show it.
func (s *SettingsService) GetAIConfig() config.AIConfig {
	cfg, err := config.Load()
	if err != nil {
		return config.AIConfig{}
	}
	if key, err := secrets.Get(secrets.KeyAIAPIKey); err == nil {
		cfg.AI.APIKey = key
	}
	// Resolve the unset schema-context state here rather than re-deriving the rule
	// in the modal: the switch must show what is actually in force, and saving it
	// then records the user's now-explicit choice.
	enabled := cfg.AI.SchemaContextEnabled()
	cfg.AI.SchemaContext = &enabled
	return cfg.AI
}

// SaveAIConfig persists AI provider settings. The API key is written to the OS
// secure store first; only on a confirmed successful store write does the config
// save proceed (which scrubs the key from config.json). If the store write fails
// (locked keychain, dbus unavailable, …) the whole save fails with an error the
// UI can surface, leaving the previously stored key and config.json untouched —
// so a just-changed key is never silently dropped while a stale value lingers in
// the store.
func (s *SettingsService) SaveAIConfig(aiCfg config.AIConfig) error {
	if err := storeOrDelete(secrets.KeyAIAPIKey, aiCfg.APIKey); err != nil {
		return fmt.Errorf("failed to store the AI API key in the OS secure store: %w", err)
	}
	return config.Update(func(cfg *config.AppConfig) error {
		cfg.AI = aiCfg
		return nil
	})
}

// GetSystemRAMGB returns the total physical RAM in gigabytes (rounded down).
// Returns 0 if the value cannot be determined (e.g. unsupported platform).
// Used by the frontend to suggest a sensible Ollama context-window size.
func (s *SettingsService) GetSystemRAMGB() int {
	return sysinfo.MemoryGB()
}

// GetEditorPrefs returns the persisted SQL editor formatting preferences.
// Returns sensible defaults when the config does not exist yet.
func (s *SettingsService) GetEditorPrefs() config.EditorPrefs {
	cfg, err := config.Load()
	if err != nil {
		return config.DefaultEditorPrefs()
	}
	return config.EditorPrefsWithDefaults(cfg.Editor)
}

// SaveEditorPrefs persists SQL editor formatting preferences to disk.
func (s *SettingsService) SaveEditorPrefs(prefs config.EditorPrefs) error {
	return config.Update(func(cfg *config.AppConfig) error {
		cfg.Editor = prefs
		return nil
	})
}

// loadUserFeatureFlags returns the raw user-persisted flags (or defaults when
// the config predates feature flags). Runs MigrateFlags so that new flags
// added after an existing config was written are filled with their defaults,
// then ForceAlwaysOnFlags so features whose user-facing toggle was removed
// (issue #567) come back on regardless of an old stored false — admin policy is
// still applied on top by the callers via config.LoadAdminConfig.
func loadUserFeatureFlags() config.FeatureFlags {
	cfg, err := config.Load()
	if err != nil || !cfg.FeatureFlags.Initialized {
		return config.DefaultFeatureFlags()
	}
	return config.ForceAlwaysOnFlags(config.MigrateFlags(cfg.FeatureFlags))
}

// loadEffectiveFeatureFlags returns the effective feature flag settings with IT
// admin overrides applied on top of the user's saved preferences.
func loadEffectiveFeatureFlags() config.FeatureFlags {
	user := loadUserFeatureFlags()
	effective, _ := config.LoadAdminConfig(user)
	return effective
}

// GetFeatureFlags returns the effective feature flag settings with IT admin
// overrides applied on top of the user's saved preferences.
func (s *SettingsService) GetFeatureFlags() config.FeatureFlags {
	return loadEffectiveFeatureFlags()
}

// GetAdminLockedFlags returns a FeatureFlags mask where true means the field
// is controlled by an IT admin configuration and cannot be changed by the user.
func (s *SettingsService) GetAdminLockedFlags() config.FeatureFlags {
	user := loadUserFeatureFlags()
	_, locked := config.LoadAdminConfig(user)
	return locked
}

// SaveFeatureFlags persists feature flag settings to disk.
// Admin-locked fields in flags are silently ignored — the admin value is
// preserved so a rogue client cannot bypass IT policy.
// Initialized is always set to true so subsequent loads use the saved values.
func (s *SettingsService) SaveFeatureFlags(flags config.FeatureFlags) error {
	flags.Initialized = true

	// Preserve admin-locked values: restore the admin-controlled fields from
	// the effective flags so a user cannot bypass policy via the API.
	effective, locked := config.LoadAdminConfig(flags)
	flags = config.RestoreAdminLockedFields(flags, effective, locked)

	if err := config.Update(func(cfg *config.AppConfig) error {
		cfg.FeatureFlags = flags
		return nil
	}); err != nil {
		return err
	}
	if s.app != nil {
		s.app.applyFeatureFlagExclusions()
		s.app.syncMenuFeatureFlags()
	}
	return nil
}

// syncMenuFeatureFlags pushes the effective feature flags into the native menu
// so flag-gated items (Snowpark → Container Services) grey out when their
// feature is off. Called from startup and after SaveFeatureFlags.
func (a *App) syncMenuFeatureFlags() {
	if a.setMenuFeatureFlags != nil {
		a.setMenuFeatureFlags(loadEffectiveFeatureFlags())
	}
}

// applyFeatureFlagExclusions updates the Snowflake client's excluded extended
// object kinds based on the current feature flags. Called after connecting and
// after saving feature flags so disabled features don't incur unnecessary
// SHOW queries during schema expansion.
func (a *App) applyFeatureFlagExclusions() {
	client := a.currentClient()
	if client == nil {
		return
	}
	flags := loadEffectiveFeatureFlags()
	excl := make(map[string]bool)
	if !flags.DbtProjectBrowser {
		excl["DBT PROJECT"] = true
	}
	client.SetExcludedExtendedKinds(excl)
}

// GetNotebookPrefs returns the persisted notebook editor preferences.
// Returns sensible defaults when the config does not exist yet.
func (s *SettingsService) GetNotebookPrefs() config.NotebookPrefs {
	cfg, err := config.Load()
	if err != nil {
		return config.DefaultNotebookPrefs()
	}
	prefs := cfg.NotebookPrefs
	if prefs.SyntaxMode == "" {
		prefs.SyntaxMode = config.DefaultNotebookPrefs().SyntaxMode
	}
	return prefs
}

// SaveNotebookPrefs persists notebook editor preferences to disk.
func (s *SettingsService) SaveNotebookPrefs(prefs config.NotebookPrefs) error {
	return config.Update(func(cfg *config.AppConfig) error {
		cfg.NotebookPrefs = prefs
		return nil
	})
}

// GetFileWatchConfig returns the persisted file-watcher controls, with
// unconfigured fields (notably a never-set exclude-glob list) backfilled from
// the defaults so the Preferences UI shows the effective values.
func (s *SettingsService) GetFileWatchConfig() config.FileWatchConfig {
	cfg, err := config.Load()
	if err != nil {
		return config.DefaultFileWatchConfig()
	}
	return config.FileWatchConfigWithDefaults(cfg.FileWatch)
}

// SaveFileWatchConfig validates and persists the file-watcher controls. The new
// values take effect when the watcher is next (re)started — the frontend
// restarts it after saving so changes apply without an app restart.
//
// An exclude-glob list that still equals the defaults is collapsed back to the
// nil "unconfigured" sentinel so saving the modal unchanged doesn't pin today's
// defaults and forfeit exclude patterns added in future releases (see
// config.CollapseDefaultExcludeGlobs).
func (s *SettingsService) SaveFileWatchConfig(fw config.FileWatchConfig) error {
	fw = config.ValidateFileWatchConfig(fw)
	fw = config.CollapseDefaultExcludeGlobs(fw)
	return config.Update(func(cfg *config.AppConfig) error {
		cfg.FileWatch = fw
		return nil
	})
}

// GetDefaultFileWatchConfig returns the out-of-the-box file-watcher controls
// (for the Preferences "Reset to Defaults" button).
func (s *SettingsService) GetDefaultFileWatchConfig() config.FileWatchConfig {
	return config.DefaultFileWatchConfig()
}

// GetSessionConfig returns the persisted session management configuration.
// Zero-value fields are backfilled with CPU-based defaults.
func (s *SettingsService) GetSessionConfig() config.SessionConfig {
	cfg, err := config.Load()
	if err != nil {
		return config.DefaultSessionConfig()
	}
	sc := cfg.Session
	defaults := config.DefaultSessionConfig()
	if sc.MaxSessions == 0 {
		sc.MaxSessions = defaults.MaxSessions
	}
	if sc.MaxOpenConnsPerSession == 0 {
		sc.MaxOpenConnsPerSession = defaults.MaxOpenConnsPerSession
	}
	if sc.MaxIdleConnsPerSession == 0 {
		sc.MaxIdleConnsPerSession = defaults.MaxIdleConnsPerSession
	}
	if sc.InitMode == "" {
		sc.InitMode = defaults.InitMode
	}
	return sc
}

// SaveSessionConfig persists session management settings and applies them at runtime.
func (s *SettingsService) SaveSessionConfig(sc config.SessionConfig) error {
	// Validate and clamp values to valid ranges.
	sc = config.ValidateSessionConfig(sc)

	if err := config.Update(func(cfg *config.AppConfig) error {
		cfg.Session = sc
		return nil
	}); err != nil {
		return err
	}
	if s.app != nil {
		s.app.applySessionConfig(sc)
	}
	return nil
}

// GetDefaultSessionConfig returns the CPU-based default values (for the Reset button).
func (s *SettingsService) GetDefaultSessionConfig() config.SessionConfig {
	return config.DefaultSessionConfig()
}

// GetSessionInitMode returns the current session initialization mode ("lazy" or "eager").
func (s *SettingsService) GetSessionInitMode() string {
	if s.app == nil {
		return "lazy"
	}
	s.app.sessionConfigMu.RLock()
	mode := s.app.sessionInitMode
	s.app.sessionConfigMu.RUnlock()
	if mode == "" {
		return "lazy"
	}
	return mode
}

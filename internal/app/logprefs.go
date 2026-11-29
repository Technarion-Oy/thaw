// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"time"

	"thaw/internal/config"
	"thaw/internal/filesystem"
	"thaw/internal/logger"
	"thaw/internal/querylog"
)

// GetLogPrefs returns the effective file-logging preferences (persisted user
// values with IT-admin policy applied). An empty LogLevel is returned verbatim,
// not backfilled to a concrete level: it is the "use the build default"
// sentinel (debug in dev builds, info in production), and the modal renders it
// as an explicit "Use build default" choice. Backfilling here would let the
// synthesized level round-trip back through Save and silently pin the level,
// defeating the sentinel that ValidateLogPrefs / logger.SetLevel preserve.
func (s *SettingsService) GetLogPrefs() config.LogPrefs {
	return s.loadEffectiveLogPrefs()
}

// GetLogPrefsLocked returns a mask where true means the field is controlled by
// an IT-admin logging policy and cannot be changed by the user. The mask
// depends only on admin policy, not on the user's saved values, so no config
// read is needed (and there's no fallback to reconcile with loadEffectiveLogPrefs).
func (s *SettingsService) GetLogPrefsLocked() config.LogPrefsLocked {
	_, locked := config.LoadAdminLogPrefs(config.LogPrefs{})
	return locked
}

// UpdateLogPrefs validates and persists file-logging preferences, then applies
// them at runtime (log level + SQL-logging switches). Admin-locked fields in
// prefs are ignored: the enforced admin value is preserved so a client cannot
// bypass IT policy via the API.
func (s *SettingsService) UpdateLogPrefs(prefs config.LogPrefs) error {
	prefs = config.ValidateLogPrefs(prefs)

	// Preserve admin-locked values before persisting.
	effective, locked := config.LoadAdminLogPrefs(prefs)
	prefs = config.RestoreAdminLockedLogPrefs(prefs, effective, locked)
	// Re-validate: restoring an admin-locked field (e.g. a forced
	// IncludeQuerySQL=false) can reintroduce an inconsistent combination, so
	// normalize again before persisting. This keeps the on-disk value and the
	// runtime-applied value identical instead of relying on the next read to
	// reconcile them.
	prefs = config.ValidateLogPrefs(prefs)

	if err := config.Update(func(cfg *config.AppConfig) error {
		cfg.LogPrefs = prefs
		return nil
	}); err != nil {
		return err
	}

	// Apply the same value we just persisted (no re-read of config or
	// features.json): prefs already has admin-locked fields restored and is
	// normalized, so it equals the effective prefs GetLogPrefs would return.
	s.applyLogPrefs(prefs)
	return nil
}

// RevealLogFile opens the OS file manager and selects thaw.log so the user can
// inspect or share it for support diagnostics. It delegates to the shared
// filesystem.RevealInFinder helper (which handles the platform-specific
// selection quirks, notably explorer's /select, comma handling on Windows).
// logger.Path is always inside logger.Dir, satisfying the containment check.
func (s *SettingsService) RevealLogFile() error {
	return filesystem.RevealInFinder(logger.Path, logger.Dir)
}

// loadEffectiveLogPrefs reads the persisted LogPrefs and applies IT-admin
// logging policy on top. Returns admin-only defaults when config can't be read.
// The result is normalized so the "IncludeInternalQueries implies
// IncludeQuerySQL" invariant holds even after admin overrides — e.g. a policy
// that force-disables IncludeQuerySQL while leaving IncludeInternalQueries
// unlocked must not surface a checked-but-inert internal-queries switch.
func (s *SettingsService) loadEffectiveLogPrefs() config.LogPrefs {
	user := config.LogPrefs{}
	if cfg, err := config.Load(); err == nil {
		user = cfg.LogPrefs
	}
	effective, _ := config.LoadAdminLogPrefs(user)
	return config.ValidateLogPrefs(effective)
}

// applyLogPrefs applies the given preferences at runtime: it sets the logger's
// minimum level (a no-op for an empty LogLevel, keeping the build default) and
// caches the SQL-logging switches for the OnQuery hook to consult.
func (s *SettingsService) applyLogPrefs(prefs config.LogPrefs) {
	logger.SetLevel(prefs.LogLevel)
	s.logPrefsMu.Lock()
	s.logPrefs = prefs
	s.logPrefsMu.Unlock()
}

// currentLogPrefs returns a snapshot of the cached effective logging prefs.
func (s *SettingsService) currentLogPrefs() config.LogPrefs {
	s.logPrefsMu.RLock()
	defer s.logPrefsMu.RUnlock()
	return s.logPrefs
}

// maybeFileLogQuery writes an executed statement's SQL text to the application
// log file when LogPrefs.IncludeQuerySQL is enabled. Internal/background
// queries are only written when IncludeInternalQueries is also on. This is the
// file-based consumer of the same OnQuery choke point that feeds the in-memory
// query log, so there is a single source of truth for "what Thaw executed".
//
// Note the interaction with LogPrefs.LogLevel: successful queries are recorded
// at Info and failed ones at Error, so a log level of Warn/Error suppresses
// the successful-query entries (only failures survive the level filter). The
// Logging Preferences UI calls this dependency out; keep the two in sync if the
// levels here change.
func (s *SettingsService) maybeFileLogQuery(src querylog.Source, sql, qid string, err error, dur time.Duration) {
	prefs := s.currentLogPrefs()
	if !prefs.IncludeQuerySQL {
		return
	}
	if src == querylog.SourceInternal && !prefs.IncludeInternalQueries {
		return
	}
	attrs := []any{
		"source", string(src),
		"duration_ms", dur.Milliseconds(),
	}
	if qid != "" {
		attrs = append(attrs, "query_id", qid)
	}
	// Mask credential literals (PASSWORD=, SECRET_STRING=, *_TOKEN=, PASSPHRASE=,
	// …) before the statement lands on disk. thaw.log is retained and commonly
	// attached to bug reports; the raw DDL Thaw generates for secrets/integrations
	// embeds plaintext credentials. See issue #804 F1.
	attrs = append(attrs, "sql", redactSQLSecrets(sql))
	if err != nil {
		attrs = append(attrs, "err", err.Error())
		logger.L.Error("query executed", attrs...)
		return
	}
	logger.L.Info("query executed", attrs...)
}

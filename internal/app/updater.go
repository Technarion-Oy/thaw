// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"thaw/internal/config"
	"thaw/internal/logger"
	"thaw/internal/updater"
	"thaw/internal/version"
)

// updaterReleaseInfo is the Wails-free release metadata returned by
// nativeUpdater.Check so internal/app/updater.go stays decoupled from
// github.com/wailsapp/wails/v3/pkg/updater.
type updaterReleaseInfo struct {
	Version        string
	Notes          string
	ReleasePageURL string
	AssetName      string
	AssetSize      int64
}

// nativeUpdater abstracts Wails v3's *wailsupdater.Updater behind a small
// Wails-free interface (implemented by wailsUpdaterAdapter in runtime.go and
// stubbed by unit tests).
type nativeUpdater interface {
	Check(ctx context.Context) (*updaterReleaseInfo, error)
	DownloadAndInstall(ctx context.Context) error
	Restart(ctx context.Context) error
	SkipVersion(version string)
	SkippedVersion() string
	State() string
	DownloadedPath() string
}

// UpdaterService exposes on-demand & background update checks, signed
// download-and-install, skip-version, status inspection, and guarded
// restart-to-update as a Wails-bound service.
type UpdaterService struct {
	app *App

	mu             sync.RWMutex
	native         nativeUpdater
	install        updater.InstallInfo
	currentVersion string
	skippedVersion string
	pending        *updater.CheckResult
	lastState      string
	lastError      string
	lastErrorStage string
	subscribed     bool

	// checkMu serializes temporary SkipVersion overrides around on-demand
	// checks so concurrent checks cannot race on Wails's in-memory skip field.
	checkMu         sync.Mutex
	restartInFlight atomic.Bool
}

// NewUpdaterService creates an UpdaterService backed by app.
func NewUpdaterService(app *App) *UpdaterService {
	return &UpdaterService{
		app:            app,
		currentVersion: version.Version,
		install: updater.InstallInfo{
			Mode:          updater.InstallModeManual,
			CanSelfUpdate: false,
		},
		lastState: "idle",
	}
}

// updateCheckInterval throttles the background startup check so repeated app
// launches stay well under GitHub's 60 req/hour unauthenticated limit. The
// on-demand "Check for Updates…" menu action bypasses this and always hits the
// network.
const updateCheckInterval = 24 * time.Hour

// startupUpdateCheckDelay lets the window settle before the background check
// fires, keeping startup responsive.
const startupUpdateCheckDelay = 5 * time.Second

// configure attaches the initialized Wails updater adapter and detected
// installation metadata, hydrates the persisted skipped version, and
// subscribes to Wails updater lifecycle events.
func (s *UpdaterService) configure(native nativeUpdater, install updater.InstallInfo, currentVersion string) {
	skipped := ""
	if cfg, err := config.Load(); err == nil {
		skipped = updater.NormalizeVersion(cfg.UpdateCheck.SkippedVersion)
	}

	s.mu.Lock()
	s.native = native
	s.install = install
	if currentVersion != "" {
		s.currentVersion = currentVersion
	}
	s.skippedVersion = skipped
	if native != nil && skipped != "" {
		native.SkipVersion(skipped)
	}
	needSubscribe := !s.subscribed
	s.subscribed = true
	s.mu.Unlock()

	if needSubscribe {
		s.subscribeUpdaterEvents()
	}
}

func (s *UpdaterService) subscribeUpdaterEvents() {
	if s.app == nil {
		return
	}
	s.app.onEvent("wails:updater:download-started", func(_ any) {
		s.mu.Lock()
		s.lastState = "downloading"
		s.lastError = ""
		s.lastErrorStage = ""
		s.mu.Unlock()
		logger.L.Info("update download started")
	})
	s.app.onEvent("wails:updater:download-progress", func(_ any) {
		s.mu.Lock()
		s.lastState = "downloading"
		s.mu.Unlock()
	})
	s.app.onEvent("wails:updater:download-complete", func(_ any) {
		logger.L.Info("update download completed; starting verification")
	})
	s.app.onEvent("wails:updater:verifying", func(_ any) {
		s.mu.Lock()
		s.lastState = "verifying"
		s.mu.Unlock()
		logger.L.Info("verifying downloaded update signature and checksum")
	})
	s.app.onEvent("wails:updater:installing", func(_ any) {
		s.mu.Lock()
		s.lastState = "installing"
		s.mu.Unlock()
		logger.L.Info("staging verified update for restart")
	})
	s.app.onEvent("wails:updater:update-ready", func(_ any) {
		s.mu.Lock()
		s.lastState = "ready"
		s.lastError = ""
		s.lastErrorStage = ""
		if s.pending != nil {
			cp := *s.pending
			cp.Ready = true
			s.pending = &cp
		}
		s.mu.Unlock()
		logger.L.Info("update verified and ready to install on restart")
	})
	s.app.onEvent("wails:updater:error", func(data any) {
		stage, msg := extractUpdaterErrorInfo(data)
		s.mu.Lock()
		s.lastState = "error"
		s.lastErrorStage = stage
		s.lastError = msg
		s.mu.Unlock()
		logger.L.Warn("updater error", "stage", stage, "err", msg)
	})
}

func (s *UpdaterService) effectiveVersion() string {
	s.mu.RLock()
	v := s.currentVersion
	s.mu.RUnlock()
	if v == "" {
		return version.Version
	}
	return v
}

func (s *UpdaterService) appCtx() context.Context {
	if s.app != nil && s.app.ctx != nil {
		return s.app.ctx
	}
	return context.Background()
}

// GetUpdaterStatus returns a snapshot of the updater's current state,
// installation mode, and any staged or pending update so the frontend (and E2E
// smoke checks) can rehydrate cleanly.
func (s *UpdaterService) GetUpdaterStatus() updater.StatusSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cur := s.currentVersion
	if cur == "" {
		cur = version.Version
	}
	state := s.lastState
	if s.native != nil {
		if ns := s.native.State(); ns != "" && ns != "unconfigured" {
			state = ns
		}
	}
	if state == "" {
		state = "idle"
	}

	var pendingCopy *updater.CheckResult
	if s.pending != nil {
		cp := *s.pending
		if state == "ready" {
			cp.Ready = true
		}
		pendingCopy = &cp
	}

	return updater.StatusSnapshot{
		UpdatesEnabled: updater.Enabled,
		DevBuild:       !updater.IsValidSemver(cur),
		State:          state,
		CurrentVersion: cur,
		SkippedVersion: s.skippedVersion,
		CanSelfUpdate:  updater.Enabled && updater.IsValidSemver(cur) && s.install.CanSelfUpdate,
		InstallMode:    s.install.Mode,
		ManualReason:   s.install.ManualReason,
		Pending:        pendingCopy,
		LastError:      s.lastError,
		LastErrorStage: s.lastErrorStage,
	}
}

// CheckForUpdate performs an on-demand update check (Help → Check for Updates…).
// It bypasses background throttling and any previously skipped version so the
// user always gets a fresh answer. In dev builds it returns an immediate
// up-to-date result without hitting the network; in MAS (-tags mas) builds it
// fails closed with ErrUpdatesDisabled.
func (s *UpdaterService) CheckForUpdate() (updater.CheckResult, error) {
	cur := s.effectiveVersion()
	if !updater.Enabled {
		return updater.CheckResult{
			CurrentVersion: cur,
			InstallMode:    updater.InstallModeManual,
			ManualReason:   "Updates are managed by the Mac App Store.",
		}, updater.ErrUpdatesDisabled
	}

	s.mu.RLock()
	install := s.install
	native := s.native
	skipped := s.skippedVersion
	pending := s.pending
	s.mu.RUnlock()

	if !updater.IsValidSemver(cur) {
		return updater.CheckResult{
			Available:      false,
			CurrentVersion: cur,
			CanSelfUpdate:  false,
			InstallMode:    updater.InstallModeManual,
			ManualReason:   "Automatic updates are not available for development builds.",
		}, nil
	}

	// If an update is already verified and staged for restart, return it
	// directly so clicking Check for Updates… doesn't discard the staged build.
	if native != nil && native.State() == "ready" && pending != nil {
		res := *pending
		res.Ready = true
		return res, nil
	}

	if native == nil {
		return updater.CheckResult{
			CurrentVersion: cur,
			InstallMode:    install.Mode,
			ManualReason:   install.ManualReason,
		}, errors.New("updater is not initialized")
	}

	rel, err := s.checkLive(s.appCtx(), native, true)
	if err != nil {
		logger.L.Warn("on-demand update check failed", "err", err)
		return updater.CheckResult{
			CurrentVersion: cur,
			InstallMode:    install.Mode,
			ManualReason:   install.ManualReason,
		}, err
	}

	res := s.buildCheckResult(cur, rel, install, skipped)
	s.persistUpdateCheck(res)
	if res.Available {
		cp := res
		s.mu.Lock()
		s.pending = &cp
		s.lastState = "available"
		s.lastError = ""
		s.lastErrorStage = ""
		s.mu.Unlock()
	} else {
		s.mu.Lock()
		s.pending = nil
		s.lastState = "up-to-date"
		s.mu.Unlock()
	}
	return res, nil
}

// DownloadAndInstall downloads, verifies (SHA-256 + pinned Ed25519 signature),
// and stages the pending release for atomic replacement on restart. Progress
// and errors are streamed to the frontend via wails:updater:* events.
func (s *UpdaterService) DownloadAndInstall() error {
	cur := s.effectiveVersion()
	if !updater.Enabled {
		return updater.ErrUpdatesDisabled
	}
	if !updater.IsValidSemver(cur) {
		return updater.ErrDevBuild
	}

	s.mu.RLock()
	install := s.install
	native := s.native
	skipped := s.skippedVersion
	s.mu.RUnlock()

	if !install.CanSelfUpdate {
		if install.ManualReason != "" {
			return fmt.Errorf("%w: %s", updater.ErrManualUpdateRequired, install.ManualReason)
		}
		return updater.ErrManualUpdateRequired
	}
	if native == nil {
		return errors.New("updater is not initialized")
	}
	if native.State() == "ready" {
		return nil
	}

	ctx := s.appCtx()
	// If the update banner came from the 24h config cache (or the user is
	// retrying after an error), Wails's in-memory pending release may be empty —
	// run a live signed Check first so Wails has the verified Release struct.
	if native.State() != "available" {
		rel, err := s.checkLive(ctx, native, true)
		if err != nil {
			return err
		}
		if rel == nil {
			return errors.New("no newer update is currently available")
		}
		res := s.buildCheckResult(cur, rel, install, skipped)
		cp := res
		s.mu.Lock()
		s.pending = &cp
		s.mu.Unlock()
	}

	s.mu.Lock()
	s.lastError = ""
	s.lastErrorStage = ""
	s.mu.Unlock()

	return native.DownloadAndInstall(ctx)
}

// SkipVersion persists ver as skipped so background update checks stay silent
// until a newer version is published. Passing an empty string clears the skip.
func (s *UpdaterService) SkipVersion(ver string) error {
	if !updater.Enabled {
		return updater.ErrUpdatesDisabled
	}
	normalized := updater.NormalizeVersion(ver)
	if err := config.Update(func(c *config.AppConfig) error {
		c.UpdateCheck.SkippedVersion = normalized
		return nil
	}); err != nil {
		logger.L.Warn("failed to persist skipped version", "version", normalized, "err", err)
		return err
	}

	s.mu.Lock()
	s.skippedVersion = normalized
	native := s.native
	s.mu.Unlock()

	if native != nil {
		native.SkipVersion(normalized)
	}
	logger.L.Info("update version skipped", "version", normalized)
	return nil
}

// RestartToUpdate honors Thaw's app-level ShouldQuit close guards (running
// Snowflake queries and unsaved detached tabs across all open windows) off the
// OS UI main thread BEFORE invoking Wails v3's Restart swap helper.
//
// Running handleShouldQuit before Restart guarantees:
//   - Declining a running-query confirmation never spawns an orphaned swap
//     helper or leaves Wails stuck in ErrRestartPending.
//   - Linux GTK4 question dialogs never deadlock on the GTK main thread.
//   - If Restart fails to spawn the helper, WindowManager's quitting flag is
//     rolled back so the running app stays completely usable.
func (s *UpdaterService) RestartToUpdate() (updater.RestartResult, error) {
	if !updater.Enabled {
		return updater.RestartResult{}, updater.ErrUpdatesDisabled
	}

	s.mu.RLock()
	native := s.native
	install := s.install
	s.mu.RUnlock()

	if !install.CanSelfUpdate {
		return updater.RestartResult{}, updater.ErrManualUpdateRequired
	}
	if native == nil || (native.State() != "ready" && native.DownloadedPath() == "") {
		return updater.RestartResult{}, errors.New("no downloaded update is ready to install")
	}

	if !s.restartInFlight.CompareAndSwap(false, true) {
		return updater.RestartResult{}, errors.New("a restart is already in progress")
	}
	defer s.restartInFlight.Store(false)

	if s.app != nil && s.app.windowMgr != nil {
		if !s.app.windowMgr.handleShouldQuit() {
			return updater.RestartResult{Restarting: false, Cancelled: true}, nil
		}
	}

	if err := native.Restart(s.appCtx()); err != nil {
		// Restore quitting=false so normal window close guards continue to work
		// if helper spawn or readiness failed.
		if s.app != nil && s.app.windowMgr != nil {
			s.app.windowMgr.quitting.Store(false)
		}
		logger.L.Warn("restart to update failed", "err", err)
		return updater.RestartResult{}, err
	}

	return updater.RestartResult{Restarting: true}, nil
}

// checkLive invokes native.Check under checkMu. When ignoreSkipped is true
// (explicit on-demand check or explicit install), Wails's in-memory skip
// filter is temporarily cleared and restored afterward so background checks
// remain suppressed while user-initiated actions still see the latest release.
func (s *UpdaterService) checkLive(ctx context.Context, native nativeUpdater, ignoreSkipped bool) (*updaterReleaseInfo, error) {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()

	if ignoreSkipped {
		prev := native.SkippedVersion()
		if prev != "" {
			native.SkipVersion("")
			defer func() {
				s.mu.RLock()
				curSkip := s.skippedVersion
				s.mu.RUnlock()
				native.SkipVersion(curSkip)
			}()
		}
	}
	return native.Check(ctx)
}

func (s *UpdaterService) buildCheckResult(cur string, rel *updaterReleaseInfo, install updater.InstallInfo, skipped string) updater.CheckResult {
	res := updater.CheckResult{
		CurrentVersion: cur,
		CanSelfUpdate:  install.CanSelfUpdate,
		InstallMode:    install.Mode,
		ManualReason:   install.ManualReason,
		SkippedVersion: skipped,
	}
	if rel == nil {
		return res
	}
	res.LatestVersion = updater.NormalizeVersion(rel.Version)
	res.ReleaseNotes = rel.Notes
	res.ReleasePageURL = rel.ReleasePageURL
	res.AssetName = rel.AssetName
	res.AssetSize = rel.AssetSize
	res.Available = updater.IsNewer(res.LatestVersion, cur)
	return res
}

// startUpdateChecker runs the non-blocking background update check a few seconds
// after startup. It is a no-op for MAS (-tags mas) and "dev" builds. When a
// throttled cache entry is still fresh it reuses the cached release info;
// otherwise it hits the network via Wails's signed GitHub provider. Skipped
// versions are never emitted. All failures are silent (logged only).
func (s *UpdaterService) startUpdateChecker() {
	if !updater.Enabled {
		logger.L.Debug("update check disabled in MAS build")
		return
	}
	cur := s.effectiveVersion()
	if !updater.IsValidSemver(cur) {
		logger.L.Debug("update check skipped for dev build", "version", cur)
		return
	}
	go func() {
		ctx := s.appCtx()
		select {
		case <-ctx.Done():
			return
		case <-time.After(startupUpdateCheckDelay):
		}

		s.mu.RLock()
		install := s.install
		native := s.native
		s.mu.RUnlock()

		// Reuse a still-fresh cached result to avoid a needless network call.
		if cfg, err := config.Load(); err == nil {
			skipped := updater.NormalizeVersion(cfg.UpdateCheck.SkippedVersion)
			last := time.Unix(cfg.UpdateCheck.LastCheckUnix, 0)
			if cfg.UpdateCheck.LastCheckUnix > 0 && time.Since(last) < updateCheckInterval {
				latest := updater.NormalizeVersion(cfg.UpdateCheck.LatestVersion)
				if skipped != "" && latest == skipped {
					logger.L.Debug("cached update version skipped by user", "version", latest)
					return
				}
				res := updater.CheckResult{
					Available:      updater.IsNewer(latest, cur),
					CurrentVersion: cur,
					LatestVersion:  latest,
					ReleaseNotes:   cfg.UpdateCheck.ReleaseNotes,
					ReleasePageURL: cfg.UpdateCheck.ReleasePageURL,
					CanSelfUpdate:  install.CanSelfUpdate,
					InstallMode:    install.Mode,
					ManualReason:   install.ManualReason,
					SkippedVersion: skipped,
				}
				if res.Available {
					cp := res
					s.mu.Lock()
					s.pending = &cp
					s.mu.Unlock()
					s.emitUpdateAvailable(res)
				}
				return
			}
		}

		if native == nil {
			return
		}

		rel, err := s.checkLive(ctx, native, false)
		if err != nil {
			logger.L.Warn("background update check failed", "err", err)
			return
		}

		s.mu.RLock()
		skipped := s.skippedVersion
		s.mu.RUnlock()

		res := s.buildCheckResult(cur, rel, install, skipped)
		s.persistUpdateCheck(res)
		if res.Available {
			cp := res
			s.mu.Lock()
			s.pending = &cp
			s.mu.Unlock()
			s.emitUpdateAvailable(res)
		}
	}()
}

// persistUpdateCheck stores the latest check result in the config cache while
// preserving any persisted SkippedVersion.
func (s *UpdaterService) persistUpdateCheck(res updater.CheckResult) {
	if err := config.Update(func(c *config.AppConfig) error {
		c.UpdateCheck.LastCheckUnix = time.Now().Unix()
		if res.LatestVersion != "" {
			c.UpdateCheck.LatestVersion = res.LatestVersion
			c.UpdateCheck.ReleaseNotes = res.ReleaseNotes
			c.UpdateCheck.ReleasePageURL = res.ReleasePageURL
		}
		return nil
	}); err != nil {
		logger.L.Warn("failed to persist update check state", "err", err)
	}
}

// emitUpdateAvailable logs and notifies the active window that a newer version
// is available.
func (s *UpdaterService) emitUpdateAvailable(res updater.CheckResult) {
	logger.L.Info("update available", "current", res.CurrentVersion, "latest", res.LatestVersion, "canSelfUpdate", res.CanSelfUpdate)
	s.app.emitToActiveWindow("update:available", res)
}

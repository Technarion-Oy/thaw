// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"thaw/internal/config"
	"thaw/internal/logger"
	"thaw/internal/sfconfig"
	"thaw/internal/snowflake"
)

// maxTrayProfiles caps the number of Snowflake CLI profiles rendered in the
// tray submenu so unusually large config.toml files never produce an unusable
// OS popup menu.
const maxTrayProfiles = 32

// maxTrayStatusAccountLen bounds the account/profile name shown in the tray
// status line and hover tooltip.
const maxTrayStatusAccountLen = 40

// TrayIcons holds the embedded platform system-tray PNG assets threaded from
// main.go (where //go:embed can reach build/).
type TrayIcons struct {
	// Template is the monochrome black+alpha PNG used on macOS with
	// NSImage.template = YES so AppKit adapts automatically to light/dark menu bars.
	Template []byte
	// Light is the dark-glyph PNG used on Windows light taskbars.
	Light []byte
	// Dark is the light-glyph PNG used on Windows dark taskbars and Linux
	// StatusNotifierItem panels.
	Dark []byte
}

// SystemTrayStatus describes live OS system tray availability and active state
// for the System Tray settings UI.
type SystemTrayStatus struct {
	Available         bool   `json:"available"`
	Active            bool   `json:"active"`
	UnavailableReason string `json:"unavailableReason"`
}

// TrayOpenConnectPayload is emitted as "tray:open-connect" to the active
// workspace window when the user selects Open Connection Dialog… or clicks a
// Snowflake CLI profile that needs interactive credentials or error recovery.
type TrayOpenConnectPayload struct {
	ProfileName string `json:"profileName,omitempty"`
	Error       string `json:"error,omitempty"`
}

// trayMenuItemSpec is a declarative, Wails-free description of one system tray
// menu entry. Translated into *application.Menu inside runtime.go so tray.go
// stays outside the Wails shell-import boundary and remains unit-testable.
type trayMenuItemSpec struct {
	Label     string
	Disabled  bool
	Separator bool
	Submenu   []trayMenuItemSpec
	OnClick   func()
}

// traySnapshot is the desired visual & menu state pushed to an osSystemTray.
type traySnapshot struct {
	Label           string
	Tooltip         string
	Menu            []trayMenuItemSpec
	ProfilesVersion uint64
}

func trayMenuEqual(a, b []trayMenuItemSpec) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Label != b[i].Label ||
			a[i].Disabled != b[i].Disabled ||
			a[i].Separator != b[i].Separator ||
			(a[i].OnClick != nil) != (b[i].OnClick != nil) {
			return false
		}
		if !trayMenuEqual(a[i].Submenu, b[i].Submenu) {
			return false
		}
	}
	return true
}

func traySnapshotEqual(a, b traySnapshot) bool {
	return a.Label == b.Label &&
		a.Tooltip == b.Tooltip &&
		a.ProfilesVersion == b.ProfilesVersion &&
		trayMenuEqual(a.Menu, b.Menu)
}

// osSystemTray abstracts Wails v3's *application.SystemTray so tray.go stays
// Wails-free and unit-testable under -race.
type osSystemTray interface {
	Apply(snap traySnapshot)
	Destroy()
}

// osSystemTrayFactory creates and starts a live OS system tray handle.
// Returning (nil, reason) signals that the current host environment cannot
// display a system tray (e.g. headless Linux without D-Bus).
type osSystemTrayFactory func(icons TrayIcons, onPrimaryClick func()) (osSystemTray, string)

// trayController coordinates the opt-in OS system tray icon, live menu
// rebuilds, and quick actions (Show Thaw, Connect/Switch Profile, Cancel
// Running Query, Quit honoring ShouldQuit).
//
// Concurrency & lock-ordering invariant: ALL osSystemTray calls (factory,
// Apply, Destroy) execute sequentially on a single dedicated worker goroutine
// strictly outside mu, preventing InvokeSync main-thread deadlocks during
// startup, WindowClosing/ShouldQuit, live toggle, or ServiceShutdown.
type trayController struct {
	app  *App
	goos string

	mu                sync.Mutex
	cfg               config.SystemTrayConfig
	icons             TrayIcons
	factory           osSystemTrayFactory
	available         bool
	unavailableReason string
	active            bool
	runtimeReady      bool
	connectingProfile string
	activeProfile     string

	profilesLoaded     bool
	profilesInvalidGen uint64
	profilesVersion    uint64
	cachedProfiles     sfconfig.Config

	desiredGen   uint64
	appliedGen   uint64
	syncNotifyCh chan struct{}

	updateCh     chan struct{}
	stopCh       chan struct{}
	workerDone   chan struct{}
	started      bool
	shutdownDone bool

	connectInFlight atomic.Bool
	quitInFlight    atomic.Bool

	// Testable hooks (default to real App/service methods when nil).
	loadProfilesFn  func() (sfconfig.Config, error)
	connectFn       func(snowflake.ConnectParams) error
	disconnectFn    func() error
	cancelQueriesFn func()
	showAppFn       func()
	quitFn          func()
}

func newTrayController(app *App) *trayController {
	return &trayController{
		app:          app,
		goos:         goruntime.GOOS,
		cfg:          config.DefaultSystemTrayConfig(),
		syncNotifyCh: make(chan struct{}),
		updateCh:     make(chan struct{}, 1),
		stopCh:       make(chan struct{}),
	}
}

// configure attaches persisted settings, icon assets, and the platform tray
// factory and starts the coalescing worker goroutine. The tray icon itself is
// not materialized until onRuntimeReady() (or a live applyConfig call) so we
// never race Wails v3's startup main loop or GTK4 activation.
func (c *trayController) configure(
	cfg config.SystemTrayConfig,
	icons TrayIcons,
	factory osSystemTrayFactory,
	available bool,
	unavailableReason string,
) {
	c.mu.Lock()
	c.cfg = cfg
	c.icons = icons
	c.factory = factory
	c.available = available && factory != nil
	c.unavailableReason = unavailableReason
	if !c.available && c.unavailableReason == "" {
		c.unavailableReason = "System tray is unavailable in this environment."
	}
	startWorker := !c.started && !c.shutdownDone
	if startWorker {
		c.started = true
		c.workerDone = make(chan struct{})
	}
	c.mu.Unlock()

	if startWorker {
		go c.worker()
	}
}

// onRuntimeReady marks the Wails runtime active (called once the main window
// fires WindowRuntimeReady) so an opted-in tray icon starts cleanly on the live
// OS event loop.
func (c *trayController) onRuntimeReady() {
	c.mu.Lock()
	if c.shutdownDone {
		c.mu.Unlock()
		return
	}
	c.runtimeReady = true
	enabled := c.cfg.Enabled
	c.mu.Unlock()

	if enabled {
		c.signalUpdate()
	}
}

// applyConfig updates the opt-in setting and applies it live (creating or
// destroying the OS tray icon without requiring an app restart). Waits briefly
// for the worker to apply the new generation so an immediate GetSystemTrayStatus
// reflects the live state.
func (c *trayController) applyConfig(cfg config.SystemTrayConfig) {
	c.mu.Lock()
	if c.shutdownDone {
		c.mu.Unlock()
		return
	}
	c.cfg = cfg
	c.runtimeReady = true
	c.desiredGen++
	target := c.desiredGen
	started := c.started
	workerDone := c.workerDone
	c.mu.Unlock()

	if !started {
		return
	}
	c.signalUpdate()
	c.waitApplied(target, workerDone, 3*time.Second)
}

func (c *trayController) waitApplied(target uint64, workerDone <-chan struct{}, timeout time.Duration) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		c.mu.Lock()
		if c.appliedGen >= target || c.shutdownDone {
			c.mu.Unlock()
			return
		}
		ch := c.syncNotifyCh
		c.mu.Unlock()

		select {
		case <-ch:
		case <-workerDone:
			return
		case <-timer.C:
			return
		}
	}
}

// notifyStateChanged schedules a coalesced tray menu / label / tooltip refresh.
// Safe to call from any goroutine; instant no-op when the tray is disabled and
// inactive.
func (c *trayController) notifyStateChanged() {
	c.mu.Lock()
	needed := !c.shutdownDone && c.started && (c.cfg.Enabled || c.active)
	c.mu.Unlock()
	if needed {
		c.signalUpdate()
	}
}

// invalidateProfiles drops the cached Snowflake CLI profile list and triggers
// a tray refresh so edits made via ConnectModal or "Refresh Profiles" appear
// without re-parsing config.toml on every query start/finish.
func (c *trayController) invalidateProfiles() {
	c.mu.Lock()
	c.profilesLoaded = false
	c.profilesInvalidGen++
	needed := !c.shutdownDone && c.started && (c.cfg.Enabled || c.active)
	c.mu.Unlock()
	if needed {
		c.signalUpdate()
	}
}

// onConnectionChanged clears any previously tracked tray-selected profile name
// on both connect and disconnect (so switching to a different account through
// ConnectModal never leaves a stale profile checked in the tray) and triggers a
// refresh. When a connection is initiated via trayController.handleSelectProfile,
// it re-assigns activeProfile right after doConnect returns.
func (c *trayController) onConnectionChanged(_ bool) {
	c.mu.Lock()
	c.activeProfile = ""
	c.mu.Unlock()
	c.notifyStateChanged()
}

// status returns the live tray capability and active state for the settings UI.
func (c *trayController) status() SystemTrayStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return SystemTrayStatus{
		Available:         c.available,
		Active:            c.active,
		UnavailableReason: c.unavailableReason,
	}
}

// Shutdown signals the background worker to exit without blocking the UI
// thread. Wails runs ServiceShutdown inside InvokeSync on the UI thread, so
// blocking here while the worker calls InvokeSync (Apply or Windows Destroy)
// would stall exit until timeout. Wails's own cleanup() destroys every
// remaining system tray on the UI thread immediately after shutdownServices().
func (c *trayController) Shutdown() {
	c.mu.Lock()
	if c.shutdownDone {
		c.mu.Unlock()
		return
	}
	c.shutdownDone = true
	c.active = false
	close(c.stopCh)
	c.broadcastSyncLocked()
	c.mu.Unlock()
}

func (c *trayController) signalUpdate() {
	select {
	case c.updateCh <- struct{}{}:
	default:
	}
}

func (c *trayController) broadcastSyncLocked() {
	close(c.syncNotifyCh)
	c.syncNotifyCh = make(chan struct{})
}

func (c *trayController) worker() {
	defer close(c.workerDone)

	var activeTray osSystemTray
	var hasLastSnap bool
	var lastSnap traySnapshot

	destroyActive := func() {
		if activeTray == nil {
			return
		}
		activeTray.Destroy()
		activeTray = nil
		hasLastSnap = false
		lastSnap = traySnapshot{}
		c.mu.Lock()
		c.active = false
		c.profilesLoaded = false
		c.profilesInvalidGen++
		c.mu.Unlock()
	}

	reconcile := func() {
		c.mu.Lock()
		if c.shutdownDone {
			c.mu.Unlock()
			return
		}
		enabled := c.cfg.Enabled
		ready := c.runtimeReady
		gen := c.desiredGen
		factory := c.factory
		icons := c.icons
		c.mu.Unlock()

		if !enabled {
			destroyActive()
			c.markApplied(gen)
			return
		}
		if !ready {
			c.markApplied(gen)
			return
		}

		if activeTray == nil {
			if factory == nil {
				c.mu.Lock()
				c.available = false
				if c.unavailableReason == "" {
					c.unavailableReason = "System tray is unavailable in this environment."
				}
				c.active = false
				c.mu.Unlock()
				c.markApplied(gen)
				return
			}
			tray, reason := factory(icons, c.handleShowThaw)
			if tray == nil {
				c.mu.Lock()
				c.available = false
				if reason != "" {
					c.unavailableReason = reason
				}
				c.active = false
				c.mu.Unlock()
				c.markApplied(gen)
				return
			}
			activeTray = tray
			hasLastSnap = false
			c.mu.Lock()
			c.available = true
			c.unavailableReason = ""
			c.active = true
			c.mu.Unlock()
		}

		snap := c.buildSnapshot()
		if !hasLastSnap || !traySnapshotEqual(lastSnap, snap) {
			// Guard against entering InvokeSync if Shutdown started while
			// building the snapshot.
			c.mu.Lock()
			shuttingDown := c.shutdownDone
			c.mu.Unlock()
			if shuttingDown {
				return
			}
			activeTray.Apply(snap)
			lastSnap = snap
			hasLastSnap = true
		}
		c.markApplied(gen)
	}

	for {
		select {
		case <-c.stopCh:
			// Do NOT call activeTray.Destroy() here: Wails runs ServiceShutdown
			// on the UI thread via InvokeSync, and Wails's own cleanup()
			// destroys every remaining system tray on the UI thread immediately
			// after shutdownServices().
			return
		case <-c.updateCh:
			reconcile()
		}
	}
}

func (c *trayController) markApplied(gen uint64) {
	c.mu.Lock()
	if gen > c.appliedGen {
		c.appliedGen = gen
	}
	c.broadcastSyncLocked()
	c.mu.Unlock()
}

// buildSnapshot assembles the current tray label, tooltip, and declarative
// menu tree from live domain state (connection, running queries, sfconfig).
func (c *trayController) buildSnapshot() traySnapshot {
	connected, params := c.connectionState()
	running := c.runningQueryCount()

	c.mu.Lock()
	connectingProfile := c.connectingProfile
	activeProfile := c.activeProfile
	goos := c.goos
	c.mu.Unlock()

	var account string
	var user string
	if params != nil {
		account = strings.TrimSpace(params.Account)
		user = strings.TrimSpace(params.User)
	}

	profilesCfg, profilesVersion := c.loadProfiles()

	// Resolve which named profile (if any) matches the current connection so
	// both the status line and the profile submenu checkmark stay accurate.
	matchedProfile := ""
	if connected {
		if activeProfile != "" {
			for _, p := range profilesCfg.Connections {
				if p.Name == activeProfile {
					matchedProfile = activeProfile
					break
				}
			}
		}
		if matchedProfile == "" && account != "" {
			for _, p := range profilesCfg.Connections {
				if strings.EqualFold(strings.TrimSpace(p.Account), account) &&
					(user == "" || strings.EqualFold(strings.TrimSpace(p.User), user)) {
					matchedProfile = p.Name
					break
				}
			}
		}
	}

	statusLine := formatTrayStatusLine(connected, matchedProfile, account, connectingProfile, running)
	label, tooltip := formatTrayLabelAndTooltip(goos, connected, running, statusLine)

	menu := make([]trayMenuItemSpec, 0, 8)
	menu = append(menu,
		trayMenuItemSpec{
			Label:    statusLine,
			Disabled: true,
		},
		trayMenuItemSpec{Separator: true},
		trayMenuItemSpec{
			Label:   "Show Thaw",
			OnClick: c.handleShowThaw,
		},
		trayMenuItemSpec{Separator: true},
		trayMenuItemSpec{
			Label:   profileSubmenuLabel(connected),
			Submenu: c.buildProfileSubmenu(profilesCfg, connected, matchedProfile, connectingProfile != ""),
		},
	)

	cancelLabel := "Cancel Running Query"
	if running > 1 {
		cancelLabel = fmt.Sprintf("Cancel Running Queries (%d)", running)
	}
	cancelItem := trayMenuItemSpec{
		Label:    cancelLabel,
		Disabled: running == 0,
	}
	if running > 0 {
		cancelItem.OnClick = c.handleCancelRunningQueries
	}
	menu = append(menu,
		cancelItem,
		trayMenuItemSpec{Separator: true},
		trayMenuItemSpec{
			Label:   "Quit Thaw",
			OnClick: c.handleQuit,
		},
	)

	return traySnapshot{
		Label:           label,
		Tooltip:         tooltip,
		Menu:            menu,
		ProfilesVersion: profilesVersion,
	}
}

func (c *trayController) buildProfileSubmenu(
	profilesCfg sfconfig.Config,
	connected bool,
	matchedProfile string,
	connecting bool,
) []trayMenuItemSpec {
	items := make([]trayMenuItemSpec, 0, len(profilesCfg.Connections)+5)

	if len(profilesCfg.Connections) == 0 {
		items = append(items, trayMenuItemSpec{
			Label:    "No Snowflake CLI profiles found",
			Disabled: true,
		})
	} else {
		limit := len(profilesCfg.Connections)
		truncated := false
		if limit > maxTrayProfiles {
			limit = maxTrayProfiles
			truncated = true
		}
		for i := 0; i < limit; i++ {
			prof := profilesCfg.Connections[i]
			label := prof.Name
			if prof.Name == profilesCfg.DefaultConnection {
				label += " (default)"
			}
			if matchedProfile != "" && prof.Name == matchedProfile {
				label = "✓ " + label
			}
			p := prof
			items = append(items, trayMenuItemSpec{
				Label:    label,
				Disabled: connecting,
				OnClick: func() {
					c.handleSelectProfile(p)
				},
			})
		}
		if truncated {
			items = append(items, trayMenuItemSpec{
				Label:    fmt.Sprintf("Showing first %d of %d profiles…", maxTrayProfiles, len(profilesCfg.Connections)),
				Disabled: true,
			})
		}
	}

	items = append(items,
		trayMenuItemSpec{Separator: true},
		trayMenuItemSpec{
			Label:   "Refresh Profiles",
			OnClick: c.invalidateProfiles,
		},
		trayMenuItemSpec{
			Label:   "Open Connection Dialog…",
			OnClick: func() { c.openConnectDialog("", "") },
		},
	)

	if connected {
		items = append(items, trayMenuItemSpec{
			Label:    "Disconnect",
			Disabled: connecting,
			OnClick:  c.handleDisconnect,
		})
	}
	return items
}

func (c *trayController) connectionState() (bool, *snowflake.ConnectParams) {
	if c.app == nil {
		return false, nil
	}
	client := c.app.currentClient()
	if client == nil {
		return false, nil
	}
	return true, c.app.currentConnectParams()
}

func (c *trayController) runningQueryCount() int {
	if c.app == nil {
		return 0
	}
	return c.app.runningQueryCount()
}

func (c *trayController) loadProfiles() (sfconfig.Config, uint64) {
	c.mu.Lock()
	if c.profilesLoaded {
		cfg := c.cachedProfiles
		ver := c.profilesVersion
		c.mu.Unlock()
		return cfg, ver
	}
	startGen := c.profilesInvalidGen
	loadFn := c.loadProfilesFn
	c.mu.Unlock()

	var cfg sfconfig.Config
	var err error
	if loadFn != nil {
		cfg, err = loadFn()
	} else if c.app != nil && c.app.connectionSvc != nil {
		cfg, err = c.app.connectionSvc.LoadSnowflakeCLIConfig()
	}
	if err != nil {
		logger.L.Debug("tray: failed to load Snowflake CLI profiles", "err", err)
		cfg = sfconfig.Config{}
	}

	c.mu.Lock()
	c.profilesVersion++
	ver := c.profilesVersion
	// Only populate the cache if no invalidateProfiles() raced in while we
	// were reading config.toml, so the follow-up reconcile reloads the post-edit
	// file instead of serving a stale snapshot.
	if c.profilesInvalidGen == startGen {
		c.cachedProfiles = cfg
		c.profilesLoaded = true
	}
	c.mu.Unlock()
	return cfg, ver
}

// ── Quick action handlers (always invoked off the OS main thread) ────────────

func (c *trayController) handleShowThaw() {
	if c.showAppFn != nil {
		c.showAppFn()
	} else if c.app != nil {
		c.app.showApp()
	}
	if c.app != nil && c.app.windowMgr != nil {
		c.app.windowMgr.focusActiveWindow()
	}
}

func (c *trayController) openConnectDialog(profileName, errMsg string) {
	if c.showAppFn != nil {
		c.showAppFn()
	} else if c.app != nil {
		c.app.showApp()
	}
	if c.app == nil {
		return
	}
	if c.app.windowMgr != nil {
		wsID := c.app.windowMgr.activeWorkspaceWindowID()
		c.app.windowMgr.focusWindow(wsID)
	}
	c.app.emitToWorkspaceWindow("tray:open-connect", TrayOpenConnectPayload{
		ProfileName: profileName,
		Error:       errMsg,
	})
}

func (c *trayController) handleSelectProfile(prof sfconfig.Connection) {
	if !c.connectInFlight.CompareAndSwap(false, true) {
		return
	}
	defer c.connectInFlight.Store(false)

	if !canAutoConnectProfile(prof) {
		c.openConnectDialog(prof.Name, "")
		return
	}

	connected, _ := c.connectionState()
	if connected && c.runningQueryCount() > 0 && c.app != nil {
		res, err := c.app.confirmDialog(confirmDialogOpts{
			title:         "Query running",
			message:       fmt.Sprintf("A query is currently running. Disconnect and switch to profile %q?", prof.Name),
			buttons:       []string{"Switch anyway", "Cancel"},
			defaultButton: "Cancel",
			cancelButton:  "Cancel",
		})
		if err != nil || res != "Switch anyway" {
			return
		}
	}

	c.mu.Lock()
	c.connectingProfile = prof.Name
	c.mu.Unlock()
	c.notifyStateChanged()

	defer func() {
		c.mu.Lock()
		c.connectingProfile = ""
		c.mu.Unlock()
		c.notifyStateChanged()
	}()

	// Do NOT disconnect before connecting: ConnectionService.Connect tears down
	// the previous session only after the new client authenticates, so a failed
	// SSO/key/password login preserves the existing working session.
	params := connectParamsFromProfile(prof)
	if err := c.doConnect(params); err != nil {
		logger.L.Warn("tray: connect profile failed", "profile", prof.Name, "err", err)
		c.openConnectDialog(prof.Name, err.Error())
		return
	}

	c.mu.Lock()
	c.activeProfile = prof.Name
	c.mu.Unlock()
}

func (c *trayController) handleDisconnect() {
	if !c.connectInFlight.CompareAndSwap(false, true) {
		return
	}
	defer c.connectInFlight.Store(false)

	connected, _ := c.connectionState()
	if !connected {
		return
	}
	if c.runningQueryCount() > 0 && c.app != nil {
		res, err := c.app.confirmDialog(confirmDialogOpts{
			title:         "Query running",
			message:       "A query is currently running. Disconnect anyway?",
			buttons:       []string{"Disconnect anyway", "Cancel"},
			defaultButton: "Cancel",
			cancelButton:  "Cancel",
		})
		if err != nil || res != "Disconnect anyway" {
			return
		}
	}
	if err := c.doDisconnect(); err != nil {
		logger.L.Warn("tray: disconnect failed", "err", err)
	}
}

func (c *trayController) doConnect(params snowflake.ConnectParams) error {
	if c.connectFn != nil {
		return c.connectFn(params)
	}
	if c.app == nil || c.app.connectionSvc == nil {
		return errRuntimeNotInitialized
	}
	return c.app.connectionSvc.Connect(params)
}

func (c *trayController) doDisconnect() error {
	if c.disconnectFn != nil {
		return c.disconnectFn()
	}
	if c.app == nil || c.app.connectionSvc == nil {
		return nil
	}
	return c.app.connectionSvc.Disconnect()
}

func (c *trayController) handleCancelRunningQueries() {
	if c.cancelQueriesFn != nil {
		c.cancelQueriesFn()
	} else if c.app != nil {
		c.app.cancelAllRunningQueries()
	}
	c.notifyStateChanged()
}

// handleQuit honors WindowManager.handleShouldQuit (running-query and
// dirty-detached-tab close guards + window geometry persistence) off the OS
// main thread before calling App.quit(). Running handleShouldQuit here ensures:
//   - Linux GTK4 question dialogs never deadlock on the GTK main thread.
//   - All platforms honor ShouldQuit even if the platform quit implementation
//     does not re-enter the ShouldQuit callback.
//   - When Wails subsequently runs ShouldQuit during teardown, wm.quitting is
//     already true so no double prompt can occur.
func (c *trayController) handleQuit() {
	if !c.quitInFlight.CompareAndSwap(false, true) {
		return
	}
	defer c.quitInFlight.Store(false)

	if c.app != nil && c.app.windowMgr != nil {
		if !c.app.windowMgr.handleShouldQuit() {
			return
		}
	}
	if c.quitFn != nil {
		c.quitFn()
		return
	}
	if c.app != nil {
		c.app.quit()
	}
}

// ── Pure formatting & profile-conversion helpers ─────────────────────────────

func profileSubmenuLabel(connected bool) string {
	if connected {
		return "Switch Profile"
	}
	return "Connect Profile"
}

func truncateRunes(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-1]) + "…"
}

func formatTrayStatusLine(connected bool, profileName, account, connectingProfile string, runningQueries int) string {
	var base string
	switch {
	case connectingProfile != "":
		base = "Connecting to " + truncateRunes(connectingProfile, maxTrayStatusAccountLen) + "…"
	case connected:
		target := profileName
		if target == "" {
			target = account
		}
		if target == "" {
			target = "Snowflake"
		}
		base = "Connected: " + truncateRunes(target, maxTrayStatusAccountLen)
	default:
		base = "Disconnected"
	}

	switch {
	case runningQueries == 1:
		return base + " · 1 query running"
	case runningQueries > 1:
		return fmt.Sprintf("%s · %d queries running", base, runningQueries)
	default:
		return base
	}
}

func formatTrayLabelAndTooltip(goos string, connected bool, runningQueries int, statusLine string) (label, tooltip string) {
	switch goos {
	case "darwin":
		switch {
		case runningQueries > 99:
			label = "99+"
		case runningQueries > 0:
			label = strconv.Itoa(runningQueries)
		case connected:
			label = "•"
		default:
			label = ""
		}
		tooltip = "Thaw — " + statusLine
	case "windows":
		label = ""
		tooltip = "Thaw — " + statusLine
	default: // linux and others
		// Keep StatusNotifierItem Title/Id stable ("Thaw") so desktop shells
		// never fall back to a blank or "Wails" title; hover tooltip carries
		// the live connection and running-query status line.
		label = "Thaw"
		tooltip = statusLine
	}
	return label, tooltip
}

// canAutoConnectProfile reports whether a Snowflake CLI profile carries enough
// non-interactive settings to attempt a direct Connect from the system tray
// without opening ConnectModal first.
func canAutoConnectProfile(conn sfconfig.Connection) bool {
	if strings.TrimSpace(conn.Account) == "" {
		return false
	}
	auth := strings.ToLower(strings.TrimSpace(conn.Authenticator))
	switch auth {
	case "externalbrowser":
		return true
	case "snowflake_jwt":
		return strings.TrimSpace(conn.User) != "" && strings.TrimSpace(conn.PrivateKeyPath) != ""
	case "programmatic_access_token", "oauth":
		return strings.TrimSpace(conn.Token) != "" || strings.TrimSpace(conn.TokenFilePath) != ""
	case "oauth_client_credentials":
		return strings.TrimSpace(conn.OAuthClientID) != "" && strings.TrimSpace(conn.OAuthClientSecret) != ""
	case "oauth_authorization_code":
		return strings.TrimSpace(conn.OAuthClientID) != ""
	case "workload_identity":
		return strings.TrimSpace(conn.WorkloadIdentityProvider) != ""
	case "okta":
		return strings.TrimSpace(conn.User) != "" && conn.Password != "" && strings.TrimSpace(conn.OktaURL) != ""
	default:
		// "", "snowflake", "username_password_mfa"
		return strings.TrimSpace(conn.User) != "" && conn.Password != ""
	}
}

func connectParamsFromProfile(conn sfconfig.Connection) snowflake.ConnectParams {
	proxyProto := conn.ProxyProtocol
	if conn.ProxyHost != "" && proxyProto == "" {
		proxyProto = "http"
	}
	return snowflake.ConnectParams{
		Account:                           conn.Account,
		User:                              conn.User,
		Password:                          conn.Password,
		Role:                              conn.Role,
		Warehouse:                         conn.Warehouse,
		Database:                          conn.Database,
		Schema:                            conn.Schema,
		Authenticator:                     strings.ToLower(strings.TrimSpace(conn.Authenticator)),
		Passcode:                          conn.Passcode,
		OktaURL:                           conn.OktaURL,
		PrivateKeyPath:                    conn.PrivateKeyPath,
		PrivateKeyPassphrase:              conn.PrivateKeyPassphrase,
		Token:                             conn.Token,
		TokenFilePath:                     conn.TokenFilePath,
		OAuthClientID:                     conn.OAuthClientID,
		OAuthClientSecret:                 conn.OAuthClientSecret,
		OAuthTokenRequestURL:              conn.OAuthTokenRequestURL,
		OAuthAuthorizationURL:             conn.OAuthAuthorizationURL,
		OAuthRedirectURI:                  conn.OAuthRedirectURI,
		OAuthScope:                        conn.OAuthScope,
		EnableSingleUseRefreshTokens:      conn.EnableSingleUseRefreshTokens,
		WorkloadIdentityProvider:          conn.WorkloadIdentityProvider,
		WorkloadIdentityEntraResource:     conn.WorkloadIdentityEntraResource,
		WorkloadIdentityImpersonationPath: conn.WorkloadIdentityImpersonationPath,
		ProxyHost:                         conn.ProxyHost,
		ProxyPort:                         conn.ProxyPort,
		ProxyUser:                         conn.ProxyUser,
		ProxyPassword:                     conn.ProxyPassword,
		ProxyProtocol:                     proxyProto,
		NoProxy:                           conn.NoProxy,
	}
}

// ── Wails-bound SettingsService IPC methods ──────────────────────────────────

// GetSystemTrayConfig returns the persisted opt-in system tray preference.
func (s *SettingsService) GetSystemTrayConfig() config.SystemTrayConfig {
	cfg, err := config.Load()
	if err != nil {
		return config.DefaultSystemTrayConfig()
	}
	return cfg.SystemTray
}

// SaveSystemTrayConfig persists the system tray preference and toggles the OS
// system tray icon live without requiring a restart.
func (s *SettingsService) SaveSystemTrayConfig(tc config.SystemTrayConfig) error {
	if err := config.Update(func(cfg *config.AppConfig) error {
		cfg.SystemTray = tc
		return nil
	}); err != nil {
		return err
	}
	if s.app != nil && s.app.trayCtrl != nil {
		s.app.trayCtrl.applyConfig(tc)
	}
	return nil
}

// GetSystemTrayStatus returns live OS system tray availability and whether the
// tray icon is currently active.
func (s *SettingsService) GetSystemTrayStatus() SystemTrayStatus {
	if s.app == nil || s.app.trayCtrl == nil {
		return SystemTrayStatus{
			Available:         false,
			Active:            false,
			UnavailableReason: "System tray controller is not initialized.",
		}
	}
	return s.app.trayCtrl.status()
}

// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thaw/internal/apperrors"
	"thaw/internal/config"
	"thaw/internal/fnmeta"
	"thaw/internal/logger"
	"thaw/internal/mcp"
	"thaw/internal/migration"
	"thaw/internal/session"
	"thaw/internal/snowflake"
	"thaw/internal/snowpark"
	"thaw/internal/updater"
	"thaw/internal/version"
)

// tabSession holds the per-tab Snowflake client and the two-phase query
// execution state that was previously global on App.
type tabSession struct {
	client *snowflake.Client
	// shared is true when client is the app's shared client (single-use MFA
	// credential auth — the tab reuses the one connection instead of opening its
	// own login, which would re-send a spent one-time passcode). Such a tab must
	// never Close the client, which the shared connection lifecycle owns. #804.
	shared             bool
	lastUsed           atomic.Int64 // UnixNano timestamp for LRU eviction
	inUse              atomic.Int32 // incremented during non-query client RPCs to prevent eviction mid-flight
	queryMu            sync.Mutex
	queryID            string
	queryDone          chan struct{}
	queryResult        *snowflake.QueryResult
	queryErr           error
	queryCancelFunc    context.CancelFunc
	queryCancelCtxDone <-chan struct{}
	queryLogEntryID    int         // ID in queryLog for RUNNING → final status updates
	queryLogStart      time.Time   // timestamp when the query was submitted, for duration
	queryWorkHandle    *workHandle // tracks in-flight query for desktop notifications & dock badge
}

// tabSessionInitMu serializes lazy creation of new tab sessions so that two
// concurrent calls for the same tabId do not both open a connection.
var tabSessionInitMu sync.Mutex

// App is the main application struct. Methods bound here are callable from the frontend.
type App struct {
	ctx          context.Context
	wailsApp     *application.App
	windowMgr    *WindowManager
	launch       *launchCoordinator
	workNotifier *workNotifier
	trayCtrl     *trayController
	trayIcons    TrayIcons

	// coldLaunchDir, coldLaunchExtraDirs, coldLaunchFiles, and
	// coldLaunchDeepLinks capture validated CLI arguments parsed from os.Args
	// on cold launch.
	coldLaunchDir       string
	coldLaunchExtraDirs []string
	coldLaunchFiles     []string
	coldLaunchDeepLinks []DeepLinkAction

	// Optional test hooks (nil in production).
	windowFactory   func(windowCreateOpts) (nativeWindow, error)
	confirmDialogFn func(confirmDialogOpts) (string, error)

	// connMu guards the shared connection state — client and connectParams —
	// which Connect/Disconnect write and many IPC methods read. Wails invokes
	// IPC methods on concurrent goroutines, so per the Go memory model these
	// pointer reads/writes must be synchronized. Readers must go through
	// currentClient()/currentConnectParams() rather than touching the fields
	// directly. (a.ctx is deliberately not guarded: it is set once in startup()
	// before any IPC method can run and is never reassigned.)
	connMu        sync.RWMutex
	client        *snowflake.Client
	connectParams *snowflake.ConnectParams // stored after a successful Connect for notebook session init

	fnStore          *fnmeta.Store        // local SQLite cache for Snowflake function metadata
	logCleanup       func()               // closes the log rotation file on shutdown
	savedWindowState *session.WindowState // non-nil when a persisted window state was loaded at launch

	// Wails-bound domain services extracted from App (Wave 1, #1051).
	filesystemSvc *FilesystemService
	gitSvc        *GitService
	settingsSvc   *SettingsService
	aiSvc         *AIService
	mcpSvc        *MCPService
	updaterSvc    *UpdaterService

	// Wails-bound domain services extracted from App (Wave 2, #1051).
	connectionSvc *ConnectionService
	querySvc      *QueryService
	snowparkSvc   *SnowparkService
	migrationSvc  *MigrationService
	erDesignerSvc *ERDesignerService

	// Wails-bound domain services extracted from App (Wave 3, #1051).
	objectsSvc   *ObjectsService
	ddlSvc       *DDLService
	accountSvc   *AccountService
	policySvc    *PolicyService
	containerSvc *ContainerService

	// MCP server manager (multi-session, started/stopped on user action).
	mcpManager *mcp.Manager

	// Per-tab isolated Snowflake sessions.
	tabSessions sync.Map // string (tabId) → *tabSession

	// evictedContexts caches session context (role/wh/db/schema) for tabs whose
	// sessions were evicted by LRU. Restored transparently on next use.
	evictedContexts sync.Map // string (tabId) → snowflake.SessionContext

	// Session management runtime state (configurable via View → Advanced → Session Management…).
	sessionConfigMu    sync.RWMutex
	sessionMaxSessions int
	sessionMaxOpen     int
	sessionMaxIdle     int
	sessionInitMode    string
	sessionIdleTimeout time.Duration
	sessionIdleStopCh  chan struct{}

	// Cached working directory — the single source of truth for this process's
	// folder, guarded by exportDirMu (set on startup and by SaveGitConfig).
	exportDirMu     sync.RWMutex
	cachedExportDir string

	// workdirOverridden marks this process as an "Open Folder in New Window"
	// instance: it was launched with --workdir=<dir>, so its folder lives only in
	// cachedExportDir and is never persisted back to the shared config (see
	// GetGitConfig / SaveGitConfig), letting windows operate on different folders
	// without fighting. Set once in NewApp and never mutated, so no lock is needed.
	workdirOverridden bool

	// Embedded terminal (pseudo-terminal), keyed per window ID.
	ptyMu sync.Mutex
	ptys  map[string]*windowPTY

	setQueryLogMenuCheck func(bool) // set by buildMenu; updates the native menu checkbox

	// setMenuConnected is set by buildMenu; it enables/disables the native menu
	// items that need a live Snowflake connection (Tag Management, Export
	// Database DDL, Schema Migration, Create dbt Project, MCP Sessions, the two
	// Snowpark notebook items). Called by Connect/Disconnect. Nil in tests, which
	// construct App without a menu.
	setMenuConnected func(bool)

	// setMenuFeatureFlags is set by buildMenu; it enables/disables the native
	// menu items that also sit behind a feature flag (the Snowpark → Container
	// Services submenu). Called from startup and SaveFeatureFlags. Nil in tests.
	setMenuFeatureFlags func(config.FeatureFlags)

	// thirdPartyNotices is the generated copyright-notice / license-text bundle
	// for every third-party package Thaw redistributes (embedded at build time
	// from THIRD_PARTY_NOTICES.md). Served to the About dialog via
	// GetThirdPartyNotices. Set once in NewApp and never mutated.
	thirdPartyNotices string

	// licenseText is the embedded GPL-3.0 LICENSE content shown in the
	// first-launch license agreement gate (see license.go). Served to the
	// frontend via GetLicenseText. Set once in NewApp and never mutated.
	licenseText string
}

// NewApp creates and returns a new App instance for use with the Wails runtime.
// thirdPartyNotices is the embedded THIRD_PARTY_NOTICES.md content shown in the
// About dialog; licenseText is the embedded LICENSE shown in the first-launch
// license agreement.
func NewApp(thirdPartyNotices, licenseText string) *App {
	a := &App{
		launch:            newLaunchCoordinator(),
		workdirOverridden: workdirOverrideArg() != "",
		thirdPartyNotices: thirdPartyNotices,
		licenseText:       licenseText,
		ptys:              make(map[string]*windowPTY),
	}
	a.windowMgr = newWindowManager(a, a.workdirOverridden)
	a.workNotifier = newWorkNotifier(a)
	a.trayCtrl = newTrayController(a)
	a.filesystemSvc = NewFilesystemService(a)
	a.gitSvc = NewGitService(a)
	a.settingsSvc = NewSettingsService(a)
	a.aiSvc = NewAIService()
	a.mcpSvc = NewMCPService(a)
	a.updaterSvc = NewUpdaterService(a)
	a.connectionSvc = NewConnectionService(a)
	a.querySvc = NewQueryService(a)
	a.snowparkSvc = NewSnowparkService(a)
	a.migrationSvc = NewMigrationService(a)
	a.erDesignerSvc = NewERDesignerService(a)
	a.objectsSvc = NewObjectsService(a)
	a.ddlSvc = NewDDLService(a)
	a.accountSvc = NewAccountService(a)
	a.policySvc = NewPolicyService(a)
	a.containerSvc = NewContainerService(a)
	return a
}

// currentClient returns the shared Snowflake client under the connection read
// lock (nil when disconnected). IPC readers must call this instead of touching
// a.client directly so they don't race with Connect/Disconnect, which run on
// concurrent Wails IPC goroutines. The lock is held only for the pointer read;
// callers operate on the returned snapshot, so a subsequent Disconnect that
// nils the field cannot turn a live call into a nil-deref.
func (a *App) currentClient() *snowflake.Client {
	a.connMu.RLock()
	defer a.connMu.RUnlock()
	return a.client
}

// currentConnectParams returns the params captured by the last successful
// Connect under the connection read lock (nil when disconnected).
func (a *App) currentConnectParams() *snowflake.ConnectParams {
	a.connMu.RLock()
	defer a.connMu.RUnlock()
	return a.connectParams
}

// setDefaultWarehouse updates the stored connectParams with a copy carrying
// warehouse so future tab sessions inherit it without mutating a struct pointer
// already returned by currentConnectParams.
func (a *App) setDefaultWarehouse(warehouse string) {
	a.connMu.Lock()
	if a.connectParams != nil {
		cp := *a.connectParams
		cp.Warehouse = warehouse
		a.connectParams = &cp
	}
	a.connMu.Unlock()
}

// workdirOverrideArg returns the directory passed via --workdir=<dir> on the
// command line, or "" if absent. Supported as an explicit CLI launch flag so a
// Thaw process can open rooted at a specific folder without overwriting the
// persisted workspace config. Deliberately arg-only (no env fallback): honoring
// a stray/inherited env var would silently turn a normal launch into an
// override window (blanked remote/branch, non-persisting saves) with no clear
// indicator.
func workdirOverrideArg() string {
	for _, arg := range os.Args[1:] {
		if arg == "--" {
			return ""
		}
		if dir, ok := strings.CutPrefix(arg, "--workdir="); ok && dir != "" {
			return dir
		}
	}
	return ""
}

// ServiceStartup implements application.ServiceStartup and runs when the Wails
// v3 runtime initializes services.
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.startup(ctx)
	return nil
}

// ServiceShutdown implements application.ServiceShutdown and runs during Wails
// v3 application teardown.
func (a *App) ServiceShutdown() error {
	a.shutdown(a.ctx)
	return nil
}

// startup is called by ServiceStartup when the Wails runtime initializes the
// application. It stores the application context and initializes logging and
// delegated services.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.logCleanup = logger.Init()
	// Grey out flag-gated native menu items whose feature is switched off.
	a.syncMenuFeatureFlags()
	// Apply persisted logging preferences (runtime log level, SQL-logging
	// switches) with any IT-admin policy on top of the build default level.
	a.settingsSvc.applyLogPrefs(a.settingsSvc.loadEffectiveLogPrefs())
	logger.L.Info("application started")

	// Cache the export directory so file management IPC methods don't re-read config.
	// A validated cold-launch directory (--workdir= / --workdir / positional dir)
	// wins over the persisted dir and retitles the window so the two are tellable
	// apart. Raw --workdir= values (when startup is invoked directly without
	// prepareColdLaunch, e.g. in tests) are still validated via validateBaseDir.
	if a.coldLaunchDir != "" {
		logger.L.Info("launched with working-directory override", "dir", a.coldLaunchDir)
		a.setExportDir(a.coldLaunchDir)
		a.setWindowTitle("Thaw — " + filepath.Base(a.coldLaunchDir))
	} else if dir := workdirOverrideArg(); dir != "" {
		if clean, ok := validateBaseDir(dir); ok {
			logger.L.Info("launched with working-directory override", "dir", clean)
			a.setExportDir(clean)
			a.setWindowTitle("Thaw — " + filepath.Base(clean))
		} else {
			logger.L.Warn("ignoring invalid --workdir argument")
			a.workdirOverridden = false
			if a.windowMgr != nil {
				a.windowMgr.setWorkdirOverridden(MainWindowID, false)
			}
			if cfg, err := config.Load(); err == nil {
				a.setExportDir(cfg.Git.ExportDir)
			}
		}
	} else if cfg, err := config.Load(); err == nil {
		a.setExportDir(cfg.Git.ExportDir)
	}
	// Queue single-window cold-launch files in memory without calling Show() or
	// Focus() inside ServiceStartup (on Linux GTK4, calling Show() before the
	// GTK activate callback runs blocks forever in waitForActivation). Extra
	// cold-launch directories and buffered second-instance launches are drained
	// once MainWindowID fires WindowRuntimeReady in runtime.go.
	a.enqueueColdLaunchMainFiles()

	emitIfPresent := func(eventName string, data any) {
		if data == nil {
			a.emit(eventName)
			return
		}
		a.emit(eventName, data)
	}
	emitToWorkspaceIfPresent := func(eventName string, data any) {
		if data == nil {
			a.emitToWorkspaceWindow(eventName)
			return
		}
		a.emitToWorkspaceWindow(eventName, data)
	}

	// Initialize the MCP manager with a workspace-window-targeted emitter so
	// MCP UI tools (e.g. open_sql_tab, open_er_designer) target the active
	// workspace window rather than a detached result grid or ER diagram.
	a.mcpManager = mcp.NewManager(emitToWorkspaceIfPresent)

	// Initialize delegated service backends.
	a.migrationSvc.backend = migration.NewService(emitIfPresent)
	// Let Snowpark resolve the working directory the override-aware way (an
	// "Open Folder in New Window" instance's folder lives only in memory).
	snowpark.SetWorkdirProvider(a.currentWorkdir)
	a.snowparkSvc.backend = snowpark.NewService(ctx, snowpark.Runtime{
		Emit: emitIfPresent,
		OnEvent: func(eventName string, callback func(data any)) {
			a.onEvent(eventName, callback)
		},
		OpenFile: func(title string, filters []snowpark.FileFilter) (string, error) {
			ff := make([]fileFilter, len(filters))
			for i, f := range filters {
				ff[i] = fileFilter{displayName: f.DisplayName, pattern: f.Pattern}
			}
			return a.openFileDialog(openDialogOpts{title: title, filters: ff})
		},
		SaveFile: func(title, defaultFilename string, filters []snowpark.FileFilter) (string, error) {
			ff := make([]fileFilter, len(filters))
			for i, f := range filters {
				ff[i] = fileFilter{displayName: f.DisplayName, pattern: f.Pattern}
			}
			return a.saveFileDialog(saveDialogOpts{title: title, defaultFilename: defaultFilename, filters: ff})
		},
	}, func(tabId, role, wh, db, schema string) {
		if val, ok := a.tabSessions.Load(tabId); ok {
			ts := val.(*tabSession)
			ts.inUse.Add(1)
			defer ts.inUse.Add(-1)
			if role != "" {
				_ = ts.client.UseRole(ctx, role)
			}
			if wh != "" {
				_ = ts.client.UseWarehouse(ctx, wh)
			}
			if db != "" {
				_ = ts.client.UseDatabase(ctx, db)
			}
			if schema != "" {
				_ = ts.client.UseSchema(ctx, schema)
			}
		}
	})
	a.mcpManager.SetNotebookBackend(&notebookBackendAdapter{svc: a.snowparkSvc.backend})

	// Open the function-metadata SQLite cache and seed it from the embedded
	// fallback JSON so autocomplete works immediately, even offline.
	if cfgDir, err := os.UserConfigDir(); err == nil {
		storeDir := filepath.Join(cfgDir, "Thaw")
		if store, err := fnmeta.Open(storeDir); err == nil {
			a.fnStore = store
			a.mcpManager.SetFnStore(store)
			go func() {
				if err := store.LoadFallback(); err != nil {
					logger.L.Warn("fnmeta: load fallback failed", "err", err)
				}
			}()
		} else {
			logger.L.Warn("fnmeta: open store failed", "err", err)
		}
	}

	// Apply session management config (pool limits, idle eviction).
	a.applySessionConfig(a.settingsSvc.GetSessionConfig())

	// Initialize native desktop notifications and optional macOS Dock badge
	// softly so unbundled dev/E2E runs and headless Linux still start cleanly.
	if a.workNotifier != nil {
		notif, unavailableReason := a.initNativeNotifications(ctx, a.workNotifier.HandleNotificationResponse)
		dock := a.initNativeDock(ctx)
		a.workNotifier.configure(a.settingsSvc.GetNotificationConfig(), notif, unavailableReason, dock)
	}

	// Configure the opt-in OS system tray controller. The tray icon itself is
	// materialized on WindowRuntimeReady (or when toggled on in Settings) so it
	// never races Wails startup or GTK4 activation, and costs nothing while off.
	if a.trayCtrl != nil {
		factory, available, unavailableReason := a.initNativeSystemTray()
		a.trayCtrl.configure(a.settingsSvc.GetSystemTrayConfig(), a.trayIcons, factory, available, unavailableReason)
	}

	// Configure the Wails v3 in-app updater (no-op in dev & MAS builds) and
	// kick off the non-blocking background update check.
	installInfo := updater.DetectInstallInfo()
	nativeUpd := a.initNativeUpdater(version.Version, installInfo)
	a.updaterSvc.configure(nativeUpd, installInfo, version.Version)
	a.updaterSvc.startUpdateChecker()
}

// isQueryRunning reports whether any tab has a query submitted by StartQuery still in flight.
func (a *App) isQueryRunning() bool {
	return a.runningQueryCount() > 0
}

// runningQueryCount returns the number of tabs with a query submitted by
// StartQuery still in flight.
func (a *App) runningQueryCount() int {
	count := 0
	a.tabSessions.Range(func(_, val any) bool {
		if isTabSessionRunning(val.(*tabSession)) {
			count++
		}
		return true
	})
	return count
}

// cancelAllRunningQueries cancels every in-flight tab query (both local context
// and server-side SYSTEM$CANCEL_QUERY).
func (a *App) cancelAllRunningQueries() {
	if a.querySvc == nil {
		return
	}
	var tabIDs []string
	a.tabSessions.Range(func(key, val any) bool {
		if isTabSessionRunning(val.(*tabSession)) {
			tabIDs = append(tabIDs, key.(string))
		}
		return true
	})
	for _, tid := range tabIDs {
		a.querySvc.CancelQuery(tid)
	}
}

func (a *App) notifyTrayStateChanged() {
	if a.trayCtrl != nil {
		a.trayCtrl.notifyStateChanged()
	}
}

func (a *App) notifyTrayProfilesChanged() {
	if a.trayCtrl != nil {
		a.trayCtrl.invalidateProfiles()
	}
}

func (a *App) notifyTrayConnectionChanged(connected bool) {
	if a.trayCtrl != nil {
		a.trayCtrl.onConnectionChanged(connected)
	}
}

// getOrInitTabSession returns the existing tab session for tabId, or lazily
// creates a new one (opening a fresh Snowflake connection that inherits the
// current connect params).
func (a *App) getOrInitTabSession(tabId string) (*tabSession, error) {
	if val, ok := a.tabSessions.Load(tabId); ok {
		ts := val.(*tabSession)
		ts.lastUsed.Store(time.Now().UnixNano())
		return ts, nil
	}
	tabSessionInitMu.Lock()
	// Double-check after acquiring the lock.
	if val, ok := a.tabSessions.Load(tabId); ok {
		tabSessionInitMu.Unlock()
		ts := val.(*tabSession)
		ts.lastUsed.Store(time.Now().UnixNano())
		return ts, nil
	}
	params := a.currentConnectParams()
	if params == nil {
		tabSessionInitMu.Unlock()
		return nil, apperrors.ErrNotConnected
	}
	// Single-use MFA credential (MFA / password+TOTP): a dedicated per-tab
	// connection would need its own login, re-sending the spent one-time passcode
	// and failing — burning MFA attempts toward an account lock. Back the tab
	// with the shared single connection instead: tabs lose per-tab isolation but
	// the whole session stays on one login. See issue #804.
	if snowflake.UsesSingleUseMFACredential(*params) {
		shared := a.currentClient()
		if shared == nil {
			tabSessionInitMu.Unlock()
			return nil, apperrors.ErrNotConnected
		}
		ts := &tabSession{client: shared, shared: true}
		ts.lastUsed.Store(time.Now().UnixNano())
		a.tabSessions.Store(tabId, ts)
		tabSessionInitMu.Unlock()
		return ts, nil
	}
	logger.L.Info("creating new tab session", "tabId", tabId)
	a.evictIfNeeded()
	client, err := snowflake.NewClient(a.ctx, *params, snowflake.WithPasscodePrompt(a.connectionSvc.promptMFACode))
	if err != nil {
		tabSessionInitMu.Unlock()
		return nil, err
	}
	a.sessionConfigMu.RLock()
	maxOpen := a.sessionMaxOpen
	maxIdle := a.sessionMaxIdle
	a.sessionConfigMu.RUnlock()
	if maxOpen <= 0 {
		maxOpen = 4
	}
	if maxIdle <= 0 {
		maxIdle = 1
	}
	client.SetPoolLimits(maxOpen, maxIdle)
	// Inherit the query-log hook from the shared client so internal queries
	// on tab sessions are also captured.
	if shared := a.currentClient(); shared != nil {
		client.OnQuery = shared.OnQuery
	}
	ts := &tabSession{client: client}
	ts.lastUsed.Store(time.Now().UnixNano())
	a.tabSessions.Store(tabId, ts)
	tabSessionInitMu.Unlock()
	// Restore evicted session context outside the mutex — these are Snowflake
	// RPCs that can be slow on high-latency connections and must not block
	// other tabs from initializing their sessions concurrently.
	a.restoreSessionContext(tabId, ts)
	return ts, nil
}

// evictIfNeeded closes the least-recently-used idle tab sessions until the
// session count is below the configured maximum. Must be called under
// tabSessionInitMu. Evicted session contexts are cached in evictedContexts
// so they can be restored transparently when the tab is next used.
func (a *App) evictIfNeeded() {
	a.sessionConfigMu.RLock()
	maxSessions := a.sessionMaxSessions
	a.sessionConfigMu.RUnlock()
	if maxSessions <= 0 {
		maxSessions = 8 // fallback before config is loaded
	}

	for {
		var count int
		a.tabSessions.Range(func(_, _ any) bool {
			count++
			return true
		})
		if count < maxSessions {
			return
		}

		// Find the LRU session that has no active query and is not in use.
		var lruTabId string
		var lruTime int64
		a.tabSessions.Range(func(key, val any) bool {
			ts := val.(*tabSession)
			ts.queryMu.Lock()
			hasQuery := ts.queryDone != nil
			ts.queryMu.Unlock()
			if hasQuery || ts.inUse.Load() > 0 {
				return true // skip sessions with active queries or in-use RPCs
			}
			lastUsed := ts.lastUsed.Load()
			if lruTabId == "" || lastUsed < lruTime {
				lruTabId = key.(string)
				lruTime = lastUsed
			}
			return true
		})
		if lruTabId == "" {
			return // all sessions are actively querying or in use; allow over-cap
		}

		// Evict: remove from map, cache context from connector's in-memory state
		// (no RPC — avoids blocking tabSessionInitMu on a Snowflake round-trip),
		// and close the connection asynchronously.
		if val, ok := a.tabSessions.LoadAndDelete(lruTabId); ok {
			ts := val.(*tabSession)
			if ts.shared {
				// Defensive: shared and owned tabs shouldn't coexist (auth mode is
				// fixed per connection, and the shared path returns before
				// evictIfNeeded is ever called). If one is here, it has no own
				// connection to reclaim — drop the cheap entry so the loop makes
				// progress rather than closing the shared client.
				continue
			}
			a.evictedContexts.Store(lruTabId, ts.client.GetCachedSessionContext())
			logger.L.Info("evicting LRU tab session", "tabId", lruTabId)
			go ts.client.Close() //nolint:errcheck
		}
	}
}

// restoreSessionContext applies a previously-evicted session context to a
// freshly-created tab session. This ensures that switching back to an evicted
// tab transparently restores the user's role, warehouse, database, and schema.
// Called outside tabSessionInitMu so it must guard against concurrent eviction.
func (a *App) restoreSessionContext(tabId string, ts *tabSession) {
	val, ok := a.evictedContexts.LoadAndDelete(tabId)
	if !ok {
		return
	}
	ts.inUse.Add(1)
	defer ts.inUse.Add(-1)
	sctx := val.(snowflake.SessionContext)
	if sctx.Role != "" {
		if err := ts.client.UseRole(a.fctx(FeatureSessionSetup), sctx.Role); err != nil {
			logger.L.Debug("restoreSessionContext: failed to restore role", "tabId", tabId, "role", sctx.Role, "err", err)
		}
	}
	if sctx.Warehouse != "" {
		if err := ts.client.UseWarehouse(a.fctx(FeatureSessionSetup), sctx.Warehouse); err != nil {
			logger.L.Debug("restoreSessionContext: failed to restore warehouse", "tabId", tabId, "warehouse", sctx.Warehouse, "err", err)
		}
	}
	if sctx.Database != "" {
		if err := ts.client.UseDatabase(a.fctx(FeatureSessionSetup), sctx.Database); err != nil {
			logger.L.Debug("restoreSessionContext: failed to restore database", "tabId", tabId, "database", sctx.Database, "err", err)
		}
	}
	if sctx.Schema != "" {
		if err := ts.client.UseSchema(a.fctx(FeatureSessionSetup), sctx.Schema); err != nil {
			logger.L.Debug("restoreSessionContext: failed to restore schema", "tabId", tabId, "schema", sctx.Schema, "err", err)
		}
	}
}

// shutdown is called by the Wails runtime just before the application exits.
// It stops the embedded terminal, cancels any in-flight query, closes the
// Snowflake connection, and flushes logs.
func (a *App) shutdown(_ context.Context) {
	if a.launch != nil {
		a.launch.stop()
	}

	if a.workNotifier != nil {
		a.workNotifier.Shutdown()
	}

	if a.trayCtrl != nil {
		a.trayCtrl.Shutdown()
	}

	// Persist geometry for every open window if WindowClosing/ShouldQuit did
	// not already save it.
	if a.windowMgr != nil {
		a.windowMgr.saveAllWindowStatesOnce()
	}

	// Stop idle eviction loop.
	a.sessionConfigMu.Lock()
	if a.sessionIdleStopCh != nil {
		close(a.sessionIdleStopCh)
		a.sessionIdleStopCh = nil
	}
	a.sessionConfigMu.Unlock()

	// Stop all per-window file system watchers.
	if a.windowMgr != nil {
		a.windowMgr.stopAllFileWatchers()
	}

	// Stop all MCP sessions so their HTTP listeners and connections are freed.
	if a.mcpManager != nil {
		a.mcpManager.StopAll()
	}

	// Stop any running terminal processes cleanly before the app exits.
	a.stopAllShells()

	// Stop any running local Streamlit preview so its `streamlit run` subprocess
	// (and the localhost port it binds) isn't orphaned when Thaw quits.
	if a.snowparkSvc != nil {
		a.snowparkSvc.StopStreamlitPreview()
	}

	// Cancel any in-flight queries across all tab sessions so they stop
	// consuming Snowflake credits.  CancelQuery issues SYSTEM$CANCEL_QUERY in
	// a goroutine; give them a moment to fire before the process exits.
	if a.isQueryRunning() {
		var tabIds []string
		a.tabSessions.Range(func(key, _ any) bool {
			tabIds = append(tabIds, key.(string))
			return true
		})
		for _, tid := range tabIds {
			if a.querySvc != nil {
				a.querySvc.CancelQuery(tid)
			}
		}
		time.Sleep(500 * time.Millisecond)
	}

	// Close all tab session clients asynchronously (shared-client tabs don't own
	// their client — the shared connection is closed once, below).
	a.tabSessions.Range(func(_, val any) bool {
		if ts := val.(*tabSession); !ts.shared {
			go ts.client.Close() //nolint:errcheck
		}
		return true
	})

	if client := a.currentClient(); client != nil {
		// Close asynchronously — the gosnowflake driver sends an HTTP DELETE
		// /session to invalidate the token, which takes ~2 s. The app is
		// exiting anyway, so there is no need to wait; the OS will close the
		// TCP connection and Snowflake will expire the session on its own.
		go client.Close() //nolint:errcheck
	}

	if a.fnStore != nil {
		a.fnStore.Close() //nolint:errcheck
	}

	logger.L.Info("application shutting down")
	if a.logCleanup != nil {
		a.logCleanup()
	}
}

// applySessionConfig updates runtime session fields under lock and manages the idle eviction loop.
func (a *App) applySessionConfig(sc config.SessionConfig) {
	a.sessionConfigMu.Lock()
	a.sessionMaxSessions = sc.MaxSessions
	a.sessionMaxOpen = sc.MaxOpenConnsPerSession
	a.sessionMaxIdle = sc.MaxIdleConnsPerSession
	a.sessionInitMode = sc.InitMode
	a.sessionIdleTimeout = time.Duration(sc.IdleTimeoutMinutes) * time.Minute

	// Stop existing idle eviction loop if running.
	if a.sessionIdleStopCh != nil {
		close(a.sessionIdleStopCh)
		a.sessionIdleStopCh = nil
	}

	// Determine whether to start a new eviction loop while still holding the lock.
	var stop chan struct{}
	if sc.IdleTimeoutMinutes > 0 {
		stop = make(chan struct{})
		a.sessionIdleStopCh = stop
	}
	a.sessionConfigMu.Unlock()

	if stop != nil {
		go a.runIdleEvictionLoop(stop)
	}
}

// runIdleEvictionLoop periodically evicts sessions that have been idle longer than the configured timeout.
func (a *App) runIdleEvictionLoop(stop <-chan struct{}) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			a.evictIdleSessions()
		}
	}
}

// evictIdleSessions closes sessions whose lastUsed exceeds the idle timeout.
func (a *App) evictIdleSessions() {
	a.sessionConfigMu.RLock()
	timeout := a.sessionIdleTimeout
	a.sessionConfigMu.RUnlock()
	if timeout <= 0 {
		return
	}

	cutoff := time.Now().Add(-timeout).UnixNano()
	var toEvict []string

	a.tabSessions.Range(func(key, val any) bool {
		ts := val.(*tabSession)
		// Skip sessions with active queries or in-use RPCs.
		ts.queryMu.Lock()
		hasQuery := ts.queryDone != nil
		ts.queryMu.Unlock()
		if hasQuery || ts.inUse.Load() > 0 {
			return true
		}
		if ts.lastUsed.Load() < cutoff {
			toEvict = append(toEvict, key.(string))
		}
		return true
	})

	for _, tabId := range toEvict {
		val, ok := a.tabSessions.Load(tabId)
		if !ok {
			continue
		}
		ts := val.(*tabSession)
		// Re-check: skip if session was reactivated or is now in use.
		if ts.lastUsed.Load() >= cutoff || ts.inUse.Load() > 0 {
			continue
		}
		// Shared-client tabs hold no own connection to reap; leave them.
		if ts.shared {
			continue
		}
		if _, ok := a.tabSessions.LoadAndDelete(tabId); ok {
			// Final guard: if the session was reactivated between our pre-check
			// and LoadAndDelete (e.g. getOrInitTabSession stamped lastUsed),
			// put it back. Safe under normal scheduling — the reactivation guard
			// covers the nanosecond-wide TOCTOU window between Load and
			// LoadAndDelete where getOrInitTabSession could stamp lastUsed.
			recentCutoff := time.Now().Add(-1 * time.Second).UnixNano()
			if ts.lastUsed.Load() >= recentCutoff {
				a.tabSessions.Store(tabId, ts)
				continue
			}
			// Cache session context from connector's in-memory state (no RPC)
			// only after confirming the deletion succeeded.
			a.evictedContexts.Store(tabId, ts.client.GetCachedSessionContext())
			logger.L.Info("evicting idle tab session", "tabId", tabId)
			go ts.client.Close() //nolint:errcheck
		}
	}
}

// AppInfo holds the application metadata shown in the About dialog.
type AppInfo struct {
	CompanyName    string `json:"companyName"`
	ProductName    string `json:"productName"`
	ProductVersion string `json:"productVersion"`
	Copyright      string `json:"copyright"`
	Comments       string `json:"comments"`
}

// GetAppInfo returns static application metadata for display in the About dialog.
func (a *App) GetAppInfo() AppInfo {
	return AppInfo{
		CompanyName:    "Technarion Oy",
		ProductName:    "Thaw",
		ProductVersion: version.Version,
		Copyright:      "Copyright \u00a9 2026 Technarion Oy. Licensed under GPL-3.0-or-later.",
		Comments:       "Snowflake Manager \u2014 Free Software (GNU GPL v3)",
	}
}

// GetThirdPartyNotices returns the Markdown bundle of copyright notices and
// license texts for every third-party package Thaw redistributes. The content
// is embedded at build time from THIRD_PARTY_NOTICES.md and shown in the
// "About Thaw" dialog's Acknowledgements view.
func (a *App) GetThirdPartyNotices() string {
	return a.thirdPartyNotices
}

// alterObject issues `ALTER <objectType> <db>.<schema>.<name> <clause>`, the shared
// body behind the per-object Alter* IPC delegators. objectType carries any trailing
// modifier such as "IF EXISTS" (e.g. "TASK IF EXISTS").
func (a *App) alterObject(objectType, database, schema, name, clause string) error {
	client := a.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	sql := fmt.Sprintf("ALTER %s %s %s", objectType, snowflake.Qualify(database, schema, name), clause)
	_, err := client.Execute(a.fctx(FeatureObjectEditor), sql)
	return err
}

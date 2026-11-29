// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"thaw/internal/config"
	"thaw/internal/filesystem"
	"thaw/internal/logger"
	"thaw/internal/session"
)

// MainWindowID is the canonical identifier for the primary application window.
const MainWindowID = session.MainWindowKey

// WindowMode describes the role of a managed native window.
type WindowMode string

const (
	// WindowModeMain is the primary window created at application launch.
	WindowModeMain WindowMode = "main"
	// WindowModeFolder is a secondary in-process workspace window opened via
	// "Open Folder in New Window…".
	WindowModeFolder WindowMode = "folder"
)

// WindowInfo is the IPC-safe summary of a managed native window.
type WindowInfo struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	Mode              string `json:"mode"`
	Workdir           string `json:"workdir"`
	WorkdirOverridden bool   `json:"workdirOverridden"`
	IsMain            bool   `json:"isMain"`
}

// nativeWindow abstracts the subset of Wails v3 WebviewWindow methods used by
// WindowManager so windows.go stays decoupled from the Wails runtime and
// remains fully unit-testable with mock windows under -race.
type nativeWindow interface {
	SetTitle(title string)
	Size() (int, int)
	Position() (int, int)
	IsMaximised() bool
	IsFocused() bool
	Focus()
	Close()
	dispatchEvent(name string, data any)
}

// windowCreateOpts describes the initial configuration for creating a native
// window via App.createNativeWindow.
type windowCreateOpts struct {
	id          string
	title       string
	url         string
	width       int
	height      int
	x           int
	y           int
	hasPosition bool
	maximized   bool
}

type windowRecord struct {
	id                string
	title             string
	mode              WindowMode
	sessionKey        string
	native            nativeWindow
	workdir           string
	workdirOverridden bool
	fsWatcher         *filesystem.Watcher
	tabs              map[string]struct{}
	stateSaved        bool
	closeConfirmed    bool
}

// WindowManager coordinates all open native windows inside a single Thaw
// process: per-window working directories, per-window file watchers, tab
// session ownership, geometry persistence, and WindowClosing/ShouldQuit close
// guards.
//
// Lock ordering invariant: watcherOpMu (when taken) MUST always be acquired
// BEFORE mu. Native window operations (Size, Position, SetTitle, Focus,
// dispatchEvent), fsWatcher.Close(), session.SaveWindowStateFor(), and
// confirmDialog() MUST NEVER be called while holding mu.
type WindowManager struct {
	app         *App
	watcherOpMu sync.Mutex
	mu          sync.RWMutex
	windows     map[string]*windowRecord
	tabOwner    map[string]string // tabID -> windowID
	lastFocused string
	nextID      atomic.Uint64
	quitting    atomic.Bool
}

func newWindowManager(app *App, mainOverridden bool) *WindowManager {
	wm := &WindowManager{
		app:      app,
		windows:  make(map[string]*windowRecord),
		tabOwner: make(map[string]string),
	}
	wm.windows[MainWindowID] = &windowRecord{
		id:                MainWindowID,
		title:             "Thaw — Snowflake Manager",
		mode:              WindowModeMain,
		sessionKey:        MainWindowID,
		workdirOverridden: mainOverridden,
		tabs:              make(map[string]struct{}),
	}
	wm.lastFocused = MainWindowID
	return wm
}

func normalizeWindowID(windowID string) string {
	if windowID == "" {
		return MainWindowID
	}
	return windowID
}

func folderSessionKey(cleanDir string) string {
	return "folder:" + cleanDir
}

// registerWindow records a managed window. If a record with the same ID already
// exists (e.g. MainWindowID pre-seeded by NewApp), its fields are updated in place.
func (wm *WindowManager) registerWindow(id string, mode WindowMode, sessionKey, title, workdir string, overridden bool) {
	id = normalizeWindowID(id)
	wm.mu.Lock()
	defer wm.mu.Unlock()
	if rec, ok := wm.windows[id]; ok {
		rec.mode = mode
		rec.sessionKey = sessionKey
		if title != "" {
			rec.title = title
		}
		if workdir != "" {
			rec.workdir = workdir
		}
		rec.workdirOverridden = overridden
		if rec.tabs == nil {
			rec.tabs = make(map[string]struct{})
		}
		return
	}
	wm.windows[id] = &windowRecord{
		id:                id,
		title:             title,
		mode:              mode,
		sessionKey:        sessionKey,
		workdir:           workdir,
		workdirOverridden: overridden,
		tabs:              make(map[string]struct{}),
	}
}

func (wm *WindowManager) attachNative(windowID string, w nativeWindow) {
	windowID = normalizeWindowID(windowID)
	wm.mu.Lock()
	defer wm.mu.Unlock()
	if rec, ok := wm.windows[windowID]; ok {
		rec.native = w
	}
}

func (wm *WindowManager) removeRecord(windowID string) {
	windowID = normalizeWindowID(windowID)
	wm.mu.Lock()
	defer wm.mu.Unlock()
	if rec, ok := wm.windows[windowID]; ok {
		for tid := range rec.tabs {
			if wm.tabOwner[tid] == windowID {
				delete(wm.tabOwner, tid)
			}
		}
		delete(wm.windows, windowID)
	}
	if wm.lastFocused == windowID {
		wm.lastFocused = ""
		if _, ok := wm.windows[MainWindowID]; ok {
			wm.lastFocused = MainWindowID
		} else {
			for id := range wm.windows {
				wm.lastFocused = id
				break
			}
		}
	}
}

func (wm *WindowManager) setFocused(windowID string) {
	windowID = normalizeWindowID(windowID)
	wm.mu.Lock()
	defer wm.mu.Unlock()
	if _, ok := wm.windows[windowID]; ok {
		wm.lastFocused = windowID
	}
}

// activeWindowID returns the currently focused window's ID, falling back to
// lastFocused, then MainWindowID, then the first live window.
func (wm *WindowManager) activeWindowID() string {
	// Query Wails outside wm.mu to avoid lock inversion with the OS main thread.
	if wm.app != nil {
		if focused := wm.app.focusedNativeWindowID(); focused != "" {
			wm.mu.RLock()
			_, exists := wm.windows[focused]
			wm.mu.RUnlock()
			if exists {
				return focused
			}
		}
	}

	wm.mu.RLock()
	defer wm.mu.RUnlock()
	if wm.lastFocused != "" {
		if _, ok := wm.windows[wm.lastFocused]; ok {
			return wm.lastFocused
		}
	}
	if _, ok := wm.windows[MainWindowID]; ok {
		return MainWindowID
	}
	if len(wm.windows) == 0 {
		return MainWindowID
	}
	ids := make([]string, 0, len(wm.windows))
	for id := range wm.windows {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids[0]
}

func (wm *WindowManager) nativeFor(windowID string) nativeWindow {
	windowID = normalizeWindowID(windowID)
	wm.mu.RLock()
	defer wm.mu.RUnlock()
	if rec, ok := wm.windows[windowID]; ok {
		return rec.native
	}
	return nil
}

func (wm *WindowManager) setWorkdir(windowID, dir string) {
	windowID = normalizeWindowID(windowID)
	wm.mu.Lock()
	if rec, ok := wm.windows[windowID]; ok {
		rec.workdir = dir
	}
	wm.mu.Unlock()
}

func (wm *WindowManager) setWorkdirOverridden(windowID string, overridden bool) {
	windowID = normalizeWindowID(windowID)
	wm.mu.Lock()
	if rec, ok := wm.windows[windowID]; ok {
		rec.workdirOverridden = overridden
	}
	wm.mu.Unlock()
}

func (wm *WindowManager) workdirFor(windowID string) (dir string, overridden bool, ok bool) {
	windowID = normalizeWindowID(windowID)
	wm.mu.RLock()
	defer wm.mu.RUnlock()
	rec, exists := wm.windows[windowID]
	if !exists {
		return "", false, false
	}
	return rec.workdir, rec.workdirOverridden, true
}

// workdirsInPriorityOrder returns non-empty working directories of all live
// windows with the currently focused window first.
func (wm *WindowManager) workdirsInPriorityOrder() []string {
	activeID := wm.activeWindowID()

	wm.mu.RLock()
	defer wm.mu.RUnlock()

	var dirs []string
	seen := make(map[string]bool, len(wm.windows))
	add := func(d string) {
		if d == "" || seen[d] {
			return
		}
		seen[d] = true
		dirs = append(dirs, d)
	}

	if rec, ok := wm.windows[activeID]; ok {
		add(rec.workdir)
	}
	if rec, ok := wm.windows[MainWindowID]; ok {
		add(rec.workdir)
	}
	ids := make([]string, 0, len(wm.windows))
	for id := range wm.windows {
		if id != activeID && id != MainWindowID {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		add(wm.windows[id].workdir)
	}
	return dirs
}

func (wm *WindowManager) setTitle(windowID, title string) {
	windowID = normalizeWindowID(windowID)
	wm.mu.Lock()
	var native nativeWindow
	if rec, ok := wm.windows[windowID]; ok {
		rec.title = title
		native = rec.native
	}
	wm.mu.Unlock()
	if native != nil {
		native.SetTitle(title)
	}
}

func (wm *WindowManager) windowInfo(windowID string) WindowInfo {
	windowID = normalizeWindowID(windowID)
	wm.mu.RLock()
	defer wm.mu.RUnlock()
	rec, ok := wm.windows[windowID]
	if !ok {
		return WindowInfo{ID: windowID, IsMain: windowID == MainWindowID}
	}
	return WindowInfo{
		ID:                rec.id,
		Title:             rec.title,
		Mode:              string(rec.mode),
		Workdir:           rec.workdir,
		WorkdirOverridden: rec.workdirOverridden,
		IsMain:            rec.id == MainWindowID,
	}
}

func (wm *WindowManager) listWindows() []WindowInfo {
	wm.mu.RLock()
	defer wm.mu.RUnlock()
	ids := make([]string, 0, len(wm.windows))
	for id := range wm.windows {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		if a == MainWindowID && b != MainWindowID {
			return -1
		}
		if b == MainWindowID && a != MainWindowID {
			return 1
		}
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
		return 0
	})
	out := make([]WindowInfo, 0, len(ids))
	for _, id := range ids {
		rec := wm.windows[id]
		out = append(out, WindowInfo{
			ID:                rec.id,
			Title:             rec.title,
			Mode:              string(rec.mode),
			Workdir:           rec.workdir,
			WorkdirOverridden: rec.workdirOverridden,
			IsMain:            rec.id == MainWindowID,
		})
	}
	return out
}

func (wm *WindowManager) windowCount() int {
	wm.mu.RLock()
	defer wm.mu.RUnlock()
	return len(wm.windows)
}

// syncTabs replaces the tab set owned by windowID with tabIDs.
func (wm *WindowManager) syncTabs(windowID string, tabIDs []string) {
	windowID = normalizeWindowID(windowID)
	wm.mu.Lock()
	defer wm.mu.Unlock()
	rec, ok := wm.windows[windowID]
	if !ok {
		return
	}
	next := make(map[string]struct{}, len(tabIDs))
	for _, tid := range tabIDs {
		if tid == "" {
			continue
		}
		next[tid] = struct{}{}
	}
	for oldTid := range rec.tabs {
		if _, keep := next[oldTid]; !keep && wm.tabOwner[oldTid] == windowID {
			delete(wm.tabOwner, oldTid)
		}
	}
	for tid := range next {
		if prevOwner, existed := wm.tabOwner[tid]; existed && prevOwner != windowID {
			if prevRec, ok := wm.windows[prevOwner]; ok {
				delete(prevRec.tabs, tid)
			}
		}
		wm.tabOwner[tid] = windowID
	}
	rec.tabs = next
}

// bindTabIfUnowned records tabID under windowID if no window currently owns it.
func (wm *WindowManager) bindTabIfUnowned(windowID, tabID string) {
	if tabID == "" {
		return
	}
	windowID = normalizeWindowID(windowID)
	wm.mu.Lock()
	defer wm.mu.Unlock()
	if _, owned := wm.tabOwner[tabID]; owned {
		return
	}
	rec, ok := wm.windows[windowID]
	if !ok {
		return
	}
	rec.tabs[tabID] = struct{}{}
	wm.tabOwner[tabID] = windowID
}

// removeTab disassociates tabID from whichever window owned it.
func (wm *WindowManager) removeTab(tabID string) {
	if tabID == "" {
		return
	}
	wm.mu.Lock()
	defer wm.mu.Unlock()
	if owner, ok := wm.tabOwner[tabID]; ok {
		delete(wm.tabOwner, tabID)
		if rec, exists := wm.windows[owner]; exists {
			delete(rec.tabs, tabID)
		}
	}
}

// ownerOfTab returns the windowID owning tabID, or "" if unknown.
func (wm *WindowManager) ownerOfTab(tabID string) string {
	wm.mu.RLock()
	defer wm.mu.RUnlock()
	return wm.tabOwner[tabID]
}

// startFileWatcher starts (or restarts) a directory watcher owned by windowID.
// Change events are emitted exclusively to windowID. Safe against concurrent
// window teardown: if windowID closes while NewWatcher is running, the new
// watcher is immediately closed and never leaked.
func (wm *WindowManager) startFileWatcher(windowID, dir string) error {
	windowID = normalizeWindowID(windowID)

	wm.watcherOpMu.Lock()
	defer wm.watcherOpMu.Unlock()

	wm.mu.RLock()
	_, alive := wm.windows[windowID]
	wm.mu.RUnlock()
	if !alive {
		return nil
	}

	fw := config.DefaultFileWatchConfig()
	if cfg, err := config.Load(); err == nil {
		fw = config.FileWatchConfigWithDefaults(cfg.FileWatch)
	}

	// Opt-in FD soft-limit raise, before installing the watch so the higher
	// ceiling is in effect for it (and any FD-hungry work that follows).
	if fw.RaiseFDLimit {
		if soft, hard, err := filesystem.RaiseFDLimit(); err != nil {
			logger.L.Warn("file watcher: failed to raise FD soft limit", "err", err)
		} else {
			logger.L.Info("file watcher: raised FD soft limit", "soft", soft, "hard", hard)
		}
	}

	w, err := filesystem.NewWatcher(dir, filesystem.WatchOptions{
		ExcludeGlobs:   fw.ExcludeGlobs,
		MaxWatchedDirs: fw.MaxWatchedDirs,
	}, func(evt filesystem.FSChangeEvent) {
		wm.app.emitToWindow(windowID, "fs:changed", evt)
	})
	if err != nil {
		// Non-fatal: log and continue so the folder still opens.
		logger.L.Warn("file watcher: could not start; external-change auto-refresh disabled", "windowId", windowID, "dir", dir, "err", err)
		return nil
	}

	wm.mu.Lock()
	rec, stillAlive := wm.windows[windowID]
	if !stillAlive {
		wm.mu.Unlock()
		w.Close()
		return nil
	}
	old := rec.fsWatcher
	rec.fsWatcher = w
	wm.mu.Unlock()

	if old != nil {
		old.Close()
	}
	return nil
}

// stopFileWatcher stops the file watcher owned by windowID, if any.
func (wm *WindowManager) stopFileWatcher(windowID string) {
	windowID = normalizeWindowID(windowID)

	wm.mu.Lock()
	var old *filesystem.Watcher
	if rec, ok := wm.windows[windowID]; ok {
		old = rec.fsWatcher
		rec.fsWatcher = nil
	}
	wm.mu.Unlock()

	if old != nil {
		old.Close()
	}
}

// stopAllFileWatchers stops every window's file watcher (called on shutdown).
func (wm *WindowManager) stopAllFileWatchers() {
	wm.mu.Lock()
	var watchers []*filesystem.Watcher
	for _, rec := range wm.windows {
		if rec.fsWatcher != nil {
			watchers = append(watchers, rec.fsWatcher)
			rec.fsWatcher = nil
		}
	}
	wm.mu.Unlock()

	for _, w := range watchers {
		w.Close()
	}
}

// saveWindowStateOnce captures and persists windowID's geometry at most once
// while its native window is still alive.
func (wm *WindowManager) saveWindowStateOnce(windowID string) {
	windowID = normalizeWindowID(windowID)

	wm.mu.Lock()
	rec, ok := wm.windows[windowID]
	if !ok || rec.native == nil || rec.stateSaved {
		wm.mu.Unlock()
		return
	}
	rec.stateSaved = true
	native := rec.native
	sessionKey := rec.sessionKey
	wm.mu.Unlock()

	w, h := native.Size()
	x, y := native.Position()
	m := native.IsMaximised()
	if w >= 100 && h >= 100 {
		_ = session.SaveWindowStateFor(sessionKey, session.WindowState{
			X:         x,
			Y:         y,
			Width:     w,
			Height:    h,
			Maximized: m,
		})
	}
}

// saveAllWindowStatesOnce persists geometry for every live window that has not
// already been saved.
func (wm *WindowManager) saveAllWindowStatesOnce() {
	wm.mu.RLock()
	ids := make([]string, 0, len(wm.windows))
	for id := range wm.windows {
		ids = append(ids, id)
	}
	wm.mu.RUnlock()

	for _, id := range ids {
		wm.saveWindowStateOnce(id)
	}
}

func isTabSessionRunning(ts *tabSession) bool {
	ts.queryMu.Lock()
	running := ts.queryID != "" || ts.queryDone != nil
	ts.queryMu.Unlock()
	return running
}

// isQueryRunningForWindow reports whether any tab owned by windowID currently
// has a query in flight.
func (wm *WindowManager) isQueryRunningForWindow(windowID string) bool {
	windowID = normalizeWindowID(windowID)
	wm.mu.RLock()
	rec, ok := wm.windows[windowID]
	var tabIDs []string
	if ok {
		tabIDs = make([]string, 0, len(rec.tabs))
		for tid := range rec.tabs {
			tabIDs = append(tabIDs, tid)
		}
	}
	// If this is the sole remaining window, also cover any unowned tab sessions
	// (e.g. a query started before SyncWindowTabs landed).
	soleWindow := len(wm.windows) <= 1
	wm.mu.RUnlock()

	for _, tid := range tabIDs {
		if val, ok := wm.app.tabSessions.Load(tid); ok {
			if isTabSessionRunning(val.(*tabSession)) {
				return true
			}
		}
	}
	if soleWindow {
		found := false
		wm.app.tabSessions.Range(func(key, val any) bool {
			tid := key.(string)
			if wm.ownerOfTab(tid) == "" && isTabSessionRunning(val.(*tabSession)) {
				found = true
				return false
			}
			return true
		})
		return found
	}
	return false
}

// hasUnconfirmedRunningQuery reports whether any window that has not already
// confirmed closing (or any unowned tab session) has a query in flight.
func (wm *WindowManager) hasUnconfirmedRunningQuery() bool {
	wm.mu.RLock()
	unconfirmed := make(map[string]bool, len(wm.windows))
	for id, rec := range wm.windows {
		if !rec.closeConfirmed {
			unconfirmed[id] = true
		}
	}
	wm.mu.RUnlock()

	found := false
	wm.app.tabSessions.Range(func(key, val any) bool {
		if !isTabSessionRunning(val.(*tabSession)) {
			return true
		}
		tid := key.(string)
		owner := wm.ownerOfTab(tid)
		if owner == "" || unconfirmed[owner] {
			found = true
			return false
		}
		return true
	})
	return found
}

// handleWindowClosing runs inside each window's WindowClosing hook. It prompts
// only if THIS window owns a running query (unless app-level ShouldQuit already
// confirmed), persists this window's geometry, and tears down its per-window
// resources (file watcher, terminal PTY, owned tab sessions). Returns true if
// closing should proceed, or false to cancel the close.
func (wm *WindowManager) handleWindowClosing(windowID string) bool {
	windowID = normalizeWindowID(windowID)

	if !wm.quitting.Load() {
		wm.mu.RLock()
		rec := wm.windows[windowID]
		alreadyConfirmed := rec == nil || rec.closeConfirmed
		multi := len(wm.windows) > 1
		wm.mu.RUnlock()

		if !alreadyConfirmed && wm.isQueryRunningForWindow(windowID) {
			msg := "A query is currently running. Close anyway?"
			if multi {
				msg = "A query is currently running in this window. Close anyway?"
			}
			result, err := wm.app.confirmDialog(confirmDialogOpts{
				title:         "Query running",
				message:       msg,
				buttons:       []string{"Close anyway", "Cancel"},
				defaultButton: "Cancel",
				cancelButton:  "Cancel",
			})
			if err != nil || result != "Close anyway" {
				return false
			}
		}

		wm.mu.Lock()
		if rec, ok := wm.windows[windowID]; ok {
			rec.closeConfirmed = true
		}
		wm.mu.Unlock()
	}

	wm.saveWindowStateOnce(windowID)
	wm.cleanupWindow(windowID)
	return true
}

// handleShouldQuit runs inside Wails's app-level ShouldQuit hook (e.g. Cmd+Q or
// closing the last window). It avoids double-prompting windows that already
// confirmed in WindowClosing, persists all live windows' geometry, and marks
// quitting so subsequent WindowClosing hooks skip prompts.
func (wm *WindowManager) handleShouldQuit() bool {
	if wm.quitting.Load() {
		return true
	}
	if wm.hasUnconfirmedRunningQuery() {
		result, err := wm.app.confirmDialog(confirmDialogOpts{
			title:         "Query running",
			message:       "A query is currently running. Close anyway?",
			buttons:       []string{"Close anyway", "Cancel"},
			defaultButton: "Cancel",
			cancelButton:  "Cancel",
		})
		if err != nil || result != "Close anyway" {
			return false
		}
	}
	wm.quitting.Store(true)
	wm.saveAllWindowStatesOnce()
	return true
}

// cleanupWindow releases all per-window resources for windowID without
// affecting any other open window.
func (wm *WindowManager) cleanupWindow(windowID string) {
	windowID = normalizeWindowID(windowID)

	wm.mu.Lock()
	rec, ok := wm.windows[windowID]
	if !ok {
		wm.mu.Unlock()
		return
	}
	watcher := rec.fsWatcher
	rec.fsWatcher = nil

	tabIDs := make([]string, 0, len(rec.tabs))
	for tid := range rec.tabs {
		tabIDs = append(tabIDs, tid)
		if wm.tabOwner[tid] == windowID {
			delete(wm.tabOwner, tid)
		}
	}
	rec.tabs = nil
	delete(wm.windows, windowID)
	remaining := len(wm.windows)
	if wm.lastFocused == windowID {
		wm.lastFocused = ""
		if _, hasMain := wm.windows[MainWindowID]; hasMain {
			wm.lastFocused = MainWindowID
		} else {
			for id := range wm.windows {
				wm.lastFocused = id
				break
			}
		}
	}
	wm.mu.Unlock()

	// All blocking / native / IPC teardown happens strictly outside wm.mu.
	if watcher != nil {
		watcher.Close()
	}
	if wm.app != nil {
		_ = wm.app.StopShellForWindow(windowID)
		for _, tid := range tabIDs {
			if wm.app.querySvc != nil {
				wm.app.querySvc.CancelQuery(tid)
			}
			if wm.app.connectionSvc != nil {
				wm.app.connectionSvc.CloseTabSession(tid)
			}
		}
		// Notify surviving windows so they can clear partitioned localStorage
		// keys belonging to a closed secondary window.
		if windowID != MainWindowID && remaining > 0 {
			wm.app.emit("window:closed", windowID)
		}
	}
}

// openFolderInNewWindow creates and registers a new in-process native window
// rooted at dir (replacing the legacy --workdir subprocess spawn).
func (wm *WindowManager) openFolderInNewWindow(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("no directory given")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("folder is not available: %s", dir)
	}
	cleanDir := filepath.Clean(dir)
	winID := fmt.Sprintf("win-%d", wm.nextID.Add(1))
	sessionKey := folderSessionKey(cleanDir)
	title := "Thaw — " + filepath.Base(cleanDir)

	opts := windowCreateOpts{
		id:     winID,
		title:  title,
		url:    "/?windowId=" + winID,
		width:  1400,
		height: 900,
	}
	if saved, ok := session.LoadWindowStateFor(sessionKey); ok {
		opts.width = saved.Width
		opts.height = saved.Height
		opts.x = saved.X
		opts.y = saved.Y
		opts.hasPosition = !saved.Maximized
		opts.maximized = saved.Maximized
	} else if activeNative := wm.nativeFor(wm.activeWindowID()); activeNative != nil {
		// Cascade gently from the active window when no saved geometry exists yet.
		ax, ay := activeNative.Position()
		if ax > 0 || ay > 0 {
			opts.x = ax + 28
			opts.y = ay + 28
			opts.hasPosition = true
		}
	}

	// Pre-register BEFORE creating the native window so early frontend IPC calls
	// (GetGitConfigForWindow, StartFileWatcherForWindow) immediately observe this
	// window's workdir and override flag with no startup race.
	wm.registerWindow(winID, WindowModeFolder, sessionKey, title, cleanDir, true)

	native, err := wm.app.createNativeWindow(opts)
	if err != nil {
		wm.removeRecord(winID)
		return "", err
	}
	wm.attachNative(winID, native)
	wm.setFocused(winID)
	logger.L.Info("opened folder in new window", "windowId", winID, "dir", cleanDir)
	return winID, nil
}

// ── Wails-bound desktop-shell IPC methods on App ──────────────────────────────

// GetWindowInfo returns metadata (ID, mode, title, working directory) for the
// given window ID.
func (a *App) GetWindowInfo(windowID string) WindowInfo {
	if a.windowMgr == nil {
		return WindowInfo{ID: normalizeWindowID(windowID), IsMain: normalizeWindowID(windowID) == MainWindowID}
	}
	return a.windowMgr.windowInfo(windowID)
}

// ListWindows returns metadata for every open native window (main window first).
func (a *App) ListWindows() []WindowInfo {
	if a.windowMgr == nil {
		return []WindowInfo{}
	}
	return a.windowMgr.listWindows()
}

// SyncWindowTabs informs the backend which editor/notebook tab IDs belong to
// windowID so per-window close guards, query progress events, and tab-session
// teardown operate exclusively on that window's tabs.
func (a *App) SyncWindowTabs(windowID string, tabIDs []string) {
	if a.windowMgr == nil {
		return
	}
	a.windowMgr.syncTabs(windowID, tabIDs)
}

// OpenFolderInNewWindow opens dir in a new in-process native Thaw window that
// shares the Snowflake connection and caches while isolating its workspace
// folder, file watcher, and editor tabs. Returns the new window's ID.
func (a *App) OpenFolderInNewWindow(dir string) (string, error) {
	if a.windowMgr == nil {
		return "", errRuntimeNotInitialized
	}
	return a.windowMgr.openFolderInNewWindow(dir)
}

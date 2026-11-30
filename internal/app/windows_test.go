// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"thaw/internal/config"
	"thaw/internal/filesystem"
	"thaw/internal/session"
	"thaw/internal/snowflake"
)

type dispatchedEvent struct {
	name string
	data any
}

type fakeNativeWindow struct {
	mu        sync.Mutex
	opts      windowCreateOpts
	title     string
	x, y      int
	w, h      int
	maximized  bool
	focused    bool
	focusCalls int
	closed     bool
	events     []dispatchedEvent
}

func newFakeWindow(opts windowCreateOpts) *fakeNativeWindow {
	return &fakeNativeWindow{
		opts:      opts,
		title:     opts.title,
		x:         opts.x,
		y:         opts.y,
		w:         opts.width,
		h:         opts.height,
		maximized: opts.maximized,
	}
}

func (f *fakeNativeWindow) SetTitle(title string) {
	f.mu.Lock()
	f.title = title
	f.mu.Unlock()
}

func (f *fakeNativeWindow) Size() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.w, f.h
}

func (f *fakeNativeWindow) Position() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.x, f.y
}

func (f *fakeNativeWindow) IsMaximised() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.maximized
}

func (f *fakeNativeWindow) IsFocused() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.focused
}

func (f *fakeNativeWindow) Focus() {
	f.mu.Lock()
	f.focused = true
	f.focusCalls++
	f.mu.Unlock()
}

func (f *fakeNativeWindow) focusCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.focusCalls
}

func (f *fakeNativeWindow) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

func (f *fakeNativeWindow) dispatchEvent(name string, data any) {
	f.mu.Lock()
	f.events = append(f.events, dispatchedEvent{name: name, data: data})
	f.mu.Unlock()
}

func (f *fakeNativeWindow) snapshotEvents() []dispatchedEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]dispatchedEvent, len(f.events))
	copy(out, f.events)
	return out
}

func (f *fakeNativeWindow) currentTitle() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.title
}

func newTestMultiWindowApp(t *testing.T) (*App, *fakeNativeWindow, map[string]*fakeNativeWindow, *sync.Mutex) {
	t.Helper()
	isolateConfig(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())

	a := NewApp("", "")
	a.ctx = context.Background()

	var createdMu sync.Mutex
	created := make(map[string]*fakeNativeWindow)

	mainWin := newFakeWindow(windowCreateOpts{
		id: MainWindowID, title: "Thaw — Snowflake Manager",
		width: 1400, height: 900, x: 100, y: 80, hasPosition: true,
	})
	a.windowMgr.attachNative(MainWindowID, mainWin)
	created[MainWindowID] = mainWin

	a.windowFactory = func(opts windowCreateOpts) (nativeWindow, error) {
		fw := newFakeWindow(opts)
		createdMu.Lock()
		created[opts.id] = fw
		createdMu.Unlock()
		return fw, nil
	}
	return a, mainWin, created, &createdMu
}

func TestOpenFolderInNewWindowAndGitIsolation(t *testing.T) {
	a, _, created, createdMu := newTestMultiWindowApp(t)

	mainDir := t.TempDir()
	folderDir := t.TempDir()
	if err := config.Update(func(cfg *config.AppConfig) error {
		cfg.Git.ExportDir = mainDir
		cfg.Git.RemoteURL = "https://github.com/org/main-repo.git"
		cfg.Git.Branch = "main"
		cfg.Git.AuthorName = "Alice"
		return nil
	}); err != nil {
		t.Fatalf("config.Update: %v", err)
	}
	a.setExportDir(mainDir)

	// Invalid directories must fail up front without registering a window.
	if _, err := a.OpenFolderInNewWindow(""); err == nil {
		t.Error("expected error for empty dir")
	}
	if _, err := a.OpenFolderInNewWindow(filepath.Join(folderDir, "does-not-exist")); err == nil {
		t.Error("expected error for missing dir")
	}
	if len(a.ListWindows()) != 1 {
		t.Fatalf("expected 1 window after failed opens, got %d", len(a.ListWindows()))
	}

	winID, err := a.OpenFolderInNewWindow(folderDir)
	if err != nil {
		t.Fatalf("OpenFolderInNewWindow: %v", err)
	}
	if winID == "" || winID == MainWindowID {
		t.Fatalf("unexpected secondary window ID %q", winID)
	}

	// Verify window metadata, URL (with folder-keyed storageKey), and cascade offset from main (100, 80) -> (128, 108).
	wins := a.ListWindows()
	if len(wins) != 2 {
		t.Fatalf("ListWindows() count = %d, want 2", len(wins))
	}
	info := wins[1]
	if info.ID != winID || info.IsMain || info.Mode != string(WindowModeFolder) || !info.WorkdirOverridden {
		t.Errorf("unexpected WindowInfo: %+v", info)
	}
	if info.Workdir != filepath.Clean(folderDir) {
		t.Errorf("info.Workdir = %q, want %q", info.Workdir, filepath.Clean(folderDir))
	}

	createdMu.Lock()
	fw := created[winID]
	createdMu.Unlock()
	wantURL := buildFolderWindowURL(winID, folderSessionKey(filepath.Clean(folderDir)))
	if fw.opts.url != wantURL {
		t.Errorf("secondary window URL = %q, want %q", fw.opts.url, wantURL)
	}
	if !fw.opts.hasPosition || fw.opts.x != 128 || fw.opts.y != 108 {
		t.Errorf("expected cascaded position (128, 108), got hasPos=%v (%d, %d)", fw.opts.hasPosition, fw.opts.x, fw.opts.y)
	}

	// Opening the same folder again focuses the existing window rather than duplicating it.
	a.windowMgr.setFocused(MainWindowID)
	fw.mu.Lock()
	fw.focused = false
	fw.mu.Unlock()
	sameID, err := a.OpenFolderInNewWindow(folderDir)
	if err != nil {
		t.Fatalf("re-opening same folder: %v", err)
	}
	if sameID != winID {
		t.Errorf("re-opening same folder returned %q, want existing %q", sameID, winID)
	}
	if !fw.IsFocused() {
		t.Error("expected existing window to be focused when re-opening same folder")
	}
	if got := len(a.ListWindows()); got != 2 {
		t.Errorf("ListWindows() count after duplicate open = %d, want 2", got)
	}

	// resolveWindowWorkdir (used by MCPService.StartMCPSession) returns each
	// window's own workspace root rather than always returning main's.
	if got := a.resolveWindowWorkdir(winID); got != filepath.Clean(folderDir) {
		t.Errorf("resolveWindowWorkdir(sec) = %q, want %q", got, filepath.Clean(folderDir))
	}
	if got := a.resolveWindowWorkdir(MainWindowID); got != mainDir {
		t.Errorf("resolveWindowWorkdir(main) = %q, want %q", got, mainDir)
	}

	// Per-window GitConfig isolation: secondary sees its own folder with blanked
	// RemoteURL/Branch while main keeps the global repo settings.
	secCfg, err := a.gitSvc.GetGitConfigForWindow(winID)
	if err != nil {
		t.Fatalf("GetGitConfigForWindow(sec): %v", err)
	}
	if secCfg.ExportDir != filepath.Clean(folderDir) || secCfg.RemoteURL != "" || secCfg.Branch != "" || secCfg.AuthorName != "Alice" {
		t.Errorf("secondary GitConfig = %+v", secCfg)
	}

	mainCfg, err := a.gitSvc.GetGitConfigForWindow(MainWindowID)
	if err != nil {
		t.Fatalf("GetGitConfigForWindow(main): %v", err)
	}
	if mainCfg.ExportDir != mainDir || mainCfg.RemoteURL != "https://github.com/org/main-repo.git" || mainCfg.Branch != "main" {
		t.Errorf("main GitConfig = %+v", mainCfg)
	}

	// Changing folder in secondary window must NOT overwrite global config.json or main's folder.
	folderDir2 := t.TempDir()
	if err := a.gitSvc.SaveGitConfigForWindow(winID, config.GitConfig{
		ExportDir: folderDir2,
		RemoteURL: "https://github.com/org/should-not-persist.git",
		Branch:    "feature",
	}); err != nil {
		t.Fatalf("SaveGitConfigForWindow(sec): %v", err)
	}
	if got := fw.currentTitle(); got != "Thaw — "+filepath.Base(folderDir2) {
		t.Errorf("secondary window title after folder change = %q, want Thaw — %s", got, filepath.Base(folderDir2))
	}
	diskCfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if diskCfg.Git.ExportDir != mainDir || diskCfg.Git.RemoteURL != "https://github.com/org/main-repo.git" {
		t.Errorf("secondary save mutated global config: %+v", diskCfg.Git)
	}

	// FilesystemService containment must allow files inside EITHER open workspace
	// and reject paths outside all open workspaces.
	mainFile := filepath.Join(mainDir, "a.sql")
	secFile := filepath.Join(folderDir2, "b.sql")
	outsideFile := filepath.Join(t.TempDir(), "escape.sql")
	if err := a.filesystemSvc.CreateFile(mainFile); err != nil {
		t.Errorf("CreateFile in main workspace failed: %v", err)
	}
	if err := a.filesystemSvc.CreateFile(secFile); err != nil {
		t.Errorf("CreateFile in secondary workspace failed: %v", err)
	}
	if err := a.filesystemSvc.CreateFile(outsideFile); err == nil {
		t.Error("CreateFile outside all open workspaces succeeded, want error")
	}

	// Re-opening folderDir after winID switched its workdir to folderDir2 must
	// still focus winID (which owns sessionKey "folder:"+folderDir) rather than
	// spawning a second live window sharing the same storageKey and tab IDs.
	a.windowMgr.setFocused(MainWindowID)
	fw.mu.Lock()
	fw.focused = false
	fw.mu.Unlock()
	reopenOrigID, err := a.OpenFolderInNewWindow(folderDir)
	if err != nil {
		t.Fatalf("OpenFolderInNewWindow(original folderDir after re-root): %v", err)
	}
	if reopenOrigID != winID {
		t.Errorf("OpenFolderInNewWindow(original folderDir after re-root) = %q, want existing %q", reopenOrigID, winID)
	}
	if !fw.IsFocused() {
		t.Error("expected winID to be focused when re-opening its original sessionKey folder")
	}
	if got := len(a.ListWindows()); got != 2 {
		t.Errorf("ListWindows() count after re-opening original folder = %d, want 2", got)
	}

	// Re-opening folderDir2 (winID's current workdir) must also focus winID.
	reopenNewID, err := a.OpenFolderInNewWindow(folderDir2)
	if err != nil {
		t.Fatalf("OpenFolderInNewWindow(re-rooted folderDir2): %v", err)
	}
	if reopenNewID != winID {
		t.Errorf("OpenFolderInNewWindow(re-rooted folderDir2) = %q, want existing %q", reopenNewID, winID)
	}
	if got := len(a.ListWindows()); got != 2 {
		t.Errorf("ListWindows() count after re-opening current workdir = %d, want 2", got)
	}

	// Opening a genuinely distinct third folder creates a third window.
	folderDir3 := t.TempDir()
	winID3, err := a.OpenFolderInNewWindow(folderDir3)
	if err != nil {
		t.Fatalf("OpenFolderInNewWindow(distinct): %v", err)
	}
	if winID3 == winID || winID3 == MainWindowID {
		t.Errorf("expected new window ID for distinct folder, got %q", winID3)
	}
	if got := len(a.ListWindows()); got != 3 {
		t.Errorf("ListWindows() count = %d, want 3", got)
	}
}

func TestWindowTargetedEvents(t *testing.T) {
	a, mainWin, created, createdMu := newTestMultiWindowApp(t)

	dir := t.TempDir()
	winID, err := a.OpenFolderInNewWindow(dir)
	if err != nil {
		t.Fatalf("OpenFolderInNewWindow: %v", err)
	}
	createdMu.Lock()
	secWin := created[winID]
	createdMu.Unlock()

	// emitToWindow must deliver ONLY to the target window.
	a.emitToWindow(winID, "fs:changed", filesystem.FSChangeEvent{Dir: dir})
	if len(mainWin.snapshotEvents()) != 0 {
		t.Errorf("main window received secondary window's event: %+v", mainWin.snapshotEvents())
	}
	if evs := secWin.snapshotEvents(); len(evs) != 1 || evs[0].name != "fs:changed" {
		t.Errorf("secondary window events = %+v, want 1 fs:changed", evs)
	}

	// emitToActiveWindow delivers to the currently focused window (winID).
	a.emitToActiveWindow("menu:new-tab")
	if len(mainWin.snapshotEvents()) != 0 {
		t.Errorf("unfocused main window received active-window event: %+v", mainWin.snapshotEvents())
	}
	if evs := secWin.snapshotEvents(); len(evs) != 2 || evs[1].name != "menu:new-tab" {
		t.Errorf("secondary window events = %+v, want menu:new-tab", evs)
	}

	// Switch focus back to main and verify active routing follows.
	a.windowMgr.setFocused(MainWindowID)
	a.emitToActiveWindow("menu:save")
	if evs := mainWin.snapshotEvents(); len(evs) != 1 || evs[0].name != "menu:save" {
		t.Errorf("main window events = %+v, want menu:save", evs)
	}

	// Emitting to a non-existent / closed window is a safe no-op.
	a.emitToWindow("win-closed", "fs:changed", filesystem.FSChangeEvent{Dir: dir})
	if len(mainWin.snapshotEvents()) != 1 || len(secWin.snapshotEvents()) != 2 {
		t.Error("emitToWindow(closed) leaked to live windows")
	}
}

func TestPerWindowFileWatcherIsolationAndTeardown(t *testing.T) {
	a, mainWin, created, createdMu := newTestMultiWindowApp(t)

	dirMain := t.TempDir()
	dirSec := t.TempDir()
	winID, err := a.OpenFolderInNewWindow(dirSec)
	if err != nil {
		t.Fatalf("OpenFolderInNewWindow: %v", err)
	}
	createdMu.Lock()
	secWin := created[winID]
	createdMu.Unlock()

	if err := a.filesystemSvc.StartFileWatcherForWindow(MainWindowID, dirMain); err != nil {
		t.Fatalf("StartFileWatcherForWindow(main): %v", err)
	}
	if err := a.filesystemSvc.StartFileWatcherForWindow(winID, dirSec); err != nil {
		t.Fatalf("StartFileWatcherForWindow(sec): %v", err)
	}
	t.Cleanup(func() { a.windowMgr.stopAllFileWatchers() })

	// Modify a file inside dirSec: only secWin should receive fs:changed.
	if err := os.WriteFile(filepath.Join(dirSec, "hello.sql"), []byte("SELECT 1;"), 0o600); err != nil {
		t.Fatalf("WriteFile sec: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(secWin.snapshotEvents()) > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(secWin.snapshotEvents()) == 0 {
		t.Fatal("secondary window did not receive fs:changed for its watched dir")
	}
	if len(mainWin.snapshotEvents()) != 0 {
		t.Errorf("main window received secondary window's fs:changed: %+v", mainWin.snapshotEvents())
	}

	// Closing secondary window tears down ONLY its watcher; main's watcher keeps working.
	if ok := a.windowMgr.handleWindowClosing(winID); !ok {
		t.Fatal("expected idle secondary window to close")
	}
	if err := os.WriteFile(filepath.Join(dirMain, "main.sql"), []byte("SELECT 2;"), 0o600); err != nil {
		t.Fatalf("WriteFile main: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(mainWin.snapshotEvents()) > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(mainWin.snapshotEvents()) == 0 {
		t.Fatal("main window watcher stopped working after secondary window closed")
	}
}

func TestWindowClosingAndShouldQuitGuardsAndTabOwnership(t *testing.T) {
	a, _, _, _ := newTestMultiWindowApp(t)

	dir := t.TempDir()
	winID, err := a.OpenFolderInNewWindow(dir)
	if err != nil {
		t.Fatalf("OpenFolderInNewWindow: %v", err)
	}

	// Register tabs owned by main and secondary windows.
	a.SyncWindowTabs(MainWindowID, []string{"tab-main"})
	a.SyncWindowTabs(winID, []string{"tab-sec"})

	// Simulate an active running query in tab-sec and an idle session in tab-main.
	secCanceled := false
	secDone := make(chan struct{})
	a.tabSessions.Store("tab-sec", &tabSession{
		shared:          true, // avoid nil client.Close() in test
		queryID:         "qid-sec-1",
		queryDone:       secDone,
		queryCancelFunc: func() { secCanceled = true },
	})
	a.tabSessions.Store("tab-main", &tabSession{
		shared: true,
	})

	// 1. Closing winID while its query is running prompts; Cancel blocks close.
	promptCount := 0
	a.confirmDialogFn = func(opts confirmDialogOpts) (string, error) {
		promptCount++
		return "Cancel", nil
	}
	if allowed := a.windowMgr.handleWindowClosing(winID); allowed {
		t.Fatal("expected handleWindowClosing(winID) to cancel when user clicks Cancel")
	}
	if promptCount != 1 {
		t.Errorf("promptCount = %d, want 1", promptCount)
	}
	if secCanceled {
		t.Error("Cancel dialog must not cancel the running query")
	}

	// 2. Closing idle third window must NOT prompt even though winID has a running query!
	winIdle, err := a.OpenFolderInNewWindow(t.TempDir())
	if err != nil {
		t.Fatalf("OpenFolderInNewWindow(idle): %v", err)
	}
	a.SyncWindowTabs(winIdle, []string{"tab-idle"})
	// A finished query whose WaitForQueryResult caller went away (closed queryDone
	// channel) must NOT be treated as still running.
	finishedDone := make(chan struct{})
	close(finishedDone)
	a.tabSessions.Store("tab-idle", &tabSession{
		shared:    true,
		queryID:   "qid-stale",
		queryDone: finishedDone,
	})
	promptCount = 0
	if allowed := a.windowMgr.handleWindowClosing(winIdle); !allowed {
		t.Fatal("idle window should close without blocking")
	}
	if promptCount != 0 {
		t.Errorf("idle window prompted %d times, want 0", promptCount)
	}

	// 3. Confirming close on winID cancels & removes ONLY tab-sec, leaving tab-main intact.
	a.confirmDialogFn = func(opts confirmDialogOpts) (string, error) {
		promptCount++
		return "Close anyway", nil
	}
	if allowed := a.windowMgr.handleWindowClosing(winID); !allowed {
		t.Fatal("expected handleWindowClosing(winID) to proceed after confirmation")
	}
	if promptCount != 1 {
		t.Errorf("promptCount = %d, want 1", promptCount)
	}
	if !secCanceled {
		t.Error("expected tab-sec running query to be canceled on window close")
	}
	if _, exists := a.tabSessions.Load("tab-sec"); exists {
		t.Error("tab-sec should have been removed from tabSessions on window close")
	}
	if _, exists := a.tabSessions.Load("tab-main"); !exists {
		t.Error("tab-main must remain untouched when secondary window closes")
	}

	// 4. Put a running query on tab-main, confirm close in WindowClosing, then
	// verify ShouldQuit does NOT double-prompt.
	a.tabSessions.Store("tab-main", &tabSession{
		shared:    true,
		queryID:   "qid-main-1",
		queryDone: make(chan struct{}),
	})
	promptCount = 0
	if allowed := a.windowMgr.handleWindowClosing(MainWindowID); !allowed {
		t.Fatal("expected main WindowClosing to proceed after confirmation")
	}
	if promptCount != 1 {
		t.Errorf("main WindowClosing promptCount = %d, want 1", promptCount)
	}
	if allowed := a.windowMgr.handleShouldQuit(); !allowed {
		t.Fatal("expected ShouldQuit to proceed after main already confirmed")
	}
	if promptCount != 1 {
		t.Errorf("ShouldQuit double-prompted: promptCount = %d, want 1", promptCount)
	}
}

func TestShouldQuitCancelsThenConfirmsAllWindows(t *testing.T) {
	a, _, _, _ := newTestMultiWindowApp(t)

	dir := t.TempDir()
	winID, err := a.OpenFolderInNewWindow(dir)
	if err != nil {
		t.Fatalf("OpenFolderInNewWindow: %v", err)
	}
	a.SyncWindowTabs(winID, []string{"tab-q"})
	a.tabSessions.Store("tab-q", &tabSession{
		shared:    true,
		queryID:   "qid-1",
		queryDone: make(chan struct{}),
	})

	prompts := 0
	a.confirmDialogFn = func(confirmDialogOpts) (string, error) {
		prompts++
		if prompts == 1 {
			return "Cancel", nil
		}
		return "Close anyway", nil
	}

	// First Cmd+Q canceled: quitting must stay false.
	if a.windowMgr.handleShouldQuit() {
		t.Fatal("first ShouldQuit should have been canceled")
	}
	// Second Cmd+Q confirmed: sets quitting=true, saves states, and subsequent
	// WindowClosing hooks skip prompts.
	if !a.windowMgr.handleShouldQuit() {
		t.Fatal("second ShouldQuit should succeed")
	}
	if prompts != 2 {
		t.Errorf("prompts = %d, want 2", prompts)
	}
	if !a.windowMgr.handleWindowClosing(winID) {
		t.Fatal("WindowClosing after confirmed ShouldQuit should proceed without prompting")
	}
	if !a.windowMgr.handleWindowClosing(MainWindowID) {
		t.Fatal("main WindowClosing after confirmed ShouldQuit should proceed without prompting")
	}
	if prompts != 2 {
		t.Errorf("WindowClosing after ShouldQuit prompted again: prompts = %d, want 2", prompts)
	}
}

func TestSanitizeConnectParamsAndGetConnectionInfo(t *testing.T) {
	a := NewApp("", "")
	if info := a.connectionSvc.GetConnectionInfo(); info.Connected || info.Params != nil {
		t.Errorf("disconnected GetConnectionInfo = %+v, want Connected=false Params=nil", info)
	}

	raw := &snowflake.ConnectParams{
		Account:              "acme-prod",
		User:                 "alice",
		Password:             "super-secret-pw",
		Role:                 "SYSADMIN",
		Warehouse:            "COMPUTE_WH",
		Database:             "ANALYTICS",
		Schema:               "PUBLIC",
		Authenticator:        "SNOWFLAKE_JWT",
		Passcode:             "123456",
		PrivateKeyPath:       "/keys/rsa_key.p8",
		PrivateKeyPassphrase: "secret-passphrase",
		Token:                "secret-token",
		OAuthClientSecret:    "secret-oauth",
		ProxyPassword:        "secret-proxy",
	}
	clean := sanitizeConnectParams(raw)
	if clean == nil {
		t.Fatal("sanitizeConnectParams returned nil")
	}
	if clean.Password != "" || clean.Passcode != "" || clean.PrivateKeyPassphrase != "" ||
		clean.Token != "" || clean.OAuthClientSecret != "" || clean.ProxyPassword != "" {
		t.Errorf("secrets were not stripped: %+v", clean)
	}
	if clean.Account != "acme-prod" || clean.User != "alice" || clean.Role != "SYSADMIN" {
		t.Errorf("non-secret fields altered: %+v", clean)
	}
	// Original struct must not be mutated.
	if raw.Password != "super-secret-pw" {
		t.Error("sanitizeConnectParams mutated caller's struct")
	}
}

func TestWindowManagerConcurrencyRace(t *testing.T) {
	a, _, _, _ := newTestMultiWindowApp(t)
	baseDir := t.TempDir()

	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			dir := filepath.Join(baseDir, "ws-"+string(rune('a'+idx)))
			_ = os.MkdirAll(dir, 0o755)
			id, err := a.OpenFolderInNewWindow(dir)
			if err != nil {
				t.Errorf("OpenFolderInNewWindow: %v", err)
				return
			}
			a.SyncWindowTabs(id, []string{"tab-" + id})
			_ = a.filesystemSvc.StartFileWatcherForWindow(id, dir)
			a.windowMgr.setFocused(id)
			a.emitToWindow(id, "fs:changed", filesystem.FSChangeEvent{Dir: dir})
			a.emitToActiveWindow("menu:new-tab")
			_ = a.ListWindows()
			a.windowMgr.handleWindowClosing(id)
		}(i)
	}
	wg.Wait()

	// Ensure main window survives and no secondary windows remain.
	wins := a.ListWindows()
	if len(wins) != 1 || wins[0].ID != MainWindowID {
		t.Errorf("after concurrent open/close, ListWindows() = %+v, want only main", wins)
	}
}

func TestFolderWindowGeometryPersistsAndRestores(t *testing.T) {
	a, mainWin, created, createdMu := newTestMultiWindowApp(t)

	// Save main window state first.
	mainWin.w, mainWin.h, mainWin.x, mainWin.y = 1440, 920, 50, 60
	a.windowMgr.saveWindowStateOnce(MainWindowID)

	dir := t.TempDir()
	win1, err := a.OpenFolderInNewWindow(dir)
	if err != nil {
		t.Fatalf("first OpenFolderInNewWindow: %v", err)
	}
	createdMu.Lock()
	fw1 := created[win1]
	createdMu.Unlock()
	// Simulate user moving/resizing the folder window before closing it.
	fw1.mu.Lock()
	fw1.x, fw1.y, fw1.w, fw1.h = 420, 180, 1180, 760
	fw1.mu.Unlock()

	if !a.windowMgr.handleWindowClosing(win1) {
		t.Fatal("expected folder window close to succeed")
	}

	// Reopening the same folder must restore its saved geometry.
	win2, err := a.OpenFolderInNewWindow(dir)
	if err != nil {
		t.Fatalf("second OpenFolderInNewWindow: %v", err)
	}
	createdMu.Lock()
	fw2 := created[win2]
	createdMu.Unlock()
	if fw2.opts.width != 1180 || fw2.opts.height != 760 || !fw2.opts.hasPosition || fw2.opts.x != 420 || fw2.opts.y != 180 {
		t.Errorf("reopened folder window opts = %+v, want 1180x760 at (420,180)", fw2.opts)
	}

	// Main window's persisted geometry must remain untouched.
	gotMain, ok := session.LoadWindowState()
	wantMain := session.WindowState{X: 50, Y: 60, Width: 1440, Height: 920}
	if !ok || gotMain != wantMain {
		t.Errorf("main persisted state = (%+v, %v), want (%+v, true)", gotMain, ok, wantMain)
	}
}

// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIsValidSingleInstanceID(t *testing.T) {
	valid := []string{
		"com.technarion.thaw",
		"com.technarion.thaw.dev",
		"com.technarion.thaw.e2e.t0123abcd",
		"org.example.my-app_2",
	}
	for _, id := range valid {
		if !isValidSingleInstanceID(id) {
			t.Errorf("isValidSingleInstanceID(%q) = false, want true", id)
		}
	}

	invalid := []string{
		"",
		"thaw",
		".com.thaw",
		"com..thaw",
		"com.123.thaw",
		"com.thaw.",
		"com.thaw/evil",
		"com.thaw evil",
		"1com.thaw",
	}
	for _, id := range invalid {
		if isValidSingleInstanceID(id) {
			t.Errorf("isValidSingleInstanceID(%q) = true, want false", id)
		}
	}
}

func TestLinuxSessionBusAvailable(t *testing.T) {
	dir := t.TempDir()
	busPath := filepath.Join(dir, "bus")
	if err := os.WriteFile(busPath, nil, 0o600); err != nil {
		t.Fatalf("write fake bus: %v", err)
	}

	noStat := func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }

	if !linuxSessionBusAvailable(func(k string) string {
		if k == "DBUS_SESSION_BUS_ADDRESS" {
			return "unix:path=/run/user/1000/bus"
		}
		return ""
	}, noStat, 1000) {
		t.Error("expected true when DBUS_SESSION_BUS_ADDRESS is set")
	}

	if !linuxSessionBusAvailable(func(k string) string {
		if k == "XDG_RUNTIME_DIR" {
			return dir
		}
		return ""
	}, os.Stat, 1000) {
		t.Error("expected true when XDG_RUNTIME_DIR/bus exists")
	}

	if !linuxSessionBusAvailable(func(string) string { return "" }, func(p string) (os.FileInfo, error) {
		if p == "/run/user/1000/bus" {
			return os.Stat(busPath)
		}
		return nil, os.ErrNotExist
	}, 1000) {
		t.Error("expected true when /run/user/<uid>/bus exists")
	}

	if linuxSessionBusAvailable(func(string) string { return "" }, noStat, 1000) {
		t.Error("expected false when no bus address or socket exists")
	}
}

func TestHasURISchemeAndIsUNCPath(t *testing.T) {
	for _, uri := range []string{
		"file:///tmp/a.sql",
		"file:/tmp/a.sql",
		"thaw://object/DB.S.T",
		"https://example.com/a.sql",
		"javascript:alert(1)",
		"data:text/plain,hello",
		"smb://attacker/share/a.sql",
	} {
		if !hasURIScheme(uri) {
			t.Errorf("hasURIScheme(%q) = false, want true", uri)
		}
	}

	for _, nonURI := range []string{
		`C:\Users\alice\query.sql`,
		`D:/queries/report.sql`,
		`/tmp/query.sql`,
		`relative/query.sql`,
		`notes:v2.sql`,
		`a:b`,
		`123://bad`,
	} {
		if hasURIScheme(nonURI) {
			t.Errorf("hasURIScheme(%q) = true, want false", nonURI)
		}
	}

	for _, unc := range []string{`\\evil\share\a.sql`, `//evil/share/a.sql`} {
		if !isUNCPath(unc) {
			t.Errorf("isUNCPath(%q) = false, want true", unc)
		}
	}
	for _, local := range []string{`/tmp/a.sql`, `C:\a.sql`, `rel/a.sql`} {
		if isUNCPath(local) {
			t.Errorf("isUNCPath(%q) = true, want false", local)
		}
	}
}

func TestDecodeLocalFileURI(t *testing.T) {
	if got, ok := decodeLocalFileURI("file:///tmp/my%20query.sql"); !ok || got != filepath.FromSlash("/tmp/my query.sql") {
		t.Errorf("decodeLocalFileURI(local) = (%q, %v), want (%q, true)", got, ok, filepath.FromSlash("/tmp/my query.sql"))
	}
	if got, ok := decodeLocalFileURI("file://localhost/tmp/a.sql"); !ok || got != filepath.FromSlash("/tmp/a.sql") {
		t.Errorf("decodeLocalFileURI(localhost) = (%q, %v), want (%q, true)", got, ok, filepath.FromSlash("/tmp/a.sql"))
	}
	if got, ok := decodeLocalFileURIForOS("file:///C:/Users/alice/query.sql", "windows"); !ok || got != filepath.FromSlash("C:/Users/alice/query.sql") {
		t.Errorf("decodeLocalFileURIForOS(win) = (%q, %v), want (%q, true)", got, ok, filepath.FromSlash("C:/Users/alice/query.sql"))
	}
	// On Unix, /C:/... must stay an absolute path (leading slash preserved),
	// never turned into a relative path.
	if got, ok := decodeLocalFileURIForOS("file:///C:/Users/alice/query.sql", "linux"); !ok || got != filepath.FromSlash("/C:/Users/alice/query.sql") {
		t.Errorf("decodeLocalFileURIForOS(linux) = (%q, %v), want (%q, true)", got, ok, filepath.FromSlash("/C:/Users/alice/query.sql"))
	}

	for _, bad := range []string{
		"file://evil.example/share/a.sql",
		"file://user:pass@localhost/tmp/a.sql",
		"file:///tmp/a.sql?exec=1",
		"file:///tmp/a.sql?",
		"file:///tmp/a.sql#frag",
		"file:///tmp/a%00b.sql",
		"file:////evil/share/a.sql",
		"thaw://object/DB.S.T",
		"file://",
	} {
		if got, ok := decodeLocalFileURI(bad); ok {
			t.Errorf("decodeLocalFileURI(%q) = (%q, true), want rejected", bad, got)
		}
	}
}

func TestParseLaunchArgsValidationAndSecurity(t *testing.T) {
	base := t.TempDir()
	subDir := filepath.Join(base, "proj")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	sqlFile := filepath.Join(base, "hello.sql")
	if err := os.WriteFile(sqlFile, []byte("SELECT 1;"), 0o600); err != nil {
		t.Fatalf("write sql: %v", err)
	}
	nbFile := filepath.Join(subDir, "analysis.ipynb")
	if err := os.WriteFile(nbFile, []byte(`{"cells":[]}`), 0o600); err != nil {
		t.Fatalf("write ipynb: %v", err)
	}
	dashFile := filepath.Join(base, "-leading-dash.sql")
	if err := os.WriteFile(dashFile, []byte("SELECT 2;"), 0o600); err != nil {
		t.Fatalf("write dash file: %v", err)
	}
	spacedFile := filepath.Join(base, "my query.sql")
	if err := os.WriteFile(spacedFile, []byte("SELECT 3;"), 0o600); err != nil {
		t.Fatalf("write spaced file: %v", err)
	}
	// Files > 16 MiB (e.g. 20 MiB) are accepted by parseLaunchArgs so the
	// frontend opens them via filesystem.ReadFile, which enforces the unified
	// 64 MiB limit and surfaces a clear error toast if exceeded instead of
	// silently dropping the double-click.
	largeFile := filepath.Join(base, "large20mb.sql")
	f, err := os.Create(largeFile)
	if err != nil {
		t.Fatalf("create large: %v", err)
	}
	if err := f.Truncate(20 * 1024 * 1024); err != nil {
		_ = f.Close()
		t.Fatalf("truncate large: %v", err)
	}
	_ = f.Close()

	fileURI := "file://" + filepath.ToSlash(filepath.Join(base, "my%20query.sql"))

	args := []string{
		"-psn_0_98765",                          // macOS LaunchServices flag -> ignored
		"--unknown-flag=evil",                   // unknown flag -> ignored fail-closed
		"--workdir=" + subDir,                   // explicit workdir flag -> dir
		"hello.sql",                             // relative file resolved against base
		sqlFile,                                 // duplicate absolute path -> deduped
		filepath.Join("proj", "analysis.ipynb"), // nested relative notebook
		fileURI,                                 // local file:// URI with %20
		"file://evil.example/share/evil.sql",    // remote file:// URI -> rejected
		`\\attacker\share\evil.sql`,             // UNC path -> rejected
		"//attacker/share/evil.sql",             // slash UNC path -> rejected
		"thaw://object/DB.SCHEMA.TBL",           // non-file URI -> ignored in PR 1
		"https://example.com/a.sql",             // http URI -> ignored
		"javascript:alert(1)",                   // js URI -> ignored
		filepath.Join(base, "does-not-exist.sql"),
		sqlFile + "\x00.sql",                    // NUL byte -> rejected
		sqlFile + "\n",                          // control char -> rejected
		strings.Repeat("a", maxLaunchPathLen+1), // oversized path -> rejected
		largeFile,                               // 20 MiB regular file -> allowed (ReadFile enforces 64 MiB)
		"--",                                    // end of flags
		"-leading-dash.sql",                     // allowed after --
	}

	got := parseLaunchArgs(args, base)
	wantDirs := []string{filepath.Clean(subDir)}
	wantFiles := []string{
		filepath.Clean(sqlFile),
		filepath.Clean(nbFile),
		filepath.Clean(spacedFile),
		filepath.Clean(largeFile),
		filepath.Clean(dashFile),
	}
	if !reflect.DeepEqual(got.dirs, wantDirs) {
		t.Errorf("dirs = %v, want %v", got.dirs, wantDirs)
	}
	if !reflect.DeepEqual(got.files, wantFiles) {
		t.Errorf("files = %v, want %v", got.files, wantFiles)
	}

	// Relative filename containing a colon (e.g. notes:v2.sql) must not be
	// misclassified as a URI scheme (skipped on Windows where ':' is illegal).
	if runtime.GOOS != "windows" {
		colonFile := filepath.Join(base, "notes:v2.sql")
		if err := os.WriteFile(colonFile, []byte("SELECT 4;"), 0o600); err != nil {
			t.Fatalf("write colon file: %v", err)
		}
		gotColon := parseLaunchArgs([]string{"notes:v2.sql"}, base)
		if !reflect.DeepEqual(gotColon.files, []string{filepath.Clean(colonFile)}) {
			t.Errorf("colon filename files = %v, want [%s]", gotColon.files, filepath.Clean(colonFile))
		}
	}

	// Relative paths must be rejected when workingDir is missing or non-absolute.
	for _, badWD := range []string{"", "relative/dir", filepath.Join(base, "missing"), `\\server\share`} {
		relOnly := parseLaunchArgs([]string{"hello.sql"}, badWD)
		if len(relOnly.files) != 0 || len(relOnly.dirs) != 0 {
			t.Errorf("parseLaunchArgs with bad workingDir %q returned %+v, want empty", badWD, relOnly)
		}
	}

	// --workdir <dir> two-arg form also works.
	twoArg := parseLaunchArgs([]string{"--workdir", subDir}, "")
	if !reflect.DeepEqual(twoArg.dirs, wantDirs) {
		t.Errorf("two-arg --workdir dirs = %v, want %v", twoArg.dirs, wantDirs)
	}
}

func TestParseLaunchArgsCapsTargets(t *testing.T) {
	base := t.TempDir()
	args := make([]string, 0, maxLaunchTargets+10)
	for i := 0; i < maxLaunchTargets+10; i++ {
		p := filepath.Join(base, fmt.Sprintf("f%02d.sql", i))
		if err := os.WriteFile(p, []byte("SELECT 1;"), 0o600); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		args = append(args, p)
	}
	got := parseLaunchArgs(args, base)
	if len(got.files) != maxLaunchTargets {
		t.Fatalf("len(files) = %d, want cap %d", len(got.files), maxLaunchTargets)
	}

	// Raw argument count is also bounded at maxLaunchArgs so thousands of
	// unknown flags cannot force unbounded work.
	flood := make([]string, 0, maxLaunchArgs+5)
	for i := 0; i < maxLaunchArgs; i++ {
		flood = append(flood, "--bogus-flag")
	}
	flood = append(flood, args[0])
	gotFlood := parseLaunchArgs(flood, base)
	if len(gotFlood.files) != 0 {
		t.Fatalf("expected file beyond maxLaunchArgs to be truncated, got %v", gotFlood.files)
	}
}

func TestLaunchCoordinatorQueueAndConcurrentDrain(t *testing.T) {
	a := NewApp("", "")

	// Empty drain returns non-nil empty slice (Wails IPC invariant).
	empty := a.ConsumePendingOpenFiles(MainWindowID)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("ConsumePendingOpenFiles(empty) = %#v, want non-nil empty slice", empty)
	}

	// Reset to a fresh coordinator and test dedupe + cap.
	c := newLaunchCoordinator()
	c.enqueueForWindow(MainWindowID, "/tmp/a.sql")
	c.enqueueForWindow(MainWindowID, "/tmp/a.sql") // duplicate
	for i := 0; i < maxPendingOpenFiles+5; i++ {
		c.enqueueForWindow(MainWindowID, fmt.Sprintf("/tmp/file-%02d.sql", i))
	}
	drained := c.markReadyAndDrain(MainWindowID)
	if len(drained) != maxPendingOpenFiles {
		t.Fatalf("drained len = %d, want cap %d", len(drained), maxPendingOpenFiles)
	}

	// Concurrent tryMarkForLiveDispatch + markReadyAndDrain must never drop a
	// path or race under -race.
	c2 := newLaunchCoordinator()
	const n = 24
	var mu sync.Mutex
	live := make(map[string]bool)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		p := fmt.Sprintf("/tmp/race-%02d.sql", i)
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			if c2.tryMarkForLiveDispatch(MainWindowID, path) {
				mu.Lock()
				live[path] = true
				mu.Unlock()
			}
		}(p)
	}
	drainedRace := c2.markReadyAndDrain(MainWindowID)
	wg.Wait()

	seen := make(map[string]bool)
	for _, p := range drainedRace {
		seen[p] = true
	}
	for p := range live {
		seen[p] = true
	}
	if len(seen) != n {
		t.Fatalf("accounted for %d/%d paths across concurrent drain and live dispatch (drained=%d, live=%d)",
			len(seen), n, len(drainedRace), len(live))
	}
}

func TestHandleSecondInstanceMultiWindowDispatch(t *testing.T) {
	repoA := t.TempDir()
	repoB := t.TempDir()
	outside := t.TempDir()

	fileInA := filepath.Join(repoA, "queries", "sales.sql")
	if err := os.MkdirAll(filepath.Dir(fileInA), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(fileInA, []byte("SELECT 1;"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	fileOutside := filepath.Join(outside, "scratch.sql")
	if err := os.WriteFile(fileOutside, []byte("SELECT 2;"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	a := NewApp("", "")
	mainMock := newFakeWindow(windowCreateOpts{id: MainWindowID, title: "Thaw"})
	var created []*fakeNativeWindow
	a.windowFactory = func(opts windowCreateOpts) (nativeWindow, error) {
		m := newFakeWindow(opts)
		created = append(created, m)
		return m, nil
	}
	a.windowMgr.attachNative(MainWindowID, mainMock)
	a.windowMgr.setWorkdir(MainWindowID, repoA)
	a.markRuntimeInitialized()

	// 1. Before main window calls ConsumePendingOpenFiles, files are queued.
	a.handleSecondInstance([]string{"thaw", fileInA}, "")
	a.launch.waitIdle()
	if len(mainMock.snapshotEvents()) != 0 {
		t.Fatalf("expected file to queue before workspace ready, got events %+v", mainMock.snapshotEvents())
	}
	pending := a.ConsumePendingOpenFiles(MainWindowID)
	if !reflect.DeepEqual(pending, []string{filepath.Clean(fileInA)}) {
		t.Fatalf("ConsumePendingOpenFiles = %v, want [%s]", pending, filepath.Clean(fileInA))
	}

	// 2. Second instance with a directory opens a folder window via WindowManager.
	a.handleSecondInstance([]string{"thaw", repoB}, "")
	a.launch.waitIdle()
	if len(created) != 1 {
		t.Fatalf("expected 1 folder window created for %s, got %d", repoB, len(created))
	}
	folderWinID := ""
	for _, w := range a.ListWindows() {
		if w.Mode == string(WindowModeFolder) {
			folderWinID = w.ID
		}
	}
	if folderWinID == "" {
		t.Fatal("folder window not registered in WindowManager")
	}
	// Mark folder window ready and focused.
	_ = a.ConsumePendingOpenFiles(folderWinID)
	a.windowMgr.setFocused(folderWinID)

	// 3. Open a detached window and focus it — files must NEVER route to detached!
	detachedWin := newFakeWindow(windowCreateOpts{id: "win-detached", title: "Result"})
	a.windowMgr.registerWindow("win-detached", WindowModeDetached, "detached:result", "Result", "", false)
	a.windowMgr.attachNative("win-detached", detachedWin)
	a.windowMgr.setFocused("win-detached")

	// 4. File inside repoA must route to MainWindowID (matching workdir), NOT
	// folderWinID (active workspace) and NOT detachedWin!
	a.handleSecondInstance([]string{"thaw", fileInA}, "")
	a.launch.waitIdle()
	mainEvents := mainMock.snapshotEvents()
	if len(mainEvents) != 1 || mainEvents[0].name != "app:open-file" {
		t.Fatalf("expected app:open-file on main window, got %+v", mainEvents)
	}
	payload, ok := mainEvents[0].data.(OpenFilePayload)
	if !ok || payload.Path != filepath.Clean(fileInA) {
		t.Fatalf("unexpected payload %+v, want %s", mainEvents[0].data, filepath.Clean(fileInA))
	}
	if len(detachedWin.snapshotEvents()) != 0 {
		t.Fatalf("detached window must never receive app:open-file, got %+v", detachedWin.snapshotEvents())
	}

	// 5. File outside all workspaces routes to activeWorkspaceWindowID (now main
	// since step 4 focused main; re-focus folderWinID then detachedWin to prove
	// activeWorkspaceWindowID skips detached).
	a.windowMgr.setFocused(folderWinID)
	a.windowMgr.setFocused("win-detached")
	a.handleSecondInstance([]string{"thaw", fileOutside}, "")
	a.launch.waitIdle()
	folderEvents := created[0].snapshotEvents()
	if len(folderEvents) != 1 || folderEvents[0].name != "app:open-file" {
		t.Fatalf("expected app:open-file on active workspace folder window, got %+v", folderEvents)
	}
	if p, ok := folderEvents[0].data.(OpenFilePayload); !ok || p.Path != filepath.Clean(fileOutside) {
		t.Fatalf("unexpected folder payload %+v, want %s", folderEvents[0].data, filepath.Clean(fileOutside))
	}

	// 6. Bare relaunch with no args focuses active window without emitting events.
	beforeFocus := created[0].focusCount()
	a.handleSecondInstance([]string{"thaw"}, "")
	a.launch.waitIdle()
	if created[0].focusCount() != beforeFocus+1 {
		t.Errorf("bare second instance focusCount = %d, want %d", created[0].focusCount(), beforeFocus+1)
	}
}

func TestHandleOSOpenPathAndColdLaunch(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	sqlPath1 := filepath.Join(dir1, "cold1.sql")
	sqlPath2 := filepath.Join(dir2, "cold2.sql")
	if err := os.WriteFile(sqlPath1, []byte("SELECT 42;"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(sqlPath2, []byte("SELECT 99;"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	a := NewApp("", "")
	mainMock := newFakeWindow(windowCreateOpts{id: MainWindowID, title: "Thaw"})
	var created []*fakeNativeWindow
	a.windowFactory = func(opts windowCreateOpts) (nativeWindow, error) {
		m := newFakeWindow(opts)
		created = append(created, m)
		return m, nil
	}
	a.windowMgr.attachNative(MainWindowID, mainMock)

	// Second instance arriving before markRuntimeInitialized is buffered and
	// replayed only after initialization completes.
	a.handleSecondInstance([]string{"thaw", sqlPath1}, "")
	if len(a.launch.pendingByWindow[MainWindowID]) != 0 || len(a.launch.pendingUnassigned) != 0 {
		t.Fatal("expected early second instance to remain buffered before markRuntimeInitialized")
	}

	// Cold launch with 2 dirs + 2 files: dir1 roots main, dir2 opens as extra
	// folder window, sqlPath1 routes to main, sqlPath2 routes to folder window
	// (main does NOT steal dir2's file). Before markRuntimeInitialized,
	// enqueueing cold-launch files must NEVER call Focus() on MainWindowID (on
	// Linux GTK4, calling Show()/Focus() inside ServiceStartup deadlocks before
	// gtk_application's activate callback runs).
	a.prepareColdLaunch([]string{"thaw", dir1, dir2, sqlPath1, sqlPath2}, "")
	if a.coldLaunchDir != filepath.Clean(dir1) || !a.workdirOverridden {
		t.Fatalf("coldLaunchDir=%q overridden=%v, want %q true", a.coldLaunchDir, a.workdirOverridden, filepath.Clean(dir1))
	}
	a.finishColdLaunch()
	if mainMock.focusCount() != 0 {
		t.Fatalf("mainMock.focusCount() = %d during pre-runtime finishColdLaunch, want 0", mainMock.focusCount())
	}
	a.markRuntimeInitialized()
	a.launch.waitIdle()
	if len(created) != 1 {
		t.Fatalf("expected 1 extra folder window for dir2, got %d", len(created))
	}

	// Single-window cold launch (no extra dirs): enqueueColdLaunchMainFiles
	// queues directly for MainWindowID with zero Focus() calls.
	coldApp := NewApp("", "")
	coldMain := newFakeWindow(windowCreateOpts{id: MainWindowID, title: "Thaw"})
	coldApp.windowMgr.attachNative(MainWindowID, coldMain)
	coldApp.prepareColdLaunch([]string{"thaw", sqlPath1}, "")
	coldApp.enqueueColdLaunchMainFiles()
	if coldMain.focusCount() != 0 {
		t.Fatalf("coldMain.focusCount() = %d after enqueueColdLaunchMainFiles, want 0", coldMain.focusCount())
	}
	if got := coldApp.ConsumePendingOpenFiles(MainWindowID); !reflect.DeepEqual(got, []string{filepath.Clean(sqlPath1)}) {
		t.Fatalf("cold single-window pending files = %v, want [%s]", got, filepath.Clean(sqlPath1))
	}
	folderWinID := created[0].opts.id

	gotMainPending := a.ConsumePendingOpenFiles(MainWindowID)
	if !reflect.DeepEqual(gotMainPending, []string{filepath.Clean(sqlPath1)}) {
		t.Fatalf("main cold pending files = %v, want [%s]", gotMainPending, filepath.Clean(sqlPath1))
	}
	gotFolderPending := a.ConsumePendingOpenFiles(folderWinID)
	if !reflect.DeepEqual(gotFolderPending, []string{filepath.Clean(sqlPath2)}) {
		t.Fatalf("folder cold pending files = %v, want [%s]", gotFolderPending, filepath.Clean(sqlPath2))
	}

	// OS open-path (macOS ApplicationOpenedWithFile) for a file dispatches live.
	a.handleOSOpenPath(sqlPath1)
	evs := mainMock.snapshotEvents()
	if len(evs) != 1 || evs[0].name != "app:open-file" {
		t.Fatalf("handleOSOpenPath(file) events = %+v, want 1 app:open-file", evs)
	}

	// OS open-path for a directory (macOS Dock drop) opens or focuses folder window.
	dir3 := t.TempDir()
	a.handleOSOpenPath(dir3)
	if len(created) != 2 {
		t.Fatalf("handleOSOpenPath(dir) created = %d, want 2", len(created))
	}

	// If a booting folder window with a queued file closes before mounting,
	// onWindowClosed reroutes the queued file to a surviving ready workspace.
	dir3WinID := created[1].opts.id
	sqlPath3 := filepath.Join(dir3, "rerouted.sql")
	if err := os.WriteFile(sqlPath3, []byte("SELECT 3;"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	a.openExternalFile(sqlPath3)
	a.windowMgr.cleanupWindow(dir3WinID)
	foundRerouted := false
	for _, ev := range append(mainMock.snapshotEvents(), created[0].snapshotEvents()...) {
		if p, ok := ev.data.(OpenFilePayload); ok && p.Path == filepath.Clean(sqlPath3) {
			foundRerouted = true
		}
	}
	if !foundRerouted {
		t.Fatalf("expected %s to reroute to a surviving ready workspace window when %s closed", sqlPath3, dir3WinID)
	}

	// Invalid / UNC OS open-path is silently ignored.
	beforeCount := len(mainMock.snapshotEvents())
	a.handleOSOpenPath(`\\evil\share\a.sql`)
	a.handleOSOpenPath("thaw://object/DB.S.T")
	if len(mainMock.snapshotEvents()) != beforeCount {
		t.Fatalf("invalid OS paths should not emit events, got %+v", mainMock.snapshotEvents())
	}
}

func TestOpenExternalFileNeverTargetsDetachedOnlyWindow(t *testing.T) {
	dir := t.TempDir()
	sqlPath := filepath.Join(dir, "orphan.sql")
	if err := os.WriteFile(sqlPath, []byte("SELECT 1;"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	a := NewApp("", "")
	a.windowMgr.removeRecord(MainWindowID)
	detachedWin := newFakeWindow(windowCreateOpts{id: "win-detached", title: "Result"})
	a.windowMgr.registerWindow("win-detached", WindowModeDetached, "detached:result", "Result", "", false)
	a.windowMgr.attachNative("win-detached", detachedWin)
	a.windowMgr.setFocused("win-detached")

	if target := a.windowMgr.workspaceWindowForPath(sqlPath); target != "" {
		t.Fatalf("workspaceWindowForPath with only detached window = %q, want empty", target)
	}
	a.openExternalFile(sqlPath)
	if len(detachedWin.snapshotEvents()) != 0 {
		t.Fatalf("detached window must never receive app:open-file, got %+v", detachedWin.snapshotEvents())
	}
	// File must be preserved in pendingUnassigned so a future workspace window
	// receives it instead of dropping it.
	if got := a.ConsumePendingOpenFiles("win-next"); !reflect.DeepEqual(got, []string{filepath.Clean(sqlPath)}) {
		t.Fatalf("unassigned pending files = %v, want [%s]", got, filepath.Clean(sqlPath))
	}

	// Invalid --workdir= on cold launch clears workdirOverridden on BOTH App
	// and WindowManager.
	origArgs := os.Args
	t.Cleanup(func() { os.Args = origArgs })
	os.Args = []string{"thaw", `--workdir=\\evil\share`}
	b := NewApp("", "")
	b.prepareColdLaunch(os.Args, "")
	if b.workdirOverridden {
		t.Fatal("App.workdirOverridden remained true after invalid --workdir=")
	}
	if _, overridden, _ := b.windowMgr.workdirFor(MainWindowID); overridden {
		t.Fatal("WindowManager MainWindowID workdirOverridden remained true after invalid --workdir=")
	}
}

func TestPathWithinDirBoundary(t *testing.T) {
	if !pathWithinDir("/repo/a/b.sql", "/repo") {
		t.Error("expected /repo/a/b.sql inside /repo")
	}
	if pathWithinDir("/repo-other/b.sql", "/repo") {
		t.Error("sibling prefix /repo-other must NOT match /repo")
	}
	if pathWithinDir("/other/b.sql", "/repo") {
		t.Error("unrelated path must NOT match /repo")
	}
}

// blockingFocusWindow simulates Wails's main-thread InvokeSync inside Focus()
// being stalled while the OS UI thread pushes rapid second-instance launches
// into Wails's cap-1 secondInstanceBuffer.
type blockingFocusWindow struct {
	*fakeNativeWindow
	focusEntered chan struct{}
	releaseFocus chan struct{}
	enterOnce    sync.Once
}

func (b *blockingFocusWindow) Focus() {
	b.enterOnce.Do(func() { close(b.focusEntered) })
	<-b.releaseFocus
	b.fakeNativeWindow.Focus()
}

func TestHandleSecondInstanceBurstNeverDeadlocks(t *testing.T) {
	dir := t.TempDir()
	const burst = 8
	files := make([]string, burst)
	for i := 0; i < burst; i++ {
		p := filepath.Join(dir, fmt.Sprintf("burst_%02d.sql", i))
		if err := os.WriteFile(p, []byte("SELECT 1;"), 0o600); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		files[i] = filepath.Clean(p)
	}

	a := NewApp("", "")
	win := &blockingFocusWindow{
		fakeNativeWindow: newFakeWindow(windowCreateOpts{id: MainWindowID, title: "Thaw"}),
		focusEntered:     make(chan struct{}),
		releaseFocus:     make(chan struct{}),
	}
	a.windowMgr.attachNative(MainWindowID, win)
	a.markRuntimeInitialized()
	_ = a.ConsumePendingOpenFiles(MainWindowID)

	// Fire the first launch and wait until the worker goroutine is blocked in Focus().
	a.handleSecondInstance([]string{"thaw", files[0]}, "")
	select {
	case <-win.focusEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for worker to enter Focus()")
	}

	// Fire a burst of remaining launches while Focus() is blocked. Every call
	// MUST return immediately so Wails's cap-1 secondInstanceBuffer reader can
	// never deadlock with the UI thread.
	burstDone := make(chan struct{})
	go func() {
		defer close(burstDone)
		for i := 1; i < burst; i++ {
			a.handleSecondInstance([]string{"thaw", files[i]}, "")
		}
	}()
	select {
	case <-burstDone:
	case <-time.After(2 * time.Second):
		close(win.releaseFocus)
		t.Fatal("handleSecondInstance blocked while Focus() was stalled — deadlock regression!")
	}

	// Unblock Focus() and verify all 8 files arrive in strict FIFO order.
	close(win.releaseFocus)
	a.launch.waitIdle()

	evs := win.snapshotEvents()
	if len(evs) != burst {
		t.Fatalf("received %d events, want %d", len(evs), burst)
	}
	for i, ev := range evs {
		p, ok := ev.data.(OpenFilePayload)
		if !ok || p.Path != files[i] {
			t.Errorf("event[%d] = %+v, want %s", i, ev.data, files[i])
		}
	}
}

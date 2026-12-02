// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"

	"thaw/internal/logger"
)

const (
	// maxLaunchArgs caps total raw arguments inspected per launch or
	// second-instance handoff so a hostile caller passing thousands of bogus
	// flags or missing paths cannot cause unbounded os.Stat or log-write DoS.
	maxLaunchArgs = 256

	// maxLaunchTargets caps the total number of valid file and directory
	// arguments accepted from a single launch or second-instance handoff so a
	// bulk invocation cannot flood Thaw with unbounded tabs or windows.
	maxLaunchTargets = 16

	// maxPendingOpenFiles caps queued open-file paths held per window (or
	// unassigned) before a workspace window mounts and drains them.
	maxPendingOpenFiles = 32

	// maxLaunchPathLen rejects absurdly long path arguments before hitting OS
	// stat calls.
	maxLaunchPathLen = 4096

	// maxQueuedSecondInstances caps the asynchronous second-instance dispatch
	// queue so rapid bursts (e.g. opening many files at once from Windows
	// Explorer) never block Wails's cap-1 secondInstanceBuffer reader goroutine
	// or grow memory without bound.
	maxQueuedSecondInstances = 64
)

// OpenFilePayload is emitted on the "app:open-file" Wails event to open a
// validated local file path in a workspace editor or notebook tab. Files
// opened this way are NEVER auto-executed.
type OpenFilePayload struct {
	Path string `json:"path"`
}

// launchRequest holds validated, cleaned, deduplicated filesystem targets and
// `thaw://` deep-link actions extracted from CLI or second-instance launch
// arguments.
type launchRequest struct {
	files     []string
	dirs      []string
	deepLinks []DeepLinkAction
}

type deferredSecondInstance struct {
	args       []string
	workingDir string
}

// launchCoordinator bridges early OS/CLI file-open and deep-link requests
// (which can arrive before the main window's React tree mounts, before runtime
// initialization finishes, or while the first-launch License Agreement gate is
// shown) with live multi-window event delivery.
//
// Lock ordering: launchCoordinator.mu is a leaf lock — never call into
// WindowManager or native Wails APIs while holding it.
type launchCoordinator struct {
	mu                   sync.Mutex
	runtimeReady         bool
	stopped              bool
	draining             bool
	drainDone            chan struct{}
	secondLaunchQueue    []deferredSecondInstance
	readyWindows         map[string]bool
	pendingByWindow      map[string][]string
	pendingUnassigned    []string
	deepLinkReadyWindows map[string]bool
	pendingDeepLinks     []DeepLinkAction
	coldLaunchURLs       map[string]int
}

func newLaunchCoordinator() *launchCoordinator {
	return &launchCoordinator{
		readyWindows:         make(map[string]bool),
		pendingByWindow:      make(map[string][]string),
		deepLinkReadyWindows: make(map[string]bool),
		coldLaunchURLs:       make(map[string]int),
	}
}

func appendUniqueCapped(slice []string, path string, capLimit int) ([]string, bool) {
	for _, existing := range slice {
		if existing == path {
			return slice, true
		}
	}
	if len(slice) >= capLimit {
		return slice, false
	}
	return append(slice, path), true
}

// enqueueSecondLaunch appends a second-instance event to the bounded FIFO
// queue and reports whether the caller should spawn the single background
// drain goroutine. Never blocks on UI/InvokeSync work, preventing deadlocks
// when Windows WM_COPYDATA or macOS distributed notifications flood Wails's
// cap-1 secondInstanceBuffer on the UI main thread.
func (c *launchCoordinator) enqueueSecondLaunch(args []string, workingDir string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return false
	}
	if len(c.secondLaunchQueue) >= maxQueuedSecondInstances {
		logger.L.Warn("dropping second-instance launch: dispatch queue full", "limit", maxQueuedSecondInstances)
		return false
	}
	cp := make([]string, len(args))
	copy(cp, args)
	c.secondLaunchQueue = append(c.secondLaunchQueue, deferredSecondInstance{
		args:       cp,
		workingDir: workingDir,
	})
	if c.runtimeReady && !c.draining {
		c.draining = true
		c.drainDone = make(chan struct{})
		return true
	}
	return false
}

// isRuntimeReady reports whether the Wails run loop and main window are live
// (safe to call Show/Focus/InvokeSync).
func (c *launchCoordinator) isRuntimeReady() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.runtimeReady
}

// markRuntimeReady marks the primary Wails runtime & main window as attached
// and reports whether a drain goroutine should be started for any launches
// buffered during startup.
func (c *launchCoordinator) markRuntimeReady() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.runtimeReady = true
	if !c.stopped && !c.draining && len(c.secondLaunchQueue) > 0 {
		c.draining = true
		c.drainDone = make(chan struct{})
		return true
	}
	return false
}

// popNextSecondLaunch removes and returns the next queued second-instance
// event. When the queue is empty or stopped, it clears the draining flag and
// closes drainDone before returning ok=false.
func (c *launchCoordinator) popNextSecondLaunch() (deferredSecondInstance, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped || len(c.secondLaunchQueue) == 0 {
		c.draining = false
		if c.drainDone != nil {
			close(c.drainDone)
			c.drainDone = nil
		}
		return deferredSecondInstance{}, false
	}
	ev := c.secondLaunchQueue[0]
	copy(c.secondLaunchQueue, c.secondLaunchQueue[1:])
	c.secondLaunchQueue[len(c.secondLaunchQueue)-1] = deferredSecondInstance{}
	c.secondLaunchQueue = c.secondLaunchQueue[:len(c.secondLaunchQueue)-1]
	return ev, true
}

// stop halts further second-instance dispatching during application shutdown.
func (c *launchCoordinator) stop() {
	c.mu.Lock()
	c.stopped = true
	c.secondLaunchQueue = nil
	c.mu.Unlock()
}

// waitIdle blocks until any active second-instance drain goroutine finishes.
// Used in unit tests to synchronize deterministic assertions.
func (c *launchCoordinator) waitIdle() {
	for {
		c.mu.Lock()
		done := c.drainDone
		c.mu.Unlock()
		if done == nil {
			return
		}
		<-done
	}
}

func (c *launchCoordinator) enqueueForWindow(windowID, path string) {
	if path == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if windowID == "" {
		next, ok := appendUniqueCapped(c.pendingUnassigned, path, maxPendingOpenFiles)
		if !ok {
			logger.L.Warn("dropping pending open-file request: queue full")
			return
		}
		c.pendingUnassigned = next
		return
	}
	windowID = normalizeWindowID(windowID)
	next, ok := appendUniqueCapped(c.pendingByWindow[windowID], path, maxPendingOpenFiles)
	if !ok {
		logger.L.Warn("dropping pending open-file request: window queue full", "windowId", windowID)
		return
	}
	c.pendingByWindow[windowID] = next
}

// tryMarkForLiveDispatch atomically reports whether targetID is ready for
// immediate event delivery. When targetID is empty or not yet ready, path is
// enqueued under the same mutex so ConsumePendingOpenFiles can never miss it.
func (c *launchCoordinator) tryMarkForLiveDispatch(targetID, path string) bool {
	if path == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if targetID != "" {
		norm := normalizeWindowID(targetID)
		if c.readyWindows[norm] {
			return true
		}
		next, ok := appendUniqueCapped(c.pendingByWindow[norm], path, maxPendingOpenFiles)
		if !ok {
			logger.L.Warn("dropping pending open-file request: window queue full", "windowId", norm)
			return false
		}
		c.pendingByWindow[norm] = next
		return false
	}
	next, ok := appendUniqueCapped(c.pendingUnassigned, path, maxPendingOpenFiles)
	if !ok {
		logger.L.Warn("dropping pending open-file request: queue full")
		return false
	}
	c.pendingUnassigned = next
	return false
}

// markReadyAndDrain marks windowID ready for live "app:open-file" events and
// atomically returns any files queued specifically for windowID plus any
// unassigned cold-launch files. Always returns a non-nil slice.
func (c *launchCoordinator) markReadyAndDrain(windowID string) []string {
	windowID = normalizeWindowID(windowID)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readyWindows[windowID] = true

	winFiles := c.pendingByWindow[windowID]
	delete(c.pendingByWindow, windowID)
	unassigned := c.pendingUnassigned
	c.pendingUnassigned = nil

	if len(winFiles) == 0 && len(unassigned) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(winFiles)+len(unassigned))
	seen := make(map[string]struct{}, len(winFiles)+len(unassigned))
	for _, p := range winFiles {
		if _, dup := seen[p]; !dup {
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	for _, p := range unassigned {
		if _, dup := seen[p]; !dup {
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}

// markWindowClosed clears windowID's readiness and returns any undelivered
// files queued for windowID so the caller can reroute them to a surviving
// workspace window or hold them unassigned.
func (c *launchCoordinator) markWindowClosed(windowID string) []string {
	windowID = normalizeWindowID(windowID)
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.readyWindows, windowID)
	delete(c.deepLinkReadyWindows, windowID)
	orphaned := c.pendingByWindow[windowID]
	delete(c.pendingByWindow, windowID)
	return orphaned
}

func appendUniqueDeepLinkCapped(slice []DeepLinkAction, action DeepLinkAction, capLimit int) ([]DeepLinkAction, bool) {
	key := deepLinkKey(action)
	for _, existing := range slice {
		if deepLinkKey(existing) == key {
			return slice, true
		}
	}
	if len(slice) >= capLimit {
		return slice, false
	}
	return append(slice, action), true
}

// markColdLaunchURL records a raw URL already extracted from os.Args on
// Windows/Linux cold launch so Wails v3's own ApplicationLaunchedWithUrl
// delivery for os.Args[1] does not fire the same deep link twice.
func (c *launchCoordinator) markColdLaunchURL(rawURL string) {
	if rawURL == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.coldLaunchURLs[rawURL]++
}

// consumeColdLaunchURL reports whether rawURL matches a cold-launch URL that
// was already parsed from os.Args, consuming one suppression token if so.
func (c *launchCoordinator) consumeColdLaunchURL(rawURL string) bool {
	if rawURL == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if n := c.coldLaunchURLs[rawURL]; n > 0 {
		if n == 1 {
			delete(c.coldLaunchURLs, rawURL)
		} else {
			c.coldLaunchURLs[rawURL] = n - 1
		}
		return true
	}
	return false
}

func (c *launchCoordinator) enqueueDeepLink(action DeepLinkAction) {
	c.mu.Lock()
	defer c.mu.Unlock()
	next, ok := appendUniqueDeepLinkCapped(c.pendingDeepLinks, action, maxPendingDeepLinks)
	if !ok {
		logger.L.Warn("dropping pending deep-link request: queue full", "limit", maxPendingDeepLinks)
		return
	}
	c.pendingDeepLinks = next
}

// tryMarkDeepLinkForLiveDispatch atomically reports whether targetID is ready
// for immediate "app:deep-link" delivery. When targetID is empty or not yet
// ready, action is queued under the same mutex so ConsumePendingDeepLinks can
// never miss it.
func (c *launchCoordinator) tryMarkDeepLinkForLiveDispatch(targetID string, action DeepLinkAction) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if targetID != "" && c.deepLinkReadyWindows[normalizeWindowID(targetID)] {
		return true
	}
	next, ok := appendUniqueDeepLinkCapped(c.pendingDeepLinks, action, maxPendingDeepLinks)
	if !ok {
		logger.L.Warn("dropping pending deep-link request: queue full", "limit", maxPendingDeepLinks)
		return false
	}
	c.pendingDeepLinks = next
	return false
}

// markDeepLinkReadyAndDrain marks windowID ready for live "app:deep-link"
// events and atomically drains any queued deep-link actions. Always returns a
// non-nil slice.
func (c *launchCoordinator) markDeepLinkReadyAndDrain(windowID string) []DeepLinkAction {
	windowID = normalizeWindowID(windowID)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deepLinkReadyWindows[windowID] = true
	if len(c.pendingDeepLinks) == 0 {
		return []DeepLinkAction{}
	}
	out := make([]DeepLinkAction, len(c.pendingDeepLinks))
	copy(out, c.pendingDeepLinks)
	c.pendingDeepLinks = nil
	return out
}

// singleInstanceUniqueID returns the D-Bus / mutex / notification identifier
// used by Wails v3's SingleInstance lock. Non-production E2E builds may
// isolate tests via THAW_E2E_SINGLE_INSTANCE_ID; production builds always use
// singleInstanceBaseID ("com.technarion.thaw").
func singleInstanceUniqueID() string {
	if id := e2eSingleInstanceID(); id != "" {
		return id
	}
	return singleInstanceBaseID
}

// isValidSingleInstanceID reports whether id is a valid dot-separated reverse-
// DNS identifier accepted by Linux D-Bus bus-name rules, macOS distributed
// notifications, and Windows mutex names.
func isValidSingleInstanceID(id string) bool {
	parts := strings.Split(id, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		if !((part[0] >= 'a' && part[0] <= 'z') || (part[0] >= 'A' && part[0] <= 'Z')) {
			return false
		}
		for i := 1; i < len(part); i++ {
			ch := part[i]
			if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-') {
				return false
			}
		}
	}
	return true
}

// singleInstanceSupported reports whether Wails v3's SingleInstance lock can
// initialize on the current host. On Linux, Wails v3 uses the D-Bus session
// bus and calls os.Exit(1) if no bus is reachable, so headless/minimal Linux
// environments without a session bus fall back gracefully to multi-process
// launch rather than crashing at startup.
func singleInstanceSupported() bool {
	if goruntime.GOOS != "linux" {
		return true
	}
	if !linuxSessionBusAvailable(os.Getenv, os.Stat, os.Getuid()) {
		logger.L.Warn("single-instance lock disabled: no Linux D-Bus session bus detected")
		return false
	}
	return true
}

func linuxSessionBusAvailable(getenv func(string) string, stat func(string) (os.FileInfo, error), uid int) bool {
	if strings.TrimSpace(getenv("DBUS_SESSION_BUS_ADDRESS")) != "" {
		return true
	}
	if xdg := strings.TrimSpace(getenv("XDG_RUNTIME_DIR")); xdg != "" {
		if _, err := stat(filepath.Join(xdg, "bus")); err == nil {
			return true
		}
	}
	if uid >= 0 {
		if _, err := stat(fmt.Sprintf("/run/user/%d/bus", uid)); err == nil {
			return true
		}
	}
	return false
}

// hasControlChars reports whether s contains NUL or ASCII control bytes.
func hasControlChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// hasURIScheme reports whether s looks like a URI rather than a local file
// path. Matches RFC 3986 hierarchical URIs containing "://" (e.g. "file://",
// "thaw://", "https://", "smb://") as well as non-hierarchical "file:",
// "javascript:", and "data:" URIs. Plain relative filenames containing a colon
// (e.g. "notes:v2.sql") and Windows drive paths ("C:\query.sql") are NOT
// misclassified as URI schemes.
func hasURIScheme(s string) bool {
	colon := strings.IndexByte(s, ':')
	if colon < 2 {
		return false
	}
	first := s[0]
	if !((first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z')) {
		return false
	}
	for i := 1; i < colon; i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.') {
			return false
		}
	}
	if strings.HasPrefix(s[colon:], "://") {
		return true
	}
	scheme := strings.ToLower(s[:colon])
	return scheme == "file" || scheme == "javascript" || scheme == "data"
}

// isUNCPath reports whether p is a Windows/SMB UNC network share path
// (`\\server\share` or `//server/share`). Rejecting UNC paths before os.Stat
// prevents untrusted second-instance arguments from triggering outbound SMB
// authentication (NTLM credential leakage) on Windows.
func isUNCPath(p string) bool {
	return strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//")
}

// decodeLocalFileURI converts a strictly local `file://` URI (empty host or
// "localhost") into a cleaned OS path. Remote hosts, userinfo, query strings,
// fragments, and control characters are rejected.
func decodeLocalFileURI(raw string) (string, bool) {
	return decodeLocalFileURIForOS(raw, goruntime.GOOS)
}

func decodeLocalFileURIForOS(raw, goos string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	if !strings.EqualFold(u.Scheme, "file") {
		return "", false
	}
	if u.User != nil {
		return "", false
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", false
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", false
	}
	p := u.Path
	if p == "" || hasControlChars(p) {
		return "", false
	}
	// On Windows, standard file URIs look like file:///C:/Users/alice/q.sql
	// where u.Path starts with "/C:/...". Strip the leading slash before the
	// drive letter ONLY on Windows so Unix does not turn "/C:/foo" into a
	// relative path.
	if goos == "windows" && len(p) >= 3 && p[0] == '/' &&
		((p[1] >= 'A' && p[1] <= 'Z') || (p[1] >= 'a' && p[1] <= 'z')) && p[2] == ':' {
		p = p[1:]
	}
	p = filepath.FromSlash(p)
	if isUNCPath(p) {
		return "", false
	}
	return p, true
}

// validateBaseDir verifies that workingDir is a safe, existing absolute
// directory suitable for resolving relative launch arguments or rooting a
// workspace window.
func validateBaseDir(workingDir string) (string, bool) {
	if workingDir == "" || len(workingDir) > maxLaunchPathLen || hasControlChars(workingDir) || isUNCPath(workingDir) {
		return "", false
	}
	if !filepath.IsAbs(workingDir) {
		return "", false
	}
	clean := filepath.Clean(workingDir)
	if isUNCPath(clean) {
		return "", false
	}
	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return "", false
	}
	return clean, true
}

// resolveLaunchPath validates and resolves a single raw file or directory
// candidate against baseDir (which may be "" when relative paths are not
// permitted). Returns (cleanAbsPath, isDir, ok).
func resolveLaunchPath(raw, baseDir string) (string, bool, bool) {
	if raw == "" || len(raw) > maxLaunchPathLen || hasControlChars(raw) {
		return "", false, false
	}

	candidate := raw
	if hasURIScheme(candidate) {
		scheme := strings.ToLower(candidate[:strings.IndexByte(candidate, ':')])
		if scheme == "file" {
			decoded, ok := decodeLocalFileURI(candidate)
			if !ok {
				logger.L.Warn("ignoring invalid or remote file URI in launch args")
				return "", false, false
			}
			candidate = decoded
		} else {
			// Unknown URI schemes (and thaw:// when passed to path-only callers
			// like --workdir or ApplicationOpenedWithFile) are ignored
			// fail-closed and never treated as relative filesystem paths.
			logger.L.Info("ignoring URI argument in launch args", "scheme", scheme)
			return "", false, false
		}
	}

	if isUNCPath(candidate) {
		logger.L.Warn("ignoring UNC network path in launch args")
		return "", false, false
	}

	if !filepath.IsAbs(candidate) {
		if baseDir == "" {
			return "", false, false
		}
		candidate = filepath.Join(baseDir, candidate)
	}

	abs, err := filepath.Abs(candidate)
	if err != nil {
		return "", false, false
	}
	clean := filepath.Clean(abs)
	if len(clean) > maxLaunchPathLen || hasControlChars(clean) || isUNCPath(clean) {
		return "", false, false
	}

	info, err := os.Stat(clean)
	if err != nil {
		logger.L.Warn("ignoring inaccessible launch path", "path", clean, "err", err)
		return "", false, false
	}
	if info.IsDir() {
		return clean, true, true
	}
	if !info.Mode().IsRegular() {
		// Reject FIFOs, device nodes, and sockets so reads can never hang or
		// consume infinite streams. File-size limits are enforced uniformly on
		// the opened FD by filesystem.ReadFile (64 MiB), which surfaces a clear
		// error toast to the user instead of silently dropping oversized files.
		logger.L.Warn("ignoring non-regular file in launch args", "path", clean, "mode", info.Mode().String())
		return "", false, false
	}
	return clean, false, true
}

// parseLaunchArgs extracts validated directory and regular-file targets from
// rawArgs (which MUST NOT include argv[0]). Unknown flags (including macOS
// `-psn_*` process serial numbers) are ignored fail-closed, and both raw arg
// count and accepted target count are strictly bounded.
func parseLaunchArgs(rawArgs []string, workingDir string) launchRequest {
	var req launchRequest
	if len(rawArgs) == 0 {
		return req
	}
	if len(rawArgs) > maxLaunchArgs {
		logger.L.Warn("truncating excessive launch argument list", "count", len(rawArgs), "limit", maxLaunchArgs)
		rawArgs = rawArgs[:maxLaunchArgs]
	}

	baseDir, _ := validateBaseDir(workingDir)
	seenFiles := make(map[string]struct{})
	seenDirs := make(map[string]struct{})
	seenDeepLinks := make(map[string]struct{})
	total := 0
	endOfFlags := false

	addDir := func(raw string) {
		if total >= maxLaunchTargets {
			return
		}
		clean, isDir, ok := resolveLaunchPath(raw, baseDir)
		if !ok || !isDir {
			return
		}
		if _, dup := seenDirs[clean]; dup {
			return
		}
		seenDirs[clean] = struct{}{}
		req.dirs = append(req.dirs, clean)
		total++
	}

	addAny := func(raw string) {
		if total >= maxLaunchTargets {
			return
		}
		// Route thaw:// deep links exclusively through the fail-closed parser
		// and NEVER pass them to resolveLaunchPath / os.Stat.
		if hasURIScheme(raw) {
			scheme := strings.ToLower(raw[:strings.IndexByte(raw, ':')])
			if scheme == DeepLinkScheme {
				action, err := ParseDeepLink(raw)
				if err != nil {
					logger.L.Warn("ignoring invalid thaw:// deep link in launch args", "err", err)
					return
				}
				key := deepLinkKey(action)
				if _, dup := seenDeepLinks[key]; dup {
					return
				}
				seenDeepLinks[key] = struct{}{}
				req.deepLinks = append(req.deepLinks, action)
				total++
				return
			}
		}
		clean, isDir, ok := resolveLaunchPath(raw, baseDir)
		if !ok {
			return
		}
		if isDir {
			if _, dup := seenDirs[clean]; dup {
				return
			}
			seenDirs[clean] = struct{}{}
			req.dirs = append(req.dirs, clean)
			total++
			return
		}
		if _, dup := seenFiles[clean]; dup {
			return
		}
		seenFiles[clean] = struct{}{}
		req.files = append(req.files, clean)
		total++
	}

	for i := 0; i < len(rawArgs) && total < maxLaunchTargets; i++ {
		arg := rawArgs[i]
		if arg == "" {
			continue
		}
		if !endOfFlags {
			if arg == "--" {
				endOfFlags = true
				continue
			}
			if dir, ok := strings.CutPrefix(arg, "--workdir="); ok {
				addDir(dir)
				continue
			}
			if arg == "--workdir" {
				if i+1 < len(rawArgs) && !strings.HasPrefix(rawArgs[i+1], "-") {
					i++
					addDir(rawArgs[i])
				}
				continue
			}
			// Ignore macOS LaunchServices -psn_* and any unrecognized flag
			// (fail-closed: a second instance cannot inject arbitrary flags).
			if strings.HasPrefix(arg, "-") {
				continue
			}
		}
		addAny(arg)
	}

	return req
}

// prepareColdLaunch parses cold-start CLI arguments (full os.Args including
// argv[0]) for the primary instance. Validated directories root the main window
// (first directory) and queue any additional directories for folder windows;
// regular files are held until startup opens any extra folder windows so each
// file routes to its matching workspace window instead of being stolen by main.
func (a *App) prepareColdLaunch(args []string, workingDir string) {
	if len(args) <= 1 {
		return
	}
	req := parseLaunchArgs(args[1:], workingDir)
	if len(req.files) > 0 {
		a.coldLaunchFiles = append([]string(nil), req.files...)
	}
	if len(req.deepLinks) > 0 {
		a.coldLaunchDeepLinks = append([]DeepLinkAction(nil), req.deepLinks...)
		// On Windows and Linux, Wails v3's run() also emits
		// events.Common.ApplicationLaunchedWithUrl when len(os.Args) == 2 and
		// os.Args[1] contains "://". Record a one-shot suppression token so
		// handleOSOpenURL does not dispatch the same cold-launch URL twice.
		if goruntime.GOOS != "darwin" && len(args) == 2 && strings.Contains(args[1], "://") && a.launch != nil {
			a.launch.markColdLaunchURL(args[1])
		}
	}
	if len(req.dirs) == 0 {
		// If an invalid --workdir= was passed on the command line (e.g. UNC
		// path or nonexistent directory), clear workdirOverridden on both App
		// and WindowManager so MainWindowID does not remain stuck in override
		// mode.
		if workdirOverrideArg() != "" {
			a.workdirOverridden = false
			if a.windowMgr != nil {
				a.windowMgr.setWorkdirOverridden(MainWindowID, false)
			}
		}
		return
	}

	a.coldLaunchDir = req.dirs[0]
	a.workdirOverridden = true
	if a.windowMgr != nil {
		a.windowMgr.registerWindow(MainWindowID, WindowModeMain, MainWindowID, "Thaw — "+filepath.Base(req.dirs[0]), req.dirs[0], true)
	}
	if len(req.dirs) > 1 {
		a.coldLaunchExtraDirs = append([]string(nil), req.dirs[1:]...)
	}
}

// enqueueColdLaunchMainFiles queues cold-launch regular files (when no extra
// cold-launch folder windows need to be opened) and any cold-launch deep links
// in memory during startup(). Performs zero native window / Focus / Show calls
// so Linux GTK4 cannot deadlock before gtk_application's activate callback runs.
func (a *App) enqueueColdLaunchMainFiles() {
	if a.launch == nil {
		return
	}
	if len(a.coldLaunchDeepLinks) > 0 {
		links := a.coldLaunchDeepLinks
		a.coldLaunchDeepLinks = nil
		for _, dl := range links {
			a.launch.enqueueDeepLink(dl)
		}
	}
	if len(a.coldLaunchExtraDirs) > 0 || len(a.coldLaunchFiles) == 0 {
		return
	}
	files := a.coldLaunchFiles
	a.coldLaunchFiles = nil
	for _, f := range files {
		a.launch.enqueueForWindow(MainWindowID, f)
	}
}

// finishColdLaunch opens any secondary directories passed on cold launch and
// then routes any remaining cold-launch regular files to their matching
// workspace window (so `thaw /dir1 /dir2 /dir2/b.sql` places b.sql into dir2's
// window, not main) without prematurely calling Focus() on booting windows.
// Must run only after the native UI loop is active (MainWindowID
// WindowRuntimeReady) or in unit tests with a mock windowFactory.
func (a *App) finishColdLaunch() {
	if a.windowMgr != nil && len(a.coldLaunchExtraDirs) > 0 {
		dirs := a.coldLaunchExtraDirs
		a.coldLaunchExtraDirs = nil
		for _, dir := range dirs {
			if _, err := a.windowMgr.openFolderInNewWindow(dir); err != nil {
				logger.L.Warn("failed to open cold-launch folder window", "dir", dir, "err", err)
			}
		}
	}
	if len(a.coldLaunchFiles) > 0 {
		files := a.coldLaunchFiles
		a.coldLaunchFiles = nil
		for _, f := range files {
			a.openExternalFile(f)
		}
	}
}

// onMainWindowRuntimeReady runs once after MainWindowID's WindowRuntimeReady
// event (when the OS run loop — including GTK4 activate — is guaranteed live).
// It opens any secondary cold-launch folder windows, routes remaining
// cold-launch files, and starts draining any buffered second-instance launches.
func (a *App) onMainWindowRuntimeReady() {
	a.finishColdLaunch()
	a.markRuntimeInitialized()
	if a.trayCtrl != nil {
		a.trayCtrl.onRuntimeReady()
	}
}

// markRuntimeInitialized starts draining any second-instance launches buffered
// while application.New() and main-window creation were still completing.
func (a *App) markRuntimeInitialized() {
	if a.launch == nil {
		return
	}
	if a.launch.markRuntimeReady() {
		go a.drainSecondInstances()
	}
}

// handleSecondInstance is the Wails SingleInstance callback entry point. It
// enqueues the launch onto an ordered, bounded background worker and returns
// immediately so Wails's cap-1 secondInstanceBuffer reader goroutine is never
// blocked in InvokeSync while the OS UI thread sends subsequent launches.
func (a *App) handleSecondInstance(args []string, workingDir string) {
	if a.launch == nil {
		a.dispatchSecondInstance(args, workingDir)
		return
	}
	if a.launch.enqueueSecondLaunch(args, workingDir) {
		go a.drainSecondInstances()
	}
}

func (a *App) drainSecondInstances() {
	for {
		ev, ok := a.launch.popNextSecondLaunch()
		if !ok {
			return
		}
		a.dispatchSecondInstance(ev.args, ev.workingDir)
	}
}

func (a *App) dispatchSecondInstance(args []string, workingDir string) {
	var rawArgs []string
	if len(args) > 1 {
		rawArgs = args[1:]
	}
	req := parseLaunchArgs(rawArgs, workingDir)
	logger.L.Info("second instance launch received", "files", len(req.files), "dirs", len(req.dirs), "deepLinks", len(req.deepLinks))

	a.showApp()

	if len(req.dirs) == 0 && len(req.files) == 0 && len(req.deepLinks) == 0 {
		if a.windowMgr != nil {
			a.windowMgr.focusActiveWindow()
		}
		return
	}

	for _, dir := range req.dirs {
		if a.windowMgr == nil {
			break
		}
		if _, err := a.windowMgr.openFolderInNewWindow(dir); err != nil {
			logger.L.Warn("failed to open directory from second instance", "dir", dir, "err", err)
		}
	}

	for _, file := range req.files {
		a.openExternalFile(file)
	}

	for _, dl := range req.deepLinks {
		a.openDeepLink(dl)
	}
}

// handleOSOpenPath processes a single file or directory path delivered by the
// OS (e.g. macOS ApplicationOpenedWithFile when double-clicking a .sql/.ipynb
// file or dropping a folder onto the Dock icon).
func (a *App) handleOSOpenPath(rawPath string) {
	clean, isDir, ok := resolveLaunchPath(rawPath, "")
	if !ok {
		return
	}
	logger.L.Info("OS open-path event received", "path", clean, "isDir", isDir)

	a.showApp()

	if isDir {
		if a.windowMgr != nil {
			if _, err := a.windowMgr.openFolderInNewWindow(clean); err != nil {
				logger.L.Warn("failed to open directory from OS event", "dir", clean, "err", err)
			}
		}
		return
	}

	a.openExternalFile(clean)
}

// openExternalFile dispatches a validated regular file path to the best open
// workspace window, or queues it per-window / unassigned when no ready
// workspace window can receive it immediately. Retries once if the chosen
// window closes mid-dispatch so files are never dropped or stranded.
func (a *App) openExternalFile(cleanPath string) {
	if a.launch == nil {
		return
	}
	for attempt := 0; attempt < 2; attempt++ {
		var targetID string
		if a.windowMgr != nil {
			targetID = a.windowMgr.workspaceWindowForPath(cleanPath)
		}
		if a.launch.tryMarkForLiveDispatch(targetID, cleanPath) {
			if a.emitToWindow(targetID, "app:open-file", OpenFilePayload{Path: cleanPath}) {
				if a.windowMgr != nil {
					a.windowMgr.focusWindow(targetID)
				}
				return
			}
			// Target window closed between readiness check and emitToWindow;
			// clear its readiness, preserve any other orphaned files, and retry
			// against any surviving workspace.
			for _, p := range a.launch.markWindowClosed(targetID) {
				if p != cleanPath {
					a.launch.enqueueForWindow("", p)
				}
			}
			continue
		}

		// Target window is booting (or no workspace window is open yet — in
		// which case tryMarkForLiveDispatch already queued cleanPath into
		// pendingUnassigned). If targetID closed right as we queued into
		// pendingByWindow[targetID], re-check liveness and reroute.
		if targetID != "" && a.windowMgr != nil && !a.windowMgr.hasWorkspaceWindow(targetID) {
			for _, p := range a.launch.markWindowClosed(targetID) {
				if p != cleanPath {
					a.launch.enqueueForWindow("", p)
				}
			}
			continue
		}

		if a.windowMgr != nil && targetID != "" && a.launch.isRuntimeReady() {
			a.windowMgr.focusWindow(targetID)
		}
		return
	}
	a.launch.enqueueForWindow("", cleanPath)
}

// onWindowClosed cleans up per-window launch state when windowID closes,
// rerouting any undelivered pending files to a surviving workspace window
// unless the application is shutting down.
func (a *App) onWindowClosed(windowID string) {
	if a.launch == nil {
		return
	}
	orphaned := a.launch.markWindowClosed(windowID)
	if a.windowMgr != nil && a.windowMgr.quitting.Load() {
		return
	}
	for _, p := range orphaned {
		a.openExternalFile(p)
	}
}

// ConsumePendingOpenFiles marks windowID as ready to receive "app:open-file"
// events and atomically drains any file paths queued for windowID (plus any
// unassigned cold-launch files). Always returns a non-nil slice.
func (a *App) ConsumePendingOpenFiles(windowID string) []string {
	if a.launch == nil {
		return []string{}
	}
	return a.launch.markReadyAndDrain(windowID)
}

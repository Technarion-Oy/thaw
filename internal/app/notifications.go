// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"thaw/internal/config"
	"thaw/internal/logger"
)

// WorkKind identifies the class of long-running operation reported by
// workNotifier and forwarded in notification:activate click events.
type WorkKind string

const (
	WorkKindQuery     WorkKind = "query"
	WorkKindNotebook  WorkKind = "notebook"
	WorkKindMigration WorkKind = "migration"
	WorkKindDDLExport WorkKind = "ddl-export"
	WorkKindBackup    WorkKind = "backup"
	WorkKindSnowpark  WorkKind = "snowpark"
)

// Notification permission states surfaced by GetNotificationStatus.
const (
	NotificationPermGranted       = "granted"
	NotificationPermDenied        = "denied"
	NotificationPermNotDetermined = "not_determined"
	NotificationPermUnavailable   = "unavailable"
)

// workNotificationCategoryID is the registered OS notification category for
// completed/failed long-running operations.
const workNotificationCategoryID = "thaw.work.completed"

// workNotificationActionOpen is the interactive button action ID attached to
// work-completion notifications.
const workNotificationActionOpen = "open"

// defaultNotificationActionID matches Wails v3's notifications.DefaultActionIdentifier
// without importing the Wails notifications package into non-shell files.
const defaultNotificationActionID = "DEFAULT_ACTION"

// maxPendingNotificationTargets bounds the in-memory notification click-target
// map so long-running sessions never leak memory if notifications are ignored.
const maxPendingNotificationTargets = 64

// NotificationActivatePayload is emitted as the "notification:activate" event
// to the owning window when the user clicks a native notification.
type NotificationActivatePayload struct {
	Kind  string `json:"kind"`
	TabID string `json:"tabId,omitempty"`
}

// NotificationStatus describes the live OS notification and dock-badge
// capability and authorization state for the Notifications settings UI.
type NotificationStatus struct {
	Available          bool   `json:"available"`
	Permission         string `json:"permission"`
	UnavailableReason  string `json:"unavailableReason"`
	DockBadgeSupported bool   `json:"dockBadgeSupported"`
}

// osNotificationOpts is the Wails-free notification payload passed from
// workNotifier to the runtime.go osNotifier adapter.
type osNotificationOpts struct {
	ID         string
	Title      string
	Body       string
	CategoryID string
	Data       map[string]any
}

// osNotifier abstracts Wails v3's notifications.NotificationService so
// notifications.go stays outside the Wails shell-import set and fully
// unit-testable under -race.
type osNotifier interface {
	CheckAuthorization() (bool, error)
	RequestAuthorization() (bool, error)
	Send(opts osNotificationOpts) error
	Shutdown() error
}

// dockBadger abstracts Wails v3's dock.DockService for the optional macOS Dock
// icon badge.
type dockBadger interface {
	SetBadge(label string) error
	RemoveBadge() error
	Shutdown() error
}

// WorkMeta describes a tracked long-running operation when it begins.
type WorkMeta struct {
	Kind     WorkKind
	WindowID string // owning window ID (captured at start; refined via TabID on finish)
	TabID    string // SQL or notebook tab ID when applicable
	// Label overrides the default subject phrase in notification titles, e.g.
	// "Migration analysis", "Backup restore", "Snowpark package install".
	Label string
}

// WorkOutcome captures the terminal state of a tracked operation.
type WorkOutcome struct {
	Err      error
	Canceled bool
	// Summary is an optional sanitized detail fragment appended to the body,
	// e.g. "(1,234 rows)" or "(3 databases)". Must never contain raw SQL or
	// sensitive user data because OS notifications can appear on lock screens.
	Summary string
	// FailureSummary overrides the default "Failed after <dur>" body when an
	// operation finishes with partial failures (e.g. "2 of 5 objects failed").
	FailureSummary string
	// Failed explicitly marks a failure even when Err is nil (e.g. migration
	// or DDL export results with per-item errors, or notebook cell errors).
	Failed bool
}

type pendingNotificationTarget struct {
	windowID string
	payload  NotificationActivatePayload
}

// workNotifier coordinates long-running operation tracking, OS desktop
// notifications, click-to-focus routing, and the optional macOS Dock badge.
//
// Lock ordering invariant: OS/runtime calls (osNotifier.*, dockBadger.*,
// WindowManager.isWindowFocused, WindowManager.focusWindow, App.showApp,
// App.emitToWindow) MUST NEVER be invoked while holding mu. Dock badge updates
// are dispatched asynchronously to a dedicated worker goroutine so main-thread
// callbacks (WindowFocus, ServiceShutdown) never deadlock against macOS
// dispatch_sync(main_queue).
type workNotifier struct {
	app *App

	// permMu serializes OS authorization checks/requests so concurrent
	// completions never trigger overlapping system permission prompts.
	permMu sync.Mutex

	mu                sync.Mutex
	cfg               config.NotificationConfig
	osNotif           osNotifier
	unavailableReason string
	dock              dockBadger
	nowFn             func() time.Time

	running        int
	unseenByWindow map[string]int
	focusGen       map[string]uint64

	pendingOrder []string
	pending      map[string]pendingNotificationTarget

	permRequested bool
	permDenied    bool

	badgeCh      chan struct{}
	badgeStopCh  chan struct{}
	badgeStarted bool
	badgeDone    chan struct{}
	shutdownDone bool

	nextNotifSeq atomic.Uint64
	// deliverWg tracks in-flight async notification deliveries for tests.
	deliverWg sync.WaitGroup
}

func newWorkNotifier(app *App) *workNotifier {
	return &workNotifier{
		app:            app,
		cfg:            config.DefaultNotificationConfig(),
		nowFn:          time.Now,
		unseenByWindow: make(map[string]int),
		focusGen:       make(map[string]uint64),
		pending:        make(map[string]pendingNotificationTarget),
		badgeCh:        make(chan struct{}, 1),
		badgeStopCh:    make(chan struct{}),
	}
}

// configure attaches the platform notification and dock backends and applies
// initial persisted configuration. Safe to call once during startup (or in
// tests with fake backends).
func (w *workNotifier) configure(cfg config.NotificationConfig, notif osNotifier, unavailableReason string, dock dockBadger) {
	w.mu.Lock()
	w.cfg = config.NotificationConfigWithDefaults(cfg)
	w.osNotif = notif
	w.unavailableReason = unavailableReason
	w.dock = dock
	startWorker := dock != nil && !w.badgeStarted && !w.shutdownDone
	if startWorker {
		w.badgeStarted = true
		w.badgeDone = make(chan struct{})
	}
	w.mu.Unlock()

	if startWorker {
		go w.badgeWorker()
	}
	w.signalBadgeRefresh()
}

// applyConfig updates runtime notification preferences and refreshes the dock
// badge immediately (removing it if the user just turned it off).
func (w *workNotifier) applyConfig(cfg config.NotificationConfig) {
	w.mu.Lock()
	w.cfg = config.NotificationConfigWithDefaults(cfg)
	w.mu.Unlock()
	w.signalBadgeRefresh()
}

func (w *workNotifier) now() time.Time {
	w.mu.Lock()
	fn := w.nowFn
	w.mu.Unlock()
	if fn != nil {
		return fn()
	}
	return time.Now()
}

func (w *workNotifier) signalBadgeRefresh() {
	select {
	case w.badgeCh <- struct{}{}:
	default:
	}
}

func (w *workNotifier) desiredBadge() (dock dockBadger, label string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dock == nil || !w.cfg.DockBadgeEnabled {
		return w.dock, ""
	}
	total := w.running
	for _, n := range w.unseenByWindow {
		total += n
	}
	if total <= 0 {
		return w.dock, ""
	}
	if total > 99 {
		return w.dock, "99+"
	}
	return w.dock, strconv.Itoa(total)
}

func (w *workNotifier) badgeWorker() {
	defer close(w.badgeDone)
	var lastApplied string
	apply := func() {
		dock, desired := w.desiredBadge()
		if dock == nil || desired == lastApplied {
			return
		}
		var err error
		if desired == "" {
			err = dock.RemoveBadge()
		} else {
			err = dock.SetBadge(desired)
		}
		if err != nil {
			logger.L.Debug("dock badge update failed", "label", desired, "err", err)
			return
		}
		lastApplied = desired
	}

	for {
		select {
		case <-w.badgeStopCh:
			return
		case <-w.badgeCh:
			apply()
		}
	}
}

// Shutdown stops the background badge worker and tears down the OS backends.
// Deliberately does NOT call dock.RemoveBadge() synchronously because Wails v3
// invokes ServiceShutdown on the macOS AppKit main thread and dock_darwin's
// setBadge uses dispatch_sync(main_queue), which would deadlock. macOS clears
// the process's Dock badge automatically when the process exits.
func (w *workNotifier) Shutdown() {
	w.mu.Lock()
	if w.shutdownDone {
		w.mu.Unlock()
		return
	}
	w.shutdownDone = true
	notif := w.osNotif
	dock := w.dock
	w.osNotif = nil
	w.dock = nil
	close(w.badgeStopCh)
	w.mu.Unlock()

	if notif != nil {
		if err := notif.Shutdown(); err != nil {
			logger.L.Debug("notifications shutdown error", "err", err)
		}
	}
	if dock != nil {
		if err := dock.Shutdown(); err != nil {
			logger.L.Debug("dock service shutdown error", "err", err)
		}
	}
}

// workHandle tracks a single in-flight long-running operation. Finish is
// idempotent (guarded by sync.Once) so calling it from both a cancellation path
// and a defer/goroutine cleanup can never double-decrement or double-notify.
type workHandle struct {
	notifier *workNotifier
	meta     WorkMeta
	started  time.Time
	once     sync.Once
}

// Begin registers a new long-running operation, incrementing the active count
// for the macOS Dock badge and capturing the start timestamp. Safe to call on a
// nil receiver (returns a no-op handle).
func (w *workNotifier) Begin(meta WorkMeta) *workHandle {
	if w == nil {
		return &workHandle{}
	}
	if meta.WindowID == "" && w.app != nil && w.app.windowMgr != nil {
		if meta.TabID != "" {
			meta.WindowID = w.app.windowMgr.ownerOfTab(meta.TabID)
		}
		if meta.WindowID == "" {
			meta.WindowID = w.app.windowMgr.activeWorkspaceWindowID()
		}
	}
	meta.WindowID = normalizeWindowID(meta.WindowID)

	h := &workHandle{
		notifier: w,
		meta:     meta,
		started:  w.now(),
	}

	w.mu.Lock()
	w.running++
	w.mu.Unlock()
	w.signalBadgeRefresh()

	return h
}

// Finish marks the tracked operation complete. If the operation was not
// user-canceled, lasted at least the configured threshold, and its owning
// window is unfocused, Finish increments that window's unseen badge count and
// dispatches a native OS notification asynchronously.
func (h *workHandle) Finish(outcome WorkOutcome) {
	if h == nil || h.notifier == nil {
		return
	}
	h.once.Do(func() {
		h.notifier.finish(h.meta, h.started, outcome)
	})
}

func (w *workNotifier) resolveOwnerWindow(meta WorkMeta) string {
	if meta.TabID != "" && w.app != nil && w.app.windowMgr != nil {
		if owner := w.app.windowMgr.ownerOfTab(meta.TabID); owner != "" {
			return owner
		}
	}
	return normalizeWindowID(meta.WindowID)
}

func (w *workNotifier) isWindowFocused(windowID string) bool {
	if w.app == nil || w.app.windowMgr == nil {
		return false
	}
	return w.app.windowMgr.isWindowFocused(windowID)
}

func (w *workNotifier) finish(meta WorkMeta, started time.Time, outcome WorkOutcome) {
	winID := w.resolveOwnerWindow(meta)
	elapsed := w.now().Sub(started)
	if elapsed < 0 {
		elapsed = 0
	}
	canceled := outcome.Canceled || errors.Is(outcome.Err, context.Canceled)

	// Decrement running count and snapshot the window's focus generation BEFORE
	// querying the OS focus state outside the lock. If a WindowFocus event
	// arrives while we query the OS, focusGen[winID] will advance and prevent
	// a spurious unseen increment or notification.
	w.mu.Lock()
	if w.running > 0 {
		w.running--
	}
	gen := w.focusGen[winID]
	cfg := w.cfg
	shutdown := w.shutdownDone
	w.mu.Unlock()

	if canceled || shutdown {
		w.signalBadgeRefresh()
		return
	}

	threshold := time.Duration(cfg.ThresholdSeconds) * time.Second
	if elapsed < threshold {
		w.signalBadgeRefresh()
		return
	}

	// Query live OS focus state strictly outside w.mu.
	if w.isWindowFocused(winID) {
		w.signalBadgeRefresh()
		return
	}

	var toSend *osNotificationOpts
	w.mu.Lock()
	// Re-check focus generation and shutdown after re-acquiring the lock to
	// eliminate the focus/completion TOCTOU race.
	if w.shutdownDone || w.focusGen[winID] != gen {
		w.mu.Unlock()
		w.signalBadgeRefresh()
		return
	}
	w.unseenByWindow[winID]++

	if w.cfg.Enabled && w.osNotif != nil {
		id := fmt.Sprintf("thaw-work-%d", w.nextNotifSeq.Add(1))
		title, body := formatWorkNotification(meta, outcome, elapsed)
		payload := NotificationActivatePayload{
			Kind:  string(meta.Kind),
			TabID: meta.TabID,
		}
		w.recordPendingLocked(id, pendingNotificationTarget{
			windowID: winID,
			payload:  payload,
		})
		data := map[string]any{
			"windowId": winID,
			"kind":     payload.Kind,
		}
		if payload.TabID != "" {
			data["tabId"] = payload.TabID
		}
		opts := osNotificationOpts{
			ID:         id,
			Title:      title,
			Body:       body,
			CategoryID: workNotificationCategoryID,
			Data:       data,
		}
		toSend = &opts
	}
	w.mu.Unlock()

	w.signalBadgeRefresh()

	if toSend != nil {
		w.deliverWg.Add(1)
		go func(opts osNotificationOpts) {
			defer w.deliverWg.Done()
			w.deliverNotification(opts)
		}(*toSend)
	}
}

func (w *workNotifier) recordPendingLocked(id string, target pendingNotificationTarget) {
	if _, exists := w.pending[id]; !exists {
		w.pendingOrder = append(w.pendingOrder, id)
		for len(w.pendingOrder) > maxPendingNotificationTargets {
			oldest := w.pendingOrder[0]
			w.pendingOrder = w.pendingOrder[1:]
			delete(w.pending, oldest)
		}
	}
	w.pending[id] = target
}

func (w *workNotifier) takePendingTarget(id string, userInfo map[string]any) (pendingNotificationTarget, bool) {
	w.mu.Lock()
	target, ok := w.pending[id]
	if ok {
		delete(w.pending, id)
	}
	w.mu.Unlock()
	if ok {
		return target, true
	}
	if userInfo == nil {
		return pendingNotificationTarget{}, false
	}
	winID, _ := userInfo["windowId"].(string)
	kind, _ := userInfo["kind"].(string)
	tabID, _ := userInfo["tabId"].(string)
	if winID == "" && kind == "" && tabID == "" {
		return pendingNotificationTarget{}, false
	}
	return pendingNotificationTarget{
		windowID: winID,
		payload: NotificationActivatePayload{
			Kind:  kind,
			TabID: tabID,
		},
	}, true
}

// deliverNotification checks/requests OS notification authorization lazily and
// sends the notification. Never blocks IPC callers (always runs in a goroutine).
func (w *workNotifier) deliverNotification(opts osNotificationOpts) {
	w.permMu.Lock()
	defer w.permMu.Unlock()

	w.mu.Lock()
	notif := w.osNotif
	denied := w.permDenied
	requested := w.permRequested
	w.mu.Unlock()

	if notif == nil {
		return
	}

	authorized, err := notif.CheckAuthorization()
	if err != nil {
		logger.L.Debug("notification authorization check failed", "err", err)
		return
	}
	if !authorized {
		if denied || requested {
			// Permission was already denied by the user in this session; stay
			// silent instead of re-prompting on every background completion.
			return
		}
		granted, reqErr := notif.RequestAuthorization()
		w.mu.Lock()
		w.permRequested = true
		w.permDenied = !granted
		w.mu.Unlock()
		if reqErr != nil {
			logger.L.Debug("notification authorization request failed", "err", reqErr)
			return
		}
		if !granted {
			logger.L.Info("desktop notification permission denied by user")
			return
		}
	} else if denied {
		// User re-enabled notifications in OS System Settings.
		w.mu.Lock()
		w.permDenied = false
		w.mu.Unlock()
	}

	if err := notif.Send(opts); err != nil {
		logger.L.Debug("desktop notification delivery failed", "id", opts.ID, "err", err)
	}
}

// OnWindowFocused advances windowID's focus generation and clears its unseen
// completion count, refreshing the macOS Dock badge asynchronously.
func (w *workNotifier) OnWindowFocused(windowID string) {
	if w == nil {
		return
	}
	windowID = normalizeWindowID(windowID)
	w.mu.Lock()
	w.focusGen[windowID]++
	_, hadUnseen := w.unseenByWindow[windowID]
	delete(w.unseenByWindow, windowID)
	w.mu.Unlock()
	if hadUnseen {
		w.signalBadgeRefresh()
	}
}

// OnWindowClosed drops any unseen completion count belonging to a closed window.
func (w *workNotifier) OnWindowClosed(windowID string) {
	if w == nil {
		return
	}
	windowID = normalizeWindowID(windowID)
	w.mu.Lock()
	_, hadUnseen := w.unseenByWindow[windowID]
	delete(w.unseenByWindow, windowID)
	delete(w.focusGen, windowID)
	w.mu.Unlock()
	if hadUnseen {
		w.signalBadgeRefresh()
	}
}

// HandleNotificationResponse routes an OS notification click back to the owning
// window and emits "notification:activate" so the frontend activates the
// relevant tab or dialog.
func (w *workNotifier) HandleNotificationResponse(id, actionID string, userInfo map[string]any) {
	if w == nil || w.app == nil {
		return
	}
	// Ignore explicit dismissals (e.g. macOS UNNotificationDismissActionIdentifier).
	if actionID != "" && actionID != defaultNotificationActionID && actionID != workNotificationActionOpen {
		return
	}

	target, found := w.takePendingTarget(id, userInfo)

	winID := MainWindowID
	if w.app.windowMgr != nil {
		switch {
		case found && target.windowID != "" && w.app.windowMgr.hasWindow(target.windowID):
			winID = target.windowID
		case found && target.payload.TabID != "":
			if owner := w.app.windowMgr.ownerOfTab(target.payload.TabID); owner != "" {
				winID = owner
			} else {
				winID = w.app.windowMgr.activeWorkspaceWindowID()
			}
		default:
			winID = w.app.windowMgr.activeWorkspaceWindowID()
		}
	}

	w.app.showApp()
	if w.app.windowMgr != nil {
		w.app.windowMgr.focusWindow(winID)
	}
	w.OnWindowFocused(winID)

	if found && (target.payload.Kind != "" || target.payload.TabID != "") {
		w.app.emitToWindow(winID, "notification:activate", target.payload)
	}
}

// Status returns the current OS notification availability, permission state,
// and macOS Dock badge support.
func (w *workNotifier) Status() NotificationStatus {
	w.mu.Lock()
	notif := w.osNotif
	reason := w.unavailableReason
	dockSupported := w.dock != nil
	requested := w.permRequested
	denied := w.permDenied
	w.mu.Unlock()

	if notif == nil {
		return NotificationStatus{
			Available:          false,
			Permission:         NotificationPermUnavailable,
			UnavailableReason:  reason,
			DockBadgeSupported: dockSupported,
		}
	}

	authorized, err := notif.CheckAuthorization()
	if err != nil {
		return NotificationStatus{
			Available:          true,
			Permission:         NotificationPermNotDetermined,
			UnavailableReason:  err.Error(),
			DockBadgeSupported: dockSupported,
		}
	}
	if authorized {
		w.mu.Lock()
		w.permDenied = false
		w.mu.Unlock()
		return NotificationStatus{
			Available:          true,
			Permission:         NotificationPermGranted,
			DockBadgeSupported: dockSupported,
		}
	}
	perm := NotificationPermNotDetermined
	if requested || denied {
		perm = NotificationPermDenied
	}
	return NotificationStatus{
		Available:          true,
		Permission:         perm,
		DockBadgeSupported: dockSupported,
	}
}

// RequestPermission asks the OS for notification permission (prompting on
// macOS if not yet decided) and returns the updated NotificationStatus.
func (w *workNotifier) RequestPermission() (NotificationStatus, error) {
	w.permMu.Lock()
	defer w.permMu.Unlock()

	w.mu.Lock()
	notif := w.osNotif
	w.mu.Unlock()

	if notif == nil {
		return w.Status(), nil
	}
	granted, err := notif.RequestAuthorization()
	w.mu.Lock()
	w.permRequested = true
	w.permDenied = !granted
	w.mu.Unlock()
	if err != nil {
		return w.Status(), err
	}
	return w.Status(), nil
}

// SendTest sends an immediate sample desktop notification so users can verify
// OS delivery from the Notifications settings modal.
func (w *workNotifier) SendTest() error {
	w.permMu.Lock()
	defer w.permMu.Unlock()

	w.mu.Lock()
	notif := w.osNotif
	reason := w.unavailableReason
	w.mu.Unlock()

	if notif == nil {
		if reason != "" {
			return errors.New(reason)
		}
		return errors.New("desktop notifications are not available on this system")
	}

	authorized, err := notif.CheckAuthorization()
	if err != nil {
		return fmt.Errorf("failed to check notification permission: %w", err)
	}
	if !authorized {
		granted, reqErr := notif.RequestAuthorization()
		w.mu.Lock()
		w.permRequested = true
		w.permDenied = !granted
		w.mu.Unlock()
		if reqErr != nil {
			return fmt.Errorf("failed to request notification permission: %w", reqErr)
		}
		if !granted {
			return errors.New("notification permission is denied in OS settings")
		}
	}

	id := fmt.Sprintf("thaw-test-%d", w.nextNotifSeq.Add(1))
	return notif.Send(osNotificationOpts{
		ID:         id,
		Title:      "Thaw notifications enabled",
		Body:       "Long-running queries and tasks will notify you here when Thaw is in the background.",
		CategoryID: workNotificationCategoryID,
	})
}

// formatWorkNotification builds a lock-screen-safe (no raw SQL or sensitive
// data) title and body for a finished or failed operation.
func formatWorkNotification(meta WorkMeta, outcome WorkOutcome, elapsed time.Duration) (title, body string) {
	subject := strings.TrimSpace(meta.Label)
	if subject == "" {
		switch meta.Kind {
		case WorkKindQuery:
			subject = "Query"
		case WorkKindNotebook:
			subject = "Notebook cell"
		case WorkKindMigration:
			subject = "Schema migration"
		case WorkKindDDLExport:
			subject = "DDL export"
		case WorkKindBackup:
			subject = "Backup"
		case WorkKindSnowpark:
			subject = "Snowpark operation"
		default:
			subject = "Operation"
		}
	}

	dur := formatWorkDuration(elapsed)
	failed := outcome.Failed || outcome.Err != nil
	if failed {
		title = subject + " failed"
		if outcome.FailureSummary != "" {
			body = fmt.Sprintf("%s after %s", outcome.FailureSummary, dur)
		} else {
			body = fmt.Sprintf("Failed after %s", dur)
		}
		return title, body
	}

	title = subject + " completed"
	if outcome.Summary != "" {
		body = fmt.Sprintf("Finished in %s (%s)", dur, outcome.Summary)
	} else {
		body = fmt.Sprintf("Finished in %s", dur)
	}
	return title, body
}

// formatWorkDuration renders elapsed durations cleanly for notification bodies.
func formatWorkDuration(d time.Duration) string {
	if d < time.Second {
		return "<1s"
	}
	secs := int(d.Round(time.Second) / time.Second)
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	mins := secs / 60
	remSecs := secs % 60
	if mins < 60 {
		if remSecs == 0 {
			return fmt.Sprintf("%dm", mins)
		}
		return fmt.Sprintf("%dm %ds", mins, remSecs)
	}
	hours := mins / 60
	remMins := mins % 60
	if remMins == 0 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh %dm", hours, remMins)
}

// formatIntCommas formats a non-negative integer with thousands separators
// (e.g. 12345 -> "12,345") for readable notification summaries.
func formatIntCommas(n int) string {
	if n < 0 {
		return "-" + formatIntCommas(-n)
	}
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// ── SettingsService IPC bindings ─────────────────────────────────────────────

// GetNotificationConfig returns the persisted desktop notification and macOS
// Dock badge preferences (with defaults applied on first use).
func (s *SettingsService) GetNotificationConfig() config.NotificationConfig {
	cfg, err := config.Load()
	if err != nil {
		return config.DefaultNotificationConfig()
	}
	return config.NotificationConfigWithDefaults(cfg.Notifications)
}

// SaveNotificationConfig validates, persists, and immediately applies desktop
// notification and macOS Dock badge preferences.
func (s *SettingsService) SaveNotificationConfig(nc config.NotificationConfig) error {
	nc = config.ValidateNotificationConfig(nc)
	if err := config.Update(func(cfg *config.AppConfig) error {
		cfg.Notifications = nc
		return nil
	}); err != nil {
		return err
	}
	if s.app != nil && s.app.workNotifier != nil {
		s.app.workNotifier.applyConfig(nc)
	}
	return nil
}

// GetDefaultNotificationConfig returns the out-of-the-box notification settings
// (for the Notifications modal's "Reset to Defaults" button).
func (s *SettingsService) GetDefaultNotificationConfig() config.NotificationConfig {
	return config.DefaultNotificationConfig()
}

// GetNotificationStatus reports OS notification availability, current
// authorization status, and whether the macOS Dock badge is supported.
func (s *SettingsService) GetNotificationStatus() NotificationStatus {
	if s.app == nil || s.app.workNotifier == nil {
		return NotificationStatus{
			Available:  false,
			Permission: NotificationPermUnavailable,
		}
	}
	return s.app.workNotifier.Status()
}

// RequestNotificationPermission prompts the OS for notification permission (on
// macOS when not yet determined) and returns the updated NotificationStatus.
func (s *SettingsService) RequestNotificationPermission() (NotificationStatus, error) {
	if s.app == nil || s.app.workNotifier == nil {
		return NotificationStatus{
			Available:  false,
			Permission: NotificationPermUnavailable,
		}, nil
	}
	return s.app.workNotifier.RequestPermission()
}

// SendTestNotification dispatches a sample OS notification immediately so users
// can verify permission and banner delivery from Settings.
func (s *SettingsService) SendTestNotification() error {
	if s.app == nil || s.app.workNotifier == nil {
		return errors.New("desktop notifications are not initialized")
	}
	return s.app.workNotifier.SendTest()
}

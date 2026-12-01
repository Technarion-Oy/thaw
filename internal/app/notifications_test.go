// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"thaw/internal/config"
	"thaw/internal/migration"
)

type fakeOSNotifier struct {
	mu            sync.Mutex
	authorized    bool
	authErr       error
	requestGrant  bool
	requestErr    error
	checkCalls    int
	requestCalls  int
	sent          []osNotificationOpts
	sendErr       error
	shutdownCalls int
}

func (f *fakeOSNotifier) CheckAuthorization() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checkCalls++
	return f.authorized, f.authErr
}

func (f *fakeOSNotifier) RequestAuthorization() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requestCalls++
	if f.requestErr != nil {
		return false, f.requestErr
	}
	f.authorized = f.requestGrant
	return f.requestGrant, nil
}

func (f *fakeOSNotifier) Send(opts osNotificationOpts) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, opts)
	return nil
}

func (f *fakeOSNotifier) Shutdown() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shutdownCalls++
	return nil
}

func (f *fakeOSNotifier) sentCopy() []osNotificationOpts {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]osNotificationOpts, len(f.sent))
	copy(out, f.sent)
	return out
}

type fakeDockBadger struct {
	mu            sync.Mutex
	current       string
	history       []string
	shutdownCalls int
	changed       chan struct{}
}

func newFakeDockBadger() *fakeDockBadger {
	return &fakeDockBadger{changed: make(chan struct{}, 32)}
}

func (d *fakeDockBadger) SetBadge(label string) error {
	d.mu.Lock()
	d.current = label
	d.history = append(d.history, label)
	d.mu.Unlock()
	select {
	case d.changed <- struct{}{}:
	default:
	}
	return nil
}

func (d *fakeDockBadger) RemoveBadge() error {
	d.mu.Lock()
	d.current = ""
	d.history = append(d.history, "")
	d.mu.Unlock()
	select {
	case d.changed <- struct{}{}:
	default:
	}
	return nil
}

func (d *fakeDockBadger) Shutdown() error {
	d.mu.Lock()
	d.shutdownCalls++
	d.mu.Unlock()
	return nil
}

func (d *fakeDockBadger) badge() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.current
}

func waitForDockBadge(t *testing.T, d *fakeDockBadger, want string) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		if d.badge() == want {
			return
		}
		select {
		case <-d.changed:
		case <-deadline:
			t.Fatalf("timed out waiting for dock badge %q, current = %q", want, d.badge())
		}
	}
}

type mockNotifWindow struct {
	mu         sync.Mutex
	focused    bool
	focusCount int
	onIsFocus  func()
	events     []struct {
		name string
		data any
	}
}

func (m *mockNotifWindow) SetTitle(string)   {}
func (m *mockNotifWindow) Size() (int, int)  { return 1200, 800 }
func (m *mockNotifWindow) Position() (int, int) { return 0, 0 }
func (m *mockNotifWindow) IsMaximised() bool { return false }
func (m *mockNotifWindow) Close()            {}

func (m *mockNotifWindow) IsFocused() bool {
	m.mu.Lock()
	hook := m.onIsFocus
	focused := m.focused
	m.mu.Unlock()
	if hook != nil {
		hook()
	}
	return focused
}

func (m *mockNotifWindow) Focus() {
	m.mu.Lock()
	m.focused = true
	m.focusCount++
	m.mu.Unlock()
}

func (m *mockNotifWindow) dispatchEvent(name string, data any) {
	m.mu.Lock()
	m.events = append(m.events, struct {
		name string
		data any
	}{name: name, data: data})
	m.mu.Unlock()
}

func (m *mockNotifWindow) setFocused(v bool) {
	m.mu.Lock()
	m.focused = v
	m.mu.Unlock()
}

func newTestWorkNotifier(t *testing.T, cfg config.NotificationConfig) (*App, *workNotifier, *fakeOSNotifier, *fakeDockBadger, *mockNotifWindow, *time.Time) {
	t.Helper()
	app := NewApp("", "")
	mainWin := &mockNotifWindow{focused: false}
	app.windowMgr.attachNative(MainWindowID, mainWin)

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	wn := app.workNotifier
	wn.nowFn = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	notif := &fakeOSNotifier{authorized: true, requestGrant: true}
	dock := newFakeDockBadger()
	wn.configure(cfg, notif, "", dock)
	t.Cleanup(func() {
		wn.Shutdown()
	})
	return app, wn, notif, dock, mainWin, &now
}

func TestWorkNotifierGatingRules(t *testing.T) {
	cfg := config.NotificationConfig{
		Initialized:      true,
		Enabled:          true,
		ThresholdSeconds: 10,
		DockBadgeEnabled: true,
	}
	_, wn, notif, dock, mainWin, now := newTestWorkNotifier(t, cfg)

	// 1. Focused window: never notifies, never increments unseen.
	mainWin.setFocused(true)
	h1 := wn.Begin(WorkMeta{Kind: WorkKindQuery, WindowID: MainWindowID, TabID: "tab-1"})
	waitForDockBadge(t, dock, "1")
	*now = now.Add(25 * time.Second)
	h1.Finish(WorkOutcome{Summary: "42 rows"})
	wn.deliverWg.Wait()
	waitForDockBadge(t, dock, "")
	if got := len(notif.sentCopy()); got != 0 {
		t.Fatalf("focused window sent %d notifications, want 0", got)
	}

	// 2. Unfocused but below duration threshold: never notifies, no unseen badge.
	mainWin.setFocused(false)
	h2 := wn.Begin(WorkMeta{Kind: WorkKindQuery, WindowID: MainWindowID, TabID: "tab-1"})
	waitForDockBadge(t, dock, "1")
	*now = now.Add(9 * time.Second)
	h2.Finish(WorkOutcome{})
	wn.deliverWg.Wait()
	waitForDockBadge(t, dock, "")
	if got := len(notif.sentCopy()); got != 0 {
		t.Fatalf("below-threshold work sent %d notifications, want 0", got)
	}

	// 3. Unfocused and above threshold, but user-canceled: never notifies, no unseen badge.
	h3 := wn.Begin(WorkMeta{Kind: WorkKindQuery, WindowID: MainWindowID, TabID: "tab-1"})
	waitForDockBadge(t, dock, "1")
	*now = now.Add(30 * time.Second)
	h3.Finish(WorkOutcome{Err: context.Canceled})
	wn.deliverWg.Wait()
	waitForDockBadge(t, dock, "")
	if got := len(notif.sentCopy()); got != 0 {
		t.Fatalf("canceled work sent %d notifications, want 0", got)
	}

	// 4. Unfocused and >= threshold: notifies and bumps unseen dock badge.
	h4 := wn.Begin(WorkMeta{Kind: WorkKindQuery, WindowID: MainWindowID, TabID: "tab-1"})
	waitForDockBadge(t, dock, "1")
	*now = now.Add(15 * time.Second)
	h4.Finish(WorkOutcome{Summary: "1,234 rows"})
	// Second Finish must be a no-op (sync.Once).
	h4.Finish(WorkOutcome{Err: errors.New("duplicate")})
	wn.deliverWg.Wait()
	waitForDockBadge(t, dock, "1")

	sent := notif.sentCopy()
	if len(sent) != 1 {
		t.Fatalf("got %d notifications, want 1", len(sent))
	}
	if sent[0].Title != "Query completed" || !strings.Contains(sent[0].Body, "15s") || !strings.Contains(sent[0].Body, "1,234 rows") {
		t.Errorf("unexpected notification content: title=%q body=%q", sent[0].Title, sent[0].Body)
	}

	// 5. Focusing the owning window clears the unseen dock badge.
	wn.OnWindowFocused(MainWindowID)
	waitForDockBadge(t, dock, "")
}

func TestWorkNotifierFocusRaceSuppression(t *testing.T) {
	cfg := config.NotificationConfig{
		Initialized:      true,
		Enabled:          true,
		ThresholdSeconds: 5,
		DockBadgeEnabled: true,
	}
	_, wn, notif, dock, mainWin, now := newTestWorkNotifier(t, cfg)

	// Simulate WindowFocus arriving right as IsFocused() is executing (TOCTOU window).
	mainWin.mu.Lock()
	mainWin.focused = false
	mainWin.onIsFocus = func() {
		wn.OnWindowFocused(MainWindowID)
	}
	mainWin.mu.Unlock()

	h := wn.Begin(WorkMeta{Kind: WorkKindMigration, WindowID: MainWindowID})
	waitForDockBadge(t, dock, "1")
	*now = now.Add(20 * time.Second)
	h.Finish(WorkOutcome{})
	wn.deliverWg.Wait()
	waitForDockBadge(t, dock, "")

	if got := len(notif.sentCopy()); got != 0 {
		t.Fatalf("focus-race completion sent %d notifications, want 0", got)
	}
}

func TestWorkNotifierMultiWindowClickRoutingAndDismiss(t *testing.T) {
	cfg := config.NotificationConfig{
		Initialized:      true,
		Enabled:          true,
		ThresholdSeconds: 0,
		DockBadgeEnabled: true,
	}
	app, wn, notif, dock, mainWin, now := newTestWorkNotifier(t, cfg)

	// Register a detached tab window that owns tab-detached while main window is focused.
	app.windowMgr.registerWindow("win-2", WindowModeDetached, "detached:tab", "SQL 2", "", false)
	detachedWin := &mockNotifWindow{focused: false}
	app.windowMgr.attachNative("win-2", detachedWin)
	app.windowMgr.syncTabs("win-2", []string{"tab-detached"})
	mainWin.setFocused(true)

	h := wn.Begin(WorkMeta{Kind: WorkKindQuery, TabID: "tab-detached"})
	*now = now.Add(12 * time.Second)
	h.Finish(WorkOutcome{Err: errors.New("syntax error")})
	wn.deliverWg.Wait()
	waitForDockBadge(t, dock, "1")

	sent := notif.sentCopy()
	if len(sent) != 1 {
		t.Fatalf("got %d notifications, want 1", len(sent))
	}
	if sent[0].Title != "Query failed" || strings.Contains(sent[0].Body, "syntax error") {
		t.Errorf("failed notification should be lock-screen-safe: title=%q body=%q", sent[0].Title, sent[0].Body)
	}

	// Dismissing the notification must NOT focus the window or emit an event.
	wn.HandleNotificationResponse(sent[0].ID, "com.apple.UNNotificationDismissActionIdentifier", sent[0].Data)
	detachedWin.mu.Lock()
	if detachedWin.focusCount != 0 || len(detachedWin.events) != 0 {
		t.Fatalf("dismiss action unexpectedly activated window: focusCount=%d events=%d", detachedWin.focusCount, len(detachedWin.events))
	}
	detachedWin.mu.Unlock()

	// Clicking the notification focuses win-2, clears its unseen badge, and emits notification:activate.
	wn.HandleNotificationResponse(sent[0].ID, defaultNotificationActionID, sent[0].Data)
	waitForDockBadge(t, dock, "")

	detachedWin.mu.Lock()
	defer detachedWin.mu.Unlock()
	if detachedWin.focusCount != 1 {
		t.Errorf("detached window focusCount = %d, want 1", detachedWin.focusCount)
	}
	if len(detachedWin.events) != 1 || detachedWin.events[0].name != "notification:activate" {
		t.Fatalf("detached window events = %+v, want single notification:activate", detachedWin.events)
	}
	payload, ok := detachedWin.events[0].data.(NotificationActivatePayload)
	if !ok || payload.Kind != string(WorkKindQuery) || payload.TabID != "tab-detached" {
		t.Errorf("activate payload = %#v, want query/tab-detached", detachedWin.events[0].data)
	}
}

func TestWorkNotifierDockBadgeToggleAndWindowClose(t *testing.T) {
	cfg := config.NotificationConfig{
		Initialized:      true,
		Enabled:          false, // banner off, dock badge on
		ThresholdSeconds: 0,
		DockBadgeEnabled: true,
	}
	app, wn, notif, dock, _, now := newTestWorkNotifier(t, cfg)

	app.windowMgr.registerWindow("win-3", WindowModeFolder, "folder:/tmp", "Folder", "/tmp", true)
	folderWin := &mockNotifWindow{focused: false}
	app.windowMgr.attachNative("win-3", folderWin)

	h := wn.Begin(WorkMeta{Kind: WorkKindDDLExport, WindowID: "win-3"})
	waitForDockBadge(t, dock, "1")
	*now = now.Add(5 * time.Second)
	h.Finish(WorkOutcome{Summary: "3 databases"})
	wn.deliverWg.Wait()
	// Unseen stays 1 even with desktop notifications disabled.
	waitForDockBadge(t, dock, "1")
	if len(notif.sentCopy()) != 0 {
		t.Fatalf("expected 0 desktop notifications when Enabled=false")
	}

	// Disabling dock badge removes it immediately; re-enabling restores unseen count.
	cfg.DockBadgeEnabled = false
	wn.applyConfig(cfg)
	waitForDockBadge(t, dock, "")

	cfg.DockBadgeEnabled = true
	wn.applyConfig(cfg)
	waitForDockBadge(t, dock, "1")

	// Closing the window drops its unseen count and clears the badge.
	app.windowMgr.removeRecord("win-3")
	waitForDockBadge(t, dock, "")
}

func TestWorkNotifierPermissionDenialAndRecovery(t *testing.T) {
	cfg := config.NotificationConfig{
		Initialized:      true,
		Enabled:          true,
		ThresholdSeconds: 0,
		DockBadgeEnabled: false,
	}
	_, wn, notif, _, _, now := newTestWorkNotifier(t, cfg)

	// Start unauthorized and deny when prompted.
	notif.mu.Lock()
	notif.authorized = false
	notif.requestGrant = false
	notif.mu.Unlock()

	if st := wn.Status(); !st.Available || st.Permission != NotificationPermNotDetermined {
		t.Fatalf("initial status = %+v, want available + not_determined", st)
	}

	// First background completion prompts once and suppresses delivery on denial.
	h1 := wn.Begin(WorkMeta{Kind: WorkKindBackup, WindowID: MainWindowID})
	*now = now.Add(10 * time.Second)
	h1.Finish(WorkOutcome{})
	wn.deliverWg.Wait()

	if st := wn.Status(); st.Permission != NotificationPermDenied {
		t.Fatalf("post-denial status = %+v, want denied", st)
	}
	if len(notif.sentCopy()) != 0 {
		t.Fatalf("denied permission sent notification")
	}

	// Second completion must NOT re-prompt the user.
	h2 := wn.Begin(WorkMeta{Kind: WorkKindBackup, WindowID: MainWindowID})
	*now = now.Add(10 * time.Second)
	h2.Finish(WorkOutcome{})
	wn.deliverWg.Wait()

	notif.mu.Lock()
	reqCalls := notif.requestCalls
	notif.mu.Unlock()
	if reqCalls != 1 {
		t.Fatalf("requestCalls = %d, want 1 (must not re-prompt after denial)", reqCalls)
	}

	// SendTest returns a clear error while denied.
	if err := wn.SendTest(); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("SendTest() while denied = %v, want denied error", err)
	}

	// User re-enables notifications in OS System Settings -> recovery works seamlessly.
	notif.mu.Lock()
	notif.authorized = true
	notif.mu.Unlock()

	if st := wn.Status(); st.Permission != NotificationPermGranted {
		t.Fatalf("recovered status = %+v, want granted", st)
	}
	if err := wn.SendTest(); err != nil {
		t.Fatalf("SendTest() after recovery failed: %v", err)
	}
	if len(notif.sentCopy()) != 1 {
		t.Fatalf("expected 1 test notification after recovery, got %d", len(notif.sentCopy()))
	}
}

func TestWorkNotifierUnavailableGraceful(t *testing.T) {
	app := NewApp("", "")
	app.workNotifier.configure(config.DefaultNotificationConfig(), nil, "Desktop notifications require a bundled macOS .app.", nil)

	st := app.settingsSvc.GetNotificationStatus()
	if st.Available || st.Permission != NotificationPermUnavailable || st.DockBadgeSupported {
		t.Fatalf("unexpected unavailable status: %+v", st)
	}
	if !strings.Contains(st.UnavailableReason, "bundled macOS .app") {
		t.Errorf("unexpected unavailable reason: %q", st.UnavailableReason)
	}
	if err := app.settingsSvc.SendTestNotification(); err == nil {
		t.Fatal("expected error from SendTestNotification when unavailable")
	}
}

func TestFormatHelpers(t *testing.T) {
	if got := formatWorkDuration(500 * time.Millisecond); got != "<1s" {
		t.Errorf("500ms = %q, want <1s", got)
	}
	if got := formatWorkDuration(14 * time.Second); got != "14s" {
		t.Errorf("14s = %q, want 14s", got)
	}
	if got := formatWorkDuration(2 * time.Minute); got != "2m" {
		t.Errorf("2m = %q, want 2m", got)
	}
	if got := formatWorkDuration(2*time.Minute + 15*time.Second); got != "2m 15s" {
		t.Errorf("2m15s = %q, want 2m 15s", got)
	}
	if got := formatWorkDuration(time.Hour + 4*time.Minute); got != "1h 4m" {
		t.Errorf("1h4m = %q, want 1h 4m", got)
	}
	if got := formatIntCommas(1234567); got != "1,234,567" {
		t.Errorf("1234567 = %q, want 1,234,567", got)
	}
	if got := friendlyNotificationUnavailableReason(errors.New("notifications require a valid bundle identifier")); !strings.Contains(got, "bundled macOS .app") {
		t.Errorf("unexpected friendly reason: %q", got)
	}
}

func TestMigrationCancelFlagConcurrency(t *testing.T) {
	svc := migration.NewService(func(string, any) {})
	if svc.WasCanceled() {
		t.Fatal("fresh migration service reported WasCanceled=true")
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = svc.Cancel()
			_ = svc.WasCanceled()
		}()
	}
	wg.Wait()
}

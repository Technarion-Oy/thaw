// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"thaw/internal/config"
	"thaw/internal/sfconfig"
	"thaw/internal/snowflake"
)

type fakeOSTray struct {
	mu          sync.Mutex
	snapshots   []traySnapshot
	destroyed   bool
	destroyCnt  int
	applyNotify chan traySnapshot
}

func newFakeOSTray() *fakeOSTray {
	return &fakeOSTray{
		applyNotify: make(chan traySnapshot, 16),
	}
}

func (f *fakeOSTray) Apply(snap traySnapshot) {
	f.mu.Lock()
	f.snapshots = append(f.snapshots, snap)
	f.mu.Unlock()
	select {
	case f.applyNotify <- snap:
	default:
	}
}

func (f *fakeOSTray) Destroy() {
	f.mu.Lock()
	f.destroyed = true
	f.destroyCnt++
	f.mu.Unlock()
}

func (f *fakeOSTray) lastSnapshot() (traySnapshot, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.snapshots) == 0 {
		return traySnapshot{}, false
	}
	return f.snapshots[len(f.snapshots)-1], true
}

func (f *fakeOSTray) isDestroyed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.destroyed
}

func findMenuItem(items []trayMenuItemSpec, label string) (trayMenuItemSpec, bool) {
	for _, it := range items {
		if it.Label == label {
			return it, true
		}
	}
	return trayMenuItemSpec{}, false
}

func TestTrayOptInDefaultDoesNotCreateTray(t *testing.T) {
	a := NewApp("", "")
	var factoryCalls atomic.Int32
	a.trayCtrl.configure(
		config.DefaultSystemTrayConfig(),
		TrayIcons{},
		func(_ TrayIcons, _ func()) (osSystemTray, string) {
			factoryCalls.Add(1)
			return newFakeOSTray(), ""
		},
		true,
		"",
	)
	defer a.trayCtrl.Shutdown()

	a.trayCtrl.onRuntimeReady()
	a.trayCtrl.notifyStateChanged()
	time.Sleep(30 * time.Millisecond)

	if factoryCalls.Load() != 0 {
		t.Fatalf("expected 0 factory calls when disabled by default, got %d", factoryCalls.Load())
	}
	st := a.trayCtrl.status()
	if !st.Available || st.Active {
		t.Fatalf("status = %+v, want Available=true Active=false", st)
	}
}

func TestTrayLiveToggleEnableDisableWithoutRestart(t *testing.T) {
	a := NewApp("", "")
	var mu sync.Mutex
	var created []*fakeOSTray
	a.trayCtrl.configure(
		config.SystemTrayConfig{Enabled: false},
		TrayIcons{Template: []byte("png")},
		func(_ TrayIcons, _ func()) (osSystemTray, string) {
			ft := newFakeOSTray()
			mu.Lock()
			created = append(created, ft)
			mu.Unlock()
			return ft, ""
		},
		true,
		"",
	)
	defer a.trayCtrl.Shutdown()

	// Enable live -> creates tray and applies initial snapshot.
	a.trayCtrl.applyConfig(config.SystemTrayConfig{Enabled: true})
	st := a.trayCtrl.status()
	if !st.Available || !st.Active {
		t.Fatalf("after enable: status = %+v, want Available=true Active=true", st)
	}
	mu.Lock()
	if len(created) != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 created tray, got %d", len(created))
	}
	first := created[0]
	mu.Unlock()
	if _, ok := first.lastSnapshot(); !ok {
		t.Fatal("expected initial snapshot to be applied on enable")
	}

	// Disable live -> destroys tray immediately without restart.
	a.trayCtrl.applyConfig(config.SystemTrayConfig{Enabled: false})
	st = a.trayCtrl.status()
	if st.Active {
		t.Fatalf("after disable: status.Active = true, want false")
	}
	if !first.isDestroyed() {
		t.Fatal("expected tray to be destroyed on live disable")
	}

	// Re-enable live -> creates a fresh tray handle cleanly.
	a.trayCtrl.applyConfig(config.SystemTrayConfig{Enabled: true})
	st = a.trayCtrl.status()
	if !st.Active {
		t.Fatalf("after re-enable: status.Active = false, want true")
	}
	mu.Lock()
	count := len(created)
	second := created[len(created)-1]
	mu.Unlock()
	if count != 2 {
		t.Fatalf("expected 2 total tray creations across toggle cycle, got %d", count)
	}

	// Shutdown must return immediately without calling Destroy (Wails's own
	// cleanup() destroys remaining trays on the UI thread after shutdownServices)
	// and stop the worker cleanly.
	a.trayCtrl.Shutdown()
	select {
	case <-a.trayCtrl.workerDone:
	case <-time.After(time.Second):
		t.Fatal("expected tray worker goroutine to exit promptly on Shutdown")
	}
	if second.isDestroyed() {
		t.Fatal("Shutdown must not call activeTray.Destroy() from worker goroutine")
	}
}

func TestTrayUnavailableHostReportsReason(t *testing.T) {
	a := NewApp("", "")
	a.trayCtrl.configure(
		config.SystemTrayConfig{Enabled: false},
		TrayIcons{},
		func(_ TrayIcons, _ func()) (osSystemTray, string) {
			return nil, "System tray requires a running desktop D-Bus session bus."
		},
		true,
		"",
	)
	defer a.trayCtrl.Shutdown()

	a.trayCtrl.applyConfig(config.SystemTrayConfig{Enabled: true})
	st := a.trayCtrl.status()
	if st.Available || st.Active {
		t.Fatalf("status = %+v, want Available=false Active=false", st)
	}
	if !strings.Contains(st.UnavailableReason, "D-Bus") {
		t.Fatalf("UnavailableReason = %q, want D-Bus explanation", st.UnavailableReason)
	}
}

func TestFormatTrayStatusAndPlatformLabels(t *testing.T) {
	// Status line formatting
	if got := formatTrayStatusLine(false, "", "", "", 0); got != "Disconnected" {
		t.Errorf("disconnected = %q, want Disconnected", got)
	}
	if got := formatTrayStatusLine(true, "", "acme.us-east-1", "", 0); got != "Connected: acme.us-east-1" {
		t.Errorf("connected account = %q", got)
	}
	if got := formatTrayStatusLine(true, "prod", "acme.us-east-1", "", 1); got != "Connected: prod · 1 query running" {
		t.Errorf("connected 1 query = %q", got)
	}
	if got := formatTrayStatusLine(true, "prod", "acme.us-east-1", "", 3); got != "Connected: prod · 3 queries running" {
		t.Errorf("connected 3 queries = %q", got)
	}
	if got := formatTrayStatusLine(false, "", "", "staging", 0); got != "Connecting to staging…" {
		t.Errorf("connecting = %q", got)
	}

	// Platform label / tooltip differences
	lbl, tip := formatTrayLabelAndTooltip("darwin", false, 0, "Disconnected")
	if lbl != "" || tip != "Thaw — Disconnected" {
		t.Errorf("darwin disconnected = (%q, %q)", lbl, tip)
	}
	lbl, _ = formatTrayLabelAndTooltip("darwin", true, 0, "Connected: prod")
	if lbl != "•" {
		t.Errorf("darwin connected idle label = %q, want •", lbl)
	}
	lbl, _ = formatTrayLabelAndTooltip("darwin", true, 2, "Connected: prod · 2 queries running")
	if lbl != "2" {
		t.Errorf("darwin 2 running label = %q, want 2", lbl)
	}
	lbl, _ = formatTrayLabelAndTooltip("darwin", true, 120, "Connected: prod · 120 queries running")
	if lbl != "99+" {
		t.Errorf("darwin 120 running label = %q, want 99+", lbl)
	}

	lbl, tip = formatTrayLabelAndTooltip("windows", true, 2, "Connected: prod · 2 queries running")
	if lbl != "" || tip != "Thaw — Connected: prod · 2 queries running" {
		t.Errorf("windows = (%q, %q)", lbl, tip)
	}

	lbl, tip = formatTrayLabelAndTooltip("linux", true, 2, "Connected: prod · 2 queries running")
	if lbl != "Thaw" || tip != "Connected: prod · 2 queries running" {
		t.Errorf("linux = (%q, %q)", lbl, tip)
	}
}

func TestCanAutoConnectProfile(t *testing.T) {
	cases := []struct {
		name string
		conn sfconfig.Connection
		want bool
	}{
		{"missing account", sfconfig.Connection{Authenticator: "externalbrowser"}, false},
		{"externalbrowser", sfconfig.Connection{Account: "acme", Authenticator: "externalbrowser"}, true},
		{"jwt complete", sfconfig.Connection{Account: "acme", User: "alice", Authenticator: "snowflake_jwt", PrivateKeyPath: "/key.p8"}, true},
		{"jwt missing key", sfconfig.Connection{Account: "acme", User: "alice", Authenticator: "snowflake_jwt"}, false},
		{"password complete", sfconfig.Connection{Account: "acme", User: "alice", Password: "secret"}, true},
		{"password missing", sfconfig.Connection{Account: "acme", User: "alice", Authenticator: "snowflake"}, false},
		{"mfa missing password", sfconfig.Connection{Account: "acme", User: "alice", Authenticator: "username_password_mfa"}, false},
		{"pat token", sfconfig.Connection{Account: "acme", Authenticator: "programmatic_access_token", Token: "tok"}, true},
		{"pat token file", sfconfig.Connection{Account: "acme", Authenticator: "programmatic_access_token", TokenFilePath: "/tok"}, true},
		{"pat empty", sfconfig.Connection{Account: "acme", Authenticator: "programmatic_access_token"}, false},
		{"oauth client creds", sfconfig.Connection{Account: "acme", Authenticator: "oauth_client_credentials", OAuthClientID: "id", OAuthClientSecret: "sec"}, true},
		{"oauth client creds incomplete", sfconfig.Connection{Account: "acme", Authenticator: "oauth_client_credentials", OAuthClientID: "id"}, false},
		{"oauth auth code", sfconfig.Connection{Account: "acme", Authenticator: "oauth_authorization_code", OAuthClientID: "id"}, true},
		{"wif", sfconfig.Connection{Account: "acme", Authenticator: "workload_identity", WorkloadIdentityProvider: "AWS"}, true},
		{"okta complete", sfconfig.Connection{Account: "acme", User: "alice", Password: "p", Authenticator: "okta", OktaURL: "https://ex.okta.com"}, true},
		{"okta missing url", sfconfig.Connection{Account: "acme", User: "alice", Password: "p", Authenticator: "okta"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := canAutoConnectProfile(tc.conn); got != tc.want {
				t.Errorf("canAutoConnectProfile(%+v) = %v, want %v", tc.conn, got, tc.want)
			}
		})
	}
}

func TestTrayMultiWindowFocusShowAndOpenConnect(t *testing.T) {
	a := NewApp("", "")
	mainWin := newFakeWindow(windowCreateOpts{id: MainWindowID})
	folderWin := newFakeWindow(windowCreateOpts{id: "win-1"})
	detachedWin := newFakeWindow(windowCreateOpts{id: "win-2"})

	a.windowMgr.attachNative(MainWindowID, mainWin)
	a.windowMgr.registerWindow("win-1", WindowModeFolder, "folder:/proj", "Thaw — proj", "/proj", true)
	a.windowMgr.attachNative("win-1", folderWin)
	a.windowMgr.registerWindow("win-2", WindowModeDetached, "detached:result", "Results", "", false)
	a.windowMgr.attachNative("win-2", detachedWin)

	// User was last focused in folder window, then focused detached window.
	a.windowMgr.setFocused("win-1")
	a.windowMgr.setFocused("win-2")

	var showAppCalls atomic.Int32
	a.trayCtrl.showAppFn = func() { showAppCalls.Add(1) }

	// Show Thaw must unhide app and focus the last-focused window (detached win-2),
	// NOT force MainWindowID.
	a.trayCtrl.handleShowThaw()
	if showAppCalls.Load() != 1 {
		t.Fatalf("showAppCalls = %d, want 1", showAppCalls.Load())
	}
	if detachedWin.focusCount() != 1 {
		t.Errorf("detachedWin focusCount = %d, want 1", detachedWin.focusCount())
	}
	if mainWin.focusCount() != 0 {
		t.Errorf("mainWin focusCount = %d, want 0", mainWin.focusCount())
	}

	// Open Connection Dialog must target the active WORKSPACE window (folder win-1),
	// bypassing the detached window, and dispatch "tray:open-connect" only there.
	a.trayCtrl.openConnectDialog("prod", "auth failed")
	if folderWin.focusCount() != 1 {
		t.Errorf("folderWin focusCount = %d, want 1", folderWin.focusCount())
	}
	folderEvents := folderWin.snapshotEvents()
	if len(folderEvents) != 1 || folderEvents[0].name != "tray:open-connect" {
		t.Fatalf("folderWin events = %+v, want single tray:open-connect", folderEvents)
	}
	payload, ok := folderEvents[0].data.(TrayOpenConnectPayload)
	if !ok || payload.ProfileName != "prod" || payload.Error != "auth failed" {
		t.Fatalf("tray:open-connect payload = %#v, want {prod, auth failed}", folderEvents[0].data)
	}
	if len(detachedWin.snapshotEvents()) != 0 {
		t.Errorf("detachedWin unexpectedly received events: %+v", detachedWin.snapshotEvents())
	}
}

func TestTrayProfileSelectionFlows(t *testing.T) {
	a := NewApp("", "")
	mainWin := newFakeWindow(windowCreateOpts{id: MainWindowID})
	a.windowMgr.attachNative(MainWindowID, mainWin)
	a.trayCtrl.showAppFn = func() {}

	// 1. Profile without password -> opens ConnectModal pre-selected, no Connect call.
	var connectCalls atomic.Int32
	a.trayCtrl.connectFn = func(_ snowflake.ConnectParams) error {
		connectCalls.Add(1)
		return nil
	}
	a.trayCtrl.handleSelectProfile(sfconfig.Connection{
		Name:          "dev",
		Account:       "acme",
		User:          "alice",
		Authenticator: "username_password_mfa",
	})
	if connectCalls.Load() != 0 {
		t.Fatalf("expected 0 direct Connect calls for passwordless MFA profile, got %d", connectCalls.Load())
	}
	evs := mainWin.snapshotEvents()
	if len(evs) != 1 || evs[0].name != "tray:open-connect" {
		t.Fatalf("events = %+v, want tray:open-connect", evs)
	}
	if p := evs[0].data.(TrayOpenConnectPayload); p.ProfileName != "dev" || p.Error != "" {
		t.Fatalf("payload = %+v, want ProfileName=dev Error=''", p)
	}

	// 2. Direct auto-connect profile succeeds -> records activeProfile.
	var gotParams snowflake.ConnectParams
	a.trayCtrl.connectFn = func(p snowflake.ConnectParams) error {
		connectCalls.Add(1)
		gotParams = p
		return nil
	}
	a.trayCtrl.handleSelectProfile(sfconfig.Connection{
		Name:          "sso-prod",
		Account:       "acme-prod",
		Authenticator: "externalbrowser",
		Role:          "ANALYST",
	})
	if connectCalls.Load() != 1 || gotParams.Account != "acme-prod" || gotParams.Role != "ANALYST" {
		t.Fatalf("connect got calls=%d params=%+v", connectCalls.Load(), gotParams)
	}

	// 3. Connected with a running query -> switching profile prompts; Cancel aborts.
	a.connMu.Lock()
	a.client = &snowflake.Client{}
	a.connectParams = &snowflake.ConnectParams{Account: "acme-prod"}
	a.connMu.Unlock()
	doneCh := make(chan struct{})
	a.tabSessions.Store("tab-1", &tabSession{queryDone: doneCh})

	var disconnectCalls atomic.Int32
	a.trayCtrl.disconnectFn = func() error {
		disconnectCalls.Add(1)
		return nil
	}
	a.confirmDialogFn = func(opts confirmDialogOpts) (string, error) {
		if opts.title != "Query running" {
			t.Errorf("confirm title = %q, want Query running", opts.title)
		}
		return "Cancel", nil
	}
	a.trayCtrl.handleSelectProfile(sfconfig.Connection{
		Name:          "sso-stage",
		Account:       "acme-stage",
		Authenticator: "externalbrowser",
	})
	if disconnectCalls.Load() != 0 || connectCalls.Load() != 1 {
		t.Fatalf("cancel switch should not disconnect/connect: disconnect=%d connect=%d", disconnectCalls.Load(), connectCalls.Load())
	}

	// 4. Confirming switch connects without prematurely disconnecting first;
	// if connect fails, existing activeProfile stays intact and modal opens with error.
	a.confirmDialogFn = func(_ confirmDialogOpts) (string, error) {
		return "Switch anyway", nil
	}
	a.trayCtrl.connectFn = func(_ snowflake.ConnectParams) error {
		connectCalls.Add(1)
		return errors.New("sso timed out")
	}
	a.trayCtrl.handleSelectProfile(sfconfig.Connection{
		Name:          "sso-stage",
		Account:       "acme-stage",
		Authenticator: "externalbrowser",
	})
	if disconnectCalls.Load() != 0 || connectCalls.Load() != 2 {
		t.Fatalf("confirmed switch counts: disconnect=%d connect=%d, want 0, 2 (Connect owns replacement teardown on success)", disconnectCalls.Load(), connectCalls.Load())
	}
	a.trayCtrl.mu.Lock()
	preservedProfile := a.trayCtrl.activeProfile
	a.trayCtrl.mu.Unlock()
	if preservedProfile != "sso-prod" {
		t.Errorf("failed switch cleared activeProfile: got %q, want %q", preservedProfile, "sso-prod")
	}
	evs = mainWin.snapshotEvents()
	lastEv := evs[len(evs)-1]
	if lastEv.name != "tray:open-connect" {
		t.Fatalf("last event = %q, want tray:open-connect", lastEv.name)
	}
	if p := lastEv.data.(TrayOpenConnectPayload); p.ProfileName != "sso-stage" || p.Error != "sso timed out" {
		t.Fatalf("failure payload = %+v, want {sso-stage, sso timed out}", p)
	}
	close(doneCh)
}

func TestTrayCancelRunningQueriesMenuAndAction(t *testing.T) {
	a := NewApp("", "")
	a.trayCtrl.loadProfilesFn = func() (sfconfig.Config, error) {
		return sfconfig.Config{
			DefaultConnection: "dev",
			Connections: []sfconfig.Connection{
				{Name: "dev", Account: "acme-dev", User: "alice"},
				{Name: "prod", Account: "acme-prod", User: "alice"},
			},
		}, nil
	}

	// 0 running queries -> Cancel item disabled.
	snap := a.trayCtrl.buildSnapshot()
	item, ok := findMenuItem(snap.Menu, "Cancel Running Query")
	if !ok || !item.Disabled {
		t.Fatalf("0 running: cancel item = %+v (found=%v), want Disabled=true", item, ok)
	}

	// 2 running queries -> Cancel item enabled with count, clicking cancels both.
	ctx1, cancel1 := context.WithCancel(context.Background())
	ctx2, cancel2 := context.WithCancel(context.Background())
	done1 := make(chan struct{})
	done2 := make(chan struct{})
	a.tabSessions.Store("tab-1", &tabSession{queryDone: done1, queryCancelFunc: cancel1})
	a.tabSessions.Store("tab-2", &tabSession{queryDone: done2, queryCancelFunc: cancel2})

	snap = a.trayCtrl.buildSnapshot()
	item, ok = findMenuItem(snap.Menu, "Cancel Running Queries (2)")
	if !ok || item.Disabled || item.OnClick == nil {
		t.Fatalf("2 running: cancel item = %+v (found=%v), want enabled with OnClick", item, ok)
	}
	item.OnClick()

	select {
	case <-ctx1.Done():
	default:
		t.Error("expected tab-1 query context to be canceled")
	}
	select {
	case <-ctx2.Done():
	default:
		t.Error("expected tab-2 query context to be canceled")
	}
	close(done1)
	close(done2)
}

func TestTrayQuitHonorsShouldQuitCloseGuards(t *testing.T) {
	a := NewApp("", "")
	var quitCalls atomic.Int32
	a.trayCtrl.quitFn = func() { quitCalls.Add(1) }

	// 1. Running query + user cancels -> must NOT quit, quitting flag stays false.
	doneCh := make(chan struct{})
	a.tabSessions.Store("tab-run", &tabSession{queryDone: doneCh})
	a.confirmDialogFn = func(opts confirmDialogOpts) (string, error) {
		if opts.title != "Query running" {
			t.Errorf("confirm title = %q, want Query running", opts.title)
		}
		return "Cancel", nil
	}
	a.trayCtrl.handleQuit()
	if quitCalls.Load() != 0 {
		t.Fatalf("quitCalls = %d after cancel, want 0", quitCalls.Load())
	}
	if a.windowMgr.quitting.Load() {
		t.Fatal("windowMgr.quitting must remain false after canceled quit")
	}

	// 2. Running query + user confirms -> sets quitting=true and calls quitFn once.
	a.confirmDialogFn = func(_ confirmDialogOpts) (string, error) {
		return "Close anyway", nil
	}
	a.trayCtrl.handleQuit()
	if quitCalls.Load() != 1 {
		t.Fatalf("quitCalls = %d after confirm, want 1", quitCalls.Load())
	}
	if !a.windowMgr.quitting.Load() {
		t.Fatal("windowMgr.quitting must be true after confirmed quit so Wails ShouldQuit does not double-prompt")
	}
	close(doneCh)
}

func TestTrayQuitHonorsDirtyDetachedTabAndBlocksDuplicatePrompts(t *testing.T) {
	a := NewApp("", "")
	var quitCalls atomic.Int32
	a.trayCtrl.quitFn = func() { quitCalls.Add(1) }

	a.windowMgr.registerWindow("win-det", WindowModeDetached, "detached:tab", "Scratch.sql", "", false)
	a.windowMgr.mu.Lock()
	a.windowMgr.windows["win-det"].detachKind = DetachedKindTab
	a.windowMgr.windows["win-det"].dirty = true
	a.windowMgr.mu.Unlock()

	promptStarted := make(chan struct{})
	releasePrompt := make(chan struct{})
	var promptCalls atomic.Int32
	a.confirmDialogFn = func(opts confirmDialogOpts) (string, error) {
		if opts.title != "Unsaved changes" {
			t.Errorf("confirm title = %q, want Unsaved changes", opts.title)
		}
		if promptCalls.Add(1) == 1 {
			close(promptStarted)
		}
		<-releasePrompt
		return "Cancel", nil
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		a.trayCtrl.handleQuit()
	}()
	<-promptStarted

	// Second concurrent Quit click while dialog is open must be ignored.
	a.trayCtrl.handleQuit()
	close(releasePrompt)
	wg.Wait()

	if promptCalls.Load() != 1 {
		t.Fatalf("promptCalls = %d, want 1 (duplicate concurrent quit must not stack dialogs)", promptCalls.Load())
	}
	if quitCalls.Load() != 0 {
		t.Fatalf("quitCalls = %d after cancel, want 0", quitCalls.Load())
	}
}

func TestTrayProfileSubmenuTruncationAndCheckmark(t *testing.T) {
	a := NewApp("", "")
	a.connMu.Lock()
	a.client = &snowflake.Client{}
	a.connectParams = &snowflake.ConnectParams{Account: "acct-00", User: "u0"}
	a.connMu.Unlock()

	conns := make([]sfconfig.Connection, 0, maxTrayProfiles+3)
	for i := 0; i < maxTrayProfiles+3; i++ {
		conns = append(conns, sfconfig.Connection{
			Name:    fmt.Sprintf("prof-%02d", i),
			Account: fmt.Sprintf("acct-%02d", i),
			User:    fmt.Sprintf("u%d", i),
		})
	}
	a.trayCtrl.loadProfilesFn = func() (sfconfig.Config, error) {
		return sfconfig.Config{
			DefaultConnection: "prof-00",
			Connections:       conns,
		}, nil
	}

	snap := a.trayCtrl.buildSnapshot()
	sub, ok := findMenuItem(snap.Menu, "Switch Profile")
	if !ok {
		t.Fatal("expected Switch Profile submenu when connected")
	}
	if len(sub.Submenu) == 0 || sub.Submenu[0].Label != "✓ prof-00 (default)" {
		t.Fatalf("first profile item = %+v, want '✓ prof-00 (default)'", sub.Submenu[0])
	}
	foundTruncated := false
	foundDisconnect := false
	for _, it := range sub.Submenu {
		if strings.Contains(it.Label, "Showing first") && it.Disabled {
			foundTruncated = true
		}
		if it.Label == "Disconnect" {
			foundDisconnect = true
		}
	}
	if !foundTruncated {
		t.Error("expected truncation notice when profiles exceed maxTrayProfiles")
	}
	if !foundDisconnect {
		t.Error("expected Disconnect item inside Switch Profile submenu when connected")
	}
}

func TestSettingsServiceSystemTrayRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)

	a := NewApp("", "")
	var activeTray *fakeOSTray
	a.trayCtrl.configure(
		a.settingsSvc.GetSystemTrayConfig(),
		TrayIcons{},
		func(_ TrayIcons, _ func()) (osSystemTray, string) {
			activeTray = newFakeOSTray()
			return activeTray, ""
		},
		true,
		"",
	)
	defer a.trayCtrl.Shutdown()

	if got := a.settingsSvc.GetSystemTrayConfig(); got.Enabled {
		t.Fatalf("initial GetSystemTrayConfig().Enabled = true, want false")
	}
	if err := a.settingsSvc.SaveSystemTrayConfig(config.SystemTrayConfig{Enabled: true}); err != nil {
		t.Fatalf("SaveSystemTrayConfig(true): %v", err)
	}
	if got := a.settingsSvc.GetSystemTrayConfig(); !got.Enabled {
		t.Fatalf("persisted GetSystemTrayConfig().Enabled = false, want true")
	}
	if st := a.settingsSvc.GetSystemTrayStatus(); !st.Available || !st.Active {
		t.Fatalf("status after enable = %+v, want Available=true Active=true", st)
	}
	if activeTray == nil {
		t.Fatal("expected fake tray to be created")
	}
}

func TestTrayCachesProfilesAndSkipsNoOpApply(t *testing.T) {
	a := NewApp("", "")
	var loadCalls atomic.Int32
	a.trayCtrl.loadProfilesFn = func() (sfconfig.Config, error) {
		loadCalls.Add(1)
		return sfconfig.Config{
			DefaultConnection: "dev",
			Connections:       []sfconfig.Connection{{Name: "dev", Account: "acme"}},
		}, nil
	}
	ft := newFakeOSTray()
	a.trayCtrl.configure(
		config.SystemTrayConfig{Enabled: false},
		TrayIcons{},
		func(_ TrayIcons, _ func()) (osSystemTray, string) { return ft, "" },
		true,
		"",
	)
	defer a.trayCtrl.Shutdown()

	a.trayCtrl.applyConfig(config.SystemTrayConfig{Enabled: true})
	if loadCalls.Load() != 1 {
		t.Fatalf("initial loadCalls = %d, want 1", loadCalls.Load())
	}

	// Repeated state notifications with no actual state change must neither
	// re-parse config.toml nor invoke Apply again.
	a.trayCtrl.applyConfig(config.SystemTrayConfig{Enabled: true})
	a.trayCtrl.applyConfig(config.SystemTrayConfig{Enabled: true})
	if loadCalls.Load() != 1 {
		t.Fatalf("after unchanged refreshes loadCalls = %d, want 1", loadCalls.Load())
	}
	ft.mu.Lock()
	applyCount := len(ft.snapshots)
	ft.mu.Unlock()
	if applyCount != 1 {
		t.Fatalf("unchanged refreshes triggered %d Apply calls, want 1", applyCount)
	}

	// Profile invalidation (profile CRUD or "Refresh Profiles") reloads once
	// and pushes an updated snapshot.
	a.trayCtrl.invalidateProfiles()
	a.trayCtrl.applyConfig(config.SystemTrayConfig{Enabled: true})
	if loadCalls.Load() != 2 {
		t.Fatalf("after invalidateProfiles loadCalls = %d, want 2", loadCalls.Load())
	}
	ft.mu.Lock()
	applyCount = len(ft.snapshots)
	ft.mu.Unlock()
	if applyCount != 2 {
		t.Fatalf("after invalidateProfiles Apply count = %d, want 2", applyCount)
	}
}

type blockingApplyTray struct {
	started chan struct{}
	release chan struct{}
}

func (b *blockingApplyTray) Apply(_ traySnapshot) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	<-b.release
}

func (b *blockingApplyTray) Destroy() {}

func TestTrayShutdownDoesNotBlockOnUIThread(t *testing.T) {
	a := NewApp("", "")
	bt := &blockingApplyTray{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}
	a.trayCtrl.configure(
		config.SystemTrayConfig{Enabled: true},
		TrayIcons{},
		func(_ TrayIcons, _ func()) (osSystemTray, string) { return bt, "" },
		true,
		"",
	)
	a.trayCtrl.onRuntimeReady()
	<-bt.started

	// Shutdown runs on the UI thread inside ServiceShutdown; even while the
	// worker is blocked inside InvokeSync/Apply, Shutdown must return immediately.
	start := time.Now()
	a.trayCtrl.Shutdown()
	elapsed := time.Since(start)
	close(bt.release)

	if elapsed > 200*time.Millisecond {
		t.Fatalf("Shutdown blocked for %v while worker was mid-Apply, want non-blocking return", elapsed)
	}
	select {
	case <-a.trayCtrl.workerDone:
	case <-time.After(time.Second):
		t.Fatal("worker did not exit after Apply unblocked")
	}
}

func TestTrayClearsActiveProfileOnExternalConnect(t *testing.T) {
	a := NewApp("", "")
	a.trayCtrl.loadProfilesFn = func() (sfconfig.Config, error) {
		return sfconfig.Config{
			DefaultConnection: "prod",
			Connections: []sfconfig.Connection{
				{Name: "prod", Account: "acme-prod", User: "alice"},
			},
		}, nil
	}
	a.trayCtrl.mu.Lock()
	a.trayCtrl.activeProfile = "prod"
	a.trayCtrl.mu.Unlock()

	// Switching to a different account via ConnectModal invokes publishConnection
	// -> onConnectionChanged(true), which must clear the stale tray activeProfile.
	newClient := &snowflake.Client{}
	a.connectionSvc.publishConnection(newClient, snowflake.ConnectParams{
		Account: "acme-other",
		User:    "bob",
	})

	snap := a.trayCtrl.buildSnapshot()
	if snap.Menu[0].Label != "Connected: acme-other" {
		t.Fatalf("status line = %q, want %q", snap.Menu[0].Label, "Connected: acme-other")
	}
	sub, ok := findMenuItem(snap.Menu, "Switch Profile")
	if !ok {
		t.Fatal("expected Switch Profile submenu")
	}
	if len(sub.Submenu) == 0 || strings.HasPrefix(sub.Submenu[0].Label, "✓ ") {
		t.Fatalf("stale profile remained checked after external connect: %+v", sub.Submenu[0])
	}
}

func TestPublishConnectionReplacesLiveSession(t *testing.T) {
	a := NewApp("", "")
	oldClient := &snowflake.Client{}
	oldTabClient := &snowflake.Client{}
	newClient := &snowflake.Client{}

	var closedMu sync.Mutex
	var closedClients []*snowflake.Client
	a.connectionSvc.closeClientFn = func(c *snowflake.Client) {
		closedMu.Lock()
		closedClients = append(closedClients, c)
		closedMu.Unlock()
	}

	a.connMu.Lock()
	a.client = oldClient
	a.connectParams = &snowflake.ConnectParams{Account: "acct-old", User: "alice"}
	a.connMu.Unlock()

	a.windowMgr.syncTabs(MainWindowID, []string{"tab-1"})
	ctx, cancel := context.WithCancel(context.Background())
	a.tabSessions.Store("tab-1", &tabSession{
		client:          oldTabClient,
		shared:          false,
		queryCancelFunc: cancel,
		queryDone:       make(chan struct{}),
	})
	a.evictedContexts.Store("tab-2", snowflake.SessionContext{Role: "OLD_ROLE"})

	a.connectionSvc.publishConnection(newClient, snowflake.ConnectParams{
		Account: "acct-new",
		User:    "bob",
	})

	if got := a.currentClient(); got != newClient {
		t.Fatalf("currentClient() = %p, want %p", got, newClient)
	}
	if got := a.currentConnectParams(); got == nil || got.Account != "acct-new" {
		t.Fatalf("currentConnectParams() = %+v, want Account=acct-new", got)
	}
	if _, stillPresent := a.tabSessions.Load("tab-1"); stillPresent {
		t.Error("old tab-1 session was not drained on in-place connection switch")
	}
	if _, stillEvicted := a.evictedContexts.Load("tab-2"); stillEvicted {
		t.Error("old evictedContexts entry was not cleared on in-place connection switch")
	}
	select {
	case <-ctx.Done():
	default:
		t.Error("running query on old tab-1 session was not canceled on switch")
	}
	if owner := a.windowMgr.ownerOfTab("tab-1"); owner != MainWindowID {
		t.Errorf("windowMgr.ownerOfTab(tab-1) = %q, want %q (tabs stay open across switch)", owner, MainWindowID)
	}
	closedMu.Lock()
	var sawOldClient, sawOldTabClient bool
	for _, c := range closedClients {
		if c == oldClient {
			sawOldClient = true
		}
		if c == oldTabClient {
			sawOldTabClient = true
		}
	}
	closedMu.Unlock()
	if !sawOldClient || !sawOldTabClient {
		t.Errorf("closed clients: oldClient=%v oldTabClient=%v, want both true", sawOldClient, sawOldTabClient)
	}
}

func TestTrayLoadProfilesDoesNotCacheStaleRead(t *testing.T) {
	a := NewApp("", "")
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var callNum atomic.Int32
	a.trayCtrl.loadProfilesFn = func() (sfconfig.Config, error) {
		n := callNum.Add(1)
		if n == 1 {
			close(firstStarted)
			<-releaseFirst
			return sfconfig.Config{
				Connections: []sfconfig.Connection{{Name: "stale-v1", Account: "a1"}},
			}, nil
		}
		return sfconfig.Config{
			Connections: []sfconfig.Connection{{Name: "fresh-v2", Account: "a2"}},
		}, nil
	}

	firstDone := make(chan sfconfig.Config, 1)
	go func() {
		cfg, _ := a.trayCtrl.loadProfiles()
		firstDone <- cfg
	}()
	<-firstStarted

	// Invalidate while the first load is in flight.
	a.trayCtrl.invalidateProfiles()
	close(releaseFirst)
	<-firstDone

	// Next loadProfiles must NOT serve the stale v1 snapshot from cache.
	got, _ := a.trayCtrl.loadProfiles()
	if callNum.Load() != 2 {
		t.Fatalf("loadProfilesFn calls = %d, want 2 (stale in-flight read must not be cached)", callNum.Load())
	}
	if len(got.Connections) != 1 || got.Connections[0].Name != "fresh-v2" {
		t.Fatalf("second loadProfiles() = %+v, want fresh-v2", got.Connections)
	}
}

func TestHasRunningQueries(t *testing.T) {
	a := NewApp("", "")
	if a.querySvc.HasRunningQueries() {
		t.Fatal("HasRunningQueries = true with no tab sessions, want false")
	}
	done := make(chan struct{})
	a.tabSessions.Store("tab-1", &tabSession{queryDone: done})
	if !a.querySvc.HasRunningQueries() {
		t.Fatal("HasRunningQueries = false with open queryDone, want true")
	}
	close(done)
	if a.querySvc.HasRunningQueries() {
		t.Fatal("HasRunningQueries = true after queryDone closed, want false")
	}
}

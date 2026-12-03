// SPDX-License-Identifier: GPL-3.0-or-later

//go:build wails_e2e

package e2e_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestWailsE2ESmoke exercises the real compiled Thaw desktop application
// (Go backend + embedded React/TypeScript frontend + native Wails v3 runtime)
// across four smoke checks:
//  1. App startup & first-launch license gate flow
//  2. Live Wails IPC round-trips (both App and sqleditor.Service bindings)
//  3. Native application menu event delivery to the frontend
//  4. Window geometry persistence on close and restore on relaunch
func TestWailsE2ESmoke(t *testing.T) {
	binaryPath := buildOrLocateE2EBinary(t)
	stateDir := t.TempDir()

	app1 := launchThaw(t, binaryPath, stateDir)

	// ── 1. App startup ────────────────────────────────────────────────────────
	// Gate the remaining subtests on AppStartup: they reuse app1 and assume
	// the license gate has been accepted.
	if !t.Run("AppStartup", func(t *testing.T) {
		tools, err := app1.listTools()
		if err != nil {
			t.Fatalf("tools/list failed: %v", err)
		}
		for _, required := range []string{"windows_list", "window_control", "js_eval", "call_bound_method", "emit_event", "wait_for_event"} {
			if !slices.Contains(tools, required) {
				t.Errorf("Wails app-control server missing expected tool %q (got %v)", required, tools)
			}
		}

		windows, err := app1.windowsList()
		if err != nil {
			t.Fatalf("windows_list failed: %v", err)
		}
		if len(windows) != 1 {
			t.Fatalf("expected 1 main window at startup, got %d: %+v", len(windows), windows)
		}
		if !windows[0].Visible {
			t.Errorf("expected main window to be visible, got %+v", windows[0])
		}

		// A fresh isolated config must present the first-launch License Agreement
		// gate, load the embedded GPL text via real GetLicenseText() IPC, and
		// enable the Accept button.
		pollUntil(t, 15*time.Second, "License Agreement modal with enabled Accept button", func() (bool, error) {
			var state struct {
				HasTitle      bool `json:"hasTitle"`
				HasGPLText    bool `json:"hasGPLText"`
				AcceptEnabled bool `json:"acceptEnabled"`
			}
			err := app1.evalJS(`
				const text = document.body.innerText || '';
				const btn = Array.from(document.querySelectorAll('button')).find(
					(b) => (b.textContent || '').trim() === 'Accept'
				);
				return {
					hasTitle: text.includes('License Agreement'),
					hasGPLText: text.includes('GNU GENERAL PUBLIC LICENSE'),
					acceptEnabled: Boolean(btn && !btn.disabled),
				};
			`, &state)
			if err != nil {
				return false, err
			}
			return state.HasTitle && state.HasGPLText && state.AcceptEnabled, nil
		})

		// Click Accept inside the real webview so LicenseAgreement invokes
		// AcceptLicense() via generated bindings ($Call.ByID) and reveals the
		// main workspace.
		var clicked bool
		if err := app1.evalJS(`
			const btn = Array.from(document.querySelectorAll('button')).find(
				(b) => (b.textContent || '').trim() === 'Accept'
			);
			if (!btn) return false;
			btn.click();
			return true;
		`, &clicked); err != nil || !clicked {
			t.Fatalf("failed to click License Agreement Accept button: clicked=%v err=%v", clicked, err)
		}

		pollUntil(t, 15*time.Second, "license gate dismissal and workspace mount", func() (bool, error) {
			var dismissed bool
			err := app1.evalJS(`
				const text = document.body.innerText || '';
				return !text.includes('Please review and accept the following license');
			`, &dismissed)
			return dismissed, err
		})

		if _, err := os.Stat(isolatedConfigPath(stateDir)); err != nil {
			t.Errorf("expected AcceptLicense to persist config.json at %s: %v", isolatedConfigPath(stateDir), err)
		}
	}) {
		return
	}

	// ── 2. Native menu event delivery to frontend ────────────────────────────
	// Run BEFORE LiveIPCRoundTrip because Wails v3's `call_bound_method` tool
	// runs `await import('/wails/runtime.js')` inside the webview; in apps that
	// bundle `@wailsio/runtime` with Vite, that dynamic import loads a second
	// runtime module copy that overwrites `window._wails.dispatchWailsEvent`.
	// Running NativeMenuEvents first tests the pristine bundled event pipeline.
	t.Run("NativeMenuEvents", func(t *testing.T) {
		// 2a. Connection-gated native menu item must stay disabled while offline.
		gated, err := app1.triggerNativeMenu("Tag Management…")
		if err != nil {
			t.Fatalf("triggerNativeMenu(Tag Management…) failed: %v", err)
		}
		if !gated.Found || gated.Enabled || gated.Triggered {
			t.Errorf("expected Tag Management… to be found=true, enabled=false, triggered=false while disconnected; got %+v", gated)
		}

		// 2b. Radio menu item with payload: View -> Appearance -> Light, then Dark.
		// Proves Go menu callback -> Wails event with string payload ->
		// wailsRuntime.EventsOn -> App.tsx -> useThemeStore -> DOM data-theme.
		for _, tc := range []struct {
			label string
			theme string
		}{
			{label: "Light", theme: "light"},
			{label: "Dark", theme: "dark"},
		} {
			res, err := app1.triggerNativeMenu(tc.label)
			if err != nil {
				t.Fatalf("triggerNativeMenu(%q) failed: %v", tc.label, err)
			}
			if !res.Found || !res.Enabled || !res.Triggered {
				t.Fatalf("expected %q to be found/enabled/triggered, got %+v", tc.label, res)
			}
			pollUntil(t, 10*time.Second, "data-theme="+tc.theme, func() (bool, error) {
				var got string
				err := app1.evalJS(`return document.documentElement.getAttribute('data-theme') || '';`, &got)
				return got == tc.theme, err
			})
		}

		// 2c. Offline menu item: Help -> About Thaw… opens AboutModal, which
		// fetches GetAppInfo() via generated bindings ($Call.ByID) and renders
		// product info in the DOM.
		about, err := app1.triggerNativeMenu("About Thaw…")
		if err != nil {
			t.Fatalf("triggerNativeMenu(About Thaw…) failed: %v", err)
		}
		if !about.Found || !about.Enabled || !about.Triggered {
			t.Fatalf("expected About Thaw… to be found/enabled/triggered, got %+v", about)
		}

		pollUntil(t, 15*time.Second, "About Thaw modal rendered with GetAppInfo data", func() (bool, error) {
			var body string
			err := app1.evalJS(`return document.body.innerText || '';`, &body)
			if err != nil {
				return false, err
			}
			return strings.Contains(body, "About Thaw") && strings.Contains(body, "Technarion Oy"), nil
		})

		// Close About modal so subsequent UI interactions have an unobstructed workspace.
		var closedAbout bool
		_ = app1.evalJS(`
			const closeBtn = document.querySelector('.ant-modal-close');
			if (closeBtn) { closeBtn.click(); return true; }
			return false;
		`, &closedAbout)

		// 2d. Help -> Check for Updates… exercises the menu -> UpdateNotification ->
		// UpdaterService.CheckForUpdate() dev-build guard (offline, no network hit).
		chk, err := app1.triggerNativeMenu("Check for Updates…")
		if err != nil {
			t.Fatalf("triggerNativeMenu(Check for Updates…) failed: %v", err)
		}
		if !chk.Found || !chk.Enabled || !chk.Triggered {
			t.Fatalf("expected Check for Updates… to be found/enabled/triggered, got %+v", chk)
		}
		pollUntil(t, 15*time.Second, "dev-build up-to-date toast rendered", func() (bool, error) {
			var body string
			err := app1.evalJS(`return document.body.innerText || '';`, &body)
			if err != nil {
				return false, err
			}
			return strings.Contains(body, "You're up to date"), nil
		})
	})

	// ── 2b. Detachable tab window + Re-attach round-trip (#1047 PR 2) ────────
	// Run BEFORE LiveIPCRoundTrip so main's bundled Wails event dispatcher
	// stays pristine for receiving "window:reattach" via DispatchWailsEvent.
	t.Run("DetachedWindowRoundTrip", func(t *testing.T) {
		// Dismiss the Connect modal if it opened on cold startup.
		var dismissedConnect bool
		_ = app1.evalJS(`
			const closeBtn = document.querySelector('.ant-modal-close');
			if (closeBtn) { closeBtn.click(); return true; }
			return false;
		`, &dismissedConnect)

		// Right-click the active tab in TabBar and click "Detach to New Window".
		pollUntil(t, 10*time.Second, "active tab visible in TabBar", func() (bool, error) {
			var hasTab bool
			err := app1.evalJS(`return Boolean(document.querySelector('[role="tab"][aria-selected="true"]'));`, &hasTab)
			return hasTab, err
		})

		var openedMenu bool
		if err := app1.evalJS(`
			const tab = document.querySelector('[role="tab"][aria-selected="true"]');
			if (!tab) return false;
			const r = tab.getBoundingClientRect();
			tab.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: r.left + 8, clientY: r.top + 8 }));
			return true;
		`, &openedMenu); err != nil || !openedMenu {
			t.Fatalf("failed to open tab context menu: opened=%v err=%v", openedMenu, err)
		}

		pollUntil(t, 10*time.Second, "Detach to New Window menu item clicked", func() (bool, error) {
			var clicked bool
			err := app1.evalJS(`
				const item = Array.from(document.querySelectorAll('.ant-dropdown-menu-item')).find(
					(el) => (el.textContent || '').includes('Detach to New Window')
				);
				if (!item) return false;
				item.click();
				return true;
			`, &clicked)
			return clicked, err
		})

		var detachedWinID string
		pollUntil(t, 15*time.Second, "detached native window appears in windows_list", func() (bool, error) {
			list, err := app1.windowsList()
			if err != nil {
				return false, err
			}
			for _, w := range list {
				if w.Name != "main" && w.Width > 0 && w.Height > 0 {
					detachedWinID = w.Name
					return true, nil
				}
			}
			return false, nil
		})
		reattached := false
		t.Cleanup(func() {
			if !reattached && detachedWinID != "" {
				_, _ = app1.callToolRaw("window_control", map[string]any{
					"action": "close",
					"window": detachedWinID,
				})
			}
		})

		pollUntil(t, 15*time.Second, "detached window mounted with mode=detached, handoff, and Re-attach button", func() (bool, error) {
			var state struct {
				WindowID    string `json:"windowId"`
				Mode        string `json:"mode"`
				HasHandoff  bool   `json:"hasHandoff"`
				HasReattach bool   `json:"hasReattach"`
			}
			err := app1.callToolJSON("js_eval", map[string]any{
				"window":     detachedWinID,
				"timeout_ms": 5000,
				"js": `const p = new URLSearchParams(window.location.search);
				const btn = Array.from(document.querySelectorAll('button')).find(
					(b) => (b.textContent || '').includes('Re-attach')
				);
				return {
					windowId: p.get('windowId') || '',
					mode: p.get('mode') || '',
					hasHandoff: Boolean(p.get('handoff')),
					hasReattach: Boolean(btn && !btn.disabled),
				};`,
			}, &state)
			if err != nil {
				return false, err
			}
			return state.WindowID == detachedWinID && state.Mode == "detached" && state.HasHandoff && state.HasReattach, nil
		})

		// Defer click by one tick so js_eval returns before ReattachWindow closes
		// the detached native window.
		var scheduled bool
		if err := app1.callToolJSON("js_eval", map[string]any{
			"window": detachedWinID,
			"js": `const btn = Array.from(document.querySelectorAll('button')).find(
				(b) => (b.textContent || '').includes('Re-attach')
			);
			if (!btn) return false;
			setTimeout(() => btn.click(), 25);
			return true;`,
		}, &scheduled); err != nil || !scheduled {
			t.Fatalf("failed to schedule Re-attach click: scheduled=%v err=%v", scheduled, err)
		}
		reattached = true

		// Main had 1 fresh scratch tab after detaching its lone initial tab;
		// re-attaching restores the original tab alongside it (>= 2 tabs).
		pollUntil(t, 15*time.Second, "main window restored detached tab via window:reattach", func() (bool, error) {
			var tabCount int
			err := app1.evalJS(`return document.querySelectorAll('[role="tab"]').length;`, &tabCount)
			return tabCount >= 2, err
		})

		time.Sleep(300 * time.Millisecond)
		pollUntil(t, 15*time.Second, "only main window remains after Re-attach", func() (bool, error) {
			list, err := app1.windowsList()
			if err != nil {
				return false, err
			}
			return len(list) == 1 && list[0].Name == "main", nil
		})
	})

	// ── 2e. Single-instance file handoff ─────────────────────────────────────
	// Must run before LiveIPCRoundTrip so the bundled Wails event dispatcher
	// remains intact. Launches a second Thaw process with a .sql file path
	// sharing app1's isolated single-instance ID and verifies the second
	// process exits cleanly while app1 opens the file in a tab.
	t.Run("SingleInstanceFileHandoff", func(t *testing.T) {
		sqlFile := filepath.Join(t.TempDir(), "handoff_smoke.sql")
		if err := os.WriteFile(sqlFile, []byte("-- single-instance smoke\nSELECT 42;\n"), 0o600); err != nil {
			t.Fatalf("writing temp sql file: %v", err)
		}
		if err := app1.runSecondInstance(binaryPath, stateDir, sqlFile); err != nil {
			t.Fatalf("second instance handoff failed: %v", err)
		}
		pollUntil(t, 15*time.Second, "main window opened handoff_smoke.sql tab", func() (bool, error) {
			var found bool
			err := app1.evalJS(`
				return Array.from(document.querySelectorAll('[role="tab"]')).some(
					(el) => (el.textContent || '').includes('handoff_smoke.sql')
				);
			`, &found)
			return found, err
		})
	})

	// ── 2f. Single-instance thaw:// deep-link handoff (disconnected prompt) ──
	// Sends both a disallowed route (ignored fail-closed) and a valid object
	// deep link via a second instance while disconnected, verifying the main
	// window prompts to connect with the validated target and requested account.
	t.Run("SingleInstanceDeepLinkHandoff", func(t *testing.T) {
		if err := app1.runSecondInstance(
			binaryPath,
			stateDir,
			"thaw://execute/DROP%20TABLE%20USERS",
			"thaw://object/table/ANALYTICS/PUBLIC/ORDERS?account=acme-prod",
		); err != nil {
			t.Fatalf("second instance deep-link handoff failed: %v", err)
		}
		pollUntil(t, 15*time.Second, "Connect to open Thaw link prompt rendered", func() (bool, error) {
			var body string
			err := app1.evalJS(`return document.body.innerText || '';`, &body)
			if err != nil {
				return false, err
			}
			return strings.Contains(body, "Connect to open Thaw link") &&
				strings.Contains(body, "TABLE ANALYTICS.PUBLIC.ORDERS") &&
				strings.Contains(body, "Target account: acme-prod"), nil
		})
		// Dismiss the prompt cleanly so subsequent E2E subtests have an unobstructed workspace.
		var dismissed bool
		_ = app1.evalJS(`
			const btn = Array.from(document.querySelectorAll('.ant-modal-confirm-btns button')).find(
				(b) => (b.textContent || '').trim() === 'Cancel'
			);
			if (btn) { btn.click(); return true; }
			return false;
		`, &dismissed)
	})

	// ── 3. Live IPC round-trip ───────────────────────────────────────────────
	t.Run("LiveIPCRoundTrip", func(t *testing.T) {
		// Service 1: thaw/internal/app.App — static metadata and license persistence.
		var info struct {
			CompanyName    string `json:"companyName"`
			ProductName    string `json:"productName"`
			ProductVersion string `json:"productVersion"`
		}
		if err := app1.callBoundMethod("thaw/internal/app.App.GetAppInfo", &info); err != nil {
			t.Fatalf("GetAppInfo IPC failed: %v", err)
		}
		if info.ProductName != "Thaw" || info.CompanyName != "Technarion Oy" || info.ProductVersion == "" {
			t.Errorf("unexpected GetAppInfo response: %+v", info)
		}

		var accepted bool
		if err := app1.callBoundMethod("thaw/internal/app.App.IsLicenseAccepted", &accepted); err != nil {
			t.Fatalf("IsLicenseAccepted IPC failed: %v", err)
		}
		if !accepted {
			t.Errorf("expected IsLicenseAccepted() == true after accepting license")
		}

		// Service 2: thaw/internal/app.ConnectionService — connection state.
		var connected bool
		if err := app1.callBoundMethod("thaw/internal/app.ConnectionService.IsConnected", &connected); err != nil {
			t.Fatalf("ConnectionService.IsConnected IPC failed: %v", err)
		}
		if connected {
			t.Errorf("expected ConnectionService.IsConnected() == false without Snowflake login")
		}

		// Service 3: thaw/internal/app.QueryService — session query log state.
		var queryLogEnabled bool
		if err := app1.callBoundMethod("thaw/internal/app.QueryService.IsQueryLogEnabled", &queryLogEnabled); err != nil {
			t.Fatalf("QueryService.IsQueryLogEnabled IPC failed: %v", err)
		}
		if queryLogEnabled {
			t.Errorf("expected QueryService.IsQueryLogEnabled() == false by default")
		}

		// Service 4: thaw/internal/app.SettingsService — stateful config
		// round-trip (SaveEditorPrefs -> GetEditorPrefs).
		var prefs map[string]any
		if err := app1.callBoundMethod("thaw/internal/app.SettingsService.GetEditorPrefs", &prefs); err != nil {
			t.Fatalf("SettingsService.GetEditorPrefs IPC failed: %v", err)
		}
		prefs["keywordCase"] = "lower"
		prefs["indentSize"] = 4
		if err := app1.callBoundMethod("thaw/internal/app.SettingsService.SaveEditorPrefs", nil, prefs); err != nil {
			t.Fatalf("SettingsService.SaveEditorPrefs IPC failed: %v", err)
		}
		var roundTripped struct {
			KeywordCase string `json:"keywordCase"`
			IndentSize  int    `json:"indentSize"`
		}
		if err := app1.callBoundMethod("thaw/internal/app.SettingsService.GetEditorPrefs", &roundTripped); err != nil {
			t.Fatalf("second SettingsService.GetEditorPrefs IPC failed: %v", err)
		}
		if roundTripped.KeywordCase != "lower" || roundTripped.IndentSize != 4 {
			t.Errorf("editor prefs did not round-trip: got %+v, want keywordCase=lower indentSize=4", roundTripped)
		}

		// Service 5: thaw/internal/app.FilesystemService — verify extracted
		// infrastructure service responds over the live Wails IPC bridge.
		var platformOS string
		if err := app1.callBoundMethod("thaw/internal/app.FilesystemService.GetPlatformOS", &platformOS); err != nil {
			t.Fatalf("FilesystemService.GetPlatformOS IPC failed: %v", err)
		}
		if platformOS == "" {
			t.Errorf("expected non-empty GetPlatformOS response")
		}

		// Service 6: thaw/internal/app.ERDesignerService — pure join SQL helper.
		var joinSQL string
		if err := app1.callBoundMethod("thaw/internal/app.ERDesignerService.BuildJoinSQL", &joinSQL, map[string]any{
			"database":  "DB",
			"baseTable": map[string]any{"schema": "PUBLIC", "name": "ORDERS", "alias": "o"},
			"joins":     []any{},
			"columns":   []any{},
		}); err != nil {
			t.Fatalf("ERDesignerService.BuildJoinSQL IPC failed: %v", err)
		}
		if !strings.Contains(joinSQL, "ORDERS") {
			t.Errorf("expected BuildJoinSQL to reference ORDERS, got %q", joinSQL)
		}

		// Service 7: thaw/internal/app.DDLService — pure SQL quoting helper.
		var quoted string
		if err := app1.callBoundMethod("thaw/internal/app.DDLService.QuoteSqlText", &quoted, "it's ok"); err != nil {
			t.Fatalf("DDLService.QuoteSqlText IPC failed: %v", err)
		}
		if quoted != "'it''s ok'" {
			t.Errorf("DDLService.QuoteSqlText = %q, want 'it''s ok'", quoted)
		}

		// Service 8: thaw/internal/app.PolicyService — pure policy formatter.
		var authList string
		if err := app1.callBoundMethod("thaw/internal/app.PolicyService.FormatAuthPolicyList", &authList, []string{"PASSWORD", "OAUTH"}); err != nil {
			t.Fatalf("PolicyService.FormatAuthPolicyList IPC failed: %v", err)
		}
		if authList != "('PASSWORD', 'OAUTH')" {
			t.Errorf("PolicyService.FormatAuthPolicyList = %q, want ('PASSWORD', 'OAUTH')", authList)
		}

		// Service 9: thaw/internal/app.ObjectsService — function catalog lookup.
		var fnSuggestions []map[string]any
		if err := app1.callBoundMethod("thaw/internal/app.ObjectsService.GetFunctionSuggestions", &fnSuggestions, "SUM"); err != nil {
			t.Fatalf("ObjectsService.GetFunctionSuggestions IPC failed: %v", err)
		}

		// Service 10: thaw/internal/sqleditor.Service — verify SQL editor
		// service works over the live Wails IPC bridge too.
		var invalidMarkers []map[string]any
		if err := app1.callBoundMethod("thaw/internal/sqleditor.Service.AnalyzeSqlSyntax", &invalidMarkers, "SELECT 'unterminated"); err != nil {
			t.Fatalf("sqleditor.AnalyzeSqlSyntax(invalid) IPC failed: %v", err)
		}
		if len(invalidMarkers) == 0 {
			t.Errorf("expected syntax diagnostic marker for unterminated string literal, got none")
		}

		var ranges []map[string]any
		if err := app1.callBoundMethod("thaw/internal/sqleditor.Service.GetSqlStatementRanges", &ranges, "SELECT 1;\nSELECT 2;"); err != nil {
			t.Fatalf("sqleditor.GetSqlStatementRanges IPC failed: %v", err)
		}
		if len(ranges) != 2 {
			t.Errorf("expected 2 SQL statement ranges, got %d: %+v", len(ranges), ranges)
		}

		var keywords []string
		if err := app1.callBoundMethod("thaw/internal/sqleditor.Service.GetSnowflakeKeywords", &keywords); err != nil {
			t.Fatalf("sqleditor.GetSnowflakeKeywords IPC failed: %v", err)
		}
		if !slices.Contains(keywords, "SELECT") {
			t.Errorf("expected GetSnowflakeKeywords() to contain SELECT, got %d items", len(keywords))
		}
	})

	// ── 3a. UpdaterService wiring & dev-build guard (#463) ───────────────────
	t.Run("UpdaterServiceWiring", func(t *testing.T) {
		var status struct {
			UpdatesEnabled bool   `json:"updatesEnabled"`
			DevBuild       bool   `json:"devBuild"`
			CanSelfUpdate  bool   `json:"canSelfUpdate"`
			CurrentVersion string `json:"currentVersion"`
			SkippedVersion string `json:"skippedVersion"`
		}
		if err := app1.callBoundMethod("thaw/internal/app.UpdaterService.GetUpdaterStatus", &status); err != nil {
			t.Fatalf("UpdaterService.GetUpdaterStatus IPC failed: %v", err)
		}
		if !status.UpdatesEnabled || !status.DevBuild || status.CanSelfUpdate || status.CurrentVersion != "dev" {
			t.Fatalf("unexpected dev UpdaterStatus: %+v", status)
		}

		var checkRes struct {
			Available      bool   `json:"available"`
			CurrentVersion string `json:"currentVersion"`
			CanSelfUpdate  bool   `json:"canSelfUpdate"`
		}
		if err := app1.callBoundMethod("thaw/internal/app.UpdaterService.CheckForUpdate", &checkRes); err != nil {
			t.Fatalf("UpdaterService.CheckForUpdate IPC failed: %v", err)
		}
		if checkRes.Available || checkRes.CanSelfUpdate || checkRes.CurrentVersion != "dev" {
			t.Fatalf("unexpected dev CheckForUpdate result: %+v", checkRes)
		}

		// SkipVersion round-trip persists and clears cleanly.
		if err := app1.callBoundMethod("thaw/internal/app.UpdaterService.SkipVersion", nil, "v9.9.9"); err != nil {
			t.Fatalf("UpdaterService.SkipVersion(v9.9.9) IPC failed: %v", err)
		}
		if err := app1.callBoundMethod("thaw/internal/app.UpdaterService.GetUpdaterStatus", &status); err != nil {
			t.Fatalf("UpdaterService.GetUpdaterStatus after skip failed: %v", err)
		}
		if status.SkippedVersion != "9.9.9" {
			t.Errorf("SkippedVersion = %q, want 9.9.9", status.SkippedVersion)
		}
		if err := app1.callBoundMethod("thaw/internal/app.UpdaterService.SkipVersion", nil, ""); err != nil {
			t.Fatalf("UpdaterService.SkipVersion('') IPC failed: %v", err)
		}
	})

	// ── 3b. In-process multi-window ("Open Folder in New Window") ────────────
	t.Run("InProcessFolderWindow", func(t *testing.T) {
		folderDir := t.TempDir()
		var winID string
		if err := app1.callBoundMethod("thaw/internal/app.App.OpenFolderInNewWindow", &winID, folderDir); err != nil {
			t.Fatalf("OpenFolderInNewWindow IPC failed: %v", err)
		}
		if winID == "" || winID == "main" {
			t.Fatalf("unexpected secondary window ID %q", winID)
		}
		closed := false
		t.Cleanup(func() {
			if !closed {
				_, _ = app1.callToolRaw("window_control", map[string]any{
					"action": "close",
					"window": winID,
				})
			}
		})

		// Native Wails window list must now contain both "main" and winID with
		// valid dimensions (avoid asserting macOS NSWindowOcclusionStateVisible,
		// which is false whenever another app or Space occludes the window).
		var lastList []windowDescriptor
		t.Cleanup(func() {
			if t.Failed() {
				t.Logf("last windowsList: %+v", lastList)
			}
		})
		pollUntil(t, 15*time.Second, "two native windows with valid dimensions", func() (bool, error) {
			list, err := app1.windowsList()
			if err != nil {
				return false, err
			}
			lastList = list
			var foundMain, foundSec bool
			for _, w := range list {
				if w.Name == "main" && w.Width > 0 && w.Height > 0 {
					foundMain = true
				}
				if w.Name == winID && w.Width > 0 && w.Height > 0 {
					foundSec = true
				}
			}
			return len(list) == 2 && foundMain && foundSec, nil
		})

		// Verify the secondary window mounted its own React root with windowId + folder storageKey.
		pollUntil(t, 15*time.Second, "secondary window React root mounted with windowId and folder storageKey URL", func() (bool, error) {
			var state struct {
				WindowID   string `json:"windowId"`
				StorageKey string `json:"storageKey"`
				Mounted    bool   `json:"mounted"`
			}
			err := app1.callToolJSON("js_eval", map[string]any{
				"window":     winID,
				"timeout_ms": 5000,
				"js": `const p = new URLSearchParams(window.location.search);
				return {
					windowId: p.get('windowId') || '',
					storageKey: p.get('storageKey') || '',
					mounted: Boolean(document.querySelector('#root') && document.querySelector('#root').childElementCount > 0),
				};`,
			}, &state)
			if err != nil {
				return false, err
			}
			return state.Mounted && state.WindowID == winID && state.StorageKey == "folder:"+folderDir, nil
		})

		// Verify WindowManager metadata and per-window git config isolation.
		var wins []struct {
			ID                string `json:"id"`
			Mode              string `json:"mode"`
			Workdir           string `json:"workdir"`
			WorkdirOverridden bool   `json:"workdirOverridden"`
			IsMain            bool   `json:"isMain"`
		}
		if err := app1.callBoundMethod("thaw/internal/app.App.ListWindows", &wins); err != nil {
			t.Fatalf("ListWindows IPC failed: %v", err)
		}
		if len(wins) != 2 {
			t.Fatalf("ListWindows returned %d windows, want 2: %+v", len(wins), wins)
		}
		var gitCfg struct {
			ExportDir string `json:"exportDir"`
		}
		if err := app1.callBoundMethod("thaw/internal/app.GitService.GetGitConfigForWindow", &gitCfg, winID); err != nil {
			t.Fatalf("GetGitConfigForWindow(%q) IPC failed: %v", winID, err)
		}
		if gitCfg.ExportDir != folderDir {
			t.Errorf("GetGitConfigForWindow(%q).exportDir = %q, want %q", winID, gitCfg.ExportDir, folderDir)
		}

		// Close only the secondary folder window and confirm main remains alive.
		if _, err := app1.callToolRaw("window_control", map[string]any{
			"action": "close",
			"window": winID,
		}); err != nil {
			t.Fatalf("window_control close(%q) failed: %v", winID, err)
		}
		closed = true
		// First wait for Thaw's WindowManager (via Go IPC, avoiding Wails v3.1's
		// macOS windows_list -> windowZoomGet race while NSWindow is tearing down)
		// to remove the closed folder window, then verify Wails's native list.
		pollUntil(t, 10*time.Second, "WindowManager removes closed folder window", func() (bool, error) {
			var remaining []struct {
				ID string `json:"id"`
			}
			if err := app1.callBoundMethod("thaw/internal/app.App.ListWindows", &remaining); err != nil {
				return false, err
			}
			return len(remaining) == 1 && remaining[0].ID == "main", nil
		})
		time.Sleep(300 * time.Millisecond)
		pollUntil(t, 10*time.Second, "only main window remains after closing folder window", func() (bool, error) {
			list, err := app1.windowsList()
			if err != nil {
				return false, err
			}
			return len(list) == 1 && list[0].Name == "main", nil
		})
	})

	// ── 4. Window state persistence and restore ──────────────────────────────
	t.Run("WindowStatePersistenceAndRestore", func(t *testing.T) {
		const targetW, targetH = 1080, 720
		if _, err := app1.callToolRaw("window_control", map[string]any{
			"action": "set_size",
			"width":  targetW,
			"height": targetH,
		}); err != nil {
			t.Fatalf("window_control set_size failed: %v", err)
		}

		var settled windowDescriptor
		pollUntil(t, 10*time.Second, "window resize to 1080x720", func() (bool, error) {
			list, err := app1.windowsList()
			if err != nil || len(list) == 0 {
				return false, err
			}
			settled = list[0]
			return absInt(settled.Width-targetW) <= 50 && absInt(settled.Height-targetH) <= 80, nil
		})

		// Close cleanly so WindowClosing / ShouldQuit runs saveWindowStateOnce().
		if err := app1.closeAndWait(15 * time.Second); err != nil {
			t.Fatalf("app1 did not close cleanly: %v", err)
		}

		sessionPath := isolatedSessionPath(stateDir)
		rawSession, err := os.ReadFile(sessionPath)
		if err != nil {
			t.Fatalf("expected persisted window state at %s after clean close: %v", sessionPath, err)
		}
		var saved struct {
			X         int  `json:"x"`
			Y         int  `json:"y"`
			Width     int  `json:"width"`
			Height    int  `json:"height"`
			Maximized bool `json:"maximised"` //nolint:misspell // matches persisted session.json key
		}
		if err := json.Unmarshal(rawSession, &saved); err != nil {
			t.Fatalf("parsing %s: %v (raw=%s)", sessionPath, err, string(rawSession))
		}
		if absInt(saved.Width-settled.Width) > 50 || absInt(saved.Height-settled.Height) > 80 {
			t.Fatalf("persisted window state %+v does not match pre-close geometry %dx%d", saved, settled.Width, settled.Height)
		}
		if saved.Width == 1400 && saved.Height == 900 {
			t.Fatalf("persisted window state stayed at default 1400x900 instead of resized %dx%d", targetW, targetH)
		}

		// Relaunch with the same isolated state directory and confirm the
		// persisted window geometry (and accepted license) are restored.
		app2 := launchThaw(t, binaryPath, stateDir)

		var accepted bool
		if err := app2.callBoundMethod("thaw/internal/app.App.IsLicenseAccepted", &accepted); err != nil {
			t.Fatalf("app2 IsLicenseAccepted failed: %v", err)
		}
		if !accepted {
			t.Errorf("expected license acceptance to persist across relaunch")
		}

		var restored windowDescriptor
		pollUntil(t, 10*time.Second, "restored window size on relaunch", func() (bool, error) {
			list, err := app2.windowsList()
			if err != nil || len(list) == 0 {
				return false, err
			}
			restored = list[0]
			return absInt(restored.Width-saved.Width) <= 50 && absInt(restored.Height-saved.Height) <= 80, nil
		})
		t.Logf("window state round-trip verified: resized=%dx%d persisted=%dx%d restored=%dx%d",
			settled.Width, settled.Height, saved.Width, saved.Height, restored.Width, restored.Height)

		if err := app2.closeAndWait(15 * time.Second); err != nil {
			t.Fatalf("app2 did not close cleanly: %v", err)
		}
	})
}

// TestWailsE2EColdLaunchFileArg verifies that launching Thaw cold with a .sql
// file argument (as OS file associations do when Thaw is not yet running)
// starts cleanly on GTK4/AppKit/WebView2 without hanging during ServiceStartup,
// preserves the queued file across the first-launch license gate, and opens it
// in an editor tab once the workspace mounts.
func TestWailsE2EColdLaunchFileArg(t *testing.T) {
	binaryPath := buildOrLocateE2EBinary(t)
	stateDir := t.TempDir()
	sqlFile := filepath.Join(t.TempDir(), "cold_launch_smoke.sql")
	if err := os.WriteFile(sqlFile, []byte("-- cold-launch smoke\nSELECT 7;\n"), 0o600); err != nil {
		t.Fatalf("writing temp sql file: %v", err)
	}

	inst := launchThawWithArgs(t, binaryPath, stateDir, sqlFile)

	// Wait for the first-launch License Agreement gate and accept it.
	pollUntil(t, 15*time.Second, "License Agreement Accept button enabled", func() (bool, error) {
		var ready bool
		err := inst.evalJS(`
			const btn = Array.from(document.querySelectorAll('button')).find(
				(b) => (b.textContent || '').trim() === 'Accept'
			);
			return Boolean(btn && !btn.disabled);
		`, &ready)
		return ready, err
	})

	var clicked bool
	if err := inst.evalJS(`
		const btn = Array.from(document.querySelectorAll('button')).find(
			(b) => (b.textContent || '').trim() === 'Accept'
		);
		if (!btn) return false;
		btn.click();
		return true;
	`, &clicked); err != nil || !clicked {
		t.Fatalf("failed to click License Agreement Accept button: clicked=%v err=%v", clicked, err)
	}

	pollUntil(t, 15*time.Second, "cold-launched cold_launch_smoke.sql tab opened", func() (bool, error) {
		var found bool
		err := inst.evalJS(`
			return Array.from(document.querySelectorAll('[role="tab"]')).some(
				(el) => (el.textContent || '').includes('cold_launch_smoke.sql')
			);
		`, &found)
		return found, err
	})

	if err := inst.closeAndWait(15 * time.Second); err != nil {
		t.Fatalf("cold-launch instance did not close cleanly: %v", err)
	}
}

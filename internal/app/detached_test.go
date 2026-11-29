// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"thaw/internal/session"
)

func TestHandoffStoreOneShotTTLAndConcurrency(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	s := newHandoffStore(30 * time.Second)
	s.now = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}

	id, err := s.put("win-1", DetachedHandoff{Kind: "tab", Title: "SQL 1", TabID: "t1", Payload: `{"a":1}`})
	if err != nil {
		t.Fatalf("put failed: %v", err)
	}
	if id == "" {
		t.Fatal("expected non-empty handoff ID")
	}

	got, err := s.take(id)
	if err != nil {
		t.Fatalf("take failed: %v", err)
	}
	if got.ID != id || got.TabID != "t1" || got.Payload != `{"a":1}` {
		t.Fatalf("unexpected handoff: %+v", got)
	}
	// One-shot: second take fails.
	if _, err := s.take(id); !errors.Is(err, errHandoffNotFound) {
		t.Fatalf("second take error = %v, want errHandoffNotFound", err)
	}

	// TTL expiration.
	expiredID, err := s.put("win-2", DetachedHandoff{Kind: "result", Payload: `{}`})
	if err != nil {
		t.Fatalf("put expired failed: %v", err)
	}
	clockMu.Lock()
	now = now.Add(31 * time.Second)
	clockMu.Unlock()
	if _, err := s.take(expiredID); !errors.Is(err, errHandoffNotFound) {
		t.Fatalf("expired take error = %v, want errHandoffNotFound", err)
	}

	// deleteByWindow removes only entries belonging to that window.
	idA, _ := s.put("win-a", DetachedHandoff{Kind: "result", Payload: `{"w":"a"}`})
	idB, _ := s.put("win-b", DetachedHandoff{Kind: "result", Payload: `{"w":"b"}`})
	s.deleteByWindow("win-a")
	if _, err := s.take(idA); !errors.Is(err, errHandoffNotFound) {
		t.Fatalf("expected win-a handoff deleted, got err=%v", err)
	}
	if _, err := s.take(idB); err != nil {
		t.Fatalf("expected win-b handoff intact, got err=%v", err)
	}

	// Concurrent puts & takes under -race.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hid, err := s.put("win-race", DetachedHandoff{Kind: "tab", Payload: `{}`})
			if err != nil {
				t.Errorf("concurrent put: %v", err)
				return
			}
			if _, err := s.take(hid); err != nil {
				t.Errorf("concurrent take: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestDetachAndReattachTabPreservesSessionOwnership(t *testing.T) {
	a, mainWin, created, createdMu := newTestMultiWindowApp(t)

	// Main window owns tab-1 with a live (idle) tabSession.
	a.SyncWindowTabs(MainWindowID, []string{"tab-1", "tab-2"})
	ts := &tabSession{shared: true}
	a.tabSessions.Store("tab-1", ts)

	// Detach tab-1 into a new native window.
	winID, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindTab),
		Title:          "Orders Query",
		SourceWindowID: MainWindowID,
		TabID:          "tab-1",
		Payload:        `{"tab":{"id":"tab-1","sql":"SELECT 1"}}`,
	})
	if err != nil {
		t.Fatalf("DetachWindow failed: %v", err)
	}
	if winID == "" || winID == MainWindowID {
		t.Fatalf("unexpected detached window ID: %q", winID)
	}

	// Verify URL matches ?windowId=...&mode=detached&handoff=<id>.
	createdMu.Lock()
	detachedWin := created[winID]
	createdMu.Unlock()
	if detachedWin == nil {
		t.Fatalf("expected fakeNativeWindow created for %s", winID)
	}
	parsedURL, err := url.Parse(detachedWin.opts.url)
	if err != nil {
		t.Fatalf("parse detached URL %q: %v", detachedWin.opts.url, err)
	}
	q := parsedURL.Query()
	if q.Get("windowId") != winID || q.Get("mode") != "detached" || q.Get("handoff") == "" {
		t.Fatalf("unexpected detached URL %q", detachedWin.opts.url)
	}

	// Tab ownership transferred atomically to winID.
	if got := a.windowMgr.ownerOfTab("tab-1"); got != winID {
		t.Fatalf("ownerOfTab(tab-1) = %q, want %q", got, winID)
	}

	// Source window subsequently syncs its remaining tabs (without tab-1): must
	// NOT clear winID's ownership of tab-1.
	a.SyncWindowTabs(MainWindowID, []string{"tab-2"})
	if got := a.windowMgr.ownerOfTab("tab-1"); got != winID {
		t.Fatalf("ownerOfTab(tab-1) after source SyncWindowTabs = %q, want %q", got, winID)
	}

	// Duplicate detach of the same tab focuses the existing detached window.
	dupID, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindTab),
		Title:          "Orders Query",
		SourceWindowID: MainWindowID,
		TabID:          "tab-1",
		Payload:        `{"tab":{"id":"tab-1"}}`,
	})
	if err != nil {
		t.Fatalf("duplicate DetachWindow failed: %v", err)
	}
	if dupID != winID {
		t.Fatalf("duplicate DetachWindow returned %q, want existing %q", dupID, winID)
	}

	// Detached window retrieves the one-shot handoff payload.
	handoff, err := a.TakeDetachedHandoff(q.Get("handoff"))
	if err != nil {
		t.Fatalf("TakeDetachedHandoff failed: %v", err)
	}
	if handoff.TabID != "tab-1" || handoff.SourceWindowID != MainWindowID || handoff.Kind != "tab" {
		t.Fatalf("unexpected handoff: %+v", handoff)
	}

	// Re-attach transfers tab-1 back to MainWindowID, emits window:reattach,
	// focuses main, closes detachedWin, and leaves tabSession intact even when
	// WindowClosing subsequently cleans up winID.
	if err := a.ReattachWindow(ReattachRequest{
		WindowID:       winID,
		TargetWindowID: MainWindowID,
		Kind:           string(DetachedKindTab),
		Title:          "Orders Query",
		TabID:          "tab-1",
		Payload:        `{"tab":{"id":"tab-1","sql":"SELECT 2"}}`,
	}); err != nil {
		t.Fatalf("ReattachWindow failed: %v", err)
	}

	if !detachedWin.closed {
		t.Fatal("expected detached native window Close() to be called on re-attach")
	}
	// Simulate Wails firing WindowClosing after Close().
	if !a.windowMgr.handleWindowClosing(winID) {
		t.Fatal("expected handleWindowClosing on re-attached window to succeed")
	}

	// tabSession MUST still exist (reused, never closed) and belong to main!
	if _, ok := a.tabSessions.Load("tab-1"); !ok {
		t.Fatal("tabSession for tab-1 was unexpectedly closed during re-attach")
	}
	if got := a.windowMgr.ownerOfTab("tab-1"); got != MainWindowID {
		t.Fatalf("ownerOfTab(tab-1) after re-attach = %q, want %q", got, MainWindowID)
	}

	// Main window received window:reattach with a valid handoff ID.
	events := mainWin.snapshotEvents()
	var reattachEvt *WindowReattachPayload
	for _, ev := range events {
		if ev.name == "window:reattach" {
			p, ok := ev.data.(WindowReattachPayload)
			if !ok {
				t.Fatalf("unexpected window:reattach payload type %T", ev.data)
			}
			reattachEvt = &p
		}
	}
	if reattachEvt == nil {
		t.Fatalf("expected window:reattach event on main window, got %+v", events)
	}
	reattachHandoff, err := a.TakeDetachedHandoff(reattachEvt.HandoffID)
	if err != nil {
		t.Fatalf("TakeDetachedHandoff(reattach) failed: %v", err)
	}
	if !strings.Contains(reattachHandoff.Payload, "SELECT 2") {
		t.Fatalf("unexpected reattach payload: %q", reattachHandoff.Payload)
	}
}

func TestDetachBlocksRunningQueryAndRollsBackOnFactoryError(t *testing.T) {
	a, _, _, _ := newTestMultiWindowApp(t)
	a.SyncWindowTabs(MainWindowID, []string{"tab-run", "tab-fail"})

	// Running query blocks detach.
	runningSession := &tabSession{shared: true, queryDone: make(chan struct{})}
	a.tabSessions.Store("tab-run", runningSession)
	if _, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindTab),
		Title:          "Running",
		SourceWindowID: MainWindowID,
		TabID:          "tab-run",
		Payload:        `{}`,
	}); err == nil {
		t.Fatal("expected error detaching tab with running query")
	}

	// Rollback on native window creation failure restores tab ownership.
	origFactory := a.windowFactory
	a.windowFactory = func(windowCreateOpts) (nativeWindow, error) {
		return nil, errors.New("boom")
	}
	defer func() { a.windowFactory = origFactory }()

	if _, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindTab),
		Title:          "Failing",
		SourceWindowID: MainWindowID,
		TabID:          "tab-fail",
		Payload:        `{}`,
	}); err == nil {
		t.Fatal("expected error when windowFactory fails")
	}
	if got := a.windowMgr.ownerOfTab("tab-fail"); got != MainWindowID {
		t.Fatalf("ownerOfTab(tab-fail) after rollback = %q, want %q", got, MainWindowID)
	}
}

func TestWorkspaceRoutingSkipsDetachedWindowAndFolderDedup(t *testing.T) {
	a, mainWin, created, createdMu := newTestMultiWindowApp(t)
	folderDir := t.TempDir()

	// Open a folder window.
	folderWinID, err := a.OpenFolderInNewWindow(folderDir)
	if err != nil {
		t.Fatalf("OpenFolderInNewWindow failed: %v", err)
	}
	createdMu.Lock()
	folderWin := created[folderWinID]
	createdMu.Unlock()

	// Detach an ER diagram from the folder window (inherits folderDir workdir).
	erWinID, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindERDiagram),
		Title:          "ER Diagram — ANALYTICS",
		SourceWindowID: folderWinID,
		Payload:        `{"database":"ANALYTICS"}`,
	})
	if err != nil {
		t.Fatalf("DetachWindow(er-diagram) failed: %v", err)
	}
	createdMu.Lock()
	erWin := created[erWinID]
	createdMu.Unlock()

	// Focusing the detached ER window:
	// 1. emitToActiveWindow delivers to the detached window (e.g. menu:save / about)
	// 2. emitToWorkspaceWindow delivers to the last focused workspace window (folderWin), NOT erWin!
	a.windowMgr.setFocused(erWinID)
	a.emitToActiveWindow("menu:about")
	a.emitToWorkspaceWindow("menu:new-tab")

	erEvents := erWin.snapshotEvents()
	if len(erEvents) != 1 || erEvents[0].name != "menu:about" {
		t.Fatalf("detached ER window events = %+v, want only [menu:about]", erEvents)
	}
	folderEvents := folderWin.snapshotEvents()
	if len(folderEvents) != 1 || folderEvents[0].name != "menu:new-tab" {
		t.Fatalf("folder window events = %+v, want [menu:new-tab]", folderEvents)
	}

	// Close the folder window; OpenSQLInWorkspaceWindow should fall back to main!
	a.windowMgr.handleWindowClosing(folderWinID)
	if err := a.OpenSQLInWorkspaceWindow(folderWinID, "SELECT * FROM ORDERS"); err != nil {
		t.Fatalf("OpenSQLInWorkspaceWindow fallback failed: %v", err)
	}
	mainEvents := mainWin.snapshotEvents()
	foundOpenSQL := false
	for _, ev := range mainEvents {
		if ev.name == "window:open-sql" {
			if p, ok := ev.data.(WindowOpenSQLPayload); ok && p.SQL == "SELECT * FROM ORDERS" {
				foundOpenSQL = true
			}
		}
	}
	if !foundOpenSQL {
		t.Fatalf("expected window:open-sql on main window, got %+v", mainEvents)
	}

	// Re-opening folderDir while erWin (which inherited folderDir) is still open
	// MUST open a new folder window rather than focusing the detached ER window.
	reopenedFolderID, err := a.OpenFolderInNewWindow(folderDir)
	if err != nil {
		t.Fatalf("reopen folder failed: %v", err)
	}
	if reopenedFolderID == erWinID {
		t.Fatalf("OpenFolderInNewWindow matched detached window %q instead of opening folder window", erWinID)
	}
}

func TestClosingDetachedTabAutoReattachesAndGuardsUnsavedQuit(t *testing.T) {
	a, mainWin, _, _ := newTestMultiWindowApp(t)

	a.SyncWindowTabs(MainWindowID, []string{"tab-edit"})
	a.tabSessions.Store("tab-edit", &tabSession{shared: true})

	winID, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindTab),
		Title:          "Draft Query",
		SourceWindowID: MainWindowID,
		TabID:          "tab-edit",
		Dirty:          true,
		Payload:        `{"tab":{"id":"tab-edit","sql":"SELECT 1"}}`,
	})
	if err != nil {
		t.Fatalf("DetachWindow failed: %v", err)
	}

	// Simulate user editing the detached tab before clicking the OS close button.
	a.UpdateDetachedTabState(winID, "Draft Query", true, `{"tab":{"id":"tab-edit","sql":"SELECT 999"}}`)

	// OS close button (handleWindowClosing) must auto-reattach to main with the
	// latest edits and keep tabSession alive.
	if !a.windowMgr.handleWindowClosing(winID) {
		t.Fatal("expected handleWindowClosing to succeed with auto-reattach")
	}
	if _, ok := a.tabSessions.Load("tab-edit"); !ok {
		t.Fatal("expected tabSession to stay alive on OS-close auto-reattach")
	}
	if got := a.windowMgr.ownerOfTab("tab-edit"); got != MainWindowID {
		t.Fatalf("ownerOfTab(tab-edit) = %q, want %q", got, MainWindowID)
	}

	var reattachEvt *WindowReattachPayload
	for _, ev := range mainWin.snapshotEvents() {
		if ev.name == "window:reattach" {
			p := ev.data.(WindowReattachPayload)
			reattachEvt = &p
		}
	}
	if reattachEvt == nil {
		t.Fatal("expected window:reattach event on main after OS close of detached tab")
	}
	h, err := a.TakeDetachedHandoff(reattachEvt.HandoffID)
	if err != nil {
		t.Fatalf("TakeDetachedHandoff failed: %v", err)
	}
	if !strings.Contains(h.Payload, "SELECT 999") {
		t.Fatalf("auto-reattach payload = %q, want latest edit SELECT 999", h.Payload)
	}

	// Now detach again and verify:
	// 1) handleShouldQuit prompts when a detached tab has unsaved changes.
	// 2) If main closes first (no workspace window remains), closing the dirty
	//    detached tab prompts before discarding.
	winID2, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindTab),
		Title:          "Unsaved Scratch",
		SourceWindowID: MainWindowID,
		TabID:          "tab-edit",
		Dirty:          true,
		Payload:        `{"tab":{"id":"tab-edit","sql":"SELECT 42"}}`,
	})
	if err != nil {
		t.Fatalf("second DetachWindow failed: %v", err)
	}

	prompts := 0
	a.confirmDialogFn = func(opts confirmDialogOpts) (string, error) {
		prompts++
		return "Cancel", nil
	}
	if a.windowMgr.handleShouldQuit() {
		t.Fatal("expected handleShouldQuit to cancel when user declines dirty detached tab prompt")
	}
	if prompts != 1 {
		t.Fatalf("expected 1 quit confirm prompt, got %d", prompts)
	}

	// Close main so no workspace window exists; closing dirty winID2 must prompt.
	if !a.windowMgr.handleWindowClosing(MainWindowID) {
		t.Fatal("expected main window to close")
	}
	if a.windowMgr.handleWindowClosing(winID2) {
		t.Fatal("expected closing orphaned dirty detached tab to cancel when user declines prompt")
	}
	if prompts != 2 {
		t.Fatalf("expected 2 total confirm prompts, got %d", prompts)
	}

	// Confirming closes cleanly.
	a.confirmDialogFn = func(opts confirmDialogOpts) (string, error) {
		return "Close anyway", nil
	}
	if !a.windowMgr.handleWindowClosing(winID2) {
		t.Fatal("expected orphaned dirty detached tab to close when user confirms")
	}
}

func TestResultReattachDoesNotReassignTabOwnershipOrBlockOnRunningQuery(t *testing.T) {
	a, _, _, _ := newTestMultiWindowApp(t)

	// Detach tab-1 into detached window tabWinID.
	a.SyncWindowTabs(MainWindowID, []string{"tab-1"})
	tabWinID, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindTab),
		Title:          "Query 1",
		SourceWindowID: MainWindowID,
		TabID:          "tab-1",
		Payload:        `{"tab":{"id":"tab-1","sql":"SELECT 1"}}`,
	})
	if err != nil {
		t.Fatalf("DetachWindow(tab) failed: %v", err)
	}

	// Detach a result grid from tab-1 (referencing main as workspace source).
	resWinID, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindResult),
		Title:          "Results — Query 1",
		SourceWindowID: MainWindowID,
		TabID:          "tab-1", // must be ignored for result kind
		Payload:        `{"title":"Results","sql":"SELECT 1","sourceTabId":"tab-1","result":{"columns":["A"],"rows":[[1]],"rowsAffected":1}}`,
	})
	if err != nil {
		t.Fatalf("DetachWindow(result) failed: %v", err)
	}
	if got := a.windowMgr.ownerOfTab("tab-1"); got != tabWinID {
		t.Fatalf("ownerOfTab(tab-1) after result detach = %q, want %q", got, tabWinID)
	}

	// Start a running query on tab-1 inside tabWinID.
	a.tabSessions.Store("tab-1", &tabSession{shared: true, queryDone: make(chan struct{})})

	// Re-attaching the result window MUST succeed even while tab-1 is running,
	// and MUST NOT steal tabOwner["tab-1"] away from tabWinID!
	if err := a.ReattachWindow(ReattachRequest{
		WindowID:       resWinID,
		TargetWindowID: MainWindowID,
		Kind:           string(DetachedKindResult),
		Title:          "Results — Query 1",
		TabID:          "tab-1", // even if passed, Go ignores TabID for non-tab kinds
		Payload:        `{"title":"Results","sql":"SELECT 1","sourceTabId":"tab-1","result":{"columns":["A"],"rows":[[1]],"rowsAffected":1}}`,
	}); err != nil {
		t.Fatalf("ReattachWindow(result) failed while source tab running: %v", err)
	}
	if got := a.windowMgr.ownerOfTab("tab-1"); got != tabWinID {
		t.Fatalf("ownerOfTab(tab-1) after result re-attach = %q, want %q", got, tabWinID)
	}
}

func TestDetachCascadeFromMaximizedSavedStateUsesDefaultSize(t *testing.T) {
	a, _, created, createdMu := newTestMultiWindowApp(t)

	if err := session.SaveWindowStateFor(detachedSessionKey(DetachedKindResult), session.WindowState{
		X:         0,
		Y:         0,
		Width:     2560,
		Height:    1440,
		Maximized: true,
	}); err != nil {
		t.Fatalf("SaveWindowStateFor failed: %v", err)
	}

	win1, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindResult),
		Title:          "Results 1",
		SourceWindowID: MainWindowID,
		Payload:        `{"result":{"columns":[],"rows":[],"rowsAffected":0}}`,
	})
	if err != nil {
		t.Fatalf("first DetachWindow failed: %v", err)
	}
	win2, err := a.DetachWindow(DetachRequest{
		Kind:           string(DetachedKindResult),
		Title:          "Results 2",
		SourceWindowID: MainWindowID,
		Payload:        `{"result":{"columns":[],"rows":[],"rowsAffected":0}}`,
	})
	if err != nil {
		t.Fatalf("second DetachWindow failed: %v", err)
	}

	createdMu.Lock()
	w1 := created[win1]
	w2 := created[win2]
	createdMu.Unlock()

	if !w1.opts.maximized {
		t.Errorf("first detached window expected maximized=true, got false")
	}
	defW, defH := defaultDetachedWindowSize(DetachedKindResult)
	if w2.opts.maximized || w2.opts.width != defW || w2.opts.height != defH {
		t.Errorf("second detached window opts = (%dx%d maximized=%v), want default (%dx%d maximized=false)",
			w2.opts.width, w2.opts.height, w2.opts.maximized, defW, defH)
	}
}

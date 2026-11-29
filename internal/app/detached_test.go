// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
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

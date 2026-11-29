// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"thaw/internal/logger"
	"thaw/internal/session"
)

// DetachedKind identifies the UI surface rendered inside a detached native window.
type DetachedKind string

const (
	// DetachedKindTab is a detached SQL / code / diff editor tab.
	DetachedKindTab DetachedKind = "tab"
	// DetachedKindNotebook is a detached Snowpark Python/SQL notebook tab.
	DetachedKindNotebook DetachedKind = "notebook"
	// DetachedKindResult is a detached query result grid.
	DetachedKindResult DetachedKind = "result"
	// DetachedKindERDiagram is a detached ER diagram viewer.
	DetachedKindERDiagram DetachedKind = "er-diagram"
)

func isValidDetachedKind(kind string) bool {
	switch DetachedKind(kind) {
	case DetachedKindTab, DetachedKindNotebook, DetachedKindResult, DetachedKindERDiagram:
		return true
	default:
		return false
	}
}

// kindOwnsTabSession reports whether a detached window of kind owns a
// Snowflake tabSession / notebook kernel (and therefore transfers tabOwner).
// Result and ER-diagram windows never own or reassign a tab session.
func kindOwnsTabSession(kind DetachedKind) bool {
	return kind == DetachedKindTab || kind == DetachedKindNotebook
}

func defaultDetachedWindowSize(kind DetachedKind) (int, int) {
	switch kind {
	case DetachedKindERDiagram:
		return 1200, 820
	case DetachedKindResult:
		return 1100, 720
	default:
		return 1150, 800
	}
}

func detachedSessionKey(kind DetachedKind) string {
	return "detached:" + string(kind)
}

func buildDetachedWindowURL(winID, handoffID string) string {
	q := url.Values{}
	q.Set("windowId", winID)
	q.Set("mode", string(WindowModeDetached))
	q.Set("handoff", handoffID)
	return "/?" + q.Encode()
}

// DetachRequest describes a tab, notebook, result grid, or ER diagram to open
// in a dedicated native detached window.
type DetachRequest struct {
	Kind           string `json:"kind"`
	Title          string `json:"title"`
	SourceWindowID string `json:"sourceWindowId"`
	TabID          string `json:"tabId"`
	Dirty          bool   `json:"dirty"`
	Payload        string `json:"payload"`
}

// DetachedHandoff is the short-lived one-shot payload retrieved by a detached
// window on mount (or by a workspace window when a detached window re-attaches).
type DetachedHandoff struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Title          string `json:"title"`
	SourceWindowID string `json:"sourceWindowId"`
	TabID          string `json:"tabId"`
	Payload        string `json:"payload"`
}

// ReattachRequest carries the latest state of a detached window back to its
// source workspace window (or another open workspace window if the source
// closed) before closing the detached window.
type ReattachRequest struct {
	WindowID       string `json:"windowId"`
	TargetWindowID string `json:"targetWindowId"`
	Kind           string `json:"kind"`
	Title          string `json:"title"`
	TabID          string `json:"tabId"`
	Payload        string `json:"payload"`
}

// WindowReattachPayload is the Wails event payload for "window:reattach",
// notifying a workspace window to retrieve the re-attached handoff and restore
// the tab, notebook, result grid, or ER diagram.
type WindowReattachPayload struct {
	HandoffID string `json:"handoffId"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	TabID     string `json:"tabId"`
}

// WindowOpenSQLPayload is the Wails event payload for "window:open-sql",
// asking a workspace window to open generated SQL in a new scratch tab (e.g.
// "Open in Editor" from a detached ER diagram or detached result window).
type WindowOpenSQLPayload struct {
	SQL string `json:"sql"`
}

const defaultHandoffTTL = 2 * time.Minute

var errHandoffNotFound = errors.New("detached window handoff not found or expired")

type handoffEntry struct {
	windowID  string
	data      DetachedHandoff
	expiresAt time.Time
}

// handoffStore holds short-lived one-shot payloads transferred between native
// windows during detach and re-attach. Entries are deleted immediately on first
// retrieval, on TTL expiry, or when the destination window closes.
type handoffStore struct {
	mu      sync.Mutex
	entries map[string]handoffEntry
	ttl     time.Duration
	now     func() time.Time
}

func newHandoffStore(ttl time.Duration) *handoffStore {
	if ttl <= 0 {
		ttl = defaultHandoffTTL
	}
	return &handoffStore{
		entries: make(map[string]handoffEntry),
		ttl:     ttl,
		now:     time.Now,
	}
}

func newHandoffID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate handoff id: %w", err)
	}
	return hex.EncodeToString(buf[:]), nil
}

func (s *handoffStore) pruneExpiredLocked(now time.Time) {
	for id, entry := range s.entries {
		if !now.Before(entry.expiresAt) {
			delete(s.entries, id)
		}
	}
}

func (s *handoffStore) put(windowID string, data DetachedHandoff) (string, error) {
	id, err := newHandoffID()
	if err != nil {
		return "", err
	}
	data.ID = id

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.pruneExpiredLocked(now)
	s.entries[id] = handoffEntry{
		windowID:  windowID,
		data:      data,
		expiresAt: now.Add(s.ttl),
	}
	return id, nil
}

func (s *handoffStore) take(id string) (*DetachedHandoff, error) {
	if id == "" {
		return nil, errHandoffNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.pruneExpiredLocked(now)
	entry, ok := s.entries[id]
	if !ok {
		return nil, errHandoffNotFound
	}
	delete(s.entries, id)
	out := entry.data
	return &out, nil
}

func (s *handoffStore) delete(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	delete(s.entries, id)
	s.mu.Unlock()
}

func (s *handoffStore) deleteByWindow(windowID string) {
	if windowID == "" {
		return
	}
	s.mu.Lock()
	for id, entry := range s.entries {
		if entry.windowID == windowID {
			delete(s.entries, id)
		}
	}
	s.mu.Unlock()
}

// resolveReattachTargetLocked chooses a live non-detached workspace window to
// receive a re-attached surface or generated SQL. Caller must hold wm.mu.
func (wm *WindowManager) resolveReattachTargetLocked(preferredID string) (string, nativeWindow) {
	if preferredID != "" {
		if rec, ok := wm.windows[preferredID]; ok && rec.mode != WindowModeDetached {
			return preferredID, rec.native
		}
	}
	if rec, ok := wm.windows[MainWindowID]; ok && rec.mode != WindowModeDetached {
		return MainWindowID, rec.native
	}
	if wm.lastWorkspaceFocused != "" {
		if rec, ok := wm.windows[wm.lastWorkspaceFocused]; ok && rec.mode != WindowModeDetached {
			return wm.lastWorkspaceFocused, rec.native
		}
	}
	ids := make([]string, 0, len(wm.windows))
	for id, rec := range wm.windows {
		if rec.mode != WindowModeDetached {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "", nil
	}
	slices.Sort(ids)
	return ids[0], wm.windows[ids[0]].native
}

func (wm *WindowManager) isTabRunning(tabID string) bool {
	if tabID == "" || wm.app == nil {
		return false
	}
	val, ok := wm.app.tabSessions.Load(tabID)
	if !ok {
		return false
	}
	return isTabSessionRunning(val.(*tabSession))
}

func (wm *WindowManager) detachWindow(req DetachRequest) (string, error) {
	if !isValidDetachedKind(req.Kind) {
		return "", fmt.Errorf("unsupported detach kind: %q", req.Kind)
	}
	if strings.TrimSpace(req.Payload) == "" {
		return "", errors.New("detach payload is required")
	}

	kind := DetachedKind(req.Kind)
	sourceID := normalizeWindowID(req.SourceWindowID)
	effectiveTabID := ""
	if kindOwnsTabSession(kind) {
		effectiveTabID = req.TabID
	}

	// Guard tabs/notebooks: never split an in-flight query across windows, and
	// focus an existing detached window if this tab was already detached.
	if effectiveTabID != "" {
		if wm.isTabRunning(effectiveTabID) {
			return "", errors.New("cannot detach tab while a query is running")
		}
		wm.mu.RLock()
		var existingID string
		var existingNative nativeWindow
		if ownerID, owned := wm.tabOwner[effectiveTabID]; owned {
			if rec, ok := wm.windows[ownerID]; ok && rec.mode == WindowModeDetached {
				existingID = ownerID
				existingNative = rec.native
			}
		}
		wm.mu.RUnlock()
		if existingID != "" {
			if existingNative != nil {
				existingNative.Focus()
			}
			wm.setFocused(existingID)
			return existingID, nil
		}
	}

	winID := fmt.Sprintf("win-%d", wm.nextID.Add(1))
	sessionKey := detachedSessionKey(kind)
	rawTitle := strings.TrimSpace(req.Title)
	title := "Thaw"
	if rawTitle != "" {
		title = "Thaw — " + rawTitle
	}

	handoffID, err := wm.handoffs.put(winID, DetachedHandoff{
		Kind:           req.Kind,
		Title:          rawTitle,
		SourceWindowID: sourceID,
		TabID:          effectiveTabID,
		Payload:        req.Payload,
	})
	if err != nil {
		return "", err
	}

	defaultW, defaultH := defaultDetachedWindowSize(kind)
	opts := windowCreateOpts{
		id:     winID,
		title:  title,
		url:    buildDetachedWindowURL(winID, handoffID),
		width:  defaultW,
		height: defaultH,
	}

	// Count existing detached windows sharing sessionKey so multiple detached
	// windows of the same kind cascade cleanly instead of stacking identically.
	wm.mu.RLock()
	sameKindCount := 0
	var inheritedWorkdir string
	if srcRec, ok := wm.windows[sourceID]; ok {
		inheritedWorkdir = srcRec.workdir
	}
	for _, rec := range wm.windows {
		if rec.mode == WindowModeDetached && rec.sessionKey == sessionKey {
			sameKindCount++
		}
	}
	wm.mu.RUnlock()

	if saved, ok := session.LoadWindowStateFor(sessionKey); ok {
		if sameKindCount == 0 {
			opts.width = saved.Width
			opts.height = saved.Height
			opts.x = saved.X
			opts.y = saved.Y
			opts.hasPosition = !saved.Maximized
			opts.maximized = saved.Maximized
		} else if !saved.Maximized {
			opts.width = saved.Width
			opts.height = saved.Height
			opts.x = saved.X + 28*sameKindCount
			opts.y = saved.Y + 28*sameKindCount
			opts.hasPosition = true
		} else if activeNative := wm.nativeFor(wm.activeWindowID()); activeNative != nil {
			// Saved geometry was maximized: fall back to default dimensions so
			// the cascaded window does not hang off-screen.
			ax, ay := activeNative.Position()
			if ax > 0 || ay > 0 {
				opts.x = ax + 28*sameKindCount
				opts.y = ay + 28*sameKindCount
				opts.hasPosition = true
			}
		}
	} else if activeNative := wm.nativeFor(wm.activeWindowID()); activeNative != nil {
		ax, ay := activeNative.Position()
		if ax > 0 || ay > 0 {
			opts.x = ax + 36
			opts.y = ay + 36
			opts.hasPosition = true
		}
	}

	// Pre-register the detached window and atomically transfer tab ownership
	// BEFORE creating the native window so the source window's subsequent
	// SyncWindowTabs never drops or closes this tab's session.
	var prevTabOwner string
	wm.mu.Lock()
	rec := &windowRecord{
		id:                winID,
		title:             title,
		mode:              WindowModeDetached,
		sessionKey:        sessionKey,
		workdir:           inheritedWorkdir,
		workdirOverridden: true,
		sourceWindowID:    sourceID,
		detachKind:        kind,
		latestTabID:       effectiveTabID,
		latestTitle:       rawTitle,
		latestPayload:     req.Payload,
		dirty:             kindOwnsTabSession(kind) && req.Dirty,
		tabs:              make(map[string]struct{}),
	}
	if effectiveTabID != "" {
		if prev, existed := wm.tabOwner[effectiveTabID]; existed {
			prevTabOwner = prev
			if prevRec, ok := wm.windows[prev]; ok {
				delete(prevRec.tabs, effectiveTabID)
			}
		}
		rec.tabs[effectiveTabID] = struct{}{}
		wm.tabOwner[effectiveTabID] = winID
	}
	wm.windows[winID] = rec
	wm.mu.Unlock()

	native, err := wm.app.createNativeWindow(opts)
	if err != nil {
		// Roll back handoff, window record, and tab ownership.
		wm.handoffs.delete(handoffID)
		wm.mu.Lock()
		delete(wm.windows, winID)
		if effectiveTabID != "" && wm.tabOwner[effectiveTabID] == winID {
			if prevTabOwner != "" {
				if prevRec, ok := wm.windows[prevTabOwner]; ok {
					prevRec.tabs[effectiveTabID] = struct{}{}
					wm.tabOwner[effectiveTabID] = prevTabOwner
				} else {
					delete(wm.tabOwner, effectiveTabID)
				}
			} else {
				delete(wm.tabOwner, effectiveTabID)
			}
		}
		wm.mu.Unlock()
		return "", err
	}

	wm.attachNative(winID, native)
	wm.setFocused(winID)
	logger.L.Info("detached window opened", "windowId", winID, "kind", req.Kind, "sourceWindowId", sourceID, "tabId", effectiveTabID)
	return winID, nil
}

func (wm *WindowManager) takeDetachedHandoff(handoffID string) (*DetachedHandoff, error) {
	return wm.handoffs.take(handoffID)
}

func (wm *WindowManager) updateDetachedTabState(windowID, title string, dirty bool, payload string) {
	windowID = strings.TrimSpace(windowID)
	if windowID == "" || windowID == MainWindowID {
		return
	}
	wm.mu.Lock()
	if rec, ok := wm.windows[windowID]; ok && rec.mode == WindowModeDetached && kindOwnsTabSession(rec.detachKind) {
		if t := strings.TrimSpace(title); t != "" {
			rec.latestTitle = t
		}
		rec.dirty = dirty
		if strings.TrimSpace(payload) != "" {
			rec.latestPayload = payload
		}
	}
	wm.mu.Unlock()
}

// tryAutoReattachDetachedTab hands a closing detached tab/notebook window's
// latest snapshot and live tabSession/kernel back to an open workspace window.
// Returns true when re-attached (so the caller skips dirty prompts and does
// not close the tab session), or false when no workspace window is available.
func (wm *WindowManager) tryAutoReattachDetachedTab(windowID string) bool {
	wm.mu.Lock()
	detachedRec, exists := wm.windows[windowID]
	if !exists || detachedRec.mode != WindowModeDetached || !kindOwnsTabSession(detachedRec.detachKind) || detachedRec.reattached {
		wm.mu.Unlock()
		return false
	}
	if strings.TrimSpace(detachedRec.latestPayload) == "" {
		wm.mu.Unlock()
		return false
	}
	targetID, targetNative := wm.resolveReattachTargetLocked(detachedRec.sourceWindowID)
	if targetID == "" {
		wm.mu.Unlock()
		return false
	}
	kind := string(detachedRec.detachKind)
	title := detachedRec.latestTitle
	tabID := detachedRec.latestTabID
	payload := detachedRec.latestPayload

	detachedRec.reattached = true
	if tabID != "" {
		delete(detachedRec.tabs, tabID)
		if targetRec, ok := wm.windows[targetID]; ok {
			if targetRec.tabs == nil {
				targetRec.tabs = make(map[string]struct{})
			}
			targetRec.tabs[tabID] = struct{}{}
		}
		wm.tabOwner[tabID] = targetID
	}
	wm.mu.Unlock()

	handoffID, err := wm.handoffs.put(targetID, DetachedHandoff{
		Kind:           kind,
		Title:          title,
		SourceWindowID: windowID,
		TabID:          tabID,
		Payload:        payload,
	})
	if err != nil {
		// Restore ownership on unexpected RNG error.
		wm.mu.Lock()
		if dRec, ok := wm.windows[windowID]; ok {
			dRec.reattached = false
			if tabID != "" {
				if dRec.tabs == nil {
					dRec.tabs = make(map[string]struct{})
				}
				dRec.tabs[tabID] = struct{}{}
				wm.tabOwner[tabID] = windowID
			}
		}
		if tabID != "" {
			if tRec, ok := wm.windows[targetID]; ok {
				delete(tRec.tabs, tabID)
			}
		}
		wm.mu.Unlock()
		return false
	}

	wm.saveWindowStateOnce(windowID)
	wm.app.emitToWindow(targetID, "window:reattach", WindowReattachPayload{
		HandoffID: handoffID,
		Kind:      kind,
		Title:     title,
		TabID:     tabID,
	})
	if targetNative != nil {
		targetNative.Focus()
	}
	wm.setFocused(targetID)
	logger.L.Info("auto-reattached detached window on close", "windowId", windowID, "targetWindowId", targetID, "kind", kind, "tabId", tabID)
	return true
}

func (wm *WindowManager) reattachWindow(req ReattachRequest) error {
	if !isValidDetachedKind(req.Kind) {
		return fmt.Errorf("unsupported re-attach kind: %q", req.Kind)
	}
	if strings.TrimSpace(req.Payload) == "" {
		return errors.New("re-attach payload is required")
	}
	winID := strings.TrimSpace(req.WindowID)
	if winID == "" || winID == MainWindowID {
		return errors.New("cannot re-attach the main window")
	}
	kind := DetachedKind(req.Kind)
	effectiveTabID := ""
	if kindOwnsTabSession(kind) {
		effectiveTabID = req.TabID
	}
	if effectiveTabID != "" && wm.isTabRunning(effectiveTabID) {
		return errors.New("cannot re-attach tab while a query is running")
	}

	// Resolve target workspace window and transfer tab ownership atomically
	// BEFORE closing the detached window so cleanupWindow will not cancel or
	// close the live tabSession or notebook kernel.
	wm.mu.Lock()
	detachedRec, detachedExists := wm.windows[winID]
	if !detachedExists || detachedRec.mode != WindowModeDetached {
		wm.mu.Unlock()
		return fmt.Errorf("window %q is not an open detached window", winID)
	}
	preferredTarget := req.TargetWindowID
	if preferredTarget == "" {
		preferredTarget = detachedRec.sourceWindowID
	}
	targetID, targetNative := wm.resolveReattachTargetLocked(preferredTarget)
	if targetID == "" {
		wm.mu.Unlock()
		return errors.New("no workspace window is open to re-attach into")
	}
	detachedNative := detachedRec.native
	detachedRec.reattached = true
	if effectiveTabID != "" {
		delete(detachedRec.tabs, effectiveTabID)
		if targetRec, ok := wm.windows[targetID]; ok {
			if targetRec.tabs == nil {
				targetRec.tabs = make(map[string]struct{})
			}
			targetRec.tabs[effectiveTabID] = struct{}{}
		}
		wm.tabOwner[effectiveTabID] = targetID
	}
	wm.mu.Unlock()

	handoffID, err := wm.handoffs.put(targetID, DetachedHandoff{
		Kind:           req.Kind,
		Title:          strings.TrimSpace(req.Title),
		SourceWindowID: winID,
		TabID:          effectiveTabID,
		Payload:        req.Payload,
	})
	if err != nil {
		// Restore tab ownership back to the detached window on failure.
		wm.mu.Lock()
		if dRec, ok := wm.windows[winID]; ok {
			dRec.reattached = false
			if effectiveTabID != "" {
				if dRec.tabs == nil {
					dRec.tabs = make(map[string]struct{})
				}
				dRec.tabs[effectiveTabID] = struct{}{}
				wm.tabOwner[effectiveTabID] = winID
			}
		}
		if effectiveTabID != "" {
			if tRec, ok := wm.windows[targetID]; ok {
				delete(tRec.tabs, effectiveTabID)
			}
		}
		wm.mu.Unlock()
		return err
	}

	wm.saveWindowStateOnce(winID)

	wm.app.emitToWindow(targetID, "window:reattach", WindowReattachPayload{
		HandoffID: handoffID,
		Kind:      req.Kind,
		Title:     strings.TrimSpace(req.Title),
		TabID:     effectiveTabID,
	})
	if targetNative != nil {
		targetNative.Focus()
	}
	wm.setFocused(targetID)

	if detachedNative != nil {
		detachedNative.Close()
	} else {
		wm.cleanupWindow(winID)
	}
	logger.L.Info("re-attached detached window", "windowId", winID, "targetWindowId", targetID, "kind", req.Kind, "tabId", effectiveTabID)
	return nil
}

func (wm *WindowManager) openSQLInWorkspaceWindow(targetWindowID, sql string) error {
	wm.mu.RLock()
	targetID, targetNative := wm.resolveReattachTargetLocked(targetWindowID)
	wm.mu.RUnlock()
	if targetID == "" {
		return errors.New("no workspace window is open")
	}
	wm.app.emitToWindow(targetID, "window:open-sql", WindowOpenSQLPayload{SQL: sql})
	if targetNative != nil {
		targetNative.Focus()
	}
	wm.setFocused(targetID)
	return nil
}

// ── Wails-bound detached-window IPC methods on App ────────────────────────────

// DetachWindow opens a SQL/code tab, notebook, result grid, or ER diagram in a
// dedicated in-process native window and returns the new window ID.
func (a *App) DetachWindow(req DetachRequest) (string, error) {
	if a.windowMgr == nil {
		return "", errRuntimeNotInitialized
	}
	return a.windowMgr.detachWindow(req)
}

// TakeDetachedHandoff retrieves and consumes a one-shot handoff payload by ID.
func (a *App) TakeDetachedHandoff(handoffID string) (*DetachedHandoff, error) {
	if a.windowMgr == nil {
		return nil, errRuntimeNotInitialized
	}
	return a.windowMgr.takeDetachedHandoff(handoffID)
}

// ReattachWindow returns a detached window's latest state to its source
// workspace window (or another open workspace window), transfers any tab
// session ownership back without closing the live session/kernel, focuses the
// target window, and closes the detached window.
func (a *App) ReattachWindow(req ReattachRequest) error {
	if a.windowMgr == nil {
		return errRuntimeNotInitialized
	}
	return a.windowMgr.reattachWindow(req)
}

// OpenSQLInWorkspaceWindow opens SQL in a new scratch tab inside the preferred
// (or active) workspace window and brings it to focus. Used by detached ER
// diagram and result windows.
func (a *App) OpenSQLInWorkspaceWindow(targetWindowID string, sql string) error {
	if a.windowMgr == nil {
		return errRuntimeNotInitialized
	}
	return a.windowMgr.openSQLInWorkspaceWindow(targetWindowID, sql)
}

// SetWindowTitleForWindow updates the native title bar of windowID.
func (a *App) SetWindowTitleForWindow(windowID string, title string) {
	if a.windowMgr == nil {
		return
	}
	a.windowMgr.setTitle(windowID, title)
}

// UpdateDetachedTabState records the latest edited tab/notebook snapshot and
// dirty flag for a detached window so OS window close can auto-reattach it
// without data loss (and app quit / orphan close can confirm unsaved edits).
func (a *App) UpdateDetachedTabState(windowID string, title string, dirty bool, payload string) {
	if a.windowMgr == nil {
		return
	}
	a.windowMgr.updateDetachedTabState(windowID, title, dirty, payload)
}

// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	goruntime "runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	wailsdock "github.com/wailsapp/wails/v3/pkg/services/dock"
	wailsnotifications "github.com/wailsapp/wails/v3/pkg/services/notifications"
	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"

	"thaw/internal/logger"
	"thaw/internal/updater"
)

// errRuntimeNotInitialized is returned by dialog helpers when invoked without a
// live Wails application (e.g. unit tests that construct App directly).
var errRuntimeNotInitialized = errors.New("wails runtime not initialized")

// wailsWindowAdapter wraps a Wails v3 *application.WebviewWindow to satisfy
// WindowManager's nativeWindow interface without leaking Wails imports into
// windows.go.
type wailsWindowAdapter struct {
	w *application.WebviewWindow
}

func wrapWailsWindow(w *application.WebviewWindow) nativeWindow {
	if w == nil {
		return nil
	}
	return &wailsWindowAdapter{w: w}
}

func (a *wailsWindowAdapter) SetTitle(title string) { a.w.SetTitle(title) }
func (a *wailsWindowAdapter) Size() (int, int)      { return a.w.Size() }
func (a *wailsWindowAdapter) Position() (int, int)  { return a.w.Position() }
func (a *wailsWindowAdapter) IsMaximised() bool     { return a.w.IsMaximised() }
func (a *wailsWindowAdapter) IsFocused() bool       { return a.w.IsFocused() }
func (a *wailsWindowAdapter) Focus() {
	if a.w.IsMinimised() { //nolint:misspell // upstream Wails v3 API spelling
		a.w.UnMinimise() //nolint:misspell // upstream Wails v3 API spelling
	}
	if !a.w.IsVisible() {
		a.w.Show()
	}
	a.w.Focus()
}
func (a *wailsWindowAdapter) Close()                { a.w.Close() }

func (a *wailsWindowAdapter) dispatchEvent(name string, data any) {
	a.w.DispatchWailsEvent(&application.CustomEvent{
		Name: name,
		Data: data,
	})
}

func (a *wailsWindowAdapter) rawWailsWindow() application.Window {
	return a.w
}

// fileFilter describes one file-type filter in native open/save dialogs.
// Kept decoupled from application.FileFilter so domain binding files in
// internal/app/ do not import Wails directly.
type fileFilter struct {
	displayName string
	pattern     string
}

// openDialogOpts configures open-file, multi-file, and directory dialogs.
type openDialogOpts struct {
	title                string
	defaultDirectory     string
	filters              []fileFilter
	canCreateDirectories bool
}

// saveDialogOpts configures native save-file dialogs.
type saveDialogOpts struct {
	title           string
	defaultFilename string
	filters         []fileFilter
}

// confirmDialogOpts configures native confirmation (question) message dialogs.
type confirmDialogOpts struct {
	title         string
	message       string
	buttons       []string
	defaultButton string
	cancelButton  string
}

func toWailsFilters(filters []fileFilter) []application.FileFilter {
	if len(filters) == 0 {
		return nil
	}
	out := make([]application.FileFilter, len(filters))
	for i, f := range filters {
		out[i] = application.FileFilter{
			DisplayName: f.displayName,
			Pattern:     f.pattern,
		}
	}
	return out
}

func hasWildcardFilter(filters []fileFilter) bool {
	for _, f := range filters {
		for _, part := range strings.Split(f.pattern, ";") {
			p := strings.TrimSpace(part)
			if p == "*" || p == "*.*" {
				return true
			}
		}
	}
	return false
}

// toOpenFileFilters converts dialog filters for Wails v3 open-file dialogs and
// returns (filters, allowsOtherFileTypes).
//
// On macOS, Wails v3's OpenPanelDelegate checks [filename hasSuffix:allowedExt]
// whenever Filters is non-empty and treats "*.*" as literal suffix ".*", greying
// out arbitrary and extensionless files (e.g. ~/.ssh/id_ed25519). When filters
// are empty or include a catch-all "*.*"/"*" entry, omitting Filters on darwin
// lets OpenPanelDelegate enable every file while Windows/Linux keep the full
// filter dropdown.
func toOpenFileFilters(filters []fileFilter, goos string) ([]application.FileFilter, bool) {
	if len(filters) == 0 {
		return nil, true
	}
	if hasWildcardFilter(filters) {
		if goos == "darwin" {
			return nil, true
		}
		return toWailsFilters(filters), true
	}
	return toWailsFilters(filters), false
}

// isDialogCancelled reports whether err represents a user cancellation from a
// native file/directory dialog. On Windows, Wails v3 returns cfd.ErrorCancelled
// (British-spelled upstream error string) whereas macOS and Linux return
// ("", nil); normalizing here keeps all platforms consistent for callers.
func isDialogCancelled(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "cancelled by user") //nolint:misspell // exact upstream cfd.ErrorCancelled message
}

func packEventData(data []any) any {
	if len(data) == 1 {
		return data[0]
	}
	if len(data) > 1 {
		return data
	}
	return nil
}

// emit broadcasts a Wails runtime event to all open windows (and Go-side
// listeners). It is a no-op when App has no Wails application (e.g. in unit tests).
func (a *App) emit(eventName string, data ...any) {
	if a.wailsApp == nil {
		return
	}
	a.wailsApp.Event.Emit(eventName, data...)
}

// emitToWindow dispatches a Wails custom event exclusively to windowID and
// reports whether a live native window received it. If windowID is no longer
// open or has no attached native window, it returns false rather than
// broadcasting to another window.
func (a *App) emitToWindow(windowID, eventName string, data ...any) bool {
	if a.windowMgr == nil {
		return false
	}
	native := a.windowMgr.nativeFor(windowID)
	if native == nil {
		return false
	}
	native.dispatchEvent(eventName, packEventData(data))
	return true
}

// emitToActiveWindow dispatches a Wails custom event to the currently focused
// native window (falling back to the last-focused or main window). Used for
// menu actions, interactive prompts, and app-level modals so multi-window
// sessions do not duplicate dialogs or tabs across every open window.
func (a *App) emitToActiveWindow(eventName string, data ...any) {
	if a.windowMgr != nil {
		id := a.windowMgr.activeWindowID()
		if native := a.windowMgr.nativeFor(id); native != nil {
			native.dispatchEvent(eventName, packEventData(data))
			return
		}
	}
	a.emit(eventName, data...)
}

// emitToWorkspaceWindow dispatches a Wails custom event to the currently
// focused workspace window (main or folder), bypassing detached windows so
// workspace-only menu actions and MCP UI events are never dropped when a
// detached result grid or ER diagram has OS focus.
func (a *App) emitToWorkspaceWindow(eventName string, data ...any) {
	if a.windowMgr != nil {
		id := a.windowMgr.activeWorkspaceWindowID()
		if native := a.windowMgr.nativeFor(id); native != nil {
			native.dispatchEvent(eventName, packEventData(data))
			return
		}
	}
	a.emit(eventName, data...)
}

// focusedNativeWindowID queries Wails for the currently focused native window's
// Name (which equals its WindowManager ID). Returns "" when no Wails runtime is
// active or no window currently has OS focus.
func (a *App) focusedNativeWindowID() string {
	if a.wailsApp == nil {
		return ""
	}
	if cur := a.wailsApp.Window.Current(); cur != nil {
		return cur.Name()
	}
	return ""
}

// activeWailsWindow returns the Wails Window that should parent native file
// dialogs: the currently focused window, falling back to WindowManager's active
// window handle (accessed strictly under WindowManager's lock).
func (a *App) activeWailsWindow() application.Window {
	if a.wailsApp != nil {
		if cur := a.wailsApp.Window.Current(); cur != nil {
			return cur
		}
	}
	if a.windowMgr != nil {
		if native := a.windowMgr.nativeFor(a.windowMgr.activeWindowID()); native != nil {
			if provider, ok := native.(interface{ rawWailsWindow() application.Window }); ok {
				return provider.rawWailsWindow()
			}
		}
	}
	return nil
}

// createNativeWindow constructs a Wails v3 WebviewWindow from opts, attaches
// focus/ready/closing hooks, and returns it wrapped as a nativeWindow.
func (a *App) createNativeWindow(opts windowCreateOpts) (nativeWindow, error) {
	if a.windowFactory != nil {
		return a.windowFactory(opts)
	}
	if a.wailsApp == nil {
		return nil, errRuntimeNotInitialized
	}

	winOpts := application.WebviewWindowOptions{
		Name:               opts.id,
		Title:              opts.title,
		Width:              opts.width,
		Height:             opts.height,
		BackgroundColour:   application.NewRGB(18, 18, 18),
		UseApplicationMenu: true,
		URL:                opts.url,
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarHiddenInset,
		},
	}

	restoreMaximizedOnMac := false
	if opts.maximized {
		if goruntime.GOOS == "darwin" {
			// On macOS Wails v3 calls windowCenter() right after
			// StartState=WindowStateMaximised on the still-hidden window,
			// canceling the zoom animation before Show(). Maximize once
			// the window is shown in WindowRuntimeReady instead.
			restoreMaximizedOnMac = true
		} else {
			// Do not combine WindowStateMaximised with WindowXY: Wails calls
			// setPosition(X, Y) after maximizing on Windows, shifting the
			// maximized window off-frame.
			winOpts.StartState = application.WindowStateMaximised
		}
	} else if opts.hasPosition {
		winOpts.InitialPosition = application.WindowXY
		winOpts.X = opts.x
		winOpts.Y = opts.y
	}

	win := a.wailsApp.Window.NewWithOptions(winOpts)

	win.OnWindowEvent(events.Common.WindowFocus, func(_ *application.WindowEvent) {
		a.windowMgr.setFocused(opts.id)
		if a.workNotifier != nil {
			a.workNotifier.OnWindowFocused(opts.id)
		}
	})

	win.OnWindowEvent(events.Common.WindowLostFocus, func(_ *application.WindowEvent) {
		a.windowMgr.setBlurred(opts.id)
	})

	// On macOS, Wails v3 activates the app at ApplicationDidFinishLaunching
	// (before the window is visible) and later calls Show() using only
	// makeKeyAndOrderFront: without re-activating the app — leaving the window
	// behind the launching terminal/IDE during `wails3 dev`. Focus once on
	// initial runtime ready to bring the window to the foreground (and apply
	// any deferred macOS maximize).
	var initialReadyOnce sync.Once
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(_ *application.WindowEvent) {
		initialReadyOnce.Do(func() {
			if restoreMaximizedOnMac {
				win.Maximise() //nolint:misspell // upstream Wails v3 API spelling
			}
			win.Show()
			win.Focus()
			if opts.id == MainWindowID {
				go a.onMainWindowRuntimeReady()
			}
		})
	})

	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !a.windowMgr.handleWindowClosing(opts.id) {
			e.Cancel()
		}
	})

	// For secondary windows opened after wailsApp.Run(), NewWithOptions starts
	// loading the embedded URL immediately; on macOS, WebViewDidFinishNavigation
	// can occasionally complete before Wails registers its internal Show()
	// callback. Calling Show()+Focus() explicitly here guarantees the new window
	// is always visible and focused.
	if opts.id != MainWindowID {
		win.Show()
		win.Focus()
	}

	return wrapWailsWindow(win), nil
}

// onEvent subscribes to a Wails custom event emitted from the frontend. It is a
// no-op when App has no Wails application.
func (a *App) onEvent(eventName string, callback func(data any)) {
	if a.wailsApp == nil {
		return
	}
	a.wailsApp.Event.On(eventName, func(ev *application.CustomEvent) {
		callback(ev.Data)
	})
}

// openFileDialog opens a native single-file picker.
func (a *App) openFileDialog(opts openDialogOpts) (string, error) {
	if a.wailsApp == nil {
		return "", errRuntimeNotInitialized
	}
	wailsFilters, allowsOther := toOpenFileFilters(opts.filters, goruntime.GOOS)
	dopts := &application.OpenFileDialogOptions{
		Title:                opts.title,
		Message:              opts.title,
		Directory:            opts.defaultDirectory,
		CanChooseFiles:       true,
		CanChooseDirectories: false,
		CanCreateDirectories: opts.canCreateDirectories,
		Filters:              wailsFilters,
		AllowsOtherFileTypes: allowsOther,
	}
	if w := a.activeWailsWindow(); w != nil {
		dopts.Window = w
	}
	path, err := a.wailsApp.Dialog.OpenFileWithOptions(dopts).PromptForSingleSelection()
	if isDialogCancelled(err) {
		return "", nil
	}
	return path, err
}

// openMultipleFilesDialog opens a native multi-file picker.
func (a *App) openMultipleFilesDialog(opts openDialogOpts) ([]string, error) {
	if a.wailsApp == nil {
		return nil, errRuntimeNotInitialized
	}
	wailsFilters, allowsOther := toOpenFileFilters(opts.filters, goruntime.GOOS)
	dopts := &application.OpenFileDialogOptions{
		Title:                   opts.title,
		Message:                 opts.title,
		Directory:               opts.defaultDirectory,
		CanChooseFiles:          true,
		CanChooseDirectories:    false,
		CanCreateDirectories:    opts.canCreateDirectories,
		AllowsMultipleSelection: true,
		Filters:                 wailsFilters,
		AllowsOtherFileTypes:    allowsOther,
	}
	if w := a.activeWailsWindow(); w != nil {
		dopts.Window = w
	}
	paths, err := a.wailsApp.Dialog.OpenFileWithOptions(dopts).PromptForMultipleSelection()
	if isDialogCancelled(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	if paths == nil {
		return []string{}, nil
	}
	return paths, nil
}

// saveFileDialog opens a native save-file dialog.
func (a *App) saveFileDialog(opts saveDialogOpts) (string, error) {
	if a.wailsApp == nil {
		return "", errRuntimeNotInitialized
	}
	dopts := &application.SaveFileDialogOptions{
		Title:                opts.title,
		Message:              opts.title,
		Filename:             opts.defaultFilename,
		CanCreateDirectories: true,
		Filters:              toWailsFilters(opts.filters),
	}
	if w := a.activeWailsWindow(); w != nil {
		dopts.Window = w
	}
	path, err := a.wailsApp.Dialog.SaveFileWithOptions(dopts).PromptForSingleSelection()
	if isDialogCancelled(err) {
		return "", nil
	}
	return path, err
}

// openDirectoryDialog opens a native folder picker.
func (a *App) openDirectoryDialog(opts openDialogOpts) (string, error) {
	if a.wailsApp == nil {
		return "", errRuntimeNotInitialized
	}
	dopts := &application.OpenFileDialogOptions{
		Title:                opts.title,
		Message:              opts.title,
		Directory:            opts.defaultDirectory,
		CanChooseFiles:       false,
		CanChooseDirectories: true,
		CanCreateDirectories: opts.canCreateDirectories,
	}
	if w := a.activeWailsWindow(); w != nil {
		dopts.Window = w
	}
	path, err := a.wailsApp.Dialog.OpenFileWithOptions(dopts).PromptForSingleSelection()
	if isDialogCancelled(err) {
		return "", nil
	}
	return path, err
}

// confirmDialog displays a native question dialog and returns the clicked button label.
func (a *App) confirmDialog(opts confirmDialogOpts) (string, error) {
	if a.confirmDialogFn != nil {
		return a.confirmDialogFn(opts)
	}
	if a.wailsApp == nil {
		return "", errRuntimeNotInitialized
	}
	if len(opts.buttons) == 0 {
		return opts.cancelButton, nil
	}
	dlg := a.wailsApp.Dialog.Question().
		SetTitle(opts.title).
		SetMessage(opts.message)

	// Deliberately do NOT AttachToWindow: on macOS an attached alert runs
	// asynchronously via beginSheetModalForWindow and Show() returns before the
	// user clicks, whereas an unattached alert runs synchronously via runModal.
	// On Linux (GTK4), Show() dispatches asynchronously and returns immediately;
	// marking a cancel button ensures Escape and window-close also invoke the
	// button callback, so waiting on <-resultCh works on all platforms.
	resultCh := make(chan string, 1)
	var once sync.Once
	cancelAssigned := false
	var lastBtn *application.Button
	for _, label := range opts.buttons {
		lbl := label
		btn := dlg.AddButton(lbl).OnClick(func() {
			once.Do(func() {
				resultCh <- lbl
			})
		})
		if lbl == opts.defaultButton {
			btn.SetAsDefault()
		}
		if lbl == opts.cancelButton {
			btn.SetAsCancel()
			cancelAssigned = true
		}
		lastBtn = btn
	}
	if !cancelAssigned && lastBtn != nil {
		lastBtn.SetAsCancel()
	}

	dlg.Show()

	return <-resultCh, nil
}

// setWindowTitle updates the main native window title bar text.
func (a *App) setWindowTitle(title string) {
	if a.windowMgr == nil {
		return
	}
	a.windowMgr.setTitle(MainWindowID, title)
}

// showApp unhides the application on macOS (e.g. after Cmd+H) on the AppKit
// main thread before focusing a window on second-instance launch or OS
// open-file delivery. On Windows and Linux, nativeWindow.Focus() already
// unminimizes, shows, and focuses via Wails's InvokeSync — avoiding Wails
// v3.1.0's Linux wailsApp.Show() which runs off the GTK main thread and
// dereferences a nil GList when no GTK windows exist.
func (a *App) showApp() {
	if a.wailsApp == nil || goruntime.GOOS != "darwin" {
		return
	}
	if a.launch != nil && !a.launch.isRuntimeReady() {
		return
	}
	if a.windowMgr == nil || len(a.windowMgr.listWindows()) == 0 {
		return
	}
	application.InvokeSync(func() {
		a.wailsApp.Show()
	})
}

// quit terminates the Wails application.
func (a *App) quit() {
	if a.wailsApp == nil {
		return
	}
	a.wailsApp.Quit()
}

// logErrorf logs a formatted error message through the Wails runtime logger.
func (a *App) logErrorf(format string, args ...any) {
	if a.wailsApp == nil || a.wailsApp.Logger == nil {
		return
	}
	a.wailsApp.Logger.Error(fmt.Sprintf(format, args...))
}

// wailsOSNotifier wraps Wails v3's NotificationService behind the Wails-free
// osNotifier interface so notifications.go stays outside the shell-import set.
type wailsOSNotifier struct {
	svc         *wailsnotifications.NotificationService
	hasCategory bool
}

func (n *wailsOSNotifier) CheckAuthorization() (bool, error) {
	return n.svc.CheckNotificationAuthorization()
}

func (n *wailsOSNotifier) RequestAuthorization() (bool, error) {
	return n.svc.RequestNotificationAuthorization()
}

func (n *wailsOSNotifier) Send(opts osNotificationOpts) error {
	wopts := wailsnotifications.NotificationOptions{
		ID:         opts.ID,
		Title:      opts.Title,
		Body:       opts.Body,
		CategoryID: opts.CategoryID,
		Data:       opts.Data,
	}
	if n.hasCategory && opts.CategoryID != "" {
		return n.svc.SendNotificationWithActions(wopts)
	}
	return n.svc.SendNotification(wopts)
}

func (n *wailsOSNotifier) Shutdown() error {
	return n.svc.ServiceShutdown()
}

// wailsDockBadger wraps Wails v3's macOS DockService behind dockBadger.
type wailsDockBadger struct {
	svc *wailsdock.DockService
}

func (d *wailsDockBadger) SetBadge(label string) error { return d.svc.SetBadge(label) }
func (d *wailsDockBadger) RemoveBadge() error          { return d.svc.RemoveBadge() }
func (d *wailsDockBadger) Shutdown() error             { return d.svc.ServiceShutdown() }

// friendlyNotificationUnavailableReason turns low-level Wails startup errors
// (e.g. unbundled macOS dev binary or headless Linux without D-Bus) into an
// actionable user-facing message for the Notifications settings modal.
func friendlyNotificationUnavailableReason(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "bundle identifier"):
		return "Desktop notifications require a bundled macOS .app (unavailable in unbundled dev or test binaries)."
	case strings.Contains(lower, "session bus"):
		return "Desktop notifications require a running desktop D-Bus notification daemon."
	default:
		return "Desktop notifications are unavailable on this system: " + msg
	}
}

// initNativeNotifications starts Wails v3's native NotificationService softly:
// failures (such as running an unbundled macOS binary under `wails3 dev` / E2E
// tests, or headless Linux without D-Bus) are logged and surfaced as a status
// reason rather than aborting application startup.
func (a *App) initNativeNotifications(ctx context.Context, onResponse func(id, actionID string, userInfo map[string]any)) (osNotifier, string) {
	if a.wailsApp == nil {
		return nil, "Wails desktop runtime is not active."
	}
	svc := wailsnotifications.New()
	if err := svc.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		logger.L.Info("native desktop notifications unavailable", "err", err)
		return nil, friendlyNotificationUnavailableReason(err)
	}

	hasCategory := true
	if err := svc.RegisterNotificationCategory(wailsnotifications.NotificationCategory{
		ID: workNotificationCategoryID,
		Actions: []wailsnotifications.NotificationAction{
			{
				ID:    workNotificationActionOpen,
				Title: "Show in Thaw",
			},
		},
	}); err != nil {
		hasCategory = false
		logger.L.Warn("failed to register notification category; falling back to basic notifications", "err", err)
	}

	svc.OnNotificationResponse(func(res wailsnotifications.NotificationResult) {
		if res.Error != nil {
			logger.L.Debug("notification response callback error", "err", res.Error)
			return
		}
		if onResponse != nil {
			onResponse(res.Response.ID, res.Response.ActionIdentifier, res.Response.UserInfo)
		}
	})

	return &wailsOSNotifier{svc: svc, hasCategory: hasCategory}, ""
}

// initNativeDock initializes Wails v3's macOS DockService for optional badge
// counts. Returns nil on non-macOS platforms or when no Wails runtime is active.
func (a *App) initNativeDock(ctx context.Context) dockBadger {
	if a.wailsApp == nil || goruntime.GOOS != "darwin" {
		return nil
	}
	svc := wailsdock.New()
	if err := svc.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		logger.L.Warn("macOS dock service unavailable", "err", err)
		return nil
	}
	return &wailsDockBadger{svc: svc}
}

// wailsSystemTray wraps Wails v3's *application.SystemTray behind osSystemTray
// so tray.go stays outside the Wails shell-import boundary.
type wailsSystemTray struct {
	tray        *application.SystemTray
	hasApplied  bool
	lastLabel   string
	lastTooltip string
}

func (w *wailsSystemTray) Apply(snap traySnapshot) {
	if w.tray == nil {
		return
	}
	if !w.hasApplied || snap.Label != w.lastLabel {
		w.tray.SetLabel(snap.Label)
		w.lastLabel = snap.Label
	}
	if !w.hasApplied || snap.Tooltip != w.lastTooltip {
		w.tray.SetTooltip(snap.Tooltip)
		w.lastTooltip = snap.Tooltip
	}
	// trayController.worker already diffs snapshots with traySnapshotEqual
	// before calling Apply, so reaching here means the menu changed.
	w.tray.SetMenu(buildWailsTrayMenu(snap.Menu))
	w.hasApplied = true
}

func (w *wailsSystemTray) Destroy() {
	if w.tray == nil {
		return
	}
	tray := w.tray
	w.tray = nil
	if goruntime.GOOS == "windows" {
		// On Windows, SystemTray.Destroy() calls w32.DestroyWindow(hwnd)
		// without InvokeSync; run it on the UI thread that owns the HWND.
		// Live toggle-off invokes Destroy() from the tray worker goroutine
		// (off the UI thread); app shutdown skips Destroy() and lets Wails's
		// cleanup() tear down remaining trays on the UI thread.
		application.InvokeSync(func() {
			tray.Destroy()
		})
		return
	}
	tray.Destroy()
}

func buildWailsTrayMenu(items []trayMenuItemSpec) *application.Menu {
	m := application.NewMenu()
	populateWailsTrayMenu(m, items)
	return m
}

func populateWailsTrayMenu(m *application.Menu, items []trayMenuItemSpec) {
	for _, spec := range items {
		if spec.Separator {
			m.AddSeparator()
			continue
		}
		if len(spec.Submenu) > 0 {
			sub := m.AddSubmenu(spec.Label)
			populateWailsTrayMenu(sub, spec.Submenu)
			continue
		}
		item := m.Add(spec.Label)
		if spec.Disabled {
			item.SetEnabled(false)
		}
		if spec.OnClick != nil {
			cb := spec.OnClick
			item.OnClick(func(_ *application.Context) {
				// Always dispatch tray actions off the OS UI main thread so
				// InvokeSync, confirmDialog, Connect/Disconnect, and Quit
				// cannot deadlock AppKit, Win32, or GTK4.
				go cb()
			})
		}
	}
}

// initNativeSystemTray reports whether the host environment can display a
// Wails v3 system tray and returns a factory invoked on opt-in. Because the
// Wails event loop is already running when the factory runs, SystemTray.New()
// creates and starts the native status item immediately and the icon, click
// handler, and initial menu are applied right after.
func (a *App) initNativeSystemTray() (factory osSystemTrayFactory, available bool, unavailableReason string) {
	if a.wailsApp == nil {
		return nil, false, "Wails desktop runtime is not active."
	}
	if goruntime.GOOS == "linux" && !linuxSessionBusAvailable(os.Getenv, os.Stat, os.Getuid()) {
		logger.L.Info("native system tray unavailable: no Linux D-Bus session bus detected")
		return nil, false, "System tray requires a running desktop D-Bus session bus."
	}
	factory = func(icons TrayIcons, onPrimaryClick func()) (osSystemTray, string) {
		if a.wailsApp == nil {
			return nil, "Wails desktop runtime is not active."
		}
		if goruntime.GOOS == "linux" && !linuxSessionBusAvailable(os.Getenv, os.Stat, os.Getuid()) {
			return nil, "System tray requires a running desktop D-Bus session bus."
		}
		if goruntime.GOOS == "darwin" {
			// Use a direct AppKit NSStatusItem with statusItem.menu permanently
			// attached on macOS so left-click opens the menu even when another
			// app is active (working around Wails v3.1.0's local NSEvent monitor
			// + synthesized mouseDown: path that fails on macOS 27 when unfocused).
			if nativeTray, ok := newNativeDarwinSystemTray(icons); ok {
				return nativeTray, ""
			}
		}
		tray := a.wailsApp.SystemTray.New()
		if tray == nil {
			return nil, "System tray could not be initialized on this system."
		}
		switch goruntime.GOOS {
		case "darwin":
			if len(icons.Template) > 0 {
				tray.SetTemplateIcon(icons.Template)
			}
		case "windows":
			if len(icons.Light) > 0 {
				tray.SetIcon(icons.Light)
			}
			if len(icons.Dark) > 0 {
				tray.SetDarkModeIcon(icons.Dark)
			}
		default:
			// Use the white glyph on Linux: GNOME Shell and Ubuntu top bars
			// remain dark regardless of the desktop app color-scheme portal
			// setting (which also returns false when unset or unreachable).
			if len(icons.Dark) > 0 {
				tray.SetIcon(icons.Dark)
			} else if len(icons.Light) > 0 {
				tray.SetIcon(icons.Light)
			}
		}
		// On Windows and Linux, a primary (left) click focuses Thaw while
		// right-click opens the tray menu. On macOS, leaving clickHandler nil
		// preserves native NSMenu tracking and highlight without activating the app.
		if goruntime.GOOS != "darwin" && onPrimaryClick != nil {
			tray.OnClick(func() {
				go onPrimaryClick()
			})
		}
		return &wailsSystemTray{tray: tray}, ""
	}
	return factory, true, ""
}

// wailsUpdaterAdapter wraps Wails v3's *wailsupdater.Updater behind the
// Wails-free nativeUpdater interface so internal/app/updater.go stays outside
// the shell-import boundary.
type wailsUpdaterAdapter struct {
	u *wailsupdater.Updater
}

func (w *wailsUpdaterAdapter) Check(ctx context.Context) (*updaterReleaseInfo, error) {
	rel, err := w.u.Check(ctx)
	if err != nil || rel == nil {
		return nil, err
	}
	htmlURL := ""
	if rel.Metadata != nil {
		if u, ok := rel.Metadata["github.release.htmlURL"].(string); ok {
			htmlURL = u
		}
	}
	ver := updater.NormalizeVersion(rel.Version)
	if htmlURL == "" && ver != "" {
		htmlURL = "https://github.com/" + updater.Repository + "/releases/tag/v" + ver
	}
	return &updaterReleaseInfo{
		Version:        ver,
		Notes:          rel.Notes,
		ReleasePageURL: htmlURL,
		AssetName:      rel.Artifact.Filename,
		AssetSize:      rel.Artifact.Size,
	}, nil
}

func (w *wailsUpdaterAdapter) DownloadAndInstall(ctx context.Context) error {
	return w.u.DownloadAndInstall(ctx)
}

func (w *wailsUpdaterAdapter) Restart(ctx context.Context) error {
	return w.u.Restart(ctx)
}

func (w *wailsUpdaterAdapter) SkipVersion(ver string) {
	w.u.SkipVersion(ver)
}

func (w *wailsUpdaterAdapter) SkippedVersion() string {
	return w.u.SkippedVersion()
}

func (w *wailsUpdaterAdapter) State() string {
	return string(w.u.State())
}

func (w *wailsUpdaterAdapter) DownloadedPath() string {
	return w.u.DownloadedPath()
}

// initNativeUpdater configures Wails v3's built-in Updater (wailsApp.Updater)
// with Thaw's signing-aware GitHub Releases provider and build-time pinned
// Ed25519 public key (fail-closed). Returns nil in MAS (-tags mas) builds,
// unversioned dev builds, or unit tests without a Wails runtime.
func (a *App) initNativeUpdater(currentVersion string, install updater.InstallInfo) nativeUpdater {
	if !updater.Enabled || a.wailsApp == nil || a.wailsApp.Updater == nil {
		return nil
	}
	if !updater.IsValidSemver(currentVersion) {
		logger.L.Debug("wails updater init skipped for non-semver build", "version", currentVersion)
		return nil
	}
	prov, err := updater.NewDefaultSignedProvider(install.Mode)
	if err != nil {
		logger.L.Warn("failed to initialize signed updater provider", "err", err)
		return nil
	}
	cfg := wailsupdater.Config{
		CurrentVersion: updater.NormalizeVersion(currentVersion),
		Providers:      []wailsupdater.Provider{prov},
		PublicKey:      updater.PinnedPublicKeyPEMBytes(),
		Window:         wailsupdater.WindowNone,
	}
	if err := a.wailsApp.Updater.Init(cfg); err != nil && !errors.Is(err, wailsupdater.ErrAlreadyConfigured) {
		logger.L.Warn("failed to initialize wails updater", "err", err)
		return nil
	}
	return &wailsUpdaterAdapter{u: a.wailsApp.Updater}
}

// extractUpdaterErrorInfo unpacks a wails:updater:error event payload without
// exposing Wails updater types to internal/app/updater.go.
func extractUpdaterErrorInfo(data any) (stage, message string) {
	switch v := data.(type) {
	case wailsupdater.ErrorInfo:
		return string(v.Stage), v.Message
	case *wailsupdater.ErrorInfo:
		if v != nil {
			return string(v.Stage), v.Message
		}
	}
	return "", ""
}

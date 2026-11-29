// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"errors"
	"fmt"
	goruntime "runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"thaw/internal/session"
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
func (a *wailsWindowAdapter) Focus()                { a.w.Focus() }
func (a *wailsWindowAdapter) Close()                { a.w.Close() }

func (a *wailsWindowAdapter) dispatchEvent(name string, data any) {
	a.w.DispatchWailsEvent(&application.CustomEvent{
		Name: name,
		Data: data,
	})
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

// emitToWindow dispatches a Wails custom event exclusively to windowID. If
// windowID is no longer open or has no attached native window, the event is
// silently dropped rather than broadcast to another window.
func (a *App) emitToWindow(windowID, eventName string, data ...any) {
	if a.windowMgr == nil {
		return
	}
	native := a.windowMgr.nativeFor(windowID)
	if native == nil {
		return
	}
	native.dispatchEvent(eventName, packEventData(data))
}

// emitToActiveWindow dispatches a Wails custom event to the currently focused
// native window (falling back to the last-focused or main window). Used for
// menu actions, interactive prompts, and MCP UI events so multi-window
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
// window, then a.mainWindow.
func (a *App) activeWailsWindow() application.Window {
	if a.wailsApp != nil {
		if cur := a.wailsApp.Window.Current(); cur != nil {
			return cur
		}
		if a.windowMgr != nil {
			if w, ok := a.wailsApp.Window.GetByName(a.windowMgr.activeWindowID()); ok && w != nil {
				return w
			}
		}
	}
	if a.mainWindow != nil {
		return a.mainWindow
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
	if opts.id == MainWindowID {
		a.mainWindow = win
	}

	win.OnWindowEvent(events.Common.WindowFocus, func(_ *application.WindowEvent) {
		if a.windowMgr != nil {
			a.windowMgr.setFocused(opts.id)
		}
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
		})
	})

	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if a.windowMgr != nil {
			if !a.windowMgr.handleWindowClosing(opts.id) {
				e.Cancel()
				return
			}
			if opts.id == MainWindowID {
				a.mainWindow = nil
			}
			return
		}
		if !a.confirmClose() {
			e.Cancel()
			return
		}
		a.saveWindowStateOnce()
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

// windowState captures the main window's current position, size, and maximized state.
func (a *App) windowState() session.WindowState {
	if a.windowMgr != nil {
		if native := a.windowMgr.nativeFor(MainWindowID); native != nil {
			w, h := native.Size()
			x, y := native.Position()
			m := native.IsMaximised()
			return session.WindowState{X: x, Y: y, Width: w, Height: h, Maximized: m}
		}
	}
	if a.mainWindow == nil {
		return session.WindowState{}
	}
	w, h := a.mainWindow.Size()
	x, y := a.mainWindow.Position()
	m := a.mainWindow.IsMaximised()
	return session.WindowState{X: x, Y: y, Width: w, Height: h, Maximized: m}
}

// setWindowTitle updates the main native window title bar text.
func (a *App) setWindowTitle(title string) {
	if a.windowMgr != nil {
		a.windowMgr.setTitle(MainWindowID, title)
		return
	}
	if a.mainWindow == nil {
		return
	}
	a.mainWindow.SetTitle(title)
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

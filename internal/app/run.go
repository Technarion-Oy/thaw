// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"embed"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"

	"thaw/internal/crashreport"
	"thaw/internal/session"
	"thaw/internal/sqleditor"
	"thaw/internal/updater"
	"thaw/internal/version"
)

// Run is the application entry point. It initializes crash reporting, restores
// the persisted window state, builds the native menu, and hands control to the
// Wails v3 runtime. The embedded frontend assets, third-party license notices,
// license text, and system tray icons are passed in from the root package
// because //go:embed paths cannot reference parent directories.
func Run(assets embed.FS, thirdPartyNotices, licenseText string, trayIcons TrayIcons) error {
	// Handle Wails v3 updater helper mode BEFORE initializing crash reporting,
	// session files, or the single-instance lock (#1050). When spawned as a
	// swap helper (WAILS_UPDATER_HELPER=1), HandleHelperMode signals readiness,
	// waits for the parent PID to exit (releasing the single-instance lock),
	// swaps the binary atomically with rollback, relaunches Thaw, and exits.
	// Compiled out in Mac App Store (-tags mas) builds (#845).
	if updater.Enabled {
		wailsupdater.HandleHelperMode()
	}

	crashreport.Init(version.Version)
	defer crashreport.Recover()

	app := NewApp(thirdPartyNotices, licenseText)
	app.trayIcons = trayIcons

	winW, winH := 1400, 900
	if saved, ok := session.LoadWindowStateFor(MainWindowID); ok {
		winW, winH = saved.Width, saved.Height
		app.savedWindowState = &saved
	}

	var singleInstance *application.SingleInstanceOptions
	if singleInstanceSupported() {
		singleInstance = &application.SingleInstanceOptions{
			UniqueID: singleInstanceUniqueID(),
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				app.handleSecondInstance(data.Args, data.WorkingDir)
			},
		}
	}

	wailsApp := application.New(application.Options{
		Name:           "Thaw",
		Description:    "Thaw — Snowflake Manager",
		SingleInstance: singleInstance,
		Services: []application.Service{
			application.NewService(app),
			application.NewService(app.filesystemSvc),
			application.NewService(app.gitSvc),
			application.NewService(app.settingsSvc),
			application.NewService(app.aiSvc),
			application.NewService(app.mcpSvc),
			application.NewService(app.updaterSvc),
			application.NewService(app.connectionSvc),
			application.NewService(app.querySvc),
			application.NewService(app.snowparkSvc),
			application.NewService(app.migrationSvc),
			application.NewService(app.erDesignerSvc),
			application.NewService(app.objectsSvc),
			application.NewService(app.ddlSvc),
			application.NewService(app.accountSvc),
			application.NewService(app.policySvc),
			application.NewService(app.containerSvc),
			application.NewService(sqleditor.NewService()),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: limitAssetConcurrency(32),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		ShouldQuit: func() bool {
			// Note (Linux GTK4): ShouldQuit runs on the GTK main thread via
			// InvokeSync, whereas GTK4 question dialogs dispatch via InvokeAsync.
			// Normal window close goes through the per-window WindowClosing hook
			// (goroutine) first, canceling and removing that window's tab sessions,
			// and DeclineLicense has no active queries; do not add a Linux quit()
			// caller while queries may run without first confirming off the GTK
			// main thread.
			return app.windowMgr.handleShouldQuit()
		},
	})
	app.wailsApp = wailsApp

	// Receive macOS Finder / LaunchServices open-file and Dock-drop events
	// (including cold-launch deliveries that arrive before React mounts).
	wailsApp.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(event *application.ApplicationEvent) {
		if filename := event.Context().Filename(); filename != "" {
			app.handleOSOpenPath(filename)
		}
	})

	// Receive OS custom-protocol (`thaw://`) launches (macOS kAEGetURL on cold
	// or warm launch, and Windows/Linux single-arg cold launch — deduplicated
	// against prepareColdLaunch in launchCoordinator).
	wailsApp.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(event *application.ApplicationEvent) {
		if rawURL := event.Context().URL(); rawURL != "" {
			app.handleOSOpenURL(rawURL)
		}
	})

	// Only executed in the primary instance (second instances already notified
	// the primary and exited inside application.New above).
	cwd, _ := os.Getwd()
	app.prepareColdLaunch(os.Args, cwd)

	appMenu := buildMenu(app)
	wailsApp.Menu.Set(appMenu)
	app.registerWailsE2EMenuDriver(func(label string) (found, enabled bool) {
		liveMenu := wailsApp.Menu.GetApplicationMenu()
		if liveMenu == nil {
			return false, false
		}
		item := liveMenu.FindByLabel(label)
		if item == nil {
			return false, false
		}
		return true, item.Enabled()
	})

	mainTitle := "Thaw — Snowflake Manager"
	if app.coldLaunchDir != "" {
		mainTitle = "Thaw — " + filepath.Base(app.coldLaunchDir)
	}
	mainOpts := windowCreateOpts{
		id:     MainWindowID,
		title:  mainTitle,
		url:    "/?windowId=" + MainWindowID,
		width:  winW,
		height: winH,
	}
	if app.savedWindowState != nil {
		mainOpts.maximized = app.savedWindowState.Maximized
		if !app.savedWindowState.Maximized {
			mainOpts.hasPosition = true
			mainOpts.x = app.savedWindowState.X
			mainOpts.y = app.savedWindowState.Y
		}
	}

	native, err := app.createNativeWindow(mainOpts)
	if err != nil {
		return err
	}
	app.windowMgr.attachNative(MainWindowID, native)

	return wailsApp.Run()
}

// limitAssetConcurrency caps in-flight asset requests. Under `wails3 dev` the
// WKWebView requests the whole unbundled module graph (300+ files) at once and
// Wails proxies each over its own TCP connection to Vite; that burst overflows
// Vite's listen backlog (kern.ipc.somaxconn = 128 on macOS), connections are
// reset, module imports fail, and the window stays blank white.
//
// In Wails v3, Assets.Middleware sits outside the /wails/runtime IPC transport
// handler, and bound calls are HTTP POSTs held open until Go returns. Bypassing
// /wails/ paths guarantees long-running IPC calls (WaitForQueryResult,
// migration, pip install) never consume asset slots or block cancel calls.
func limitAssetConcurrency(n int) application.Middleware {
	sem := make(chan struct{}, n)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/wails/") {
				next.ServeHTTP(w, r)
				return
			}
			sem <- struct{}{}
			defer func() { <-sem }()
			next.ServeHTTP(w, r)
		})
	}
}

// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !mas

package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"thaw/internal/config"
	"thaw/internal/updater"
)

type fakeNativeUpdater struct {
	mu             sync.Mutex
	state          string
	skipped        string
	downloadedPath string
	release        *updaterReleaseInfo
	checkErr       error
	downloadErr    error
	restartErr     error
	checkCalls     int
	downloadCalls  int
	restartCalls   int
	sawSkipOnCheck []string
}

func (f *fakeNativeUpdater) Check(_ context.Context) (*updaterReleaseInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checkCalls++
	f.sawSkipOnCheck = append(f.sawSkipOnCheck, f.skipped)
	if f.checkErr != nil {
		f.state = "error"
		return nil, f.checkErr
	}
	if f.release == nil || (f.skipped != "" && f.skipped == f.release.Version) {
		f.state = "up-to-date"
		return nil, nil
	}
	f.state = "available"
	cp := *f.release
	return &cp, nil
}

func (f *fakeNativeUpdater) DownloadAndInstall(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.downloadCalls++
	if f.downloadErr != nil {
		f.state = "error"
		return f.downloadErr
	}
	f.state = "ready"
	f.downloadedPath = "/tmp/wails-update-test/thaw.app"
	return nil
}

func (f *fakeNativeUpdater) Restart(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restartCalls++
	return f.restartErr
}

func (f *fakeNativeUpdater) SkipVersion(v string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.skipped = v
}

func (f *fakeNativeUpdater) SkippedVersion() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.skipped
}

func (f *fakeNativeUpdater) State() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

func (f *fakeNativeUpdater) DownloadedPath() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.downloadedPath
}

func isolateConfigDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("AppData", dir)
}

func TestUpdaterServiceDevBuildGuards(t *testing.T) {
	isolateConfigDir(t)
	a := NewApp("", "")
	fake := &fakeNativeUpdater{
		state:   "idle",
		release: &updaterReleaseInfo{Version: "1.2.0"},
	}
	a.updaterSvc.configure(fake, updater.InstallInfo{
		Mode:          updater.InstallModeMacAppBundle,
		CanSelfUpdate: true,
	}, "dev")

	res, err := a.updaterSvc.CheckForUpdate()
	if err != nil {
		t.Fatalf("CheckForUpdate(dev) error = %v, want nil", err)
	}
	if res.Available || res.CanSelfUpdate || res.CurrentVersion != "dev" {
		t.Fatalf("CheckForUpdate(dev) = %+v, want unavailable/non-self-updatable", res)
	}
	if fake.checkCalls != 0 {
		t.Fatalf("dev CheckForUpdate hit native Check %d times, want 0", fake.checkCalls)
	}
	if err := a.updaterSvc.DownloadAndInstall(); !errors.Is(err, updater.ErrDevBuild) {
		t.Fatalf("DownloadAndInstall(dev) err = %v, want ErrDevBuild", err)
	}
	st := a.updaterSvc.GetUpdaterStatus()
	if !st.UpdatesEnabled || !st.DevBuild || st.CanSelfUpdate {
		t.Fatalf("GetUpdaterStatus(dev) = %+v", st)
	}
}

func TestUpdaterServiceCheckDownloadSkipFlow(t *testing.T) {
	isolateConfigDir(t)
	a := NewApp("", "")
	fake := &fakeNativeUpdater{
		state: "idle",
		release: &updaterReleaseInfo{
			Version:        "1.2.0",
			Notes:          "## Highlights\n- Fast",
			ReleasePageURL: "https://github.com/Technarion-Oy/thaw/releases/tag/v1.2.0",
			AssetName:      "thaw-1.2.0-darwin-arm64.zip",
			AssetSize:      42_000_000,
		},
	}
	a.updaterSvc.configure(fake, updater.InstallInfo{
		Mode:          updater.InstallModeMacAppBundle,
		CanSelfUpdate: true,
	}, "1.1.0")

	// SkipVersion persists to config.json and updates Wails's in-memory skip.
	if err := a.updaterSvc.SkipVersion("v1.2.0"); err != nil {
		t.Fatalf("SkipVersion: %v", err)
	}
	if fake.SkippedVersion() != "1.2.0" {
		t.Fatalf("native SkippedVersion = %q, want 1.2.0", fake.SkippedVersion())
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.UpdateCheck.SkippedVersion != "1.2.0" {
		t.Fatalf("persisted SkippedVersion = %q, want 1.2.0", cfg.UpdateCheck.SkippedVersion)
	}

	// On-demand CheckForUpdate bypasses skip temporarily so user can still see
	// the skipped version when explicitly clicking Help -> Check for Updates…,
	// then restores the persisted skip afterward.
	res, err := a.updaterSvc.CheckForUpdate()
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	if !res.Available || res.LatestVersion != "1.2.0" || !res.CanSelfUpdate || res.AssetName != "thaw-1.2.0-darwin-arm64.zip" {
		t.Fatalf("CheckForUpdate = %+v", res)
	}
	if fake.SkippedVersion() != "1.2.0" {
		t.Fatalf("expected SkippedVersion restored after on-demand check, got %q", fake.SkippedVersion())
	}

	// Simulate cached-banner state (native state is still idle) ->
	// DownloadAndInstall must auto-run Check before downloading.
	fake.state = "idle"
	if err := a.updaterSvc.DownloadAndInstall(); err != nil {
		t.Fatalf("DownloadAndInstall: %v", err)
	}
	if fake.checkCalls != 2 || fake.downloadCalls != 1 {
		t.Fatalf("calls: check=%d download=%d, want 2 and 1", fake.checkCalls, fake.downloadCalls)
	}

	// Once staged (ready), CheckForUpdate returns Ready=true without calling
	// Check again.
	res2, err := a.updaterSvc.CheckForUpdate()
	if err != nil {
		t.Fatalf("CheckForUpdate(ready): %v", err)
	}
	if !res2.Ready || fake.checkCalls != 2 {
		t.Fatalf("expected cached Ready=true with no extra Check call, got res=%+v checkCalls=%d", res2, fake.checkCalls)
	}
}

func TestUpdaterServiceManualInstallBlocksSelfUpdate(t *testing.T) {
	isolateConfigDir(t)
	a := NewApp("", "")
	fake := &fakeNativeUpdater{
		state:   "available",
		release: &updaterReleaseInfo{Version: "1.2.0"},
	}
	a.updaterSvc.configure(fake, updater.InstallInfo{
		Mode:          updater.InstallModeManual,
		CanSelfUpdate: false,
		ManualReason:  "Installed via .deb package.",
	}, "1.1.0")

	if err := a.updaterSvc.DownloadAndInstall(); !errors.Is(err, updater.ErrManualUpdateRequired) {
		t.Fatalf("DownloadAndInstall(manual) err = %v, want ErrManualUpdateRequired", err)
	}
	if _, err := a.updaterSvc.RestartToUpdate(); !errors.Is(err, updater.ErrManualUpdateRequired) {
		t.Fatalf("RestartToUpdate(manual) err = %v, want ErrManualUpdateRequired", err)
	}
	if fake.downloadCalls != 0 || fake.restartCalls != 0 {
		t.Fatalf("manual install must never invoke native Download or Restart")
	}
}

func TestUpdaterServiceRestartHonorsShouldQuitAndRollsBackOnError(t *testing.T) {
	isolateConfigDir(t)

	newReadyApp := func(t *testing.T, confirmResp string, restartErr error) (*App, *fakeNativeUpdater, *int) {
		t.Helper()
		a := NewApp("", "")
		prompts := 0
		a.confirmDialogFn = func(_ confirmDialogOpts) (string, error) {
			prompts++
			return confirmResp, nil
		}
		fake := &fakeNativeUpdater{
			state:          "ready",
			downloadedPath: "/tmp/wails-update-1/thaw.app",
			restartErr:     restartErr,
		}
		a.updaterSvc.configure(fake, updater.InstallInfo{
			Mode:          updater.InstallModeMacAppBundle,
			CanSelfUpdate: true,
		}, "1.1.0")
		return a, fake, &prompts
	}

	t.Run("not-ready-never-prompts-or-restarts", func(t *testing.T) {
		a, fake, prompts := newReadyApp(t, "Close anyway", nil)
		fake.state = "available"
		fake.downloadedPath = ""
		if _, err := a.updaterSvc.RestartToUpdate(); err == nil {
			t.Fatal("expected error when update is not ready")
		}
		if *prompts != 0 || fake.restartCalls != 0 {
			t.Fatalf("prompts=%d restartCalls=%d, want 0 and 0", *prompts, fake.restartCalls)
		}
	})

	t.Run("running-query-cancelled-blocks-restart-without-spawning-helper", func(t *testing.T) {
		a, fake, prompts := newReadyApp(t, "Cancel", nil)
		a.tabSessions.Store("tab-1", &tabSession{queryDone: make(chan struct{})})

		res, err := a.updaterSvc.RestartToUpdate()
		if err != nil {
			t.Fatalf("RestartToUpdate: %v", err)
		}
		if res.Restarting || !res.Cancelled {
			t.Fatalf("RestartToUpdate = %+v, want {Restarting:false Cancelled:true}", res)
		}
		if *prompts != 1 || fake.restartCalls != 0 {
			t.Fatalf("prompts=%d restartCalls=%d, want 1 and 0", *prompts, fake.restartCalls)
		}
		if a.windowMgr.quitting.Load() {
			t.Fatal("quitting flag must remain false when cancelled")
		}
	})

	t.Run("running-query-confirmed-proceeds-to-restart", func(t *testing.T) {
		a, fake, prompts := newReadyApp(t, "Close anyway", nil)
		a.tabSessions.Store("tab-1", &tabSession{queryDone: make(chan struct{})})

		res, err := a.updaterSvc.RestartToUpdate()
		if err != nil {
			t.Fatalf("RestartToUpdate: %v", err)
		}
		if !res.Restarting || res.Cancelled {
			t.Fatalf("RestartToUpdate = %+v, want {Restarting:true Cancelled:false}", res)
		}
		if *prompts != 1 || fake.restartCalls != 1 {
			t.Fatalf("prompts=%d restartCalls=%d, want 1 and 1", *prompts, fake.restartCalls)
		}
	})

	t.Run("restart-error-resets-quitting-flag", func(t *testing.T) {
		a, fake, _ := newReadyApp(t, "Close anyway", errors.New("helper spawn failed"))
		a.tabSessions.Store("tab-1", &tabSession{queryDone: make(chan struct{})})

		if _, err := a.updaterSvc.RestartToUpdate(); err == nil {
			t.Fatal("expected RestartToUpdate error")
		}
		if fake.restartCalls != 1 {
			t.Fatalf("restartCalls = %d, want 1", fake.restartCalls)
		}
		if a.windowMgr.quitting.Load() {
			t.Fatal("quitting flag must be reset to false when Restart fails")
		}
	})
}

// TestHandleHelperModePrecedesSingleInstanceInRunGo verifies the #463/#1050
// startup ordering invariant: updater.HandleHelperMode() must execute in Run()
// BEFORE single-instance locking and application.New so helper processes exit
// immediately after swapping without colliding with the single-instance lock.
func TestHandleHelperModePrecedesSingleInstanceInRunGo(t *testing.T) {
	data, err := os.ReadFile("run.go")
	if err != nil {
		t.Fatalf("read run.go: %v", err)
	}
	src := string(data)
	helperIdx := strings.Index(src, "HandleHelperMode()")
	singleIdx := strings.Index(src, "singleInstanceSupported()")
	newIdx := strings.Index(src, "application.New(")
	if helperIdx < 0 || singleIdx < 0 || newIdx < 0 {
		t.Fatalf("missing expected calls in run.go: helper=%d single=%d new=%d", helperIdx, singleIdx, newIdx)
	}
	if helperIdx >= singleIdx || helperIdx >= newIdx {
		t.Fatalf("HandleHelperMode() (offset %d) must appear before singleInstanceSupported() (%d) and application.New (%d)", helperIdx, singleIdx, newIdx)
	}
}

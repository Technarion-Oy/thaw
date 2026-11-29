// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func isolateSessionFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.json")
	orig := statePathFn
	statePathFn = func() string { return path }
	t.Cleanup(func() { statePathFn = orig })
	return path
}

func TestLegacySingleWindowJSONMigration(t *testing.T) {
	path := isolateSessionFile(t)

	// Write a legacy single-window session.json using the legacy British JSON key.
	legacy := `{"x":120,"y":80,"width":1350,"height":880,"maximised":true}` //nolint:misspell // legacy session.json key
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatalf("write legacy session: %v", err)
	}

	got, ok := LoadWindowState()
	if !ok {
		t.Fatal("LoadWindowState() returned ok=false for legacy file")
	}
	want := WindowState{X: 120, Y: 80, Width: 1350, Height: 880, Maximized: true}
	if got != want {
		t.Errorf("LoadWindowState() = %+v, want %+v", got, want)
	}

	// Saving a secondary window must preserve the migrated main geometry at both
	// the top level and inside windows["main"].
	folderKey := "folder:/tmp/project-a"
	folderState := WindowState{X: 300, Y: 200, Width: 1100, Height: 750, Maximized: false}
	if err := SaveWindowStateFor(folderKey, folderState); err != nil {
		t.Fatalf("SaveWindowStateFor(%q): %v", folderKey, err)
	}

	if gotMain, ok := LoadWindowStateFor(MainWindowKey); !ok || gotMain != want {
		t.Errorf("main after secondary save = (%+v, %v), want (%+v, true)", gotMain, ok, want)
	}
	if gotFolder, ok := LoadWindowStateFor(folderKey); !ok || gotFolder != folderState {
		t.Errorf("folder after save = (%+v, %v), want (%+v, true)", gotFolder, ok, folderState)
	}

	// Top-level JSON must still unmarshal as a single-window WindowState (with its legacy maximized JSON tag).
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read persisted file: %v", err)
	}
	var topLevel WindowState
	if err := json.Unmarshal(raw, &topLevel); err != nil {
		t.Fatalf("unmarshal top-level WindowState: %v", err)
	}
	if topLevel != want {
		t.Errorf("top-level WindowState = %+v, want %+v", topLevel, want)
	}
}

func TestPerWindowSaveLoadAndInvalidDimensions(t *testing.T) {
	isolateSessionFile(t)

	if _, ok := LoadWindowState(); ok {
		t.Error("expected missing file to return ok=false")
	}

	mainSt := WindowState{X: 10, Y: 20, Width: 1440, Height: 900, Maximized: false}
	if err := SaveWindowState(mainSt); err != nil {
		t.Fatalf("SaveWindowState: %v", err)
	}
	if got, ok := LoadWindowState(); !ok || got != mainSt {
		t.Errorf("LoadWindowState() = (%+v, %v), want (%+v, true)", got, ok, mainSt)
	}

	// Implausible dimensions must be rejected on load.
	if err := SaveWindowStateFor("folder:/tiny", WindowState{Width: 50, Height: 50}); err != nil {
		t.Fatalf("SaveWindowStateFor tiny: %v", err)
	}
	if _, ok := LoadWindowStateFor("folder:/tiny"); ok {
		t.Error("expected tiny window dimensions to return ok=false")
	}
}

func TestConcurrentPerWindowSaves(t *testing.T) {
	isolateSessionFile(t)

	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			key := fmt.Sprintf("folder:/repo-%d", idx)
			st := WindowState{X: idx * 10, Y: idx * 20, Width: 1000 + idx, Height: 700 + idx}
			if err := SaveWindowStateFor(key, st); err != nil {
				t.Errorf("SaveWindowStateFor(%s): %v", key, err)
			}
		}(i)
	}
	wg.Wait()

	for i := range 10 {
		key := fmt.Sprintf("folder:/repo-%d", i)
		got, ok := LoadWindowStateFor(key)
		want := WindowState{X: i * 10, Y: i * 20, Width: 1000 + i, Height: 700 + i}
		if !ok || got != want {
			t.Errorf("LoadWindowStateFor(%s) = (%+v, %v), want (%+v, true)", key, got, ok, want)
		}
	}
}

func TestPruneSecondaryWindowsCap(t *testing.T) {
	path := isolateSessionFile(t)

	mainSt := WindowState{X: 1, Y: 2, Width: 1200, Height: 800}
	if err := SaveWindowState(mainSt); err != nil {
		t.Fatalf("SaveWindowState: %v", err)
	}
	for i := range maxSecondaryWindows + 10 {
		key := fmt.Sprintf("folder:/dir-%03d", i)
		if err := SaveWindowStateFor(key, WindowState{Width: 1000, Height: 700}); err != nil {
			t.Fatalf("SaveWindowStateFor(%s): %v", key, err)
		}
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var persisted SessionState
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	// Main + at most maxSecondaryWindows secondary entries.
	if len(persisted.Windows) > maxSecondaryWindows+1 {
		t.Errorf("persisted.Windows len = %d, want <= %d", len(persisted.Windows), maxSecondaryWindows+1)
	}
	if got, ok := persisted.Windows[MainWindowKey]; !ok || got != mainSt {
		t.Errorf("main entry lost after pruning: got (%+v, %v)", got, ok)
	}
}

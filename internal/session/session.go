// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// MainWindowKey is the canonical persistence key for the primary Thaw window.
const MainWindowKey = "main"

// maxSecondaryWindows bounds the number of non-main window geometry entries
// kept in session.json so opening many transient folders over time cannot grow
// the file without bound.
const maxSecondaryWindows = 32

// stateMu serializes concurrent read-modify-writes to session.json when
// multiple windows close at once (e.g. during application quit).
var stateMu sync.Mutex

// statePathFn allows unit tests to redirect session persistence to a temp file
// without touching the developer's real session.json.
var statePathFn = StatePath

// WindowState records a window's geometry so it can be restored on the next launch.
type WindowState struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximised"` //nolint:misspell // JSON tag kept for backward-compat with existing session files
}

// SessionState persists the main window geometry at the top level (preserving
// full backward compatibility with single-window session.json files) alongside
// per-window geometries keyed by window persistence key (e.g. "main" or
// "folder:<cleanPath>").
type SessionState struct {
	WindowState
	Windows map[string]WindowState `json:"windows,omitempty"`
}

func isValidWindowState(s WindowState) bool {
	return s.Width >= 100 && s.Height >= 100
}

func normalizeKey(key string) string {
	if key == "" {
		return MainWindowKey
	}
	return key
}

// LoadWindowState reads the persisted geometry for the main window from disk.
// Returns (state, true) on success, or (zero, false) if the file is missing,
// unreadable, or contains invalid JSON / implausible dimensions.
func LoadWindowState() (WindowState, bool) {
	return LoadWindowStateFor(MainWindowKey)
}

// LoadWindowStateFor reads the persisted geometry for the given window key
// (e.g. MainWindowKey or "folder:<dir>"). Legacy single-window session files
// (without a "windows" map) seamlessly satisfy MainWindowKey lookups.
func LoadWindowStateFor(key string) (WindowState, bool) {
	key = normalizeKey(key)

	stateMu.Lock()
	path := statePathFn()
	data, err := os.ReadFile(path)
	stateMu.Unlock()
	if err != nil {
		return WindowState{}, false
	}

	var s SessionState
	if err := json.Unmarshal(data, &s); err != nil {
		return WindowState{}, false
	}

	if ws, ok := s.Windows[key]; ok && isValidWindowState(ws) {
		return ws, true
	}
	if key == MainWindowKey && isValidWindowState(s.WindowState) {
		return s.WindowState, true
	}
	return WindowState{}, false
}

// SaveWindowState persists the main window's geometry to session.json.
func SaveWindowState(s WindowState) error {
	return SaveWindowStateFor(MainWindowKey, s)
}

// SaveWindowStateFor updates the geometry for key inside session.json using an
// atomic temp-file write while preserving all other windows' saved geometries.
// Saving MainWindowKey also updates the top-level fields so single-window
// readers and older Thaw versions remain fully compatible.
func SaveWindowStateFor(key string, st WindowState) error {
	key = normalizeKey(key)

	stateMu.Lock()
	defer stateMu.Unlock()

	path := statePathFn()
	var s SessionState
	if existing, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(existing, &s)
	}
	if s.Windows == nil {
		s.Windows = make(map[string]WindowState)
	}
	// Preserve legacy top-level main geometry inside the windows map on first
	// upgrade when a secondary window saves before main closes.
	if _, hasMain := s.Windows[MainWindowKey]; !hasMain && isValidWindowState(s.WindowState) {
		s.Windows[MainWindowKey] = s.WindowState
	}

	s.Windows[key] = st
	if key == MainWindowKey {
		s.WindowState = st
	}

	pruneSecondaryWindows(s.Windows, key)

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

// pruneSecondaryWindows caps the number of non-main entries in m to
// maxSecondaryWindows, never evicting MainWindowKey or keepKey. When the cap
// is exceeded, surplus entries are evicted deterministically in lexicographic
// key order (simple and stateless; with a cap of 32 this is rarely hit).
func pruneSecondaryWindows(m map[string]WindowState, keepKey string) {
	var extras []string
	for k := range m {
		if k == MainWindowKey || k == keepKey {
			continue
		}
		extras = append(extras, k)
	}
	limit := maxSecondaryWindows
	if keepKey != MainWindowKey {
		limit--
	}
	if len(extras) <= limit {
		return
	}
	slices.Sort(extras)
	for _, k := range extras[:len(extras)-limit] {
		delete(m, k)
	}
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "session-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

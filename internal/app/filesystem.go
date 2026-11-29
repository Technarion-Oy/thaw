// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"strings"

	"thaw/internal/config"
	"thaw/internal/filesystem"
)

// FilesystemService exposes local filesystem operations, native file/folder
// pickers, and per-window workspace file watching as a Wails-bound service.
type FilesystemService struct {
	app *App
}

// NewFilesystemService creates a FilesystemService backed by app.
func NewFilesystemService(app *App) *FilesystemService {
	return &FilesystemService{app: app}
}

// StartFileWatcher starts watching the given directory tree for the main window.
// Multi-window callers should use StartFileWatcherForWindow.
func (s *FilesystemService) StartFileWatcher(dir string) error {
	return s.StartFileWatcherForWindow(MainWindowID, dir)
}

// StartFileWatcherForWindow starts watching dir on behalf of windowID, stopping
// any previous watcher owned by windowID first. Change events are emitted
// exclusively to windowID as "fs:changed" Wails events.
//
// User-configurable watcher controls (exclude globs, a distinct-directory cap,
// optional FD-limit raising) are read from config.FileWatchConfig and applied
// here. Failure to establish the watch is treated as non-fatal: the folder still
// opens and works, only the auto-refresh-on-external-change convenience is lost.
func (s *FilesystemService) StartFileWatcherForWindow(windowID, dir string) error {
	if s.app.windowMgr == nil {
		return nil
	}
	return s.app.windowMgr.startFileWatcher(windowID, dir)
}

// StopFileWatcher stops the file system watcher owned by the main window, if any.
func (s *FilesystemService) StopFileWatcher() {
	s.StopFileWatcherForWindow(MainWindowID)
}

// StopFileWatcherForWindow stops the file system watcher owned by windowID, if any.
func (s *FilesystemService) StopFileWatcherForWindow(windowID string) {
	if s.app.windowMgr == nil {
		return
	}
	s.app.windowMgr.stopFileWatcher(windowID)
}

// ListDirectory returns the direct children of path (dirs first, then files).
func (s *FilesystemService) ListDirectory(path string) ([]filesystem.FileEntry, error) {
	return filesystem.ListDir(path)
}

// ReadFile returns the text content of the file at path.
func (s *FilesystemService) ReadFile(path string) (string, error) {
	return filesystem.ReadFile(path)
}

// ReadFileHead returns the first maxBytes bytes of the file at path.
// It is intended for lightweight file previews and is safe to call on large files.
func (s *FilesystemService) ReadFileHead(path string, maxBytes int) (string, error) {
	return filesystem.ReadFileHead(path, maxBytes)
}

// SaveFile writes content to path, creating parent directories as needed.
func (s *FilesystemService) SaveFile(path, content string) error {
	return filesystem.WriteFile(path, content)
}

// SearchFiles walks dir recursively and returns lines matching query.
// If useRegex is true, query is treated as a regular expression;
// otherwise a case-insensitive substring search is performed.
func (s *FilesystemService) SearchFiles(dir, query string, useRegex bool) ([]filesystem.SearchMatch, error) {
	return filesystem.SearchFiles(dir, query, useRegex)
}

// RevealInFinder opens the platform file manager and selects the given path.
// The path must be inside an open workspace's configured export directory.
func (s *FilesystemService) RevealInFinder(path string) error {
	root, err := s.app.exportRootForPaths(path)
	if err != nil {
		return err
	}
	return filesystem.RevealInFinder(path, root)
}

// GetPlatformOS returns the current OS identifier (darwin, windows, linux)
// so the frontend can display platform-appropriate labels.
func (s *FilesystemService) GetPlatformOS() string {
	return filesystem.RuntimeOS()
}

// DeleteFile removes the file at path. The path must be inside an open workspace's export directory.
func (s *FilesystemService) DeleteFile(path string) error {
	root, err := s.app.exportRootForPaths(path)
	if err != nil {
		return err
	}
	return filesystem.DeleteFile(path, root)
}

// DeleteDirectory removes the directory at path and all its contents.
// The path must be inside an open workspace's export directory.
func (s *FilesystemService) DeleteDirectory(path string) error {
	root, err := s.app.exportRootForPaths(path)
	if err != nil {
		return err
	}
	return filesystem.DeleteDirectory(path, root)
}

// RenameFile renames (moves) oldPath to newPath. Both must be inside the same open workspace's export directory.
func (s *FilesystemService) RenameFile(oldPath, newPath string) error {
	root, err := s.app.exportRootForPaths(oldPath, newPath)
	if err != nil {
		return err
	}
	return filesystem.RenameFile(oldPath, newPath, root)
}

// CreateDirectory creates a new directory at path, including any necessary parents.
// The path must be inside an open workspace's export directory.
func (s *FilesystemService) CreateDirectory(path string) error {
	root, err := s.app.exportRootForPaths(path)
	if err != nil {
		return err
	}
	return filesystem.MkDir(path, root)
}

// CreateFile creates an empty file at path. The path must be inside an open workspace's export directory.
func (s *FilesystemService) CreateFile(path string) error {
	root, err := s.app.exportRootForPaths(path)
	if err != nil {
		return err
	}
	return filesystem.WriteFileInRoot(path, "", root)
}

// DuplicateFile creates a copy of the file at path in the same directory with a unique name.
// Returns the full path of the new copy.
func (s *FilesystemService) DuplicateFile(path string) (string, error) {
	root, err := s.app.exportRootForPaths(path)
	if err != nil {
		return "", err
	}
	return filesystem.DuplicateFile(path, root)
}

// CopyFile copies srcPath to dstPath (both inside the same open workspace's export directory). srcPath
// may be a file or a directory; dstPath must not already exist. Returns the new path.
func (s *FilesystemService) CopyFile(srcPath, dstPath string) (string, error) {
	root, err := s.app.exportRootForPaths(srcPath, dstPath)
	if err != nil {
		return "", err
	}
	return filesystem.CopyFile(srcPath, dstPath, root)
}

// exportRoot returns the active (or main) window's export directory, or an error if not set.
func (a *App) exportRoot() (string, error) {
	if a.windowMgr != nil {
		if dirs := a.windowMgr.workdirsInPriorityOrder(); len(dirs) > 0 {
			return dirs[0], nil
		}
	}
	a.exportDirMu.RLock()
	dir := a.cachedExportDir
	a.exportDirMu.RUnlock()
	if dir == "" {
		return "", fmt.Errorf("no export directory configured — set one via Git → Export Directory")
	}
	return dir, nil
}

// exportRootForPaths finds an open window's workspace root that contains all
// given paths (checking the focused window first). When no open workspace
// contains them, it falls back to exportRoot() so the filesystem package
// surfaces the standard containment or unconfigured-root error.
func (a *App) exportRootForPaths(paths ...string) (string, error) {
	if a.windowMgr != nil {
		for _, root := range a.windowMgr.workdirsInPriorityOrder() {
			allInside := true
			for _, p := range paths {
				if err := filesystem.ValidatePathOrAncestorInsideOrEqual(p, root); err != nil {
					allInside = false
					break
				}
			}
			if allInside {
				return root, nil
			}
		}
	}
	return a.exportRoot()
}

// setExportDir updates the main window's cached export directory under write lock.
func (a *App) setExportDir(dir string) {
	a.setWindowExportDir(MainWindowID, dir)
}

// setWindowExportDir updates windowID's cached working directory.
func (a *App) setWindowExportDir(windowID, dir string) {
	windowID = normalizeWindowID(windowID)
	if windowID == MainWindowID {
		a.exportDirMu.Lock()
		a.cachedExportDir = dir
		a.exportDirMu.Unlock()
	}
	if a.windowMgr != nil {
		a.windowMgr.setWorkdir(windowID, dir)
	}
}

// activeWindowID returns the currently focused window's ID, or MainWindowID.
func (a *App) activeWindowID() string {
	if a.windowMgr != nil {
		return a.windowMgr.activeWindowID()
	}
	return MainWindowID
}

// currentWorkdir returns the active window's working directory for dialog
// defaults (never errors on empty, unlike exportRoot). An override / folder
// window's directory lives only in memory (never persisted), so read from
// WindowManager there; an ordinary main window reads fresh from disk so it
// picks up persisted folder changes cleanly.
func (a *App) currentWorkdir() string {
	if a.windowMgr != nil {
		winID := a.windowMgr.activeWindowID()
		if dir, overridden, ok := a.windowMgr.workdirFor(winID); ok {
			if overridden || (winID == MainWindowID && a.workdirOverridden) {
				if dir != "" {
					return dir
				}
				a.exportDirMu.RLock()
				defer a.exportDirMu.RUnlock()
				return a.cachedExportDir
			}
			if dir != "" {
				return dir
			}
		}
	}
	if a.workdirOverridden {
		a.exportDirMu.RLock()
		defer a.exportDirMu.RUnlock()
		return a.cachedExportDir
	}
	if cfg, err := config.Load(); err == nil {
		return cfg.Git.ExportDir
	}
	return ""
}

// PickOpenFile opens a native open-file dialog filtered to SQL, YAML, Python
// and Markdown files and returns the chosen path, or an empty string if
// canceled. Any text file can still be opened via the "All Files" entry (or
// PickAnyFile). The dialog opens in the configured export directory when set.
func (s *FilesystemService) PickOpenFile() string {
	defaultDir := s.app.currentWorkdir()
	path, err := s.app.openFileDialog(openDialogOpts{
		title:            "Open file",
		defaultDirectory: defaultDir,
		filters: []fileFilter{
			{displayName: "Supported Files (*.sql, *.yml, *.yaml, *.py, *.md)", pattern: "*.sql;*.yml;*.yaml;*.py;*.md;*.markdown"},
			{displayName: "SQL Files (*.sql)", pattern: "*.sql"},
			{displayName: "YAML Files (*.yml, *.yaml)", pattern: "*.yml;*.yaml"},
			{displayName: "Python Files (*.py)", pattern: "*.py"},
			{displayName: "Markdown Files (*.md, *.markdown)", pattern: "*.md;*.markdown"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		},
	})
	if err != nil {
		return ""
	}
	return path
}

// PickAnyFile opens a native open-file dialog with no extension filter and
// returns the chosen path, or "" if canceled. Passing zero filters is the only
// way Wails sets allowsOtherFileTypes on macOS, so this is the explicit opt-in
// for opening files other than SQL/YAML/Python. The dialog opens in the
// configured export directory when one is set.
func (s *FilesystemService) PickAnyFile() string {
	defaultDir := s.app.currentWorkdir()
	path, err := s.app.openFileDialog(openDialogOpts{
		title:            "Open any file",
		defaultDirectory: defaultDir,
	})
	if err != nil {
		return ""
	}
	return path
}

// dataFileFilters returns dialog file filters for the given import format.
func dataFileFilters(format string) []fileFilter {
	switch strings.ToUpper(format) {
	case "JSON":
		return []fileFilter{
			{displayName: "JSON Files (*.json;*.jsonl;*.ndjson)", pattern: "*.json;*.jsonl;*.ndjson"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		}
	case "PARQUET":
		return []fileFilter{
			{displayName: "Parquet Files (*.parquet)", pattern: "*.parquet"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		}
	case "AVRO":
		return []fileFilter{
			{displayName: "Avro Files (*.avro)", pattern: "*.avro"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		}
	case "ORC":
		return []fileFilter{
			{displayName: "ORC Files (*.orc)", pattern: "*.orc"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		}
	default: // CSV
		return []fileFilter{
			{displayName: "CSV Files (*.csv)", pattern: "*.csv"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		}
	}
}

// PickDataFile opens a native open-file dialog filtered to common data file
// formats and returns the chosen path, or an empty string if the user cancels.
func (s *FilesystemService) PickDataFile() string {
	path, err := s.app.openFileDialog(openDialogOpts{
		title: "Open data file",
		filters: []fileFilter{
			{displayName: "Data Files (*.csv;*.json;*.jsonl;*.ndjson;*.parquet;*.avro;*.orc)", pattern: "*.csv;*.json;*.jsonl;*.ndjson;*.parquet;*.avro;*.orc"},
			{displayName: "CSV Files (*.csv)", pattern: "*.csv"},
			{displayName: "JSON Files (*.json;*.jsonl;*.ndjson)", pattern: "*.json;*.jsonl;*.ndjson"},
			{displayName: "Parquet Files (*.parquet)", pattern: "*.parquet"},
			{displayName: "Avro Files (*.avro)", pattern: "*.avro"},
			{displayName: "ORC Files (*.orc)", pattern: "*.orc"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		},
	})
	if err != nil {
		return ""
	}
	return path
}

// PickDataFileByFormat opens a native open-file dialog filtered to the file
// extensions that match the given format.
func (s *FilesystemService) PickDataFileByFormat(format string) string {
	path, err := s.app.openFileDialog(openDialogOpts{
		title:   "Open " + format + " file",
		filters: dataFileFilters(format),
	})
	if err != nil {
		return ""
	}
	return path
}

// PickDataFilesByFormat opens a native open-file dialog (multi-select) filtered
// to the extensions that match the given format. Returns the selected paths, or
// nil if the user cancels.
func (s *FilesystemService) PickDataFilesByFormat(format string) []string {
	filters := dataFileFilters(format)
	paths, err := s.app.openMultipleFilesDialog(openDialogOpts{
		title:   "Open " + format + " files",
		filters: filters,
	})
	if err != nil {
		return nil
	}
	return paths
}

// PickSaveFile opens a native save-file dialog pre-populated with defaultName
// and returns the chosen path, or an empty string if the user cancels.
func (s *FilesystemService) PickSaveFile(defaultName string) string {
	path, err := s.app.saveFileDialog(saveDialogOpts{
		title:           "Save file",
		defaultFilename: defaultName,
		filters: []fileFilter{
			{displayName: "SQL Files (*.sql)", pattern: "*.sql"},
			{displayName: "YAML Files (*.yml, *.yaml)", pattern: "*.yml;*.yaml"},
			{displayName: "Python Files (*.py)", pattern: "*.py"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		},
	})
	if err != nil {
		return ""
	}
	return path
}

// PickSaveExportFile opens a native save-file dialog with filters appropriate
// for the requested format ("csv" or "excel") and returns the chosen path, or
// an empty string if the user cancels.
func (s *FilesystemService) PickSaveExportFile(defaultName, format string) string {
	var filters []fileFilter
	title := "Save export file"
	switch format {
	case "csv":
		title = "Save as CSV"
		filters = []fileFilter{
			{displayName: "CSV Files (*.csv)", pattern: "*.csv"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		}
	case "excel":
		title = "Save as Excel"
		filters = []fileFilter{
			{displayName: "Excel Files (*.xlsx)", pattern: "*.xlsx"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		}
	default:
		filters = []fileFilter{
			{displayName: "All Files (*.*)", pattern: "*.*"},
		}
	}
	path, err := s.app.saveFileDialog(saveDialogOpts{
		title:           title,
		defaultFilename: defaultName,
		filters:         filters,
	})
	if err != nil {
		return ""
	}
	return path
}

// SaveBinaryFile decodes the base64-encoded content and writes the raw bytes
// to path. Used for binary export formats such as Excel (.xlsx).
func (s *FilesystemService) SaveBinaryFile(path, base64Content string) error {
	return filesystem.WriteBinaryFile(path, base64Content)
}

// PickPrivateKeyFile opens a native open-file dialog filtered to private-key
// files (*.p8, *.pem, *.key) for Snowflake key-pair authentication and returns
// the chosen path, or "" if the user cancels.
//
// Selecting the key through the native panel matters beyond convenience on
// macOS: a user-driven NSOpenPanel selection grants Thaw path-scoped read
// consent that the OS persists across launches (via the com.apple.macl extended
// attribute on the file). That lets a key kept in a TCC-protected folder such as
// ~/Documents, ~/Desktop, ~/Downloads or iCloud Drive load on later reconnects,
// where a plain os.ReadFile of a hand-typed path is denied with EPERM. See the
// "macOS TCC blocks reads of key files" note in docs/concepts/gotchas.md.
func (s *FilesystemService) PickPrivateKeyFile() string {
	path, err := s.app.openFileDialog(openDialogOpts{
		title: "Select private key",
		filters: []fileFilter{
			{displayName: "Private Key Files (*.p8, *.pem, *.key)", pattern: "*.p8;*.pem;*.key"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		},
	})
	if err != nil {
		return ""
	}
	return path
}

// PickDirectory opens a native folder-picker dialog and returns the selected path.
// Returns an empty string if the user cancels. The dialog opens in the currently
// opened folder when set (matching PickOpenFile/PickAnyFile); `currentWorkdir`
// returns "" when no folder is open, which lets the OS pick the location as before.
// CanCreateDirectories enables the "New Folder" button so the user can create a
// fresh (empty) destination in place — e.g. a scaffold target for a template.
func (s *FilesystemService) PickDirectory() string {
	path, err := s.app.openDirectoryDialog(openDialogOpts{
		title:                "Select folder",
		defaultDirectory:     s.app.currentWorkdir(),
		canCreateDirectories: true,
	})
	if err != nil {
		return ""
	}
	return path
}

// OpenFolderInNewInstance opens dir in a new in-process native Thaw window
// (VS Code's "Open Folder in New Window") via WindowManager / Wails v3
// Window.NewWithOptions, sharing the live Snowflake connection and caches while
// isolating the window's folder, file watcher, and editor tabs.
func (s *FilesystemService) OpenFolderInNewInstance(dir string) error {
	_, err := s.app.OpenFolderInNewWindow(dir)
	return err
}

// PickFileForFormatPreview opens a native file-picker filtered to common data
// file extensions. Returns the chosen path, or "" if the user canceled.
func (s *FilesystemService) PickFileForFormatPreview() string {
	path, err := s.app.openFileDialog(openDialogOpts{
		title: "Select a data file to preview",
		filters: []fileFilter{
			{displayName: "Data Files (*.csv, *.tsv, *.json, *.ndjson, *.jsonl)", pattern: "*.csv;*.tsv;*.txt;*.json;*.ndjson;*.jsonl"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		},
	})
	if err != nil {
		return ""
	}
	return path
}

# internal/session

> Per-window geometry persistence — saves and restores window positions, dimensions, and maximised state across launches while preserving full backward compatibility with single-window `session.json` files.

## Responsibility

Serialises a `SessionState` struct (top-level `WindowState` for the primary `"main"` window plus a `windows` map keyed by persistence key such as `"main"` or `"folder:<cleanPath>"`) to a JSON file in an OS-specific user-data directory using atomic temp-file writes serialized under a mutex.

## Key files

| File | Purpose |
|---|---|
| `session.go` | `MainWindowKey`, `WindowState`, `SessionState`, `LoadWindowState()`, `LoadWindowStateFor(key)`, `SaveWindowState(s)`, `SaveWindowStateFor(key, s)`. |
| `session_test.go` | Unit and race tests covering legacy single-window JSON migration, per-window persistence, concurrent saves, and secondary-entry capping. |
| `path_prod.go` | `StatePath()` for production builds (`//go:build !dev`): macOS `~/Library/Application Support/thaw/session.json`, Windows `%LOCALAPPDATA%\thaw\session.json`, Linux `$XDG_DATA_HOME/thaw/session.json`. |
| `path_dev.go` | `StatePath()` for dev builds: local `./thaw-session.json`. |

## Key types & functions

| Symbol | Description |
|---|---|
| `MainWindowKey` | `"main"` — canonical persistence key for the primary window. |
| `WindowState` | `{ x, y, width, height int; maximised bool }` — JSON tag for `maximised` uses British spelling for backward-compatibility with existing session files. |
| `SessionState` | Embeds `WindowState` at top level (kept in sync with `"main"`) plus `Windows map[string]WindowState` (`"windows"`) for per-window geometry. |
| `LoadWindowState()` / `LoadWindowStateFor(key)` | Returns `(WindowState, true)` on success; `(zero, false)` if missing, unparseable, or implausible (`width < 100` or `height < 100`). Legacy single-window files seamlessly satisfy `MainWindowKey` lookups. |
| `SaveWindowState(s)` / `SaveWindowStateFor(key, s)` | Serialised, atomic read-modify-write updating only `key` (and top-level fields when `key == MainWindowKey`), capping secondary entries to 32. |
| `StatePath()` | Returns the OS-specific file path, creating the parent directory as needed. |

## Patterns & integration

- `internal/app/run.go` calls `LoadWindowStateFor(MainWindowID)` during launch to set the main window's initial geometry.
- `internal/app/windows.go` (`WindowManager`) loads and saves per-window geometry (`"main"` and `"folder:<cleanDir>"`) during `openFolderInNewWindow`, `WindowClosing`, `ShouldQuit`, and `shutdown`.
- Dev and production `StatePath` functions are selected at compile time via build tags.

## Gotchas

- The JSON key for the maximised field is `"maximised"` (British spelling) — do not change it, as existing session files on user machines use this key.
- Top-level `x`, `y`, `width`, `height`, `maximised` fields are preserved alongside `windows` so older versions and E2E checks reading single-window JSON keep working seamlessly.
- Implausible dimensions (`width < 100`, `height < 100`) are rejected and treated as a missing file, preventing a zero-size window on corrupt or zeroed state files.

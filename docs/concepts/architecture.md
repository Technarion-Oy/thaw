# Architecture

Thaw is a native desktop Snowflake manager built with **Wails v3**: a Go backend and a React/TypeScript frontend compiled into a single binary. The frontend is embedded via `//go:embed all:frontend/dist` in `main.go`.

```
┌─────────────────────────────────────────────────────────────┐
│  Frontend (React 19 + TS, Ant Design, Monaco, TanStack)      │
│  pages/ · components/ · store/ (Zustand) · utils/            │
└───────────────▲─────────────────────────────┬───────────────┘
                │  @wailsio/runtime           │  frontend/bindings/ (auto-generated)
                │  EventsOn(...)              │  app/<service>.ts · sqleditor/service.ts
┌───────────────┴─────────────────────────────▼───────────────┐
│  Wails v3 runtime bridge                                     │
└───────────────▲─────────────────────────────┬───────────────┘
                │  a.emit(...)                │  method dispatch
┌───────────────┴─────────────────────────────▼───────────────┐
│  Go backend                                                  │
│  internal/app  (App + domain services — thin delegators)     │
│  internal/sqleditor.Service (separate Wails-bound service)   │
│  internal/<domain> packages (SQL builders, parsers, logic)   │
│  internal/snowflake (gosnowflake driver wrapper + pool)      │
└──────────────────────────────────────────────────────────────┘
                              │
                              ▼
                      Snowflake account
```

## IPC flow

1. A component calls a generated binding in `frontend/bindings/thaw/internal/app/<service>.ts` (`app`, `filesystemservice`, `gitservice`, `settingsservice`, `aiservice`, `mcpservice`, `updaterservice`, `connectionservice`, `queryservice`, `snowparkservice`, `migrationservice`, `erdesignerservice`, `objectsservice`, `ddlservice`, `accountservice`, `policyservice`, `containerservice`) or `frontend/bindings/thaw/internal/sqleditor/service.ts` for SQL-editor analysis.
2. The Wails v3 runtime dispatches to the matching Go method on the bound service in `internal/app` or `sqleditor.Service`.
3. Bound IPC methods are **thin delegators**: nil-check the connection (when Snowflake-backed), then call into an `internal/<domain>` package that does the real work.
4. Results flow back as JSON; long-running work emits Wails events — either broadcast (`a.emit`) for app-wide state (`connection:changed`, `querylog:*`, `menu:theme`) or targeted to a single window (`a.emitToWindow` / `a.emitToActiveWindow`, backed by `WebviewWindow.DispatchWailsEvent`) for window-scoped actions (`menu:*`, `fs:changed`, `query:statement-*`, `terminal:*`). Components subscribe via `EventsOn(...)` from `frontend/src/utils/wailsRuntime.ts` (which unwraps Wails v3's `event.data` payload).

`frontend/bindings/` is **auto-generated** by `wails3 generate bindings -ts -i -clean=true` — never edit it by hand. After changing any bound service method signature, regenerate.

## Multi-window state ownership

Thaw runs multiple native Wails v3 windows (`/?windowId=main`, `/?windowId=win-<n>`, and detached windows `/?windowId=win-<n>&mode=detached&handoff=<id>`) inside a single Go process, coordinated by `WindowManager` (`internal/app/windows.go`, `internal/app/detached.go`):

- **Shared across windows (Go)**: Snowflake `client` and `connectParams` (broadcast via sanitized `connection:changed`), object metadata cache, `fnmeta` SQLite cache, session query log, Snowpark notebook kernels (keyed by `tabId`), and global app config (`config.json`).
- **Per-window (Go)**: `workdir` & `workdirOverridden`, `filesystem.Watcher` (emitting `fs:changed` only to its owning window), embedded terminal PTY (`terminal:*`), `tabSessions` ownership (`SyncWindowTabs`, plus atomic ownership transfer during `DetachWindow`/`ReattachWindow` so detached SQL tabs and notebooks reuse their existing Snowflake session and Python kernel), MCP session workspace-root resolution (`StartMCPSession`), short-lived one-shot `handoffStore` (`DetachWindow` / `TakeDetachedHandoff` / `ReattachWindow` / `OpenSQLInWorkspaceWindow`), workspace-targeted routing (`emitToWorkspaceWindow` so MCP tools and workspace menu actions bypass detached windows), per-window `WindowClosing` close guard + app-level `ShouldQuit`, and per-window geometry in `internal/session` (`session.json` preserves top-level `"maximised"` single-window fields alongside a `"windows"` map keyed by `"folder:<dir>"` or `"detached:<kind>"`). Opening an already-open folder focuses its existing workspace window.
- **Single-instance, OS file associations & `thaw://` deep links (`internal/app/launch.go`, `deeplink.go`, `run.go`)**: Wails v3 `SingleInstance` (`UniqueID: "com.technarion.thaw"`, `"com.technarion.thaw.dev"` in `-tags dev` builds) hands off second-instance CLI arguments (`OnSecondInstanceLaunch`) to an asynchronous, bounded FIFO worker queue (so bursts never block Wails's cap-1 `secondInstanceBuffer` against UI-thread `InvokeSync`), macOS `events.Common.ApplicationOpenedWithFile` delivers Finder double-clicks and Dock folder drops, and `events.Common.ApplicationLaunchedWithUrl` delivers OS `thaw://` deep-link opens (deduplicated against cold-launch `os.Args` on Windows/Linux). Incoming paths are validated fail-closed (rejecting unknown flags, UNC network paths, remote `file://` URIs, unknown URI schemes, control characters, and non-regular files such as FIFOs/devices, capped at 256 raw args / 16 targets per launch; file-size enforcement is unified at 64 MiB on the open FD inside `filesystem.ReadFile`). Incoming `thaw://` URLs are routed strictly through `ParseDeepLink` (allow-listed routes `object` and `query-history` only, allow-listed query keys `account`/`args`, strict identifier/query-ID/routine-signature validation, zero SQL execution or Snowflake mutation), dispatched to the active workspace window (never detached windows) via `"app:deep-link"` or queued until `ConsumePendingDeepLinks(windowID)` drains them after mount. Directories open/focus via `WindowManager.openFolderInNewWindow`, while files route to the workspace window owning their ancestor directory (using cached canonical workdirs outside `wm.mu`, never detached windows) via `"app:open-file"` or queue per-window until `ConsumePendingOpenFiles(windowID)` drains them after the workspace mounts. OS file associations (`.sql`, `.ipynb`) and the `thaw://` custom protocol are registered in `build/config.yml`, `build/darwin/Info*.plist`, `build/windows/installer/project.nsi`, and `build/linux/thaw.desktop` (`Exec=thaw %U`, `x-scheme-handler/thaw;`).
- **Per-window vs shared (Frontend)**: `queryStore` and `panelLayoutStore` partition `localStorage` keys via `windowStorageKey` (`frontend/src/utils/windowContext.ts` — `"main"` keeps unprefixed keys, folder windows key by `&storageKey=folder:<dir>` so tabs and panel layout persist per folder across close and reopen, and detached windows stay in memory without writing to `localStorage`). Global UI preferences (`themeStore`, `editorTabPrefsStore`) stay unprefixed and sync live via `storage` events. Detached windows render `DetachedWindowPage` (`DetachedTabView`, `DetachedResultView`, or `ERDiagramContent`) with a **Re-attach** flow over `"window:reattach"` (and auto-reattach on OS close for detached tabs/notebooks, plus dirty-close / quit confirmation when orphaned or quitting).
- **Desktop notifications, macOS Dock badge & opt-in system tray (`internal/app/notifications.go`, `tray.go`, `runtime.go`)**: Both shell coordinators stay Wails-free behind interfaces (`osNotifier`/`dockBadger` and `osSystemTray`/`osSystemTrayFactory`) whose Wails v3 adapters live in `runtime.go`, and both serialize OS calls onto dedicated async coalescing workers so `WindowFocus`, `ServiceShutdown`, and rapid query bursts never deadlock UI-thread `InvokeSync`. `workNotifier` routes notification clicks back to the exact owning window via `"notification:activate"`. `trayController` materializes lazily on `WindowRuntimeReady` (or live when toggled in **View → System Tray…**), caches parsed `sfconfig` profiles (invalidated on profile CRUD / **Refresh Profiles**), skips redundant `SetMenu` rebuilds, opens a pre-filled `ConnectModal` on the active workspace window via `"tray:open-connect"` when interactive credentials or error recovery are needed, and honors `WindowManager.handleShouldQuit()` off the UI thread on **Quit Thaw**.

## Backend package map

`internal/app/` holds the Wails-bound `App` shell (lifecycle, shared connection/tab-session plumbing, static app metadata, license gate, and embedded terminal PTY) alongside 16 domain services (`FilesystemService`, `GitService`, `SettingsService`, `AIService`, `MCPService`, `UpdaterService`, `ConnectionService`, `QueryService`, `SnowparkService`, `MigrationService`, `ERDesignerService`, `ObjectsService`, `DDLService`, `AccountService`, `PolicyService`, `ContainerService`), split across files by domain (`connection.go`, `query.go`, `filesystem.go`, `git.go`, `config.go`, `snowpark.go`, `migration.go`, `erdesigner.go`, `objects.go`, `ddlexport.go`, `users.go`, `warehouse.go`, `tag.go`, `computepool.go`, …). `run.go` wires `application.New`, `Services`, and the main window; `menu.go` builds the native menu; `runtime.go` isolates Wails v3 runtime helpers; `events.go` registers typed events.

Everything else under `internal/` is a focused domain package. Each has its own `README.md`; highlights:

| Package | Role |
|---------|------|
| `snowflake` | gosnowflake driver wrapper, session-state-aware pool, object-listing TTL cache, result-parsing helpers |
| `objectkind` | the canonical object-kind registry (KIND, SHOW plural, label, order, `GET_DDL` type) every backend consumer derives from, and the source of the generated frontend artifact — a leaf package with no Thaw imports |
| `sqleditor` | SQL diagnostics & JOIN-suggestion engine (its own Wails-bound `Service`) |
| `ddl` | statement splitter + DDL metadata extraction + parallel export pipeline |
| `config` | TOML/JSON app config, feature flags, IT-admin enforced policies (secrets scrubbed out — see `secrets`) |
| `secrets` | OS-native credential store (macOS Keychain / Windows Credential Manager / Linux Secret Service; `0600` file fallback) for Thaw-owned secrets kept out of `config.json` |
| `tasks`, `warehouse`, `table`, `column`, `pipe`, `stage`, `secret`, `backup`, `objects`, `queryhistory`, `queryprofile`, `dbtproject`, `snowgitrepo`, `integrations`, `keypair`, `fileformat`, `procedure` | per-object SQL builders + parsers (thin-delegator domains) |
| `migration`, `snowpark` | larger features exposing their own `Service` |
| `gitrepo` | local git via go-git; `filesystem` | file I/O + FS watcher; `sfconfig` | `~/.snowflake/config.toml` reader/writer |
| `ai` | OpenAI/Google/Ollama HTTP clients; `fnmeta` | function-catalog SQLite cache |
| `logger`, `crashreport`, `session`, `sysinfo`, `version`, `apperrors`, `architecture` | cross-cutting infrastructure |

See [`internal/app/README.md`](../../internal/app/README.md) for the full file-by-file breakdown.

## Frontend layout

- **`store/`** — ~14 Zustand stores. Core ones: `connectionStore`, `queryStore` (SQL tabs/results), `objectStore` (sidebar tree + cache), `sessionStore`, `themeStore`, `panelLayoutStore`, `gridStore` (results grid — a singleton, see gotchas), `featureFlagsStore`, `mcpStore`, `notebookToolbarStore`.
- **`pages/`** — top-level page components (`QueryPage` orchestrates the workspace).
- **`components/`** — feature UI grouped by domain (`editor/`, `results/`, `layout/`, `sidebar/`, `toolbar/`, `notebook/`, plus per-object-type modal folders).
- **`utils/`, `schemas/`, `styles/`** — helpers, validation/JSON schemas, and global CSS.

Each folder has its own `README.md`.

## Where data lives

- **App config** (connection, git, AI, feature flags, session tuning): `config.json` (`0600` for the API key) in the OS app-support dir.
- **Window/session state**: `session.json` in the OS data dir.
- **Snowflake CLI profiles**: `~/.snowflake/config.toml` (read and text-level-edited, preserving comments).
- **Function-catalog cache**: SQLite via `internal/fnmeta`.
- **Logs & crash reports**: OS-specific log dir via `internal/logger` / `internal/crashreport`.

See `README.md` → Configuration for exact paths per platform.

## Related

- [Patterns](patterns.md) · [Gotchas](gotchas.md) · [Onboarding](onboarding.md)
- The Draw.io system diagram and its maintenance rules: [`ARCHITECTURE_DIAGRAM.md`](ARCHITECTURE_DIAGRAM.md).

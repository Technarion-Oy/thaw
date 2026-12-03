# frontend/src/pages

> Top-level page components that compose the full application UI from stores, layout primitives, and feature components.

## Responsibility

Pages are the root of the React component tree mounted by the Wails webview.
Each page owns the application-level orchestration for a screen: it wires
stores together, manages per-screen local state, registers Wails event
listeners, drives IPC calls that span multiple domains, and composes the layout
from reusable components under `components/`.

## Files

| File | Purpose |
|------|---------|
| `QueryPage.tsx` | The sole top-level page; renders the complete SQL editor, notebook, diff, and results UI. Owns query execution, tab lifecycle, per-tab result history, cross-tab search, and panel split logic. |

## QueryPage in detail

`QueryPage` is the single page in the application. Every screen the user
interacts with (SQL editor, notebook, DDL diff, results grid, terminal,
modals) is composed here.

### Responsibilities

**Query execution pipeline**

The two-phase async pipeline (`StartQuery` → `WaitForQueryResult`) lives
entirely in `QueryPage`'s `runQuery` function. This is the only path that
populates `resultHistory` and makes results visible in the UI. The store's
`executeWith` is a lower-level escape hatch that bypasses the history. Wails
events `query:statement-start` and `query:statement-qid` drive multi-statement
progress tracking and per-statement editor highlighting.

**Tab session management**

`QueryPage` tracks which tab IDs are new or removed (via a `tabIdsSig` tab-id
signature subscription, so the effect fires only when the tab *set* changes — not
on every keystroke) and calls `InitTabSession`/`CloseTabSession` via IPC
accordingly. Session init mode
(`lazy` vs `eager`) is loaded from the backend and re-read whenever the user
saves session config. On tab switch, `useSessionStore.setActiveTab` is called
for instant feedback from cache, followed by `loadContext` for a fresh
round-trip to Go.

**Per-tab result history**

Result history (`HistoryEntry[]`) is local React state keyed by tab ID (a
`Map<string, HistoryEntry[]>`). Up to ten unpinned entries plus all pinned
entries are retained per tab. History state is not persisted — it resets on
page reload.

Because it's keyed by tab ID rather than by file, a **reused preview tab**
(VS Code–style — `queryStore.openFile` recycles one clean, idle preview tab in
place, keeping its ID; see the store README) would otherwise surface the
previous file's results. `QueryPage` listens for the `thaw:tab-reused` event the
store fires on recycle and drops that tab ID's `tabHistories`/`tabHistoryIds`/
`tabCompareIds` entries (and its `readSeqRef` file-read guard), mirroring the
`Tab.result`/`error` reset the store does for the reused tab.

**Typing & drag-selection stay off the re-render path (#762)**

`QueryPage` renders the whole page — the results grid (`ResultGrid`, a heavy
TanStack table) included — so it must **not** re-render on every keystroke or
every character dragged across during a selection. A keystroke does `setSql`,
which rebuilds the `tabs` array and the flat `sql` alias, and dragging updates
`selectedSql`. `QueryPage` therefore avoids subscribing to `sql`, `tabs`, or the
raw `selectedSql` string: it selects only the fields it renders (boolean
`hasSelection`/`isRunning`/`error` + stable action refs, via `useShallow`) and
subscribes to the tab-id signature (`tabIdsSig`) rather than the `tabs` array.
Both `sql` and `selectedSql` are read via `useQueryStore.getState()` inside
`runQuery` (and the save/close callbacks already read `getState().tabs`).
`TabBar` uses the same signature trick — it subscribes to a signature of only
the fields the strip shows (id/title/path/kind/diff/mcpOrigin/orphaned/dirty)
and snapshots the live array with a `useMemo` keyed on it. `SqlEditor` is the
only component that re-renders per keystroke (it reads `sql` for the controlled
Monaco `value`); its `options` object and `onChange` handler are memoized so
`@monaco-editor/react` doesn't re-apply options / re-subscribe the change
listener each character.

**Panel layout and split drag**

The vertical editor/results split (fraction 0–1) and the horizontal
primary/compare editor split are both managed with mouse-event handlers that
update local state during drag and flush to `panelLayoutStore` on mouse-up.
Local state drives CSS `flex` directly during drag to avoid React re-render
overhead.

**Wails event listeners**

`QueryPage` subscribes to multiple Wails events on mount:
- `menu:snowpark-open-notebook` — opens a file-picker then loads the notebook.
- `menu:snowpark-new-notebook` — opens a blank notebook tab.
- `query:statement-start` / `query:statement-qid` — multi-statement progress.
- `fs:changed` — file watcher change event; re-reads every open file-backed tab
  from disk (see "File-backed tab recovery" below) so external edits are
  reflected. Independent of `FileBrowser`'s own `fs:changed` listener.

`QueryPage` also owns the **watcher lifecycle** (`StartFileWatcher`/`StopFileWatcher`,
keyed on `gitStore.exportDir`, gated by the `fileWatcher` flag). It lives here —
not in `FileBrowser` — because `QueryPage` is always mounted, whereas the sidebar
(and `FileBrowser`) is unmounted when hidden via ⌘B, which would otherwise stop
the watcher and silently freeze tab refresh.

Custom DOM events handled here:
- `thaw:execute-in-tab` — emitted by `queryStore.executeInNewTab` to ask
  `QueryPage` to run the query through the full pipeline.
- `thaw:connect` — triggered when `runQuery` is called while disconnected,
  causing the connect modal to open.
- `thaw:session-config-saved` — re-reads session init mode after config save.
- `thaw:export-ddl` — emitted by `Sidebar`'s **Export DDL…** database context-menu
  action with `detail.databases`; opens `ExportOptionsModal` (the same dialog as
  **Tools → Export Database DDL…**) with those databases pre-selected.

**File-backed tab recovery**

On mount — and whenever a `fs:changed` watcher event arrives — `QueryPage`
iterates all tabs in the store and re-reads file-backed tabs from disk (SQL files
via `ReadFile`, notebooks via `ReadNotebook`) through the shared `rereadTab`
helper, calling `refreshFileTab` (clean tabs adopt the disk content; dirty tabs
keep the user's edits but advance their saved baseline, VSCode-style) or
`orphanFileTab` only when the file is genuinely gone — detected via the backend's
locale-independent "file not found" marker, so transient IPC/permission errors
(and localized OS messages) never orphan a still-valid tab. A per-tab read
sequence makes the latest read win, so out-of-order completions can't revert a
tab to stale content.

**Modal orchestration**

`QueryPage` owns the open/closed state and renders all application-level
modals: `SessionPropertiesModal`, `AccountParametersModal`, `SnippetsModal`, `ExportPathFormatModal`,
`MigrationModal`, `DbtProjectModal`, `FunctionCatalogModal`,
`KeyboardShortcutsModal`, `AboutModal`, `QueryProfileModal`, and the close-tab
confirmation dialog.

**Recently-closed tab stack**

A `closedTabsRef` captures closed tabs (path, title, SQL, kind) so they can be
reopened with `Cmd+Shift+T` / `Ctrl+Shift+T`.

### Stores consumed

- `queryStore` — tab list, active tab, SQL, results, running state
- `sessionStore` — role/warehouse/database/schema, per-tab context cache
- `connectionStore` — `isConnected`, `disconnect`
- `themeStore` — resolved theme, editor font/size (passed to Monaco)
- `panelLayoutStore` — editor split, sidebar widths
- `featureFlagsStore` — gates terminal, cross-tab search, and other features
- `notebookToolbarStore` — kernel state and callbacks for `NotebookToolbarSlot`
- `gridStore` — `resetNavigation()` called on tab switch

### IPC entry points called directly by QueryPage

Imported from per-service bindings under `bindings/thaw/internal/app/` (`queryservice`, `connectionservice`, `snowparkservice`, `filesystemservice`, `settingsservice`, `app`) and `bindings/thaw/internal/sqleditor/service`:

`StartQuery`, `WaitForQueryResult`, `CancelQuery`, `SetQueryLogEnabled`, `GetSqlStatementRanges`,
`GetSessionContext`, `InitTabSession`, `CloseTabSession`, `GetSessionInitMode`,
`ReadFile`, `ReadNotebook`, `NotebookUseContext`, `SaveFile`, `SaveNotebook`,
`PickSaveFile`, `PickOpenFile`, `PickNotebookFile`, `SaveBinaryFile`,
`PickSaveExportFile`, `GetSessionParameters`, `GetSessionVariables`,
`GetAccountParameters`, `GetCurrentUser`, `GetCurrentRegion`, `GetSnowsightURL`, `Disconnect`.

## Gotchas

- `runQuery` captures `activeTabId` at call time into `runTabId`. All
  subsequent state updates use `runTabId` so results from background queries
  land in the correct tab even if the user switches tabs mid-execution.
- The multi-statement statement index emitted by Go is relative to the
  selection (not the full buffer). `QueryPage` offsets it by
  `selectionBaseStmtIdxRef` to drive editor highlighting correctly for partial
  runs.
- Pending queries (initiated while disconnected) are stored in
  `pendingQueryRef` and re-run once `isConnected` transitions to `true`.
- File-backed tab content is cleared in `queryStore` persistence to avoid
  localStorage quota exhaustion. `QueryPage` re-reads from disk on mount.

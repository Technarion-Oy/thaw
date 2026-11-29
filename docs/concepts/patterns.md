# Key patterns

Reusable patterns used throughout Thaw. Per-module specifics live in each folder's `README.md`; this page is the cross-cutting reference.

## Adding a Go → frontend IPC method

1. Add a public method to the bound service struct matching its domain in `internal/app/<domain>.go`:
   - Domain services: `*FilesystemService` (`filesystem.go`), `*GitService` (`git.go`), `*SettingsService` (`config.go`, `logprefs.go`, `secrets.go`), `*AIService` (`ai.go`), `*MCPService` (`mcp.go`, `editorcontext.go`, `openform.go`), `*UpdaterService` (`updater.go`), `*ConnectionService` (`connection.go`, `profiles.go`, `session.go`, `mfaprompt.go`), `*QueryService` (`query.go`, `querylog.go`), `*SnowparkService` (`snowpark.go`, `notebook_native.go`), `*MigrationService` (`migration.go`), `*ERDesignerService` (`erdesigner.go`), `*ObjectsService` (`objects.go`, `parameters.go`, `fnmeta.go`, `table.go`, `stage.go`, `tasks.go`, …), `*DDLService` (`ddlexport.go`, `builders.go`, `sqlformat.go`), `*AccountService` (`users.go`, `warehouse.go`, `integrations.go`, `backup.go`), `*PolicyService` (`tag.go`, `*policy.go`), `*ContainerService` (`computepool.go`, `service.go`, `imagerepository.go`, `gateway.go`, `snapshot.go`).
   - Core desktop shell (`*App`): `app.go` (lifecycle, metadata, shared connection/tab-session plumbing), `license.go` (license gate), `shell.go` (embedded terminal PTY). `run.go`, `menu.go`, `runtime.go`, and `events.go` hold Wails wiring, native menu, runtime helpers, and typed event registration.
2. Run `wails3 generate bindings -ts -i -clean=true` to regenerate `frontend/bindings/`.
3. Import from `"../../../bindings/thaw/internal/app/<service>"` in the component (e.g. `objectsservice`, `ddlservice`, `accountservice`, `policyservice`, `containerservice`, `connectionservice`, `queryservice`, `filesystemservice`, `gitservice`, `settingsservice`, `aiservice`, `mcpservice`, `updaterservice`, `snowparkservice`, `migrationservice`, `erdesignerservice`, or `app`).

## Thin-delegator pattern

Bound IPC methods in `internal/app/` should be **thin delegators**: a nil-check, one call into a domain package, and a return. All real logic — SQL string building, `snowflake.QueryResult` parsing, validation, key generation, multi-step orchestration — lives in `internal/<domain>` packages so it is independently unit-testable without a live connection or a bound service.

```go
// internal/app/warehouse.go — thin delegator
func (s *AccountService) GetWarehouseMeteringHistory(wh, start, end string) ([]warehouse.WarehouseMeteringRow, error) {
    client := s.app.currentClient()
    if client == nil { return nil, apperrors.ErrNotConnected }
    return warehouse.GetMeteringHistory(s.app.fctx(FeatureWarehouses), client, wh, start, end)
}
```

Conventions for the domain package:

- High-level funcs take `(ctx context.Context, client *snowflake.Client, …)` and return **domain types** (e.g. `warehouse.WarehouseMeteringRow`, `backup.BackupRow`, `table.TableSettings`, `keypair.KeyPairResult`, `queryhistory.QueryHistoryRow`, `objects.ColumnComment`). Types live in their domain package, **not** in `internal/app`.
- Pure helpers are split out for testing: `Build*Sql(...) (string, error)` builders and `Parse*(res *snowflake.QueryResult) […]` parsers. `App` calls `client.Execute()` / `ExecDDL()`.
  - **Validated-wrapper variant** (`queryhistory`): when a builder embeds a value that must be pre-validated (e.g. a `SESSION_ID` embedded unquoted as a bare integer), keep the builder **unexported** (`buildQueryHistorySql`) and route all external access through the exported `Get*` wrapper, which validates first and returns an error. The builder treats the precondition as an invariant — an invalid value reaching it is a programmer error and **panics**, rather than silently producing a wrong query.
- Shared result-parsing helpers live in `internal/snowflake/result.go` (`ColIdx`, `CellString/CellFloat/CellInt64/CellBool`, `PropertyPair{Key,Value}`, `ResultToPairs`, `SessionParam/SessionVar`, `QuoteSessionParamValue`).
- **Exceptions that stay in `internal/app`** (coupled to `App` state / Wails event emission / goroutine orchestration): `StartQuery`, `WaitForQueryResult`, `CancelQuery`, `RunExplain`, the shell PTY methods, `ExportDatabaseDDL`/`ExportAllDatabasesDDL`, `GetSessionContext`, and the editor-prefs/session-config backfill getters.
- Frontend model refs use the new TS namespaces (`backup.`, `objects.`, `warehouse.`, `table.`, `keypair.`, `queryhistory.`, and `snowflake.` for `PropertyPair`/`SessionParam`/`SessionVar`); only `app.AppInfo` remains in the `app` namespace.

## Emitting events Go → frontend

All Wails runtime calls in `internal/app/` are isolated to the five shell files (`app.go`, `run.go`, `runtime.go`, `menu.go`, `events.go`, guarded by `TestWailsRuntimeIsolatedToShellFiles`), with domain files calling only the thin helpers in `internal/app/runtime.go`.

Every custom event is registered with its concrete Go payload type (or `application.Void` for payload-free events) via `application.RegisterEvent[T](name)` in `internal/app/events.go` (guarded by `TestAllEmittedEventsAreRegistered` and `TestRegisteredEventsValidatePayloads` in `internal/app/events_test.go`). Running `wails3 generate bindings -ts -i -clean=true` generates `@wailsio/runtime` `CustomEvents` module augmentation (`frontend/bindings/github.com/wailsapp/wails/v3/internal/eventdata.d.ts`) and event-name constants (`frontend/bindings/events/index.ts`).

All frontend runtime calls (`EventsOn`, `EventsEmit`, `ClipboardGetText`, `ClipboardSetText`, `BrowserOpenURL`) go through `frontend/src/utils/wailsRuntime.ts` (guarded by `wailsRuntime.test.ts`), where `EventsOn` and `EventsEmit` are strictly typed against `keyof Events.CustomEvents` — unknown event names and mismatched payload types fail `tsc --noEmit` at compile time and Wails runtime validation in Go:

```go
// internal/app/events.go
application.RegisterEvent[MyPayload]("domain:event")

// internal/app/<domain>.go
a.emit("domain:event", MyPayload{...})
```
```ts
import { EventsOn } from "../../utils/wailsRuntime";

// `data` is inferred as the generated MyPayload type; no manual cast needed.
const cleanup = EventsOn("domain:event", (data) => { ... });
// call cleanup() on unmount
```

## Adding a native menu item

Every item lives in `buildMenu` (`internal/app/menu.go`) and only emits a `menu:*` event — the frontend listener (usually in `QueryPage.tsx`) does the work.

**If the item's feature needs a live Snowflake connection**, add it with the local `addConnectionItem(menu, label, accelerator, event, data...)` helper instead of `AddText`. That starts the item `Disabled` (the app always launches disconnected) and enrolls it in the `app.setMenuConnected` callback, which `Connect`/`Disconnect` (`internal/app/app.go`) call to grey it out or restore it. Offline-capable items (local files, preferences, git, terminal, help) keep plain `AddText`.

**Several items opening the same dialog** share one event and pass their difference as the trailing `data` payload (the Container Services submenu emits `menu:container-services` with `"pools"`, `"services"`, …), so the frontend needs a single listener. `addConnectionItem` returns the item, so callers that also need to gate it on something else (a feature flag) can collect it.

Menu state that changes at runtime follows the same shape: `buildMenu` assigns a `func(...)` field on `App` (`setMenuConnected`, `setQueryLogMenuCheck`), and the mutator calls `SetEnabled`/`SetChecked` directly on the `*application.MenuItem` (which updates the live native menu item in place on all three platforms — never call `appMenu.Update()` after startup). Call sites must nil-guard the field — tests construct `App` without a menu.

Backend `ErrNotConnected` guards stay in place regardless: greying out is UX, not enforcement.

## Zustand stores

- `connectionStore` — active connection, role, warehouse, database
- `queryStore` — SQL tabs, results, selected SQL, active query
- `objectStore` — sidebar tree (databases, schemas, objects); also an instant cache for the search cascade
- `themeStore` — light/dark/system + editor font/size
- `sessionStore` — persisted session state
- `panelLayoutStore` — persisted panel sizes
- `diffStore` — DDL diff comparisons
- `gitStore` — git repo state
- `notebookToolbarStore` — bridges `NotebookTab` kernel state/callbacks to the unified Toolbar
- `gridStore` — results grid selection range, search, column formatting, conditional formatting (a **singleton** — see [gotchas](gotchas.md))
- `featureFlagsStore` — feature flags, loaded on startup, reloaded after the modal saves
- `mcpStore` — MCP session state

## Adding a feature flag

Flags live in `internal/config/config.go` (`FeatureFlags`) and surface via **View → Enabled Features…**. Most flags default to enabled — the `Initialized` sentinel prevents Go's zero-value `false` from silently disabling features on a fresh install (opt-in flags like `queryLog`/`mcpServer` default to `false`).

1. **`internal/config/config.go`** — add a `bool` field to `FeatureFlags`, set it `true` in `DefaultFeatureFlags()`, bump `flagsVersion`, and add migration logic to `MigrateFlags()`.
2. **`wails3 generate bindings -ts -i -clean=true`** — regenerates `frontend/bindings/thaw/internal/config/models.ts`.
3. **`FeatureFlagsModal.tsx`** — add a `<FlagRow>` (with `locked={locked.myNewFeature}`) in the right category.
4. **In the gated component** — read the flag from `featureFlagsStore` and pass `disabled` + `disabledReason` to `menuItem` (Sidebar), or conditionally render/disable your UI. When a flag is `false`, the feature must be HIDDEN or DISABLED.
5. **If the feature has a native menu item** — gate it there too. `buildMenu` keeps flag-gated items in their own slice and recomputes `Disabled` from *both* the connection and the flags in one `refresh()` closure; `App.setMenuFeatureFlags` (assigned by `buildMenu`, like `setMenuConnected`) is pushed by `App.syncMenuFeatureFlags` from `startup` and from `SaveFeatureFlags`. Flag-gated items start optimistically enabled, mirroring `featureFlagsStore`'s optimistic defaults. `containerServices` (Snowpark → Container Services ▸) is the template.

Also update `FEATURES.md` (and its "User-Toggleable Features" list if toggleable), plus `internal/config/adminconfig.go` (+ its `_darwin.go` / `_windows.go` policy-key tables) when the flag should be admin-lockable.

**Reserve a user toggle for real user choices.** Basic functionality — standard SQL commands, core editor search, everyday data workflows — should ship always-on rather than behind a switch (issue #567 removed a batch of these). A flag earns a user-facing row only when it hides an admin surface, declutters the UI for a whole optional workflow, lets credit-conscious users stop background Snowflake/AI queries, or is genuinely experimental/opt-in.

**Removing a toggle** (two shapes):

- *Delete the flag entirely* — only when the flag is **not** admin-lockable (no field in `adminconfig.go`). Drop the field from `FeatureFlags`/`DefaultFeatureFlags()`/`MigrateFlags()`, bump `flagsVersion`, remove the `FlagRow`, un-gate every consumer (Go and TSX), remove it from `featureFlagsStore.ts`, and run `wails3 generate bindings -ts -i -clean=true`.
- *Hide the row but keep the flag* — when IT policy must still be able to force the feature off. Leave `config.go` and `adminconfig.go` untouched, delete only the `FlagRow`, and add the field to `ForceAlwaysOnFlags()` (config.go) so a stale user-stored `false` is overridden to `true` on the read path while admin overrides (applied on top by `LoadAdminConfig`) still win. `loadUserFeatureFlags()` runs `ForceAlwaysOnFlags` after `MigrateFlags`.

### IT-admin enforced policies

Admins can lock flags per platform — macOS managed plist (`Disable<Feature> = true`), Windows Group Policy registry (`Disable<Feature> = 1`), Linux `/etc/thaw/features.json`. Locked flags show a lock icon and can't be changed. Logic in `internal/config/adminconfig.go`; IPC `GetAdminLockedFlags()`.

## Unified Toolbar

`<Toolbar />` (`frontend/src/components/toolbar/Toolbar.tsx`) renders execution controls, action buttons, session selectors (role/warehouse/database/schema), and connection info. Context additions go through the `contextSlot` prop; the notebook adds kernel status via `NotebookToolbarSlot` and Deploy via `primaryAction`. The Toolbar reads session state directly from `connectionStore`/`sessionStore` — no prop drilling.

## Modals opened from anywhere (store-held visibility)

A dialog reachable from more than one place — a native menu item, a sidebar
context menu, a toolbar button — does not own its own `open` state. It is mounted
**once** (in `QueryPage.tsx`, next to the other globally-reachable modals) and its
visibility lives in a tiny Zustand store: `tagManagementStore` (`openView`/`closeView`) is the
minimal shape, `containerServicesStore` the shape to copy when the entry points
must also choose *where* in the dialog to land (`openView(tab)` carries the tab,
`closeView()` keeps it so reopening returns to it).

When several native menu items open the same dialog, they emit **one** event and
carry their difference as the payload — `addConnectionItem(m, label, nil,
"menu:container-services", "pools")` — so the frontend has a single `EventsOn`
listener. Menu payloads are untrusted input from the OS menu layer: narrow them
(`toContainerTab`) rather than casting.

## Sidebar tree node-key formats

Key prefixes identify node types:

- **Columns**: `col:DB:SCHEMA:TABLE:COLUMN` — leaf nodes under `obj:` TABLE/VIEW nodes; carry props for the context menu. **All column DDL is built in the backend `internal/column` package** — the Sidebar and `AddColumnModal` only collect config and call the builder, never construct SQL inline. Datatype/collation reference data also comes from the backend (`internal/snowflake/collations.go`). Altering actions have no user toggle (always on) but stay admin-lockable via the `columnManagement` flag.
- **Git Repos**: `obj:DB:SCHEMA:GIT REPOSITORY:NAME` → `gitbranches:`/`gittags:`/`gitcommits:` → `gitdir:…` → `gitfile:…`
- **Stages**: `obj:DB:SCHEMA:STAGE:NAME` → `stagedir:…` → `stagefile:…`
- **DBT Projects**: `obj:DB:SCHEMA:DBT PROJECT:NAME` → `dbtversion:…` → `dbtdir:…` → `dbtfile:…`

Loading state lives in the shared `loadingGitNodes` Set (namespaced keys). `buildEntryNodes(...)` is the shared stage/DBT helper; `emptyChildNode` is the empty-state placeholder.

Only the `obj:` and `db:` prefixes take part in the tree's Cmd/Ctrl+click and Shift+click multi-selection
(`MULTI_SELECT_PREFIXES` in `Sidebar.tsx`), and a selection never mixes the two — `selectionKind` decides
which bulk context-menu actions are offered. See `frontend/src/components/layout/README.md`.

## Adding a Snowflake object kind

Object-kind metadata lives in **one** place: the registry in `internal/objectkind/kinds.go`. Each `Kind` carries the canonical KIND string, the SHOW plural, the display label, whether `SHOW OBJECTS` already returns it (`Basic`), and its `GET_DDL` object type (`""` = unsupported). Everything derives from it — the per-schema `ListExtendedObjects` commands, the account-wide search plan, `BuildObjectPropertiesQuery`, `buildGetDDLQuery` and its reject-list, and (via `go generate`) the frontend's `OBJECT_KIND_ORDER` / `OBJECT_KIND_LABEL` / `DDL_UNSUPPORTED_KINDS`.

Adding a kind is therefore:

1. One entry in `objectkind.Kinds`, positioned where it should appear in the tree.
2. `go generate ./internal/objectkind/` → refreshes `frontend/src/generated/objectKinds.ts`.
3. An icon + colour in `frontend/src/components/sidebar/objectIcons.tsx`, plus the `--icon-*` variable in `frontend/src/styles/global.css` (light **and** dark blocks).

Icons are the one hand-maintained part (they are React components). Coverage tests fail if any step is skipped — see [testing.md](testing.md#generated-artifact-guards). Kinds that are *not* schema-scoped objects (DATABASE, SCHEMA, WAREHOUSE, ROLE, USER) are deliberately outside the registry and stay explicit in their few consumers.

## Object-listing cache (backend)

`Client` (`internal/snowflake/client.go`) has a per-schema 30 s TTL cache for `ListObjects`/`ListBasicObjects`, keyed by `"DB\x00SCHEMA"` (full) and `"basic\x00DB\x00SCHEMA"` (basic). `getObjectCache` returns `slices.Clone()` to avoid corrupting the backing array. `ClearObjectCache()` / `ClearObjectCacheForDatabase(db)` are IPC methods. The sidebar search cascade is three-tier: `objectStore` (instant) → Go TTL cache → `ListBasicObjects` fallback.

## Structured YAML specs (Form | YAML)

SPCS specifications (service / job, gateway, inference job) are edited with `frontend/src/components/service/SpecEditor.tsx` (#958). The **YAML text stays the value** parents hold and send to the Go builders (which only wrap it in dollar quotes); Form mode is a view over the parsed document:

- Forms are built from the path-bound primitives in `service/specFields.tsx` (`<Str p={["spec","containers",i,"name"]} … />`), reading/writing through `SpecCtx` — so keys a form doesn't render survive a round trip, and there is no hand-written object ⇄ YAML mapper.
- YAML mode is Monaco with a model path `inmemory://spcs/<kind>.spcs`; `editor/monacoSetup.ts` binds the matching hand-written JSON schema (`service/specSchemas/`). Use a non-`.yaml` path — `**/*.yaml` is the dbt catch-all.
- Text that isn't a plain mapping (a `{{ }}` template, syntax errors) stays in YAML with a one-line reason.
- Cross-field checks are pure functions in `service/specDoc.ts`; gate submit on `specProblems(kind, text).length === 0` (it also reports invalid YAML; text containing `{{` is left unchecked).
- Properties modals key the editor on the loaded spec so a reload re-picks Form vs YAML.

## Monaco SQL editor

- Main component: `frontend/src/components/editor/SqlEditor.tsx`; pure helpers in `sqlEditorUtils.ts`.
- `getQualifiedIdent(model, pos)` extracts dotted identifiers; `getStatementLineRanges(sql)` mirrors the Go splitter.
- Module-level caches: `hoverDDLCache` (60 s TTL), `fetchedSchemaObjects` Set.
- **Never register completion/hover providers inside render** — use module-level disposable refs.
- SQL analysis (diagnostics, JOIN suggestions, autocomplete context, ref resolution) goes through the backend `sqleditor.Service` (imported from `bindings/thaw/internal/sqleditor/service`). The frontend resolves nothing inline; `GetAutocompleteContextFull` returns resolved refs, in-editor CREATE TABLE columns, and context-detection flags in one round-trip. Only `node-sql-parser`-dependent checks (`validateWithParser`, `validateBareColumnRefs`) stay in `sqlDiagnostics.ts`.

## Cross-tab search & replace

`CrossTabSearch` (`components/editor/CrossTabSearch.tsx`) renders between the TabBar and editor, triggered by `⌘⇧H` (always available — no feature flag). It searches all tabs (and notebook cells via parsed Jupyter JSON), navigates via the `thaw:scroll-to-line` event (waiting for `thaw:editor-ready` with a 500 ms fallback), and routes replaces on the active non-notebook tab through `editor.executeEdits()` so Monaco's undo stack works.

## File system watcher

`internal/filesystem/watcher.go` (`Watcher`) installs a single recursive watch (`rjeczalik/notify`: FSEvents/macOS, `ReadDirectoryChangesW`/Windows, inotify/Linux) over the whole tree, filters out hidden dirs per-event, and debounces 200 ms per directory. The recursive watch avoids the per-directory file-descriptor exhaustion that broke opening large trees (e.g. a `venv`) on macOS (issue #485). Write events on existing files are emitted as well, so external edits propagate to open editor tabs. `StartFileWatcher(dir)`/`StopFileWatcher()` IPC emit `"fs:changed"` events. `QueryPage.tsx` owns the watcher's start/stop lifecycle (keyed on `exportDir`) — it's always mounted, whereas `FileBrowser` is unmounted when the sidebar is hidden via ⌘B, which would otherwise tear the watcher down. `QueryPage` also listens for `"fs:changed"` and re-reads **every** open file-backed tab (not directory-matched: native dialogs return symlink-resolved paths that the watcher's pre-resolution root can't match) via `queryStore.refreshFileTab` — a clean tab adopts the new disk content; a dirty tab keeps the user's edits but advances `savedSql` to the new disk baseline so it stays correctly dirty and a later save can't silently clobber the external change — or `orphanFileTab` if the file is gone (only on a locale-independent "file not found" marker the backend tags `os.ErrNotExist` with; transient errors never orphan). `FileBrowser.tsx` consumes the same `"fs:changed"` events to incrementally refresh the tree; its own mutations (and editor saves, via the `thaw:file-saved` path) mark dirs in a `selfChangedDirs` Set (500 ms) to suppress the redundant re-list. Always on for users (the `fileWatcher` flag has no modal row — it's tuned under **View → File Watching…**), but still admin-lockable via policy.

## Snowflake CLI profile management

`internal/sfconfig/writer.go` (`SaveProfile`, `DeleteProfile`, `CloneProfile`, `RenameProfile`, `SetDefaultProfile`) manipulates `~/.snowflake/config.toml` at the text level, preserving comments, blank lines, and unknown keys. `atomicWriteFile` writes a temp file then renames at `0600`. The `ConnectModal.tsx` profile UI is gated behind `snowflakeCLIProfileManager`.

## MCP server

`internal/mcp/` hosts read-only MCP servers (official Go MCP SDK) exposing the active connection to external AI clients over SSE/HTTP on `localhost`. `Manager` owns multiple labeled `session`s (ports auto-assign from 9100); each session runs its own dedicated `*snowflake.Client`. Sessions are user-started only and stopped via `StopAll()` in both `App.shutdown()` and `App.Disconnect()`. **`internal/mcp` must not import `internal/app`** (cycle). Gated behind `mcpServer`. Two middlewares wrap the SSE handler (`security.go`): `loopbackGuard` (DNS-rebinding defense) and `tokenGuard` (per-session crypto-random token required on the session-creating `GET`, via `Authorization: Bearer` or `?token=`; message `POST`s are authorized by the SDK's `sessionid`; rejected GETs are logged rate-limited via `authFailureLogger`). Generated client configs (`GetMCPSessionConfig`) carry the token in an `Authorization: Bearer` header via `Manager.SessionEndpoint` (token-free URL + token as separate values), keeping it out of the URL; `tokenGuard` still accepts a `?token=` query parameter as a fallback for URL-only clients. The token is never in `SessionInfo`.

## EXPLAIN precompilation gate

The MCP server's `execute_snowflake_sql` tool uses a three-layer gate (`internal/mcp/gate.go`) to validate every SQL statement before execution:

1. **Single-statement check** — `SplitStatements(sql)` must return exactly 1 statement. Multi-statement SQL is rejected before any Snowflake round-trip.
2. **USE statement check** — `isUSEStatement(sql)` rejects `USE ROLE/WAREHOUSE/DATABASE/SCHEMA` and `USE SECONDARY ROLES`. Detection is `sqltok.FirstToken(sql) == "USE"` (see *Parsing SQL text* below), so it is not defeated by a non-space separator or an unusual comment style. Context-switching is exposed only through dedicated trusted tools (`use_role`, `use_warehouse`, etc.) that can be individually omitted via session pinning.
3. **EXPLAIN plan validation** — `EXPLAIN USING TABULAR <stmt>` is sent to Snowflake. Every operation in the returned plan must be in the `readOnlyOps` allow-list (default-deny). Any unknown operation (including future Snowflake additions) is rejected.

The gate returns a `GateVerdict` struct with `Allowed`, `Operations`, `Rejected`, and `Reason` fields, providing structured feedback to the AI client on why a statement was rejected.

**Key design decisions**: The gate accepts a `queryRunner` interface (not `*snowflake.Client` directly) so unit tests can use a fake implementation with canned results. The `readOnlyOps` map is intentionally conservative — it is better to over-reject than to let a mutation through. The gate is defense-in-depth; the real security boundary is the Snowflake role's grants.

## Parsing SQL text

**Never hand-roll SQL lexing.** Statement classification, identifier matching, and qualified-name splitting all go through `internal/sqltok` (or the `internal/snowflake` helpers built on it). A `strings.HasPrefix`/`ToUpper`/`Split` approximation reproduces only part of the grammar and drifts from it:

| Instead of | Use | Why |
|---|---|---|
| `strings.HasPrefix(strings.ToUpper(sql), "USE ")` | `sqltok.FirstToken(sql) == "USE"` | The literal trailing space demands one ASCII space; a newline, tab, or `USE/*c*/ROLE` slips past. Hand-written comment stripping also misses Snowflake's `//` line comments and its **nested** `/* */` blocks. |
| `strings.HasPrefix(up, "COPY INTO ")` | `sqltok.SignificantTokens(stmt)` then compare `toks[0]`/`toks[1]` | Same problem — and in a **fail-closed** check the failure inverts: valid statements are falsely rejected. |
| `strings.Split(name, ".")` on a qualified name | `snowflake.SplitQualifiedName(name, maxParts)` → `[]IdentPart{Text, Quoted}` | Splitting on every dot mis-splits a quoted identifier that contains one: `"MY.DB".PUB` becomes three bogus parts. |
| `strings.ToUpper(a) == strings.ToUpper(b)` on identifiers | `snowflake.IdentEqual(raw, name)` | Snowflake folds **bare** identifiers to uppercase but preserves the case of quoted ones, so uppercasing both sides wrongly matches a case-sensitive name — and never unescapes doubled quotes (`"my""repo"`). |

The boundary: this applies to **SQL text** — statements, identifiers, qualified names. A strict, fail-closed validator over a non-SQL value format (e.g. `parseNumberList` in `internal/table/insert.go`, which parses a bracketed VECTOR literal `[1.0, 2.0]` with an anchored numeric regex) has no comments, string literals, or quoted identifiers in its grammar; plain string/regex code is correct there and a tokenizer rewrite would only add sign-stitching complexity.

## Mode-gated tool registration

The MCP server uses mode-gated registration (`internal/mcp/server.go`) to control which tools are exposed based on the session's execution mode:

```go
func buildServer(client, mode, cfg) *mcpsdk.Server {
    registerTools(srv, client)           // always: schema browsing
    registerDiagTools(srv, client)       // always: diagnostics
    if mode == "readonly" || mode == "explain_only" {
        registerSQLTools(srv, client, mode, cfg)  // gated: SQL execution
    }
}
```

Within `registerSQLTools`, individual context-switching tools are further gated by `SessionConfig` pinning — `use_role` is omitted when `PinnedRole` is true, `use_warehouse` when `PinnedWarehouse` is true. This ensures the AI client cannot switch to a different role or warehouse when the session is pinned.

A tool that is both mode-gated and dependency-gated combines the two conditions in its own registrar, called from **both** `buildServer` and `session.updateMode`, and lists its name in `modeSpecificToolNames` so `updateMode` strips it before re-registering. `deploy_streamlit` is the strictest example — `registerStreamlitModeTools` returns early unless a `WorkspaceRoot` is configured *and* the mode is `readonly`. It is the only tool that mutates Snowflake, so it is deliberately absent from `explain_only` even though that mode registers `execute_snowflake_sql`: `explain_only` promises that no statement is executed.

## Code snippets cascading menu

Implemented via Monaco's internal `MenuRegistry` + `CommandsRegistry` (a one-time module IIFE), not per-editor patching. Snippets respect `editorPrefsRef` at insertion time (`applyPrefsToSnippet`). Definitions live in `snowflakeSnippets.ts`; `SNIPPET_CATEGORIES` drives the submenu. **Do not use `instanceof SubmenuAction` from an external import** — use `MenuRegistry` and let Monaco build the action internally.

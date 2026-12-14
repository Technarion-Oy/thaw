# frontend/src/components/editor

> Monaco-based SQL editor with Snowflake-aware completions, diagnostics, snippets, and cross-tab search.

## Responsibility

Hosts the active query editor. Owns Monaco lifecycle (setup, provider registration, theme),
SQL syntax highlighting, autocomplete, hover DDL, inline AI completions, SQL diagnostics,
git gutter decorations, the tab bar, editor preferences, and the cross-tab search/replace panel.

## Files

| File | Purpose |
|------|---------|
| `SqlEditor.tsx` | Main editor component. Mounts Monaco, registers all completion/hover/code-action/signature providers (module-level, not in render), runs `runDiagnostics` on content change, handles git gutter decoration, clipboard patching, and the snippet context menu via internal Monaco `MenuRegistry`. When grammar-driven kind slots expect `table` (e.g. `FROM`/`JOIN`, issue #1105), surfaces local CTEs and in-editor `CREATE TABLE` names ahead of catalog tables/views/streams. Exports `DiagMarker`, `ColInfo`, `ResolvedRef`, `pendingMcpMarkers`. |
| `sqlEditorUtils.ts` | Pure helpers: `UC`, `quoteIfNecessary`, `colCacheKey` (shared NUL-delimited per-table cache key), `normId` (frontend mirror of the backend `normID` identifier normaliser, for matching captured qualifiers against resolved refs), `FKEntry`, `getFKs` (async, deduped), `getFKsCached`, `setFKCache`, `buildVariableSuggestions`, `getQualifiedIdent`, `getStatementLineRanges`, `identifierRangeAt` (quote-aware column span of the dotted identifier under the cursor, for the cmd/ctrl-hover link underline), `starMenuEligible` (reuses `identifierRangeAt` to gate the "Expand \*" menu — hides it when the `*` is inside a quoted object name), `byteColToUtf16Col` (converts a 1-based UTF-8 byte column to a 1-based UTF-16 Monaco column), `gitDiffLines` (splits file text into the line array fed to `ComputeGitLineDiff` — strips one terminating newline and maps empty text to *zero* lines). No React. |
| `sqlEditorUtils.test.ts` | Unit tests for `identifierRangeAt` (bare/quoted/escaped-quote/unterminated-quote spans), `starMenuEligible` (bare/`alias.*` eligible, quoted-object-name and single-quoted-string hidden, apostrophe-in-`"it's"` still eligible), `normId` (bare→upper, quoted case-preserved/distinct, `""` unescape), `byteColToUtf16Col` (ASCII pass-through, multi-byte/emoji shift, past-end clamp), and `gitDiffLines` (empty text → zero lines, terminating-newline strip, blank lines preserved). |
| `kindCompletions.ts` | Pure kind-aware autocomplete helpers (`extractNamedKinds`, `isAccessManagementStatement`, `isUseRoleStatement`, `buildKindCompletionDrafts`, `SCHEMA_SCOPED_COMPLETION_KINDS`, `ACCOUNT_AND_SPECIAL_KINDS`) translating `GrammarExpected.kinds` (`role`, `user`, `database role`, `share`, `warehouse`, `compute pool`, `integration`, `security integration`, `external volume`, `database`, `schema`, and every schema-scoped object kind) into ranked, deduplicated Monaco completion drafts (issue #1103). No React. |
| `kindCompletions.test.ts` | Vitest unit tests for `extractNamedKinds`, `isAccessManagementStatement`, `isUseRoleStatement`, and `buildKindCompletionDrafts` across roles, users, database roles, shares, warehouses, compute pools, integrations, schema-scoped kinds, and quoting/prioritization. |
| `editorRef.ts` | Singleton ref to the active `IStandaloneCodeEditor`. Exports `setEditorInstance`, `getEditorInstance`, `insertAtCursor`. Kept separate from `SqlEditor.tsx` so Vite Fast Refresh is not broken by mixing component and non-component exports. |
| `monacoSetup.ts` | One-time Monaco initialisation: Snowflake Monarch language, Python & Markdown Monarch grammars (inlined to avoid side-effect imports), YAML worker wiring + monaco-yaml schemas (dbt files by name; the SPCS service/job, gateway and inference specs by in-memory model paths `**/<kind>.spcs` — deliberately not `*.yaml`, which the dbt catch-all claims), `thawDarkTheme`/`thawLightTheme` registration. Called via `ensureMonacoSetup()` guard. Imports the **slim** Monaco API (`editor.api.js` + `editor.all.js`), never the `monaco-editor` barrel, to keep the TS/HTML/CSS/JSON language workers (~9 MB) and ~80 basic-language grammars out of the binary — see [gotchas](../../../../docs/concepts/gotchas.md). |
| `snowflakeSql.ts` | Snowflake Monarch tokenizer (`snowflakeMonarchLanguage`) and custom Monaco theme definitions (`thawDarkTheme`, `thawLightTheme`). The tokenizer's `datatypes` list is sourced from the generated artifact `src/generated/snowflakeDataTypes.ts` (source of truth: `internal/snowflake/datatypes.go`) rather than hand-maintained. Also the single source for the built-in-function catalogue: `BUILTIN_FUNCTION_CATEGORIES`, `CONTEXT_FUNCTIONS`, and the assembled `FUNCTION_CATEGORIES` consumed by the Code Snippets modal and the editor's Built-in Functions submenu. |
| `monacoMenu.ts` | `getOrCreateMenuId(key)` — one helper for the "get existing Monaco `MenuId` or create it" idiom (reaches into Monaco's unexported `MenuId._instances`), shared by the SQL and notebook context-menu registrations so a Monaco bump breaking that internal is fixed in one place. |
| `snowflakeSnippets.ts` | Snowflake Scripting, DDL, and DML snippet definitions (`getSnowflakeSnippets`, including `INSERT OVERWRITE ... DELETING WHERE` and `USING ... DELETING WHERE` templates) and `SNIPPET_CATEGORIES` for the cascading context-menu submenu. Snippets are applied through `applyPrefsToSnippet` at insertion time (keyword casing, indent style). |
| `CrossTabSearch.tsx` | Search/replace panel triggered by `⌘⇧H` / `Ctrl+Shift+H`. Searches all tabs (SQL, YAML, Python) and notebook cell sources. Navigates via `thaw:scroll-to-line` / `thaw:editor-ready` events. Supports regex with back-references, case-sensitive toggle, and match counter. Result rows label their tab with `tabDisplayTitle` (`tabTitle.ts`), so an unnamed scratch tab is named the same way the strip names it. Always available — the `crossTabSearch` feature flag was removed in issue #567. |
| `CrossTabSearch.test.ts` | Unit tests for `getNotebookCellSources` and related helpers in `CrossTabSearch.tsx`. |
| `TabBar.tsx` | Renders the tab strip above the editor. Supports drag-to-reorder, right-click context menu (close, close others, split, duplicate), bulk-close confirmation, and split-tab mode. MCP-created tabs (`tab.mcpOrigin`) display a `RobotOutlined` icon in the accent color — this check takes priority over the notebook `ExperimentOutlined` icon, so MCP-created notebooks also show the robot badge. The right-click menu is a per-tab AntD `Dropdown` (`trigger={["contextMenu"]}`, built by `buildTabMenuItems`) — same idiom as the query-history context menu in `QueryPage.tsx` — with icons, `danger: true` on Close Others/Close All, an `extra` keybinding hint on Close (`⌘W`), and "Split with" as a native submenu (`children`) instead of a hand-rolled hover panel. A far-right `CaretDownOutlined` button (after the `+` new-scratch button) opens the **Active Files** dropdown: a searchable list of every open tab (icon + dirty `•`/orphan `↺` prefix + title), styled with the same `.ctx-item` class (rounded, inset rows) so it reads as one visual language with the tab context menu; clicking an entry calls `activateTab`. Each row also has a hover-revealed close button (`.ctx-item-close`, routed through the same `thaw:request-close-tab` flow so dirty tabs still prompt) and its own right-click context menu — the same `buildTabMenuItems` used by the strip, so tabs that overflow the strip can be closed/renamed/split without scrolling (issue #767). Rename from a panel row (`startRenameFromPanel`) closes the panel and `scrollIntoView`s the tab (tracked via `tabRefs`) so the strip's inline rename input is visible; the panel's outside-click dismiss handler ignores clicks inside an `.ant-dropdown` portal so a context-menu action isn't swallowed by the panel unmounting. **Truncation tooltips (#829):** long titles that overflow reveal the full title/path on hover, measured on hover (`scrollWidth > clientWidth`) so short names that fit get no redundant tooltip. Panel rows use the `OverflowTooltip` helper (AntD `Tooltip` with `overlayStyle={{ zIndex: 10000 }}` to clear the `position:fixed` panel, same as its context menu); the strip folds the full label into each tab's existing session-ID tooltip (set via `truncatedTabId`) rather than nesting a second tooltip. The label is `tabFullLabel(t)` — the backing file's full path for file tabs (so several files from one directory are distinguishable), otherwise the title. Also toggled by `⌘⇧E` / `Ctrl+Shift+E` via the `thaw:open-active-files` window event; closes on outside click or Escape. Non-file tabs (no backing path, not a diff) can be **renamed** — double-click the title or use the context-menu "Rename" — via `queryStore.renameTab`; file tabs keep the filename-derived title. **Preview tabs (#849):** a `tab.preview` tab renders its title in *italic* and is promoted to permanent on double-click (the tab div's `onDoubleClick` calls `queryStore.promoteTab`; the title span lets file-tab double-clicks bubble to it, only consuming the event to rename non-file tabs) — matching the file browser's single-click-preview / double-click-pin flow. The `preview` flag is part of `tabStripSignature` so promotion (which flips it once) repaints the strip. The Active Files panel rows italicize preview tabs too. A preview closes as soon as the user navigates away from it (`dropStalePreview` in `queryStore`, #889), so the strip never accumulates italic peek tabs; one that holds work (dirty, running, orphaned, or the split target) turns permanent instead. New scratch tabs are numbered `SQL n` (`nextScratchTitle` in `queryStore`). Reads/writes `queryStore`. **Strip polish (#881)** — no behavior changes, all six pieces aimed at "five open queries should look like five different things": (1) **derived titles** — a scratch tab still on its auto-generated title renders `tabDisplayTitle` (see `tabTitle.ts`) instead, e.g. `SELECT · ORDERS`; `Tab.title` is untouched, so rename/save/numbering are unaffected. The panel rows, the "Split with" submenu, the Active Files *filter*, and the truncation tooltip all use the same derived title, so nothing matches a name the user can't see. (2) **No icon on plain scratch tabs** — `tabIcon` returns null for them, so the file/diff/notebook/MCP glyphs become a signal instead of decoration; panel rows keep a fixed-width `.qtab-panel-icon` slot so titles stay aligned. (3) **Dirty `•` / orphan `↺` moved into the reserved 16 px close slot** (`tabMark`, VS Code convention) — going dirty no longer shifts the title sideways, and the marker swaps to ✕ on hover *in CSS*. Panel rows keep the marker as a leading prefix (`tabPrefix`), where a full-width list has no shift to avoid. (4) **Inset hairline separators** instead of a full-height `borderRight` per tab, dropped around the active/hovered tab. (5) **Overflow is visible** — the strip tracks its clipped edges (scroll + `ResizeObserver` + tab-set changes) and renders an edge fade for whichever side still has tabs, plus a tab-count badge on the Active Files caret while clipped. **Auto-reveal (#889):** an effect keyed on `[activeTabId, activePath]` calls `scrollIntoView({ inline: "nearest", block: "nearest" })` on the active tab's node (from `tabRefs`), so every activation path that only touches store state — opening a file from the file explorer (preview *or* pinned, new tab or re-activated), picking a tab from the Active Files panel, `+` while the strip is overflowed, ⌘W activating an off-screen neighbour, the preview-tab recycle in `openFile` (same tab id, new path — which is why `path` is a dependency) — ends with the tab visible instead of hidden behind an edge fade. `inline: "nearest"` makes it a no-op for an already-visible tab, so clicking a visible tab never shifts the strip; keying on `tabsSig` instead of the active id/path would yank the scroll position whenever a *background* tab's metadata changed. (6) **Real tab semantics** — `role="tablist"` (holding only tabs; the `+` button is a sibling) with `role="tab"`/`aria-selected`, roving `tabIndex`, and ←/→/Home/End navigation with automatic activation; `+` and the caret are real `<button>`s. **Perf (#762, #881):** the strip must not re-render on every keystroke (a `setSql` rebuilds `tabs`), so `TabBar` subscribes to a `tabsSig` signature — `s.tabs.map(tabStripSignature).join(…)` — of only the fields it renders (id/title/**derived title**/path/kind/diff/mcpOrigin/orphaned/dirty/preview) and snapshots the live array via `useMemo(() => useQueryStore.getState().tabs, [tabsSig])` — display-correct because every rendered field is in the signature. The exported `tabStripSignature(tab)` helper is the single source of that field list (NUL-separated so space-bearing titles/paths can't alias) and is unit-tested in `TabBar.test.ts` so adding a rendered field without adding it to the signature fails the test. The derived title is the only signature field that reads `sql`; it changes a handful of times while the first statement is written and then goes quiet, and `hoveredId` state is gone entirely — hover is `:hover` in `global.css`, so pointer movement across the strip costs zero renders. |
| `tabTitle.ts` | Provisional tab titles (#881). `provisionalTitle(sql)` labels a SQL buffer from its **first statement** — `SELECT · ORDERS`, `CREATE TABLE · CUSTOMERS`, `SHOW WAREHOUSES` — returning null when there is nothing to describe (empty or comments-only). `tabDisplayTitle(tab)` is what the UI renders: the derived title only for a tab that still carries its auto-generated `SQL n` (`isDefaultTitle`), has no backing path and is SQL-kind; everything else keeps `Tab.title`. Object kinds for `CREATE`/`ALTER`/`DROP` come from the generated `OBJECT_KINDS` registry (longest-first alternation, so `DYNAMIC TABLE` beats `TABLE`) plus a short list of account/session kinds the object browser doesn't carry. **Deliberately a regex heuristic, not the real grammar in `internal/sqleditor`:** it runs inside `tabStripSignature` on the store's hot path, so IPC or a real parse per keystroke is out. Known simplifications: comment delimiters are stripped even inside string literals, and only the first 2 000 characters are scanned. |
| `tabTitle.test.ts` | Unit tests for `provisionalTitle` (one case per statement family, quoted-identifier case preservation, first-statement-only, leading comments, long-name truncation, unknown-keyword fallback, no-throw on malformed input) and `tabDisplayTitle` (derives only for unnamed scratch tabs; file-backed and non-SQL tabs untouched). |
| `EditorPreferencesModal.tsx` | Modal for editor preferences (keyword case, indent style/size, font, font size). Calls `GetEditorPrefs`/`SaveEditorPrefs` IPC. Shows a live SQL preview using `formatSQL`. Also hosts the frontend-only **"Single-click opens a preview tab"** toggle (#849) — staged in local state (so Cancel discards it) and committed to `editorTabPrefsStore.setPreviewTabsEnabled` in `handleSave` alongside the backend prefs. |
| `DetachedTabView.tsx` | Single-tab detached window view hosting SQL/code/diff editors or `NotebookTab` inside `?mode=detached&handoff=<id>`. Seeds `queryStore` via `replaceSingleTab`, reuses the existing Go `tabSession` and notebook Python kernel, wires Save/Save As (`menu:save`/`menu:save-as`), query execution, result history + detach-result, and **Re-attach** back to the source workspace window. |
| `yamlWorker.ts` | Vite worker entry point that imports `monaco-yaml/yaml.worker` for YAML language support. |

## Patterns & integration

**IPC calls (from `bindings/thaw/internal/app/<service>`):**
`objectsservice` (`GetObjectDDL`, `ListObjects`, `ListSchemas`, `GetTableColumns`, `GetTableColumnsWithTypes`, `GetSchemaForeignKeys`, `GetFunctionSuggestions`, `GetFunctionTooltip`, `GetAllFunctionNames`), `accountservice` (`GetUserDDL`, `ListUsers`, `ListShares`, `ListIntegrations`, `ListSecurityIntegrations`, `ListExternalVolumes`), `connectionservice` (`ListRoles`, `ListAvailableRoles`, `ListWarehouses`, `ListComputePools`), `containerservice` (`ListDatabaseRoles`), `aiservice` (`GetAISuggestion`), `settingsservice` (`GetEditorPrefs`), and `gitservice` (`GitGetHeadFileContent`). (Data types are not fetched over IPC — they come from the bundled artifact `src/generated/snowflakeDataTypes.ts`.)

**IPC calls (from `bindings/thaw/internal/sqleditor/service`):**
`AnalyzeSqlSyntax`, `ParseJoinTableRefs`, `ComputeJoinOnConditions`, `AnalyzeSqlSemantics`,
`GetSqlStatementRanges`, `GetIdentifierAtColumn`, `GetActiveFunctionCall`,
`ParseSignatureParams`, `ValidateDataTypes`,
`ValidateGrammar` (recursive-descent Snowflake grammar check — Warning markers),
`ValidateAntiPatterns` (semantic anti-patterns: MERGE clause actions, QUALIFY, FLATTEN/LATERAL, variant paths, Cortex names),
`ValidateTablesExist`, `ValidateBareColumnRefs`, `GetSnowflakeKeywords`,
`GetAutocompleteContextFull`, `ResolveTableRefs`, `ComputeGitLineDiff`.

**Stores used:** `queryStore` (SQL content, tab state, selected SQL), `objectStore` (schema cache),
`sessionStore` (session context), `themeStore` (dark/light), `featureFlagsStore` (flag gating).

Session is **per-tab** on the backend, so `runDiagnostics` and the Expand-`*` command
read THIS editor's own tab session via `sessionForTab(tabId)` (its `tabContexts[tabId]`,
falling back to the global/active-tab context) rather than the global `sessionStore.database/schema`.
Otherwise the split pane (`tabId=splitTabId`) would validate against the active tab's session,
mis-firing the "No database/schema selected" diagnostics (#717).

**Module-level caches:**
- `hoverDDLCache` — `Map<key, {ddl, ts}>`, 60 s TTL.
- `fetchedSchemaObjects` — `Set<string>` to suppress duplicate `ListObjects` calls.
- `fetchedDatabaseSchemas` — `Set<string>` for schema listing dedup.
- `headContentCache` — `Map<filePath, {content, hasHead}>` for git gutter diffs. `hasHead` is false when the file is outside the active repo or the repo has no commits yet; the gutter is cleared (not drawn) in that case rather than marking every line as newly added. (#530) Empty `content` with `hasHead: true` is a new file inside the repo and must split to *zero* lines, not `[""]` — see the gutter note below. (#886)
- `accountNameCache` / `inflightAccountNames` — generation-guarded caches for account-level and database-role autocomplete sources (`roles`, `available_roles`, `users`, `shares`, `warehouses`, `compute_pools`, `integrations`, `security_integrations`, `external_volumes`, `db_roles\0<DB>`), cleared by `clearMetadataCaches` on DDL execution and connection switches; failed fetches (e.g. insufficient privilege for `SHOW USERS`/`SHOW SHARES`) cache `[]` until cleared so typing never hammers Snowflake (#1103).
- FK cache lives in `sqlEditorUtils.ts` (`fkCache` Map + `fetchingFKs` Set).
- `pendingMcpMarkers` — `Map<tabId, DiagMarker[]>` for MCP marker seeding. Written by `QueryPage` when the `mcp:open-sql-tab` Wails event fires; read and cleared by `onDidChangeModelContent` in `SqlEditor`. Markers are applied immediately before the 400ms debounced diagnostics run, so the user sees inline errors as soon as the tab opens.

**Provider registration:** All completion, hover, signature-help, and code-action providers
are registered once at module level (disposable refs, including `completionProviderDisposable`). Never re-register inside the component
render or `handleMount` — doing so accumulates duplicate providers across editor remounts. Singleton providers resolve per-pane sessions via `modelTabIdMap` (`sessionForModel(model)`) so split panes keep their own tab session (#717).

**Inline completions are debounced (#762):** Monaco calls `provideInlineCompletions` on every
keystroke, and each call can fire 2–3 Wails round-trips (JOIN ON resolution via
`ParseJoinTableRefs`/`ResolveTableRefs`/`ComputeJoinOnConditions`) plus, with the
`aiInlineCompletions` flag on, a blocking `GetAISuggestion` LLM request. The provider first
awaits a ~180 ms pause and bails when the request was superseded (Monaco cancels the
outstanding token on the next edit), so a burst of typing coalesces into a single run and
in-flight requests don't pile up.

**Schema context for AI completions (#924):** `aiSchemaTables()` (in `sqlEditorUtils.ts`) turns
resolved table refs into the `ai.SchemaContext` passed as `GetAISuggestion`'s second argument —
each table's cached `ColInfo` list plus `getFKsCached` edges, deduped, nearest-the-cursor first.
It reads `colInfoCache` / the FK cache **synchronously and never fetches**: a cache miss omits
that table for this keystroke (the diagnostics pass warms both within ~400 ms), because a
Snowflake round-trip in front of the LLM one is exactly what the debounce exists to avoid. Go
renders and budgets the block (`ai.BuildPrompt` → `ai.SchemaBlock`), and drops it entirely when
the user turned **Include schema context** off.

Its refs are scoped to the **statement at the cursor** (`statementTextAtLineOrNone`), not to the
text before the cursor like the JOIN-ON shortcut's: in a multi-statement worksheet `prefixFull` drags
in every table of every earlier statement — budget spent on noise, and their column names sent to
a hosted provider — while `SELECT | FROM orders`, the case that needs columns most, resolves
nothing at all because its `FROM` sits after the cursor. The two consumers therefore resolve
separately. Resolution is wrapped in `try`/`catch` and followed by a cancellation check: a failed
resolve costs the context, never the ghost text, and a keystroke landing during those IPCs must
not still pay for an LLM request.

That scoping **fails closed**, which is why it doesn't reuse `statementTextAtLine`: that helper
returns the whole document when no statement range covers the line, which suits "Explain SQL" and
"Expand *" (they want something to run) but would hand a hosted provider every table in the
worksheet. A line in no range is ordinary — a comment after a `;`, or one written above a
statement that doesn't exist yet, which is exactly when someone waits for ghost text. Both share
the pure `statementTextInRanges()` (in `sqlEditorUtils.ts`, tested); only the fallback differs.

The whole block is skipped when `aiPrefsStore.schemaContext` is off, so the users who declined the
feature don't pay for resolution the backend would discard anyway.

**SqlEditor re-renders per keystroke (#762):** it reads `sql` for Monaco's controlled `value`,
so unlike `QueryPage`/`TabBar` it can't be kept off the typing path. It selects only primitive fields for its own tab (`sql`, `activeKind`, `activeFilePath` — not the whole `tabs` array), and its `options` object and `onChange` handler are memoized (`useMemo`/`useCallback`) — otherwise `@monaco-editor/react` re-applies `editor.updateOptions()` and disposes+re-subscribes the content-change listener on every character. Diagnostics, git-gutter, and function-name decoration passes are driven by Monaco `onDidChangeModelContent` (debounced 400/400/200 ms) and read `model.getValue()` directly, so they never depend on a React re-render.

**Smooth drag-selection & hover:** While a mouse button is held (`isEditorMouseDown` / `e.event.buttons !== 0`), `onMouseMove` skips all hover/IPC work and `onDidChangeCursorPosition` skips context-menu gate updates. On plain mouse-move (no button held), `onMouseMove` uses synchronous `identifierRangeAt` + marker hit-testing keyed by `${line}:${start}:${end}` (zero IPC while sweeping the mouse across the editor) and runs the full-document `identifierAt` (`GetIdentifierAtColumn`, #920) only after the 200 ms hover pause. `refreshOccurrences` caps line span (`OCCURRENCE_MAX_LINES`), selection length (`OCCURRENCE_MAX_LEN`), and match count (`OCCURRENCE_MAX_MATCHES` via `findMatches`'s `limitResultCount`), debounces during active drags/key-repeats, and flushes immediately on `mouseup`. `setSelectedSql` is likewise debounced while dragging, flushed on `mouseup` (deferred via `setTimeout(0)` to preserve #575), and flushed synchronously before `Cmd+Enter` (`run-query`) or editor blur.

**Object hover + cmd/ctrl modifier (`ddlHoverTooltips` flag):** `resolveStoreObject(parts,
session, useCtx)` (module-level) resolves a dotted identifier under the cursor to a store object
of **any** kind (not just TABLE/VIEW). `parts` is `IdentPart[]` — `{text, quoted}` per dotted
segment, as `GetIdentifierAtColumn` returns it.

The matching rules live in the backend — `sqleditor.ResolveStoreObject` qualifies the name from
`useCtx` then `session` and matches strictly, so it resolves only where Snowflake would: 1-part →
context db + schema, 2-part → context db + written schema, 3-part → all three written parts
(#918). Without that scoping any bare name colliding with something the sidebar happened to have
loaded — or a temp table the script creates but has never run — got an underline whose DDL fetch
then failed or showed a *different* object.

A quoted part is matched case-sensitively and a bare one folded, Snowflake's own rule, so
`"orders"` never resolves to `ORDERS` (#920) — which is why the identifier crosses the bridge as
`IdentPart[]` rather than plain strings.

This wrapper adds only the frontend's half. It pre-filters `objectStore` to objects whose name
equals the last part (case-insensitively — the backend applies the strict rule) (the whole store would otherwise cross the Wails bridge on every mouse-move
while the modifier is held), and when the backend reports a miss with a `fetchDb`/`fetchSchema`
hint it runs `ensureSchemaObjectsLoaded` for that namespace and asks once more. `session` is the
caller's own `editorSession()`, so a split pane resolves against its own tab context (#717).
`useCtx` comes from `useContextAt(pos)` — `GetUseContextAt` memoized per (model version, line) —
so a worksheet that opens with `USE SCHEMA X` links its bare names before it has ever been run,
matching the precedence diagnostics already apply. The TABLE/VIEW preference on a
within-namespace collision, the excluded callable kinds, and the untracked `SEARCH_PATH` ceiling
are documented on the Go function.

`editor.onMouseMove` uses it via the shared
`showObjectTooltip(pos, obj, withDdl)`: plain hover shows a lightweight identity tooltip
(`withDdl=false` → header-only `KIND — DB.SCHEMA.NAME`, no DDL fetch); with the platform modifier
(`metaKey`/`ctrlKey`) held, `withDdl=true` fetches `GetObjectDDL(db, schema, kind, name, "")` and
renders the full DDL — no click. Kinds `GET_DDL` can't render (`kindSupportsDdl` from
`utils/objectDdl.ts`) get no underline and fall back to the identity tooltip; a failed/empty fetch
also falls back to identity (not cached, so a re-hover retries). A fetch that fails with Snowflake's
`does not exist or not authorized` means the store entry is stale — that object is evicted via
`objectStore.removeObject(db, schema, name, kind)` (kind included, so a same-named STREAM and
TABLE in one schema are evicted independently) and the underline cleared, so the doomed
`GET_DDL` is never re-fired. Snowflake does not distinguish the two halves of that error, so a
listed object the current role has merely lost access to is evicted the same way as a dropped
one; re-expanding the schema in the sidebar re-adds whatever is still visible. `cmdModHeld` tracks the modifier
from mouse-move events and from **document-level** `keydown`/`keyup` listeners (`onModChange`) —
Monaco's `editor.onKeyDown` only fires while the hidden textarea is focused, which hover never is, so
document listeners (gated on `lastSqlMousePos`) are what make "press the modifier while stationary
over an object" work without clicking in first. That path upgrades identity → DDL via
`showDdlAtLastPos()` — which honours diagnostic-marker precedence (`markerAt`) and bails if the mouse
moved mid-fetch. While held, `evaluateCmdLink` underlines the identifier with a `.cmd-link`
decoration (link affordance); `identifierRangeAt` (in `sqlEditorUtils.ts`, quote-aware so
`DB."MY TABLE".COL` spans as one, unit-tested) computes the dotted-identifier span.

The identifier itself comes from `identifierAt(pos)`, which sends the **whole document** plus the
1-based Monaco position to `GetIdentifierAtColumn` and memoizes on `(model version, line, column)`
— the version is part of the key because an edit changes the answer. Alongside it, `expectedKindsAt(pos)`
memoizes `GetExpectedKindsAtPosition` so `resolveStoreObject` knows when the cursor sits in a
kind-specific slot (e.g. `DESC TABLE`/`VIEW`/`STREAM`/`STAGE`/`FUNCTION`/`DATABASE`/`SCHEMA`/`WAREHOUSE`/`USER`,
`GRANT ROLE … TO USER …` — issue #1103): non-store account/database/schema kinds resolve via
`resolveNonStoreHoverObject` in `kindCompletions.ts` (with `GetUserDDL` / `GetObjectDDL` for
`USER`/`DATABASE`/`SCHEMA`, and identity-only tooltips guarded by `hoverObjectSupportsDdl` for
kinds without bare `GET_DDL`), while schema-scoped kinds call `ResolveStoreObjectWithKinds` and
upgrade a basic sidebar load to full `ListObjects` once via `fetchedFullSchemaObjects` on miss.
Sending the document (not the
line) is what lets the backend see that the cursor sits in a block comment or a dollar-quoted body
opened earlier, so hovering `ORDERS` inside `-- SELECT * FROM ORDERS` gets no underline and typing a
dot inside a comment fires no `SHOW`/`DESCRIBE` (#920). A `$$ … $$` Snowflake Scripting body
(`BEGIN`/`DECLARE`) is the exception the backend recurses into — it is ordinary SQL, so hover and
dot-autocomplete work inside a procedure body just as they do outside one. All four hover
tooltips (diagnostic, column, object, function) share `positionTooltip(pos, heightPx)` for screen
placement. A resolved
table alias short-circuits to the column path only — never object resolution — so `alias.col` can't
false-match a `schema.object`. The store `kind` is passed straight through — never guessed. Column
and function hovers keep their own dedicated paths in `onMouseMove`.

**Grammar-driven keyword & kind-aware completions:** `GetAutocompleteContextFull` returns `grammarExpected`
— the recursive-descent grammar's "valid next" set at the cursor (see
[`internal/sqlgrammar`](../../../../internal/sqlgrammar/README.md) and `internal/sqleditor.GrammarExpectedAt`).
The completion provider offers `grammarExpected.keywords` first (`sortText "00_grm_"`, detail
"Expected here") and drops them from the generic keyword dump so they aren't listed twice — e.g.
`FROM` after `COPY INTO <table>`, the object types after `CREATE`/`DROP`, the alter verbs after
`ALTER TABLE <name>`. When `grammarExpected.kinds` reports specific object kinds (`role`, `user`,
`database role`, `share`, `warehouse`, `compute pool`, `integration`, `security integration`,
`external volume`, `database`, `schema`, or any schema-scoped object kind — including every `DESC`
/ `DESCRIBE` form, issue #1103), the
provider fetches only the needed cached sources (using `ListAvailableRoles` for `USE ROLE`/`USE
SECONDARY ROLES`, `ListRoles` with fallback for `GRANT`/`REVOKE`/`SHOW GRANTS`/`DEFAULT_ROLE`,
`ListDatabaseRoles(db)` on `<db>.` dot-completion inside `DATABASE ROLE` slots, `ensureDatabaseSchemasLoaded`
for schemas, and `ensureSchemaObjectsLoaded(..., forceFull)` + `objectStore`
filtered by kind — including table/view flavors for `TABLE`/`VIEW` — for both unqualified and
qualified `db.schema.` / `schema.` dot-completion) via `kindCompletions.ts` and suppresses generic
keyword/table/function clutter. Pure keyword slots inside access-management and `DESC`/`DESCRIBE`
statements (`isKindFocusedStatement` — e.g. `GRANT ROLE SYSADMIN TO |` → `ROLE`/`USER`, `desc |` →
object-kind keywords, `desc table xyz |` → `TYPE`) likewise offer only the expected grammar keywords.
It is empty for unmodelled leading keywords, so completion stays leading-keyword-gated (no behavior
change for SQL the grammar doesn't yet model).

**Snippet context menu:** Uses Monaco internal `MenuRegistry` + `CommandsRegistry` (IIFE, runs
once). Per-editor `onContextMenu` sets `_activeSnippetEditor` so commands target the right
instance. **Cascade:** the "SQL Snippets" submenu holds one nested submenu per
`SNIPPET_CATEGORIES` entry (its own `MenuId`, titled by `cat.header`), each holding the snippet
commands, plus a **Built-in Functions** submenu that nests one level deeper — category (Context +
`BUILTIN_FUNCTION_CATEGORIES` from `snowflakeSql.ts`) → `NAME()` command. Function insert text
escapes `$` (e.g. `SYSTEM$CANCEL_QUERY`) so the snippet engine doesn't read it as a variable, and
uses `$0` to drop the cursor inside the parens. Keeping every level short means the menu never
overflows off-screen; `.context-view .monaco-menu-container` in `global.css` also caps menu height
to the viewport and scrolls as a backstop.

**Expand `*` context menu:** A module-level `MenuRegistry` item (`thaw.expandWildcard`, gated on
`editorLangId == sql` **and** the per-editor `thawStarUnderCursor` context key) that replaces a
select-list wildcard with its column list. Detection is **backend/tokenizer-based**: the command calls
`Service.StarSelectAt(sql, line, col)` (`internal/sqleditor`, over `sqltok`), which returns the
wildcard's span + any `alias.` qualifier or nil — a `*` inside a quoted identifier (`"a*b"`) or a
multiplication (`a * b`) is never misread, and quoted aliases (`"my table".*`) are captured whole.
The context key is only a cheap display gate — `starMenuEligible` (in `sqlEditorUtils.ts`) sets it
when the cursor sits on a literal `*` that is **not** part of an object name. It reuses
`identifierRangeAt` (the same span logic behind the DDL-hover underline) rather than a bespoke
parser: a `*` in an object name lives inside a quoted identifier (`"Testin*table"`), which
`identifierRangeAt` returns a range *containing* the star for, whereas a bare `*` gets no range and an
`alias.*` star falls just past the `alias.` range — so both stay eligible. The gate must be set
*before* the menu renders, so it's driven off the events that fire ahead of the context-menu event
rather than `onContextMenu` (whose listener may run after Monaco already showed the menu):
`onDidChangeCursorPosition` (keyboard nav + clicks that move the cursor) and the right-mouse
`onMouseDown` (a right-click *inside a selection*, where Monaco leaves the cursor put so the click
point `e.target.position` is the only truth). The authoritative decision runs in the command against
`_ctxMenuPos` — the click point for a right-click, or `editor.getPosition()` for a keyboard-invoked
menu (`e.target.position` is null there) — via `Service.StarSelectAt`, and no-ops if the token isn't
really a wildcard. The command then scopes to the statement (`statementTextAtLine`, shared with the
Explain SQL handler), resolves its `FROM`/`JOIN` refs (`ParseJoinTableRefs` + `ResolveTableRefs`,
same as the JOIN/drag-drop paths), matches `alias.*` against them with `normId` — a case-sensitive
mirror of the backend `normID` (quoted `"Foo"`/`"foo"` stay distinct, doubled `"a""b"` unescapes),
so it compares exactly against the already-normID'd refs. For a **bare** `*` it additionally checks
`Service.FromSourceCount(stmt)` (kicked off concurrently with ref resolution) against the resolved-ref
count and refuses (no-op) on any mismatch or `-1` — `ParseJoinTables` isn't depth-aware, so it pulls
tables out of `WHERE (SELECT …)` subqueries and CTEs, drops old-style `FROM a, b` comma joins, and
mis-reads table functions / `PIVOT` clauses; `FromSourceCount` returns `-1` for all of those (and any
non-table source), so the guard prevents writing an incomplete/wrong list. It fetches columns via the shared cached
`getColumns()` wrapper (all target tables concurrently, `Promise.all`, deduped by `colCacheKey`) and
`quoteIfNec`s each column — and the qualifier too, but only for a bare `*` over multiple tables (where
the prefix is a normID'd alias/name that may need re-quoting, e.g. an unaliased `"My Table"`); for
`alias.*` the prefix is the raw source text the user wrote, already valid, so it is emitted verbatim.
It re-checks `model.getVersionId()` after every await (like `runDiagnostics`) and bails if the
document changed, so a stale range is never applied; a cold cache / failed fetch no-ops rather than
leaving a half-edit. (`getColumns` and `getColInfos` share one `cachedTableFetch<T>` helper that caches
the in-flight `Promise`, so a concurrent caller — e.g. the autocomplete cache-warm loop — resolves the
same fetch instead of getting an empty list.) `starMenuEligible` also hides the item for a `*` inside a
single-quoted string literal (`'x*y'`), which `identifierRangeAt` — double-quote-only — doesn't cover;
its `'`-parity scan skips double-quoted identifiers so an apostrophe in a column name (`"it's"`) can't
flip it.

**Object Properties context menu (#921):** A second module-level `MenuRegistry` item
(`thaw.objectProperties`, "Properties…", same `2_thaw_expand` group) opens the *same* Properties
modal the sidebar's node menu opens, for the object name under the right-click — no detour through
the tree. The command resolves the identifier at `_ctxMenuPos` exactly as the hover/cmd-link path
does (`GetIdentifierAtColumn` + `GetUseContextAt` + the module-level `resolveStoreObject`, against
`sessionForTab(_ctxMenuTabId)` so a split pane uses its own session, #717), then dispatches
`thaw:open-object-properties` with `{db, schema, kind, name}`. The **sidebar** listens for that event
and owns the kind → modal mapping (`openObjectProperties`, see `components/layout/README.md`), so the
editor never imports a modal and no store is involved. It is independent of the `ddlHoverTooltips`
feature flag. Misses are silent: `ResolveStoreObject` skips the callable kinds
(`hoverExcludedKinds` — FUNCTION/PROCEDURE/EXTERNAL FUNCTION/DATA METRIC FUNCTION need an overload
signature a bare name can't supply), and names in comments/string literals or with the wrong case on
a quoted identifier resolve to nothing (#920). The display gate is the per-editor
`thawIdentUnderCursor` context key, set alongside `thawStarUnderCursor` in the same
`updateCtxMenuGates` from `identifierRangeAt` — cheap and synchronous (the menu renders before any
IPC could answer), so the item shows on anything that *looks* like a name, keywords included.

**Clipboard:** `navigator.clipboard` is blocked in WKWebView. All copy operations use
`ClipboardSetText` from `utils/wailsRuntime`. Monaco's built-in **code-buffer** copy/paste is
patched per-editor via `patchMonacoClipboard` (gated on the public `codeEditor.hasTextFocus()`); the
find/replace/rename fields inside `.monaco-editor` are ordinary native fields handled by the global
Cmd/Ctrl+V/C/X handler in `App.tsx` (which skips the code buffer via `monaco.editor.getEditors()`).

## Gotchas

- **Never register completion/hover providers inside render or `handleMount`** — use module-level
  disposable refs; re-registration on remount accumulates duplicates and leaks.
- **`runDiagnostics` must be race-safe and exception-safe**: capture `model.getVersionId()` **and** a
  monotonic run token (`myRun = ++diagRunRef.current`) at the start; after every `await` (and in
  `finally`) bail if either advanced. versionId only detects **text** edits — the run token is what
  supersedes an in-flight run triggered *without* a text change (session switch, `thaw:refresh-diagnostics`,
  mid-run `ListSchemas`/`ListObjects`/`getColInfos` refetch callbacks). Without it, two runs sharing one
  versionId both reach `finally`'s `setModelMarkers` and the last to *finish* wins — re-applying stale
  markers (#718). The `finally` block always calls `setModelMarkers` (when current) so stale markers are
  never left stuck.
- **Backend markers use UTF-8 byte columns; Monaco wants UTF-16** — every diagnostics validator
  emits 1-based byte columns (`sqltok.Token.Col`). `toUtf16Markers` (module-level in `SqlEditor.tsx`,
  via `byteColToUtf16Col`) converts each marker's start/end column against its own line text at the
  single choke point right before `setModelMarkers` (both the debounced run and the MCP-seeded path).
  This is the root-cause fix (issue #702): converting here also fixes the "Qualify as …" quick fix,
  which reads its edit range from the stored marker. Do not re-plumb byte offsets through the Go validators.
- **`editor.onDidChangeModelContent`** must be used, not `editor.getModel()?.onDidChangeContent` —
  the latter silently skips registration if the model is null at mount time.
- **Git gutter is skipped** for files exceeding `MAX_DIFF_LINES` (3 000) to avoid O(H×C) DP
  overhead; `ComputeGitLineDiff` runs on the Go backend.
- **Git gutter is suppressed when there is no HEAD to diff against** — a file outside the active
  repo, or a repo with no commits yet. `GitGetHeadFileContent` returns `hasHead: false` for those,
  and `refreshGitGutter` clears decorations instead of diffing empty HEAD content against the file
  (which would mark every line as newly added — issue #530). Empty content with `hasHead: true`
  still means a genuinely new tracked file, so it correctly lights the whole file as added.
- **Trailing newline is normalized symmetrically before diffing.** HEAD content (raw go-git bytes)
  is always newline-terminated; Monaco's `getValue()` usually isn't. `gitDiffLines` (in
  `sqlEditorUtils.ts`) strips one trailing `"\n"` from *each* side before `split("\n")`, so a
  terminating newline ends the last line rather than adding a phantom `""`. Without this, appending
  a line diffs it against HEAD's phantom trailing `""` and it shows blue (modified) instead of
  green (added). (#530)
- **Empty content splits to zero lines, not `[""]`.** `"".split("\n")` is `[""]`, so a new file's
  empty HEAD would look like a one-line file holding one blank line. `ComputeGitLineDiff` then
  reports that phantom line as deleted at the end of the file, where the reclassification step
  folds it into the addition at the same position — the last row of a brand-new file renders blue
  (modified) instead of green. `gitDiffLines` maps empty text to `[]`, and the backend already
  handles `H == 0` correctly (everything added, nothing deleted). It applies to both sides: a
  tracked file emptied out in the editor reports all HEAD lines as deleted at line 1. A HEAD of
  exactly `"\n"` also maps to `[]`, matching Monaco's `getValue()` of `""` for a document whose
  only line is blank, so such a file stays undecorated. (#886)
- **Do not use `instanceof SubmenuAction`** from an external import for the snippet submenu —
  Monaco's `menu.js` checks its own bundled class; external imports are different module instances
  and always fail. Use `MenuRegistry` and let Monaco create `SubmenuAction` internally.
- **Monaco's standalone editor context menu does not render item icons at all**, verified
  empirically (issue #592): the internal `ICommandAction.icon` field on a `MenuRegistry`-registered
  command (tried on Explain SQL / SQL Snippets) never reaches the rendered `.action-label` — the
  standalone context-menu's action resolution doesn't go through the same `MenuItemAction`
  icon-to-class conversion the full VS Code menu bar uses. The codicon font itself loads fine (other
  Monaco chrome uses it), so don't spend more time trying to attach an `icon` — there's no hook for
  it in this render path, for `addAction` items or `MenuRegistry` items alike.
- **Keybinding hints in the Monaco context menu only auto-render when the shown action's own id has
  a keybinding the editor's keybinding service can resolve.** `editor.addAction({keybindings: [...]})`
  registers a real per-editor keybinding under that action's id, and the built-in context menu does
  look it up and right-align it — confirmed working for Format SQL's `⇧⌥F` (and for Monaco's own
  built-ins, e.g. "Change All Occurrences" shows `⌘F2`). Actions with no `keybindings` entry (Toggle
  Line Comment, Find & Replace in Tabs — the latter is deliberately unbound here to avoid a
  double-toggle with `QueryPage`'s global `⌘⇧H` handler) can't get that native hint, so their
  shortcut is appended to the label text instead (`"Toggle Line Comment    ⌘/"`).
- **Find-widget button tooltips clip under the tab bar** unless forced below. Monaco's base-layer
  hover tooltips default to rendering *above* their target and the find widget is pinned to the
  editor's top edge, so "above" lands in the tab-bar band where the editor pane's `overflow: hidden`
  clips it. `utils/monacoTooltipFix.ts`'s `registerFindWidgetTooltipFix()` — called once from
  `ensureMonacoSetup` — registers a global `monaco.editor.onDidCreateEditor` hook that patches the
  hover-service singleton (a private `_createHover` method) to flip the default to below. Because
  it's a global editor-creation hook it covers every Monaco mount (SqlEditor, notebook cells, modals,
  diff views) and is decoupled from the per-editor clipboard patch. If a version bump removes
  `_createHover`, it warns once and no-ops rather than retrying forever.
- **Cross-tab search panel**: the panel is conditionally rendered by `QueryPage` on the
  `crossTabSearchOpen` state (no feature flag — always available since #567); its state (search
  term, toggles) is lost when closed because the component unmounts.
- **Notebook navigation** in `CrossTabSearch`: switching to a notebook tab does not scroll to or
  highlight the match within the cell — `thaw:editor-ready` is only emitted by the primary
  `SqlEditor`, not by per-cell notebook editors.
- **Typing over a selection — two WKWebView workarounds you must not remove (#575):**
  1. In `onDidChangeCursorSelection`, the `setSelectedSql` store write is deferred via
     `setTimeout` (`0` ms for keyboard/click, `120` ms during mouse drag + `setTimeout(0)`
     flush on `mouseup`); running it synchronously drops the first keystroke typed over a
     keyboard/double-click selection (the Zustand re-render lands mid-keystroke).
     `refreshOccurrences` is debounced (`120` ms drag / `80` ms keyboard) and flushed
     immediately on `mouseup` so drag-selecting stays smooth while highlights still update
     live on pause and instantly on release.
  2. The `onDragMouseUp`/`onDragKeyDown` capture-phase block intercepts the **first printable
     key after a mouse drag-select** and re-issues it via `editor.trigger("keyboard", "type", …)`.
     WKWebView wedges Monaco's hidden-textarea input deduction after a drag, so without this the
     first character is silently dropped. It is **not** dead code — removing it reintroduces #575
     for drag selections.

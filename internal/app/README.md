# internal/app

> Wails-bound `App` shell and domain IPC services: composition root, lifecycle,
> and frontend IPC bindings for the Thaw application.

## Responsibility

`package app` hosts the Wails v3 application wiring (`run.go`) and the
Wails-bound services registered with the runtime:

- `App` — core desktop shell, lifecycle (`startup`/`shutdown`), shared `*snowflake.Client`
  (the "main" connection used by non-query IPC), per-tab `*tabSession` `sync.Map`
  (**except** for single-use-MFA auth — device push / one-time TOTP passcode,
  `snowflake.UsesSingleUseMFACredential` — where every tab reuses the shared client
  with `tabSession.shared = true` because a per-tab login would re-send the spent
  code and fail; see issue #804), static app metadata / third-party notices,
  first-launch license gate (`license.go`), and embedded terminal PTY (`shell.go`).
- `FilesystemService` (`filesystem.go`) — local filesystem CRUD, native file/folder
  pickers, file watcher (`fs:changed`), platform OS detection, and new-window launch.
- `GitService` (`git.go`) — local Git repository operations, git/export config,
  recent directories, and GitHub OAuth loopback flow (`git:oauth-url`).
- `SettingsService` (`config.go`, `logprefs.go`, `secrets.go`) — AI/editor/notebook/
  session/file-watch configuration, feature flags & IT-admin locks, file-logging
  preferences, and OS secret storage info.
- `AIService` (`ai.go`) — stateless AI model discovery, connection testing, and
  inline SQL completion endpoints.
- `MCPService` (`mcp.go`, `editorcontext.go`, `openform.go`) — MCP server session
  lifecycle and editor/form context sync for MCP tools.
- `UpdaterService` (`updater.go`) — on-demand and background update checks
  (`update:available`).
- `ConnectionService` (`connection.go`, `profiles.go`, `session.go`, `mfaprompt.go`) —
  Snowflake connection lifecycle (`Connect`/`CancelConnect`/`Disconnect`/`IsConnected`),
  tab-session init/close, session context/parameters/variables, Snowflake CLI profile
  CRUD, and interactive MFA passcode submission.
- `QueryService` (`query.go`, `querylog.go`) — SQL query execution/cancellation,
  EXPLAIN & operator stats, query history, and session query log.
- `SnowparkService` (`snowpark.go`, `notebook_native.go`) — Snowpark/Jupyter
  environment setup, local notebook kernel execution & DAP debugging, local Streamlit
  preview, and native Snowflake Notebook execution/deployment.
- `MigrationService` (`migration.go`) — schema migration source scanning, diff
  analysis, safety snapshots, deployment execution, cancellation, and script
  generation.
- `ERDesignerService` (`erdesigner.go`) — ER diagram metadata loading
  (`GetERDiagramData`), MCP designer state sync, and visual join pathfinding / SQL
  generation.
- `ObjectsService` (`objects.go`, `parameters.go`, `fnmeta.go`, `database.go`,
  `schema.go`, `table.go`, `dynamictable.go`, `externaltable.go`, `icebergtable.go`,
  `hybridtable.go`, `eventtable.go`, `view.go`, `materializedview.go`,
  `semanticview.go`, `sequence.go`, `stream.go`, `stage.go`, `pipe.go`, `tasks.go`,
  `alert.go`, `function.go`, `externalfunction.go`, `datametricfunction.go`,
  `procedure.go`, `dbtproject.go`, `streamlit.go`, `cortexsearchservice.go`,
  `agent.go`, `externalagent.go`, `mcpserver.go`, `model.go`, `modelmonitor.go`,
  `dataset.go`, `contact.go`, `networkrule.go`) — object-browser exploration, object
  cache, generic object parameters, function metadata catalog, and schema-scoped
  object lifecycle IPC.
- `DDLService` (`ddlexport.go`, `builders.go`, `sqlformat.go`) — single/multi-DB and
  account DDL export (`ddl:progress`, `CancelExport`), cross-schema dependency
  analysis, pure SQL CREATE/ALTER/column DDL builders, and SQL string-formatting
  helpers.
- `AccountService` (`users.go`, `warehouse.go`, `integrations.go`, `backup.go`) —
  account-level administration: users, key-pair generation, roles, warehouses,
  integrations, and backup policies/sets.
- `PolicyService` (`tag.go`, `maskingpolicy.go`, `rowaccesspolicy.go`,
  `aggregationpolicy.go`, `projectionpolicy.go`, `joinpolicy.go`, `privacypolicy.go`,
  `storagelifecyclepolicy.go`, `passwordpolicy.go`, `sessionpolicy.go`,
  `authenticationpolicy.go`, `packagespolicy.go`) — governance policies and tag
  management / references.
- `ContainerService` (`computepool.go`, `service.go`, `imagerepository.go`,
  `gateway.go`, `snapshot.go`) — Snowpark Container Services (SPCS): compute pools,
  services & jobs, image repositories, gateways, and volume snapshots.

All Wails-bound service structs generate per-service TypeScript binding modules
under `frontend/bindings/thaw/internal/app/` (`app.ts`, `filesystemservice.ts`,
`gitservice.ts`, `settingsservice.ts`, `aiservice.ts`, `mcpservice.ts`,
`updaterservice.ts`, `connectionservice.ts`, `queryservice.ts`,
`snowparkservice.ts`, `migrationservice.ts`, `erdesignerservice.ts`,
`objectsservice.ts`, `ddlservice.ts`, `accountservice.ts`, `policyservice.ts`,
`containerservice.ts`).

Real business logic (SQL building, result parsing, validation) lives in
`internal/<domain>` packages. Most IPC methods are **thin delegators**:
nil-check → delegate → return.

## Key files

| File | Contents |
|------|----------|
| `app.go` | `App` struct definition, `NewApp`, `startup`/`shutdown` lifecycle, shared connection/tab-session plumbing (`getOrInitTabSession`, `evictIfNeeded`, `evictIdleSessions`, `runIdleEvictionLoop`, `applySessionConfig`), `GetAppInfo`, `GetThirdPartyNotices` (returns the embedded `THIRD_PARTY_NOTICES.md` bundle of dependency license texts for the About dialog; the content is embedded in `main.go` and threaded through `Run` → `NewApp`). Still supports `--workdir=<dir>` on launch for the main window (`workdirOverridden`), while in-process "Open Folder in New Window" windows are tracked per window in `WindowManager` (`windows.go`). |
| `windows.go` | `WindowManager` (decoupled from Wails via `nativeWindow` interface so it stays outside the Wails shell-import set and unit-testable under `-race`): manages all open in-process native windows (`MainWindowID = "main"`, `"win-<n>"` folder windows focusing any existing workspace window on the same folder, and `"win-<n>"` detached windows), per-window `workdir` / `workdirOverridden`, per-window `filesystem.Watcher` lifecycle (`startFileWatcher`/`stopFileWatcher`/`stopAllFileWatchers`), per-window `tabSessions` ownership (`SyncWindowTabs`), workspace-vs-detached focus tracking (`activeWorkspaceWindowID`), per-window `session.json` geometry persistence, and coordinated `WindowClosing` + `ShouldQuit` close guards (stopping any owned notebook kernels alongside `tabSessions` on close). Exposes `ListWindows`, `SyncWindowTabs`, and `OpenFolderInNewWindow` on `*App`. |
| `detached.go` | Detached single-surface windows (`tab`, `notebook`, `result`, `er-diagram`) and short-lived one-shot `handoffStore` (2-minute TTL, deleted on first `TakeDetachedHandoff` or window close). Exposes `DetachWindow`, `TakeDetachedHandoff`, `ReattachWindow`, `OpenSQLInWorkspaceWindow`, `SetWindowTitleForWindow`, and `UpdateDetachedTabState` on `*App`. Atomically transfers `tabOwner[tabID]` only for tab/notebook kinds (ignoring `TabID` for result/ER windows) so detached SQL tabs and notebooks reuse their existing Snowflake `tabSession` and Python Jupyter kernel without closing them, auto-reattaches detached tabs/notebooks on OS window close when a workspace window is open (falling back to an unsaved-changes confirmation when orphaned or quitting via `ShouldQuit`), blocks detach/re-attach while a query is running, cascades geometry per `"detached:<kind>"` session key (falling back to default dimensions when saved state was maximized), and routes `"window:reattach"` / `"window:open-sql"` back to the source (or fallback workspace) window. |
| `connection.go` | `ConnectionService` struct + connection/tab-session lifecycle IPC (`Connect`, `CancelConnect`, `Disconnect`, `IsConnected`, `GetConnectionInfo`, `InitTabSession`, `CloseTabSession`, `maybeHintMFACaching`). Broadcasts sanitized `connection:changed` events on connect/disconnect so all open windows stay in sync without exposing credentials. Shares the core struct with `profiles.go`, `session.go`, and `mfaprompt.go`. |
| `run.go` | `Run(assets embed.FS, thirdPartyNotices, licenseText string)` — the sole exported entry point called by `main.go`. Initialises crash reporting, creates the Wails v3 `application.App` with `Services` (`app`, `app.filesystemSvc`, `app.gitSvc`, `app.settingsSvc`, `app.aiSvc`, `app.mcpSvc`, `app.updaterSvc`, `app.connectionSvc`, `app.querySvc`, `app.snowparkSvc`, `app.migrationSvc`, `app.erDesignerSvc`, `app.objectsSvc`, `app.ddlSvc`, `app.accountSvc`, `app.policySvc`, `app.containerSvc`, and `sqleditor.NewService()`), attaches the native menu (`buildMenu`), creates the main window (`/?windowId=main`) via `createNativeWindow` with restored geometry and `WindowFocus`/`WindowRuntimeReady`/`WindowClosing` hooks, wires `ShouldQuit` to `WindowManager.handleShouldQuit`, and calls `wailsApp.Run()`. Keeps `limitAssetConcurrency(32)` as `Assets.Middleware`. |
| `runtime.go` | Thin unexported helpers isolating Wails v3 runtime calls (`emit` broadcast, `emitToWindow` single-window dispatch via `WebviewWindow.DispatchWailsEvent`, `emitToActiveWindow` focused-window dispatch, `createNativeWindow`, `activeWailsWindow`, `onEvent`, `openFileDialog`, `openMultipleFilesDialog`, `saveFileDialog`, `openDirectoryDialog`, `confirmDialog`, `setWindowTitle`, `quit`, `logErrorf`) plus decoupled option/filter structs and `wailsWindowAdapter`. Nil-`wailsApp`-safe so unit tests can construct `&App{}` directly without a Wails runtime; `TestWailsRuntimeIsolatedToShellFiles` in `runtime_test.go` guards that only the five shell files (`app.go`, `run.go`, `runtime.go`, `menu.go`, `events.go`) import `github.com/wailsapp/wails/v3/...` and no file imports `wails/v2`. |
| `events.go` | Central `init()` registry calling `application.RegisterEvent[T](name)` for all custom Wails v3 events emitted between Go and the frontend (`application.Void` for payload-free events, concrete Go structs/scalars otherwise). Enables runtime payload validation in Wails v3 and generates TypeScript `CustomEvents` module augmentation (`eventdata.d.ts`) + `frontend/bindings/events/index.ts`. Guarded by `events_test.go` (`TestRegisteredEventsValidatePayloads`, `TestAllEmittedEventsAreRegistered`). |
| `menu.go` | `buildMenu(*App)` — constructs the native macOS/Windows menu bar. All menu actions emit `menu:*` Wails events; no direct state mutation. Includes **Help → Check for Updates…** (`menu:check-for-update`). Items fronting Snowflake-only features are added via the local `addConnectionItem` helper: they start `Disabled` (the app launches disconnected) and are toggled by the `app.setMenuConnected` callback that `buildMenu` assigns — the same callback-on-`App` pattern as `setQueryLogMenuCheck`. `Connect` calls `setMenuConnected(true)` only after the client is published (a failed/canceled connect enables nothing); `Disconnect` calls `setMenuConnected(false)`. Both call sites are nil-guarded because tests build an `App` without a menu. The gated set is pinned by `TestBuildMenuStartsDisconnected` in `menu_test.go` — add a Snowflake-only item through `addConnectionItem` and update that list. `addConnectionItem` also forwards any extra args as the event payload and returns the item, which is how the six **Snowpark → Container Services ▸** items (#939) share one `menu:container-services` event and are told apart by the tab name they carry (`pools`/`services`/`jobs`/`images`/`snapshots`/`gateways`). Those six are gated on the connection **and** on the `containerServices` feature flag, via a second `buildMenu`-assigned callback, `app.setMenuFeatureFlags`; both inputs feed one `refresh()` closure, and `App.syncMenuFeatureFlags` pushes the effective flags from `startup` and from `SaveFeatureFlags`. |
| `updater.go` | `CheckForUpdate()` IPC (on-demand, always live) and the `startUpdateChecker` background goroutine (called at the end of `startup`; delayed, throttled by `updateCheckInterval`, skipped for `dev` builds). Delegates the GitHub fetch/semver compare to `internal/updater`, caches results in `config.UpdateCheckState`, and emits `update:available` when a newer release exists. |
| `license.go` | First-launch license agreement IPC: `GetLicenseText` (returns the embedded `LICENSE` threaded through `Run` → `NewApp`), `IsLicenseAccepted` (reads `config.LicenseAccepted`; frontend gate shows when false), `AcceptLicense` (persists `LicenseAccepted = true`), `DeclineLicense` (`a.quit()`). Frontend gate: `frontend/src/components/setup/LicenseAgreement.tsx`. |
| `wails_e2e_guard.go` | `//go:build production && mcp` compile-time refusal preventing Wails v3's upstream `mcp` app-control driver from ever being compiled into a production/release binary. Unrelated to Thaw's Snowflake `internal/mcp/`. |
| `wails_e2e_driver.go` / `wails_e2e_driver_disabled.go` | Non-production (`//go:build mcp && !production`) event bridge (`wails-e2e:trigger-menu` → `wails-e2e:trigger-menu-result`) letting `e2e/` trigger shared `buildMenu` `OnClick` closures through the live application menu tree. Compiled out to no-op methods in release and normal builds (`!mcp \|\| production`). |
| `doc.go` | Package doc comment and `// thaw:domain: Core IPC & App Lifecycle` annotation. |
| `parameters.go` | Generic object-level parameter viewer/editor IPC: `GetObjectParameters` (`SHOW PARAMETERS IN <TYPE> <name>`), `SetObjectParameter` (`ALTER <TYPE> <name> SET <p> = <v>`), `UnsetObjectParameter` (`ALTER … UNSET <p>` → revert to inherited). `objectType` is validated against an allowlist (DATABASE/SCHEMA/WAREHOUSE/TABLE/TASK/USER) and the parameter name against a bare-identifier pattern before interpolation; `nameParts` are quoted per part. Editing needs ownership or the relevant privilege — Snowflake's privilege error surfaces inline. Backs `ObjectParametersModal`, opened from the object properties modals (issue #813). |
| `query.go` | `ExecuteQuery`, `StartQuery`, `WaitForQueryResult`, `CancelQuery`, `RunExplain`, `GetQueryHistory`, `GetQueryOperatorStats`. These methods contain non-delegator orchestration (goroutines, Wails event emission, `sync.WaitGroup`). |
| `session.go` | `GetSessionContext`, `GetTabSessionID`, `GetQuotedIdentifiersIgnoreCase`, `UseRole`/`UseWarehouse`/`UseDatabase`/`UseSchema`, session-parameter getters/setters, `GetAccountParameters` / `SetAccountParameter` (`SHOW PARAMETERS IN ACCOUNT` + `ALTER ACCOUNT SET`; editing requires ACCOUNTADMIN), `GetClientVersionInfo` (general `SELECT SYSTEM$CLIENT_VERSION_INFO()` → supported/recommended client & driver versions, reusable by any feature). |
| `objects.go` | `ListDatabases`, `ListUserDatabases` (databases minus shared/imported ones, for DDL/governance target pickers like SWAP WITH), `ListSchemas`, `ListUserSchemas` (schemas minus the read-only `INFORMATION_SCHEMA`, for object/DDL/governance target pickers), `ListObjects`, `ListBasicObjects`, `SearchAccountObjects` (account-wide object search for the sidebar search box — one `SHOW … IN ACCOUNT` per kind, optional LIKE pushdown), `ClearObjectCache`, `ClearObjectCacheForDatabase`, `DropDatabase`, `DropSchema`, `GetObjectDDL`, `GetObjectDependencies` (DDL-parsed depends-on tree), `GetObjectUsageDependencies` (ACCOUNT_USAGE.OBJECT_DEPENDENCIES edges in either direction — the unified Dependencies & References modal), and related object-management methods. |
| `warehouse.go` | Warehouse IPC: `GetWarehouseDDL`, `AlterWarehouseProperty`/`Suspend`/`Resume`/`AbortAllQueries`/`Rename`, `AlterWarehouse` (free-form `ALTER WAREHOUSE <name> <clause>` — backs the object-level Tags section of the warehouse Properties modal; account-level, so the name is a bare double-quoted identifier), `GetWarehouseParameters`, `GetWarehouseMeteringHistory`. Delegates to `internal/warehouse`. |
| `table.go` | Table settings queries and column DDL builders; delegates to `internal/table` and `internal/column`. Also `AlterTable` (free-form `ALTER TABLE <fqn> <clause>`) — backs the object-level Tags section of the base-table Properties modal, alongside the field-specific `AlterTableProperty` writes. |
| `backup.go` | Backup set/policy CRUD; delegates to `internal/backup`. |
| `builders.go` | Miscellaneous SQL-builder IPC methods (key-pair generation via `internal/keypair`, query-history builder via `internal/queryhistory`, etc.). Also the CREATE-only object builders that have no dedicated `<domain>.go` ALTER companion, e.g. `BuildCreateNotebookSql` → `internal/notebook` (the schema-menu Create Notebook form). |
| `sqlformat.go` | General connection-free SQL string-formatting delegators over `internal/snowflake`: `ParseSqlList` (parse a DESCRIBE list cell into value tokens), `NormalizeSqlScalar` (strip wrapping brackets/quotes from a DESCRIBE scalar), `QuoteSqlText` (single-quote a free-text literal), `ReconcileAllExclusiveList` (collapse a mixed `('ALL', X)` selection to the kind chosen last). Used by the policy property modals so the frontend keeps no SQL-quoting/parsing logic. |
| `stage.go` | Stage listing, file management, and `ExecuteStageFile`; delegates to `internal/snowflake`. |
| `dbtproject.go` | DBT PROJECT create/alter/execute builders; delegates to `internal/dbtproject`. |
| `pipe.go` | Pipe SQL builders and COPY_HISTORY; delegates to `internal/pipe`. |
| `dynamictable.go` | `AlterDynamicTable` (free-form `ALTER DYNAMIC TABLE … <clause>` for SUSPEND/RESUME/REFRESH/SET/UNSET); `GetDynamicTableRefreshHistory` (delegates to `dynamictable.GetDynamicTableRefreshHistory`); CREATE builder in `builders.go` delegates to `internal/dynamictable`. |
| `externaltable.go` | `AlterExternalTable` (free-form `ALTER EXTERNAL TABLE … <clause>` for REFRESH / SET AUTO_REFRESH; the grammar has no SET/UNSET COMMENT or RENAME — comments go through `COMMENT ON TABLE`); CREATE builder in `builders.go` delegates to `internal/externaltable`. |
| `icebergtable.go` | `AlterIcebergTable` (free-form `ALTER ICEBERG TABLE … <clause>` for REFRESH / SET/UNSET COMMENT / RENAME TO); CREATE builder in `builders.go` delegates to `internal/icebergtable`. |
| `hybridtable.go` | `AlterHybridTable` (free-form `ALTER TABLE … <clause>` for SET/UNSET COMMENT / RENAME TO — hybrid tables have no dedicated ALTER/DROP HYBRID TABLE statement), `ListHybridTableIndexes` (`SHOW INDEXES IN TABLE`), `CreateHybridTableIndex` / `DropHybridTableIndex` (`CREATE INDEX` / `DROP INDEX`), and `HybridIndexColumnOptions` (pure helper partitioning columns into index key- vs INCLUDE-eligible per Snowflake's datatype rules); CREATE builder in `builders.go` delegates to `internal/hybridtable`. |
| `eventtable.go` | `AlterEventTable` (free-form `ALTER TABLE … <clause>` for SET/UNSET COMMENT / CHANGE_TRACKING / DATA_RETENTION_TIME_IN_DAYS / MAX_DATA_EXTENSION_TIME_IN_DAYS, ADD/DROP SEARCH OPTIMIZATION, RENAME TO — event tables share the standard TABLE grammar and have no dedicated ALTER/DROP EVENT TABLE statement) and `GetEventTableParameters` (`SHOW PARAMETERS IN TABLE` — supplies the configurable parameter values that `SHOW EVENT TABLES` omits); CREATE builder in `builders.go` delegates to `internal/eventtable`. |
| `externalfunction.go` | `AlterExternalFunction` (free-form `ALTER FUNCTION <fqn>(<args>) <clause>` for SET/UNSET COMMENT / SET SECURE / SET API_INTEGRATION / etc. — external functions share the regular FUNCTION grammar and have no dedicated ALTER/DROP EXTERNAL FUNCTION statement) and `DescribeExternalFunction` (`DESCRIBE FUNCTION <fqn>(<args>)` — supplies the API integration, URL, headers, translators, and compression that `SHOW EXTERNAL FUNCTIONS` omits); CREATE builder in `builders.go` delegates to `internal/externalfunction`. Both require the argument signature to resolve the overload. Also `ListUserFunctions` (`SHOW USER FUNCTIONS IN DATABASE <db>`, filtered to scalar UDFs — table and external functions are excluded) which populates the request/response translator pickers, and `GetExternalFunctionOptions` (connection-free; returns the static compression / null-handling / volatility / context-header choice lists from `internal/externalfunction`) which populates the builder's dropdowns. |
| `datametricfunction.go` | `AlterDataMetricFunction` (free-form `ALTER FUNCTION <fqn>(<args>) <clause>` for SET/UNSET COMMENT / SET/UNSET SECURE / RENAME TO / SET/UNSET TAG — data metric functions share the regular FUNCTION grammar and have no dedicated ALTER/DROP DATA METRIC FUNCTION statement) and `DescribeDataMetricFunction` (`DESCRIBE FUNCTION <fqn>(<args>)` — supplies the body expression that `SHOW DATA METRIC FUNCTIONS` omits). Both require the TABLE argument signature (e.g. `TABLE(NUMBER)`) to resolve the overload. Also `GetDataMetricFunctionReferences` (the tables/views a DMF is scheduled against, from `SNOWFLAKE.ACCOUNT_USAGE.DATA_METRIC_FUNCTION_REFERENCES` — governance priv + latency, loaded on demand). The properties Tags editor reads current tags through the shared `GetObjectTagReferences` (see `tag.go`), so there is no per-domain tag reader here. CREATE builder in `builders.go` delegates to `internal/datametricfunction`. |
| `materializedview.go` | `AlterMaterializedView` (free-form `ALTER MATERIALIZED VIEW … <clause>` for SUSPEND/RESUME/RECLUSTER/CLUSTER BY/SET/UNSET; materialized views have no manual REFRESH); CREATE builder in `builders.go` delegates to `internal/materializedview`. |
| `view.go` | `AlterView` (free-form `ALTER VIEW … <clause>` for SET/UNSET SECURE, SET/UNSET COMMENT, RENAME TO); CREATE builder in `builders.go` delegates to `internal/view`. |
| `sequence.go` | `AlterSequence` (free-form `ALTER SEQUENCE … <clause>` for SET INCREMENT, SET/UNSET COMMENT, RENAME TO — note `START WITH` is not alterable) and `ListAccountSequences` (`SHOW SEQUENCES IN ACCOUNT`, backs the sequence-default picker in the Column Properties modal — a `<seq>.NEXTVAL` reference is the only default `ALTER … ALTER COLUMN … SET DEFAULT` accepts on an existing column); CREATE builder in `builders.go` delegates to `internal/sequence`. |
| `schema.go` | `AlterSchema` (free-form `ALTER SCHEMA <db>.<schema> <clause>` for SET/UNSET COMMENT / DATA_RETENTION_TIME_IN_DAYS / MAX_DATA_EXTENSION_TIME_IN_DAYS / DEFAULT_DDL_COLLATION, ENABLE/DISABLE MANAGED ACCESS, RENAME TO — **two-level** qualify, so it does not reuse the three-level `alterObject` helper) and `GetSchemaParameters` (`SHOW PARAMETERS IN SCHEMA`, the fallback source for the properties panel's parameters SHOW SCHEMAS omits). |
| `database.go` | `AlterDatabase` (free-form `ALTER DATABASE "<db>" <clause>` — **one-level**, so simpler than `AlterSchema`; drives every SET/UNSET plus RENAME TO, SWAP WITH, SET/UNSET TAG, and the ENABLE/DISABLE REPLICATION/FAILOVER, REFRESH, PRIMARY verbs from the `DatabasePropertiesModal`), `GetDatabaseParameters` (`SHOW PARAMETERS IN DATABASE`, the fallback source for the parameters SHOW DATABASES omits), and `ListEventTables` (account-wide `SHOW EVENT TABLES`, fully-qualified names — for the modal's `EVENT_TABLE` picker). |
| `stream.go` | `AlterStream` (free-form `ALTER STREAM … <clause>` for SET/UNSET COMMENT, RENAME TO — the source and `APPEND_ONLY`/`INSERT_ONLY` modes are fixed at create time); CREATE builder in `builders.go` delegates to `internal/stream`. |
| `function.go` | `AlterFunction` (free-form `ALTER FUNCTION <fqn>(<args>) <clause>` for SET/UNSET SECURE, SET/UNSET COMMENT, RENAME TO); CREATE builder in `builders.go` delegates to `internal/udf` (the Go package is named `udf`, not `function`, because Wails derives a TS namespace from the package name and `function` is a TS reserved word). |
| `procedure.go` | `AlterProcedure` (free-form `ALTER PROCEDURE <fqn>(<args>) <clause>` for SET/UNSET SECURE, SET/UNSET COMMENT, EXECUTE AS, RENAME TO); CREATE builder in `builders.go` delegates to `internal/procedure` (which also holds `BuildCallStatement` / `BuildFunctionSelectStatement`). |
| `alert.go` | `AlterAlert` (free-form `ALTER ALERT … <clause>` for RESUME/SUSPEND/SET/UNSET/MODIFY CONDITION/MODIFY ACTION; alerts have no RENAME) and `ExecuteAlert` (the standalone `EXECUTE ALERT <fqn>` statement, not an ALTER clause); CREATE builder in `builders.go` delegates to `internal/alert`. |
| `tag.go` | `AlterTag` (free-form `ALTER TAG … <clause>` for RENAME/SET/UNSET COMMENT/ADD/DROP/UNSET ALLOWED_VALUES/SET/UNSET PROPAGATE/UNSET ON_CONFLICT/SET/UNSET MASKING POLICY) and `GetTagReferences` (lists where the tag is applied via `SNOWFLAKE.ACCOUNT_USAGE.TAG_REFERENCES`). The centralized Tag Management view adds `ListAccountTags` (`SHOW TAGS IN ACCOUNT`), `GetAllTagReferences` (account-wide `TAG_REFERENCES`, `OBJECT_DELETED IS NULL`, scanned with `LIMIT maxTagReferenceRows+1` and trimmed to 10 000 with `QueryResult.Truncated` set when the extra row returns), and `SetObjectTag` / `UnsetObjectTag` (apply / retag / remove a tag on another object via `tag.BuildAlterObjectTagSql`, given a `tag.ObjectTagRef`). The per-object **Tag References** browser and the Tags section of every object Properties modal share `GetObjectTagReferences` (the object's own tags via the no-latency `INFORMATION_SCHEMA.TAG_REFERENCES('<fqn>','<domain>')` table function, incl. the inheritance `LEVEL`; takes an `args` parameter-type list so procedures / functions carry their overload signature). Account-level domains (`WAREHOUSE`, `ROLE`, `USER`, `INTEGRATION`, `ACCOUNT`, `COMPUTE POOL`, `NETWORK POLICY` — see `accountLevelTagDomain`) carry a bare object name and run inside a resolved host database via the shared `accountLevelFuncDatabase` helper, since they don't live in any one database's `INFORMATION_SCHEMA`. It is joined by `GetColumnTagReferences` (per-column tags via `INFORMATION_SCHEMA.TAG_REFERENCES_ALL_COLUMNS('<fqn>','<domain>')`; the frontend filters this to a single column for a column-node context menu). Both fold the browser kind onto the narrow domain set the table functions accept via `tagReferenceDomain` (specialized tables → `TABLE`, materialized view → `VIEW`, function variants → `FUNCTION`); `tagReferenceObjectName` builds the object-name literal per domain so container nodes work too — `DATABASE` is a bare `"db"`, `SCHEMA` is `"db"."schema"`, callables append their signature. `SetObjectTag` / `UnsetObjectTag` resolve a column's parent kind (table vs view) via `Client.GetObjectTableType` when it isn't supplied, so a view column emits `ALTER VIEW … ALTER COLUMN`. CREATE builder in `builders.go` delegates to `internal/tag`. |
| `maskingpolicy.go` | `AlterMaskingPolicy` (free-form `ALTER MASKING POLICY … <clause>` for RENAME/SET BODY/SET/UNSET COMMENT/SET/UNSET TAG) and `GetMaskingPolicyReferences` (lists the columns the policy is applied to via `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES`, `POLICY_KIND = 'MASKING_POLICY'`); CREATE builder in `builders.go` delegates to `internal/maskingpolicy`. |
| `rowaccesspolicy.go` | `AlterRowAccessPolicy` (free-form `ALTER ROW ACCESS POLICY … <clause>` for RENAME/SET BODY/SET/UNSET COMMENT/SET/UNSET TAG) and `GetRowAccessPolicyReferences` (lists the tables/views the policy is applied to via `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES`, `POLICY_KIND = 'ROW_ACCESS_POLICY'`); CREATE builder in `builders.go` delegates to `internal/rowaccesspolicy`. |
| `joinpolicy.go` | `AlterJoinPolicy` (free-form `ALTER JOIN POLICY … <clause>` for RENAME/SET BODY/SET/UNSET COMMENT/SET/UNSET TAG) and `GetJoinPolicyReferences` (lists the tables/views the policy is applied to via `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES`, `POLICY_KIND = 'JOIN_POLICY'`); the properties Tags editor reads via the shared `GetObjectTagReferences` (`tag.go`). CREATE builder in `builders.go` delegates to `internal/joinpolicy`. |
| `privacypolicy.go` | `AlterPrivacyPolicy` (free-form `ALTER PRIVACY POLICY … <clause>` for RENAME/SET BODY/SET/UNSET COMMENT/SET/UNSET TAG) and `GetPrivacyPolicyReferences` (lists the tables/views the policy is applied to via `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES`, `POLICY_KIND = 'PRIVACY_POLICY'`); the properties Tags editor reads via the shared `GetObjectTagReferences` (`tag.go`). CREATE builder in `builders.go` delegates to `internal/privacypolicy`. |
| `storagelifecyclepolicy.go` | `AlterStorageLifecyclePolicy` (free-form `ALTER STORAGE LIFECYCLE POLICY … <clause>` for RENAME/SET BODY/SET ARCHIVE_TIER/SET/UNSET ARCHIVE_FOR_DAYS/SET/UNSET COMMENT/SET/UNSET TAG) and `GetStorageLifecyclePolicyReferences` (lists the tables the policy is applied to via `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES`, `POLICY_KIND = 'STORAGE_LIFECYCLE_POLICY'`); the properties Tags editor reads via the shared `GetObjectTagReferences` (`tag.go`). CREATE builder in `builders.go` delegates to `internal/storagelifecyclepolicy`. |
| `passwordpolicy.go` | `AlterPasswordPolicy` (free-form `ALTER PASSWORD POLICY … <clause>` for RENAME/SET/UNSET each `PASSWORD_*` parameter/SET/UNSET COMMENT/SET/UNSET TAG), `DescribePasswordPolicy` (`DESCRIBE PASSWORD POLICY` — one `property/value/default` row per parameter, which `SHOW PASSWORD POLICIES` omits) and `GetPasswordPolicyReferences` (lists the users/account the policy is attached to via `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES`, `POLICY_KIND = 'PASSWORD_POLICY'`) and `ListAccountPasswordPolicies` (`SHOW PASSWORD POLICIES IN ACCOUNT`, backs the user-modal password-policy picker); CREATE builder in `builders.go` delegates to `internal/passwordpolicy`. |
| `sessionpolicy.go` | `AlterSessionPolicy` (free-form `ALTER SESSION POLICY … <clause>` for RENAME/SET/UNSET each `SESSION_*` timeout/`ALLOWED_SECONDARY_ROLES`/`BLOCKED_SECONDARY_ROLES`/SET/UNSET COMMENT/SET/UNSET TAG), `DescribeSessionPolicy` (`DESCRIBE SESSION POLICY` — a single row whose columns carry the timeout values and `allowed_secondary_roles`, which `SHOW SESSION POLICIES` omits), `ParseSecondaryRoles` / `FormatSecondaryRoles` / `ReconcileSecondaryRoles` (pure helpers delegating to the matching `snowflake.*` functions, so the create / properties modals parse a DESCRIBE secondary-role cell, serialize a list into the `( 'ALL' | <role>, … )` SQL grammar, and enforce the `ALL`-vs-role-list exclusivity via one shared Go implementation rather than re-deriving any of it in TypeScript) and `GetSessionPolicyReferences` (lists the users/account the policy is attached to via `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES`, `POLICY_KIND = 'SESSION_POLICY'`) and `ListAccountSessionPolicies` (`SHOW SESSION POLICIES IN ACCOUNT`, backs the user-modal session-policy picker); CREATE builder in `builders.go` delegates to `internal/sessionpolicy`. |
| `aggregationpolicy.go` | `AlterAggregationPolicy` (free-form `ALTER AGGREGATION POLICY … <clause>` for RENAME/SET BODY/SET/UNSET COMMENT/SET/UNSET TAG) and `GetAggregationPolicyReferences` (lists the tables/views the policy is attached to via `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES`, `POLICY_KIND = 'AGGREGATION_POLICY'`); the body is read back via the `DESCRIBE AGGREGATION POLICY` enrichment in `internal/objects`; CREATE builder in `builders.go` delegates to `internal/aggregationpolicy`. |
| `projectionpolicy.go` | `AlterProjectionPolicy` (free-form `ALTER PROJECTION POLICY … <clause>` for RENAME/SET BODY/SET/UNSET COMMENT/SET/UNSET TAG) and `GetProjectionPolicyReferences` (lists the columns the policy is attached to via `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES`, `POLICY_KIND = 'PROJECTION_POLICY'`); the body is read back via the `DESCRIBE PROJECTION POLICY` enrichment in `internal/objects`; CREATE builder in `builders.go` delegates to `internal/projectionpolicy`. |
| `authenticationpolicy.go` | `AlterAuthenticationPolicy` (free-form `ALTER AUTHENTICATION POLICY … <clause>` for RENAME/SET/UNSET each list parameter (`AUTHENTICATION_METHODS`/`CLIENT_TYPES`/`SECURITY_INTEGRATIONS`)/`MFA_ENROLLMENT`/SET/UNSET COMMENT), `DescribeAuthenticationPolicy` (`DESCRIBE AUTHENTICATION POLICY` — one row per property with `property`/`value` columns, which `SHOW AUTHENTICATION POLICIES` omits; projected to `[]snowflake.PropertyPair` via `snowflake.ResultPropertyValueRows` so the column indexing stays in Go, not the modal), `FormatAuthPolicyList` (pure helper delegating to `authenticationpolicy.FormatStringList`, so the create / properties modals serialize a token list into the `('A', 'B')` SQL grammar via one shared Go implementation), `AuthenticationPolicyListParams` / `AuthenticationPolicyMFAEnrollmentOptions` / `AuthenticationPolicyBagOptions` / `AuthenticationPolicyClientDrivers` (pure metadata — the list-parameter editor descriptors (keyword/label/allowed values/free-form flag), the `MFA_ENROLLMENT` options, the nested-bag enum sets (MFA methods/enforce, PAT network-policy-evaluation/require-role, workload providers), and the `CLIENT_POLICY` driver picker (the version-governed subset of the shared `snowflake.ClientDrivers` catalog), so the modal renders the editors from the Go grammar rather than hardcoding allowed values in TypeScript), `AuthenticationPolicyClientDriverVersions` (runs `SYSTEM$CLIENT_VERSION_INFO()` and returns each CLIENT_POLICY driver's minimum-supported / recommended versions so the editor suggests them; the general `GetClientVersionInfo` lives in `session.go`), the nested-property-bag converters `Build{MFA,PAT,WorkloadIdentity,Client}PolicyValue` / `Parse{MFAPolicy,PATPolicy,WorkloadIdentityPolicy,ClientPolicy}` (pure delegators so the modal serializes / pre-fills `MFA_POLICY`/`PAT_POLICY`/`WORKLOAD_IDENTITY_POLICY`/`CLIENT_POLICY` entirely in Go — the modal feeds a `Build…Value` result into `SET <BAG> = …`; `UNSET DCM PROJECT` is a plain clause) and `GetAuthenticationPolicyReferences` (lists the users/account the policy is attached to via `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES`, `POLICY_KIND = 'AUTHENTICATION_POLICY'`) and `ListAccountAuthenticationPolicies` (`SHOW AUTHENTICATION POLICIES IN ACCOUNT`, backs the user-modal authentication-policy picker); the list/scalar DESCRIBE values are parsed and the comment quoted via the general `App.{ParseSqlList,NormalizeSqlScalar,QuoteSqlText}` helpers in `sqlformat.go`; CREATE builder in `builders.go` delegates to `internal/authenticationpolicy`. |
| `packagespolicy.go` | `AlterPackagesPolicy` (free-form `ALTER PACKAGES POLICY … <clause>` for SET/UNSET each list parameter (`ALLOWLIST`/`BLOCKLIST`/`ADDITIONAL_CREATION_BLOCKLIST`)/SET/UNSET COMMENT — packages policies have **no RENAME and no TAG**), `FormatPackagesPolicyList` (pure helper delegating to `packagespolicy.FormatStringList`, so the create / properties modals serialize a token list into the `('A', 'B')` SQL grammar via one shared Go implementation) and `ParsePackagesPolicyList` (pure helper delegating through `packagespolicy.ParseList` to the general `snowflake.ParseSqlListVerbatim` — the tokenizer-driven list parser that reconstructs each element's verbatim text, rather than the general `App.ParseSqlList` whose tokenizer drops operator tokens, so a package **version specifier** like `numpy==1.26.4` survives whether or not Snowflake quotes the entries; the generic parser would split it on the `==`); the list values are read back via the `DESCRIBE PACKAGES POLICY` enrichment in `internal/objects` (`SHOW PACKAGES POLICIES` reports only metadata), the comment quoted via `App.QuoteSqlText` in `sqlformat.go`; CREATE builder in `builders.go` delegates to `internal/packagespolicy`. |
| `networkrule.go` | `AlterNetworkRule` (free-form `ALTER NETWORK RULE … <clause>` for SET/UNSET VALUE_LIST and SET/UNSET COMMENT — TYPE/MODE are immutable and there is no RENAME); CREATE builder in `builders.go` delegates to `internal/networkrule`. |
| `imagerepository.go` | `AlterImageRepository` (free-form `ALTER IMAGE REPOSITORY … <clause>` for SET/UNSET COMMENT — the only mutable property; no RENAME) and `ListImagesInRepository` (`SHOW IMAGES IN IMAGE REPOSITORY`), and for the Container Services Images tab `ListImageRepositories` (`SHOW IMAGE REPOSITORIES IN ACCOUNT`) / `DropImageRepository`; CREATE builder in `builders.go` delegates to `internal/imagerepository`. |
| `model.go` | `AlterModel` (free-form `ALTER MODEL … <clause>` covering the full grammar: SET COMMENT/DEFAULT_VERSION, UNSET COMMENT, SET/UNSET TAG, RENAME TO, per-version `VERSION … SET/UNSET ALIAS`, `MODIFY VERSION … SET COMMENT/METADATA`, `ADD VERSION … FROM MODEL/stage`, `DROP VERSION`), `ListModelVersions` (`SHOW VERSIONS IN MODEL`), and `ListModels` (`SHOW MODELS IN ACCOUNT` → quoted FQNs, backs the source-model picker); the properties Tags editor reads via the shared `GetObjectTagReferences` (`tag.go`). CREATE builder in `builders.go` delegates to `internal/model`. GET_DDL is not supported for models. |
| `modelmonitor.go` | `AlterModelMonitor` (free-form `ALTER MODEL MONITOR … <clause>` covering the full mutable surface: `SUSPEND` / `RESUME`, `SET BASELINE` / `REFRESH_INTERVAL` / `WAREHOUSE`, `ADD` / `DROP segment_column` — no RENAME / COMMENT / TAG); CREATE builder in `builders.go` delegates to `internal/modelmonitor`. GET_DDL is not supported for model monitors. |
| `dataset.go` | `AlterDataset` (free-form `ALTER DATASET … <clause>` covering the entire mutable surface — version management only: `ADD VERSION '<name>' FROM ( <query> ) [PARTITION BY …] [COMMENT …] [METADATA …]` and `DROP VERSION '<name>'`; no RENAME / COMMENT / TAG) and `ListDatasetVersions` (`SHOW VERSIONS IN DATASET`); CREATE builder in `builders.go` delegates to `internal/dataset`. GET_DDL is not supported for datasets. |
| `gateway.go` | `ListGateways` (`SHOW GATEWAYS IN ACCOUNT`) / `DropGateway` for the Container Services Gateways tab, `AlterGateway` (`ALTER GATEWAY … FROM SPECIFICATION` — updating the traffic-split spec is the **entire** mutable surface; no RENAME / COMMENT / TAG) and `DescribeGateway` (`DESCRIBE GATEWAY` → the ingress URL + `spec` that `SHOW GATEWAYS` omits); CREATE builder in `builders.go` delegates to `internal/gateway`. GET_DDL is not supported for gateways. |
| `snapshot.go` | Volume snapshots (#945): `DescribeSnapshot` (`DESCRIBE SNAPSHOT`), `AlterSnapshot` (`ALTER SNAPSHOT … <clause>` — `SET COMMENT` is the entire surface; no RENAME / UNSET), `UndropSnapshot`, and `ListSnapshots` (`SHOW SNAPSHOTS IN ACCOUNT`) / `DropSnapshot` for the Container Services Snapshots tab. CREATE builder in `builders.go` delegates to `internal/snapshot`. |
| `contact.go` | `AlterContact` (free-form `ALTER CONTACT … <clause>` for RENAME / SET method / SET COMMENT — there is no UNSET); CREATE builder + `FormatContactUsers` (the `('u1','u2')` USERS value) in `builders.go` delegate to `internal/contact`. A contact names a notification target (mutually-exclusive USERS / EMAIL_DISTRIBUTION_LIST / URL). GET_DDL **is** supported (object_type `'CONTACT'`). |
| `computepool.go` | Compute pools tab of the Container Services dialog: `ListComputePoolsDetailed` (`SHOW COMPUTE POOLS`), `DescribeComputePool`, `ListComputePoolNodes` (`SHOW NODES IN COMPUTE POOL`), `ListComputePoolInstanceFamilies` (`SHOW COMPUTE POOL INSTANCE FAMILIES`) — all raw `QueryResult`s — plus `AlterComputePool` (free-form clause: SUSPEND / RESUME / SET TAG / UNSET TAG), `AlterComputePoolProperty`, `StopAllComputePoolServices` and `DropComputePool`. Runs under `FeatureContainerServices`; builders in `internal/computepool`, CREATE passthrough in `builders.go`. |
| `service.go` | `AlterService` (free-form `ALTER SERVICE … <clause>` for SUSPEND/RESUME and SET/UNSET of MIN_INSTANCES/MAX_INSTANCES/AUTO_RESUME/QUERY_WAREHOUSE/COMMENT; no RENAME), `ListServiceEndpoints` (`SHOW ENDPOINTS IN SERVICE`), `GetServiceContainers` (`SHOW SERVICE CONTAINERS IN SERVICE`), `ListServiceInstances` / `ListServiceVolumes` / `ListServiceRoles` (`SHOW SERVICE INSTANCES|VOLUMES` / `SHOW ROLES IN SERVICE`), `ListServiceRoleGrants` (`SHOW GRANTS OF SERVICE ROLE`, parsed by `service.ParseServiceRoleGrants`), `GrantServiceRole` / `RevokeServiceRole` (via `internal/service` builders), `RedeployService` (`ALTER SERVICE … FROM SPECIFICATION`, clause from `service.BuildAlterServiceSpecClause`), `ListDatabaseRoles` (`SHOW DATABASE ROLES IN DATABASE`, grantee picker), `GetServiceLogs` (`SYSTEM$GET_SERVICE_LOGS`), and for the Container Services Jobs tab `ListJobServices` (`SHOW JOB SERVICES IN ACCOUNT`) / `DropJobService`, and for the Services tab `ListServicesInAccount` (`SHOW SERVICES EXCLUDE JOBS IN ACCOUNT` — job services are `ListJobServices`'s) / `DropService` (under `FeatureContainerServices`); CREATE and `EXECUTE [INFERENCE] JOB SERVICE` builders in `builders.go` delegate to `internal/service`. The compute-pool picker is backed by `ListComputePools` (`SHOW COMPUTE POOLS`) in `session.go`. |
| `cortexsearchservice.go` | `AlterCortexSearchService` (free-form `ALTER CORTEX SEARCH SERVICE … <clause>` covering the full grammar: SUSPEND/RESUME `[INDEXING|SERVING]`, REFRESH, SET/UNSET of TARGET_LAG/WAREHOUSE/ATTRIBUTES/PRIMARY KEY/AUTO_SUSPEND/FULL_INDEX_BUILD_INTERVAL_DAYS/REQUEST_LOGGING/COMMENT, SET/UNSET TAG, ADD/DROP SCORING PROFILE; no RENAME), and `FormatCortexSearchAttributes` (joins a column list for the SET ATTRIBUTES / SET PRIMARY KEY clauses); the properties Tags editor reads via the shared `GetObjectTagReferences` (`tag.go`). CREATE builder in `builders.go` delegates to `internal/cortexsearchservice`. GET_DDL is not supported for cortex search services. |
| `streamlit.go` | `AlterStreamlit` (free-form `ALTER STREAMLIT … <clause>` for RENAME TO and SET/UNSET of MAIN_FILE/QUERY_WAREHOUSE/TITLE/COMMENT/EXTERNAL_ACCESS_INTEGRATIONS); CREATE builder in `builders.go` delegates to `internal/streamlit`. Local-app deploy: `DeployStreamlit` (upload a local folder → temp stage → `CREATE STREAMLIT`, delegates to `streamlit.DeployStreamlit`, which reuses `stage.UploadDirToStage` + `BuildCreateStreamlitSql`) and `DetectStreamlitMainFile` (pick the entrypoint / list `*.py` candidates for the deploy modal, via `internal/streamlit`). PUT is always available, so the deploy is not feature-gated. Templates: `ListStreamlitTemplates` and `CreateStreamlitFromTemplate(templateName, destDir)` scaffold a new local app from `Snowflake-Labs/snowflake-demo-streamlit` (via `internal/streamlittemplate`); neither needs a Snowflake connection. |
| `agent.go` | `AlterAgent` (free-form `ALTER AGENT … <clause>` covering the full grammar: `SET COMMENT`, `SET PROFILE`, `MODIFY LIVE VERSION SET SPECIFICATION = $THAW$…$THAW$`; agents have no RENAME/UNSET/TAG) and `DescribeAgent` (`DESCRIBE AGENT` → the `agent_spec` column the live-spec editor reads, which `SHOW AGENTS` omits); CREATE builder in `builders.go` delegates to `internal/agent`. GET_DDL works via the `CORTEX_AGENT` object type. |
| `externalagent.go` | `AlterExternalAgent` (free-form `ALTER EXTERNAL AGENT … <clause>` covering the full grammar: `SET COMMENT`, `ADD VERSION <name>`; external agents have no RENAME/UNSET/TAG); CREATE builder in `builders.go` delegates to `internal/externalagent`. GET_DDL is not supported for external agents. |
| `mcpserver.go` | `DescribeMCPServer` (`DESCRIBE MCP SERVER` → the `server_spec` column the read-only properties viewer reads, which `SHOW MCP SERVERS` omits); CREATE builder in `builders.go` delegates to `internal/mcpserver`. Snowflake has **no `ALTER MCP SERVER`** (recreate with CREATE OR REPLACE), so there is no mutation method, and GET_DDL is not supported for MCP servers. |
| `semanticview.go` | `AlterSemanticView` (free-form `ALTER SEMANTIC VIEW` — rename / set-unset comment / set-unset tag / set-unset MAX_STALENESS / drop-suspend-resume-refresh materialization; the definition body is changed via CREATE OR REPLACE, not ALTER), `DescribeSemanticView` (`DESCRIBE SEMANTIC VIEW` → one row per logical table / relationship / dimension / fact / metric property), `ListSemanticDimensions` / `ListSemanticFacts` / `ListSemanticMetrics` (the `SHOW SEMANTIC …` commands), and `ListSemanticDimensionsForMetric` (`SHOW SEMANTIC DIMENSIONS … FOR METRIC`); the properties Tags editor reads via the shared `GetObjectTagReferences` (`tag.go`). Adding a materialization is a multi-part statement, not a single clause, so it isn't free-form: `BuildAddSemanticViewMaterializationSql` in `builders.go` delegates to `semanticview.BuildAddMaterializationSql`, and the modal runs the result via the shared `ExecDDL` rather than `AlterSemanticView`. CREATE builder in `builders.go` also delegates to `internal/semanticview`. GET_DDL **is** supported (object_type `'SEMANTIC VIEW'`). |
| `git.go` | Git repository browsing, filtering, config persistence, and **index staging** (`GitStageFile`/`GitUnstageFile`/`GitStageAll`/`GitUnstageAll`/`GitDiscardFile`); delegates to `internal/gitrepo`. **Per-window / override windows**: `GetGitConfigForWindow`/`SaveGitConfigForWindow` resolve override state via `WindowManager` — in a secondary folder window (or `--workdir` main override), `GetGitConfigForWindow` blanks the per-repo `RemoteURL`/`Branch` and returns that window's in-memory `workdir`, while `SaveGitConfigForWindow` updates only that window's in-memory folder and title without touching global `config.json`. Shared fields each have a dedicated atomic, field-scoped writer (`SaveGitAuthor`, `SaveGitExportPathTemplate`, `SaveGitExportOverloadNaming`, `AddRecentDir`/`ClearRecentDirs`) routing through `config.Update`. `GitLoginWithOAuth` emits `git:oauth-url` to the window that initiated OAuth and supports cancellation via `GitCancelOAuth`. |
| `filesystem.go` | File read/write/rename/delete/copy (`CopyFile`), per-window `StartFileWatcherForWindow`/`StopFileWatcherForWindow` (delegating to `WindowManager` so each window owns its own `filesystem.Watcher` and receives only its own `fs:changed` events; watch-setup failure is **non-fatal**), path containment across open windows (`exportRootForPaths`), reveal in Finder, `PickDirectory`, `PickPrivateKeyFile` (native open-panel filtered to `*.p8;*.pem;*.key`); delegates to `internal/filesystem`. |
| `profiles.go` | Snowflake CLI profile CRUD (save, delete, clone, rename, set default); delegates to `internal/sfconfig`. |
| `ddlexport.go` | `ExportDatabaseDDL`, `ExportAllDatabasesDDL(outputDir, databases, DDLExportOptions)`, `ExportAccountObjectsDDL`, `ListExportableDatabases`, `GetSchemaCrossDeps`, `GetDatabaseCrossDeps`. `DDLExportOptions` carries the pre-export dialog choices (object-type/schema filters, skip-existing, per-export path template, per-export overload naming — a `ddl.OverloadNaming` string, per-export `dollarQuoteBodies` toggle, warehouse — switched via `client.UseWarehouse` and restored after); zero value = historical behavior. Both naming fields fall back to their persisted `config.Git` preference when the dialog sends an empty string. Contain goroutine orchestration and `ddl:progress` event emission — not thin delegators. |
| `querylog.go` | `QueryService` query-log IPC: `GetQueryLogEntries`, `ClearQueryLog`, `IsQueryLogEnabled`, `SetQueryLogEnabled`, `PickQueryLogExportFile`, `ExportQueryLog` (writes the assembled log text with credential literals masked via `redactSQLSecrets` — the in-app log/clipboard stay readable, but the exported file is a bug-report artifact like `thaw.log`). Thin delegators to `QueryService.queryLog` (`internal/querylog`). The `client.OnQuery` hook wired in `ConnectionService.Connect` (`connection.go`) routes to `QueryService.recordInternalQuery`, feeding both the in-memory query log and — via `maybeFileLogQuery` — the persistent file log when `LogPrefs.IncludeQuerySQL` is on. Before a statement is written to disk it passes through `redactSQLSecrets` (`sqlredact.go`), which masks credential literals (`PASSWORD=`, `SECRET_STRING=`, `*_TOKEN=`, `PASSPHRASE=`, `MASTER_KEY=`, …) so secret-bearing DDL can't leak into `thaw.log`. |
| `config.go` | `GetFeatureFlags`/`SaveFeatureFlags`/`GetAdminLockedFlags`, `GetEditorPrefs`/`SaveEditorPrefs`, `GetGitConfig`/`SaveGitConfig`, `GetSessionConfig`/`SaveSessionConfig`/`GetSessionInitMode`, `GetFileWatchConfig`/`SaveFileWatchConfig`/`GetDefaultFileWatchConfig` (file-watcher controls; the modal restarts the watcher via a `thaw:filewatch-config-saved` DOM event after saving), `GetAIConfig`/`SaveAIConfig`. All `Save*` here (and `AddRecentDir`/`ClearRecentDirs`/`saveMCPCredential`/`PickSnowflakeCLIConfigPath`) go through `config.Update` (process-locked read-modify-write) so concurrent config writes can't lose each other's change. `GetAIConfig` hydrates the API key from the OS secure store; `SaveAIConfig` writes it there via `storeOrDelete` (never to `config.json`). |
| `secrets.go` | `GetSecretStorageInfo` (reports the active secret backend — Keychain / Credential Manager / Secret Service / file fallback — to drive the Settings storage indicator) and the `storeOrDelete` helper (set a secret, or delete it when cleared). Delegates to `internal/secrets`. |
| `mfaprompt.go` | `promptMFACode` (internal callback wired into `snowflake.NewClient` via `WithPasscodePrompt`) and `SubmitMFACode` (IPC). When a passcode-authenticated MFA session loses its single connection and must re-login, `promptMFACode` emits `mfa:prompt-code` and blocks on a per-request channel until the frontend returns a fresh one-time code via `SubmitMFACode` (or it times out / is canceled). See issue #804. |
| `logprefs.go` | `GetLogPrefs`/`GetLogPrefsLocked`/`UpdateLogPrefs`/`RevealLogFile` for file-logging preferences (`config.LogPrefs`). `applyLogPrefs` sets the runtime `slog` level (via `logger.SetLevel`) and caches the SQL-logging switches consulted by the `OnQuery` hook in `app.go`; `RevealLogFile` selects `logger.Path` in the OS file manager via the shared `filesystem.RevealInFinder` helper. Applied on startup and after each update, with IT-admin logging policy (`config.LoadAdminLogPrefs`) layered on top. |
| `ai.go` | `AIService`: stateless Wails-bound service (`ListAIModels`, `TestAIModel`, `GetAISuggestion`, `GetAISchemaContextEnabled`); delegates to `internal/ai`. Reads the API key from the OS secure store (`internal/secrets`), not `config.json`. `GetAISuggestion(prefix, schemaCtx)` hands the whole prompt assembly to `ai.BuildPrompt(prefix, schemaCtx, cfg.AI.OllamaNumCtx, cfg.AI.SchemaContextEnabled())` — the frontend builds `schemaCtx` from its own caches, and the last argument is what keeps the catalog off the wire when the user opted out. `numCtx` is passed as 0 for non-Ollama providers: `OllamaNumCtx` survives a provider switch, and a 32K window once set for Ollama must not become a 32K-char schema block for OpenAI. `GetAISchemaContextEnabled` exposes the same switch to the editor (config only, no secure-store read) so it can skip building the context at all. |
| `fnmeta.go` | Function-catalog SQLite cache IPC (`GetFunctionSuggestions`, `GetAllFunctionNames`, `GetFunctionTooltip`); reads `a.fnStore` (`internal/fnmeta`). |
| `shell.go` | Embedded terminal (PTY): `GetAvailableShells`, `StartShell`, `StopShell`, `WriteShell`, `ResizeShell`. Contains PTY goroutine; emits `shell:data` events. |
| `users.go` | User/role management IPC: `ListUsers`, `GetUserDDL`, `AlterUserProperty`, plus the non-property `ALTER USER` action delegators `ResetUserPassword` (returns Snowflake's status row — the single-use reset URL — so the UI can show it copyably), `RenameUser`, `AbortAllUserQueries`, `ListUserMfaMethods` (`SHOW MFA METHODS FOR USER` — the enrolled-factor list backing MFA removal; the `name` column is the removal identifier, not the factor `type`; the FOR USER clause needs ACCOUNTADMIN) / `RemoveUserMfaMethod`, `Set/UnsetUserPolicy`, `Set/UnsetUserTags`, `Add/RemoveUserDelegatedAuth` (all delegate to `internal/users`), `GetUserTagReferences` (`INFORMATION_SCHEMA.TAG_REFERENCES` object domain USER) and `GetUserPolicyReferences` (`INFORMATION_SCHEMA.POLICY_REFERENCES`, `REF_ENTITY_DOMAIN => 'USER'` — the immediate-consistency source for a user's attached authentication/password/session policies, since DESCRIBE USER omits them; both back removable chips in the modal). USER is account-level, so both run inside a resolved database via the shared `accountLevelFuncDatabase` helper (session's current database, else any accessible one — common for account admins), plus key generation `CheckAvailableKeyTools` / `GenerateKeyPair` (delegates to `internal/keypair`). RSA public keys are registered through `AlterUserProperty(name, "rsaPublicKey"\|"rsaPublicKey2", value)` — there is no separate set-public-key IPC. |
| `tasks.go` | Task graph queries and run-history IPC; delegates to `internal/tasks`. |
| `integrations.go` | Integration listing, CREATE per kind, and the Properties modal's IPC: `DescribeIntegration` (DESCRIBE rows + edit hints), `AlterIntegrationProperty` (allow-listed SET / UNSET), `AlterIntegration` (free-form clause, used for tags); also secrets listing. Delegates to `internal/snowflake` and `internal/integrations`. |
| `openform.go` | Open-form sync IPC: `UpdateOpenFormState`, `ClearOpenFormState`; pushes the open create dialog's fields into `mcp.Manager.OpenForm()` for the `get_open_form` / `fill_open_form` MCP tools. |
| `erdesigner.go` | `ERDesignerService`: ER diagram metadata (`GetERDiagramData`), MCP designer state sync (`UpdateERDesignerState`, `ClearERDesignerState`), and visual join pathfinding / SQL generation (`FindJoinPaths`, `BuildJoinState`, `BuildJoinSQL`). |
| `notebook_native.go` | `SnowparkService` native Snowflake Notebook IPC (`ExecuteNotebook`, `GetNotebookQueryWarehouse`, `SetNotebookQueryWarehouse`, `MakeNotebookLive`, `FetchNotebookContent`, `DeployNotebook`); delegates to `internal/snowflake`. |
| `migration.go` | `MigrationService`: schema-migration IPC (`ScanMigrationSource`, `AnalyzeMigration`, `CreateMigrationSnapshot`, `ExecuteMigration`, `CancelMigration`, `GenerateMigrationScript`); delegates to `MigrationService.backend` (`internal/migration`). |
| `snowpark.go` | `SnowparkService`: Snowpark/Jupyter environment check, setup, kernel lifecycle, and pip package management — including the dependency-file surface (`PickRequirementsFile`, `PickPyprojectFile`, `InstallRequirementsFile`, `InstallPyprojectFile`, `PickFreezeOutputFile`, `FreezeRequirements`) and the local Streamlit preview (`StartStreamlitPreview`, `StopStreamlitPreview`); delegates to `SnowparkService.backend` (`internal/snowpark`). |

## Key types & functions

### `App` struct (`app.go`)

Core shell holding shared runtime state and wiring the extracted domain services. Fields of note:

| Field | Purpose |
|-------|---------|
| `client *snowflake.Client` | Shared client for non-query IPC calls. |
| `connectParams *snowflake.ConnectParams` | Stored after `Connect` for tab-session creation. |
| `tabSessions sync.Map` | `tabId → *tabSession` per-tab isolated connections. |
| `evictedContexts sync.Map` | Caches role/wh/db/schema for LRU-evicted tabs so they can be restored transparently. |
| `ptmx *os.File`, `ptyCmd *exec.Cmd` | Embedded terminal state. |
| Extracted domain services | `filesystemSvc`, `gitSvc`, `settingsSvc`, `aiSvc`, `mcpSvc`, `updaterSvc`, `connectionSvc`, `querySvc`, `snowparkSvc`, `migrationSvc`, `erDesignerSvc`, `objectsSvc`, `ddlSvc`, `accountSvc`, `policySvc`, `containerSvc`. |

### `tabSession` struct (`app.go`)

Per-tab state:

| Field | Purpose |
|-------|---------|
| `client *snowflake.Client` | Isolated connection for this tab. |
| `lastUsed atomic.Int64` | UnixNano timestamp for LRU eviction. |
| `inUse atomic.Int32` | Prevents eviction during in-flight non-query RPCs. |
| `queryID`, `queryDone`, `queryResult`, `queryErr` | Two-phase query execution state set by `StartQuery`. |

### Top-level functions

| Function | File | Notes |
|----------|------|-------|
| `Run(assets embed.FS, thirdPartyNotices, licenseText string) error` | `run.go` | Called from `main.go`. Wails entry point. |
| `NewApp(thirdPartyNotices, licenseText string) *App` | `app.go` | Constructs an `App` holding the embedded notices + license text; called inside `Run`. |
| `buildMenu(app *App) *menu.Menu` | `menu.go` | Constructs the native menu; called inside `Run`. |

## Patterns & integration

### Thin-delegator pattern

The canonical IPC method shape (from `warehouse.go`):

```go
func (s *AccountService) GetWarehouseMeteringHistory(wh, startDate, endDate string) ([]warehouse.WarehouseMeteringRow, error) {
    client := s.app.currentClient()
    if client == nil {
        return nil, apperrors.ErrNotConnected
    }
    return warehouse.GetMeteringHistory(s.app.fctx(FeatureWarehouses), client, wh, startDate, endDate)
}
```

The nil-check uses `apperrors.ErrNotConnected` (from `internal/apperrors`). All
real logic — SQL building, `snowflake.QueryResult` parsing — lives in the
domain package.

**Never read `a.client` / `a.connectParams` directly.** `Connect`/`Disconnect`
write them and IPC methods run on concurrent Wails goroutines, so the fields are
guarded by `a.connMu` (a `sync.RWMutex`). Go through the snapshot accessors
`a.currentClient()` / `a.currentConnectParams()` — they take the read lock and
return the pointer, so a concurrent `Disconnect` that nils the field can't turn a
live call into a nil-deref. Snapshot once into a local `client` and use that for
the nil-check and the delegated call. (`a.ctx` is set once in `startup()` before
any IPC method can run and is never reassigned, so it needs no lock.)

### Exceptions (non-delegator methods that stay in `internal/app`)

These methods contain goroutine orchestration, Wails event emission, or are
tightly coupled to `App`-internal state and therefore cannot move to a domain
package:

- `StartQuery` / `WaitForQueryResult` / `CancelQuery` — per-tab query channels,
  goroutines, `a.emit` events.
- `RunExplain` — uses a pinned connection from the tab session.
- `ExportDatabaseDDL` / `ExportAllDatabasesDDL` — goroutine + `ddl:progress` events.
- Shell PTY methods (`StartShell`, `WriteShell`, `ResizeShell`, `StopShell`).
- `GetSessionContext` — fast-path evicted-context cache lookup.
- `GetEditorPrefs` / `GetSessionConfig` — back-fill defaults from `App`-held
  config; not pure delegation.

### IPC flow

```
Frontend bindings/thaw/internal/app/<service>.ts (app + 16 domain services)
   ↓  Wails v3 runtime (@wailsio/runtime)
Bound service method in internal/app/<domain>.go
   ↓  nil-check
domain-package func(ctx, *snowflake.Client, …)
   ↓
internal/snowflake.Client + result types in the domain package
```

`sqleditor.Service` is bound alongside `App` (see `run.go`); its methods are
imported from `bindings/thaw/internal/sqleditor/service`.

### Wails events registered in `internal/app/events.go`

All 73 production events are registered with typed payloads in `internal/app/events.go` (`application.RegisterEvent[T]`) and validated by `events_test.go`. Key groups:

| Event | Emitted in | Payload |
|-------|-----------|---------|
| `menu:*` | `menu.go` | `application.Void` (33 items), `string` (`menu:theme`, `menu:query-log-filter`, `menu:container-services`), `bool` (`menu:query-log-toggle`) |
| `query:statement-start` / `query:statement-qid` | `query.go` | `QueryStatementStartPayload` / `QueryStatementQIDPayload` |
| `querylog:*` | `app.go`, `query.go`, `querylog.go` | `querylog.Entry`, `querylog.UpdatePayload`, `querylog.StatePayload`, `application.Void` (`querylog:cleared`) |
| `ddl:progress` | `ddlexport.go` | `DDLProgressPayload{Done, Total, Result}` |
| `fs:changed` | `filesystem.go` | `filesystem.FSChangeEvent` |
| `git:oauth-url` | `git.go` | `string` |
| `terminal:data` / `terminal:exit` | `shell.go` | base64 `string` / `application.Void` |
| `migration:*` | `internal/migration` via callback | `migration.MigrationAnalyzeProgress`, `migration.MigrationExecEvent` |
| `mcp:*` | `internal/mcp` via callback | `mcp.OpenSqlTabPayload`, `OpenNotebookTabPayload`, `OpenTaskGraphPayload`, `OpenERDesignerPayload`, `ModifyERDesignerPayload`, `FillOpenFormPayload` |
| `snowpark:*`, `dap:*`, `notebook:*` | `internal/snowpark` via callback | `string`, `application.Void` (`snowpark:streamlit-stopped`), `snowpark.DAPDebugReadyPayload`, `snowpark.NotebookSessionContext` |
| `update:available` | `updater.go` (background check) | `updater.CheckResult` |
| `mfa:enable-caching-hint` | `app.go` `maybeHintMFACaching` | `application.Void` |
| `mfa:prompt-code` / `mfa:prompt-close` | `mfaprompt.go` `promptMFACode` | `MFAPromptPayload{RequestID, User, Account}` / `string` (`requestId`) |

## Gotchas

- **All files are `package app`.** Wails binds the whole method set regardless
  of which `.go` file a method lives in. New domain files just need to be placed
  in `internal/app/` with `package app`.
- **`wails3 generate bindings -ts -i -clean=true`** must be run after changing any public method
  signature or adding/removing methods, to keep `frontend/bindings/` in sync.
- **Never edit `frontend/bindings/` by hand** — it is fully overwritten by the
  generator.
- **`app.go` only**: the `App` struct definition, lifecycle (`startup`/`shutdown`),
  `Connect`/`Disconnect`, and tab-session machinery must all stay in `app.go`.
  Domain-specific IPC goes in the matching `<domain>.go` file.
- **`a.client` vs tab sessions**: the shared connection (read via
  `a.currentClient()`) is used for IPC calls that are not tab-scoped (DDL, object
  listing, etc.). Tab-scoped query execution always goes through
  `getOrInitTabSession(tabId)`. Both `a.client` and `a.connectParams` are guarded
  by `a.connMu`; read them only through `currentClient()`/`currentConnectParams()`.
- **MCP sessions** — `internal/app/mcp.go` (described in CLAUDE.md) is present
  on the `feat/mcp-server-foundation` branch but may not yet exist on `main`.
  Check `Glob` before assuming its presence.

// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: SQL Editor & Diagnostics

import { useState, useRef, useCallback, useEffect, useMemo } from "react";
import { Button } from "antd";
import Editor, { type BeforeMount, type OnMount } from "@monaco-editor/react";
// Slim editor API only (no language services) — see monacoSetup.ts for why.
import * as monacoLib from "monaco-editor/esm/vs/editor/editor.api.js";
// eslint-disable-next-line @typescript-eslint/ban-ts-comment
// @ts-ignore – internal Monaco paths; no public type declarations
import { MenuRegistry, MenuId } from "monaco-editor/esm/vs/platform/actions/common/actions.js";
// eslint-disable-next-line @typescript-eslint/ban-ts-comment
// @ts-ignore
import { CommandsRegistry } from "monaco-editor/esm/vs/platform/commands/common/commands.js";
// eslint-disable-next-line @typescript-eslint/ban-ts-comment
// @ts-ignore
import { ContextKeyExpr } from "monaco-editor/esm/vs/platform/contextkey/common/contextkey.js";
import { ensureMonacoSetup } from "./monacoSetup";
import { setEditorInstance } from "./editorRef";
import { useQueryStore } from "../../store/queryStore";
import { useObjectStore } from "../../store/objectStore";
import { useAIPrefsStore } from "../../store/aiPrefsStore";
import { useSessionStore } from "../../store/sessionStore";
import { useThemeStore } from "../../store/themeStore";
import { useFeatureFlagsStore } from "../../store/featureFlagsStore";
import { patchMonacoClipboard } from "../../utils/monacoClipboard";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { GetObjectDDL, ListObjects, ListSchemas, GetTableColumns, GetTableColumnsWithTypes, GetSchemaForeignKeys, GetFunctionSuggestions, GetFunctionTooltip, GetAllFunctionNames } from "../../../bindings/thaw/internal/app/objectsservice";
import { GetUserDDL, ListUsers, ListShares, ListIntegrations, ListSecurityIntegrations, ListExternalVolumes } from "../../../bindings/thaw/internal/app/accountservice";
import { ListRoles, ListAvailableRoles, ListWarehouses, ListComputePools } from "../../../bindings/thaw/internal/app/connectionservice";
import { ListDatabaseRoles } from "../../../bindings/thaw/internal/app/containerservice";
import { GetAISuggestion } from "../../../bindings/thaw/internal/app/aiservice";
import { GetEditorPrefs } from "../../../bindings/thaw/internal/app/settingsservice";
import { GitGetHeadFileContent } from "../../../bindings/thaw/internal/app/gitservice";
import { SNOWFLAKE_DATA_TYPES } from "../../generated/snowflakeDataTypes";
import { AnalyzeSqlSyntax, ParseJoinTableRefs, ComputeJoinOnConditions, AnalyzeSqlSemantics, GetSqlStatementRanges, GetIdentifierAtColumn, GetExpectedKindsAtPosition, GetActiveFunctionCall, ParseSignatureParams, ValidateDataTypes, ValidateGrammar, ValidateAntiPatterns, ValidateTablesExist, ValidateBareColumnRefs, GetSnowflakeKeywords, GetAutocompleteContextFull, ResolveTableRefs, ResolveStoreObjectWithKinds, GetUseContextAt, ComputeGitLineDiff, StarSelectAt, FromSourceCount } from "../../../bindings/thaw/internal/sqleditor/service";
import { getSnowflakeSnippets, SNIPPET_CATEGORIES } from "./snowflakeSnippets";
import { FUNCTION_CATEGORIES } from "./snowflakeSql";
import { getOrCreateMenuId } from "./monacoMenu";
import { UC, quoteIfNecessary, colCacheKey, normId, aiSchemaTables, statementTextInRanges, getFKs, getFKsCached, setFKCache, clearFKCache, currentCacheGeneration, bumpCacheGeneration, FKEntry, buildVariableSuggestions, identifierRangeAt, starMenuEligible, byteColToUtf16Col, gitDiffLines, OCCURRENCE_MAX_MATCHES, isOccurrenceLineSpanEligible, isOccurrenceTextEligible } from "./sqlEditorUtils";
import { extractNamedKinds, isKindFocusedStatement, isUseRoleStatement, buildKindCompletionDrafts, hoverObjectSupportsDdl, resolveNonStoreHoverObject, SCHEMA_SCOPED_COMPLETION_KINDS, type CompletionItemDraft } from "./kindCompletions";
import ExplainModal from "../results/ExplainModal";
import { DEFAULT_EDITOR_PREFS, EditorPrefs, formatSQL } from "../../utils/sqlFormatter";

// Same platform check QueryPage's global keydown handler and KeyboardShortcutsModal use —
// the label-appended shortcut hints below must match the modifier keys actually bound here.
const isMac = /Macintosh/i.test(navigator.userAgent);

// ── Types migrated from sqlDiagnostics.ts ────────────────────────────────────
export interface DiagMarker {
  startLineNumber: number;
  startColumn: number;
  endLineNumber: number;
  endColumn: number;
  message: string;
  severity: number;
  code?: string;
}

export interface ColInfo {
  name: string;
  dataType: string;
}

export interface ResolvedRef {
  alias: string;
  db: string;
  schema: string;
  name: string;
}
// Module-level map used to pass pre-computed diagnostics from MCP open_sql_tab
// to the editor without going through React state. QueryPage writes into it
// when the Wails event fires; onDidChangeModelContent reads and clears.
//
// Timing: the write (EventsOn callback) and read (onDidChangeModelContent) run
// in different React lifecycles, but Monaco fires onDidChangeModelContent when
// the new tab's model receives its initial SQL content (setValue during mount),
// so the markers are always consumed. Cleanup on tab close (requestClose in
// QueryPage) prevents leaks for tabs closed before their editor mounts.
export const pendingMcpMarkers = new Map<string, DiagMarker[]>();

// Backend validators emit UTF-8 byte columns; Monaco wants UTF-16. Convert every
// marker's start/end column against its own line text right before handing them to
// setModelMarkers — the single choke point that fixes shifted squiggles and the
// text-corrupting "Qualify as …" quick fix on lines with non-ASCII chars. Issue #702.
function toUtf16Markers(markers: DiagMarker[], model: monacoLib.editor.ITextModel): DiagMarker[] {
  const lineCount = model.getLineCount();
  const lineAt = (n: number) => (n >= 1 && n <= lineCount ? model.getLineContent(n) : "");
  return markers.map((m) => ({
    ...m,
    startColumn: byteColToUtf16Col(lineAt(m.startLineNumber), m.startColumn),
    endColumn: byteColToUtf16Col(lineAt(m.endLineNumber), m.endColumn),
  }));
}

// ─────────────────────────────────────────────────────────────────────────────

// Module-level DDL cache and hover provider handle so we only register once
// and don't accumulate duplicate providers on editor remounts.
const DDL_CACHE_TTL = 60_000; // ms — stale entries are re-fetched after this
const hoverDDLCache = new Map<string, { ddl: string; ts: number }>();
let completionProviderDisposable: { dispose(): void } | null = null;
let hoverProviderDisposable: { dispose(): void } | null = null;
let inlineCompletionsDisposable: { dispose(): void } | null = null;
let signatureHelpDisposable: { dispose(): void } | null = null;
let codeActionProviderDisposable: { dispose(): void } | null = null;

// Maps each mounted editor's Monaco model to its owning tabId so singleton
// module-level providers (completion, inline completions) resolve against that
// pane's own session context rather than closing over one mount (#717).
const modelTabIdMap = new WeakMap<monacoLib.editor.ITextModel, string | undefined>();
function sessionForModel(model: monacoLib.editor.ITextModel | null | undefined): { database: string; schema: string } {
  return sessionForTab(model ? modelTabIdMap.get(model) : undefined);
}

// Module-level editor preferences — updated whenever the user saves new prefs.
let editorPrefsRef: EditorPrefs = { ...DEFAULT_EDITOR_PREFS };

const builtinFns = new Set<string>();
const udfFns     = new Set<string>();
let fnNamesLoaded = false;

const fetchedSchemaObjects     = new Set<string>();
const fetchedFullSchemaObjects = new Set<string>();
const fetchedDatabaseSchemas   = new Set<string>();
// In-flight ListObjects fetches, keyed like fetchedSchemaObjects. Concurrent
// callers (e.g. the unthrottled cmd-link path racing the debounced hover
// pipeline) await the SAME fetch instead of one claiming the key and the other
// reading a still-empty store.
const inflightSchemaFetches = new Map<string, Promise<void>>();

// Account-level and per-database-role autocomplete caches (generation-guarded
// and cleared by clearMetadataCaches on DDL execution / connection change).
// A failed fetch (e.g. role lacks privilege for SHOW USERS / SHOW SHARES)
// caches [] until clearMetadataCaches so typing never hammers Snowflake.
const accountNameCache = new Map<string, string[]>();
const inflightAccountNames = new Map<string, Promise<string[]>>();

async function getCachedAccountNames(
  key: string,
  fetcher: () => Promise<string[]>,
): Promise<string[]> {
  const cached = accountNameCache.get(key);
  if (cached !== undefined) return cached;
  let inflight = inflightAccountNames.get(key);
  if (!inflight) {
    const gen = currentCacheGeneration();
    inflight = (async () => {
      try {
        const names = await fetcher();
        if (currentCacheGeneration() === gen) {
          accountNameCache.set(key, names);
        }
        return names;
      } catch {
        if (currentCacheGeneration() === gen) {
          accountNameCache.set(key, []);
        }
        return [];
      } finally {
        inflightAccountNames.delete(key);
      }
    })();
    inflightAccountNames.set(key, inflight);
  }
  return inflight;
}

function getCachedRoles(preferAvailable: boolean): Promise<string[]> {
  if (preferAvailable) {
    return getCachedAccountNames("available_roles", async () => {
      const storeRoles = useSessionStore.getState().roles;
      if (storeRoles.length > 0) return storeRoles;
      const avail = (await ListAvailableRoles().catch(() => null)) ?? [];
      if (avail.length > 0) return avail;
      return (await ListRoles().catch(() => null)) ?? [];
    });
  }
  return getCachedAccountNames("roles", async () => {
    const roles = (await ListRoles().catch(() => null)) ?? [];
    if (roles.length > 0) return roles;
    const storeRoles = useSessionStore.getState().roles;
    if (storeRoles.length > 0) return storeRoles;
    return (await ListAvailableRoles().catch(() => null)) ?? [];
  });
}

function getCachedUsers(): Promise<string[]> {
  return getCachedAccountNames("users", async () =>
    ((await ListUsers()) ?? []).map((u) => u.name).filter(Boolean),
  );
}

function getCachedShares(): Promise<string[]> {
  return getCachedAccountNames("shares", async () => (await ListShares()) ?? []);
}

function getCachedWarehouses(): Promise<string[]> {
  return getCachedAccountNames("warehouses", async () => {
    const storeWhs = useSessionStore.getState().warehouses;
    if (storeWhs.length > 0) return storeWhs;
    return (await ListWarehouses()) ?? [];
  });
}

function getCachedComputePools(): Promise<string[]> {
  return getCachedAccountNames("compute_pools", async () => (await ListComputePools()) ?? []);
}

function getCachedIntegrations(): Promise<string[]> {
  return getCachedAccountNames("integrations", async () =>
    ((await ListIntegrations("")) ?? []).map((i) => i.name).filter(Boolean),
  );
}

function getCachedSecurityIntegrations(): Promise<string[]> {
  return getCachedAccountNames("security_integrations", async () =>
    ((await ListSecurityIntegrations()) ?? []).map((i) => i.name).filter(Boolean),
  );
}

function getCachedExternalVolumes(): Promise<string[]> {
  return getCachedAccountNames("external_volumes", async () => (await ListExternalVolumes()) ?? []);
}

function getCachedDatabaseRoles(database: string): Promise<string[]> {
  if (!database) return Promise.resolve([]);
  return getCachedAccountNames(`db_roles\0${UC(database)}`, async () => (await ListDatabaseRoles(database)) ?? []);
}

function draftToMonacoKind(monaco: any, draft: CompletionItemDraft): any {
  switch (draft.kindKey) {
    case "role":      return monaco.languages.CompletionItemKind.Enum;
    case "user":      return monaco.languages.CompletionItemKind.User;
    case "share":     return monaco.languages.CompletionItemKind.Reference;
    case "warehouse": return monaco.languages.CompletionItemKind.Property;
    case "database":
    case "schema":    return monaco.languages.CompletionItemKind.Module;
    case "keyword":   return monaco.languages.CompletionItemKind.Keyword;
    default:          return monacoKind(monaco, draft.objectKind ?? "OTHER");
  }
}

// Ensure a database's schema list is loaded into the store, deduping repeat
// fetches until clearMetadataCaches().
async function ensureDatabaseSchemasLoaded(db: string): Promise<void> {
  const key = UC(db);
  if (!key || fetchedDatabaseSchemas.has(key)) return;
  if (useObjectStore.getState().schemas.some((s) => UC(s.db) === key)) {
    fetchedDatabaseSchemas.add(key);
    return;
  }
  fetchedDatabaseSchemas.add(key);
  try {
    const fetched = await ListSchemas(db);
    useObjectStore.getState().addSchemas(db, fetched ?? []);
  } catch {
    fetchedDatabaseSchemas.delete(key);
  }
}

// Ensure a schema's objects are loaded into the store, deduping concurrent and
// repeat fetches. A failed fetch leaves the key unclaimed so a later hover retries.
// db/schema are passed to ListObjects verbatim (the Go side quotes them exactly, so
// callers keep session identifiers case-preserved and uppercase SQL-literal ones).
// When forceFull is true (e.g. DESC STAGE/STREAM/FUNCTION or non-basic table flavors),
// a Sidebar ListBasicObjects load is not treated as complete and ListObjects runs once.
async function ensureSchemaObjectsLoaded(db: string, schema: string, forceFull = false): Promise<void> {
  const key = `${UC(db)}\0${UC(schema)}`;
  if (forceFull ? fetchedFullSchemaObjects.has(key) : fetchedSchemaObjects.has(key)) return;
  // Already loaded (e.g. by the Sidebar, which never touches fetchedSchemaObjects)?
  // Don't refetch for basic lookups just because a hovered name happens to be absent.
  if (!forceFull && useObjectStore.getState().objects.some((o) => UC(o.db) === UC(db) && UC(o.schema) === UC(schema))) {
    fetchedSchemaObjects.add(key);
    return;
  }
  let inflight = inflightSchemaFetches.get(key);
  if (!inflight) {
    inflight = (async () => {
      try {
        const fetched = await ListObjects(db, schema);
        useObjectStore.getState().addObjects(
          db, schema,
          (fetched ?? []).map((o) => ({ name: o.name, kind: (o.kind || "OTHER").toUpperCase() })),
        );
        fetchedSchemaObjects.add(key);
        fetchedFullSchemaObjects.add(key);
      } catch { /* leave unfetched → a later hover retries */ }
      finally { inflightSchemaFetches.delete(key); }
    })();
    inflightSchemaFetches.set(key, inflight);
  }
  await inflight;
}

const NON_STORE_HOVER_KINDS = new Set<string>([
  "database",
  "schema",
  "user",
  "role",
  "database role",
  "warehouse",
  "share",
  "compute pool",
  "integration",
  "security integration",
  "external volume",
]);

const CALLABLE_COMPLETION_KINDS = new Set<string>([
  "function",
  "external function",
  "data metric function",
  "procedure",
]);

// One dotted segment of an identifier as the backend reports it: the logical
// name plus whether the source double-quoted it. `quoted` is what lets the
// backend tell `"orders"` from ORDERS — Snowflake folds only the bare one (#920).
export type IdentPart = { text: string; quoted: boolean };

// Resolve a dotted identifier (as returned by GetIdentifierAtColumn) to an
// object — either an account/database/schema object when the grammar reports
// one of those kinds at this position (e.g. DESC DATABASE/SCHEMA/WAREHOUSE/USER,
// GRANT ROLE … TO USER …), or a schema object in the store via
// sqleditor.ResolveStoreObjectWithKinds.
// `session` is the caller's OWN tab session (split panes differ, #717).
// The store `kind` is passed straight through so callers never guess it (a wrong
// kind makes the gosnowflake driver log every error as noise).
async function resolveStoreObject(
  parts: IdentPart[],
  session: { database: string; schema: string },
  useCtx: { database: string; schema: string } | null,
  preferredKinds?: readonly string[],
): Promise<{ db: string; schema: string; kind: string; name: string } | null> {
  const namedKinds = extractNamedKinds(preferredKinds);
  const activeDb = useCtx?.database || session.database || "";
  const activeSchema = useCtx?.schema || session.schema || "";

  // Account/database/schema kinds (outside objectStore.objects) — resolve when
  // the grammar expects one of these kinds at the identifier's position.
  if (namedKinds.some((k) => NON_STORE_HOVER_KINDS.has(k))) {
    const needKind = (k: string) => namedKinds.includes(k);
    const dbRoleDb = parts.length === 2 ? parts[0].text : activeDb;
    const schemaDb = parts.length === 2 ? parts[0].text : activeDb;
    const [
      roles,
      users,
      shares,
      warehouses,
      computePools,
      integrations,
      securityIntegrations,
      externalVolumes,
      databaseRoles,
    ] = await Promise.all([
      needKind("role") ? getCachedRoles(false) : Promise.resolve([]),
      needKind("user") ? getCachedUsers() : Promise.resolve([]),
      needKind("share") ? getCachedShares() : Promise.resolve([]),
      needKind("warehouse") ? getCachedWarehouses() : Promise.resolve([]),
      needKind("compute pool") ? getCachedComputePools() : Promise.resolve([]),
      needKind("integration") ? getCachedIntegrations() : Promise.resolve([]),
      needKind("security integration") ? getCachedSecurityIntegrations() : Promise.resolve([]),
      needKind("external volume") ? getCachedExternalVolumes() : Promise.resolve([]),
      needKind("database role") && dbRoleDb ? getCachedDatabaseRoles(dbRoleDb) : Promise.resolve([]),
      needKind("schema") && schemaDb ? ensureDatabaseSchemasLoaded(schemaDb) : Promise.resolve(),
    ]);
    const st = useObjectStore.getState();
    const nonStore = resolveNonStoreHoverObject(parts, namedKinds, {
      roles,
      users,
      shares,
      warehouses,
      computePools,
      integrations,
      securityIntegrations,
      externalVolumes,
      databaseRoles,
      activeDb,
      activeSchema,
      databases: st.databases,
      schemas: st.schemas,
      objects: st.objects,
    });
    if (nonStore) return nonStore;
    // If every grammar-expected kind is a non-store kind (e.g. `DESC DATABASE x`),
    // don't fall through and falsely match a same-named table in the current schema.
    if (namedKinds.every((k) => NON_STORE_HOVER_KINDS.has(k))) return null;
  }

  // Only objects whose name equals the last part can ever match, so pre-filter
  // instead of serializing the whole store across the bridge on every hover —
  // this runs per mouse-move while the modifier is held. The filter stays
  // case-insensitive; the backend applies the case-sensitive rule for a quoted
  // part. It still owns every namespace rule — this narrows the payload, not
  // the result.
  const leaf = UC(parts[parts.length - 1]?.text ?? "");
  const prefArr = preferredKinds ? Array.from(preferredKinds) : [];
  const ask = () => ResolveStoreObjectWithKinds(
    parts,
    prefArr,
    useObjectStore.getState().objects
      .filter((o) => UC(o.name) === leaf)
      .map((o) => ({ db: o.db, schema: o.schema, name: o.name, kind: o.kind })) as any, // eslint-disable-line @typescript-eslint/no-explicit-any
    useCtx as any, // eslint-disable-line @typescript-eslint/no-explicit-any
    session as any, // eslint-disable-line @typescript-eslint/no-explicit-any
  );
  let r = await ask();
  if (!r.found && r.fetchDb) {
    const forceFull = namedKinds.some((k) => SCHEMA_SCOPED_COMPLETION_KINDS.has(k));
    await ensureSchemaObjectsLoaded(r.fetchDb, r.fetchSchema, forceFull);
    r = await ask();
  }
  return r.found ? { db: r.db, schema: r.schema, kind: r.kind, name: r.name } : null;
}

// ── Git gutter: HEAD content cache ────────────────────────────────────────────
// Maps absolute file path → HEAD lookup result. `hasHead` is false when the file
// is outside any repo or the repo has no commits yet — the gutter is suppressed
// in that case rather than flagging every line as newly added. (#530)
const headContentCache = new Map<string, { content: string; hasHead: boolean }>();

// Maximum lines to diff — beyond this, gutter decorators are skipped to
// avoid O(H×C) DP memory / time blowup on very large files.
const MAX_DIFF_LINES = 3000;

// computeGitLineDiff — moved to Go backend (sqleditor.ComputeGitLineDiff).

// ── Datatype completion source ──────────────────────────────────────────────────
// The type list is static, so it is imported synchronously from the generated
// artifact (SNOWFLAKE_DATA_TYPES) whose single source of truth is the Go
// registry (snowflake.AllDataTypes).  No IPC call is needed — the editor and the
// backend validator share the same list at build time.

let snowflakeKeywords: Set<string> | null = null;
let snowflakeKeywordsArray: string[] = [];
let keywordsFetchPromise: Promise<void> | null = null;
function ensureKeywordsLoaded(): Promise<void> {
  if (snowflakeKeywords !== null) return Promise.resolve();
  if (keywordsFetchPromise) return keywordsFetchPromise;
  keywordsFetchPromise = (async () => {
    try {
      const kws = await GetSnowflakeKeywords();
      snowflakeKeywordsArray = (kws as string[]) ?? [];
      snowflakeKeywords = new Set(snowflakeKeywordsArray.map(k => k.toUpperCase()));
    } catch {
      snowflakeKeywords = new Set();
      snowflakeKeywordsArray = [];
    } finally {
      keywordsFetchPromise = null;
    }
  })();
  return keywordsFetchPromise;
}

// quoteIfNecessary is imported from sqlEditorUtils.ts — local wrapper for convenience.
const quoteIfNec = (name: string) => quoteIfNecessary(name, snowflakeKeywords);

// ── Per-table fetch cache ─────────────────────────────────────────────────────
// Shared shape for getColumns/getColInfos: return the cached value, else the
// in-flight fetch (so a concurrent caller awaits the same round-trip instead of
// getting [] and silently dropping results), else start one. The fetch result is
// cached only if the cache generation hasn't rolled over mid-flight; a failure
// caches [] so we don't hammer a broken table.
async function cachedTableFetch<T>(
  cache: Map<string, T[]>,
  inflight: Map<string, Promise<T[]>>,
  db: string, schema: string, table: string,
  fetchFn: () => Promise<T[]>,
): Promise<T[]> {
  const key = colCacheKey(db, schema, table);
  if (cache.has(key)) return cache.get(key)!;
  const cur = inflight.get(key);
  if (cur) return cur;
  const gen = currentCacheGeneration();
  const p = (async () => {
    try {
      const v = await fetchFn();
      if (gen === currentCacheGeneration()) cache.set(key, v);
      return v;
    } catch {
      if (gen === currentCacheGeneration()) cache.set(key, []);
      return [];
    } finally {
      inflight.delete(key);
    }
  })();
  inflight.set(key, p);
  return p;
}

// ── Column-level completion cache ─────────────────────────────────────────────
const columnCache  = new Map<string, string[]>();
const fetchingCols = new Map<string, Promise<string[]>>();

const getColumns = (db: string, schema: string, table: string): Promise<string[]> =>
  cachedTableFetch(columnCache, fetchingCols, db, schema, table,
    async () => (await GetTableColumns(db, schema, table)) ?? []);

// FK cache for JOIN ON autocomplete — imported from sqlEditorUtils.ts

// ── ColInfo cache for type-compatible JOIN ON suggestions ─────────────────────
const colInfoCache   = new Map<string, ColInfo[]>();
const fetchingColInfos = new Map<string, Promise<ColInfo[]>>();

const getColInfos = (db: string, schema: string, table: string): Promise<ColInfo[]> =>
  cachedTableFetch(colInfoCache, fetchingColInfos, db, schema, table, async () => {
    const cols = await GetTableColumnsWithTypes(db, schema, table);
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    return (cols ?? []).map((c: any) => ({ name: c.name ?? "", dataType: c.dataType ?? "" }));
  });

// ── Schema-level FK warm-up ────────────────────────────────────────────────────
const fetchedFKSchemas = new Set<string>(); 

async function warmUpFKsForSchema(db: string, schema: string): Promise<void> {
  const key = `${db.toUpperCase()}\0${schema.toUpperCase()}`;
  if (fetchedFKSchemas.has(key)) return;
  fetchedFKSchemas.add(key);
  try {
    const rows = await GetSchemaForeignKeys(db, schema);
    if (!rows) return;
    const grouped = new Map<string, FKEntry[]>();
    for (const r of rows as any[]) {
      const k = `${UC(r.fkDatabase)}\0${UC(r.fkSchema)}\0${UC(r.fkTable)}`;
      if (!grouped.has(k)) grouped.set(k, []);
      grouped.get(k)!.push({
        pkDatabase:     r.pkDatabase     ?? "",
        pkSchema:       r.pkSchema       ?? "",
        pkTable:        r.pkTable        ?? "",
        pkColumn:       r.pkColumn       ?? "",
        fkColumn:       r.fkColumn       ?? "",
        constraintName: r.constraintName ?? "",
        keySequence:    r.keySequence    ?? 0,
      });
    }
    for (const [k, entries] of grouped) {
      setFKCache(k, entries);
    }
  } catch {
    fetchedFKSchemas.delete(key); 
  }
}

// clearMetadataCaches drops every cached Snowflake catalog lookup the editor uses
// for autocomplete and diagnostics — table columns, column types, foreign keys,
// and the "already fetched" markers for schema object lists / database schemas /
// per-schema FK warm-ups / hover DDL. Call it whenever the catalog may have
// changed underneath us: after a statement is executed (DDL can add/drop/alter
// objects and columns) or when the object store is explicitly refreshed. The next
// autocomplete/diagnostics pass then re-fetches fresh metadata on demand.
//
// Function-name, keyword, and git-HEAD caches are intentionally left alone — they
// are not part of the live catalog and are not affected by running SQL.
export function clearMetadataCaches(): void {
  // Bump the generation first so any fetch already in flight discards its
  // now-stale result instead of repopulating the just-cleared cache.
  bumpCacheGeneration();
  columnCache.clear();
  fetchingCols.clear();
  colInfoCache.clear();
  fetchingColInfos.clear();
  fetchedSchemaObjects.clear();
  fetchedFullSchemaObjects.clear();
  fetchedDatabaseSchemas.clear();
  fetchedFKSchemas.clear();
  hoverDDLCache.clear();
  accountNameCache.clear();
  inflightAccountNames.clear();
  clearFKCache();
}

function mkColSuggestions(cols: string[], range: any, monaco: any) {
  return cols.map((col) => ({
    label:      col,
    kind:       monaco.languages.CompletionItemKind.Field,
    insertText: quoteIfNec(col),
    sortText:   "02_" + col,
    detail:     "COLUMN",
    range,
  }));
}

function makeSugg(label: string, detail: string, sortText: string, range: any, monaco: any) {
  return {
    label,
    kind:       monaco.languages.CompletionItemKind.Operator,
    insertText: label,
    detail,
    sortText,
    range,
  };
}

// resolveRefs has been moved to the backend (sqleditor.ResolveTableRefs).
// Use the `ResolveTableRefs` IPC method from bindings/thaw/internal/sqleditor/service.

function monacoKind(monaco: any, kind: string): number {
  const K = monaco.languages.CompletionItemKind;
  switch (kind) {
    case "TABLE":     return K.Class;
    case "VIEW":      return K.Interface;
    case "FUNCTION":  return K.Function;
    case "PROCEDURE": return K.Function;
    case "SEQUENCE":  return K.Constant;
    default:          return K.Value;
  }
}

interface DdlHover {
  ddl: string; kind: string; db: string; schema: string; name: string;
  x: number; y: number;
}

interface SqlEditorProps {
  tabId?: string;
  activeStmtIdx?: number | null;
}

function applyPrefsToSnippet(text: string, prefs: EditorPrefs): string {
  const indentUnit = prefs.indentStyle === "tabs" ? "\t" : " ".repeat(prefs.indentSize);
  let result = text.replace(/^( {2})+/gm, (m) => indentUnit.repeat(m.length / 2));

  if (prefs.keywordCase !== "Preserve") {
    result = result.replace(/\b([A-Z][A-Z_0-9]*)\b/g, (kw) => {
      switch (prefs.keywordCase) {
        case "lower": return kw.toLowerCase();
        case "Title": return kw.charAt(0) + kw.slice(1).toLowerCase();
        default:      return kw; 
      }
    });
  }

  return result;
}

// Resolve a tab's OWN session context. Session is per-tab on the backend, so a
// split pane (tabId=splitTabId) must resolve/validate against its own tab's
// session — not the global (= active tab's) one. Falls back to the global
// context when the tab has no stored context yet. #717.
function sessionForTab(tabId: string | undefined): { database: string; schema: string } {
  const s = useSessionStore.getState();
  const ctx = tabId ? s.tabContexts[tabId] : undefined;
  return { database: ctx?.database ?? s.database, schema: ctx?.schema ?? s.schema };
}

let _activeSnippetEditor: monacoLib.editor.ICodeEditor | null = null;

/** Shared — called by any Monaco editor (SQL or notebook cell) on context menu open. */
export function setActiveSnippetEditor(editor: monacoLib.editor.ICodeEditor | null): void {
  _activeSnippetEditor = editor;
}

let _snippetMenuRegistered = false;
(() => {
  if (_snippetMenuRegistered) return;
  _snippetMenuRegistered = true;

  const snippetSubMenuId = getOrCreateMenuId("thaw.snippets.submenu");
  if (!snippetSubMenuId) return;

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (MenuRegistry as any).appendMenuItem((MenuId as any).EditorContext, {
    submenu: snippetSubMenuId,
    title: "SQL Snippets",
    group: "9_snippets",
    order: 0,
    when: ContextKeyExpr.equals("editorLangId", "sql"),
  });

  const snippetItems = getSnowflakeSnippets(monacoLib);
  const snippetMap   = new Map(snippetItems.map((s) => [String(s.label), s]));

  // Each category becomes its own nested submenu under "SQL Snippets", so the
  // top-level list stays short (one entry per category) and never overflows the
  // screen — the flat variant ran off the bottom on smaller displays.
  SNIPPET_CATEGORIES.forEach((cat, gi) => {
    const catMenuId = getOrCreateMenuId(`thaw.snippets.cat.${gi}`);
    if (!catMenuId) return;

    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    (MenuRegistry as any).appendMenuItem(snippetSubMenuId, {
      submenu: catMenuId,
      title: cat.header,
      group: "snippets",
      order: gi,
    });

    cat.labels.forEach((lbl, li) => {
      const s = snippetMap.get(lbl);
      if (!s) return;
      const cmdId = `thaw.snippet.${lbl}`;

      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      (CommandsRegistry as any).registerCommand(cmdId, () => {
        if (_activeSnippetEditor) {
          // eslint-disable-next-line @typescript-eslint/no-explicit-any
          const ctrl = (_activeSnippetEditor as any).getContribution("snippetController2");
          if (ctrl) ctrl.insert(applyPrefsToSnippet(s.insertText as string, editorPrefsRef));
          _activeSnippetEditor.focus();
        }
      });

      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      (MenuRegistry as any).appendMenuItem(catMenuId, {
        command: { id: cmdId, title: cat.titles?.[lbl] ?? lbl },
        order: li,
      });
    });
  });

  // ── Built-in Functions ──────────────────────────────────────────────────────
  // Same catalogue as the Code Snippets modal, as a nested "Built-in Functions"
  // submenu (→ category → NAME()). Inserts the callable form at the cursor.
  const fnRootId = getOrCreateMenuId("thaw.snippets.builtins");
  if (fnRootId) {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    (MenuRegistry as any).appendMenuItem(snippetSubMenuId, {
      submenu: fnRootId,
      title: "Built-in Functions",
      group: "snippets",
      order: SNIPPET_CATEGORIES.length,
    });

    FUNCTION_CATEGORIES.forEach((cat, ci) => {
      const catMenuId = getOrCreateMenuId(`thaw.snippets.builtins.${ci}`);
      if (!catMenuId) return;

      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      (MenuRegistry as any).appendMenuItem(fnRootId, {
        submenu: catMenuId,
        title: cat.name,
        group: "fns",
        order: ci,
      });

      cat.fns.forEach((fn, fi) => {
        const cmdId = `thaw.fn.${fn}`;
        // Escape `$` (e.g. SYSTEM$CANCEL_QUERY) so the snippet engine doesn't
        // treat it as a variable; `$0` drops the cursor between the parens.
        const insert = `${fn.replace(/\$/g, "\\$")}($0)`;

        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        (CommandsRegistry as any).registerCommand(cmdId, () => {
          if (_activeSnippetEditor) {
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            const ctrl = (_activeSnippetEditor as any).getContribution("snippetController2");
            if (ctrl) ctrl.insert(insert);
            _activeSnippetEditor.focus();
          }
        });

        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        (MenuRegistry as any).appendMenuItem(catMenuId, {
          command: { id: cmdId, title: `${fn}()` },
          order: fi,
        });
      });
    });
  }
})();

// ── "Explain SQL" context menu item ──────────────────────────────────────────
// Registered once at module load. The command dispatches a custom event so the
// React component can handle async statement detection and show the modal.
let _explainMenuRegistered = false;
(() => {
  if (_explainMenuRegistered) return;
  _explainMenuRegistered = true;

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (CommandsRegistry as any).registerCommand("thaw.explain.sql", () => {
    if (!_activeSnippetEditor) return;
    const editor = _activeSnippetEditor;
    const selection = editor.getSelection();
    const model = editor.getModel();
    const selectedText =
      selection && !selection.isEmpty() ? (model?.getValueInRange(selection) ?? null) : null;
    window.dispatchEvent(
      new CustomEvent("thaw:explain-sql", {
        detail: {
          selectedText,
          fullSql: model?.getValue() ?? "",
          cursorLine: editor.getPosition()?.lineNumber ?? 1,
        },
      })
    );
  });

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (MenuRegistry as any).appendMenuItem((MenuId as any).EditorContext, {
    command: { id: "thaw.explain.sql", title: "Explain SQL" },
    // "2_" sits above the 9_snippets submenu — Explain is used far more often than
    // any one snippet category, so it shouldn't be buried below the whole list.
    group: "2_thaw_explain",
    order: 0,
    when: ContextKeyExpr.equals("editorLangId", "sql"),
  });
})();

// Returns the text of the statement containing the 1-based `line`, or "" when no
// statement covers it. Fails *closed*: a comment line after a `;`, or above a
// statement not yet written, is inside no range, and for a caller that describes
// the cursor's surroundings "nothing" is the honest answer — "the whole file" is
// not. Used by the AI schema context (#924), where the difference is whether an
// unrelated statement's column names reach a hosted provider.
async function statementTextAtLineOrNone(fullSql: string, line: number): Promise<string> {
  return statementTextInRanges(fullSql, line, await GetSqlStatementRanges(fullSql));
}

// Returns the text of the statement containing the 1-based `line`, or the full
// SQL when statement ranges can't be computed or none matches. Shared by the
// "Explain SQL" and "Expand *" handlers, which want something to run.
async function statementTextAtLine(fullSql: string, line: number): Promise<string> {
  try {
    return (await statementTextAtLineOrNone(fullSql, line)) || fullSql;
  } catch {
    return fullSql;
  }
}

// ── "Expand *" context menu item ─────────────────────────────────────────────
// Replace a select-list `*` (or `alias.*`) under the cursor with the resolved
// column list. Whether the token is really a wildcard is decided by the backend
// tokenizer (Service.StarSelectAt) — a `*` inside a quoted identifier
// ("a*b table") or a multiplication (`a * b`) is never misread. The menu is
// merely gated on a cheap `starMenuEligible` check; the authoritative decision
// runs in the command against `_ctxMenuPos` (the click point, or the cursor for
// a keyboard-invoked menu — see the onContextMenu handler).

// Where the context menu was invoked: the mouse click point for a right-click
// (which, inside a selection, differs from the live cursor), or the cursor for a
// keyboard-invoked menu. Set in onContextMenu; read by the commands below.
let _ctxMenuPos: monacoLib.IPosition | null = null;

// The tab whose editor last opened the context menu; the commands resolve against
// this tab's own session (split pane vs. active tab). Set in onContextMenu. #717.
let _ctxMenuTabId: string | undefined;

let _expandWildcardRegistered = false;
(() => {
  if (_expandWildcardRegistered) return;
  _expandWildcardRegistered = true;

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (CommandsRegistry as any).registerCommand("thaw.expandWildcard", async () => {
    const editor = _activeSnippetEditor;
    if (!editor) return;
    const model = editor.getModel();
    const position = _ctxMenuPos ?? editor.getPosition();
    if (!model || !position) return;

    // Bail if the document changes under us across the awaited round-trips below
    // (StarSelectAt → statement scope → ref resolution → column fetch), so we
    // never apply the originally-captured range at a shifted offset. Same guard
    // as runDiagnostics.
    const startVersion = model.getVersionId();
    const stale = () => model.getVersionId() !== startVersion;

    const fullSql = model.getValue();
    // Authoritative, tokenizer-based detection of the wildcard + its span/alias.
    const star = await StarSelectAt(fullSql, position.lineNumber, position.column);
    if (!star || stale()) return;
    const range = {
      startLineNumber: star.startLine, startColumn: star.startCol,
      endLineNumber: star.endLine, endColumn: star.endCol,
    };

    // Scope to the statement the star sits in.
    const stmtSql = await statementTextAtLine(fullSql, star.startLine);
    if (stale()) return;

    // A bare `*` also needs the top-level FROM source count (below); it depends
    // only on stmtSql, so kick it off now to run concurrently with ref resolution.
    const sourceCountP = star.alias ? null : FromSourceCount(stmtSql);

    // Resolve the FROM/JOIN table refs (same calls the JOIN completion +
    // drag-drop paths use).
    let refs: ResolvedRef[];
    try {
      const rawRefs = await ParseJoinTableRefs(stmtSql);
      refs = (await ResolveTableRefs(
        (rawRefs || []) as any[], // eslint-disable-line @typescript-eslint/no-explicit-any
        useObjectStore.getState().objects.map((o) => ({ db: o.db, schema: o.schema, name: o.name, kind: o.kind })) as any, // eslint-disable-line @typescript-eslint/no-explicit-any
        { database: "", schema: "" } as any, // eslint-disable-line @typescript-eslint/no-explicit-any
        sessionForTab(_ctxMenuTabId) as any, // eslint-disable-line @typescript-eslint/no-explicit-any
      )) ?? [];
    } catch { return; }
    if (!refs || refs.length === 0 || stale()) return;

    // `alias.*` → just that ref, keep the alias prefix.
    // bare `*` → all refs; qualify each column only when there's more than one table.
    let targets: ResolvedRef[];
    let qualify: boolean;
    if (star.alias) {
      // ResolvedRef.alias defaults to the table name, so `r.alias` already covers
      // the unaliased case — no `|| r.name === a` fallback needed (that would only
      // match a table by its bare name while it's aliased to something else, which
      // is invalid SQL anyway).
      const a = normId(star.alias);
      const match = refs.find((r) => (r.alias || r.name) === a);
      if (!match) return;
      targets = [match];
      qualify = true;
    } else {
      // A bare `*` must cover every FROM source. ParseJoinTables isn't depth-aware
      // (it pulls tables out of subqueries/CTEs and drops old-style comma joins),
      // so only expand when the backend's top-level source count matches the
      // resolved refs exactly — otherwise refuse rather than write a wrong list.
      const sourceCount = await sourceCountP!;
      if (stale() || sourceCount < 0 || sourceCount !== refs.length) return;
      targets = refs;
      qualify = refs.length > 1;
    }

    // Fetch each distinct table once, concurrently, through the shared column
    // cache. Dedup by table key so a self-join (FROM T a JOIN T b) fetches T once
    // and both aliases read from the same colsByKey entry below.
    const uniq = [...new Map(targets.map((t) => [colCacheKey(t.db, t.schema, t.name), t])).values()];
    const fetched = await Promise.all(uniq.map((t) => getColumns(t.db, t.schema, t.name)));
    if (stale()) return;
    const colsByKey = new Map(uniq.map((t, i) => [colCacheKey(t.db, t.schema, t.name), fetched[i]]));
    // A cold cache / failed fetch yields []; no-op rather than leave a half-expanded list.
    if ([...colsByKey.values()].some((c) => !c || c.length === 0)) return;

    const parts: string[] = [];
    for (const t of targets) {
      // `alias.*` → star.alias is the raw source text (already valid as written).
      // bare `*` → prefix is a normID'd alias/name, so re-quote if needed.
      const prefix = star.alias || quoteIfNec(t.alias || t.name);
      for (const c of colsByKey.get(colCacheKey(t.db, t.schema, t.name))!) parts.push(qualify ? `${prefix}.${quoteIfNec(c)}` : quoteIfNec(c));
    }
    if (parts.length === 0) return;

    editor.executeEdits("thaw.expandWildcard", [{ range, text: parts.join(", "), forceMoveMarkers: true }]);
    editor.pushUndoStop();
    editor.focus();
  });

  // ── "Properties…" context menu item ──────────────────────────────────────────
  // Right-click an object name → the same Properties modal the sidebar's node
  // menu opens (#921). The sidebar owns the kind → modal mapping and listens for
  // `thaw:open-object-properties`; all this command does is resolve the
  // identifier under the click to {db, schema, kind, name} — the same
  // hover/cmd-link path, so comments, string literals and quoted names behave
  // identically (#920). Callable kinds (FUNCTION/PROCEDURE/…) are excluded by
  // ResolveStoreObject, so they resolve to nothing and the item no-ops.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (CommandsRegistry as any).registerCommand("thaw.objectProperties", async () => {
    const editor = _activeSnippetEditor;
    const model  = editor?.getModel();
    const pos    = _ctxMenuPos ?? editor?.getPosition();
    if (!model || !pos) return;
    const sql = model.getValue();
    const [parts, useCtx, rawKinds] = await Promise.all([
      GetIdentifierAtColumn(sql, pos.lineNumber, pos.column).catch(() => null),
      GetUseContextAt(sql, model.getOffsetAt({ lineNumber: pos.lineNumber, column: 1 })).catch(() => null),
      GetExpectedKindsAtPosition(sql, pos.lineNumber, pos.column).catch(() => null),
    ]);
    if (!parts || parts.length === 0) return;
    // Pass non-callable schema-scoped kinds so `DESC STREAM orders` disambiguates
    // from a same-named TABLE, while keeping callables and account kinds excluded
    // from the schema-object Properties modal.
    const storeKinds = extractNamedKinds(rawKinds).filter(
      (k) => SCHEMA_SCOPED_COMPLETION_KINDS.has(k) && !CALLABLE_COMPLETION_KINDS.has(k),
    );
    const obj = await resolveStoreObject(parts, sessionForTab(_ctxMenuTabId), useCtx ?? null, storeKinds);
    if (!obj) return;
    window.dispatchEvent(new CustomEvent("thaw:open-object-properties", { detail: obj }));
  });

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (MenuRegistry as any).appendMenuItem((MenuId as any).EditorContext, {
    command: { id: "thaw.objectProperties", title: "Properties…" },
    group: "2_thaw_expand",
    order: 1,
    when: ContextKeyExpr.and(
      ContextKeyExpr.equals("editorLangId", "sql"),
      ContextKeyExpr.has("thawIdentUnderCursor"),
    ),
  });

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (MenuRegistry as any).appendMenuItem((MenuId as any).EditorContext, {
    command: { id: "thaw.expandWildcard", title: "Expand *" },
    group: "2_thaw_expand",
    order: 0,
    when: ContextKeyExpr.and(
      ContextKeyExpr.equals("editorLangId", "sql"),
      ContextKeyExpr.has("thawStarUnderCursor"),
    ),
  });
})();

export default function SqlEditor({ tabId, activeStmtIdx }: SqlEditorProps = {}) {
  const activeSqlSetter = useQueryStore((s) => s.setSql);
  const setSqlForTab    = useQueryStore((s) => s.setSqlForTab);
  const setSelectedSql  = useQueryStore((s) => s.setSelectedSql);
  const activeTabId     = useQueryStore((s) => s.activeTabId);

  // Select only primitive fields for THIS tab (not the whole `tabs` array), so
  // editing in one split pane or a background query completing never triggers
  // unnecessary re-renders here.
  const sql = useQueryStore((s) =>
    tabId ? (s.tabs.find((t) => t.id === tabId)?.sql ?? "") : s.sql,
  );
  const activeKind = useQueryStore((s) =>
    s.tabs.find((t) => t.id === (tabId ?? s.activeTabId))?.kind,
  );
  const activeFilePath = useQueryStore((s) =>
    s.tabs.find((t) => t.id === (tabId ?? s.activeTabId))?.path ?? null,
  );

  // Memoize so `setSql`'s identity is stable across the per-keystroke re-renders
  // (SqlEditor re-renders on every edit). Without this, the split/secondary pane
  // (mounted with a tabId) got a fresh arrow every render, which churned
  // handleEditorChange's identity and made @monaco-editor/react dispose+re-subscribe
  // onDidChangeModelContent on every character — the very cost this PR removes for
  // the primary editor. Identity now changes only when `tabId` changes. (#762)
  const setSql = useCallback(
    (newSql: string) => (tabId ? setSqlForTab(tabId, newSql) : activeSqlSetter(newSql)),
    [tabId, setSqlForTab, activeSqlSetter],
  );

  // THIS editor's own per-tab session context (see sessionForTab, #717).
  const editorSession = () => sessionForTab(tabId);

  const editorLanguage = activeKind === "python" ? "python"
    : activeKind === "yaml"   ? "yaml"
    : activeKind === "markdown" ? "markdown"
    : activeKind === "plaintext" ? "plaintext"
    : "sql";

  const yamlModelPath = editorLanguage === "yaml"
    ? (activeFilePath
        ? monacoLib.Uri.file(activeFilePath).toString()
        : `file:///untitled-${tabId ?? activeTabId}.yml`)
    : undefined;
  const resolved          = useThemeStore((s) => s.resolved);
  const editorFont        = useThemeStore((s) => s.editorFont);
  const editorFontSize    = useThemeStore((s) => s.editorFontSize);
  const setEditorFontSize = useThemeStore((s) => s.setEditorFontSize);

  const fontSizeRef = useRef(editorFontSize);
  useEffect(() => { fontSizeRef.current = editorFontSize; }, [editorFontSize]);

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const activeStmtDecRef = useRef<any>(null);
  const activeStmtHasDecRef = useRef(false);

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const fnDecRef          = useRef<any>(null);
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const gitGutterDecRef   = useRef<any>(null);
  const gitGutterTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  // Ref holding the current file path — updated synchronously on every render
  // so that the stable handleMount closure always reads the latest value.
  const activeFilePathRef    = useRef<string | null>(null);
  const refreshGitGutterRef  = useRef<(() => Promise<void>) | null>(null);
  activeFilePathRef.current  = activeFilePath;
  const fnDecTimerRef  = useRef<ReturnType<typeof setTimeout> | null>(null);
  const diagTimerRef   = useRef<ReturnType<typeof setTimeout> | null>(null);
  // Monotonic run token: a newer runDiagnostics supersedes an in-flight older one
  // even without a text change (session switch, refresh event, mid-run refetch
  // callbacks) — versionId only detects text edits, so it can't dedup those. (#718)
  const diagRunRef     = useRef(0);

  const [explainSql, setExplainSql] = useState<string | null>(null);

  const [ddlHover, setDdlHover] = useState<DdlHover | null>(null);
  const [tooltipCtxMenu, setTooltipCtxMenu] = useState<{ x: number; y: number; sel: string } | null>(null);
  const hoverTimerRef          = useRef<ReturnType<typeof setTimeout> | null>(null);
  const hoverHideTimerRef      = useRef<ReturnType<typeof setTimeout> | null>(null);
  const yamlHoverAdjustTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const yamlHoverSetTopRef = useRef<number | null>(null);
  const lastHoverWordRef  = useRef<string | null>(null);
  const currentHoverPosRef = useRef<any>(null);
  const currentMouseYRef   = useRef<number>(0);
  const isOnTooltipRef    = useRef(false);
  const isMouseDownRef    = useRef(false);
  const isCtxMenuOpenRef  = useRef(false);
  const savedSelRef       = useRef("");

  const scheduleHide = useCallback(() => {
    if (hoverHideTimerRef.current) clearTimeout(hoverHideTimerRef.current);
    hoverHideTimerRef.current = setTimeout(() => {
      setDdlHover(null);
      lastHoverWordRef.current = null;
    }, 400);
  }, []);
  const cancelHide = useCallback(() => {
    if (hoverHideTimerRef.current) clearTimeout(hoverHideTimerRef.current);
  }, []);

  useEffect(() => {
    const handleMouseUp = () => {
      isMouseDownRef.current = false;
      if (!isOnTooltipRef.current && !isCtxMenuOpenRef.current) setDdlHover(null);
    };
    document.addEventListener("mouseup", handleMouseUp);
    return () => document.removeEventListener("mouseup", handleMouseUp);
  }, []);

  useEffect(() => {
    if (!ddlHover) return;
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === "c") {
        const sel = window.getSelection()?.toString();
        if (sel) {
          e.stopPropagation();
          ClipboardSetText(sel);
        }
      }
    };
    document.addEventListener("keydown", handleKeyDown, true);
    return () => document.removeEventListener("keydown", handleKeyDown, true);
  }, [ddlHover]);

  useEffect(() => {
    if (!tooltipCtxMenu) return;
    const dismiss = () => {
      setTooltipCtxMenu(null);
      setTimeout(() => { isCtxMenuOpenRef.current = false; }, 50);
    };
    document.addEventListener("click", dismiss);
    return () => document.removeEventListener("click", dismiss);
  }, [tooltipCtxMenu]);

  // ── Git gutter: clear HEAD cache and re-run when the shown tab OR file changes ──
  // Depend on activeFilePath too, not just the tab id: a recycled preview tab (and a
  // Save-As) keeps the same id while swapping the file underneath it, so keying on id
  // alone would leave the previous file's gutter markers up until the 400ms-debounced
  // onDidChangeModelContent refresh runs. Path changes only on switch/recycle/save-as,
  // never on a keystroke, so this stays off the typing hot path.
  useEffect(() => {
    if (activeFilePath) {
      // Evict cached HEAD content so the next refresh re-fetches from go-git.
      headContentCache.delete(activeFilePath);
    }
    // Clear immediately, then schedule a fresh run for the new tab's content.
    gitGutterDecRef.current?.set([]);
    if (gitGutterTimerRef.current) clearTimeout(gitGutterTimerRef.current);
    gitGutterTimerRef.current = setTimeout(() => { refreshGitGutterRef.current?.(); }, 0);
  }, [tabId ?? activeTabId, activeFilePath]);

  // ── "Explain SQL" context menu handler ───────────────────────────────────
  useEffect(() => {
    const handleExplain = async (e: Event) => {
      if (!useFeatureFlagsStore.getState().flags.explainSql) return;
      const { selectedText, fullSql, cursorLine } = (e as CustomEvent).detail as {
        selectedText: string | null;
        fullSql: string;
        cursorLine: number;
      };

      // Priority 1: use the selection verbatim.
      if (selectedText?.trim()) {
        setExplainSql(selectedText.trim());
        return;
      }

      // Priority 2: the statement the cursor sits inside (falls back to full SQL).
      const stmt = (await statementTextAtLine(fullSql, cursorLine)).trim();
      if (stmt) setExplainSql(stmt);
    };

    window.addEventListener("thaw:explain-sql", handleExplain);
    return () => window.removeEventListener("thaw:explain-sql", handleExplain);
  }, [tabId, activeTabId]);

  const handleBeforeMount: BeforeMount = (monaco) => {
    ensureMonacoSetup(monaco);
  };

  const handleMount: OnMount = (editor, monaco) => {
    const initialModel = editor.getModel();
    if (initialModel) modelTabIdMap.set(initialModel, tabId);
    editor.onDidChangeModel(() => {
      const m = editor.getModel();
      if (m) modelTabIdMap.set(m, tabId);
    });

    // Track left-button drag state inside the editor so hover IPCs, occurrence
    // scans, selection-store syncs, and context-menu gates stay off the drag
    // hot path and flush immediately on mouseup.
    let isEditorMouseDown = false;

    if (!tabId) {
      setEditorInstance(editor);
      editor.onDidDispose(() => setEditorInstance(null));
      // Signal that the editor is mounted and ready for external commands
      // (used by CrossTabSearch to scroll to a match after a tab switch).
      window.dispatchEvent(new Event("thaw:editor-ready"));
    }

    activeStmtDecRef.current = editor.createDecorationsCollection([]);
    fnDecRef.current         = editor.createDecorationsCollection([]);
    gitGutterDecRef.current  = editor.createDecorationsCollection([]);

    const fnCallRe = /\b([A-Za-z_][A-Za-z0-9_$]*)\s*(?=\()/g;

    const refreshFnDecorations = () => {
      const model = editor.getModel();
      if (!model || (builtinFns.size === 0 && udfFns.size === 0)) return;
      const text = model.getValue();
      const decorations: any[] = [];
      fnCallRe.lastIndex = 0;
      let m: RegExpExecArray | null;
      while ((m = fnCallRe.exec(text)) !== null) {
        const word = m[1].toUpperCase();
        const cls = builtinFns.has(word) ? "sql-token-builtin"
                  : udfFns.has(word)     ? "sql-token-udf"
                  : null;
        if (!cls) continue;
        const start = model.getPositionAt(m.index);
        const end   = model.getPositionAt(m.index + m[1].length);
        decorations.push({
          range: new monaco.Range(start.lineNumber, start.column, end.lineNumber, end.column),
          options: { inlineClassName: cls },
        });
      }
      fnDecRef.current?.set(decorations);
    };

    GetEditorPrefs().then((p) => {
      editorPrefsRef = p as EditorPrefs;
    }).catch(() => { /* best-effort */ });

    const handlePrefsChanged = (e: Event) => {
      editorPrefsRef = (e as CustomEvent<EditorPrefs>).detail;
    };
    window.addEventListener("thaw:editor-prefs-changed", handlePrefsChanged);
    editor.onDidDispose(() => {
      window.removeEventListener("thaw:editor-prefs-changed", handlePrefsChanged);
      if (fnDecTimerRef.current) clearTimeout(fnDecTimerRef.current);
      if (diagTimerRef.current) clearTimeout(diagTimerRef.current);
      if (gitGutterTimerRef.current) clearTimeout(gitGutterTimerRef.current);
      if (hoverTimerRef.current) clearTimeout(hoverTimerRef.current);
      if (hoverHideTimerRef.current) clearTimeout(hoverHideTimerRef.current);
      if (yamlHoverAdjustTimerRef.current) clearTimeout(yamlHoverAdjustTimerRef.current);
    });

    if (!fnNamesLoaded) {
      GetAllFunctionNames().then((fns) => {
        if (!fns) return;
        for (const fn of fns) {
          if (fn.functionType === "UDF") udfFns.add(fn.functionName);
          else builtinFns.add(fn.functionName);
        }
        fnNamesLoaded = true;
        refreshFnDecorations();
      }).catch(() => { /* best-effort */ });
    } else {
      refreshFnDecorations();
    }

    editor.onDidChangeModelContent(() => {
      if (fnDecTimerRef.current) clearTimeout(fnDecTimerRef.current);
      fnDecTimerRef.current = setTimeout(refreshFnDecorations, 200);
    });

    const runDiagnostics = async () => {
      const model = editor.getModel();
      if (!model) return;
      // Bump the run token before any early return so an in-flight older run is
      // invalidated even when we bail out to clear markers — otherwise that
      // older run's finally re-applies its stale markers, undoing the clear.
      const myRun = ++diagRunRef.current;
      if (!useFeatureFlagsStore.getState().flags.sqlDiagnostics) {
        monaco.editor.setModelMarkers(model, "thaw-sql", []);
        return;
      }
      if (model.getLanguageId() !== "sql") {
        monaco.editor.setModelMarkers(model, "thaw-sql", []);
        return;
      }
      const diagVersion = model.getVersionId();
      const diagSql = model.getValue();
      const diagMarkers: DiagMarker[] = [];

      try {
        // NOTE: The server-side MCP validate_sql path shares its ordering and
        // ref-resolution SEMANTICS with this pipeline via the Go orchestrator
        // sqleditor.Diagnose (internal/sqleditor/orchestrator.go); its
        // resolveRefsForDiagnostics is a faithful port of the `resolved` mapping
        // below. This editor path stays granular because it layers the
        // incremental, offline-first warm-up (fetch missing schemas/objects, then
        // re-run) on top. Keep the `resolved` mapping and Diagnose in sync (#354).

        // ADD || [] to prevent spreading null from Go's nil slices!
        const syntaxErrors = await AnalyzeSqlSyntax(diagSql);
        if (model.getVersionId() !== diagVersion || myRun !== diagRunRef.current) return;
        diagMarkers.push(...((syntaxErrors || []) as DiagMarker[]));

        const stmtRanges = (await GetSqlStatementRanges(diagSql)) || [];
        if (model.getVersionId() !== diagVersion || myRun !== diagRunRef.current) return;

        const dataTypeMarkers = await ValidateDataTypes(diagSql, stmtRanges);
        if (model.getVersionId() !== diagVersion || myRun !== diagRunRef.current) return;
        diagMarkers.push(...((dataTypeMarkers || []) as DiagMarker[]));

        // Grammar check: recursive-descent Snowflake grammar (internal/sqlgrammar).
        // Flags recognized-but-malformed statements (missing names, dangling
        // keywords, …) as Warnings; skips unmodelled statements entirely.
        const grammarMarkers = await ValidateGrammar(diagSql, stmtRanges);
        if (model.getVersionId() !== diagVersion || myRun !== diagRunRef.current) return;
        diagMarkers.push(...((grammarMarkers || []) as DiagMarker[]));

        // Semantic anti-patterns the grammar can't see (MERGE clause actions,
        // QUALIFY placement, FLATTEN/LATERAL, variant paths, Cortex names).
        const antiPatternMarkers = await ValidateAntiPatterns(diagSql, stmtRanges);
        if (model.getVersionId() !== diagVersion || myRun !== diagRunRef.current) return;
        diagMarkers.push(...((antiPatternMarkers || []) as DiagMarker[]));

        const rawRefs = await ParseJoinTableRefs(diagSql);
        if (model.getVersionId() !== diagVersion || myRun !== diagRunRef.current) return;
        const storeObjs = useObjectStore.getState().objects;

        const storeDbs = useObjectStore.getState().databases;
        const storeSchemas = useObjectStore.getState().schemas;

        // Warm up databases/schemas from rawRefs (including USE statements)
        for (const ref of rawRefs || []) {
          if (ref.db) {
            const db = ref.db;
            const dbSchemas = storeSchemas.filter((s) => UC(s.db) === UC(db));
            if (dbSchemas.length === 0 && !fetchedDatabaseSchemas.has(UC(db))) {
              fetchedDatabaseSchemas.add(UC(db));
              void ListSchemas(db).then((fetched) => {
                useObjectStore.getState().addSchemas(db, fetched ?? []);
                if (diagTimerRef.current) clearTimeout(diagTimerRef.current);
                diagTimerRef.current = setTimeout(runDiagnostics, 0);
              }).catch(() => { fetchedDatabaseSchemas.delete(UC(db)); });
            }
          }
          if (ref.db && ref.schema) {
            const db = ref.db;
            const schema = ref.schema;
            const schemaKey = `${UC(db)}\0${UC(schema)}`;
            const hasObjects = storeObjs.some((o) => UC(o.db) === UC(db) && UC(o.schema) === UC(schema));
            if (!hasObjects && !fetchedSchemaObjects.has(schemaKey)) {
              fetchedSchemaObjects.add(schemaKey);
              void ListObjects(db, schema).then((fetched) => {
                useObjectStore.getState().addObjects(
                  db, schema,
                  (fetched ?? []).map((o) => ({ name: o.name, kind: (o.kind || "OTHER").toUpperCase() })),
                );
                if (diagTimerRef.current) clearTimeout(diagTimerRef.current);
                diagTimerRef.current = setTimeout(runDiagnostics, 0);
              }).catch(() => { fetchedSchemaObjects.delete(schemaKey); });
            }
          }
        }

        const resolved: ResolvedRef[] = (rawRefs || [])
          .map((ref) => {
            if (ref.db && ref.schema) {
              // Stop blindly trusting the AST! Verify against the global cache first.
              if (storeDbs.length > 0 && !storeDbs.some(d => UC(d) === UC(ref.db!))) {
                return null; // The DB is a typo! Drop it so validation catches it.
              }
              // Only check the schema if we have actively fetched schemas for this DB
              if (fetchedDatabaseSchemas.has(UC(ref.db!))) {
                const schemaExists = storeSchemas.some(s => UC(s.db) === UC(ref.db!) && UC(s.name) === UC(ref.schema!));
                if (!schemaExists) return null; // The Schema is a typo!
              }
              // Only check the table if we have actively fetched objects for this Schema
              const schemaKey = `${UC(ref.db!)}\0${UC(ref.schema!)}`;
              if (fetchedSchemaObjects.has(schemaKey)) {
                const tableExists = storeObjs.some(o => UC(o.db) === UC(ref.db!) && UC(o.schema) === UC(ref.schema!) && UC(o.name) === UC(ref.name));
                if (!tableExists) return null; // The Table is a typo!
              }

              return { db: ref.db, schema: ref.schema, name: ref.name, alias: ref.alias };
            }

            const obj = storeObjs.find((o) => {
              if (o.kind !== "TABLE" && o.kind !== "VIEW") return false;
              if (UC(o.name) !== UC(ref.name)) return false;
              if (ref.db     && UC(o.db)     !== UC(ref.db))     return false;
              if (ref.schema && UC(o.schema) !== UC(ref.schema)) return false;
              return true;
            });
            return obj ? { db: obj.db, schema: obj.schema, name: obj.name, alias: ref.alias } : null;
          })
          .filter(Boolean) as ResolvedRef[];

        // Build allKnownTables from objectStore for quick-fix qualification suggestions
        const allKnownTables: ResolvedRef[] = storeObjs
          .filter((o) => o.kind === "TABLE" || o.kind === "VIEW")
          .map((o) => ({ alias: "", db: o.db, schema: o.schema, name: o.name }));

        // Non-table object catalog (stages, streams, tasks, …) for @stage etc.
        // existence checks. fetchedObjectSchemas = schemas we actually have
        // object data for; it is the guard that keeps shared/unlistable DBs silent.
        const knownObjects = storeObjs.map((o) => ({ db: o.db, schema: o.schema, name: o.name, kind: o.kind }));
        const fetchedObjectSchemas = Array.from(
          new Map(storeObjs.map((o) => [`${UC(o.db)}\0${UC(o.schema)}`, { db: o.db, name: o.schema }])).values(),
        );

        const tableMarkers = await ValidateTablesExist({
          sql: diagSql,
          stmtRanges,
          resolvedRefs: resolved,
          knownDatabases: storeDbs,
          knownSchemas: storeSchemas,
          sessionDatabase: editorSession().database,
          sessionSchema: editorSession().schema,
          quotedIdentifiersIgnoreCase: false,
          droppedDatabases: [],
          droppedSchemas: [],
          droppedTables: [],
          allKnownTables,
          knownObjects,
          fetchedObjectSchemas,
        } as any);
        if (model.getVersionId() !== diagVersion || myRun !== diagRunRef.current) return;
        diagMarkers.push(...((tableMarkers || []) as DiagMarker[]));

        // Build column entries for resolved refs (also used by ValidateBareColumnRefs).
        const colEntries = resolved.map((ref) => {
          const key = `${UC(ref.db)}\0${UC(ref.schema)}\0${UC(ref.name)}`;
          return { db: ref.db, schema: ref.schema, name: ref.name, cols: colInfoCache.get(key) ?? [] };
        });

        for (const ref of resolved) {
          const warmKey = `${UC(ref.db)}\0${UC(ref.schema)}\0${UC(ref.name)}`;
          if (!colInfoCache.has(warmKey) && !fetchingColInfos.has(warmKey)) {
            void getColInfos(ref.db, ref.schema, ref.name).then(() => {
              if (diagTimerRef.current) clearTimeout(diagTimerRef.current);
              diagTimerRef.current = setTimeout(runDiagnostics, 0);
            });
          }
        }

        const semanticMarkers = await AnalyzeSqlSemantics(diagSql, resolved as any, colEntries as any);
        if (model.getVersionId() !== diagVersion || myRun !== diagRunRef.current) return;
        diagMarkers.push(...((semanticMarkers || []) as DiagMarker[]));

        const bareColMarkers = await ValidateBareColumnRefs({
          sql: diagSql,
          stmtRanges,
          resolvedRefs: resolved,
          colEntries,
          quotedIdentifiersIgnoreCase: false,
        } as any);
        if (model.getVersionId() !== diagVersion || myRun !== diagRunRef.current) return;
        diagMarkers.push(...((bareColMarkers || []) as DiagMarker[]));
        
      } catch (err) {
        console.warn("[thaw] SQL diagnostics aborted:", err);
      } finally {
        if (model.getVersionId() === diagVersion && myRun === diagRunRef.current) {
          monaco.editor.setModelMarkers(model, "thaw-sql", toUtf16Markers(diagMarkers, model));
        }
      }
    };

    editor.onDidChangeModelContent(() => {
      // Apply any pending MCP markers immediately (before the debounced diagnostics run).
      const curTabId = tabId ?? useQueryStore.getState().activeTabId;
      const pending = pendingMcpMarkers.get(curTabId);
      if (pending) {
        const m = editor.getModel();
        if (m) {
          pendingMcpMarkers.delete(curTabId);
          monaco.editor.setModelMarkers(m, "thaw-sql", toUtf16Markers(pending, m));
        }
      }
      if (diagTimerRef.current) clearTimeout(diagTimerRef.current);
      diagTimerRef.current = setTimeout(runDiagnostics, 400);
    });

    editor.onDidChangeModelLanguage(() => {
      const model = editor.getModel();
      if (model) {
        monaco.editor.setModelMarkers(model, "thaw-sql", []);
      }
    });

    runDiagnostics();

    // Re-run diagnostics when the object store is refreshed after a new
    // connection (e.g. offline-first startup: databases load post-connect).
    // The catalog may have changed, so drop the cached column/object metadata
    // first — autocomplete and the re-run diagnostics then re-fetch it fresh.
    const refreshDiagnosticsHandler = () => {
      clearMetadataCaches();
      if (diagTimerRef.current) clearTimeout(diagTimerRef.current);
      diagTimerRef.current = setTimeout(runDiagnostics, 0);
    };
    window.addEventListener("thaw:refresh-diagnostics", refreshDiagnosticsHandler);
    editor.onDidDispose(() => window.removeEventListener("thaw:refresh-diagnostics", refreshDiagnosticsHandler));

    // Preview-tab recycle (queryStore.openFile) keeps this editor's single Monaco
    // model but swaps the file shown in it (same tab id, new path/content). Because
    // @monaco-editor/react applies the new `value` via executeEdits — which *preserves*
    // the undo stack — an undo could otherwise restore the PREVIOUS file's text into
    // the tab now labeled the new file, and a Save would write that stale text to the
    // new file. model.setValue resets the model's undo/redo stack (executeEdits does
    // not), so recycling starts the new file with a clean history; we also reset the
    // view state (cursor/scroll). YAML is exempt: it uses a per-file model URI
    // (yamlModelPath), so a recycle switches to a different model that already has its
    // own fresh undo stack — resetting here would instead clobber the old file's model.
    const onTabReused = (e: Event) => {
      const reusedId = (e as CustomEvent<{ tabId?: string }>).detail?.tabId;
      if (!reusedId) return;
      // Only the pane actually showing the recycled tab. Recycle always targets the
      // active tab and never the split target, so for the primary editor this hits.
      if (reusedId !== (tabId ?? useQueryStore.getState().activeTabId)) return;
      const reusedTab = useQueryStore.getState().tabs.find((t) => t.id === reusedId);
      if (!reusedTab || reusedTab.kind === "yaml") return; // yaml is model-per-file
      const model = editor.getModel();
      if (!model) return;
      model.setValue(reusedTab.sql); // replaces content AND clears the undo/redo stack
      editor.setPosition({ lineNumber: 1, column: 1 });
      editor.setScrollTop(0);
      editor.setScrollLeft(0);
    };
    window.addEventListener("thaw:tab-reused", onTabReused);
    editor.onDidDispose(() => window.removeEventListener("thaw:tab-reused", onTabReused));

    // Re-run diagnostics when the active session database/schema changes via the
    // toolbar dropdown (not just via editing SQL text), so a stale "No database
    // selected" marker clears — or a newly-relevant one appears — immediately. (#689)
    const unsubSession = useSessionStore.subscribe((s, prev) => {
      if (s.database !== prev.database || s.schema !== prev.schema) {
        if (diagTimerRef.current) clearTimeout(diagTimerRef.current);
        diagTimerRef.current = setTimeout(runDiagnostics, 0);
      }
    });
    editor.onDidDispose(() => unsubSession());

    // ── Git gutter decorators ────────────────────────────────────────────────
    const refreshGitGutter = async () => {
      const model = editor.getModel();
      if (!model) return;
      // Read from the ref so we always get the current tab's path, not the
      // path that was active when handleMount first ran (stale closure fix).
      const filePath = activeFilePathRef.current;
      if (!filePath) {
        // Scratch tab — clear any stale decorations.
        gitGutterDecRef.current?.set([]);
        return;
      }

      let head = headContentCache.get(filePath);
      if (head === undefined) {
        try {
          const res = await GitGetHeadFileContent(filePath);
          head = { content: res?.content ?? "", hasHead: !!res?.hasHead };
        } catch {
          head = { content: "", hasHead: false };
        }
        headContentCache.set(filePath, head);
      }

      // No HEAD revision to diff against — the file lives outside the active repo,
      // or the repo has no commits yet. Clear any decorations instead of marking
      // every line as added. (#530)
      if (!head.hasHead) {
        gitGutterDecRef.current?.set([]);
        return;
      }

      const currentText = model.getValue();
      // gitDiffLines strips one trailing "\n" from each side and maps empty text to
      // zero lines — see its comment for why (#530, #886).
      const headLines    = gitDiffLines(head.content);
      const currentLines = gitDiffLines(currentText);

      const { added, modified, deleted } = await ComputeGitLineDiff(headLines, currentLines, MAX_DIFF_LINES);

      const decorations: any[] = [];
      for (const lineNum of added ?? []) {
        decorations.push({
          range: new monaco.Range(lineNum, 1, lineNum, 1),
          options: { linesDecorationsClassName: "git-gutter-added" },
        });
      }
      for (const lineNum of modified ?? []) {
        decorations.push({
          range: new monaco.Range(lineNum, 1, lineNum, 1),
          options: { linesDecorationsClassName: "git-gutter-modified" },
        });
      }
      for (const lineNum of deleted ?? []) {
        decorations.push({
          range: new monaco.Range(lineNum, 1, lineNum, 1),
          options: { linesDecorationsClassName: "git-gutter-deleted" },
        });
      }
      gitGutterDecRef.current?.set(decorations);
    };
    // Store so the tab-switch effect can trigger a refresh outside handleMount.
    refreshGitGutterRef.current = refreshGitGutter;

    // Initial run and debounced re-run on content change.
    refreshGitGutter();
    editor.onDidChangeModelContent(() => {
      if (gitGutterTimerRef.current) clearTimeout(gitGutterTimerRef.current);
      gitGutterTimerRef.current = setTimeout(refreshGitGutter, 400);
    });

    // Every editor instance — including the split-view secondary pane
    // (`tabId=splitTabId`) — needs its own clipboard patch (WKWebView blocks
    // navigator.clipboard).
    patchMonacoClipboard(editor);

    const trigger = (id: string) => editor.trigger("keyboard", id, null);
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.Slash,                      () => trigger("editor.action.commentLine"));
    editor.addCommand(monaco.KeyMod.Shift   | monaco.KeyMod.Alt | monaco.KeyCode.KeyA,   () => trigger("editor.action.blockComment"));
    editor.addCommand(monaco.KeyMod.Shift   | monaco.KeyMod.Alt | monaco.KeyCode.KeyF,   () => trigger("editor.action.formatDocument"));
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyF,                       () => trigger("actions.find"));
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyD,                       () => trigger("editor.action.addSelectionToNextFindMatch"));
    editor.addCommand(monaco.KeyMod.WinCtrl | monaco.KeyCode.KeyG,                       () => trigger("editor.action.gotoLine"));
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.DownArrow,                  () => { window.dispatchEvent(new Event("thaw:focus-results")); });
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyMod.Alt | monaco.KeyCode.UpArrow,   () => trigger("editor.action.insertCursorAbove"));
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyMod.Alt | monaco.KeyCode.DownArrow, () => trigger("editor.action.insertCursorBelow"));

    if (!completionProviderDisposable) {
      completionProviderDisposable = monaco.languages.registerCompletionItemProvider("sql", {
        triggerCharacters: ["."],
        provideCompletionItems: async (model: any, position: any) => {
          await ensureKeywordsLoaded();
          const word = model.getWordUntilPosition(position);
          const range = {
            startLineNumber: position.lineNumber,
            endLineNumber:   position.lineNumber,
            startColumn:     word.startColumn,
            endColumn:       word.endColumn,
          };

          const lineUpToWord = model
            .getLineContent(position.lineNumber)
            .substring(0, word.startColumn - 1);

          const schemaAutocompleteEnabled = useFeatureFlagsStore.getState().flags.schemaAutocomplete;

          const fullLine = model.getLineContent(position.lineNumber);
          const cursorOffset = model.getOffsetAt(position);
          const textToCursor = model.getValue().slice(0, cursorOffset);

          // Scan backwards from word start to see if we're triggered by a dot
          let charBefore = "";
          for (let i = word.startColumn - 2; i >= 0; i--) {
            if (fullLine[i] !== " " && fullLine[i] !== "\t") {
              charBefore = fullLine[i];
              break;
            }
          }

          if (charBefore === "." && schemaAutocompleteEnabled) {
            // The whole document, not just this line: a dot typed inside a block
            // comment or a string literal is on no identifier, and asking with one
            // raw line could not tell (#920) — it fired a SHOW/DESCRIBE per keystroke.
            const idParts = (await GetIdentifierAtColumn(model.getValue(), position.lineNumber, word.startColumn))
              ?.map((p) => p.text) ?? [];
            // GetIdentifierAtColumn returns the whole dotted chain, which includes the
            // segment currently being typed (word.word) as its last element. Drop it so
            // we complete the children of the *qualifier* and never DESCRIBE/SHOW the
            // half-typed name itself — doing so fired a failing Snowflake query on every
            // keystroke while typing an object name (DB.SCH.MY_N, MY_NO, MY_NOT, …).
            const contextParts = word.word ? idParts.slice(0, -1) : idParts;
            if (contextParts && contextParts.length > 0) {
              // Case: db.schema.table.
              if (contextParts.length === 3) {
                const [db, schema, table] = contextParts;
                return { suggestions: mkColSuggestions(await getColumns(db, schema, table), range, monaco) };
              }

              // Case: db.schema.
              if (contextParts.length === 2) {
                const [db, schema] = contextParts;

                // If db/schema matches an existing table/view in objectStore, offer columns (alias-like behavior)
                if (!useObjectStore.getState().databases.some((d) => UC(d) === UC(db))) {
                  const colObj = useObjectStore.getState().objects.find(
                    (o) => UC(o.schema) === UC(db) && UC(o.name) === UC(schema) &&
                           (o.kind === "TABLE" || o.kind === "VIEW")
                  );
                  if (colObj) {
                    return { suggestions: mkColSuggestions(await getColumns(colObj.db, colObj.schema, colObj.name), range, monaco) };
                  }
                }

                const dotKinds = await GetExpectedKindsAtPosition(model.getValue(), position.lineNumber, position.column).catch(() => null);
                const dotSchemaKinds = extractNamedKinds(dotKinds).filter((k) => SCHEMA_SCOPED_COMPLETION_KINDS.has(k));

                await ensureSchemaObjectsLoaded(db, schema, dotSchemaKinds.length > 0);

                const scopedObjects = useObjectStore.getState().objects
                  .filter((o) => UC(o.db) === UC(db) && UC(o.schema) === UC(schema));

                if (dotSchemaKinds.length > 0) {
                  const drafts = buildKindCompletionDrafts(dotSchemaKinds, {
                    roles: [],
                    users: [],
                    shares: [],
                    warehouses: [],
                    computePools: [],
                    integrations: [],
                    securityIntegrations: [],
                    externalVolumes: [],
                    databaseRoles: [],
                    activeDb: db,
                    activeSchema: schema,
                    databases: [],
                    schemas: [],
                    objects: scopedObjects,
                  });
                  return {
                    suggestions: drafts.map((d) => ({
                      label:      d.label,
                      kind:       draftToMonacoKind(monaco, d),
                      insertText: d.insertText,
                      sortText:   d.sortText,
                      detail:     d.detail,
                      range,
                    })),
                  };
                }

                return {
                  suggestions: scopedObjects.map((o) => ({
                    label:      o.name,
                    kind:       monacoKind(monaco, o.kind),
                    insertText: quoteIfNec(o.name),
                    sortText:   "03_" + o.name,
                    detail:     o.kind,
                    range,
                  })),
                };
              }

              // Case: qualifier.
              if (contextParts.length === 1) {
                const [qualifier] = contextParts;
                const { databases, objects } = useObjectStore.getState();

                // 1. Is it a known database? -> suggest database roles (when inside a
                // DATABASE ROLE slot) or schemas otherwise.
                const isKnownDb = databases.some((db) => UC(db) === UC(qualifier));
                if (isKnownDb) {
                  if (/\bDATABASE\s+ROLE\s+(?:IF\s+(?:NOT\s+)?EXISTS\s+)?(?:(?:"[^"]+"|[A-Za-z0-9_$]+)\.)*$/i.test(lineUpToWord)) {
                    const dbRoles = await getCachedDatabaseRoles(qualifier);
                    return {
                      suggestions: dbRoles.map((dr) => ({
                        label:      dr,
                        kind:       monaco.languages.CompletionItemKind.Enum,
                        insertText: quoteIfNec(dr),
                        sortText:   "00_kind_01_" + dr,
                        detail:     `DATABASE ROLE · ${qualifier}`,
                        range,
                      })),
                    };
                  }
                  await ensureDatabaseSchemasLoaded(qualifier);
                  return {
                    suggestions: useObjectStore.getState().schemas
                      .filter((s) => UC(s.db) === UC(qualifier))
                      .map((s) => ({
                        label:      s.name,
                        kind:       monaco.languages.CompletionItemKind.Module,
                        insertText: quoteIfNec(s.name),
                        sortText:   "04_" + s.name,
                        detail:     "SCHEMA",
                        range,
                      })),
                  };
                }

                // 1b + 2. Use full-statement context for CTE columns AND alias resolution
                // (ParseJoinTableRefs(textToCursor) misses FROM clauses after cursor)
                {
                  const dotCtx = await GetAutocompleteContextFull({
                    sql: model.getValue(),
                    cursorOffset: model.getOffsetAt(position),
                    storeObjects: objects.map(o => ({ db: o.db, schema: o.schema, name: o.name, kind: o.kind })),
                    session: sessionForModel(model),
                    lineUpToWord,
                  } as any);

                  // 1b. CTE name → suggest CTE columns
                  const dotCTECols = (dotCtx?.cteColumns ?? []).find((c: any) => UC(c.name) === UC(qualifier));
                  if (dotCTECols && dotCTECols.cols && dotCTECols.cols.length > 0) {
                    return {
                      suggestions: dotCTECols.cols.map((col: any, i: number) => ({
                        label:      col.name,
                        kind:       monaco.languages.CompletionItemKind.Field,
                        insertText: quoteIfNec(col.name),
                        sortText:   "02_" + String(i).padStart(3, "0"),
                        detail:     `COLUMN (CTE) · ${dotCTECols.name}`,
                        range,
                      })),
                    };
                  }

                  // 2. Alias in current query → suggest columns (uses full-statement table refs)
                  const dotRefs = dotCtx?.tableRefs ?? [];
                  const aliasMatch = dotRefs.find((r: any) => UC(r.alias) === UC(qualifier));
                  if (aliasMatch) {
                    // Find the resolved ref for this alias
                    const resolvedMatch = (dotCtx?.resolvedRefs ?? []).find(
                      (r: any) => UC(r.alias) === UC(qualifier)
                    );
                    if (resolvedMatch && resolvedMatch.db && resolvedMatch.schema) {
                      // Check in-editor tables first (tables defined but not yet executed)
                      const inEditorMatch = (dotCtx?.inEditorTables || []).find(
                        (tbl: any) => UC(tbl.name) === UC(resolvedMatch.name) &&
                                     UC(tbl.db) === UC(resolvedMatch.db) &&
                                     UC(tbl.schema) === UC(resolvedMatch.schema)
                      );
                      if (inEditorMatch && (inEditorMatch.cols ?? []).length > 0) {
                        return {
                          suggestions: (inEditorMatch.cols ?? []).map((col: any, i: number) => ({
                            label:      col.name,
                            kind:       monaco.languages.CompletionItemKind.Field,
                            insertText: quoteIfNec(col.name),
                            sortText:   "02_" + String(i).padStart(3, "0") + "_" + col.name,
                            detail:     `COLUMN (in-editor) · ${inEditorMatch.name}`,
                            range,
                          })),
                        };
                      }
                      // Fall back to Snowflake metadata
                      return { suggestions: mkColSuggestions(await getColumns(resolvedMatch.db, resolvedMatch.schema, resolvedMatch.name), range, monaco) };
                    }
                  }
                }

                // 3. Is it a schema name (in current context)? -> suggest objects
                const activeDotDb = sessionForModel(model).database || "";
                const isKnownActiveSchema =
                  activeDotDb !== "" &&
                  useObjectStore.getState().schemas.some(
                    (s) => UC(s.db) === UC(activeDotDb) && UC(s.name) === UC(qualifier),
                  );
                const hasExistingSchemaObjs = objects.some((o) => UC(o.schema) === UC(qualifier));
                if (isKnownActiveSchema || hasExistingSchemaObjs) {
                  const dotKinds = await GetExpectedKindsAtPosition(model.getValue(), position.lineNumber, position.column).catch(() => null);
                  const dotSchemaKinds = extractNamedKinds(dotKinds).filter((k) => SCHEMA_SCOPED_COMPLETION_KINDS.has(k));
                  if (isKnownActiveSchema) {
                    await ensureSchemaObjectsLoaded(activeDotDb, qualifier, dotSchemaKinds.length > 0);
                  }
                  const latestObjs = useObjectStore.getState().objects;
                  const activeDbObjs = activeDotDb
                    ? latestObjs.filter((o) => UC(o.db) === UC(activeDotDb) && UC(o.schema) === UC(qualifier))
                    : [];
                  const schemaObjs = activeDbObjs.length > 0
                    ? activeDbObjs
                    : latestObjs.filter((o) => UC(o.schema) === UC(qualifier));
                  if (dotSchemaKinds.length > 0) {
                    const drafts = buildKindCompletionDrafts(dotSchemaKinds, {
                      roles: [],
                      users: [],
                      shares: [],
                      warehouses: [],
                      computePools: [],
                      integrations: [],
                      securityIntegrations: [],
                      externalVolumes: [],
                      databaseRoles: [],
                      activeDb: activeDotDb,
                      activeSchema: qualifier,
                      databases: [],
                      schemas: [],
                      objects: schemaObjs,
                    });
                    return {
                      suggestions: drafts.map((d) => ({
                        label:      d.label,
                        kind:       draftToMonacoKind(monaco, d),
                        insertText: d.insertText,
                        sortText:   d.sortText,
                        detail:     d.detail,
                        range,
                      })),
                    };
                  }
                  if (schemaObjs.length > 0) {
                    return {
                      suggestions: schemaObjs.map((o) => ({
                        label:      o.name,
                        kind:       monacoKind(monaco, o.kind),
                        insertText: quoteIfNec(o.name),
                        sortText:   "03_" + o.name,
                        detail:     o.kind,
                        range,
                      })),
                    };
                  }
                }

                // 4. Is it a table/view name? -> suggest columns
                const colObjs = objects.filter(
                  (o) => UC(o.name) === UC(qualifier) && (o.kind === "TABLE" || o.kind === "VIEW")
                );
                if (colObjs.length > 0) {
                  const allCols = new Set<string>();
                  await Promise.all(
                    colObjs.map(async (o) => {
                      (await getColumns(o.db, o.schema, o.name)).forEach((c) => allCols.add(c));
                    })
                  );
                  if (allCols.size > 0) {
                    return { suggestions: mkColSuggestions(Array.from(allCols), range, monaco) };
                  }
                }
              }
            }
          }

          // ── Unified autocomplete context (single IPC round-trip) ─────────
          const { databases, schemas, objects } = useObjectStore.getState();

          // Kick off the function-name lookup concurrently with the context fetch:
          // it depends only on the typed word, so there's no reason to wait for the
          // context round-trip before starting it. Awaited near the end.
          //
          // Skip it in JOIN-ON / JOIN-USING contexts: those branches return their own
          // suggestions before this promise is awaited, so firing it there is a wasted
          // IPC — and neither position wants function names ("ON" is never a function;
          // a JOIN USING(…) list holds column names). The USING check requires a
          // preceding JOIN in the same statement so it does NOT match
          // `MERGE INTO t USING (SELECT …)`, whose subquery DOES want function names.
          const inJoinOnOrUsing =
            word.word.toUpperCase() === "ON" ||
            /\bJOIN\b[^;]*\bUSING\s*\([^)]*$/i.test(textToCursor);
          const fnSuggestionsPromise =
            (word.word.length >= 2 && !lineUpToWord.trim().endsWith(".") && !inJoinOnOrUsing)
              ? GetFunctionSuggestions(word.word).catch(() => null)
              : Promise.resolve(null);

          const ctx = await GetAutocompleteContextFull({
            sql: model.getValue(),
            cursorOffset,
            storeObjects: objects.map(o => ({ db: o.db, schema: o.schema, name: o.name, kind: o.kind })),
            session: sessionForModel(model),
            lineUpToWord,
          } as any);
          const declaredVars: string[] = ctx?.scripting?.variables ?? [];
          const needsColon: boolean = ctx?.scripting?.needsColon ?? false;
          const ctxTableRefs = ctx?.tableRefs ?? [];
          const ctxCTEColumns = ctx?.cteColumns ?? [];

          // Build a CTE column lookup map for quick access
          const cteColMap = new Map<string, {name: string, dataType: string}[]>();
          for (const cte of ctxCTEColumns) {
            cteColMap.set(UC(cte.name), cte.cols ?? []);
          }

          // ── Datatype context (computed by backend) ────────────────────────
          if (ctx?.isDatatypeContext) {
            return {
              suggestions: SNOWFLAKE_DATA_TYPES.map((dt, i) => {
                const hasParams = dt.paramHint !== "";
                return {
                  label:      dt.name,
                  kind:       monaco.languages.CompletionItemKind.TypeParameter,
                  insertText: hasParams ? `${dt.name}($1)` : dt.name,
                  insertTextRules: hasParams
                    ? monaco.languages.CompletionItemInsertTextRule.InsertAsSnippet
                    : 0,
                  detail:    hasParams ? `Type ${dt.paramHint}` : "Type",
                  sortText:  "00_dt_" + String(i).padStart(3, "0"),
                  range,
                };
              }),
            };
          }

          // ── JOIN ON clause completion (computed by backend) ────────────────
          const isInJoinOnClause = ctx?.isInJoinOnClause ?? false;
          const wordIsOn = word.word.toUpperCase() === "ON";
          // Needs ≥2 table refs; gate the IPC on the already-fetched ctxTableRefs.
          if ((wordIsOn || isInJoinOnClause) && schemaAutocompleteEnabled && ctxTableRefs.length >= 2) {
            const rawRefs = await ParseJoinTableRefs(textToCursor);
            if (rawRefs && (rawRefs as any[]).length >= 2) {
              const resolvedRefs = await ResolveTableRefs(rawRefs as any[], useObjectStore.getState().objects.map(o => ({ db: o.db, schema: o.schema, name: o.name, kind: o.kind })) as any, { database: "", schema: "" } as any, sessionForModel(model) as any);
              if (resolvedRefs && resolvedRefs.length >= 2) {
                for (const ref of resolvedRefs) {
                  warmUpFKsForSchema(ref.db, ref.schema).catch(() => {});
                }
                const fkEntries: any[] = [];
                const colEntries: any[] = [];
                for (const ref of resolvedRefs) {
                  fkEntries.push({ db: ref.db, schema: ref.schema, name: ref.name,
                    fks: await getFKs(ref.db, ref.schema, ref.name) });
                  colEntries.push({ db: ref.db, schema: ref.schema, name: ref.name,
                    cols: await getColInfos(ref.db, ref.schema, ref.name) });
                }
                const conditions = await ComputeJoinOnConditions({
                  resolvedRefs: resolvedRefs as any, fkEntries, colEntries, prefix: "",
                } as any);
                if ((conditions as any[]).length > 0) {
                  return {
                    suggestions: (conditions as any[]).map((c: any) =>
                      makeSugg(c.condition, c.detail, c.sortText, range, monaco)),
                  };
                }
              }
            }
          }

          // JOIN/comma-join "ON <condition>" completion needs ≥2 table refs. ctxTableRefs
          // (already fetched, parsed from the whole statement) is a superset of the refs
          // up to the cursor, so when it has <2 we skip the ParseJoinTableRefs IPC
          // entirely — the common single-table keystroke no longer pays for it. The cheap
          // ON/USING text check is likewise done before the round-trip.
          if (schemaAutocompleteEnabled && ctxTableRefs.length >= 2) {
            const lastJoinSegment = (textToCursor.split(/\bJOIN\b/i).pop() ?? "").trim();
            const segmentOpenForJoin =
              lastJoinSegment.length > 0 && !/\b(?:ON|USING)\b/i.test(lastJoinSegment);
            const rawRefsC = segmentOpenForJoin ? await ParseJoinTableRefs(textToCursor) : null;
            const hasTriggerC = !!rawRefsC && (rawRefsC as any[]).length >= 2;

            if (hasTriggerC) {
              const resolvedC = await ResolveTableRefs(rawRefsC as any[], useObjectStore.getState().objects.map(o => ({ db: o.db, schema: o.schema, name: o.name, kind: o.kind })) as any, { database: "", schema: "" } as any, sessionForModel(model) as any);
              if (resolvedC && resolvedC.length >= 2) {
                const fkEntriesC: any[] = [];
                const colEntriesC: any[] = [];
                for (const ref of resolvedC) {
                  fkEntriesC.push({ db: ref.db, schema: ref.schema, name: ref.name,
                    fks: await getFKs(ref.db, ref.schema, ref.name) });
                  colEntriesC.push({ db: ref.db, schema: ref.schema, name: ref.name,
                    cols: await getColInfos(ref.db, ref.schema, ref.name) });
                }
                const conditionsC = await ComputeJoinOnConditions({
                  resolvedRefs: resolvedC as any, fkEntries: fkEntriesC,
                  colEntries: colEntriesC, prefix: "ON ",
                } as any);
                if ((conditionsC as any[]).length > 0) {
                  return {
                    suggestions: (conditionsC as any[]).map((c: any) =>
                      makeSugg(c.condition, c.detail, c.sortText, range, monaco)),
                  };
                }
              }
            }
          }

          // ── USING clause completion (computed by backend) ──────────────
          const usingInCtx = ctx?.usingClause?.inUsing ?? false;
          const usingPartialInCtx = ctx?.usingClause?.isPartial ?? false;
          if ((usingInCtx || usingPartialInCtx) && schemaAutocompleteEnabled) {
            const usingRefs = ctxTableRefs.length >= 2 ? ctxTableRefs : (await ParseJoinTableRefs(textToCursor) || []);
            if (usingRefs.length >= 2) {
              const resolvedUsing = await ResolveTableRefs(usingRefs as any[], objects.map(o => ({ db: o.db, schema: o.schema, name: o.name, kind: o.kind })) as any, (ctx?.useContext ?? { database: "", schema: "" }) as any, sessionForModel(model) as any);
              if (resolvedUsing && resolvedUsing.length >= 2) {
                // Get columns for the last two refs (the JOIN pair)
                const lastTwo = resolvedUsing.slice(-2);
                const colSets: Set<string>[] = [];
                for (const ref of lastTwo) {
                  const cols = await getColInfos(ref.db, ref.schema, ref.name);
                  colSets.push(new Set((cols || []).map((c: any) => UC(c.name))));
                }
                if (colSets.length === 2) {
                  const shared = [...colSets[0]].filter((c) => colSets[1].has(c));
                  // Filter out already-listed columns in partial USING
                  const alreadyListed = new Set<string>();
                  if (usingPartialInCtx) {
                    const insideParen = textToCursor.slice(textToCursor.lastIndexOf("(") + 1);
                    for (const part of insideParen.split(",")) {
                      const trimmed = part.trim().toUpperCase();
                      if (trimmed) alreadyListed.add(trimmed);
                    }
                  }
                  const filtered = shared.filter((c) => !alreadyListed.has(c));
                  if (filtered.length > 0) {
                    return {
                      suggestions: filtered.map((col, i) => ({
                        label:      col,
                        kind:       monaco.languages.CompletionItemKind.Field,
                        insertText: col,
                        sortText:   "00_" + String(i).padStart(3, "0"),
                        detail:     "SHARED COLUMN",
                        range,
                      })),
                    };
                  }
                }
              }
            }
          }

          // ── Grammar-driven keyword & kind-aware expectations ─────────────
          // The recursive-descent grammar (internal/sqlgrammar, via ExpectedAt)
          // reports the keywords and object kinds valid right after the cursor
          // for modelled statements — e.g. ROLE/USER after `GRANT ROLE r TO `,
          // `role` after `GRANT ROLE `, `user` after `TO USER `, or the object
          // kind named by `ON <object_type>`.
          const grammarKeywords: string[] = ctx?.grammarExpected?.keywords ?? [];
          const grammarKinds: string[] = ctx?.grammarExpected?.kinds ?? [];
          const namedKinds = extractNamedKinds(grammarKinds);
          const grammarKwSet = new Set(grammarKeywords.map((k) => k.toUpperCase()));
          const grammarKeywordSuggestions = grammarKeywords.map((kw) => ({
            label:      kw,
            kind:       monaco.languages.CompletionItemKind.Keyword,
            insertText: kw,
            sortText:   "00_grm_" + kw,
            detail:     "Expected here",
            range,
          }));

          const variableSuggestions = buildVariableSuggestions(declaredVars, needsColon, range, monaco);

          // When the grammar reports specific object kinds (role, user, database
          // role, share, warehouse, table, …), offer only the matching catalog
          // entries alongside any valid grammar keywords (and scripting vars) so
          // access-management slots stay free of generic keyword/table clutter.
          const currentStmtText = ctx?.currentStmt ?? textToCursor;
          if (namedKinds.length > 0) {
            const tabSess = sessionForModel(model);
            const activeDb = ctx?.useContext?.database || tabSess.database || "";
            const activeSchema = ctx?.useContext?.schema || tabSess.schema || "";
            const needKind = (k: string) => namedKinds.includes(k);
            const needsSchemaObj = namedKinds.some((k) => SCHEMA_SCOPED_COMPLETION_KINDS.has(k));

            const [
              roles,
              users,
              shares,
              warehouses,
              computePools,
              integrations,
              securityIntegrations,
              externalVolumes,
              databaseRoles,
            ] = schemaAutocompleteEnabled
              ? await Promise.all([
                  needKind("role") ? getCachedRoles(isUseRoleStatement(currentStmtText)) : Promise.resolve([]),
                  needKind("user") ? getCachedUsers() : Promise.resolve([]),
                  needKind("share") ? getCachedShares() : Promise.resolve([]),
                  needKind("warehouse") ? getCachedWarehouses() : Promise.resolve([]),
                  needKind("compute pool") ? getCachedComputePools() : Promise.resolve([]),
                  needKind("integration") ? getCachedIntegrations() : Promise.resolve([]),
                  needKind("security integration") ? getCachedSecurityIntegrations() : Promise.resolve([]),
                  needKind("external volume") ? getCachedExternalVolumes() : Promise.resolve([]),
                  needKind("database role") && activeDb ? getCachedDatabaseRoles(activeDb) : Promise.resolve([]),
                  (needKind("schema") || needsSchemaObj) && activeDb
                    ? ensureDatabaseSchemasLoaded(activeDb)
                    : Promise.resolve(),
                  needsSchemaObj && activeDb && activeSchema
                    ? ensureSchemaObjectsLoaded(activeDb, activeSchema, true)
                    : Promise.resolve(),
                ])
              : [[], [], [], [], [], [], [], [], []];

            const latestStore = useObjectStore.getState();
            const drafts = schemaAutocompleteEnabled
              ? buildKindCompletionDrafts(namedKinds, {
                  roles,
                  users,
                  shares,
                  warehouses,
                  computePools,
                  integrations,
                  securityIntegrations,
                  externalVolumes,
                  databaseRoles,
                  activeDb,
                  activeSchema,
                  databases: latestStore.databases,
                  schemas: latestStore.schemas,
                  objects: latestStore.objects,
                })
              : [];

            const kindSuggestions = drafts.map((d) => ({
              label:      d.label,
              kind:       draftToMonacoKind(monaco, d),
              insertText: d.insertText,
              sortText:   d.sortText,
              detail:     d.detail,
              range,
            }));

            // When a table slot is active (e.g. `FROM |` / `JOIN |`), also offer
            // local CTEs and in-editor `CREATE TABLE` definitions ahead of catalog items.
            const localTableSuggestions: any[] = [];
            if (needKind("table")) {
              const seenLocal = new Set<string>(drafts.map((d) => UC(d.label)));
              for (const cte of ctxCTEColumns) {
                if (!seenLocal.has(UC(cte.name))) {
                  seenLocal.add(UC(cte.name));
                  localTableSuggestions.push({
                    label:      cte.name,
                    kind:       monaco.languages.CompletionItemKind.Struct,
                    insertText: quoteIfNec(cte.name),
                    sortText:   "00_cte_" + cte.name,
                    detail:     "CTE",
                    range,
                  });
                }
              }
              for (const tbl of (ctx?.inEditorTables || [])) {
                if (!seenLocal.has(UC(tbl.name))) {
                  seenLocal.add(UC(tbl.name));
                  localTableSuggestions.push({
                    label:      tbl.name,
                    kind:       monaco.languages.CompletionItemKind.Class,
                    insertText: quoteIfNec(tbl.name),
                    sortText:   "00_ineditor_" + tbl.name,
                    detail:     "TABLE (in-editor)",
                    range,
                  });
                }
              }
            }

            return {
              suggestions: [
                ...localTableSuggestions,
                ...kindSuggestions,
                ...grammarKeywordSuggestions,
                ...variableSuggestions,
              ],
            };
          }

          // Pure keyword slots inside access-management or DESCRIBE statements
          // (e.g. `GRANT ROLE SYSADMIN TO |` → ROLE / USER, `desc |` → object
          // kinds, `desc table xyz |` → TYPE): return only the grammar-expected
          // keywords (+ scripting vars) so the dropdown isn't flooded with
          // unrelated SQL keywords or tables.
          if (grammarKeywordSuggestions.length > 0 && isKindFocusedStatement(currentStmtText)) {
            return {
              suggestions: [
                ...grammarKeywordSuggestions,
                ...variableSuggestions,
              ],
            };
          }

          const keywordSuggestions = snowflakeKeywordsArray
            .filter((kw) => !grammarKwSet.has(kw.toUpperCase()))
            .map((kw) => ({
              label:      kw,
              kind:       monaco.languages.CompletionItemKind.Keyword,
              insertText: kw,
              sortText:   "08_" + kw,
              range,
            }));

          const dbSuggestions = databases.map((db) => ({
            label:      db,
            kind:       monaco.languages.CompletionItemKind.Module,
            insertText: quoteIfNec(db),
            sortText:   "05_" + db,
            detail:     "DATABASE",
            range,
          }));

          const schemaSuggestions = schemas.map((s) => ({
            label:      s.name,
            kind:       monaco.languages.CompletionItemKind.Module,
            insertText: quoteIfNec(s.name),
            sortText:   "04_" + s.name,
            detail:     `SCHEMA · ${s.db}`,
            range,
          }));

          const objectSuggestions = objects.map((o) => ({
            label:      o.name,
            kind:       monacoKind(monaco, o.kind),
            insertText: quoteIfNec(o.name),
            sortText:   "03_" + o.name,
            detail:     `${o.kind} · ${o.db}.${o.schema}`,
            range,
          }));

          const contextColSuggestions: any[] = [];
          let fetchPending = false;

          if (schemaAutocompleteEnabled) {
          const seenColKeys = new Set<string>();

          // Use backend-resolved refs directly (already qualified via store/UseContext/session)
          const refsToFetch: {db: string, schema: string, name: string}[] = [];
          for (const ref of (ctx?.resolvedRefs || [])) {
            // Skip CTE names — their columns are added below
            if (cteColMap.has(UC(ref.name)) && !ref.db && !ref.schema) continue;
            // Skip the ref whose name is the token currently being typed: it's a
            // half-finished table name (FROM MY_T…), so DESCRIBE-ing it fires a failing
            // Snowflake query on every keystroke. Its columns get fetched once the name
            // is complete and the cursor moves off it.
            if (word.word && UC(ref.name) === UC(word.word)) continue;
            refsToFetch.push({ db: ref.db, schema: ref.schema, name: ref.name });
          }

          // Add in-editor CREATE TABLE column suggestions (only for tables referenced in current stmt)
          const referencedTableNames = new Set((ctx?.resolvedRefs || []).map((r: any) => UC(r.name)));
          for (const tbl of (ctx?.inEditorTables || [])) {
            if (!referencedTableNames.has(UC(tbl.name))) continue;
            for (const col of tbl.cols ?? []) {
              const colName = col.name || (col as any);
              if (!seenColKeys.has(UC(colName))) {
                seenColKeys.add(UC(colName));
                contextColSuggestions.push({
                  label:      colName,
                  kind:       monaco.languages.CompletionItemKind.Field,
                  insertText: quoteIfNec(colName),
                  sortText:   "02_" + colName,
                  detail:     `COLUMN (in-editor) · ${tbl.name}`,
                  range,
                });
              }
            }
          }

          // Add CTE column suggestions
          for (const [cteName, cols] of cteColMap) {
            for (const col of cols) {
              const colName = col.name || (col as any);
              if (!seenColKeys.has(UC(colName))) {
                seenColKeys.add(UC(colName));
                contextColSuggestions.push({
                  label:      colName,
                  kind:       monaco.languages.CompletionItemKind.Field,
                  insertText: quoteIfNec(colName),
                  sortText:   "02_" + colName,
                  detail:     `COLUMN (CTE) · ${cteName}`,
                  range,
                });
              }
            }
          }

          for (const ref of refsToFetch) {
            const cacheKey = `${UC(ref.db)}\0${UC(ref.schema)}\0${UC(ref.name)}`;
            if (columnCache.has(cacheKey)) {
              for (const col of columnCache.get(cacheKey)!) {
                if (!seenColKeys.has(UC(col))) {
                  seenColKeys.add(UC(col));
                  contextColSuggestions.push({
                    label:      col,
                    kind:       monaco.languages.CompletionItemKind.Field,
                    insertText: quoteIfNec(col),
                    sortText:   "02_" + col,
                    detail:     `COLUMN · ${ref.name}`,
                    range,
                  });
                }
              }
            } else {
              getColumns(ref.db, ref.schema, ref.name);
              fetchPending = true;
            }
          }
          } // end schemaAutocompleteEnabled (context columns)

          let fnSuggestions: any[] = [];
          {
            const fns = await fnSuggestionsPromise;
            if (fns) {
              fnSuggestions = fns.map((fn) => ({
                label:            fn.functionName,
                kind:             monaco.languages.CompletionItemKind.Function,
                detail:           fn.functionType === "UDF" ? "User-defined function" : "Built-in function",
                documentation:    fn.description || fn.functionSignature,
                insertText:       fn.functionName,
                filterText:       fn.functionName,
                sortText:         fn.functionType === "UDF" ? "06_" + fn.functionName : "07_" + fn.functionName,
                range,
              }));
            }
          }

          return {
            suggestions: [
              ...grammarKeywordSuggestions,
              ...variableSuggestions,
              ...contextColSuggestions,
              ...keywordSuggestions,
              ...(schemaAutocompleteEnabled ? dbSuggestions      : []),
              ...(schemaAutocompleteEnabled ? schemaSuggestions  : []),
              ...(schemaAutocompleteEnabled ? objectSuggestions  : []),
              ...fnSuggestions,
            ],
            incomplete: fetchPending,
          };
        },
      });
    }

    // ── Quick-Fix CodeActionProvider ──────────────────────────────────────────
    if (codeActionProviderDisposable) {
      codeActionProviderDisposable.dispose();
      codeActionProviderDisposable = null;
    }
    codeActionProviderDisposable = monaco.languages.registerCodeActionProvider("sql", {
      provideCodeActions(_model: any, _range: any, context: any) {
        const actions: any[] = [];
        for (const marker of context.markers ?? []) {
          if (!marker.code) continue;
          let payload: any;
          try {
            payload = typeof marker.code === "string" ? JSON.parse(marker.code) : marker.code;
          } catch { continue; }
          if (typeof payload.kind !== "string" || !payload.kind.startsWith("qualify-") || !payload.suggestions) continue;
          for (const suggestion of payload.suggestions) {
            actions.push({
              title: `Qualify as ${suggestion}`,
              kind: "quickfix",
              diagnostics: [marker],
              edit: {
                edits: [{
                  resource: _model.uri,
                  textEdit: {
                    range: {
                      startLineNumber: marker.startLineNumber,
                      startColumn: marker.startColumn,
                      endLineNumber: marker.endLineNumber,
                      endColumn: marker.endColumn,
                    },
                    text: suggestion,
                  },
                  versionId: undefined,
                }],
              },
            });
          }
        }
        return { actions, dispose() {} };
      },
    });

    if (hoverProviderDisposable) {
      hoverProviderDisposable.dispose();
      hoverProviderDisposable = null;
    }

    // ── Cmd/Ctrl-hover: DDL + link affordance ───────────────────────────────────
    // Plain hover over an object shows a lightweight identity tooltip (kind + name).
    // Holding the platform modifier upgrades it: the identifier is underlined (link
    // styling) and its full DDL is fetched and shown — no click needed. Driven by
    // mouse move + modifier key down/up so it reacts even without moving the mouse.
    const cmdLinkDecos = editor.createDecorationsCollection([]);
    let cmdLinkKey: string | null = null;
    let cmdModHeld = false;
    let lastSqlMousePos: any = null;
    // Model version when lastSqlMousePos was recorded. SQL tabs swap the shared
    // editor's value (same model, no onMouseLeave on Ctrl+Tab), so a stale position
    // must be treated as belonging to a different document once the version moves.
    let lastSqlMouseVersion: number | null = null;
    const posIsStale = () => {
      const m = editor.getModel();
      return !m || lastSqlMouseVersion === null || m.getVersionId() !== lastSqlMouseVersion;
    };
    const clearCmdLink = () => { if (cmdLinkKey) { cmdLinkDecos.clear(); cmdLinkKey = null; } };

    // A single mouse-move drives both the unthrottled cmd-link path and the
    // debounced hover pipeline, each of which needs the identifier under the
    // cursor. Memoize the last lookup so the IPC call runs once. The input is
    // the WHOLE document (that is how the backend sees block comments and
    // dollar-quoted bodies opened on an earlier line, #920), so the key carries
    // the model version — an edit invalidates it.
    let identCacheKey = "";
    let identCachePromise: Promise<IdentPart[] | null> | null = null;
    const identifierAt = (pos: any): Promise<IdentPart[] | null> => {
      const m = editor.getModel();
      if (!m || !pos) return Promise.resolve(null);
      const key = `${m.getVersionId()}\0${pos.lineNumber}\0${pos.column}`;
      if (key !== identCacheKey || !identCachePromise) {
        identCacheKey = key;
        identCachePromise = GetIdentifierAtColumn(m.getValue(), pos.lineNumber, pos.column);
      }
      return identCachePromise;
    };
    // ponytail: the whole document crosses the bridge once per hovered cell.
    // Hand the backend a document id + cached text if that ever shows up in a
    // profile on a very large script.

    // The part texts alone — what the alias/column/function paths compare on.
    const partTexts = (parts: IdentPart[] | null): string[] | null =>
      parts && parts.length > 0 ? parts.map((p) => p.text) : null;

    // The script's own USE DATABASE/SCHEMA in effect at a hover position, memoized
    // per (model version, line): the context only changes at statement boundaries,
    // so re-asking per column would cost an IPC per pixel of mouse travel. The
    // offset asked about is the line's first column, which is what the key means.
    // ponytail: a line holding two statements (`USE SCHEMA X; SELECT …`) is read at
    // its start for the whole line — key on the exact offset if that ever matters.
    let useCtxKey = "";
    let useCtxPromise: Promise<{ database: string; schema: string } | null> | null = null;
    const useContextAt = (pos: any): Promise<{ database: string; schema: string } | null> => {
      const m = editor.getModel();
      if (!m || !pos) return Promise.resolve(null);
      const key = `${m.getVersionId()}\0${pos.lineNumber}`;
      if (key !== useCtxKey || !useCtxPromise) {
        useCtxKey = key;
        useCtxPromise = GetUseContextAt(m.getValue(), m.getOffsetAt({ lineNumber: pos.lineNumber, column: 1 } as any))
          .then((c: any) => c ?? null).catch(() => null);
      }
      return useCtxPromise;
    };

    // Screen coords for a tooltip of height `h` anchored at editor position `pos`,
    // or null if the position isn't currently laid out. Shared by every hover tooltip.
    const positionTooltip = (pos: any, h: number): { x: number; y: number } | null => {
      const editorRect = editor.getDomNode()?.getBoundingClientRect();
      const scrolledPos = editor.getScrolledVisiblePosition(pos);
      if (!scrolledPos || !editorRect) return null;
      const mouseY = currentMouseYRef.current;
      const fitsBelow = mouseY + 24 + h <= window.innerHeight;
      return {
        x: Math.min(editorRect.left + scrolledPos.left, window.innerWidth - 570),
        y: fitsBelow ? mouseY + 24 : Math.max(0, mouseY - 24 - h),
      };
    };

    // True if a thaw-sql diagnostic marker overlaps `pos` — diagnostics take
    // precedence over object/DDL tooltips at the same position.
    const markerAt = (pos: any): boolean => {
      const m = editor.getModel();
      if (!m) return false;
      return monaco.editor.getModelMarkers({ owner: "thaw-sql", resource: m.uri }).some((mk: any) =>
        pos.lineNumber >= mk.startLineNumber && pos.lineNumber <= mk.endLineNumber &&
        pos.column    >= mk.startColumn      && pos.column    <= mk.endColumn);
    };

    // Line content at pos, or null if pos is out of range — lastSqlMousePos can be
    // stale after a tab switch (Ctrl+Tab fires no onMouseLeave) and point past the
    // new, shorter document; getLineContent throws for an out-of-range line.
    const lineContentAt = (m: any, pos: any): string | null =>
      (pos && pos.lineNumber >= 1 && pos.lineNumber <= m.getLineCount())
        ? m.getLineContent(pos.lineNumber) : null;

    // Does `parts` resolve to `alias.column` (first segment is a table alias in the
    // buffer)? Returns the aliased table if so. Callers must NOT fall through to
    // resolveStoreObject on a hit — invariant: a resolved alias short-circuits to
    // the column path only, never object resolution. Only 2-part idents can alias.
    // Resolve the buffer's table refs, memoized per (model version, session db/schema)
    // so the unthrottled cmd-link path and the debounced hover pipeline share one
    // full-buffer parse+resolve per hover instead of two (mirrors identifierAt).
    let aliasRefsKey = "";
    let aliasRefsPromise: Promise<any[]> | null = null;
    const resolveAliasRefs = (): Promise<any[]> => {
      const model = editor.getModel();
      const sess = editorSession(); // per-tab session so split panes resolve alias refs against their own db/schema (#717)
      const key = `${model?.getVersionId() ?? 0}\0${sess.database}\0${sess.schema}`;
      if (key !== aliasRefsKey || !aliasRefsPromise) {
        aliasRefsKey = key;
        const objects = useObjectStore.getState().objects;
        const text = model?.getValue() ?? "";
        aliasRefsPromise = (async () => {
          const rawRefs = await ParseJoinTableRefs(text);
          return (await ResolveTableRefs((rawRefs || []) as any[], objects.map(o => ({ db: o.db, schema: o.schema, name: o.name, kind: o.kind })) as any, { database: "", schema: "" } as any, { database: sess.database, schema: sess.schema } as any)) ?? [];
        })();
      }
      return aliasRefsPromise;
    };
    const matchTableAlias = async (
      parts: string[] | null,
    ): Promise<{ db: string; schema: string; name: string } | null> => {
      if (!parts || parts.length !== 2) return null;
      const resolved = await resolveAliasRefs();
      const m = resolved.find((r) => r.alias.toUpperCase() === parts[0].toUpperCase());
      return m ? { db: m.db, schema: m.schema, name: m.name } : null;
    };

    let expectedKindsKey = "";
    let expectedKindsPromise: Promise<string[]> | null = null;
    const expectedKindsAt = (pos: any): Promise<string[]> => {
      const m = editor.getModel();
      if (!m || !pos) return Promise.resolve([]);
      const key = `${m.getVersionId()}\0${pos.lineNumber}\0${pos.column}`;
      if (key !== expectedKindsKey || !expectedKindsPromise) {
        expectedKindsKey = key;
        expectedKindsPromise = GetExpectedKindsAtPosition(m.getValue(), pos.lineNumber, pos.column)
          .then((ks: any) => (Array.isArray(ks) ? ks : [])).catch(() => []);
      }
      return expectedKindsPromise;
    };

    // Position and render the overlay for a resolved store object. withDdl=false →
    // header-only identity tooltip. withDdl=true → fetch (cached) DDL and show it;
    // kinds GET_DDL can't render, or a failed/empty fetch, fall back to identity so
    // the user still sees kind+name (failures aren't cached, so a re-hover retries).
    // Returns true iff the full DDL was rendered.
    const showObjectTooltip = async (
      pos: any,
      obj: { db: string; schema: string; kind: string; name: string },
      withDdl: boolean,
    ): Promise<boolean> => {
      let ddl = "";
      if (withDdl && hoverObjectSupportsDdl(obj.kind)) {
        const cacheKey = `${obj.db}\0${obj.schema}\0${obj.kind}\0${obj.name}`;
        const cached = hoverDDLCache.get(cacheKey);
        if (cached && Date.now() - cached.ts < DDL_CACHE_TTL) {
          ddl = cached.ddl;
        } else {
          try {
            if (obj.kind === "USER") {
              ddl = await GetUserDDL(obj.name);
            } else if (obj.kind === "DATABASE") {
              ddl = await GetObjectDDL("", "", "DATABASE", obj.name, "");
            } else if (obj.kind === "SCHEMA") {
              ddl = await GetObjectDDL(obj.db, "", "SCHEMA", obj.name, "");
            } else {
              ddl = await GetObjectDDL(obj.db, obj.schema, obj.kind, obj.name, "");
            }
            hoverDDLCache.set(cacheKey, { ddl, ts: Date.now() });
          } catch (e) {
            ddl = "";   // fall through to identity; don't cache the failure
            // Stale store entry (dropped elsewhere since the sidebar listed it):
            // evict it so the underline stops coming back and we never re-fire the
            // doomed GET_DDL. Other errors keep the "re-hover retries" behaviour. (#918)
            if (/does not exist or not authorized/i.test(String(e))) {
              if (obj.db && obj.schema) {
                useObjectStore.getState().removeObject(obj.db, obj.schema, obj.name, obj.kind);
              }
              clearCmdLink();
            }
          }
        }
      }
      if (isEditorMouseDown) return false;
      const coords = positionTooltip(pos, ddl ? 320 : 40);
      if (!coords) return false;
      if (hoverHideTimerRef.current) { clearTimeout(hoverHideTimerRef.current); hoverHideTimerRef.current = null; }
      setDdlHover({ ddl, kind: obj.kind, db: obj.db, schema: obj.schema, name: obj.name, x: coords.x, y: coords.y });
      return ddl !== "";
    };

    // Underline the object identifier under the cursor while the modifier is held —
    // only for kinds whose DDL can actually be shown (don't promise what we can't render).
    const evaluateCmdLink = (pos: any) => {
      const m = editor.getModel();
      if (isEditorMouseDown || !cmdModHeld || !pos || !m || m.getLanguageId() !== "sql" ||
          !useFeatureFlagsStore.getState().flags.ddlHoverTooltips) { clearCmdLink(); return; }
      // Position recorded against a since-swapped document (tab switch) → not ours.
      if (posIsStale()) { clearCmdLink(); return; }
      // A diagnostic marker wins at this position (matches the hover flows), so
      // don't offer a "hold-for-DDL" underline where only the marker will show.
      if (markerAt(pos)) { clearCmdLink(); return; }
      const line = lineContentAt(m, pos);
      if (line === null) { clearCmdLink(); return; }
      const rng = identifierRangeAt(line, pos.column - 1);
      if (!rng) { clearCmdLink(); return; }
      const key = `${pos.lineNumber}:${rng.start}:${rng.end}`;
      if (key === cmdLinkKey) return;
      cmdLinkKey = key;   // claim synchronously; the async result fills or reverts it
      void (async () => {
        const idParts = await identifierAt(pos);
        const parts = partTexts(idParts);
        // alias.column is not a linkable object — don't underline it (match the hover flow).
        if (await matchTableAlias(parts)) { if (cmdLinkKey === key) { cmdLinkDecos.clear(); cmdLinkKey = null; } return; }
        const [useCtx, prefKinds] = idParts && parts
          ? await Promise.all([useContextAt(pos), expectedKindsAt(pos)])
          : [null, []];
        const obj = idParts && parts ? await resolveStoreObject(idParts, editorSession(), useCtx, prefKinds) : null;
        if (cmdLinkKey !== key) return;   // superseded by a newer identifier
        if (!obj || !cmdModHeld || !hoverObjectSupportsDdl(obj.kind)) { cmdLinkDecos.clear(); cmdLinkKey = null; return; }
        cmdLinkDecos.set([{
          range: new monaco.Range(pos.lineNumber, rng.start, pos.lineNumber, rng.end),
          options: { inlineClassName: "cmd-link" },
        }]);
      })();
    };

    // Modifier pressed while already hovering an object (no mouse move) → upgrade the
    // identity tooltip to its DDL at the last known position.
    const showDdlAtLastPos = () => {
      const pos = lastSqlMousePos;
      const m = editor.getModel();
      if (isEditorMouseDown || !pos || !m || m.getLanguageId() !== "sql" ||
          !useFeatureFlagsStore.getState().flags.ddlHoverTooltips) return;
      if (posIsStale()) return;    // pos belongs to a since-swapped document (tab switch)
      if (markerAt(pos)) return;   // diagnostic marker wins at this position (match mouse-move flow)
      // Stale pos past a shorter (tab-switched) document.
      if (lineContentAt(m, pos) === null) return;
      const posLine = pos.lineNumber, posCol = pos.column;
      void (async () => {
        const idParts = await identifierAt(pos);
        const parts = partTexts(idParts);
        // alias.column short-circuits to the column path — never object DDL (match hover flow).
        if (await matchTableAlias(parts)) return;
        const [useCtx, prefKinds] = idParts && parts
          ? await Promise.all([useContextAt(pos), expectedKindsAt(pos)])
          : [null, []];
        const obj = idParts && parts ? await resolveStoreObject(idParts, editorSession(), useCtx, prefKinds) : null;
        // Bail if the modifier was released or the mouse moved off this position
        // mid-await. Compare line/column, not object identity — Monaco hands out a
        // fresh Position on every move even for stationary sub-pixel jitter.
        if (!obj || !cmdModHeld || !lastSqlMousePos ||
            lastSqlMousePos.lineNumber !== posLine || lastSqlMousePos.column !== posCol) return;
        if (hoverTimerRef.current) { clearTimeout(hoverTimerRef.current); hoverTimerRef.current = null; }
        const shown = await showObjectTooltip(pos, obj, true);
        // Gate the cache-bust on DDL-capable kinds (match the main hover path) — an
        // unsupported kind always returns false and shouldn't force a re-hover.
        if (hoverObjectSupportsDdl(obj.kind) && !shown) lastHoverWordRef.current = null;
      })();
    };

    const onModChange = (held: boolean) => {
      if (held === cmdModHeld) return;
      cmdModHeld = held;
      evaluateCmdLink(lastSqlMousePos);
      if (held) showDdlAtLastPos();
    };
    // Monaco's editor.onKeyDown/onKeyUp only fire while the hidden textarea has DOM
    // focus, but hovering never focuses the editor — so "press Cmd/Ctrl while
    // stationary over an object" would do nothing until the user clicked in first.
    // Listen at the document level (capture) instead; the downstream handlers gate
    // on lastSqlMousePos, so only the editor the mouse is actually over reacts.
    // Only the bare Meta/Control key toggles DDL mode — react to its own down/up,
    // not to chords like Cmd+S / Cmd+Enter (whose keydown also carries metaKey and
    // would otherwise pop an uninvited DDL tooltip over the hovered identifier).
    const onDocModKey = (e: KeyboardEvent) => {
      if (e.key !== "Meta" && e.key !== "Control") return;
      onModChange(!!(e.ctrlKey || e.metaKey));
    };
    document.addEventListener("keydown", onDocModKey, true);
    document.addEventListener("keyup", onDocModKey, true);
    editor.onDidDispose(() => {
      document.removeEventListener("keydown", onDocModKey, true);
      document.removeEventListener("keyup", onDocModKey, true);
    });

    editor.onMouseMove((e: any) => {
      currentMouseYRef.current = (e.event as any).posy ?? 0;

      // Never run hover DOM queries or Wails IPCs while a mouse button is held
      // (dragging to select text). Check `buttons` (held-button bitmask), NOT
      // `leftButton` (which is computed from `e.button === 0` and is always true
      // on mousemove).
      const buttonsDown = isEditorMouseDown || ((e.event as any)?.buttons ?? 0) !== 0;

      const model = editor.getModel();
      if (model?.getLanguageId() === "yaml") {
        if (buttonsDown) return;
        if (yamlHoverSetTopRef.current !== null) {
          const dom = editor.getDomNode();
          const hoverEl = (
            dom?.parentElement?.querySelector(".monaco-resizable-hover") ??
            dom?.querySelector(".monaco-resizable-hover") ??
            document.querySelector(".monaco-resizable-hover")
          ) as HTMLElement | null;

          const currentStyleTop = hoverEl ? (parseFloat(hoverEl.style.top) || 0) : null;
          if (currentStyleTop !== null && Math.abs(currentStyleTop - yamlHoverSetTopRef.current) < 5) {
            return;
          }
          yamlHoverSetTopRef.current = null;
        }

        if (yamlHoverAdjustTimerRef.current) clearTimeout(yamlHoverAdjustTimerRef.current);

        const tryAdjust = (attemptsLeft: number) => {
          const dom = editor.getDomNode();
          const hoverEl = (
            dom?.parentElement?.querySelector(".monaco-resizable-hover") ??
            dom?.querySelector(".monaco-resizable-hover") ??
            document.querySelector(".monaco-resizable-hover")
          ) as HTMLElement | null;

          const isVisible = hoverEl
            && hoverEl.style.display !== "none"
            && parseFloat(hoverEl.style.top) >= -500;

          if (!isVisible || !hoverEl) {
            if (attemptsLeft > 0)
              yamlHoverAdjustTimerRef.current = setTimeout(() => tryAdjust(attemptsLeft - 1), 50);
            return;
          }

          const rect = hoverEl.getBoundingClientRect();
          if (rect.width === 0 || rect.height === 0) {
            if (attemptsLeft > 0)
              yamlHoverAdjustTimerRef.current = setTimeout(() => tryAdjust(attemptsLeft - 1), 50);
            return;
          }

          const mouseY = currentMouseYRef.current;
          const CLEAR = 24;
          const desiredTop = mouseY + CLEAR + rect.height <= window.innerHeight
            ? mouseY + CLEAR
            : Math.max(0, mouseY - CLEAR - rect.height);
          if (Math.abs(rect.top - desiredTop) < 2) {
            yamlHoverSetTopRef.current = parseFloat(hoverEl.style.top) || 0;
            return;
          }
          const styleTop = parseFloat(hoverEl.style.top) || 0;
          const newStyleTop = styleTop + (desiredTop - rect.top);
          hoverEl.style.top = `${newStyleTop}px`;
          yamlHoverSetTopRef.current = newStyleTop;
        };

        yamlHoverAdjustTimerRef.current = setTimeout(() => tryAdjust(12), 50);
        return;
      }

      if (model && model.getLanguageId() !== "sql") return;

      lastSqlMousePos = e.target?.position ?? null;
      lastSqlMouseVersion = model?.getVersionId() ?? null;

      if (buttonsDown) {
        if (hoverTimerRef.current) { clearTimeout(hoverTimerRef.current); hoverTimerRef.current = null; }
        clearCmdLink();
        return;
      }

      cmdModHeld = !!((e.event as any)?.ctrlKey || (e.event as any)?.metaKey);
      evaluateCmdLink(lastSqlMousePos);

      if (!useFeatureFlagsStore.getState().flags.ddlHoverTooltips) {
        if (hoverTimerRef.current) { clearTimeout(hoverTimerRef.current); hoverTimerRef.current = null; }
        scheduleHide();
        return;
      }

      // Cheap synchronous hit-test on raw mouse-move (ZERO IPCs while sweeping
      // across the editor). The authoritative full-document tokenization
      // (`identifierAt` → `GetIdentifierAtColumn`, #920) runs only after the
      // 200 ms hover pause below.
      const pos = e.target?.position;
      const diagMarkerAtPos = (pos && model)
        ? (monaco.editor.getModelMarkers({ owner: "thaw-sql", resource: model.uri }).find((m: any) =>
            pos.lineNumber >= m.startLineNumber && pos.lineNumber <= m.endLineNumber &&
            pos.column    >= m.startColumn      && pos.column    <= m.endColumn,
          ) ?? null)
        : null;
      const lineText = (pos && model) ? lineContentAt(model, pos) : null;
      const identRng = (pos && lineText !== null) ? identifierRangeAt(lineText, pos.column - 1) : null;

      if (!identRng && !diagMarkerAtPos) {
        lastHoverWordRef.current = null;
        if (hoverTimerRef.current) { clearTimeout(hoverTimerRef.current); hoverTimerRef.current = null; }
        if (!isOnTooltipRef.current) scheduleHide();
        return;
      }

      cancelHide();
      currentHoverPosRef.current = pos;

      // Key on the diagnostic marker (which takes precedence) or the hovered
      // identifier's line:start:end span so moving across characters of the same
      // word does not reset the 200 ms timer or re-fire IPCs.
      const wordKey = diagMarkerAtPos
        ? `marker:${diagMarkerAtPos.startLineNumber}:${diagMarkerAtPos.startColumn}`
        : `${pos.lineNumber}:${identRng!.start}:${identRng!.end}`;
      if (wordKey === lastHoverWordRef.current) return;
      lastHoverWordRef.current = wordKey;

      if (hoverTimerRef.current) clearTimeout(hoverTimerRef.current);

      hoverTimerRef.current = setTimeout(async () => {
        if (lastHoverWordRef.current !== wordKey || isEditorMouseDown) return;
        const hoverPos = currentHoverPosRef.current;
        if (!hoverPos) return;

        const mModel = editor.getModel();
        if (!mModel) return;

        // ── Syntax / validation markers (plain message, no IPC needed) ────
        const diagMarker = monaco.editor.getModelMarkers({ owner: "thaw-sql", resource: mModel.uri }).find((m: any) =>
          hoverPos.lineNumber >= m.startLineNumber && hoverPos.lineNumber <= m.endLineNumber &&
          hoverPos.column    >= m.startColumn      && hoverPos.column    <= m.endColumn,
        );
        if (diagMarker) {
          const coords = positionTooltip(hoverPos, 80);
          if (coords) {
            if (hoverHideTimerRef.current) { clearTimeout(hoverHideTimerRef.current); hoverHideTimerRef.current = null; }
            setDdlHover({
              kind: diagMarker.severity === 8 ? "ERROR" : "WARNING",
              db: "", schema: "",
              name: diagMarker.message,
              ddl: "",
              x: coords.x, y: coords.y,
            });
          }
          return;
        }

        // Authoritative tokenizer-based identifier lookup (#920): excludes
        // comments, string literals, and non-scripting dollar-quoted bodies.
        const idParts = await identifierAt(hoverPos);
        if (lastHoverWordRef.current !== wordKey || isEditorMouseDown) return;
        const parts = partTexts(idParts);
        if (!parts || parts.length === 0) {
          if (!isOnTooltipRef.current) scheduleHide();
          return;
        }

        if (parts.length === 2) {
          const matchedTable = await matchTableAlias(parts);
          if (lastHoverWordRef.current !== wordKey || isEditorMouseDown) return;
          if (matchedTable) {
            const cacheKey = `${UC(matchedTable.db)}\0${UC(matchedTable.schema)}\0${UC(matchedTable.name)}`;
            const cols = colInfoCache.get(cacheKey);
            const col = cols?.find((c) => c.name.toUpperCase() === parts[1].toUpperCase());
            const coords = col ? positionTooltip(hoverPos, 320) : null;
            if (col && coords) {
              if (hoverHideTimerRef.current) { clearTimeout(hoverHideTimerRef.current); hoverHideTimerRef.current = null; }
              setDdlHover({
                kind: "COLUMN",
                db: matchedTable.db,
                schema: matchedTable.schema,
                name: `${matchedTable.name}.${col.name}`,
                ddl: col.dataType,
                x: coords.x, y: coords.y,
              });
            } else {
              // Resolved alias but column not (yet) known — clear any stale tooltip.
              setDdlHover(null);
            }
            // parts[0] is a resolved table alias — this is alias.column, not
            // schema.object. Stop here even when the column isn't in the (possibly
            // unwarmed) cache, so we don't false-match an object named parts[1] in a
            // schema literally named like the alias.
            return;
          }
        }

        // Any object in the store (any kind) or grammar-identified account/db/schema
        // object. Plain hover → identity tooltip (kind + name); with the modifier
        // held → full DDL when supported. No click needed.
        const [useCtx, prefKinds] = idParts
          ? await Promise.all([useContextAt(hoverPos), expectedKindsAt(hoverPos)])
          : [null, []];
        const obj = idParts ? await resolveStoreObject(idParts, editorSession(), useCtx, prefKinds) : null;
        if (lastHoverWordRef.current !== wordKey || isEditorMouseDown) return;
        if (obj) {
          const shown = await showObjectTooltip(hoverPos, obj, cmdModHeld);
          // Modifier held over a DDL-capable kind but the fetch failed → unpin the
          // word so jittering the mouse re-runs the fetch instead of deduping out.
          if (cmdModHeld && hoverObjectSupportsDdl(obj.kind) && !shown) lastHoverWordRef.current = null;
          return;
        }

        // 1-part fallback: function / UDF signature tooltip.
        if (parts.length === 1) {
          try {
            // Prevent keywords (REPLACE, LEFT, RIGHT) from showing function tooltips
            // when they are being used as SQL keywords rather than function calls.
            const liveModel = editor.getModel();
            const liveLine = liveModel ? lineContentAt(liveModel, hoverPos) : null;
            const wordInfo = liveModel && liveLine !== null ? liveModel.getWordAtPosition(hoverPos) : null;
            if (wordInfo && liveLine !== null) {
              const textAfterWord = liveLine.substring(wordInfo.endColumn - 1);
              const isFollowedByParen = /^\s*\(/.test(textAfterWord || "");

              // Snowflake has a few parameterless context functions that don't need parentheses
              const upperWord = parts[0].toUpperCase();
              const isContextFn = upperWord.startsWith("CURRENT_") || upperWord === "LOCALTIMESTAMP";

              if (!isFollowedByParen && !isContextFn) {
                setDdlHover(null);
                return;
              }
            }
            const fns = await GetFunctionTooltip(parts[0]);
            if (lastHoverWordRef.current !== wordKey || isEditorMouseDown) return;
            if (fns && fns.length > 0) {
              const sigs = fns.map((fn: any) => fn.functionSignature).join("\n");
              const desc = fns.find((fn: any) => fn.description)?.description ?? "";
              const fnDdl = desc ? `${sigs}\n\n${desc}` : sigs;
              const fnKind = fns[0].functionType === "UDF" ? "UDF" : "FUNCTION";
              const coords = positionTooltip(hoverPos, 320);
              if (coords) {
                if (hoverHideTimerRef.current) { clearTimeout(hoverHideTimerRef.current); hoverHideTimerRef.current = null; }
                setDdlHover({ ddl: fnDdl, kind: fnKind, db: "", schema: "", name: parts[0].toUpperCase(), x: coords.x, y: coords.y });
              }
            } else {
              setDdlHover(null);
            }
          } catch { setDdlHover(null); }
          return;
        }

        setDdlHover(null);
      }, 200);
    });

    editor.onMouseLeave(() => {
      lastHoverWordRef.current = null;
      yamlHoverSetTopRef.current = null;
      cmdModHeld = false;
      lastSqlMousePos = null;
      lastSqlMouseVersion = null;
      clearCmdLink();
      if (hoverTimerRef.current) clearTimeout(hoverTimerRef.current);
      if (!isOnTooltipRef.current) scheduleHide();
    });

    if (!inlineCompletionsDisposable) {
      inlineCompletionsDisposable = monaco.languages.registerInlineCompletionsProvider("sql", {
        provideInlineCompletions: async (model: any, position: any, _ctx: any, token: any) => {
          // Debounce (#762): Monaco calls this on every keystroke, and each call
          // can fire 2–3 Wails IPC round-trips (JOIN ON resolution) plus, with AI
          // completions on, a blocking LLM request. Waiting out a short typing
          // pause and bailing when the request was superseded (Monaco cancels the
          // outstanding token on the next edit) coalesces a burst into a single
          // run and stops in-flight requests from piling up while typing.
          await new Promise((r) => setTimeout(r, 180));
          if (token.isCancellationRequested) return { items: [] };

          const prefixFull = model.getValue().slice(0, model.getOffsetAt(position));

          // Resolve the refs against the object store. The two consumers below want
          // different scopes — the JOIN shortcut completes the half-typed JOIN, so it
          // wants the text up to the cursor; the AI path describes the statement being
          // written, so it wants the whole statement (see below).
          const resolveRefs = async (sql: string): Promise<ResolvedRef[]> => {
            const raw = await ParseJoinTableRefs(sql);
            if (!raw || (raw as any[]).length === 0) return [];
            return (await ResolveTableRefs(raw as any[], useObjectStore.getState().objects.map(o => ({ db: o.db, schema: o.schema, name: o.name, kind: o.kind })) as any, { database: "", schema: "" } as any, sessionForModel(model) as any)) ?? [];
          };

          const lastJoinSeg = (prefixFull.split(/\bJOIN\b/i).pop() ?? "").trim();
          if (lastJoinSeg.length > 0 && !/\b(?:ON|USING)\b/i.test(lastJoinSeg)) {
            const resolved = await resolveRefs(prefixFull);
            if (resolved.length >= 2) {
              const fkEntries = resolved.map((ref) => ({
                db: ref.db, schema: ref.schema, name: ref.name,
                fks: getFKsCached(ref.db, ref.schema, ref.name),
              }));
              const colEntries = resolved.map((ref) => ({
                db: ref.db, schema: ref.schema, name: ref.name,
                cols: colInfoCache.get(colCacheKey(ref.db, ref.schema, ref.name)) ?? [],
              }));
              const conds = await ComputeJoinOnConditions({
                resolvedRefs: resolved as any, fkEntries: fkEntries as any,
                colEntries: colEntries as any, prefix: "ON ",
              } as any);
              if ((conds as any[]).length > 0 && !token.isCancellationRequested) {
                return { items: [{ insertText: (conds as any[])[0].condition }] };
              }
            }
          }

          const prefix = model.getValueInRange({
            startLineNumber: Math.max(1, position.lineNumber - 30),
            startColumn:     1,
            endLineNumber:   position.lineNumber,
            endColumn:       position.column,
          });
          const trimmed = prefix.length > 800 ? prefix.slice(-800) : prefix;
          if (trimmed.trim().length < 3) return { items: [] };
          if (!useFeatureFlagsStore.getState().flags.aiInlineCompletions) return { items: [] };

          // Schema context (#924) is scoped to the *statement* at the cursor, not to
          // `prefixFull`: a worksheet's earlier statements would otherwise burn the
          // budget with unrelated tables — and send their column names to a hosted
          // provider — while `SELECT | FROM orders`, the case that needs columns most,
          // would find none at all because its FROM sits after the cursor.
          // Failing to resolve costs the context, never the completion.
          let schemaTables: unknown[] = [];
          // Skip the resolution entirely when the user has schema context off:
          // the backend drops it anyway, so this is pure latency for them.
          await useAIPrefsStore.getState().ensureLoaded();
          if (useAIPrefsStore.getState().schemaContext) {
            try {
              const stmtSql = await statementTextAtLineOrNone(model.getValue(), position.lineNumber);
              if (stmtSql) {
                schemaTables = aiSchemaTables(await resolveRefs(stmtSql), (key) => colInfoCache.get(key));
              }
            } catch { /* no schema context this keystroke */ }
          }
          // Three IPC round-trips happened since the last check; don't pay for an
          // LLM request the user has already typed past.
          if (token.isCancellationRequested) return { items: [] };

          const suggestion = await GetAISuggestion(trimmed, { tables: schemaTables } as any);
          if (token.isCancellationRequested || !suggestion) return { items: [] };

          return { items: [{ insertText: suggestion }] };
        },
        freeInlineCompletions: () => {},
      });
    }

    if (!signatureHelpDisposable) {
      signatureHelpDisposable = monaco.languages.registerSignatureHelpProvider("sql", {
        signatureHelpTriggerCharacters:   ["(", ","],
        signatureHelpRetriggerCharacters: [","],
        provideSignatureHelp: async (model: any, position: any, _token: any, context: any) => {
          const prefix = model.getValueInRange({
            startLineNumber: 1, startColumn: 1,
            endLineNumber:   position.lineNumber, endColumn: position.column,
          });

          const call = await GetActiveFunctionCall(prefix);
          if (!call) return null;

          let overloads: any[] | null = null;
          try { overloads = await GetFunctionTooltip(call.name); } catch { return null; }
          if (!overloads || overloads.length === 0) return null;

          const sigParamsList = await Promise.all(
            overloads.map((fn: any) => ParseSignatureParams(fn.functionSignature))
          );
          const signatures = overloads.map((fn: any, idx: number) => ({
            label:         fn.functionSignature,
            documentation: fn.description ? { value: fn.description } : undefined,
            parameters:    (sigParamsList[idx] ?? []).map((p) => ({ label: [p.start, p.end] as [number, number] })),
          }));

          let activeSignature = context?.activeSignatureHelp?.activeSignature ?? 0;
          if (!context?.activeSignatureHelp) {
            let best = Infinity;
            signatures.forEach((sig: any, i: number) => {
              const n = sig.parameters.length;
              if (n >= call.paramIndex && n < best) { best = n; activeSignature = i; }
            });
          }

          return {
            value:   { signatures, activeSignature, activeParameter: call.paramIndex },
            dispose: () => {},
          };
        },
      });
    }

    const occurrences = editor.createDecorationsCollection([]);
    let hasOccurrences = false;
    let occTimer: ReturnType<typeof setTimeout> | undefined;

    const clearOccurrences = () => {
      if (hasOccurrences) {
        occurrences.clear();
        hasOccurrences = false;
      }
    };

    const refreshOccurrences = () => {
      clearTimeout(occTimer);
      occTimer = undefined;
      const selection = editor.getSelection();
      const model     = editor.getModel();

      if (!model || !selection || selection.isEmpty() ||
          !isOccurrenceLineSpanEligible(selection.startLineNumber, selection.endLineNumber)) {
        clearOccurrences();
        return;
      }

      const selectedText = model.getValueInRange(selection);

      if (!isOccurrenceTextEligible(selectedText)) {
        clearOccurrences();
        return;
      }

      const matches = model.findMatches(
        selectedText,
        true,
        false,
        true,
        null,
        false,
        OCCURRENCE_MAX_MATCHES,
      );

      const decos = matches
        .filter((m) => !selection.equalsRange(m.range))
        .map((m) => ({
          range: m.range,
          options: {
            inlineClassName: "sql-occurrence-highlight",
            overviewRuler: {
              color: "rgba(173, 214, 255, 0.5)",
              position: monaco.editor.OverviewRulerLane.Center,
            },
          },
        }));

      if (decos.length === 0) {
        clearOccurrences();
      } else {
        occurrences.set(decos);
        hasOccurrences = true;
      }
    };

    // ponytail: defer the setSelectedSql store write (a React re-render) past
    // Monaco's keystroke tick — running it synchronously here drops the first
    // keystroke when typing over a selection (issue #575). Both occurrence
    // highlights and selection sync are debounced while actively dragging so
    // sweeping the cursor stays 60fps, then flushed immediately on mouseup
    // (selection sync still deferred via setTimeout(0) to preserve #575).
    let selectionTimer: ReturnType<typeof setTimeout> | undefined;
    const syncSelectedSql = () => {
      clearTimeout(selectionTimer);
      selectionTimer = undefined;
      const selection = editor.getSelection();
      const selected  = selection && !selection.isEmpty()
        ? editor.getModel()?.getValueInRange(selection) ?? ""
        : "";
      setSelectedSql(selected);
    };

    editor.onDidChangeCursorSelection(() => {
      const selection = editor.getSelection();
      clearTimeout(occTimer);
      if (!selection || selection.isEmpty()) {
        clearOccurrences();
      } else {
        occTimer = setTimeout(refreshOccurrences, isEditorMouseDown ? 120 : 80);
      }

      clearTimeout(selectionTimer);
      selectionTimer = setTimeout(syncSelectedSql, isEditorMouseDown ? 120 : 0);
    });
    editor.onDidBlurEditorText(() => {
      // Flush any pending drag/selection sync when focus leaves the editor (e.g.
      // user clicks the Toolbar Run button right after a selection).
      if (selectionTimer !== undefined) syncSelectedSql();
    });
    editor.onDidDispose(() => {
      clearTimeout(occTimer);
      clearTimeout(selectionTimer);
    });

    // After a mouse drag-select, WKWebView wedges Monaco's hidden-textarea input
    // deduction: the first printable key typed over the selection produces no
    // model edit (you had to press twice). Keyboard selections are unaffected.
    // Rather than fight Monaco's textarea sync, intercept that first key and
    // re-issue it through Monaco's type command. (#575)
    const dragDom = editor.getDomNode();
    let pendingDragReplace = false;
    const onDragMouseUp = (e: Event) => {
      const me = e as MouseEvent;
      if (me.button !== 0) { pendingDragReplace = false; return; } // leave right-click alone
      const sel = editor.getSelection();
      pendingDragReplace = !!(sel && !sel.isEmpty());
    };
    const onDragKeyDown = (e: Event) => {
      const ke = e as KeyboardEvent;
      if (!pendingDragReplace) return;
      // If focus already left the code text input — e.g. into the find/replace
      // box — this keystroke isn't for the editor. Read the LIVE focus state
      // here rather than relying on onDidBlurEditorText: that event is delivered
      // via Monaco's deferred queue, so it can arrive after this keydown when the
      // user clicks the search box and types quickly (#593). hasTextFocus() is
      // synchronous and always current.
      if (!editor.hasTextFocus()) { pendingDragReplace = false; return; }
      // A lone modifier press precedes the real char (Shift before 'A'); let it
      // through without consuming the pending state.
      if (ke.key === "Shift" || ke.key === "Control" || ke.key === "Alt" || ke.key === "Meta") return;
      pendingDragReplace = false;                                   // first real key consumes it
      if (ke.metaKey || ke.ctrlKey || ke.altKey || ke.isComposing) return;
      if (ke.key.length !== 1) return;                              // printable chars only
      const sel = editor.getSelection();
      if (!sel || sel.isEmpty()) return;
      ke.preventDefault();
      ke.stopPropagation();
      // type command (not executeEdits) so auto-surround/auto-close, cursor
      // placement and undo coalescing match a real keystroke.
      editor.trigger("keyboard", "type", { text: ke.key });
    };
    dragDom?.addEventListener("mouseup", onDragMouseUp);
    dragDom?.addEventListener("keydown", onDragKeyDown, true);      // capture: beat Monaco's handler
    // Also drop the pending state on widget blur (e.g. Alt+Tab) so we don't
    // intercept a keystroke against a stale selection on return. Uses Monaco's
    // widget-blur event, not a DOM blur, to ignore internal textarea churn. (The
    // find-box case is handled by the live hasTextFocus() check above, not this
    // event — see the comment there.)
    editor.onDidBlurEditorWidget(() => { pendingDragReplace = false; });
    editor.onDidDispose(() => {
      dragDom?.removeEventListener("mouseup", onDragMouseUp);
      dragDom?.removeEventListener("keydown", onDragKeyDown, true);
    });

    editor.addCommand(
      monaco.KeyMod.CtrlCmd | monaco.KeyCode.Enter,
      () => {
        // Ensure queryStore.selectedSql reflects the live selection even if
        // Cmd+Enter is pressed immediately after selecting or mid-drag.
        syncSelectedSql();
        window.dispatchEvent(new CustomEvent("run-query"));
      }
    );

    editor.addCommand(
      monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS,
      () => window.dispatchEvent(new CustomEvent("save-file"))
    );

    // Cheap synchronous display gate for the "Expand *" menu item (starMenuEligible:
    // cursor on a literal, unquoted `*`). It has to be set *before* the menu renders,
    // so it's driven off the events that fire ahead of the context-menu event, not
    // off onContextMenu (whose listener may run after Monaco has already shown the
    // menu): onDidChangeCursorPosition covers keyboard navigation and clicks that
    // move the cursor, and the right-mouse onMouseDown covers a right-click *inside a
    // selection* (where Monaco leaves the cursor put, so e.target.position — the
    // click point — is the only source of truth). The authoritative wildcard decision
    // (alias / multiplication / range) runs in the command via Service.StarSelectAt.
    // The "Properties…" item (#921) rides the same gates: identifierRangeAt is the
    // same synchronous span the DDL hover uses, so the item shows on anything that
    // *looks* like a name (a keyword included — telling them apart needs the IPC
    // round-trip the command runs anyway, where a miss is a silent no-op).
    const starCtxKey  = editor.createContextKey<boolean>("thawStarUnderCursor", false);
    const identCtxKey = editor.createContextKey<boolean>("thawIdentUnderCursor", false);
    const updateCtxMenuGates = (pos: monacoLib.IPosition | null | undefined) => {
      const model = editor.getModel();
      const line = model && pos ? model.getLineContent(pos.lineNumber) : "";
      starCtxKey.set(!!pos && starMenuEligible(line, pos.column));
      identCtxKey.set(!!pos && identifierRangeAt(line, pos.column - 1) !== null);
    };
    editor.onDidChangeCursorPosition((e) => {
      if (!isEditorMouseDown) updateCtxMenuGates(e.position);
    });
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    editor.onMouseDown((e: any) => {
      // On macOS, Ctrl+left-click opens the context menu on mousedown (before
      // mouseup) with button === 0; treat it like a right-click so context-menu
      // gates refresh immediately and we don't enter drag state.
      const isCtxClick = e.event?.rightButton || (isMac && e.event?.leftButton && e.event?.ctrlKey);
      if (isCtxClick) {
        updateCtxMenuGates(e.target?.position);
      } else if (e.event?.leftButton) {
        isEditorMouseDown = true;
        if (hoverTimerRef.current) { clearTimeout(hoverTimerRef.current); hoverTimerRef.current = null; }
        lastHoverWordRef.current = null;
        clearCmdLink();
        if (!isOnTooltipRef.current && !isCtxMenuOpenRef.current) setDdlHover(null);
      }
    });
    const onEditorMouseUp = () => {
      if (!isEditorMouseDown) return;
      isEditorMouseDown = false;
      refreshOccurrences();
      clearTimeout(selectionTimer);
      // Still defer past the event tick to preserve the #575 WKWebView fix.
      selectionTimer = setTimeout(syncSelectedSql, 0);
      updateCtxMenuGates(editor.getPosition());
    };
    const onEditorWindowBlur = () => { isEditorMouseDown = false; };
    window.addEventListener("mouseup", onEditorMouseUp);
    window.addEventListener("blur", onEditorWindowBlur);
    editor.onDidDispose(() => {
      window.removeEventListener("mouseup", onEditorMouseUp);
      window.removeEventListener("blur", onEditorWindowBlur);
    });
    editor.onContextMenu((e) => {
      isEditorMouseDown = false;
      _activeSnippetEditor = editor;
      _ctxMenuTabId = tabId; // resolve against this pane's own session (#717)
      // The command reads this: the click point for a right-click (differs from the
      // live cursor inside a selection), or the cursor for a keyboard-invoked menu
      // (where e.target.position is null).
      _ctxMenuPos = e.target.position ?? editor.getPosition();
      updateCtxMenuGates(_ctxMenuPos);
    });
    editor.onDidDispose(() => {
      if (_activeSnippetEditor === editor) _activeSnippetEditor = null;
    });

    editor.addAction({
      id: "thaw.toggleLineComment",
      // IActionDescriptor has no icon/keybinding-hint field (editor.api.d.ts), so the
      // shortcut is appended to the label itself — the only way addAction items can
      // surface one. Triggers Monaco's own commentLine command, whose default binding
      // this action doesn't register under its own id, so it wouldn't auto-display anyway.
      label: isMac ? "Toggle Line Comment    ⌘/" : "Toggle Line Comment    Ctrl+/",
      contextMenuGroupId: "1_modification",
      contextMenuOrder: 1,
      run: (ed) => ed.trigger("keyboard", "editor.action.commentLine", null),
    });

    editor.addAction({
      id: "thaw.formatSQL",
      label: "Format SQL",
      contextMenuGroupId: "1_modification",
      contextMenuOrder: 2,
      keybindings: [monacoLib.KeyMod.Shift | monacoLib.KeyMod.Alt | monacoLib.KeyCode.KeyF],
      run: async (ed) => {
        const model = ed.getModel();
        if (!model) return;
        const selection = ed.getSelection();
        const hasSelection = selection && !selection.isEmpty();

        if (hasSelection && selection) {
          const original = model.getValueInRange(selection);
          const formatted = await formatSQL(original, editorPrefsRef);
          if (formatted !== original) {
            ed.executeEdits("thaw.formatSQL", [{
              range: selection,
              text: formatted,
              forceMoveMarkers: true,
            }]);
          }
        } else {
          const original = model.getValue();
          const formatted = await formatSQL(original, editorPrefsRef);
          if (formatted !== original) {
            const fullRange = model.getFullModelRange();
            ed.executeEdits("thaw.formatSQL", [{
              range: fullRange,
              text: formatted,
              forceMoveMarkers: true,
            }]);
          }
        }
      },
    });

    // No keybindings — ⌘⇧H is handled by QueryPage's global keydown handler
    // to avoid a double-toggle when Monaco doesn't preventDefault on the event.
    editor.addAction({
      id: "thaw.crossTabSearch",
      // No `keybindings` entry (see comment above) so Monaco can't resolve a real
      // keybinding for this action id — the shortcut is appended to the label instead.
      label: isMac ? "Find & Replace in Tabs    ⌘⇧H" : "Find & Replace in Tabs    Ctrl+Shift+H",
      contextMenuGroupId: "3_find",
      contextMenuOrder: 1,
      run: () => {
        window.dispatchEvent(new Event("thaw:toggle-cross-tab-search"));
      },
    });

    // Only the primary editor (no tabId) should respond to scroll-to-line
    // events — split/secondary editors have different content and the line
    // number could be invalid or misleading.
    if (!tabId) {
      const handleScrollToLine = (e: Event) => {
        const { line, matchStart, matchEnd } =
          (e as CustomEvent<{ line: number; matchStart?: number; matchEnd?: number }>).detail;
        if (typeof line !== "number") return;
        editor.revealLineInCenter(line);
        if (typeof matchStart === "number" && typeof matchEnd === "number") {
          editor.setSelection({
            startLineNumber: line,
            startColumn:     matchStart + 1,
            endLineNumber:   line,
            endColumn:       matchEnd + 1,
          });
        } else {
          editor.setPosition({ lineNumber: line, column: 1 });
        }
      };
      window.addEventListener("thaw:scroll-to-line", handleScrollToLine);
      editor.onDidDispose(() => window.removeEventListener("thaw:scroll-to-line", handleScrollToLine));
    }

    const editorDom = editor.getDomNode();
    if (editorDom) {
      editorDom.addEventListener("keydown", (e: KeyboardEvent) => {
        if (!(e.metaKey || e.ctrlKey)) return;
        if (e.key === "+" || e.key === "=") {
          e.preventDefault();
          setEditorFontSize(Math.min(fontSizeRef.current + 1, 32));
          return;
        }
        if (e.key === "-") {
          e.preventDefault();
          setEditorFontSize(Math.max(fontSizeRef.current - 1, 8));
          return;
        }
        if (e.key === "0") {
          e.preventDefault();
          setEditorFontSize(14);
        }
      });

      editorDom.addEventListener("dragover", (e: DragEvent) => {
        const types = e.dataTransfer?.types ?? [];
        if (types.includes("thaw/table") || types.includes("thaw/user")) {
          e.preventDefault();
          e.dataTransfer!.dropEffect = "copy";
        }
      });

      editorDom.addEventListener("drop", async (e: DragEvent) => {
        const rawUser = e.dataTransfer?.getData("thaw/user");
        if (rawUser) {
          e.preventDefault();
          let info: { name: string };
          try { info = JSON.parse(rawUser); } catch { return; }

          const target = editor.getTargetAtClientPoint(e.clientX, e.clientY);
          const pos = target?.position ?? editor.getPosition() ?? { lineNumber: 1, column: 1 };

          let ddl: string;
          try {
            ddl = await GetUserDDL(info.name);
          } catch {
            ddl = `-- Could not fetch DDL for user "${info.name}"`;
          }

          const range = {
            startLineNumber: pos.lineNumber,
            endLineNumber:   pos.lineNumber,
            startColumn:     pos.column,
            endColumn:       pos.column,
          };
          editor.executeEdits("drag-drop-user", [{ range, text: ddl, forceMoveMarkers: true }]);
          editor.pushUndoStop();
          editor.focus();
          return;
        }
      });

      editorDom.addEventListener("drop", async (e: DragEvent) => {
        const raw = e.dataTransfer?.getData("thaw/table");
        if (!raw) return;
        e.preventDefault();
        let info: { db: string; schema: string; name: string };
        try { info = JSON.parse(raw); } catch { return; }

        const target = editor.getTargetAtClientPoint(e.clientX, e.clientY);
        const pos = target?.position ?? editor.getPosition() ?? { lineNumber: 1, column: 1 };

        const esc = (s: string) => s.replace(/"/g, '""');
        let sql: string;
        try {
          const columns = (await GetTableColumns(info.db, info.schema, info.name)) ?? [];
          const colList = columns.map((c) => `    "${esc(c)}"`).join(",\n");
          sql = `SELECT\n${colList}\nFROM "${esc(info.db)}"."${esc(info.schema)}"."${esc(info.name)}";`;
        } catch {
          sql = `SELECT *\nFROM "${esc(info.db)}"."${esc(info.schema)}"."${esc(info.name)}";`;
        }

        const range = {
          startLineNumber: pos.lineNumber,
          endLineNumber:   pos.lineNumber,
          startColumn:     pos.column,
          endColumn:       pos.column,
        };
        editor.executeEdits("drag-drop", [{ range, text: sql, forceMoveMarkers: true }]);
        editor.pushUndoStop();
        editor.focus();
      });

    }
  };

  useEffect(() => {
    const dec = activeStmtDecRef.current;
    if (!dec) return;
    if (activeStmtIdx == null) {
      if (activeStmtHasDecRef.current) {
        dec.clear();
        activeStmtHasDecRef.current = false;
      }
      return;
    }
    void (async () => {
      const ranges = (await GetSqlStatementRanges(sql)) ?? [];
      const range  = ranges[activeStmtIdx];
      if (!range) {
        if (activeStmtHasDecRef.current) {
          dec.clear();
          activeStmtHasDecRef.current = false;
        }
        return;
      }
      activeStmtHasDecRef.current = true;
      dec.set([{
        range: {
          startLineNumber: range.startLine,
          startColumn:     1,
          endLineNumber:   range.endLine,
          endColumn:       1,
        },
        options: {
          isWholeLine:              true,
          className:                "sql-active-stmt-bg",
          linesDecorationsClassName: "sql-active-stmt-indicator",
          overviewRuler: {
            color:    "rgba(210, 153, 34, 0.8)",
            position: 4,
          },
        },
      }]);
    })();
  }, [activeStmtIdx, sql]);

  // Memoize the options object and onChange handler (#762): SqlEditor re-renders
  // on every keystroke (it reads `sql`), and @monaco-editor/react re-applies
  // options (`editor.updateOptions`) and disposes+re-subscribes the change
  // listener whenever these props change identity. Fresh literals each render
  // meant both fired on every character; memoizing keeps them off the hot path.
  const handleEditorChange = useCallback((v: string | undefined) => setSql(v ?? ""), [setSql]);
  const editorOptions = useMemo(() => ({
    fontSize: editorFontSize,
    fontFamily: editorFont,
    minimap: { enabled: false },
    scrollBeyondLastLine: false,
    lineNumbers: "on" as const,
    renderLineHighlight: "line" as const,
    padding: { top: 12, bottom: 12 },
    wordWrap: "on" as const,
    tabSize: 2,
    automaticLayout: true,
    selectionHighlight: false,
    occurrencesHighlight: "singleFile" as const,
    hover: { enabled: editorLanguage === "yaml" },
    quickSuggestions: editorLanguage === "yaml"
      ? { other: true, comments: false, strings: true }
      : { other: true, comments: false, strings: false },
    folding: true,
    showFoldingControls: "always" as const,
    fixedOverflowWidgets: true,
  }), [editorFontSize, editorFont, editorLanguage]);

  return (
  <>
    <Editor
      height="100%"
      language={editorLanguage}
      theme={resolved === "dark" ? "thaw-dark" : "thaw-light"}
      path={yamlModelPath}
      value={sql}
      onChange={handleEditorChange}
      beforeMount={handleBeforeMount}
      onMount={handleMount}
      options={editorOptions}
    />
    {ddlHover && (
      <div
        className="ddl-tooltip"
        tabIndex={0}
        onMouseEnter={() => { isOnTooltipRef.current = true; cancelHide(); }}
        onMouseDown={() => { isMouseDownRef.current = true; }}
        onMouseUp={() => {
          const sel = window.getSelection()?.toString() ?? "";
          if (sel) savedSelRef.current = sel;
        }}
        onMouseLeave={() => {
          isOnTooltipRef.current = false;
          if (!isMouseDownRef.current && !isCtxMenuOpenRef.current) setDdlHover(null);
        }}
        onContextMenu={(e) => {
          e.preventDefault();
          isCtxMenuOpenRef.current = true;
          setTooltipCtxMenu({ x: e.clientX, y: e.clientY, sel: savedSelRef.current });
        }}
        style={{
          position: "fixed",
          left: ddlHover.x,
          top: ddlHover.y,
          zIndex: 9999,
          background: "var(--bg-overlay)",
          border: "1px solid var(--border)",
          borderRadius: 6,
          maxWidth: 560,
          maxHeight: 320,
          overflow: "hidden",
          display: "flex",
          flexDirection: "column",
          boxShadow: "0 4px 16px rgba(0,0,0,0.45)",
          fontSize: 12,
        }}
      >
        <div style={{
          display: "flex", justifyContent: "space-between", alignItems: "center",
          padding: "5px 10px", borderBottom: ddlHover.ddl ? "1px solid var(--border)" : "none",
          flexShrink: 0, gap: 8,
        }}>
          <span style={{ fontWeight: 600, color: "var(--text-primary)" }}>
            {ddlHover.db && ddlHover.schema
              ? `${ddlHover.kind} — ${ddlHover.db}.${ddlHover.schema}.${ddlHover.name}`
              : ddlHover.db
                ? `${ddlHover.kind} — ${ddlHover.db}.${ddlHover.name}`
                : `${ddlHover.kind} — ${ddlHover.name}`}
          </span>
          {ddlHover.ddl
            ? <Button size="small" onClick={() => ClipboardSetText(ddlHover.ddl)}>Copy</Button>
            : hoverObjectSupportsDdl(ddlHover.kind) && (
                <span style={{ color: "var(--text-secondary)", fontWeight: 400, whiteSpace: "nowrap" }}>
                  Hold {navigator.platform.toUpperCase().includes("MAC") ? "⌘" : "Ctrl"} for DDL
                </span>
              )}
        </div>
        {ddlHover.ddl && (
          <pre style={{
            margin: 0, padding: "8px 10px", fontSize: 12, overflow: "auto",
            flex: 1, minWidth: 0, fontFamily: "monospace", whiteSpace: "pre", userSelect: "text",
            color: "var(--text-primary)",
          }}>
            {ddlHover.ddl}
          </pre>
        )}
      </div>
    )}
    {explainSql && (
      <ExplainModal sql={explainSql} tabId={tabId ?? activeTabId} onClose={() => setExplainSql(null)} />
    )}
    {tooltipCtxMenu && (
      <>
        <div
          style={{
            position: "fixed",
            left: tooltipCtxMenu.x,
            top: tooltipCtxMenu.y,
            zIndex: 10001,
            background: "var(--bg-overlay)",
            border: "1px solid var(--border)",
            borderRadius: 4,
            boxShadow: "0 2px 8px rgba(0,0,0,0.35)",
            minWidth: 120,
            padding: "2px 0",
            fontSize: 12,
          }}
        >
          <div
            style={{
              padding: "5px 14px", cursor: "pointer",
              color: tooltipCtxMenu.sel ? "var(--text-primary)" : "var(--text-faint)",
            }}
            onMouseEnter={(e) => { if (tooltipCtxMenu.sel) (e.currentTarget as HTMLElement).style.background = "var(--bg-raised)"; }}
            onMouseLeave={(e) => { (e.currentTarget as HTMLElement).style.background = ""; }}
            onClick={(e) => {
              e.stopPropagation();
              if (tooltipCtxMenu.sel) ClipboardSetText(tooltipCtxMenu.sel);
              savedSelRef.current = "";
              setTooltipCtxMenu(null);
              setTimeout(() => { isCtxMenuOpenRef.current = false; }, 50);
            }}
          >
            Copy{tooltipCtxMenu.sel ? "" : " (no selection)"}
          </div>
        </div>
      </>
    )}
  </>
  );
}
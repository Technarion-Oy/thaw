// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: SQL Editor & Diagnostics

import { create } from "zustand";
import { persist, type PersistStorage, type StorageValue } from "zustand/middleware";
import { ExecuteQuery } from "../../bindings/thaw/internal/app/queryservice";
import { isDetachedWindow, windowStorageKey } from "../utils/windowContext";

// Wraps localStorage to swallow QuotaExceededError on setItem.
// Persistence is best-effort — the in-memory store remains authoritative.
//
// Both JSON.stringify and localStorage.setItem are DEBOUNCED (#762): zustand's
// `persist` calls storage.setItem synchronously on *every* `set()` (typing via
// setSql, selection changes via setSelectedSql). Using a custom PersistStorage
// (instead of createJSONStorage, which stringifies before calling setItem)
// keeps JSON.stringify AND synchronous WKWebView localStorage writes completely
// off the typing and selection hot paths, flushing once after a 500ms pause.
// The in-memory store stays authoritative, so a dropped/late write only
// affects what is restored after a reload — which persistence is explicitly
// best-effort about.
interface PersistedQueryState {
  tabs: Tab[];
  activeTabId: string;
  sql: string;
  result: null;
  error: string | null;
  currentFile: string | null;
}

const PERSIST_DEBOUNCE_MS = 500;
const pendingWrites = new Map<string, StorageValue<PersistedQueryState>>();
let flushTimer: ReturnType<typeof setTimeout> | null = null;

function flushPendingWrites(): void {
  if (flushTimer) {
    clearTimeout(flushTimer);
    flushTimer = null;
  }
  for (const [name, value] of pendingWrites) {
    try {
      localStorage.setItem(name, JSON.stringify(value));
    } catch {
      // QuotaExceededError — silently drop; data lives in memory.
    }
  }
  pendingWrites.clear();
}

// Flush any coalesced write before the page is torn down so the last burst of
// typing isn't lost on quit/reload. pagehide covers WKWebView navigation/close;
// visibilitychange(hidden) covers backgrounding.
if (typeof window !== "undefined") {
  window.addEventListener("pagehide", flushPendingWrites);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") flushPendingWrites();
  });
}

const safeLocalStorage: PersistStorage<PersistedQueryState> = {
  getItem: (name) => {
    // Ephemeral detached windows keep their single tab in memory only so they
    // never read stale tabs or pollute localStorage with per-window keys.
    if (isDetachedWindow()) return null;
    // A read must see the newest value even if its write is still pending —
    // otherwise a rehydrate racing an in-flight debounce would read stale data.
    const pending = pendingWrites.get(name);
    if (pending !== undefined) return pending;
    try {
      const raw = localStorage.getItem(name);
      return raw ? (JSON.parse(raw) as StorageValue<PersistedQueryState>) : null;
    } catch {
      return null;
    }
  },
  setItem: (name, value) => {
    if (isDetachedWindow()) return;
    pendingWrites.set(name, value);
    if (flushTimer) clearTimeout(flushTimer);
    flushTimer = setTimeout(flushPendingWrites, PERSIST_DEBOUNCE_MS);
  },
  removeItem: (name) => {
    if (isDetachedWindow()) return;
    pendingWrites.delete(name);
    localStorage.removeItem(name);
  },
};

// Custom event name used by executeInNewTab to ask QueryPage to run a query
// through its own StartQuery/WaitForQueryResult path (the only path that
// populates resultHistory and makes results visible in the UI).
export const EXECUTE_IN_TAB_EVENT = "thaw:execute-in-tab";

export interface QueryResult {
  columns: string[];
  rows: unknown[][];
  rowsAffected: number;
  queryID?: string;
  truncated?: boolean;
}

export interface TabDiff {
  leftLabel: string;
  rightLabel: string;
  leftText: string;
  rightText: string;
}

export interface Tab {
  id: string;
  kind?: "sql" | "notebook" | "yaml" | "python" | "markdown" | "plaintext"; // defaults to "sql" when absent (backward compat)
  path: string | null;   // null = unsaved scratch tab
  title: string;
  sql: string;
  savedSql: string;      // content at last open/save; compare to sql to derive isDirty
  result: QueryResult | null;
  error: string | null;
  diff?: TabDiff | null; // populated for diff tabs; absent for regular SQL tabs
  isRunning?: boolean;   // per-tab running state; never persisted
  orphaned?: boolean;    // true when the backing file was deleted from disk
  mcpOrigin?: boolean;   // true when the tab was created by an MCP tool
  preview?: boolean;     // true for a reusable VS Code–style "preview" tab (italic
                         // title). At most one exists at a time; opening another
                         // file from the browser replaces its content. Promoted to a
                         // permanent tab (flag cleared) on double-click or first edit.
                         // Session-only — never persisted (restored tabs are permanent).
  isDefaultTitle?: boolean; // true while the title is the auto-generated "SQL n";
                            // cleared by renameTab. Drives the "untitled.sql" save default.
}

// ── helpers ───────────────────────────────────────────────────────────────────

/** Infer the tab kind from a file path's extension. */
function kindFromPath(path: string): Tab["kind"] {
  const ext = path.split(".").pop()?.toLowerCase();
  if (ext === "py") return "python";
  if (ext === "yml" || ext === "yaml") return "yaml";
  if (ext === "md" || ext === "markdown") return "markdown";
  if (ext === "sql") return undefined; // treated as "sql"
  // Any other text file: open as plaintext (no SQL highlighting/autocomplete).
  // The slim Monaco build registers only sql/python/yaml/markdown grammars;
  // mapping more extensions needs grammar registration in monacoSetup.ts.
  return "plaintext";
}

function makeTab(overrides?: Partial<Tab>): Tab {
  return {
    id: crypto.randomUUID(),
    path: null,
    title: "SQL",
    sql: "",
    savedSql: "",
    result: null,
    error: null,
    ...overrides,
  };
}

function patchTab(tabs: Tab[], id: string, patch: Partial<Tab>): Tab[] {
  return tabs.map((t) => (t.id === id ? { ...t, ...patch } : t));
}

/**
 * A preview tab is a *peek*, not an open document: as soon as the user navigates
 * away from it, it goes away — so single-clicking through the file explorer never
 * leaves a trail of tabs behind (#889). Applied by every action that moves
 * `activeTabId`; the tab that is being activated is of course never dropped.
 *
 * A preview holding something the user would lose is **promoted** to a permanent
 * tab instead of being discarded — the same policy `openFile` applies when it
 * can't recycle a preview in place:
 *   - unsaved edits (`sql !== savedSql`; normally already promoted by `setSql`,
 *     but `setSqlForTab` can dirty a non-active tab)
 *   - a query in flight (`isRunning`) — the run is bound to this tab id
 *   - the backing file is gone (`orphaned`) — the tab holds the only copy
 *     (belt-and-braces: `orphanFileTab` also clears `savedSql`, so such a tab is
 *     dirty too — but the intent shouldn't depend on that implementation detail)
 *   - it is the current split target — it's visible in the other pane, and
 *     closing it would collapse the split
 * A clean idle peek is dropped along with any result it has, exactly as the
 * recycle path in `openFile` already discards them.
 *
 * Dropping a non-active tab is precisely `closeTab`'s `id !== activeTabId`
 * branch, so no extra bookkeeping is needed: the list can't go empty (the tab
 * being activated is still in it) and `splitTabId` can't dangle (a split target
 * is promoted, never dropped).
 */
function dropStalePreview(state: QueryState, patch: Partial<QueryState>): Partial<QueryState> {
  const tabs         = patch.tabs ?? state.tabs;
  const nextActiveId = patch.activeTabId ?? state.activeTabId;
  // `splitTabId` is legitimately null in a patch, so `??` would read through it.
  const nextSplitId  = patch.splitTabId !== undefined ? patch.splitTabId : state.splitTabId;

  const stale = tabs.find((t) => t.preview && t.id !== nextActiveId);
  if (!stale) return patch;

  const holdsWork =
    stale.id === nextSplitId ||
    stale.sql !== stale.savedSql ||
    stale.isRunning === true ||
    stale.orphaned === true;

  return {
    ...patch,
    tabs: holdsWork
      ? patchTab(tabs, stale.id, { preview: false })
      : tabs.filter((t) => t.id !== stale.id),
  };
}

/**
 * Next scratch-tab title "SQL n", where n is one past the highest existing.
 * The parentheses went away in #881 — one digit between an identical prefix and
 * a closing paren is hard to pick out of a strip of five — but titles persisted
 * by older versions still parse, so numbering doesn't restart after an upgrade.
 */
function nextScratchTitle(tabs: Tab[]): string {
  let max = 0;
  for (const t of tabs) {
    const m = /^SQL (?:\((\d+)\)|(\d+))$/.exec(t.title);
    if (m) max = Math.max(max, parseInt(m[1] ?? m[2], 10));
  }
  return `SQL ${max + 1}`;
}

/** A scratch tab with the next auto-generated "SQL n" title, flagged as default. */
function makeScratchTab(tabs: Tab[], overrides?: Partial<Tab>): Tab {
  return makeTab({ title: nextScratchTitle(tabs), isDefaultTitle: true, ...overrides });
}

// ── state ─────────────────────────────────────────────────────────────────────

interface QueryState {
  tabs: Tab[];
  activeTabId: string;

  // Flat aliases — always mirror the active tab so existing components
  // (SqlEditor, QueryPage) don't need to change their selectors.
  sql: string;
  selectedSql: string;
  currentFile: string | null;
  result: QueryResult | null;
  isRunning: boolean;
  error: string | null;

  splitTabId: string | null;

  // Tab management
  activateTab: (id: string) => void;
  // Open a file tab. `preview` (default false) opens/reuses the single VS Code–style
  // preview tab instead of appending a permanent one; see the `preview` flag on Tab.
  openFile: (path: string, content: string, preview?: boolean) => void;
  // Promote a preview tab to a permanent one (clears its `preview` flag). No-op for
  // tabs that aren't previews. Called on double-click (browser or tab bar).
  promoteTab: (id: string) => void;
  openScratch: () => void;
  openDiff: (leftLabel: string, leftText: string, rightLabel: string, rightText: string) => void;
  openNotebook: (path: string, content: string) => void;
  openNotebookUnsaved: (title: string, content: string) => void;
  closeTab: (id: string) => void;
  moveTab: (draggedId: string, targetId: string, before: boolean) => void;
  // Rename a tab's title. Only meaningful for non-file tabs (file tabs derive
  // their title from the path); a blank title is ignored.
  renameTab: (id: string, title: string) => void;
  // Called after a successful save to update the tab's path/title and clear dirty state.
  markSaved: (id: string, path: string, title: string) => void;
  // Called after a rename to update the tab's path/title without clearing dirty state.
  updateTabPath: (id: string, path: string, title: string) => void;
  setSplitTab: (id: string | null) => void;
  setSqlForTab: (tabId: string, sql: string) => void;
  // Called on startup: update a file tab with fresh disk content.
  // Preserves dirty sql but always updates savedSql.
  refreshFileTab: (id: string, diskContent: string) => void;
  // Called when a file no longer exists on disk: make it a scratch tab.
  orphanFileTab: (id: string) => void;

  // Active-tab mutations (also kept in the tabs array for restoration on switch)
  setSql: (sql: string) => void;
  setSelectedSql: (selected: string) => void;
  setResult: (result: QueryResult) => void;
  setRunning: (isRunning: boolean) => void;
  setTabRunning: (tabId: string, running: boolean) => void;
  setError: (error: string | null) => void;
  executeWith: (sql: string) => Promise<void>;
  executeInNewTab: (sql: string) => void;
  loadInNewTab: (sql: string) => void;
  openMcpTab: (title: string, sql: string) => string;
  openMcpNotebookTab: (title: string, content: string) => string;
  // Re-attach a detached tab into this workspace window, preserving its id so
  // its Snowflake tabSession and/or Python notebook kernel stay alive.
  restoreTab: (tab: Tab) => void;
  // Seed a detached single-tab window's in-memory store with one tab.
  replaceSingleTab: (tab: Tab) => void;
}

// ── store ─────────────────────────────────────────────────────────────────────

const INITIAL_SQL = "SELECT CURRENT_USER(), CURRENT_WAREHOUSE(), CURRENT_DATABASE();";

const initialTab = makeScratchTab([], { sql: INITIAL_SQL, savedSql: INITIAL_SQL });

export const useQueryStore = create<QueryState>()(
  persist(
    (set, get) => ({
  tabs: [initialTab],
  activeTabId: initialTab.id,
  splitTabId: null,

  sql: initialTab.sql,
  selectedSql: "",
  currentFile: null,
  result: null,
  isRunning: false,
  error: null,

  // ── tab management ────────────────────────────────────────────────────────

  activateTab: (id) =>
    set((state) => {
      if (id === state.activeTabId) return {};
      const target = state.tabs.find((t) => t.id === id);
      if (!target) return {};
      // Switching tabs navigates away from any preview tab — it's a peek, so it
      // closes rather than lingering italic in the strip (#889).
      return dropStalePreview(state, {
        activeTabId: id,
        sql: target.sql,
        selectedSql: "",
        currentFile: target.path,
        result: target.result,
        error: target.error,
        isRunning: target.isRunning ?? false,
      });
    }),

  openFile: (path, content, preview = false) => {
    // Set when the open recycles an existing preview tab in place (keeps its id).
    // Dispatched after the state update so QueryPage can drop the per-id state it
    // holds outside the store (see the event dispatch below).
    let reusedTabId: string | null = null;
    set((state) => {
      // Re-activate an existing tab for this path. A file that already has a tab is
      // never demoted to preview; a permanent open (double-click) of a file that is
      // currently previewed promotes that preview tab in place.
      const existing = state.tabs.find((t) => t.path === path);
      if (existing) {
        const tabs = !preview && existing.preview
          ? patchTab(state.tabs, existing.id, { preview: false })
          : state.tabs;
        if (existing.id === state.activeTabId) {
          return tabs === state.tabs ? {} : { tabs };
        }
        // Activating the file's existing tab leaves any *other* preview behind —
        // drop it, same as a plain tab switch (#889).
        return dropStalePreview(state, {
          tabs,
          activeTabId: existing.id,
          sql: existing.sql,
          selectedSql: "",
          currentFile: existing.path,
          result: existing.result,
          error: existing.error,
        });
      }

      const kind  = kindFromPath(path);
      const title = path.split(/[\\/]/).pop() ?? path;

      // Preview open: reuse the one existing preview tab when it's clean AND idle, so
      // browsing files doesn't accumulate tabs. A dirty preview is never silently
      // discarded — it's promoted (below) and a fresh preview tab opened instead. A
      // *running* preview is likewise not recycled: an in-flight query is bound to
      // this tab id (runQuery/WaitForQueryResult/setTabRunning capture it) and must
      // not land on a tab now showing a different file — promote it and open fresh.
      // A preview that is the current split target is also not recycled: swapping its
      // file in place would silently pull the split pane onto the new file (and, since
      // we also reassign activeTabId, collapse both panes onto the same tab) — promote
      // it (keeping the split on its file) and open the new file as a fresh preview.
      if (preview) {
        const previewTab = state.tabs.find((t) => t.preview);
        if (
          previewTab &&
          previewTab.id !== state.splitTabId &&
          previewTab.sql === previewTab.savedSql &&
          !previewTab.isRunning
        ) {
          reusedTabId = previewTab.id;
          const updatedTabs = patchTab(state.tabs, previewTab.id, {
            path, kind, title, sql: content, savedSql: content,
            result: null, error: null, orphaned: undefined, preview: true,
          });
          return {
            tabs: updatedTabs,
            activeTabId: previewTab.id,
            sql: content,
            selectedSql: "",
            currentFile: path,
            result: null,
            error: null,
          };
        }
      }

      // Promote any dirty/running preview tab so the new preview cleanly replaces it
      // as the single preview. (No-op when not opening as preview.)
      const baseTabs = preview
        ? state.tabs.map((t) => (t.preview ? { ...t, preview: false } : t))
        : state.tabs;

      const newTab = makeTab({
        path, kind, title, sql: content, savedSql: content,
        ...(preview ? { preview: true } : {}),
      });
      // A permanent open (double-click) doesn't touch the existing preview above,
      // so drop that peek here — for a preview open `baseTabs` already cleared the
      // flag on the one preview that couldn't be recycled. (#889)
      return dropStalePreview(state, {
        tabs: [...baseTabs, newTab],
        activeTabId: newTab.id,
        sql: content,
        selectedSql: "",
        currentFile: path,
        result: null,
        error: null,
      });
    });
    // A recycled preview keeps its tab id, so any per-id state QueryPage holds
    // *outside* the store — result history, history/compare selection, in-flight
    // file re-reads — would otherwise leak the previous file's results into the
    // reused tab. Signal it to drop that state, mirroring the Tab.result/error reset
    // above. (Dispatched after set(), same pattern as markSaved's thaw:file-saved.)
    if (reusedTabId !== null && typeof window !== "undefined") {
      window.dispatchEvent(new CustomEvent("thaw:tab-reused", { detail: { tabId: reusedTabId } }));
    }
  },

  promoteTab: (id) =>
    set((state) => {
      const tab = state.tabs.find((t) => t.id === id);
      if (!tab?.preview) return {};
      return { tabs: patchTab(state.tabs, id, { preview: false }) };
    }),

  openScratch: () =>
    set((state) => {
      const newTab = makeScratchTab(state.tabs);
      return dropStalePreview(state, {
        tabs: [...state.tabs, newTab],
        activeTabId: newTab.id,
        sql: "",
        selectedSql: "",
        currentFile: null,
        result: null,
        error: null,
      });
    }),

  openDiff: (leftLabel, leftText, rightLabel, rightText) =>
    set((state) => {
      // Derive short names for the tab title, e.g. "TABLE: DB.SCHEMA.ORDERS" → "ORDERS"
      const short = (label: string) => {
        const part = label.includes(":") ? label.split(":").slice(1).join(":").trim() : label;
        return part.split(/[./\\]/).filter(Boolean).pop() ?? part;
      };
      const newTab = makeTab({
        title: `${short(leftLabel)} ↔ ${short(rightLabel)}`,
        diff: { leftLabel, leftText, rightLabel, rightText },
      });
      return dropStalePreview(state, {
        tabs: [...state.tabs, newTab],
        activeTabId: newTab.id,
        sql: "",
        selectedSql: "",
        currentFile: null,
        result: null,
        error: null,
      });
    }),

  openNotebook: (path, content) =>
    set((state) => {
      const existing = state.tabs.find((t) => t.path === path);
      if (existing) {
        const tabs = existing.preview
          ? patchTab(state.tabs, existing.id, { preview: false })
          : state.tabs;
        if (existing.id === state.activeTabId) {
          return tabs === state.tabs ? {} : { tabs };
        }
        return dropStalePreview(state, {
          tabs,
          activeTabId: existing.id,
          sql: existing.sql,
          selectedSql: "",
          currentFile: existing.path,
          result: null,
          error: null,
        });
      }
      const newTab = makeTab({
        kind: "notebook",
        path,
        title: path.split(/[\\/]/).pop() ?? path,
        sql: content,
        savedSql: content,
      });
      return dropStalePreview(state, {
        tabs: [...state.tabs, newTab],
        activeTabId: newTab.id,
        sql: content,
        selectedSql: "",
        currentFile: path,
        result: null,
        error: null,
      });
    }),

  openNotebookUnsaved: (title, content) =>
    set((state) => {
      const newTab = makeTab({
        kind: "notebook",
        path: null,
        title,
        sql: content,
        savedSql: "",  // dirty from the start — no saved version
      });
      return dropStalePreview(state, {
        tabs: [...state.tabs, newTab],
        activeTabId: newTab.id,
        sql: content,
        selectedSql: "",
        currentFile: null,
        result: null,
        error: null,
      });
    }),

  moveTab: (draggedId, targetId, before) =>
    set((state) => {
      const without = state.tabs.filter((t) => t.id !== draggedId);
      const idx = without.findIndex((t) => t.id === targetId);
      if (idx === -1) return {};
      without.splice(before ? idx : idx + 1, 0, state.tabs.find((t) => t.id === draggedId)!);
      return { tabs: without };
    }),

  renameTab: (id, title) =>
    set((state) => {
      const t = title.trim();
      if (!t) return {};
      return { tabs: patchTab(state.tabs, id, { title: t, isDefaultTitle: false }) };
    }),

  setSplitTab: (id) => set({ splitTabId: id }),

  setSqlForTab: (tabId, sql) =>
    set((s) => ({
      tabs: s.tabs.map((t) => (t.id === tabId ? { ...t, sql } : t)),
    })),

  refreshFileTab: (id, diskContent) =>
    set((state) => {
      const tab = state.tabs.find((t) => t.id === id);
      if (!tab) return {};
      // Disk content already matches the tab's saved baseline — nothing to do.
      // Also short-circuits the app's own saves: the watcher re-fires ~200 ms
      // after we write, and re-applying identical content would churn editor state.
      if (diskContent === tab.savedSql) return {};
      // VSCode-style: a clean tab adopts the new disk content; a dirty tab keeps
      // the user's unsaved edits (`sql`) but still advances `savedSql` to the new
      // disk baseline. Advancing it keeps the tab correctly dirty *vs. the current
      // file* — otherwise undoing back to the original load would make the tab look
      // clean and a save would silently clobber the external change.
      const isClean = tab.sql === tab.savedSql;
      const updatedTabs = state.tabs.map((t) =>
        t.id === id
          ? { ...t, savedSql: diskContent, ...(isClean ? { sql: diskContent } : {}) }
          : t
      );
      const isActive = state.activeTabId === id;
      return {
        tabs: updatedTabs,
        ...(isActive && isClean ? { sql: diskContent } : {}),
      };
    }),

  orphanFileTab: (id) =>
    set((state) => {
      const tab = state.tabs.find((t) => t.id === id);
      if (!tab) return {};
      const updatedTabs = state.tabs.map((t) =>
        t.id === id
          ? { ...t, path: null, orphaned: true, savedSql: "" }
          : t
      );
      const isActive = state.activeTabId === id;
      return {
        tabs: updatedTabs,
        ...(isActive ? { currentFile: null } : {}),
      };
    }),

  closeTab: (id) =>
    set((state) => {
      const idx = state.tabs.findIndex((t) => t.id === id);
      if (idx === -1) return {};
      const newTabs = state.tabs.filter((t) => t.id !== id);

      // Closing the last tab — replace it with a fresh scratch tab so the
      // editor is never left empty. Pass newTabs (empty) so the "SQL n"
      // number resets to 1 instead of climbing on every close (#595).
      if (newTabs.length === 0) {
        const freshTab = makeScratchTab(newTabs);
        return {
          tabs: [freshTab],
          activeTabId: freshTab.id,
          sql: freshTab.sql,
          selectedSql: "",
          currentFile: null,
          result: null,
          error: null,
          splitTabId: null,
        };
      }

      let next: Partial<QueryState>;
      if (id !== state.activeTabId) {
        next = { tabs: newTabs };
      } else {
        // Closing the active tab — move to the nearest neighbour
        const nextTab = newTabs[Math.min(idx, newTabs.length - 1)];
        // The neighbour we land on isn't the preview tab, so that peek is now
        // navigated away from — drop it (#889). Only this branch moves the active
        // tab; closing a *background* tab must leave the preview alone.
        next = dropStalePreview(state, {
          tabs: newTabs,
          activeTabId: nextTab.id,
          sql: nextTab.sql,
          selectedSql: "",
          currentFile: nextTab.path,
          result: nextTab.result,
          error: nextTab.error,
          isRunning: nextTab.isRunning ?? false,
        });
      }

      if (state.splitTabId === id) {
        return { ...next, splitTabId: null };
      }
      return next;
    }),

  markSaved: (id, path, title) => {
    set((state) => {
      const tab = state.tabs.find((t) => t.id === id);
      const savedSql = tab?.sql ?? "";
      const updatedTabs = patchTab(state.tabs, id, { path, title, savedSql, isDefaultTitle: false });
      const isActive = state.activeTabId === id;
      return {
        tabs: updatedTabs,
        ...(isActive ? { currentFile: path } : {}),
      };
    });
    // Writing the file may have changed its git status — let the file explorer
    // refresh its status colors without a manual tree refresh. The path lets the
    // explorer suppress the watcher's echo of our own write (no tree re-list).
    if (typeof window !== "undefined") {
      window.dispatchEvent(new CustomEvent("thaw:file-saved", { detail: { path } }));
    }
  },

  updateTabPath: (id, path, title) =>
    set((state) => {
      const updatedTabs = patchTab(state.tabs, id, { path, title, isDefaultTitle: false });
      const isActive = state.activeTabId === id;
      return {
        tabs: updatedTabs,
        ...(isActive ? { currentFile: path } : {}),
      };
    }),

  // ── active-tab mutations ──────────────────────────────────────────────────

  setSql: (sql) =>
    set((state) => {
      const active = state.tabs.find((t) => t.id === state.activeTabId);
      // Editing a preview tab pins it (VS Code promotes a preview on first edit) —
      // clear the flag as soon as the buffer diverges from its saved baseline.
      const patch = active?.preview && sql !== active.savedSql
        ? { sql, preview: false }
        : { sql };
      return { sql, tabs: patchTab(state.tabs, state.activeTabId, patch) };
    }),

  setSelectedSql: (selectedSql) => {
    if (get().selectedSql === selectedSql) return;
    set({ selectedSql });
  },

  setResult: (result) =>
    set((state) => ({
      result,
      error: null,
      tabs: patchTab(state.tabs, state.activeTabId, { result, error: null }),
    })),

  setRunning: (isRunning) => set({ isRunning }),

  setTabRunning: (tabId, running) =>
    set((state) => ({
      // Update flat isRunning only when the tab being updated is the active one.
      isRunning: state.activeTabId === tabId ? running : state.isRunning,
      tabs: patchTab(state.tabs, tabId, { isRunning: running }),
    })),

  setError: (error) =>
    set((state) => ({
      error,
      isRunning: false,
      tabs: patchTab(state.tabs, state.activeTabId, { error }),
    })),

  executeWith: async (sql) => {
    set((state) => ({
      sql,
      selectedSql: "",
      isRunning: true,
      error: null,
      result: null,
      tabs: patchTab(state.tabs, state.activeTabId, { sql, result: null, error: null }),
    }));
    try {
      const raw = await ExecuteQuery(sql);
      const res: QueryResult | null = raw
        ? {
            columns: raw.columns ?? [],
            rows: (raw.rows ?? []).map((r) => r ?? []),
            rowsAffected: raw.rowsAffected,
            queryID: raw.queryID,
            truncated: raw.truncated,
          }
        : null;
      set((state) => ({
        result: res,
        error: null,
        tabs: patchTab(state.tabs, state.activeTabId, { result: res, error: null }),
      }));
    } catch (e) {
      set((state) => ({
        error: String(e),
        isRunning: false,
        tabs: patchTab(state.tabs, state.activeTabId, { error: String(e) }),
      }));
    } finally {
      set({ isRunning: false });
    }
  },

  executeInNewTab: (sql) => {
    set((state) => {
      const newTab = makeScratchTab(state.tabs, { sql });
      return dropStalePreview(state, {
        tabs: [...state.tabs, newTab],
        activeTabId: newTab.id,
        sql,
        selectedSql: "",
        currentFile: null,
        result: null,
        error: null,
        isRunning: false,
      });
    });
    // Ask QueryPage to run via its StartQuery/WaitForQueryResult path, which
    // is the only path that populates resultHistory and shows results in the UI.
    // The SQL is passed in the event detail to avoid stale-closure issues.
    window.dispatchEvent(new CustomEvent(EXECUTE_IN_TAB_EVENT, { detail: { sql } }));
  },

  loadInNewTab: (sql) => {
    set((state) => {
      const newTab = makeScratchTab(state.tabs, { sql });
      return dropStalePreview(state, {
        tabs: [...state.tabs, newTab],
        activeTabId: newTab.id,
        sql,
        selectedSql: "",
        currentFile: null,
        result: null,
        error: null,
        isRunning: false,
      });
    });
  },

  openMcpTab: (title, sql) => {
    // savedSql: "" makes the tab "dirty" (sql !== savedSql) so the user sees
    // a close-confirmation dialog — intentional because MCP-delivered SQL is
    // not persisted to any file and should not be silently discarded.
    const newTab = makeTab({ title, sql, savedSql: "", mcpOrigin: true });
    set((state) => dropStalePreview(state, {
      tabs: [...state.tabs, newTab],
      activeTabId: newTab.id,
      sql,
      selectedSql: "",
      currentFile: null,
      result: null,
      error: null,
      isRunning: false,
    }));
    return newTab.id;
  },

  openMcpNotebookTab: (title, content) => {
    // Notebook tabs store nbformat JSON in the `sql` field — this is the
    // existing convention used by openNotebook/openNotebookUnsaved.
    const newTab = makeTab({ kind: "notebook", title, sql: content, savedSql: "", mcpOrigin: true });
    set((state) => dropStalePreview(state, {
      tabs: [...state.tabs, newTab],
      activeTabId: newTab.id,
      sql: content,
      selectedSql: "",
      currentFile: null,
      result: null,
      error: null,
      isRunning: false,
    }));
    return newTab.id;
  },

  restoreTab: (tab) =>
    set((state) => {
      const normalized: Tab = {
        ...tab,
        preview: false,
        isRunning: false,
      };
      const exists = state.tabs.some((t) => t.id === normalized.id);
      const nextTabs = exists
        ? state.tabs.map((t) => (t.id === normalized.id ? normalized : t))
        : [...state.tabs, normalized];
      return dropStalePreview(state, {
        tabs: nextTabs,
        activeTabId: normalized.id,
        sql: normalized.sql,
        selectedSql: "",
        currentFile: normalized.path,
        result: normalized.result,
        error: normalized.error,
        isRunning: false,
      });
    }),

  replaceSingleTab: (tab) =>
    set(() => {
      const normalized: Tab = {
        ...tab,
        preview: false,
        isRunning: false,
      };
      return {
        tabs: [normalized],
        activeTabId: normalized.id,
        splitTabId: null,
        sql: normalized.sql,
        selectedSql: "",
        currentFile: normalized.path,
        result: normalized.result,
        error: normalized.error,
        isRunning: false,
      };
    }),
}),
{
  name: windowStorageKey("thaw-query-store"),
  storage: safeLocalStorage,
  // Persist the canonical tab state and the flat active-tab aliases.
  // isRunning and selectedSql are intentionally excluded so they always
  // reset to safe defaults (false / "") after a page reload.
  // result is intentionally excluded from persistence — large result sets
  // (e.g. account_usage.query_history) exceed the storage quota and throw a
  // QuotaExceededError. Results are kept in memory during the session so
  // tab-switching still works; they are simply not restored after a reload.
  // For file-backed tabs, sql/savedSql are cleared before persisting
  // (content can be large and exceeds localStorage quota) and re-read from
  // disk on startup by QueryPage.
  partialize: (state) => {
    const activeTab = state.tabs.find((t) => t.id === state.activeTabId);
    const activeIsFile = activeTab?.path;
    return {
      tabs: state.tabs.map((t) => ({
        ...t,
        isRunning: false,  // never persist running state
        result: null,
        diff: null,
        mcpOrigin: undefined, // MCP origin is session-only; don't persist
        preview: undefined,   // preview is session-only; restored tabs are permanent
        sql:      t.path ? "" : t.sql,
        savedSql: t.path ? "" : t.savedSql,
      })),
      activeTabId: state.activeTabId,
      sql: activeIsFile ? "" : state.sql,
      result: null,
      error: state.error,
      currentFile: state.currentFile,
    };
  },
}
));

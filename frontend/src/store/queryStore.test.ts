// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect, beforeEach, vi } from "vitest";

vi.mock("../../bindings/thaw/internal/app/queryservice", () => ({
  ExecuteQuery: vi.fn(),
}));

// The store persists to localStorage and wires window/document listeners at
// module load. The vitest environment is "node", so stub the browser globals
// the store touches *before* importing it (via the dynamic import in loadStore).
function stubBrowserGlobals(): void {
  const store = new Map<string, string>();
  const localStorage = {
    getItem: (k: string) => (store.has(k) ? store.get(k)! : null),
    setItem: (k: string, v: string) => void store.set(k, v),
    removeItem: (k: string) => void store.delete(k),
    clear: () => store.clear(),
  };
  const noopTarget = { addEventListener: () => {}, removeEventListener: () => {}, dispatchEvent: () => true };
  Object.assign(globalThis, {
    localStorage,
    window: { ...noopTarget, localStorage },
    document: { ...noopTarget, visibilityState: "visible" },
  });
}

// Fresh module instance per test so each starts from the store's initial tab.
async function loadStore() {
  vi.resetModules();
  stubBrowserGlobals();
  const mod = await import("./queryStore");
  return mod.useQueryStore;
}

describe("queryStore.loadInNewTab", () => {
  beforeEach(() => stubBrowserGlobals());

  it("opens a new active tab without overwriting the previously-active tab (#830)", async () => {
    const useQueryStore = await loadStore();

    // Simulate an active tab holding unsaved SQL (sql !== savedSql).
    const original = useQueryStore.getState().activeTabId;
    useQueryStore.getState().setSql("SELECT unsaved_work();");
    expect(useQueryStore.getState().tabs.find((t) => t.id === original)?.sql).toBe("SELECT unsaved_work();");

    const before = useQueryStore.getState().tabs.length;
    useQueryStore.getState().loadInNewTab("SELECT * FROM history_query;");
    const state = useQueryStore.getState();

    // A new tab was appended and activated — the original tab is not the active one.
    expect(state.tabs.length).toBe(before + 1);
    expect(state.activeTabId).not.toBe(original);
    expect(state.tabs[state.tabs.length - 1].id).toBe(state.activeTabId);

    // The new tab carries the history SQL...
    expect(state.tabs.find((t) => t.id === state.activeTabId)?.sql).toBe("SELECT * FROM history_query;");
    // ...and the previously-active tab's unsaved SQL is untouched.
    expect(state.tabs.find((t) => t.id === original)?.sql).toBe("SELECT unsaved_work();");
  });
});

describe("queryStore preview tabs (#849)", () => {
  beforeEach(() => stubBrowserGlobals());

  it("opens a single preview tab and reuses it for the next file", async () => {
    const useQueryStore = await loadStore();
    const before = useQueryStore.getState().tabs.length;

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    let state = useQueryStore.getState();
    const previewId = state.activeTabId;
    const previewTab = state.tabs.find((t) => t.id === previewId)!;
    expect(state.tabs.length).toBe(before + 1);
    expect(previewTab.preview).toBe(true);
    expect(previewTab.path).toBe("/tmp/a.sql");

    // Opening another file as preview reuses the same tab (no new tab appended).
    useQueryStore.getState().openFile("/tmp/b.sql", "-- b", true);
    state = useQueryStore.getState();
    expect(state.tabs.length).toBe(before + 1);
    expect(state.activeTabId).toBe(previewId); // same tab, replaced content
    const reused = state.tabs.find((t) => t.id === previewId)!;
    expect(reused.path).toBe("/tmp/b.sql");
    expect(reused.sql).toBe("-- b");
    expect(reused.preview).toBe(true);
  });

  it("promotes the preview tab on edit and keeps the next preview separate", async () => {
    const useQueryStore = await loadStore();

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    const previewId = useQueryStore.getState().activeTabId;

    // Editing the active preview tab pins it (clears the preview flag).
    useQueryStore.getState().setSql("-- a edited");
    let state = useQueryStore.getState();
    expect(state.tabs.find((t) => t.id === previewId)?.preview).toBeFalsy();

    // A dirty preview is never replaced: opening a new file makes a fresh preview tab.
    useQueryStore.getState().openFile("/tmp/b.sql", "-- b", true);
    state = useQueryStore.getState();
    const newPreviewId = state.activeTabId;
    expect(newPreviewId).not.toBe(previewId);
    expect(state.tabs.find((t) => t.id === previewId)?.path).toBe("/tmp/a.sql"); // still open
    expect(state.tabs.find((t) => t.id === newPreviewId)?.preview).toBe(true);
    expect(state.tabs.filter((t) => t.preview).length).toBe(1); // only one preview ever
  });

  it("promoteTab pins a preview tab; a permanent open of the same file promotes it", async () => {
    const useQueryStore = await loadStore();

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    const previewId = useQueryStore.getState().activeTabId;

    useQueryStore.getState().promoteTab(previewId);
    expect(useQueryStore.getState().tabs.find((t) => t.id === previewId)?.preview).toBeFalsy();

    // Re-open the same file as preview: the existing permanent tab is reused, never
    // demoted back to preview.
    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    const state = useQueryStore.getState();
    expect(state.activeTabId).toBe(previewId);
    expect(state.tabs.find((t) => t.id === previewId)?.preview).toBeFalsy();
  });

  it("does not recycle a preview tab that has a query running (promotes it instead)", async () => {
    const useQueryStore = await loadStore();
    const before = useQueryStore.getState().tabs.length;

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    const runningId = useQueryStore.getState().activeTabId;
    // A running query is bound to this tab id, so browsing away must not swap the
    // tab's file out from under it — the preview is promoted and a fresh one opened.
    useQueryStore.getState().setTabRunning(runningId, true);

    useQueryStore.getState().openFile("/tmp/b.sql", "-- b", true);
    const state = useQueryStore.getState();
    expect(state.tabs.length).toBe(before + 2); // new preview appended, not reused
    expect(state.activeTabId).not.toBe(runningId);
    const running = state.tabs.find((t) => t.id === runningId)!;
    expect(running.path).toBe("/tmp/a.sql"); // still shows its own file
    expect(running.preview).toBeFalsy();     // promoted
    expect(state.tabs.find((t) => t.id === state.activeTabId)?.preview).toBe(true);
  });

  it("does not recycle a preview tab that is the current split target (promotes it)", async () => {
    const useQueryStore = await loadStore();
    const before = useQueryStore.getState().tabs.length;

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    const splitId = useQueryStore.getState().activeTabId;
    // Split another editor with the preview tab — recycling it in place would pull
    // the split pane onto the new file (and collapse both panes onto one tab).
    useQueryStore.getState().setSplitTab(splitId);

    useQueryStore.getState().openFile("/tmp/b.sql", "-- b", true);
    const state = useQueryStore.getState();
    expect(state.tabs.length).toBe(before + 2); // fresh preview appended, split tab kept
    expect(state.splitTabId).toBe(splitId);     // split still points at its own tab
    const split = state.tabs.find((t) => t.id === splitId)!;
    expect(split.path).toBe("/tmp/a.sql");      // still shows its own file
    expect(split.preview).toBeFalsy();          // promoted
    expect(state.tabs.find((t) => t.id === state.activeTabId)?.preview).toBe(true);
  });

  it("closes the preview tab when the user navigates away from it (#889)", async () => {
    const useQueryStore = await loadStore();
    const scratchId = useQueryStore.getState().activeTabId;
    const before = useQueryStore.getState().tabs.length;

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    const previewId = useQueryStore.getState().activeTabId;
    expect(useQueryStore.getState().tabs.length).toBe(before + 1);

    // A peek is not an open document: switching to another tab discards it, so
    // clicking through the file explorer leaves no trail of italic tabs behind.
    useQueryStore.getState().activateTab(scratchId);
    const state = useQueryStore.getState();
    expect(state.activeTabId).toBe(scratchId);
    expect(state.tabs.find((t) => t.id === previewId)).toBeUndefined();
    expect(state.tabs.length).toBe(before);
  });

  it("closes the preview tab when a new scratch tab is opened (#889)", async () => {
    const useQueryStore = await loadStore();
    const before = useQueryStore.getState().tabs.length;

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    const previewId = useQueryStore.getState().activeTabId;

    useQueryStore.getState().openScratch();
    const state = useQueryStore.getState();
    expect(state.tabs.find((t) => t.id === previewId)).toBeUndefined();
    expect(state.tabs.length).toBe(before + 1); // the new scratch tab, not two
  });

  it("closes the preview tab when another file is opened permanently (#889)", async () => {
    const useQueryStore = await loadStore();
    const before = useQueryStore.getState().tabs.length;

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    const previewId = useQueryStore.getState().activeTabId;

    // Double-click open of a *different* file: the new tab is permanent, so the
    // preview isn't recycled in place — it's navigated away from, so it closes.
    useQueryStore.getState().openFile("/tmp/b.sql", "-- b", false);
    const state = useQueryStore.getState();
    expect(state.tabs.find((t) => t.id === previewId)).toBeUndefined();
    expect(state.tabs.find((t) => t.id === state.activeTabId)?.path).toBe("/tmp/b.sql");
    expect(state.tabs.length).toBe(before + 1);
  });

  it("promotes rather than closes a preview with unsaved edits, a run, or a lost file (#889)", async () => {
    // Dirty (dirtied without going through setSql, which promotes on its own).
    let useQueryStore = await loadStore();
    let scratchId = useQueryStore.getState().activeTabId;
    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    let previewId = useQueryStore.getState().activeTabId;
    useQueryStore.getState().setSqlForTab(previewId, "-- a edited");
    useQueryStore.getState().activateTab(scratchId);
    let kept = useQueryStore.getState().tabs.find((t) => t.id === previewId);
    expect(kept?.path).toBe("/tmp/a.sql"); // still open…
    expect(kept?.preview).toBeFalsy();     // …and now permanent

    // Running: the in-flight query is bound to this tab id.
    useQueryStore = await loadStore();
    scratchId = useQueryStore.getState().activeTabId;
    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    previewId = useQueryStore.getState().activeTabId;
    useQueryStore.getState().setTabRunning(previewId, true);
    useQueryStore.getState().activateTab(scratchId);
    kept = useQueryStore.getState().tabs.find((t) => t.id === previewId);
    expect(kept?.isRunning).toBe(true);
    expect(kept?.preview).toBeFalsy();

    // Orphaned: the backing file is gone, so the tab holds the only copy.
    // (`orphanFileTab` also clears savedSql, so it's dirty as well — both guards
    // point the same way; the tab must survive either way.)
    useQueryStore = await loadStore();
    scratchId = useQueryStore.getState().activeTabId;
    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    previewId = useQueryStore.getState().activeTabId;
    useQueryStore.getState().orphanFileTab(previewId);
    useQueryStore.getState().activateTab(scratchId);
    kept = useQueryStore.getState().tabs.find((t) => t.id === previewId);
    expect(kept?.orphaned).toBe(true);
    expect(kept?.preview).toBeFalsy();
  });

  it("promotes rather than closes a preview that is the split target (#889)", async () => {
    const useQueryStore = await loadStore();
    const scratchId = useQueryStore.getState().activeTabId;

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    const previewId = useQueryStore.getState().activeTabId;
    useQueryStore.getState().setSplitTab(previewId);

    // It's visible in the other pane — closing it would collapse the split.
    useQueryStore.getState().activateTab(scratchId);
    const state = useQueryStore.getState();
    expect(state.splitTabId).toBe(previewId);
    expect(state.tabs.find((t) => t.id === previewId)?.preview).toBeFalsy();
  });

  it("a permanent open (double-click) of a previewed file promotes it in place", async () => {
    const useQueryStore = await loadStore();
    const before = useQueryStore.getState().tabs.length;

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", true);
    const previewId = useQueryStore.getState().activeTabId;

    useQueryStore.getState().openFile("/tmp/a.sql", "-- a", false); // permanent open
    const state = useQueryStore.getState();
    expect(state.tabs.length).toBe(before + 1); // reused, not duplicated
    expect(state.tabs.find((t) => t.id === previewId)?.preview).toBeFalsy();
  });
});

describe("queryStore multi-window localStorage partitioning", () => {
  it("uses unprefixed key for main and folder/windowId-partitioned key for secondary windows", async () => {
    const mainStore = await loadStore();
    expect(mainStore.persist.getOptions().name).toBe("thaw-query-store");

    vi.resetModules();
    stubBrowserGlobals();
    (globalThis as any).window.location = { search: "?windowId=win-7&storageKey=folder%3A%2Ftmp%2Frepo-a" };
    const folderMod = await import("./queryStore");
    expect(folderMod.useQueryStore.persist.getOptions().name).toBe("thaw-query-store:folder:/tmp/repo-a");

    vi.resetModules();
    stubBrowserGlobals();
    (globalThis as any).window.location = { search: "?windowId=win-7" };
    const secMod = await import("./queryStore");
    expect(secMod.useQueryStore.persist.getOptions().name).toBe("thaw-query-store:win-7");
  });

  it("restoreTab and replaceSingleTab preserve tab id and bypass localStorage in detached mode", async () => {
    const store = await loadStore();
    store.getState().restoreTab({
      id: "detached-tab-42",
      kind: "notebook",
      path: "/tmp/analysis.ipynb",
      title: "analysis.ipynb",
      sql: '{"cells":[]}',
      savedSql: '{"cells":[]}',
      result: null,
      error: null,
    });
    expect(store.getState().activeTabId).toBe("detached-tab-42");
    expect(store.getState().tabs.find((t) => t.id === "detached-tab-42")?.kind).toBe("notebook");

    vi.resetModules();
    const lsSet = vi.fn();
    stubBrowserGlobals();
    (globalThis as any).localStorage.setItem = lsSet;
    (globalThis as any).window.location = { search: "?windowId=win-9&mode=detached&handoff=abc" };
    const detachedMod = await import("./queryStore");
    detachedMod.useQueryStore.getState().replaceSingleTab({
      id: "detached-tab-42",
      path: null,
      title: "Orders",
      sql: "SELECT 42;",
      savedSql: "SELECT 42;",
      result: null,
      error: null,
    });
    expect(detachedMod.useQueryStore.getState().tabs).toHaveLength(1);
    expect(detachedMod.useQueryStore.getState().activeTabId).toBe("detached-tab-42");
    expect(detachedMod.useQueryStore.getState().sql).toBe("SELECT 42;");
    expect(lsSet).not.toHaveBeenCalled();
  });
});

describe("queryStore selection and debounced persistence", () => {
  beforeEach(() => stubBrowserGlobals());

  it("setSelectedSql is a no-op when the value is unchanged", async () => {
    const store = await loadStore();
    const listener = vi.fn();
    const unsub = store.subscribe(listener);

    // Initial selectedSql is "" — setting "" again must not notify subscribers.
    store.getState().setSelectedSql("");
    expect(listener).not.toHaveBeenCalled();

    store.getState().setSelectedSql("SELECT 1");
    expect(listener).toHaveBeenCalledTimes(1);

    // Repeating the same selection is also a no-op.
    store.getState().setSelectedSql("SELECT 1");
    expect(listener).toHaveBeenCalledTimes(1);

    unsub();
  });

  it("defers JSON.stringify and localStorage writes until the debounce window elapses", async () => {
    vi.useFakeTimers();
    try {
      const store = await loadStore();
      const stringifySpy = vi.spyOn(JSON, "stringify");
      const lsSetSpy = vi.spyOn(globalThis.localStorage, "setItem");

      // Simulate rapid typing/selection updates — neither stringify nor
      // localStorage.setItem should run synchronously on the hot path.
      store.getState().setSql("SELECT 1");
      store.getState().setSql("SELECT 12");
      store.getState().setSql("SELECT 123");
      store.getState().setSelectedSql("123");
      expect(stringifySpy).not.toHaveBeenCalled();
      expect(lsSetSpy).not.toHaveBeenCalled();

      // Pending write is still visible to getItem before the debounce flushes.
      const storage = store.persist.getOptions().storage!;
      const pending = await storage.getItem(store.persist.getOptions().name!);
      expect((pending as any)?.state?.sql).toBe("SELECT 123");

      // After the 500ms debounce, a single coalesced stringify + write runs.
      vi.advanceTimersByTime(500);
      expect(stringifySpy).toHaveBeenCalledTimes(1);
      expect(lsSetSpy).toHaveBeenCalledTimes(1);
      expect(JSON.parse(lsSetSpy.mock.calls[0][1]).state.sql).toBe("SELECT 123");

      stringifySpy.mockRestore();
      lsSetSpy.mockRestore();
    } finally {
      vi.useRealTimers();
    }
  });
});

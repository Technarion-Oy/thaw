// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect, beforeEach } from "vitest";
import {
  MAIN_WINDOW_ID,
  clearWindowStorage,
  getWindowId,
  isMainWindow,
  pruneStaleWindowStorage,
  windowStorageKey,
} from "./windowContext";

function installBrowserStub(search = ""): Map<string, string> {
  const store = new Map<string, string>();
  const localStorageStub = {
    get length() {
      return store.size;
    },
    key: (idx: number) => Array.from(store.keys())[idx] ?? null,
    getItem: (k: string) => (store.has(k) ? store.get(k)! : null),
    setItem: (k: string, v: string) => void store.set(k, v),
    removeItem: (k: string) => void store.delete(k),
    clear: () => store.clear(),
  };
  Object.assign(globalThis, {
    localStorage: localStorageStub,
    window: {
      location: { search },
    },
  });
  return store;
}

describe("windowContext", () => {
  beforeEach(() => {
    installBrowserStub("");
  });

  it("defaults to main when windowId query param is absent", () => {
    expect(getWindowId()).toBe(MAIN_WINDOW_ID);
    expect(isMainWindow()).toBe(true);
    expect(windowStorageKey("thaw-query-store")).toBe("thaw-query-store");
    expect(windowStorageKey("thaw-panel-layout")).toBe("thaw-panel-layout");
  });

  it("reads secondary windowId from URL search and partitions storage keys", () => {
    installBrowserStub("?windowId=win-3");
    expect(getWindowId()).toBe("win-3");
    expect(isMainWindow()).toBe(false);
    expect(windowStorageKey("thaw-query-store")).toBe("thaw-query-store:win-3");
    expect(windowStorageKey("thaw-panel-layout")).toBe("thaw-panel-layout:win-3");
  });

  it("keeps unprefixed keys when windowId is explicitly main", () => {
    installBrowserStub("?windowId=main");
    expect(getWindowId()).toBe("main");
    expect(isMainWindow()).toBe(true);
    expect(windowStorageKey("thaw-query-store")).toBe("thaw-query-store");
  });

  it("clears only closed secondary window keys and never touches main", () => {
    const store = installBrowserStub("?windowId=main");
    store.set("thaw-query-store", "main-tabs");
    store.set("thaw-panel-layout", "main-layout");
    store.set("thaw-query-store:win-1", "win1-tabs");
    store.set("thaw-panel-layout:win-1", "win1-layout");
    store.set("thaw-query-store:win-2", "win2-tabs");
    store.set("thaw-theme", "dark");

    clearWindowStorage("main");
    expect(store.get("thaw-query-store")).toBe("main-tabs");

    clearWindowStorage("win-1");
    expect(store.has("thaw-query-store:win-1")).toBe(false);
    expect(store.has("thaw-panel-layout:win-1")).toBe(false);
    expect(store.get("thaw-query-store")).toBe("main-tabs");
    expect(store.get("thaw-panel-layout")).toBe("main-layout");
    expect(store.get("thaw-query-store:win-2")).toBe("win2-tabs");
    expect(store.get("thaw-theme")).toBe("dark");
  });

  it("prunes stale partitioned keys while preserving active windows and shared keys", () => {
    const store = installBrowserStub("?windowId=main");
    store.set("thaw-query-store", "main-tabs");
    store.set("thaw-panel-layout", "main-layout");
    store.set("thaw-query-store:win-1", "stale-tabs");
    store.set("thaw-panel-layout:win-1", "stale-layout");
    store.set("thaw-query-store:win-2", "live-tabs");
    store.set("thaw-theme", "dark");

    pruneStaleWindowStorage(["main", "win-2"]);

    expect(store.has("thaw-query-store:win-1")).toBe(false);
    expect(store.has("thaw-panel-layout:win-1")).toBe(false);
    expect(store.get("thaw-query-store:win-2")).toBe("live-tabs");
    expect(store.get("thaw-query-store")).toBe("main-tabs");
    expect(store.get("thaw-panel-layout")).toBe("main-layout");
    expect(store.get("thaw-theme")).toBe("dark");
  });
});

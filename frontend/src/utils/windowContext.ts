// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Core IPC & App Lifecycle

/**
 * Per-window identity and localStorage key partitioning for multi-window Thaw.
 *
 * Wails v3 windows on the same origin share a single `localStorage` namespace.
 * Per-window Zustand stores (`thaw-query-store`, `thaw-panel-layout`) partition
 * their storage key by `windowId` while keeping the unprefixed legacy key for
 * `"main"` so existing single-window profiles migrate with zero data loss.
 */

export const MAIN_WINDOW_ID = "main";

export const PARTITIONED_STORAGE_BASES = [
  "thaw-query-store",
  "thaw-panel-layout",
] as const;

/**
 * Returns the native window ID supplied via `?windowId=<id>` by Go's
 * WindowManager, falling back to `"main"` in tests or legacy launches.
 */
export function getWindowId(): string {
  const search = typeof window !== "undefined" ? window.location?.search : undefined;
  if (!search) return MAIN_WINDOW_ID;
  const id = new URLSearchParams(search).get("windowId")?.trim();
  return id || MAIN_WINDOW_ID;
}

/** Reports whether the current webview is the primary `"main"` window. */
export function isMainWindow(): boolean {
  return getWindowId() === MAIN_WINDOW_ID;
}

/**
 * Computes the `localStorage` key for a per-window persisted store.
 * `"main"` keeps `baseKey` unchanged; secondary windows use `${baseKey}:${id}`.
 */
export function windowStorageKey(baseKey: string): string {
  const id = getWindowId();
  return id === MAIN_WINDOW_ID ? baseKey : `${baseKey}:${id}`;
}

/**
 * Removes partitioned `localStorage` entries belonging to a closed secondary
 * window so subsequent launches never resurrect another folder's old tabs or
 * exhaust storage quota. Never touches `"main"`'s unprefixed keys.
 */
export function clearWindowStorage(windowId: string): void {
  if (!windowId || windowId === MAIN_WINDOW_ID || typeof localStorage === "undefined") {
    return;
  }
  for (const base of PARTITIONED_STORAGE_BASES) {
    try {
      localStorage.removeItem(`${base}:${windowId}`);
    } catch {
      // Storage unavailable — ignore.
    }
  }
}

/**
 * Removes any leftover partitioned keys (`<base>:<windowId>`) whose window ID
 * is no longer open (e.g. after a crash or app quit). Never touches unprefixed
 * `"main"` keys or keys belonging to active windows.
 */
export function pruneStaleWindowStorage(activeWindowIds: readonly string[]): void {
  if (typeof localStorage === "undefined") return;
  const active = new Set(activeWindowIds);
  active.add(MAIN_WINDOW_ID);

  const staleKeys: string[] = [];
  try {
    for (let i = 0; i < localStorage.length; i++) {
      const key = localStorage.key(i);
      if (!key) continue;
      for (const base of PARTITIONED_STORAGE_BASES) {
        const prefix = `${base}:`;
        if (key.startsWith(prefix)) {
          const ownerId = key.slice(prefix.length);
          if (ownerId && !active.has(ownerId)) {
            staleKeys.push(key);
          }
        }
      }
    }
    for (const key of staleKeys) {
      localStorage.removeItem(key);
    }
  } catch {
    // Storage unavailable — ignore.
  }
}

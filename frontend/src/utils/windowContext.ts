// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Core IPC & App Lifecycle

/**
 * Per-window identity and localStorage key partitioning for multi-window Thaw.
 *
 * Wails v3 windows on the same origin share a single `localStorage` namespace.
 * Per-window Zustand stores (`thaw-query-store`, `thaw-panel-layout`) partition
 * their storage key while keeping the unprefixed legacy key for `"main"` so
 * existing single-window profiles migrate with zero data loss.
 *
 * Folder windows pass `&storageKey=folder:<cleanDir>` in their URL so their
 * editor tabs and panel layout persist per folder across close and reopen
 * (matching `session.json` geometry persistence), rather than being discarded
 * when the window closes.
 */

export const MAIN_WINDOW_ID = "main";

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
 * Reports whether the current webview was launched in detached single-surface
 * mode (`?windowId=...&mode=detached&handoff=<id>`).
 */
export function isDetachedWindow(): boolean {
  const search = typeof window !== "undefined" ? window.location?.search : undefined;
  if (!search) return false;
  return new URLSearchParams(search).get("mode")?.trim() === "detached";
}

/**
 * Returns the one-shot Go handoff ID supplied via `?handoff=<id>` for detached
 * windows, or `null` when absent.
 */
export function getDetachedHandoffId(): string | null {
  const search = typeof window !== "undefined" ? window.location?.search : undefined;
  if (!search) return null;
  const id = new URLSearchParams(search).get("handoff")?.trim();
  return id || null;
}

/**
 * Returns the stable persistence namespace for this window's localStorage keys:
 * `"main"` for the primary window, `?storageKey=` when provided (e.g.
 * `"folder:/path/to/repo"` for folder windows), or the window ID as a fallback.
 */
export function getWindowStorageNamespace(): string {
  const id = getWindowId();
  if (id === MAIN_WINDOW_ID) return MAIN_WINDOW_ID;
  const search = typeof window !== "undefined" ? window.location?.search : undefined;
  if (search) {
    const key = new URLSearchParams(search).get("storageKey")?.trim();
    if (key) return key;
  }
  return id;
}

/**
 * Computes the `localStorage` key for a per-window persisted store.
 * `"main"` keeps `baseKey` unchanged; secondary windows use
 * `${baseKey}:${getWindowStorageNamespace()}`.
 */
export function windowStorageKey(baseKey: string): string {
  const ns = getWindowStorageNamespace();
  return ns === MAIN_WINDOW_ID ? baseKey : `${baseKey}:${ns}`;
}

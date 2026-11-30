// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Core IPC & App Lifecycle

import { TakeDetachedHandoff } from "../../bindings/thaw/internal/app/app";
import type { DetachedHandoff } from "../../bindings/thaw/internal/app/models";
import type * as snowflake from "../../bindings/thaw/internal/snowflake/models";
import type { QueryResult, Tab } from "../store/queryStore";

export type DetachedKind = "tab" | "notebook" | "result" | "er-diagram";

export interface ResultHistoryEntry {
  id: string;
  queryID: string;
  sql: string;
  result: QueryResult;
  pinned: boolean;
}

export interface DetachedTabPayload {
  tab: Tab;
  resultHistory?: ResultHistoryEntry[];
  activeHistoryId?: string | null;
}

export interface DetachedResultPayload {
  title: string;
  sql: string;
  sourceTabId?: string;
  result: QueryResult;
}

export interface DetachedERDiagramPayload {
  database: string;
  data: snowflake.ERDiagramData;
  visibleSchemas: string[];
}

// ── StrictMode-safe one-shot handoff cache ───────────────────────────────────
// Go deletes a handoff immediately on first TakeDetachedHandoff(id) to free
// heap memory. Caching the in-flight/resolved promise per handoffId inside
// this webview ensures React StrictMode double-mounts reuse the same payload
// without triggering a second IPC call.
const handoffPromiseCache = new Map<string, Promise<DetachedHandoff>>();

export function fetchDetachedHandoff(handoffId: string): Promise<DetachedHandoff> {
  const existing = handoffPromiseCache.get(handoffId);
  if (existing) return existing;

  const promise = TakeDetachedHandoff(handoffId).then((res) => {
    if (!res) {
      throw new Error("Detached window handoff not found or expired");
    }
    return res;
  });
  handoffPromiseCache.set(handoffId, promise);
  return promise;
}

/** Test-only helper to reset the module-level handoff promise cache. */
export function resetHandoffCacheForTests(): void {
  handoffPromiseCache.clear();
}

// ── Cross-window tab transfer guards ─────────────────────────────────────────
// When a SQL or notebook tab is detached from a workspace window (or re-attached
// from a detached window), its Snowflake tabSession and Python Jupyter kernel
// MUST stay alive and be reused by the destination window. Marking tabId as
// transferring suppresses unmount/close cleanup in both NotebookTab
// (StopNotebookSession) and QueryPage (CloseTabSession) during the handoff.
const transferringTabs = new Map<string, ReturnType<typeof setTimeout>>();

export function markTabTransferring(tabId: string): void {
  if (!tabId) return;
  const prev = transferringTabs.get(tabId);
  if (prev) clearTimeout(prev);
  const timer = setTimeout(() => {
    transferringTabs.delete(tabId);
  }, 5000);
  transferringTabs.set(tabId, timer);
}

export function isTabTransferring(tabId: string): boolean {
  return transferringTabs.has(tabId);
}

export function clearTabTransferring(tabId: string): void {
  const prev = transferringTabs.get(tabId);
  if (prev) clearTimeout(prev);
  transferringTabs.delete(tabId);
}

// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect, vi, beforeEach } from "vitest";

const takeMock = vi.fn();
vi.mock("../../bindings/thaw/internal/app/app", () => ({
  TakeDetachedHandoff: (...args: unknown[]) => takeMock(...args),
}));

import {
  clearTabTransferring,
  fetchDetachedHandoff,
  isTabTransferring,
  markTabTransferring,
  resetHandoffCacheForTests,
} from "./detachedHandoff";

describe("detachedHandoff", () => {
  beforeEach(() => {
    takeMock.mockReset();
    resetHandoffCacheForTests();
    clearTabTransferring("tab-1");
  });

  it("caches TakeDetachedHandoff per handoffId for StrictMode double-mount safety", async () => {
    takeMock.mockResolvedValueOnce({
      id: "h1",
      kind: "tab",
      title: "SQL 1",
      sourceWindowId: "main",
      tabId: "tab-1",
      payload: '{"tab":{"id":"tab-1"}}',
    });

    const [a, b] = await Promise.all([
      fetchDetachedHandoff("h1"),
      fetchDetachedHandoff("h1"),
    ]);
    expect(takeMock).toHaveBeenCalledTimes(1);
    expect(a.id).toBe("h1");
    expect(b).toBe(a);
  });

  it("rejects when TakeDetachedHandoff returns null", async () => {
    takeMock.mockResolvedValueOnce(null);
    await expect(fetchDetachedHandoff("missing")).rejects.toThrow("not found or expired");
  });

  it("tracks transferring tabs and clears cleanly on re-attach", () => {
    expect(isTabTransferring("tab-1")).toBe(false);
    markTabTransferring("tab-1");
    expect(isTabTransferring("tab-1")).toBe(true);
    clearTabTransferring("tab-1");
    expect(isTabTransferring("tab-1")).toBe(false);
  });
});

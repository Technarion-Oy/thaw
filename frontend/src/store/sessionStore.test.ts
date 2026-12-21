// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect, beforeEach, vi } from "vitest";

const getSessionContextMock = vi.fn();
const useWarehouseMock = vi.fn();

vi.mock("../../bindings/thaw/internal/app/connectionservice", () => ({
  GetSessionContext: (...args: unknown[]) => getSessionContextMock(...args),
  ListAvailableRoles: vi.fn().mockResolvedValue([]),
  ListWarehouses: vi.fn().mockResolvedValue([]),
  UseRole: vi.fn().mockResolvedValue(undefined),
  UseWarehouse: (...args: unknown[]) => useWarehouseMock(...args),
  UseDatabase: vi.fn().mockResolvedValue(undefined),
  UseSchema: vi.fn().mockResolvedValue(undefined),
}));

vi.mock("../../bindings/thaw/internal/app/objectsservice", () => ({
  ListDatabases: vi.fn().mockResolvedValue([]),
  ListSchemas: vi.fn().mockResolvedValue([]),
}));

vi.mock("./queryStore", () => ({
  useQueryStore: {
    getState: () => ({ activeTabId: "tab-1" }),
  },
}));

import { useSessionStore } from "./sessionStore";

describe("sessionStore loadContext vs switchWarehouse race", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useSessionStore.getState().reset();
  });

  it("ignores a stale loadContext response that resolves after switchWarehouse", async () => {
    let resolveLoad!: (v: { role: string; warehouse: string; database: string; schema: string }) => void;
    getSessionContextMock.mockReturnValue(
      new Promise((resolve) => {
        resolveLoad = resolve;
      }),
    );
    useWarehouseMock.mockResolvedValue(undefined);

    const pendingLoad = useSessionStore.getState().loadContext("tab-1");
    const ok = await useSessionStore.getState().switchWarehouse("COMPUTE_WH");
    expect(ok).toBe(true);
    expect(useSessionStore.getState().warehouse).toBe("COMPUTE_WH");

    // Now the earlier loadContext resolves with an empty warehouse from before the switch.
    resolveLoad({ role: "SYSADMIN", warehouse: "", database: "DB", schema: "PUBLIC" });
    await pendingLoad;

    expect(useSessionStore.getState().warehouse).toBe("COMPUTE_WH");
    expect(useSessionStore.getState().tabContexts["tab-1"]?.warehouse).toBe("COMPUTE_WH");
  });
});

// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect, beforeEach, vi } from "vitest";
import { useWarehousePromptStore, requestWarehouseAndRetry } from "./warehousePromptStore";

describe("warehousePromptStore", () => {
  beforeEach(() => {
    useWarehousePromptStore.getState().close();
  });

  it("opens with default connect reason and resets on close", () => {
    useWarehousePromptStore.getState().prompt();
    expect(useWarehousePromptStore.getState().open).toBe(true);
    expect(useWarehousePromptStore.getState().reason).toBe("connect");
    expect(useWarehousePromptStore.getState().onSelected).toBeNull();

    useWarehousePromptStore.getState().close();
    expect(useWarehousePromptStore.getState().open).toBe(false);
    expect(useWarehousePromptStore.getState().onSelected).toBeNull();
  });

  it("requestWarehouseAndRetry opens with error reason and retry callback", () => {
    const retry = vi.fn();
    requestWarehouseAndRetry(retry);
    const state = useWarehousePromptStore.getState();
    expect(state.open).toBe(true);
    expect(state.reason).toBe("error");
    expect(state.onSelected).toBe(retry);
  });
});

// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Core IPC & App Lifecycle

import { create } from "zustand";

export type WarehousePromptReason = "connect" | "error";

interface WarehousePromptState {
  open: boolean;
  reason: WarehousePromptReason;
  onSelected: (() => void) | null;
  prompt: (opts?: { reason?: WarehousePromptReason; onSelected?: () => void }) => void;
  close: () => void;
}

export const useWarehousePromptStore = create<WarehousePromptState>((set) => ({
  open: false,
  reason: "connect",
  onSelected: null,
  prompt: (opts) =>
    set({
      open: true,
      reason: opts?.reason ?? "connect",
      onSelected: opts?.onSelected ?? null,
    }),
  close: () => set({ open: false, onSelected: null }),
}));

/**
 * Opens the shared warehouse picker modal explaining that an active warehouse
 * is required, and invokes `onRetry` automatically once the user selects one.
 */
export function requestWarehouseAndRetry(onRetry: () => void): void {
  useWarehousePromptStore.getState().prompt({
    reason: "error",
    onSelected: onRetry,
  });
}

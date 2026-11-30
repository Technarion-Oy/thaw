// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Core IPC & App Lifecycle

import { create } from "zustand";
import type { DeepLinkAction } from "../../bindings/thaw/internal/app/models";

export interface DeepLinkObjectTarget {
  kind: string;
  db: string;
  schema: string;
  name: string;
  args?: string;
  readOnly?: boolean;
  seq: number;
}

export interface QueryHistoryOpenRequest {
  open: boolean;
  queryId?: string;
  seq: number;
}

interface DeepLinkState {
  /** Validated deep link waiting for the user to establish a Snowflake connection. */
  pendingAfterConnect: DeepLinkAction | null;
  /** Mirrors App.tsx's ConnectModal visibility to avoid double-prompting on cold launch. */
  connectModalOpen: boolean;
  /** Pending object-navigation target consumed by Sidebar (survives hidden-sidebar mount). */
  pendingObjectTarget: DeepLinkObjectTarget | null;
  /** Global Query Activity modal visibility + optional initial queryId filter. */
  queryHistoryRequest: QueryHistoryOpenRequest | null;

  setPendingAfterConnect: (action: DeepLinkAction | null) => void;
  setConnectModalOpen: (open: boolean) => void;
  requestObjectNavigation: (target: Omit<DeepLinkObjectTarget, "seq">) => void;
  consumeObjectNavigation: (seq: number) => void;
  openQueryHistory: (queryId?: string) => void;
  closeQueryHistory: () => void;
}

let nextSeq = 1;

export const useDeepLinkStore = create<DeepLinkState>((set) => ({
  pendingAfterConnect: null,
  connectModalOpen: false,
  pendingObjectTarget: null,
  queryHistoryRequest: null,

  setPendingAfterConnect: (action) => set({ pendingAfterConnect: action }),
  setConnectModalOpen: (open) => set({ connectModalOpen: open }),

  requestObjectNavigation: (target) =>
    set({ pendingObjectTarget: { ...target, seq: nextSeq++ } }),

  consumeObjectNavigation: (seq) =>
    set((s) => (s.pendingObjectTarget?.seq === seq ? { pendingObjectTarget: null } : s)),

  openQueryHistory: (queryId) =>
    set({ queryHistoryRequest: { open: true, queryId, seq: nextSeq++ } }),

  closeQueryHistory: () => set({ queryHistoryRequest: null }),
}));

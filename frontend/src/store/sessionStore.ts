// SPDX-License-Identifier: GPL-3.0-or-later

import { create } from "zustand";
import { ListDatabases, ListSchemas } from "../../bindings/thaw/internal/app/objectsservice";
import {
  GetSessionContext,
  ListAvailableRoles,
  ListWarehouses,
  UseRole,
  UseWarehouse,
  UseDatabase,
  UseSchema,
} from "../../bindings/thaw/internal/app/connectionservice";
import { useQueryStore } from "./queryStore";

export interface TabSessionContext {
  role: string;
  warehouse: string;
  database: string;
  schema: string;
}

// Monotonic sequence bumped on every context fetch, explicit switch, or reset
// so an in-flight loadContext started before switchWarehouse/reset can never
// overwrite newer state with a stale empty warehouse.
let contextSeq = 0;

interface SessionState {
  role: string;
  warehouse: string;
  database: string;
  schema: string;
  roles: string[];
  warehouses: string[];
  databases: string[];
  schemas: string[];
  schemasForDatabase: string; // tracks which db the schemas[] list belongs to
  loadingContext: boolean;
  contextLoaded: boolean;
  loadingRoles: boolean;
  loadingWarehouses: boolean;
  loadingDatabases: boolean;
  loadingSchemas: boolean;
  switchingRole: boolean;
  switchingWarehouse: boolean;
  switchingDatabase: boolean;
  switchingSchema: boolean;
  error: string | null;

  // Per-tab session contexts.
  tabContexts: Record<string, TabSessionContext>;

  loadContext: (tabId: string) => Promise<void>;
  setActiveTab: (tabId: string) => void;
  loadRoles: () => Promise<void>;
  loadWarehouses: (force?: boolean) => Promise<void>;
  loadDatabases: () => Promise<void>;
  loadSchemas: () => Promise<void>;
  switchRole: (role: string) => Promise<void>;
  switchWarehouse: (warehouse: string) => Promise<boolean>;
  switchDatabase: (database: string) => Promise<void>;
  switchSchema: (schema: string) => Promise<void>;
  reset: () => void;
  clearError: () => void;
}

export const useSessionStore = create<SessionState>((set, get) => ({
  role: "",
  warehouse: "",
  database: "",
  schema: "",
  roles: [],
  warehouses: [],
  databases: [],
  schemas: [],
  schemasForDatabase: "",
  loadingContext: false,
  contextLoaded: false,
  loadingRoles: false,
  loadingWarehouses: false,
  loadingDatabases: false,
  loadingSchemas: false,
  switchingRole: false,
  switchingWarehouse: false,
  switchingDatabase: false,
  switchingSchema: false,
  error: null,

  tabContexts: {},

  loadContext: async (tabId: string) => {
    const seq = ++contextSeq;
    set({ loadingContext: true });
    try {
      const ctx = await GetSessionContext(tabId);
      if (seq !== contextSeq) return;
      const tabCtx: TabSessionContext = {
        role: ctx.role ?? "",
        warehouse: ctx.warehouse ?? "",
        database: ctx.database ?? "",
        schema: ctx.schema ?? "",
      };
      const prev = get();
      const isActiveTab = useQueryStore.getState().activeTabId === tabId;
      const dbChanged = isActiveTab && ctx.database !== prev.database;
      set((s) => ({
        contextLoaded: true,
        tabContexts: { ...s.tabContexts, [tabId]: tabCtx },
        ...(isActiveTab ? {
          role: ctx.role ?? "",
          warehouse: ctx.warehouse ?? "",
          database: ctx.database ?? "",
          schema: ctx.schema ?? "",
          ...(dbChanged ? { schemas: [], schemasForDatabase: "" } : {}),
        } : {}),
      }));
    } catch {
      // silently ignore — might not be connected yet
    } finally {
      if (seq === contextSeq) {
        set({ loadingContext: false });
      }
    }
  },

  setActiveTab: (tabId: string) => {
    const ctx = get().tabContexts[tabId];
    if (ctx) {
      const dbChanged = ctx.database !== get().database;
      set({
        role: ctx.role,
        warehouse: ctx.warehouse,
        database: ctx.database,
        schema: ctx.schema,
        ...(dbChanged ? { schemas: [], schemasForDatabase: "" } : {}),
      });
    }
  },

  loadRoles: async () => {
    if (get().roles.length > 0) return;
    set({ loadingRoles: true });
    try {
      const roles = (await ListAvailableRoles()) ?? [];
      set({ roles });
    } catch (e) {
      set({ error: String(e) });
    } finally {
      set({ loadingRoles: false });
    }
  },

  loadWarehouses: async (force = false) => {
    if (!force && get().warehouses.length > 0) return;
    if (get().loadingWarehouses) return;
    set({ loadingWarehouses: true });
    try {
      const warehouses = (await ListWarehouses()) ?? [];
      set({ warehouses });
    } catch (e) {
      set({ error: String(e) });
    } finally {
      set({ loadingWarehouses: false });
    }
  },

  loadDatabases: async () => {
    if (get().databases.length > 0) return;
    set({ loadingDatabases: true });
    try {
      const databases = (await ListDatabases()) ?? [];
      set({ databases });
    } catch (e) {
      set({ error: String(e) });
    } finally {
      set({ loadingDatabases: false });
    }
  },

  loadSchemas: async () => {
    const { database, schemasForDatabase } = get();
    if (!database) return;
    if (schemasForDatabase === database && get().schemas.length > 0) return;
    set({ loadingSchemas: true });
    try {
      const schemas = (await ListSchemas(database)) ?? [];
      set({ schemas, schemasForDatabase: database });
    } catch (e) {
      set({ error: String(e) });
    } finally {
      set({ loadingSchemas: false });
    }
  },

  switchRole: async (role) => {
    const tabId = useQueryStore.getState().activeTabId;
    ++contextSeq;
    set({ switchingRole: true, error: null });
    try {
      await UseRole(tabId, role);
      ++contextSeq;
      set((s) => ({
        role,
        tabContexts: { ...s.tabContexts, [tabId]: { ...(s.tabContexts[tabId] ?? { role: "", warehouse: "", database: "", schema: "" }), role } },
      }));
    } catch (e) {
      set({ error: String(e) });
    } finally {
      set({ switchingRole: false });
    }
  },

  switchWarehouse: async (warehouse) => {
    const tabId = useQueryStore.getState().activeTabId;
    ++contextSeq;
    set({ switchingWarehouse: true, error: null });
    try {
      await UseWarehouse(tabId, warehouse);
      ++contextSeq;
      set((s) => ({
        warehouse,
        contextLoaded: true,
        loadingContext: false,
        // Update only the active tab's cached context here — other tabs fetch
        // authoritative server state via loadContext when activated, avoiding
        // showing a warehouse on a tab whose isolated session doesn't have it.
        ...(tabId
          ? {
              tabContexts: {
                ...s.tabContexts,
                [tabId]: {
                  ...(s.tabContexts[tabId] ?? { role: s.role, warehouse: "", database: s.database, schema: s.schema }),
                  warehouse,
                },
              },
            }
          : {}),
      }));
      return true;
    } catch (e) {
      set({ error: String(e) });
      return false;
    } finally {
      set({ switchingWarehouse: false });
    }
  },

  switchDatabase: async (database) => {
    const tabId = useQueryStore.getState().activeTabId;
    ++contextSeq;
    set({ switchingDatabase: true, error: null });
    try {
      await UseDatabase(tabId, database);
      ++contextSeq;
      set((s) => ({
        database,
        schemas: [],
        schemasForDatabase: "",
        schema: "",
        tabContexts: { ...s.tabContexts, [tabId]: { ...(s.tabContexts[tabId] ?? { role: "", warehouse: "", database: "", schema: "" }), database, schema: "" } },
      }));
    } catch (e) {
      set({ error: String(e) });
    } finally {
      set({ switchingDatabase: false });
    }
  },

  switchSchema: async (schema) => {
    const tabId = useQueryStore.getState().activeTabId;
    ++contextSeq;
    set({ switchingSchema: true, error: null });
    try {
      await UseSchema(tabId, schema);
      ++contextSeq;
      set((s) => ({
        schema,
        tabContexts: { ...s.tabContexts, [tabId]: { ...(s.tabContexts[tabId] ?? { role: "", warehouse: "", database: "", schema: "" }), schema } },
      }));
    } catch (e) {
      set({ error: String(e) });
    } finally {
      set({ switchingSchema: false });
    }
  },

  reset: () => {
    ++contextSeq;
    set({
      role: "",
      warehouse: "",
      database: "",
      schema: "",
      roles: [],
      warehouses: [],
      databases: [],
      schemas: [],
      schemasForDatabase: "",
      loadingContext: false,
      contextLoaded: false,
      error: null,
      tabContexts: {},
    });
  },

  clearError: () => set({ error: null }),
}));

// SPDX-License-Identifier: GPL-3.0-or-later

import { create } from "zustand";
import { GetAdminLockedFlags, GetFeatureFlags } from "../../bindings/thaw/internal/app/settingsservice";
import type * as config from "../../bindings/thaw/internal/config/models";

// Optimistic defaults: every feature enabled until the backend responds,
// except opt-in features whose backend default is false (e.g. mcpServer).
const allEnabled: config.FeatureFlags = {
  initialized: true,
  version: 1,
  resultsetExport: true,
  exportTableData: true,
  tableDataImport: true,
  ddlExport: true,
  userRoleManagement: true,
  warehouseManagement: true,
  warehouseCreditUsage: true,
  queryActivityHistory: true,
  integrationsManagement: true,
  backupPoliciesAndSets: true,
  aiInlineCompletions: true,
  schemaMigration: true,
  dbtScaffolding: true,
  dbtProjectBrowser: true,
  erDiagramDesigner: true,
  taskGraphVisualizer: true,
  insertMapping: true,
  insertRow: true,
  codeSnippets: true,
  snowparkNotebooks: true,
  containerServices: true,
  embeddedTerminal: true,
  gitIntegration: true,
  queryProfile: true,
  explainSql: true,
  sqlDiagnostics: true,
  schemaAutocomplete: true,
  ddlHoverTooltips: true,
  snowflakeCLIProfileManager: true,
  multiCellCopy: true,
  cellDetailPanel: true,
  columnReorder: true,
  fileWatcher: true,
  columnManagement: true,
  mcpServer: false,
  queryLog: false,
};

// allLocked default: nothing is admin-locked.
const nothingLocked: config.FeatureFlags = {
  initialized: false,
  version: 0,
  resultsetExport: false,
  exportTableData: false,
  tableDataImport: false,
  ddlExport: false,
  userRoleManagement: false,
  warehouseManagement: false,
  warehouseCreditUsage: false,
  queryActivityHistory: false,
  integrationsManagement: false,
  backupPoliciesAndSets: false,
  aiInlineCompletions: false,
  schemaMigration: false,
  dbtScaffolding: false,
  dbtProjectBrowser: false,
  erDiagramDesigner: false,
  taskGraphVisualizer: false,
  insertMapping: false,
  insertRow: false,
  codeSnippets: false,
  snowparkNotebooks: false,
  containerServices: false,
  embeddedTerminal: false,
  gitIntegration: false,
  queryProfile: false,
  explainSql: false,
  sqlDiagnostics: false,
  schemaAutocomplete: false,
  ddlHoverTooltips: false,
  snowflakeCLIProfileManager: false,
  multiCellCopy: false,
  cellDetailPanel: false,
  columnReorder: false,
  fileWatcher: false,
  columnManagement: false,
  mcpServer: false,
  queryLog: false,
};

interface FeatureFlagsState {
  flags: config.FeatureFlags;
  /** Which flags are controlled by IT admin and cannot be changed by the user. */
  locked: config.FeatureFlags;
  /** Reload flags from the backend (call after SaveFeatureFlags). */
  load: () => Promise<void>;
}

export const useFeatureFlagsStore = create<FeatureFlagsState>((set) => ({
  flags: allEnabled,
  locked: nothingLocked,
  load: async () => {
    const [flags, locked] = await Promise.all([GetFeatureFlags(), GetAdminLockedFlags()]);
    set({ flags, locked });
  },
}));

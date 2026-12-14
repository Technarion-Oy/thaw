// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: SQL Editor & Diagnostics

import { UC, quoteIfNecessary as quoteIfNec } from "./sqlEditorUtils";
import type { KnownObject } from "../../store/objectStore";

/**
 * Schema-scoped object kinds emitted by `internal/sqlgrammar` (`Kind*` constants)
 * that map directly to `objectStore.objects[i].kind` (uppercased).
 */
export const SCHEMA_SCOPED_COMPLETION_KINDS = new Set<string>([
  "table",
  "view",
  "dynamic table",
  "external table",
  "iceberg table",
  "hybrid table",
  "event table",
  "materialized view",
  "semantic view",
  "stage",
  "file format",
  "function",
  "external function",
  "data metric function",
  "procedure",
  "sequence",
  "stream",
  "task",
  "pipe",
  "alert",
  "secret",
  "tag",
  "network rule",
  "streamlit",
  "notebook",
  "image repository",
  "service",
  "model",
  "dataset",
  "cortex search service",
  "agent",
  "git repository",
  "dbt project",
  "snapshot",
  "masking policy",
  "row access policy",
  "aggregation policy",
  "authentication policy",
  "join policy",
  "packages policy",
  "password policy",
  "privacy policy",
  "projection policy",
  "session policy",
  "storage lifecycle policy",
  "contact",
  "mcp server",
  "gateway",
]);

/**
 * Account- and database-scoped named kinds emitted by `internal/sqlgrammar`
 * (`Kind*` constants) that have dedicated catalog/metadata sources (or represent
 * a specific non-generic object kind slot).
 */
export const ACCOUNT_AND_SPECIAL_KINDS = new Set<string>([
  "role",
  "database role",
  "application role",
  "service role",
  "user",
  "share",
  "warehouse",
  "database",
  "schema",
  "compute pool",
  "integration",
  "security integration",
  "resource monitor",
  "external volume",
  "connection",
  "failover group",
  "replication group",
  "application",
  "application package",
  "data exchange listing",
  "network policy",
]);

/** Returns true when label is a specific grammar object kind (not generic "identifier"/"expression"). */
export function isNamedCompletionKind(label: string): boolean {
  const lower = label.toLowerCase();
  return ACCOUNT_AND_SPECIAL_KINDS.has(lower) || SCHEMA_SCOPED_COMPLETION_KINDS.has(lower);
}

/** Filters grammarExpected.kinds to only the specific named kinds. */
export function extractNamedKinds(kinds: readonly string[] | null | undefined): string[] {
  if (!kinds || kinds.length === 0) return [];
  const out: string[] = [];
  const seen = new Set<string>();
  for (const k of kinds) {
    const lower = k.toLowerCase();
    if (isNamedCompletionKind(lower) && !seen.has(lower)) {
      seen.add(lower);
      out.push(lower);
    }
  }
  return out;
}

/**
 * Returns true when the current statement is an access-management statement
 * whose grammar-driven keyword/kind slots should suppress generic keyword/table
 * clutter (e.g. `GRANT ROLE SYSADMIN TO |` offers only `ROLE` / `USER`).
 */
export function isAccessManagementStatement(stmt: string): boolean {
  const trimmed = stmt.replace(/^(?:\s|--[^\n]*\n|\/\/[^\n]*\n|\/\*[\s\S]*?\*\/)+/, "");
  return /^(?:GRANT|REVOKE|SHOW\s+(?:FUTURE\s+)?GRANTS|USE\s+(?:ROLE|SECONDARY\s+ROLES)|(?:CREATE\s+(?:OR\s+(?:REPLACE|ALTER)\s+)?|ALTER\s+|DROP\s+|DESC(?:RIBE)?\s+)(?:USER|ROLE|DATABASE\s+ROLE))\b/i.test(
    trimmed,
  );
}

/** Returns true when the statement is `USE ROLE` or `USE SECONDARY ROLES`. */
export function isUseRoleStatement(stmt: string): boolean {
  const trimmed = stmt.replace(/^(?:\s|--[^\n]*\n|\/\/[^\n]*\n|\/\*[\s\S]*?\*\/)+/, "");
  return /^USE\s+(?:ROLE|SECONDARY\s+ROLES)\b/i.test(trimmed);
}

export interface KindCatalogSnapshot {
  roles: string[];
  users: string[];
  shares: string[];
  warehouses: string[];
  computePools: string[];
  integrations: string[];
  securityIntegrations: string[];
  externalVolumes: string[];
  databaseRoles: string[];
  activeDb: string;
  activeSchema: string;
  databases: string[];
  schemas: { db: string; name: string }[];
  objects: KnownObject[];
}

export interface CompletionItemDraft {
  label: string;
  kindKey: "role" | "user" | "share" | "warehouse" | "database" | "schema" | "object" | "keyword";
  objectKind?: string;
  insertText: string;
  sortText: string;
  detail: string;
}

/**
 * Builds deduplicated, kind-aware completion items for the named kinds reported
 * by `GrammarExpected.kinds`. Pure function so every command form can be tested
 * deterministically in Vitest without a Wails runtime.
 */
export function buildKindCompletionDrafts(
  namedKinds: readonly string[],
  catalog: KindCatalogSnapshot,
): CompletionItemDraft[] {
  const items: CompletionItemDraft[] = [];
  const seen = new Set<string>();
  const push = (item: CompletionItemDraft) => {
    const key = `${item.detail}\0${UC(item.label)}`;
    if (seen.has(key)) return;
    seen.add(key);
    items.push(item);
  };

  const activeDbUC = UC(catalog.activeDb);
  const activeSchemaUC = UC(catalog.activeSchema);

  for (const kind of namedKinds) {
    switch (kind) {
      case "role":
        for (const r of catalog.roles) {
          push({
            label: r,
            kindKey: "role",
            insertText: quoteIfNec(r),
            sortText: "00_kind_01_" + r,
            detail: "ROLE",
          });
        }
        break;

      case "user":
        for (const u of catalog.users) {
          push({
            label: u,
            kindKey: "user",
            insertText: quoteIfNec(u),
            sortText: "00_kind_01_" + u,
            detail: "USER",
          });
        }
        break;

      case "database role":
        for (const dr of catalog.databaseRoles) {
          push({
            label: dr,
            kindKey: "role",
            insertText: quoteIfNec(dr),
            sortText: "00_kind_01_" + dr,
            detail: catalog.activeDb ? `DATABASE ROLE · ${catalog.activeDb}` : "DATABASE ROLE",
          });
        }
        // Offer databases so the user can type `<db>.<role>` qualification.
        for (const db of catalog.databases) {
          push({
            label: db,
            kindKey: "database",
            insertText: quoteIfNec(db),
            sortText: "01_qual_" + db,
            detail: "DATABASE · qualify database role",
          });
        }
        break;

      case "share":
        for (const sh of catalog.shares) {
          push({
            label: sh,
            kindKey: "share",
            insertText: quoteIfNec(sh),
            sortText: "00_kind_01_" + sh,
            detail: "SHARE",
          });
        }
        break;

      case "warehouse":
        for (const wh of catalog.warehouses) {
          push({
            label: wh,
            kindKey: "warehouse",
            insertText: quoteIfNec(wh),
            sortText: "00_kind_01_" + wh,
            detail: "WAREHOUSE",
          });
        }
        break;

      case "compute pool":
        for (const cp of catalog.computePools) {
          push({
            label: cp,
            kindKey: "warehouse",
            insertText: quoteIfNec(cp),
            sortText: "00_kind_01_" + cp,
            detail: "COMPUTE POOL",
          });
        }
        break;

      case "integration":
        for (const name of catalog.integrations) {
          push({
            label: name,
            kindKey: "object",
            objectKind: "INTEGRATION",
            insertText: quoteIfNec(name),
            sortText: "00_kind_01_" + name,
            detail: "INTEGRATION",
          });
        }
        break;

      case "security integration":
        for (const name of catalog.securityIntegrations) {
          push({
            label: name,
            kindKey: "object",
            objectKind: "INTEGRATION",
            insertText: quoteIfNec(name),
            sortText: "00_kind_01_" + name,
            detail: "SECURITY INTEGRATION",
          });
        }
        break;

      case "external volume":
        for (const name of catalog.externalVolumes) {
          push({
            label: name,
            kindKey: "object",
            objectKind: "EXTERNAL VOLUME",
            insertText: quoteIfNec(name),
            sortText: "00_kind_01_" + name,
            detail: "EXTERNAL VOLUME",
          });
        }
        break;

      case "database":
        for (const db of catalog.databases) {
          push({
            label: db,
            kindKey: "database",
            insertText: quoteIfNec(db),
            sortText: "00_kind_01_" + db,
            detail: "DATABASE",
          });
        }
        break;

      case "schema":
        for (const s of catalog.schemas) {
          const inActive = activeDbUC !== "" && UC(s.db) === activeDbUC;
          push({
            label: s.name,
            kindKey: "schema",
            insertText: quoteIfNec(s.name),
            sortText: (inActive ? "00_kind_01_" : "00_kind_02_") + s.name,
            detail: `SCHEMA · ${s.db}`,
          });
        }
        for (const db of catalog.databases) {
          push({
            label: db,
            kindKey: "database",
            insertText: quoteIfNec(db),
            sortText: "01_qual_" + db,
            detail: "DATABASE",
          });
        }
        break;

      case "service role":
        // Offer known services so the user can type `<service>!<service_role>`.
        for (const o of catalog.objects) {
          if (UC(o.kind) !== "SERVICE") continue;
          const inActive =
            activeDbUC !== "" && UC(o.db) === activeDbUC &&
            activeSchemaUC !== "" && UC(o.schema) === activeSchemaUC;
          push({
            label: o.name,
            kindKey: "object",
            objectKind: o.kind,
            insertText: quoteIfNec(o.name),
            sortText: (inActive ? "00_kind_01_" : "00_kind_02_") + o.name,
            detail: `SERVICE · ${o.db}.${o.schema}`,
          });
        }
        break;

      default:
        if (SCHEMA_SCOPED_COMPLETION_KINDS.has(kind)) {
          const wantKind = UC(kind);
          for (const o of catalog.objects) {
            if (UC(o.kind) !== wantKind) continue;
            const inActive =
              activeDbUC !== "" && UC(o.db) === activeDbUC &&
              activeSchemaUC !== "" && UC(o.schema) === activeSchemaUC;
            push({
              label: o.name,
              kindKey: "object",
              objectKind: o.kind,
              insertText: quoteIfNec(o.name),
              sortText: (inActive ? "00_kind_01_" : "00_kind_02_") + o.name,
              detail: `${o.kind} · ${o.db}.${o.schema}`,
            });
          }
          // Also offer schemas & databases so the user can type `<db>.<schema>.<obj>`.
          for (const s of catalog.schemas) {
            const inActive = activeDbUC !== "" && UC(s.db) === activeDbUC;
            push({
              label: s.name,
              kindKey: "schema",
              insertText: quoteIfNec(s.name),
              sortText: (inActive ? "01_qual_01_" : "01_qual_02_") + s.name,
              detail: `SCHEMA · ${s.db}`,
            });
          }
          for (const db of catalog.databases) {
            push({
              label: db,
              kindKey: "database",
              insertText: quoteIfNec(db),
              sortText: "01_qual_03_" + db,
              detail: "DATABASE",
            });
          }
        }
        break;
    }
  }

  return items;
}

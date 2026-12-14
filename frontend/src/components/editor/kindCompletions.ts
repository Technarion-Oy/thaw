// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: SQL Editor & Diagnostics

import { UC, quoteIfNecessary as quoteIfNec } from "./sqlEditorUtils";
import { kindSupportsDdl } from "../../utils/objectDdl";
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
  "model monitor",
  "dataset",
  "cortex search service",
  "agent",
  "external agent",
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

/** Kinds that do not support `GET_DDL` in hover Cmd/Ctrl-link mode. */
const HOVER_NO_DDL_KINDS = new Set<string>([
  "ERROR",
  "WARNING",
  "COLUMN",
  "ROLE",
  "DATABASE ROLE",
  "APPLICATION ROLE",
  "SERVICE ROLE",
  "WAREHOUSE",
  "SHARE",
  "COMPUTE POOL",
  "INTEGRATION",
  "SECURITY INTEGRATION",
  "EXTERNAL VOLUME",
  "FUNCTION",
  "PROCEDURE",
  "EXTERNAL FUNCTION",
  "DATA METRIC FUNCTION",
]);

/** Table flavors accepted by Snowflake `DESC TABLE` / `GRANT ... ON TABLE`. */
const TABLE_FLAVORS = new Set<string>([
  "TABLE",
  "DYNAMIC TABLE",
  "EXTERNAL TABLE",
  "ICEBERG TABLE",
  "HYBRID TABLE",
  "EVENT TABLE",
]);

/** View flavors accepted by Snowflake `DESC VIEW`. */
const VIEW_FLAVORS = new Set<string>([
  "VIEW",
  "MATERIALIZED VIEW",
  "SEMANTIC VIEW",
]);

/** Returns true when hovering with Cmd/Ctrl should underline & fetch DDL for kind. */
export function hoverObjectSupportsDdl(kind: string | null | undefined): boolean {
  if (!kind) return false;
  const up = kind.toUpperCase().trim();
  if (up === "USER" || up === "DATABASE" || up === "SCHEMA") return true;
  if (HOVER_NO_DDL_KINDS.has(up)) return false;
  return kindSupportsDdl(up);
}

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

/** Returns true when the current statement is a `DESC` or `DESCRIBE` command. */
export function isDescribeStatement(stmt: string): boolean {
  const trimmed = stmt.replace(/^(?:\s|--[^\n]*\n|\/\/[^\n]*\n|\/\*[\s\S]*?\*\/)+/, "");
  return /^DESC(?:RIBE)?\b/i.test(trimmed);
}

/**
 * Returns true when pure keyword slots in this statement should offer only the
 * grammar-expected keywords (suppressing the 300-word generic dump).
 */
export function isKindFocusedStatement(stmt: string): boolean {
  return isAccessManagementStatement(stmt) || isDescribeStatement(stmt);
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

export interface HoverIdentPart {
  text: string;
  quoted: boolean;
}

export interface ResolvedHoverObject {
  db: string;
  schema: string;
  kind: string;
  name: string;
}

function identPartMatches(part: HoverIdentPart, candidate: string): boolean {
  if (part.quoted) return part.text === candidate;
  return UC(part.text) === UC(candidate);
}

/**
 * Resolves a hovered identifier against account/database/schema catalog lists
 * when the grammar reports a non-`objectStore.objects` kind (e.g. `DESC DATABASE`,
 * `DESC SCHEMA`, `DESC WAREHOUSE`, `DESC USER`, `GRANT ROLE`, `TO USER`, `DESC SHARE`).
 */
export function resolveNonStoreHoverObject(
  parts: readonly HoverIdentPart[],
  namedKinds: readonly string[],
  catalog: KindCatalogSnapshot,
): ResolvedHoverObject | null {
  if (parts.length === 0 || namedKinds.length === 0) return null;

  for (const kind of namedKinds) {
    switch (kind) {
      case "database": {
        if (parts.length !== 1) break;
        const hit = catalog.databases.find((db) => identPartMatches(parts[0], db));
        if (hit) return { db: "", schema: "", kind: "DATABASE", name: hit };
        break;
      }

      case "schema": {
        let targetDb = catalog.activeDb;
        let schemaPart = parts[0];
        if (parts.length === 2) {
          const dbHit = catalog.databases.find((db) => identPartMatches(parts[0], db));
          targetDb = dbHit ?? parts[0].text;
          schemaPart = parts[1];
        } else if (parts.length !== 1 || !targetDb) {
          break;
        }
        const hit = catalog.schemas.find(
          (s) => UC(s.db) === UC(targetDb) && identPartMatches(schemaPart, s.name),
        );
        if (hit) return { db: hit.db, schema: "", kind: "SCHEMA", name: hit.name };
        break;
      }

      case "user": {
        if (parts.length !== 1) break;
        const hit = catalog.users.find((u) => identPartMatches(parts[0], u));
        if (hit) return { db: "", schema: "", kind: "USER", name: hit };
        break;
      }

      case "role": {
        if (parts.length !== 1) break;
        const hit = catalog.roles.find((r) => identPartMatches(parts[0], r));
        if (hit) return { db: "", schema: "", kind: "ROLE", name: hit };
        break;
      }

      case "database role": {
        const dbName = parts.length === 2 ? parts[0].text : catalog.activeDb;
        const rolePart = parts.length === 2 ? parts[1] : parts[0];
        if (!dbName || parts.length > 2) break;
        const hit = catalog.databaseRoles.find((dr) => identPartMatches(rolePart, dr));
        if (hit) return { db: dbName, schema: "", kind: "DATABASE ROLE", name: hit };
        break;
      }

      case "warehouse": {
        if (parts.length !== 1) break;
        const hit = catalog.warehouses.find((wh) => identPartMatches(parts[0], wh));
        if (hit) return { db: "", schema: "", kind: "WAREHOUSE", name: hit };
        break;
      }

      case "share": {
        const sharePart = parts[parts.length - 1];
        const hit = catalog.shares.find((sh) => identPartMatches(sharePart, sh));
        if (hit) return { db: "", schema: "", kind: "SHARE", name: hit };
        break;
      }

      case "compute pool": {
        if (parts.length !== 1) break;
        const hit = catalog.computePools.find((cp) => identPartMatches(parts[0], cp));
        if (hit) return { db: "", schema: "", kind: "COMPUTE POOL", name: hit };
        break;
      }

      case "integration": {
        if (parts.length !== 1) break;
        const hit = catalog.integrations.find((n) => identPartMatches(parts[0], n));
        if (hit) return { db: "", schema: "", kind: "INTEGRATION", name: hit };
        break;
      }

      case "security integration": {
        if (parts.length !== 1) break;
        const hit = catalog.securityIntegrations.find((n) => identPartMatches(parts[0], n));
        if (hit) return { db: "", schema: "", kind: "SECURITY INTEGRATION", name: hit };
        break;
      }

      case "external volume": {
        if (parts.length !== 1) break;
        const hit = catalog.externalVolumes.find((n) => identPartMatches(parts[0], n));
        if (hit) return { db: "", schema: "", kind: "EXTERNAL VOLUME", name: hit };
        break;
      }
    }
  }
  return null;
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
            const objKind = UC(o.kind);
            const exactMatch = objKind === wantKind;
            const flavorMatch =
              (wantKind === "TABLE" && TABLE_FLAVORS.has(objKind)) ||
              (wantKind === "VIEW" && VIEW_FLAVORS.has(objKind));
            if (!exactMatch && !flavorMatch) continue;
            const inActive =
              activeDbUC !== "" && UC(o.db) === activeDbUC &&
              activeSchemaUC !== "" && UC(o.schema) === activeSchemaUC;
            const rank = exactMatch
              ? (inActive ? "00_kind_01_" : "00_kind_02_")
              : (inActive ? "00_kind_03_" : "00_kind_04_");
            push({
              label: o.name,
              kindKey: "object",
              objectKind: o.kind,
              insertText: quoteIfNec(o.name),
              sortText: rank + o.name,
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

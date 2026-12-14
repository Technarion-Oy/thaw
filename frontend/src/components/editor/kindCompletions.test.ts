// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from "vitest";
import {
  buildKindCompletionDrafts,
  extractNamedKinds,
  isAccessManagementStatement,
  isUseRoleStatement,
  type KindCatalogSnapshot,
} from "./kindCompletions";

const sampleCatalog: KindCatalogSnapshot = {
  roles: ["SYSADMIN", "ACCOUNTADMIN", "my role"],
  users: ["video_user", "alice"],
  shares: ["OUTBOUND_SHARE"],
  warehouses: ["COMPUTE_WH", "ANALYTICS_WH"],
  computePools: ["GPU_POOL"],
  integrations: ["MY_INT"],
  securityIntegrations: ["OAUTH_INT"],
  externalVolumes: ["S3_VOL"],
  databaseRoles: ["READER_DR", "WRITER_DR"],
  activeDb: "ANALYTICS",
  activeSchema: "PUBLIC",
  databases: ["ANALYTICS", "RAW"],
  schemas: [
    { db: "ANALYTICS", name: "PUBLIC" },
    { db: "RAW", name: "LANDING" },
  ],
  objects: [
    { db: "ANALYTICS", schema: "PUBLIC", name: "ORDERS", kind: "TABLE" },
    { db: "RAW", schema: "LANDING", name: "EVENTS", kind: "TABLE" },
    { db: "ANALYTICS", schema: "PUBLIC", name: "V_ORDERS", kind: "VIEW" },
    { db: "ANALYTICS", schema: "PUBLIC", name: "MY_STAGE", kind: "STAGE" },
    { db: "ANALYTICS", schema: "PUBLIC", name: "SSN_MASK", kind: "MASKING POLICY" },
    { db: "ANALYTICS", schema: "PUBLIC", name: "ML_SVC", kind: "SERVICE" },
  ],
};

describe("kindCompletions", () => {
  it("extractNamedKinds filters out generic kinds and deduplicates", () => {
    expect(extractNamedKinds(["role", "identifier", "StringLit", "user", "ROLE"])).toEqual([
      "role",
      "user",
    ]);
    expect(extractNamedKinds(["identifier", "expression", ","])).toEqual([]);
    expect(extractNamedKinds(null)).toEqual([]);
  });

  it("identifies access-management statements even after leading comments", () => {
    expect(isAccessManagementStatement("GRANT ROLE SYSADMIN TO USER alice")).toBe(true);
    expect(isAccessManagementStatement("-- comment\nREVOKE SELECT ON TABLE t FROM ROLE r")).toBe(true);
    expect(isAccessManagementStatement("SHOW GRANTS TO USER alice")).toBe(true);
    expect(isAccessManagementStatement("SHOW FUTURE GRANTS IN SCHEMA s")).toBe(true);
    expect(isAccessManagementStatement("USE ROLE SYSADMIN")).toBe(true);
    expect(isAccessManagementStatement("USE SECONDARY ROLES ALL")).toBe(true);
    expect(isAccessManagementStatement("CREATE OR REPLACE USER alice")).toBe(true);
    expect(isAccessManagementStatement("ALTER DATABASE ROLE db.dr RENAME TO dr2")).toBe(true);
    expect(isAccessManagementStatement("DESC USER alice")).toBe(true);
    expect(isAccessManagementStatement("SELECT * FROM ORDERS")).toBe(false);
    expect(isAccessManagementStatement("CREATE TABLE t (id INT)")).toBe(false);
  });

  it("identifies USE ROLE / USE SECONDARY ROLES statements", () => {
    expect(isUseRoleStatement("USE ROLE SYSADMIN")).toBe(true);
    expect(isUseRoleStatement("USE SECONDARY ROLES ALL")).toBe(true);
    expect(isUseRoleStatement("GRANT ROLE SYSADMIN TO USER alice")).toBe(false);
  });

  it("offers roles with quoting for space-containing names", () => {
    const items = buildKindCompletionDrafts(["role"], sampleCatalog);
    expect(items.map((i) => i.label)).toEqual(["SYSADMIN", "ACCOUNTADMIN", "my role"]);
    expect(items.find((i) => i.label === "my role")?.insertText).toBe('"my role"');
    expect(items.every((i) => i.detail === "ROLE")).toBe(true);
  });

  it("offers users for user kind", () => {
    const items = buildKindCompletionDrafts(["user"], sampleCatalog);
    expect(items.map((i) => i.label)).toEqual(["video_user", "alice"]);
    expect(items.every((i) => i.detail === "USER")).toBe(true);
  });

  it("offers active database roles plus databases for database role kind", () => {
    const items = buildKindCompletionDrafts(["database role"], sampleCatalog);
    const labels = items.map((i) => i.label);
    expect(labels).toContain("READER_DR");
    expect(labels).toContain("WRITER_DR");
    expect(labels).toContain("ANALYTICS");
    expect(labels).toContain("RAW");
    expect(items.find((i) => i.label === "READER_DR")?.detail).toBe("DATABASE ROLE · ANALYTICS");
  });

  it("offers shares, warehouses, compute pools, and integrations by kind", () => {
    expect(buildKindCompletionDrafts(["share"], sampleCatalog).map((i) => i.label)).toEqual([
      "OUTBOUND_SHARE",
    ]);
    expect(buildKindCompletionDrafts(["warehouse"], sampleCatalog).map((i) => i.label)).toEqual([
      "COMPUTE_WH",
      "ANALYTICS_WH",
    ]);
    expect(buildKindCompletionDrafts(["compute pool"], sampleCatalog).map((i) => i.label)).toEqual([
      "GPU_POOL",
    ]);
    expect(
      buildKindCompletionDrafts(["security integration"], sampleCatalog).map((i) => i.label),
    ).toEqual(["OAUTH_INT"]);
  });

  it("filters schema-scoped objects to the requested kind and prioritizes active schema", () => {
    const tables = buildKindCompletionDrafts(["table"], sampleCatalog);
    const tableLabels = tables.filter((i) => i.detail.startsWith("TABLE")).map((i) => i.label);
    expect(tableLabels).toEqual(["ORDERS", "EVENTS"]);
    expect(tables.some((i) => i.label === "V_ORDERS")).toBe(false);
    const activeSort = tables.find((i) => i.label === "ORDERS")!.sortText;
    const otherSort = tables.find((i) => i.label === "EVENTS")!.sortText;
    expect(activeSort < otherSort).toBe(true);

    const policies = buildKindCompletionDrafts(["masking policy"], sampleCatalog);
    expect(policies.filter((i) => i.detail.startsWith("MASKING POLICY")).map((i) => i.label)).toEqual([
      "SSN_MASK",
    ]);
  });

  it("offers services as prefixes for service role kind", () => {
    const items = buildKindCompletionDrafts(["service role"], sampleCatalog);
    expect(items.map((i) => i.label)).toEqual(["ML_SVC"]);
  });
});

// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from "vitest";
import {
  buildKindCompletionDrafts,
  extractNamedKinds,
  hoverObjectSupportsDdl,
  isAccessManagementStatement,
  isDescribeStatement,
  isKindFocusedStatement,
  isUseRoleStatement,
  resolveNonStoreHoverObject,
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
    { db: "ANALYTICS", schema: "PUBLIC", name: "DYN_ORDERS", kind: "DYNAMIC TABLE" },
    { db: "RAW", schema: "LANDING", name: "EVENTS", kind: "TABLE" },
    { db: "ANALYTICS", schema: "PUBLIC", name: "V_ORDERS", kind: "VIEW" },
    { db: "ANALYTICS", schema: "PUBLIC", name: "MV_ORDERS", kind: "MATERIALIZED VIEW" },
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

  it("includes table/view flavors when completing generic table/view kinds, ranked after exact matches", () => {
    const tables = buildKindCompletionDrafts(["table"], sampleCatalog);
    const exactSort = tables.find((i) => i.label === "ORDERS")!.sortText;
    const dynSort = tables.find((i) => i.label === "DYN_ORDERS")!.sortText;
    expect(dynSort).toBeDefined();
    expect(exactSort < dynSort).toBe(true);

    const views = buildKindCompletionDrafts(["view"], sampleCatalog);
    const viewSort = views.find((i) => i.label === "V_ORDERS")!.sortText;
    const mvSort = views.find((i) => i.label === "MV_ORDERS")!.sortText;
    expect(mvSort).toBeDefined();
    expect(viewSort < mvSort).toBe(true);
    expect(views.some((i) => i.label === "ORDERS")).toBe(false);
  });

  it("identifies DESC / DESCRIBE and kind-focused statements", () => {
    expect(isDescribeStatement("desc table xyz")).toBe(true);
    expect(isDescribeStatement("DESCRIBE TABLE xyz")).toBe(true);
    expect(isDescribeStatement("-- leading\ndesc warehouse wh")).toBe(true);
    expect(isDescribeStatement("SELECT a FROM t ORDER BY a DESC")).toBe(false);
    expect(isKindFocusedStatement("desc table xyz")).toBe(true);
    expect(isKindFocusedStatement("GRANT ROLE r TO USER u")).toBe(true);
    expect(isKindFocusedStatement("SELECT * FROM xyz")).toBe(false);
  });

  it("reports DDL hover support accurately for store and non-store kinds", () => {
    expect(hoverObjectSupportsDdl("TABLE")).toBe(true);
    expect(hoverObjectSupportsDdl("VIEW")).toBe(true);
    expect(hoverObjectSupportsDdl("DATABASE")).toBe(true);
    expect(hoverObjectSupportsDdl("SCHEMA")).toBe(true);
    expect(hoverObjectSupportsDdl("USER")).toBe(true);
    expect(hoverObjectSupportsDdl("ROLE")).toBe(false);
    expect(hoverObjectSupportsDdl("DATABASE ROLE")).toBe(false);
    expect(hoverObjectSupportsDdl("WAREHOUSE")).toBe(false);
    expect(hoverObjectSupportsDdl("SHARE")).toBe(false);
    expect(hoverObjectSupportsDdl("FUNCTION")).toBe(false);
    expect(hoverObjectSupportsDdl("PROCEDURE")).toBe(false);
    expect(hoverObjectSupportsDdl("ERROR")).toBe(false);
    expect(hoverObjectSupportsDdl("WARNING")).toBe(false);
    expect(hoverObjectSupportsDdl("COLUMN")).toBe(false);
  });

  it("resolves non-store hovered identifiers for DESC / GRANT statements", () => {
    expect(
      resolveNonStoreHoverObject([{ text: "analytics", quoted: false }], ["database"], sampleCatalog),
    ).toEqual({ db: "", schema: "", kind: "DATABASE", name: "ANALYTICS" });

    expect(
      resolveNonStoreHoverObject([{ text: "public", quoted: false }], ["schema"], sampleCatalog),
    ).toEqual({ db: "ANALYTICS", schema: "", kind: "SCHEMA", name: "PUBLIC" });

    expect(
      resolveNonStoreHoverObject(
        [{ text: "raw", quoted: false }, { text: "landing", quoted: false }],
        ["schema"],
        sampleCatalog,
      ),
    ).toEqual({ db: "RAW", schema: "", kind: "SCHEMA", name: "LANDING" });

    expect(
      resolveNonStoreHoverObject([{ text: "VIDEO_USER", quoted: false }], ["user"], sampleCatalog),
    ).toEqual({ db: "", schema: "", kind: "USER", name: "video_user" });

    // Quoted identifiers compare case-sensitively.
    expect(
      resolveNonStoreHoverObject([{ text: "VIDEO_USER", quoted: true }], ["user"], sampleCatalog),
    ).toBeNull();
    expect(
      resolveNonStoreHoverObject([{ text: "video_user", quoted: true }], ["user"], sampleCatalog),
    ).toEqual({ db: "", schema: "", kind: "USER", name: "video_user" });

    expect(
      resolveNonStoreHoverObject([{ text: "sysadmin", quoted: false }], ["role"], sampleCatalog),
    ).toEqual({ db: "", schema: "", kind: "ROLE", name: "SYSADMIN" });

    expect(
      resolveNonStoreHoverObject(
        [{ text: "ANALYTICS", quoted: false }, { text: "reader_dr", quoted: false }],
        ["database role"],
        sampleCatalog,
      ),
    ).toEqual({ db: "ANALYTICS", schema: "", kind: "DATABASE ROLE", name: "READER_DR" });

    expect(
      resolveNonStoreHoverObject([{ text: "compute_wh", quoted: false }], ["warehouse"], sampleCatalog),
    ).toEqual({ db: "", schema: "", kind: "WAREHOUSE", name: "COMPUTE_WH" });

    expect(
      resolveNonStoreHoverObject([{ text: "outbound_share", quoted: false }], ["share"], sampleCatalog),
    ).toEqual({ db: "", schema: "", kind: "SHARE", name: "OUTBOUND_SHARE" });

    expect(
      resolveNonStoreHoverObject([{ text: "gpu_pool", quoted: false }], ["compute pool"], sampleCatalog),
    ).toEqual({ db: "", schema: "", kind: "COMPUTE POOL", name: "GPU_POOL" });

    expect(
      resolveNonStoreHoverObject([{ text: "my_int", quoted: false }], ["integration"], sampleCatalog),
    ).toEqual({ db: "", schema: "", kind: "INTEGRATION", name: "MY_INT" });

    expect(
      resolveNonStoreHoverObject([{ text: "oauth_int", quoted: false }], ["security integration"], sampleCatalog),
    ).toEqual({ db: "", schema: "", kind: "SECURITY INTEGRATION", name: "OAUTH_INT" });

    expect(
      resolveNonStoreHoverObject([{ text: "s3_vol", quoted: false }], ["external volume"], sampleCatalog),
    ).toEqual({ db: "", schema: "", kind: "EXTERNAL VOLUME", name: "S3_VOL" });
  });
});

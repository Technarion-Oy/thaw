// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect } from "vitest";
import {
  normalizeSnowflakeAccount,
  accountsMatch,
  describeDeepLink,
  buildObjectDeepLink,
  buildQueryHistoryDeepLink,
} from "./deepLink";

describe("normalizeSnowflakeAccount", () => {
  it("normalizes casing, protocol, trailing slashes, and Snowflake domain suffixes", () => {
    expect(normalizeSnowflakeAccount("ACME-PROD")).toBe("acme-prod");
    expect(normalizeSnowflakeAccount("  acme-prod.snowflakecomputing.com  ")).toBe("acme-prod");
    expect(normalizeSnowflakeAccount("https://XY12345.EU-WEST-1.snowflakecomputing.com/")).toBe("xy12345.eu-west-1");
    expect(normalizeSnowflakeAccount("xy12345.eu-west-1.privatelink.snowflakecomputing.com")).toBe("xy12345.eu-west-1");
    expect(normalizeSnowflakeAccount("")).toBe("");
  });
});

describe("accountsMatch", () => {
  it("returns true when link omits account", () => {
    expect(accountsMatch("", "acme-prod")).toBe(true);
    expect(accountsMatch(undefined, "acme-prod")).toBe(true);
  });

  it("matches equivalent account representations case-insensitively", () => {
    expect(accountsMatch("acme-prod", "ACME-PROD.snowflakecomputing.com")).toBe(true);
    expect(accountsMatch("xy12345.eu-west-1", "https://xy12345.eu-west-1.privatelink.snowflakecomputing.com")).toBe(true);
  });

  it("detects account mismatch and empty connected account", () => {
    expect(accountsMatch("acme-prod", "acme-dev")).toBe(false);
    expect(accountsMatch("acme-prod", "")).toBe(false);
  });
});

describe("describeDeepLink", () => {
  it("formats database, schema, object, routine, and query-history descriptions", () => {
    expect(describeDeepLink({ route: "object", kind: "DATABASE", database: "ANALYTICS", name: "ANALYTICS" })).toBe("DATABASE ANALYTICS");
    expect(describeDeepLink({ route: "object", kind: "SCHEMA", database: "ANALYTICS", schema: "PUBLIC", name: "PUBLIC" })).toBe("SCHEMA ANALYTICS.PUBLIC");
    expect(describeDeepLink({ route: "object", kind: "TABLE", database: "ANALYTICS", schema: "PUBLIC", name: "ORDERS" })).toBe("TABLE ANALYTICS.PUBLIC.ORDERS");
    expect(describeDeepLink({ route: "object", kind: "FUNCTION", database: "DB", schema: "S", name: "F", args: "NUMBER, VARCHAR" })).toBe("FUNCTION DB.S.F(NUMBER, VARCHAR)");
    expect(describeDeepLink({ route: "query-history", queryId: "01b8a1c2-0001-2345-0000-000123456789" })).toBe("Query History entry 01b8a1c2-0001-2345-0000-000123456789");
    expect(describeDeepLink({ route: "query-history" })).toBe("Query Activity History");
  });
});

describe("buildObjectDeepLink", () => {
  it("builds canonical links for databases, schemas, tables, multi-word kinds, and routines", () => {
    expect(buildObjectDeepLink({ kind: "DATABASE", database: "ANALYTICS", account: "ACME-PROD.snowflakecomputing.com" }))
      .toBe("thaw://object/database/ANALYTICS?account=acme-prod");
    expect(buildObjectDeepLink({ kind: "SCHEMA", database: "ANALYTICS", schema: "PUBLIC" }))
      .toBe("thaw://object/schema/ANALYTICS/PUBLIC");
    expect(buildObjectDeepLink({ kind: "DYNAMIC TABLE", database: "ANALYTICS", schema: "PUBLIC", name: "DAILY_SALES", account: "acme-prod" }))
      .toBe("thaw://object/dynamic-table/ANALYTICS/PUBLIC/DAILY_SALES?account=acme-prod");
    expect(buildObjectDeepLink({ kind: "TABLE", database: "My DB", schema: "My Schema", name: "Order Items" }))
      .toBe("thaw://object/table/My%20DB/My%20Schema/Order%20Items");
    expect(buildObjectDeepLink({ kind: "FUNCTION", database: "DB", schema: "S", name: "CALC", args: "NUMBER, VARCHAR" }))
      .toBe("thaw://object/function/DB/S/CALC?args=NUMBER%2C+VARCHAR");
  });

  it("omits args on non-routine kinds and rejects unsafe identifiers", () => {
    expect(buildObjectDeepLink({ kind: "TABLE", database: "DB", schema: "S", name: "T", args: "NUMBER" }))
      .toBe("thaw://object/table/DB/S/T");
    expect(buildObjectDeepLink({ kind: "TABLE", database: "DB", schema: "..", name: "T" })).toBeNull();
    expect(buildObjectDeepLink({ kind: "TABLE", database: "DB", schema: "S", name: "a/b" })).toBeNull();
    expect(buildObjectDeepLink({ kind: "TABLE", database: "DB", schema: "S", name: "a\\b" })).toBeNull();
    expect(buildObjectDeepLink({ kind: "TABLE", database: "DB", schema: "S", name: "bad\nname" })).toBeNull();
  });
});

describe("buildQueryHistoryDeepLink", () => {
  it("builds canonical query-history links and rejects malformed query IDs", () => {
    expect(buildQueryHistoryDeepLink({ queryId: "01B8A1C2-0001-2345-0000-000123456789", account: "ACME-PROD.snowflakecomputing.com" }))
      .toBe("thaw://query-history/01b8a1c2-0001-2345-0000-000123456789?account=acme-prod");
    expect(buildQueryHistoryDeepLink({})).toBe("thaw://query-history");
    expect(buildQueryHistoryDeepLink({ queryId: "short" })).toBeNull();
    expect(buildQueryHistoryDeepLink({ queryId: "01b8a1c2' OR '1'='1" })).toBeNull();
  });
});

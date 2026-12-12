// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from "vitest";
import { buildInsertMappingSql, wrapDeletingWherePredicate } from "./insertMappingSql";

const quote = (s: string) => `"${s}"`;
const target = { db: "DB", schema: "SCH", name: "TARGET_TBL" };
const sources = [{ db: "DB", schema: "SCH", name: "SRC_TBL" }];
const targetCols = [{ name: "ID" }, { name: "REGION" }];
const allMappings = [
  {
    ID: { targetCol: "ID", sourceExpr: "ID", isConstant: false },
    REGION: { targetCol: "REGION", sourceExpr: "REGION", isConstant: false },
  },
];

describe("wrapDeletingWherePredicate", () => {
  it("wraps bare predicates in parentheses", () => {
    expect(wrapDeletingWherePredicate("region = 'Europe'")).toBe("(region = 'Europe')");
  });

  it("avoids double-wrapping an already parenthesized predicate", () => {
    expect(wrapDeletingWherePredicate("(region = 'Europe')")).toBe("(region = 'Europe')");
  });

  it("wraps compound predicates whose parens close before the end", () => {
    expect(wrapDeletingWherePredicate("(a = 1) AND (b = 2)")).toBe("((a = 1) AND (b = 2))");
  });

  it("handles parentheses inside string literals", () => {
    expect(wrapDeletingWherePredicate("(note = ')')")).toBe("(note = ')')");
  });

  it("places closing paren on a new line when predicate ends in a -- or // line comment", () => {
    expect(wrapDeletingWherePredicate("t.region = 'Europe' -- only EU")).toBe("(t.region = 'Europe' -- only EU\n)");
    expect(wrapDeletingWherePredicate("t.region = 'Europe' // only EU")).toBe("(t.region = 'Europe' // only EU\n)");
  });

  it("ignores -- inside string literals and handles block comments inside parens", () => {
    expect(wrapDeletingWherePredicate("t.note = '-- literal'")).toBe("(t.note = '-- literal')");
    expect(wrapDeletingWherePredicate("(t.region = 'EU' /* ) */)")).toBe("(t.region = 'EU' /* ) */)");
  });

  it("returns empty string for whitespace-only input", () => {
    expect(wrapDeletingWherePredicate("   ")).toBe("");
  });
});

describe("buildInsertMappingSql", () => {
  it("generates plain INSERT INTO by default", () => {
    const sql = buildInsertMappingSql({ target, sources, targetCols, allMappings, unionAll: true, quote });
    expect(sql).toBe([
      `INSERT INTO "DB"."SCH"."TARGET_TBL" (`,
      `    "ID",`,
      `    "REGION"`,
      `)`,
      `SELECT`,
      `    "ID",`,
      `    "REGION"`,
      `FROM "DB"."SCH"."SRC_TBL";`,
    ].join("\n"));
  });

  it("generates unconditional INSERT OVERWRITE INTO when deletingWhere is empty", () => {
    const sql = buildInsertMappingSql({
      target, sources, targetCols, allMappings, unionAll: true, quote,
      mode: "overwrite",
      targetAlias: "t", // ignored without DELETING WHERE (Snowflake requires DELETING WHERE with AS alias)
      deletingWhere: "   ",
    });
    expect(sql).toMatch(/^INSERT OVERWRITE INTO "DB"\."SCH"\."TARGET_TBL" \(/);
    expect(sql).not.toContain("DELETING WHERE");
    expect(sql).not.toContain("AS ");
  });

  it("generates conditional INSERT OVERWRITE ... DELETING WHERE without auto-quoting the target alias even when quoteIdentifiers is enabled", () => {
    const sql = buildInsertMappingSql({
      target, sources, targetCols, allMappings, unionAll: true, quote,
      mode: "overwrite",
      targetAlias: "t",
      deletingWhere: "t.region = 'Europe'",
    });
    expect(sql).toBe([
      `INSERT OVERWRITE INTO "DB"."SCH"."TARGET_TBL" AS t`,
      `DELETING WHERE (t.region = 'Europe')`,
      `(`,
      `    "ID",`,
      `    "REGION"`,
      `)`,
      `SELECT`,
      `    "ID",`,
      `    "REGION"`,
      `FROM "DB"."SCH"."SRC_TBL";`,
    ].join("\n"));
  });

  it("preserves an explicitly double-quoted target alias verbatim", () => {
    const sql = buildInsertMappingSql({
      target, sources, targetCols, allMappings, unionAll: true, quote,
      mode: "overwrite",
      targetAlias: `"tgt"`,
      deletingWhere: `"tgt".region = 'Europe'`,
    });
    expect(sql).toContain(`INSERT OVERWRITE INTO "DB"."SCH"."TARGET_TBL" AS "tgt"`);
  });

  it("ignores deletingWhere and targetAlias when mode is 'into'", () => {
    const sql = buildInsertMappingSql({
      target, sources, targetCols, allMappings, unionAll: false, quote,
      mode: "into",
      targetAlias: "t",
      deletingWhere: "t.region = 'Europe'",
    });
    expect(sql).toMatch(/^INSERT INTO "DB"\."SCH"\."TARGET_TBL" \(/);
    expect(sql).not.toContain("DELETING WHERE");
  });
});

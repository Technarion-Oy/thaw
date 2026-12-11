// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

export type InsertMappingMode = "into" | "overwrite";

export interface InsertMappingTableRef {
  db: string;
  schema: string;
  name: string;
}

export interface InsertMappingColumn {
  name: string;
}

export interface InsertMappingEntry {
  targetCol: string;
  sourceExpr: string;
  isConstant: boolean;
}

export interface InsertMappingSqlOptions {
  target: InsertMappingTableRef;
  sources: InsertMappingTableRef[];
  targetCols: InsertMappingColumn[];
  allMappings: (Record<string, InsertMappingEntry> | undefined)[];
  unionAll: boolean;
  quote: (ident: string) => string;
  mode?: InsertMappingMode;
  targetAlias?: string;
  deletingWhere?: string;
}

/**
 * Wraps a DELETING WHERE predicate in parentheses unless the entire trimmed
 * expression is already enclosed by a single matching pair of outer parens
 * (so `(a = 1) AND (b = 2)` becomes `((a = 1) AND (b = 2))`, while `(a = 1)`
 * stays `(a = 1)`).
 */
export function wrapDeletingWherePredicate(raw: string): string {
  const s = raw.trim();
  if (!s) return "";
  if (s.startsWith("(") && s.endsWith(")")) {
    let depth = 0;
    let inSingle = false;
    let inDouble = false;
    let closesEarly = false;
    for (let i = 0; i < s.length; i++) {
      const ch = s[i];
      if (ch === "'" && !inDouble) {
        if (inSingle && s[i + 1] === "'") { i++; continue; }
        inSingle = !inSingle;
        continue;
      }
      if (ch === '"' && !inSingle) {
        if (inDouble && s[i + 1] === '"') { i++; continue; }
        inDouble = !inDouble;
        continue;
      }
      if (inSingle || inDouble) continue;
      if (ch === "(") depth++;
      else if (ch === ")") {
        depth--;
        if (depth === 0 && i < s.length - 1) {
          closesEarly = true;
          break;
        }
      }
    }
    if (!closesEarly && depth === 0) return s;
  }
  return `(${s})`;
}

/**
 * Generates an `INSERT [OVERWRITE] INTO ... [AS <alias>] [DELETING WHERE (...)]
 * (<cols>) SELECT ...` statement from the Insert Mapping modal's state.
 */
export function buildInsertMappingSql(opts: InsertMappingSqlOptions): string {
  const { target, sources, targetCols, allMappings, unionAll, quote } = opts;
  if (sources.length === 0) return "";

  const targetRef = `${quote(target.db)}.${quote(target.schema)}.${quote(target.name)}`;
  const cols = targetCols.map((tc) => quote(tc.name));
  const pad = "    ";
  const colLines = cols.map((c) => `${pad}${c}`).join(",\n");

  const selects = sources.map((src, i) => {
    const srcRef = `${quote(src.db)}.${quote(src.schema)}.${quote(src.name)}`;
    const mappings = allMappings[i] ?? {};
    const exprs = targetCols.map((tc) => {
      const m = mappings[tc.name];
      if (!m || m.isConstant) return m?.sourceExpr ?? "NULL";
      if (m.sourceExpr.includes("(") || m.sourceExpr.includes(" ")) return m.sourceExpr;
      return quote(m.sourceExpr);
    });
    return `SELECT\n${exprs.map((e) => `${pad}${e}`).join(",\n")}\nFROM ${srcRef}`;
  });

  const unionKw = unionAll ? "\nUNION ALL\n" : "\nUNION\n";
  const mode = opts.mode ?? "into";
  const verb = mode === "overwrite" ? "INSERT OVERWRITE INTO" : "INSERT INTO";
  const predicate = mode === "overwrite" ? wrapDeletingWherePredicate(opts.deletingWhere ?? "") : "";
  const alias = predicate && opts.targetAlias?.trim() ? ` AS ${quote(opts.targetAlias.trim())}` : "";

  if (predicate) {
    return [
      `${verb} ${targetRef}${alias}`,
      `DELETING WHERE ${predicate}`,
      `(`,
      colLines,
      `)`,
      selects.join(unionKw) + ";",
    ].join("\n");
  }

  return [`${verb} ${targetRef} (`, colLines, `)`, selects.join(unionKw) + ";"].join("\n");
}

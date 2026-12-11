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
 * stays `(a = 1)`). If the predicate ends in a `--` or `//` line comment, the
 * closing parenthesis is placed on a new line so the comment does not swallow
 * it.
 */
export function wrapDeletingWherePredicate(raw: string): string {
  const s = raw.trim();
  if (!s) return "";

  let depth = 0;
  let inSingle = false;
  let inDouble = false;
  let inLineComment = false;
  let blockCommentDepth = 0;
  let closesEarly = false;
  const startsWithParen = s.startsWith("(");

  for (let i = 0; i < s.length; i++) {
    const ch = s[i];
    const next = s[i + 1];

    if (inLineComment) {
      if (ch === "\n") inLineComment = false;
      continue;
    }
    if (blockCommentDepth > 0) {
      if (ch === "/" && next === "*") { blockCommentDepth++; i++; continue; }
      if (ch === "*" && next === "/") { blockCommentDepth--; i++; continue; }
      continue;
    }
    if (ch === "'" && !inDouble) {
      if (inSingle && next === "'") { i++; continue; }
      inSingle = !inSingle;
      continue;
    }
    if (ch === '"' && !inSingle) {
      if (inDouble && next === '"') { i++; continue; }
      inDouble = !inDouble;
      continue;
    }
    if (inSingle || inDouble) continue;

    if ((ch === "-" && next === "-") || (ch === "/" && next === "/")) {
      inLineComment = true;
      i++;
      continue;
    }
    if (ch === "/" && next === "*") {
      blockCommentDepth = 1;
      i++;
      continue;
    }

    if (ch === "(") {
      depth++;
    } else if (ch === ")") {
      depth--;
      if (startsWithParen && depth === 0 && i < s.length - 1) {
        closesEarly = true;
      }
    }
  }

  if (startsWithParen && s.endsWith(")") && !inLineComment && blockCommentDepth === 0 && !closesEarly && depth === 0) {
    return s;
  }
  return inLineComment ? `(${s}\n)` : `(${s})`;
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
  // Emit the user-typed target alias verbatim (never auto-quoted by `quote`):
  // the DELETING WHERE predicate is raw SQL, so auto-quoting `t` to `"t"` while
  // the predicate references unquoted `t.col` (folded to `T`) breaks Snowflake
  // identifier resolution.
  const alias = predicate && opts.targetAlias?.trim() ? ` AS ${opts.targetAlias.trim()}` : "";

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

// SPDX-License-Identifier: GPL-3.0-or-later

package sqleditor

import (
	"maps"
	"slices"
	"sort"
	"strings"

	sf "thaw/internal/snowflake"
	"thaw/internal/sqlgrammar"
	"thaw/internal/sqltok"
)

// ── Token-stream pattern matching utilities ──────────────────────────────────
//
// These helpers replace regex-based statement classification in tableexist.go
// and barecolrefs.go with O(N) token-stream scanning.

// sigToks returns only significant tokens (everything except whitespace,
// newlines, comments, and EOF), preserving their original positions.
func sigToks(tokens []sqltok.Token) []sqltok.Token {
	return sqltok.Significant(tokens)
}

// sigTokens tokenizes sql and returns only its significant tokens. It is the
// string-input shorthand for sigToks(sqltok.Tokenize(sql)) — the setup used by
// nearly every validator.
func sigTokens(sql string) []sqltok.Token {
	return sqltok.SignificantTokens(sql)
}

// tokUpper returns the uppercased text of a keyword/identifier token.
// Returns "" for any other token kind.
func tokUpper(tok sqltok.Token, sql string) string {
	if tok.Kind == sqltok.Keyword || tok.Kind == sqltok.Identifier {
		return strings.ToUpper(tok.Text(sql))
	}
	return ""
}

// sigWordSet returns the set of uppercased keyword/identifier token texts present
// in sql. It powers precise clause-presence gating: a clause word counts only when
// it appears as its own token, never as a substring of another word — unlike
// strings.Contains, which matches "AT" inside CREATE/DATE/MATCH or "PIVOT" inside
// UNPIVOT.
func sigWordSet(sql string) map[string]bool {
	set := make(map[string]bool)
	for _, t := range sigTokens(sql) {
		if u := tokUpper(t, sql); u != "" {
			set[u] = true
		}
	}
	return set
}

// isIdent reports whether tok is a keyword, identifier, or quoted identifier —
// i.e. something that can appear in a qualified name.
func isIdent(tok sqltok.Token) bool {
	return tok.Kind.IsIdentLike()
}

// isAliasTok reports whether tok can be a table alias: an unquoted identifier or
// a "quoted" identifier, but not a bare keyword. This prevents a following clause
// keyword (WHERE, GROUP, JOIN, …) from being captured as an implicit alias.
func isAliasTok(tok sqltok.Token) bool {
	return tok.Kind == sqltok.Identifier || tok.Kind == sqltok.QuotedIdent
}

// isAliasWord is the alias check for positions where an alias is unambiguously
// expected (immediately after AS). It is broader than isAliasTok: any keyword that
// is not a Snowflake *reserved* word (KEY, FIRST, LAST, TYPE, SCHEDULE, …) is a
// legal alias — sqltok's keyword set is far wider than the reserved list, so those
// tokenize as Keyword and would otherwise be rejected.
func isAliasWord(tok sqltok.Token, sql string) bool {
	if isAliasTok(tok) {
		return true
	}
	return tok.Kind == sqltok.Keyword && !sqltok.IsReserved(strings.ToUpper(tok.Text(sql)))
}

// readIdentPath reads a dot-separated identifier path from sig[pos:] and returns
// the raw substring and the position after the last consumed token. sig is a
// significant-token slice (trivia removed), so parts join across original
// whitespace. The raw substring can be passed to extractIdentParts.
func readIdentPath(sig []sqltok.Token, sql string, pos int) (string, int) {
	raw, next, _ := sqltok.ReadIdentPath(sig, sql, pos, 0)
	return raw, next
}

// readIdentParts reads a dot-separated identifier path and returns the
// individual raw token texts (un-normalised).
func readIdentParts(sig []sqltok.Token, sql string, pos int) ([]string, int) {
	return sqltok.ReadIdentParts(sig, sql, pos, 0)
}

// kwAt checks if sig[pos] is a keyword/identifier matching kw (case-insensitive).
func kwAt(sig []sqltok.Token, sql string, pos int, kw string) bool {
	return pos < len(sig) && tokUpper(sig[pos], sql) == kw
}

// sigIndexAtOffset returns the index of the first significant token starting at
// or after byte offset off, or len(sig) when there is none. It is the bridge
// from a text-derived offset back into the token stream, so that what follows a
// span can be inspected token-wise instead of by prefix-matching the raw text.
func sigIndexAtOffset(sig []sqltok.Token, off int) int {
	return sort.Search(len(sig), func(i int) bool { return sig[i].Start >= off })
}

// kwAtAny checks if sig[pos] matches any of kws. Returns the matched keyword or "".
func kwAtAny(sig []sqltok.Token, sql string, pos int, kws ...string) string {
	if pos >= len(sig) {
		return ""
	}
	u := tokUpper(sig[pos], sql)
	for _, kw := range kws {
		if u == kw {
			return kw
		}
	}
	return ""
}

// ── Statement prefix matchers ────────────────────────────────────────────────
//
// Each function matches a specific SQL statement prefix and extracts the
// identifier path. They operate on "significant tokens" (sig) — the output
// of sigToks.

// skipCreateOr consumes an optional "OR REPLACE" / "OR ALTER" prefix at sig[i]
// (Snowflake's CREATE OR ALTER is valid for tables, tasks, etc.). ok is false
// only when "OR" is present but not followed by REPLACE or ALTER — a malformed
// prefix the caller should reject.
func skipCreateOr(sig []sqltok.Token, sql string, i int) (next int, ok bool) {
	if !kwAt(sig, sql, i, "OR") {
		return i, true
	}
	if kwAtAny(sig, sql, i+1, "REPLACE", "ALTER") == "" {
		return i, false
	}
	return i + 2, true
}

// skipIfNotExists consumes an "IF NOT EXISTS" clause at sig[i] only when all
// three keywords are present, so a partial sequence such as the DROP-style
// "IF EXISTS" is left unconsumed rather than silently treated as IF NOT EXISTS.
func skipIfNotExists(sig []sqltok.Token, sql string, i int) int {
	if kwAt(sig, sql, i, "IF") && kwAt(sig, sql, i+1, "NOT") && kwAt(sig, sql, i+2, "EXISTS") {
		return i + 3
	}
	return i
}

// skipIfExists consumes an "IF EXISTS" clause at sig[i] only when both keywords
// are present, returning the new index and whether the clause was present.
func skipIfExists(sig []sqltok.Token, sql string, i int) (next int, present bool) {
	if kwAt(sig, sql, i, "IF") && kwAt(sig, sql, i+1, "EXISTS") {
		return i + 2, true
	}
	return i, false
}

// matchCreateTV matches:
//
//	CREATE [OR REPLACE] [SECURE] [INTERACTIVE]
//	  [{LOCAL|GLOBAL}] [{TEMP|TEMPORARY|VOLATILE|TRANSIENT}]
//	  [RECURSIVE] [MATERIALIZED]
//	  {TABLE|VIEW} [IF NOT EXISTS] <ident_path>
//
// createModifierGroups are the optional modifiers that may appear between
// CREATE [OR REPLACE] and a table/view-like object keyword. Each group is consumed
// at most once, in this canonical order. Shared by every CREATE-object matcher via
// skipCreateModifiers so the scan can't drift between them.
var createModifierGroups = [][]string{
	{"SECURE"}, {"INTERACTIVE"}, {"LOCAL", "GLOBAL"},
	{"TEMP", "TEMPORARY", "VOLATILE", "TRANSIENT"}, {"RECURSIVE"}, {"MATERIALIZED"},
}

// skipCreateModifiers advances past the optional CREATE object modifiers at sig[i]
// (each group at most once, in order) and returns the new index.
func skipCreateModifiers(sig []sqltok.Token, sql string, i int) int {
	for _, group := range createModifierGroups {
		if kwAtAny(sig, sql, i, group...) != "" {
			i++
		}
	}
	return i
}

// Returns the raw ident path text, the object keyword (TABLE or VIEW), and ok.
func matchCreateTV(sig []sqltok.Token, sql string) (rawPath, objKw string, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "CREATE") {
		return
	}
	i++
	i, orOK := skipCreateOr(sig, sql, i)
	if !orOK {
		return
	}
	i = skipCreateModifiers(sig, sql, i)
	objKw = kwAtAny(sig, sql, i, "TABLE", "VIEW")
	if objKw == "" {
		return
	}
	i++
	i = skipIfNotExists(sig, sql, i)
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchWordsAt reports whether sig[pos:] begins with the given keyword sequence.
func matchWordsAt(sig []sqltok.Token, sql string, pos int, words []string) bool {
	for j, w := range words {
		if !kwAt(sig, sql, pos+j, w) {
			return false
		}
	}
	return true
}

// matchCreateSchemaScoped matches a CREATE for any schema-scoped object whose name
// comes immediately after the object keyword(s):
//
//	CREATE [OR REPLACE] [SECURE] [INTERACTIVE] [{LOCAL|GLOBAL}]
//	  [{TEMP|TEMPORARY|VOLATILE|TRANSIENT}] [RECURSIVE] [MATERIALIZED]
//	  <kind> [IF NOT EXISTS] <ident_path>
//
// The set of <kind> phrases is the single source of truth in
// snowflake.SchemaScopedObjectTypes() (TABLE, VIEW, SEQUENCE, STAGE, STREAM,
// TASK, FILE FORMAT, the policy family, …) — account-level objects (DATABASE,
// WAREHOUSE, ROLE, integrations, …) are excluded there, so they never match.
// Returns the raw ident path, the human-readable object type used in diagnostics,
// the index of the path's first token in sig, and ok. It generalizes
// matchCreateTV, which is retained for table-only CREATE-effect tracking.
func matchCreateSchemaScoped(sig []sqltok.Token, sql string) (rawPath, objType string, pathIdx int, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "CREATE") {
		return
	}
	i++
	i, orOK := skipCreateOr(sig, sql, i)
	if !orOK {
		return
	}
	i = skipCreateModifiers(sig, sql, i)
	// SchemaScopedObjectTypes is longest-phrase-first, so the most specific match
	// (EVENT ROUTING TABLE before TABLE) wins.
	for _, ot := range sf.SchemaScopedObjectTypes() {
		if matchWordsAt(sig, sql, i, ot.Keywords) {
			i += len(ot.Keywords)
			objType = ot.Name()
			break
		}
	}
	if objType == "" {
		return
	}
	i = skipIfNotExists(sig, sql, i)
	pathIdx = i
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchCreateDbSch matches:
//
//	CREATE [OR REPLACE] [TRANSIENT] {DATABASE|SCHEMA} [IF NOT EXISTS] <ident_path>
//
// Returns the raw ident path and ok.
func matchCreateDbSch(sig []sqltok.Token, sql string) (rawPath string, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "CREATE") {
		return
	}
	i++
	i, orOK := skipCreateOr(sig, sql, i)
	if !orOK {
		return
	}
	if kwAt(sig, sql, i, "TRANSIENT") {
		i++
	}
	if kwAtAny(sig, sql, i, "DATABASE", "SCHEMA") == "" {
		return
	}
	i++
	i = skipIfNotExists(sig, sql, i)
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchCreateSchema matches:
//
//	CREATE [OR REPLACE] [TRANSIENT] SCHEMA [IF NOT EXISTS] <ident_path>
//
// pathIdx is the index of the path's first token in sig.
func matchCreateSchema(sig []sqltok.Token, sql string) (rawPath string, pathIdx int, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "CREATE") {
		return
	}
	i++
	i, orOK := skipCreateOr(sig, sql, i)
	if !orOK {
		return
	}
	if kwAt(sig, sql, i, "TRANSIENT") {
		i++
	}
	if !kwAt(sig, sql, i, "SCHEMA") {
		return
	}
	i++
	i = skipIfNotExists(sig, sql, i)
	pathIdx = i
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchCreateAnyDB matches:
//
//	CREATE [OR REPLACE] [TRANSIENT] DATABASE
//
// Returns true if the prefix matches (no ident path capture needed).
func matchCreateAnyDB(sig []sqltok.Token, sql string) bool {
	i := 0
	if !kwAt(sig, sql, i, "CREATE") {
		return false
	}
	i++
	i, orOK := skipCreateOr(sig, sql, i)
	if !orOK {
		return false
	}
	if kwAt(sig, sql, i, "TRANSIENT") {
		i++
	}
	return kwAt(sig, sql, i, "DATABASE")
}

// matchCreateAnySchema matches:
//
//	CREATE [OR REPLACE] [TRANSIENT] SCHEMA
func matchCreateAnySchema(sig []sqltok.Token, sql string) bool {
	i := 0
	if !kwAt(sig, sql, i, "CREATE") {
		return false
	}
	i++
	i, orOK := skipCreateOr(sig, sql, i)
	if !orOK {
		return false
	}
	if kwAt(sig, sql, i, "TRANSIENT") {
		i++
	}
	return kwAt(sig, sql, i, "SCHEMA")
}

// matchDropTable matches:
//
//	DROP TABLE [IF EXISTS] <ident_path>
func matchDropTable(sig []sqltok.Token, sql string) (rawPath string, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "DROP") {
		return
	}
	i++
	if !kwAt(sig, sql, i, "TABLE") {
		return
	}
	i++
	i, _ = skipIfExists(sig, sql, i)
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchDropDbSch matches:
//
//	DROP {DATABASE|SCHEMA} [IF EXISTS] <ident_path>
func matchDropDbSch(sig []sqltok.Token, sql string) (rawPath string, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "DROP") {
		return
	}
	i++
	if kwAtAny(sig, sql, i, "DATABASE", "SCHEMA") == "" {
		return
	}
	i++
	i, _ = skipIfExists(sig, sql, i)
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchDropDB matches DROP DATABASE [IF EXISTS] <ident> and returns
// whether IF EXISTS was present.
func matchDropDB(sig []sqltok.Token, sql string) (rawPath string, hasIfExists, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "DROP") {
		return
	}
	i++
	if !kwAt(sig, sql, i, "DATABASE") {
		return
	}
	i++
	i, hasIfExists = skipIfExists(sig, sql, i)
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchDropSchema matches DROP SCHEMA [IF EXISTS] <ident_path> and returns
// whether IF EXISTS was present, plus the index of the path's first token in sig.
func matchDropSchema(sig []sqltok.Token, sql string) (rawPath string, pathIdx int, hasIfExists, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "DROP") {
		return
	}
	i++
	if !kwAt(sig, sql, i, "SCHEMA") {
		return
	}
	i++
	i, hasIfExists = skipIfExists(sig, sql, i)
	pathIdx = i
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchDropSchemaScoped matches DROP <kind> [IF EXISTS] <ident_path> for any
// schema-scoped object kind (STAGE, STREAM, TASK, PIPE, FILE FORMAT, the
// table-likes, the policy family, …), longest keyword phrase first. Account- and
// database-scoped DROPs (DATABASE, SCHEMA, WAREHOUSE, ROLE, …) do not match. It
// returns the raw ident path, the ObjectType.Name() kind, whether IF EXISTS was
// present, and ok. Used for in-script DROP-effect tracking.
func matchDropSchemaScoped(sig []sqltok.Token, sql string) (rawPath, objType string, hasIfExists, ok bool) {
	if !kwAt(sig, sql, 0, "DROP") {
		return
	}
	i := 1
	for _, ot := range sf.SchemaScopedObjectTypes() {
		if matchWordsAt(sig, sql, i, ot.Keywords) {
			i += len(ot.Keywords)
			objType = ot.Name()
			break
		}
	}
	if objType == "" {
		return
	}
	i, hasIfExists = skipIfExists(sig, sql, i)
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchObjectKindRef matches a DDL/DCL statement that names its own schema-scoped
// object kind and existence-checks it (issue #719, phase 2):
//
//	{ALTER|DROP} <kind> [IF EXISTS] <name>
//	{DESCRIBE|DESC} <kind> <name>
//	COMMENT ON <kind> <name> IS '…'
//
// The <kind> phrase is matched against snowflake.SchemaScopedObjectTypes()
// (longest-first, so EVENT TABLE beats TABLE), which excludes account-/org-scoped
// kinds — WAREHOUSE, ROLE, integrations, … — so those are naturally skipped
// (deferred to phase 3). Returns the ObjectType.Name() kind, the raw ident path,
// whether an IF EXISTS clause was present, and ok.
func matchObjectKindRef(sig []sqltok.Token, sql string) (objType, rawPath string, hasIfExists, ok bool) {
	verb := kwAtAny(sig, sql, 0, "ALTER", "DROP", "DESCRIBE", "DESC", "COMMENT")
	if verb == "" {
		return
	}
	i := 1
	if verb == "COMMENT" {
		if !kwAt(sig, sql, 1, "ON") {
			return
		}
		i = 2
	}
	for _, ot := range sf.SchemaScopedObjectTypes() {
		if matchWordsAt(sig, sql, i, ot.Keywords) {
			i += len(ot.Keywords)
			objType = ot.Name()
			break
		}
	}
	if objType == "" {
		return
	}
	if verb == "ALTER" || verb == "DROP" {
		i, hasIfExists = skipIfExists(sig, sql, i)
	}
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchUndropTable matches UNDROP TABLE <ident_path>.
func matchUndropTable(sig []sqltok.Token, sql string) (rawPath string, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "UNDROP") {
		return
	}
	i++
	if !kwAt(sig, sql, i, "TABLE") {
		return
	}
	i++
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchUndropDbSch matches UNDROP {DATABASE|SCHEMA} <ident_path>.
func matchUndropDbSch(sig []sqltok.Token, sql string) (rawPath string, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "UNDROP") {
		return
	}
	i++
	if kwAtAny(sig, sql, i, "DATABASE", "SCHEMA") == "" {
		return
	}
	i++
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchUndropDB matches UNDROP DATABASE <ident>.
func matchUndropDB(sig []sqltok.Token, sql string) (rawPath string, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "UNDROP") {
		return
	}
	i++
	if !kwAt(sig, sql, i, "DATABASE") {
		return
	}
	i++
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchUndropSchema matches UNDROP SCHEMA <ident_path>.
func matchUndropSchema(sig []sqltok.Token, sql string) (rawPath string, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "UNDROP") {
		return
	}
	i++
	if !kwAt(sig, sql, i, "SCHEMA") {
		return
	}
	i++
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// matchAlterTV matches:
//
//	ALTER {TABLE|VIEW} [IF EXISTS] <ident_path>
//
// Returns the raw ident path, the object keyword, whether IF EXISTS was
// present, and ok.
func matchAlterTV(sig []sqltok.Token, sql string) (rawPath, objKw string, hasIfExists, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "ALTER") {
		return
	}
	i++
	objKw = kwAtAny(sig, sql, i, "TABLE", "VIEW")
	if objKw == "" {
		return
	}
	i++
	i, hasIfExists = skipIfExists(sig, sql, i)
	rawPath, _ = readIdentPath(sig, sql, i)
	ok = rawPath != ""
	return
}

// useStmt holds the result of parsing a USE statement.
type useStmt struct {
	kind   string // "DATABASE", "SCHEMA", or "" for bare USE
	parts  int    // 1 or 2 (number of ident parts)
	ident1 string // raw text of first ident
	ident2 string // raw text of second ident (if 2-part)
}

// matchUse parses USE statements in all their forms:
//
//	USE DATABASE <ident>
//	USE SCHEMA <ident>[.<ident>]
//	USE <ident>[.<ident>]    (bare — no keyword)
//
// Returns the parsed result and ok.
func matchUse(sig []sqltok.Token, sql string) (u useStmt, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "USE") {
		return
	}
	i++
	if kwAt(sig, sql, i, "DATABASE") {
		i++
		u.kind = "DATABASE"
	} else if kwAt(sig, sql, i, "SCHEMA") {
		i++
		u.kind = "SCHEMA"
	}
	if i >= len(sig) || !isIdent(sig[i]) {
		return
	}
	u.ident1 = sig[i].Text(sql)
	u.parts = 1
	i++
	// Check for dot-separated second part
	if i+1 < len(sig) && sig[i].Kind == sqltok.Dot && isIdent(sig[i+1]) {
		u.ident2 = sig[i+1].Text(sql)
		u.parts = 2
		i += 2
	}
	// For bare USE <ident> (no keyword), reject reserved sub-commands
	if u.kind == "" {
		first := strings.ToUpper(u.ident1)
		if first == "DATABASE" || first == "SCHEMA" || first == "ROLE" || first == "WAREHOUSE" {
			return useStmt{}, false
		}
	}
	// Must be at end-of-statement (only semicolon or nothing left)
	if u.kind == "" || u.kind == "SCHEMA" {
		// For USE SCHEMA <ident> (1-part) and bare USE, the regex required [;\s]*$
		// This means no further significant tokens except maybe semicolons.
		for i < len(sig) {
			if sig[i].Kind != sqltok.Semicolon {
				// More tokens follow — for bare 1-part USE and 1-part USE SCHEMA
				// the old regex required end of string. For 2-part forms, trailing
				// tokens are OK.
				if u.parts == 1 {
					// Check the kind: bare USE and USE SCHEMA (1-part) required end
					if u.kind == "" || u.kind == "SCHEMA" {
						return useStmt{}, false
					}
				}
				break
			}
			i++
		}
	}
	ok = true
	return
}

// fromJoinKeywords is fromSingleKW plus CLONE, for the existence check: a
// `CREATE TABLE a CLONE b` source names a table that must exist, but it is not
// a query source, so the scope scanners use fromSingleKW alone.
// LIKE is deliberately absent: the CREATE TABLE … LIKE source table is matched
// separately by matchCreateTableLike. A generic LIKE entry mis-reads predicate
// LIKE (`WHERE c LIKE '%x%' AND …`) — string literals are stripped before
// scanning, so the following AND/OR/ANY looks like a table name (#707).
var fromJoinKeywords = withKeys(fromSingleKW, "CLONE")

// fromJoinTwoPartKeywords are two-keyword combinations that precede table refs
// in the existence check. It is deliberately not sourceTwoPartKW: DESCRIBE /
// DROP / ALTER <kind> refs are validated by validateObjectKindRefs, so scanning
// them here too would flag the same name twice.
var fromJoinTwoPartKeywords = map[string][]string{
	"MERGE":  {"INTO"},
	"INSERT": {"INTO"},
	"COPY":   {"INTO"},
	"THEN":   {"INTO"},
	"ELSE":   {"INTO"},
}

// withKeys returns a copy of base with extra keys set, so a keyword added to
// base reaches every derived set.
func withKeys(base map[string]bool, extra ...string) map[string]bool {
	m := maps.Clone(base)
	for _, k := range extra {
		m[k] = true
	}
	return m
}

// findFromJoinTables scans significant tokens for FROM/JOIN/MERGE INTO/etc.
// keywords followed by identifier paths, including comma-joined source lists
// (issue #916). Returns the raw path text for each.
func findFromJoinTables(sig []sqltok.Token, sql string) []string {
	return sourcePaths(scanFromSources(sig, sql, fromJoinKeywords, fromJoinTwoPartKeywords))
}

// sourcePaths returns the table paths of srcs.
func sourcePaths(srcs []tableAlias) []string {
	paths := make([]string, 0, len(srcs))
	for _, ta := range srcs {
		paths = append(paths, ta.tablePath)
	}
	return paths
}

// matchCreateTableLike matches
//
//	CREATE [OR REPLACE] [scope] TABLE [IF NOT EXISTS] <name> LIKE <source>
//
// and returns the raw source-table ident path. Unlike a generic LIKE keyword,
// this only fires when LIKE directly follows the new table name, so predicate
// LIKE in a CTAS body (`… AS SELECT … WHERE c LIKE '%x%'`) is not matched.
func matchCreateTableLike(sig []sqltok.Token, sql string) (srcPath string, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "CREATE") {
		return
	}
	i++
	i, orOK := skipCreateOr(sig, sql, i)
	if !orOK {
		return
	}
	if kwAtAny(sig, sql, i, "LOCAL", "GLOBAL") != "" {
		i++
	}
	if kwAtAny(sig, sql, i, "TEMP", "TEMPORARY", "VOLATILE", "TRANSIENT") != "" {
		i++
	}
	if !kwAt(sig, sql, i, "TABLE") {
		return
	}
	i++
	i = skipIfNotExists(sig, sql, i)
	name, i := readIdentPath(sig, sql, i)
	if name == "" || !kwAt(sig, sql, i, "LIKE") {
		return
	}
	i++
	srcPath, _ = readIdentPath(sig, sql, i)
	ok = srcPath != ""
	return
}

// findDynAsSelect finds AS SELECT or AS WITH in the significant tokens
// (for CREATE DYNAMIC TABLE). Returns the byte offset of SELECT/WITH, or -1.
func findDynAsSelect(sig []sqltok.Token, sql string) int {
	for i := 0; i+1 < len(sig); i++ {
		if tokUpper(sig[i], sql) == "AS" {
			next := tokUpper(sig[i+1], sql)
			if next == "SELECT" || next == "WITH" {
				return sig[i+1].Start
			}
		}
	}
	return -1
}

// findCTENames returns the normalised set of CTE alias names declared by any
// WITH clause in sig, plus any <delta_alias> declared by conditional
// INSERT OVERWRITE ... USING (...) [AS] <delta_alias> (issue #1070).
// Scanning is delegated to the shared sqlgrammar.CollectCTENames /
// CollectInsertUsingAliases scanners (issue #559), which walk structurally —
// so WITH RECURSIVE, CTE column lists, nested WITH clauses, and an
// unterminated body mid-typing are all handled, while non-CTE `x AS (…)`
// shapes (computed columns, MATCH_RECOGNIZE DEFINE) are no longer collected.
func findCTENames(sig []sqltok.Token, sql string, ic bool) map[string]struct{} {
	names := make(map[string]struct{})
	for _, n := range sqlgrammar.CollectCTENames(sql, sig) {
		names[normIdent(n, ic)] = struct{}{}
	}
	for _, n := range sqlgrammar.CollectInsertUsingAliases(sql, sig) {
		names[normIdent(n, ic)] = struct{}{}
	}
	return names
}

// findSwapWith finds SWAP WITH <ident_path> in significant tokens.
// Returns the raw path text and ok.
func findSwapWith(sig []sqltok.Token, sql string) (rawPath string, ok bool) {
	for i := 0; i+2 < len(sig); i++ {
		if tokUpper(sig[i], sql) == "SWAP" && tokUpper(sig[i+1], sql) == "WITH" {
			path, _ := readIdentPath(sig, sql, i+2)
			if path != "" {
				return path, true
			}
		}
	}
	return
}

// matchCreateTablePre matches CREATE TABLE prefix and returns:
//   - rawPath: the raw ident path text
//   - parenOff: byte offset of the opening '(' after the table name, or -1
//   - ok: whether the pattern matched
//
// This replaces reCreateTablePreScan.
func matchCreateTablePre(sig []sqltok.Token, sql string) (rawPath string, parenOff int, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "CREATE") {
		return
	}
	i++
	i, orOK := skipCreateOr(sig, sql, i)
	if !orOK {
		return
	}
	if kwAtAny(sig, sql, i, "LOCAL", "GLOBAL") != "" {
		i++
	}
	if kwAtAny(sig, sql, i, "TEMP", "TEMPORARY", "VOLATILE", "TRANSIENT") != "" {
		i++
	}
	if !kwAt(sig, sql, i, "TABLE") {
		return
	}
	i++
	i = skipIfNotExists(sig, sql, i)
	rawPath, i = readIdentPath(sig, sql, i)
	if rawPath == "" {
		return
	}
	if i < len(sig) && sig[i].Kind == sqltok.LParen {
		parenOff = sig[i].Start
		ok = true
	}
	return
}

// createBodyAsIdx returns the index in sig of the first depth-0 AS of a CREATE
// statement — the keyword separating the object header (name, WAREHOUSE = …,
// SCHEDULE = …, TARGET_LAG = …) from its body — or -1.
func createBodyAsIdx(sig []sqltok.Token, sql string) int {
	if !kwAt(sig, sql, 0, "CREATE") {
		return -1
	}
	depth := 0
	for i, t := range sig {
		switch t.Kind {
		case sqltok.LParen:
			depth++
		case sqltok.RParen:
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && tokUpper(t, sql) == "AS" {
				return i
			}
		}
	}
	return -1
}

// matchCreateTableGuard checks if the statement starts with CREATE TABLE
// (without requiring a paren). Replaces reCreateTableGuard.
func matchCreateTableGuard(sig []sqltok.Token, sql string) bool {
	i := 0
	if !kwAt(sig, sql, i, "CREATE") {
		return false
	}
	i++
	i, orOK := skipCreateOr(sig, sql, i)
	if !orOK {
		return false
	}
	if kwAtAny(sig, sql, i, "LOCAL", "GLOBAL") != "" {
		i++
	}
	if kwAtAny(sig, sql, i, "TEMP", "TEMPORARY", "VOLATILE", "TRANSIENT") != "" {
		i++
	}
	return kwAt(sig, sql, i, "TABLE")
}

// matchInsertColList matches
//
//	INSERT [OVERWRITE] INTO <ident_path>
//	  [AS <target_alias>]
//	  [USING (<using_query>) [AS] <delta_alias>]
//	  [DELETING WHERE (<predicate>)]
//	  (<col_list>)
//
// and returns the raw table path and column list text. A parenthesized source
// query `(SELECT ...)` / `(WITH ...)` / `(VALUES ...)` is not matched as a
// column list.
func matchInsertColList(sig []sqltok.Token, sql string) (tablePath, colListRaw string, ok bool) {
	i := 0
	if !kwAt(sig, sql, i, "INSERT") {
		return
	}
	i++
	hasOverwrite := kwAt(sig, sql, i, "OVERWRITE")
	if hasOverwrite {
		i++
	}
	if !kwAt(sig, sql, i, "INTO") {
		return
	}
	i++
	tablePath, i = readIdentPath(sig, sql, i)
	if tablePath == "" {
		return
	}
	if hasOverwrite {
		// Skip optional `AS <target_alias>`.
		if kwAt(sig, sql, i, "AS") && i+1 < len(sig) && isIdent(sig[i+1]) {
			i += 2
		}
		// Skip optional `USING ( <using_query> ) [ AS ] <delta_alias>`.
		if kwAt(sig, sql, i, "USING") && i+1 < len(sig) && sig[i+1].Kind == sqltok.LParen {
			if _, closeIdx, matched := parenInnerRange(sig, i+1); matched {
				i = closeIdx + 1
				if kwAt(sig, sql, i, "AS") {
					i++
				}
				if i < len(sig) && isIdent(sig[i]) && kwAtAny(sig, sql, i, "DELETING", "WHERE", "SELECT", "VALUES", "WITH") == "" {
					i++
				}
			}
		}
		// Skip optional `DELETING WHERE ( <predicate> )`.
		if kwAt(sig, sql, i, "DELETING") && kwAt(sig, sql, i+1, "WHERE") && i+2 < len(sig) && sig[i+2].Kind == sqltok.LParen {
			if _, closeIdx, matched := parenInnerRange(sig, i+2); matched {
				i = closeIdx + 1
			}
		}
	}
	if i >= len(sig) || sig[i].Kind != sqltok.LParen {
		return
	}
	// Do not misread a parenthesized source query `(SELECT ...)` as a column list.
	innerStart, closeIdx, matched := parenInnerRange(sig, i)
	if !matched {
		return
	}
	if innerStart < closeIdx && (sig[innerStart].Kind == sqltok.LParen ||
		kwAtAny(sig, sql, innerStart, "SELECT", "WITH", "VALUES") != "") {
		return
	}
	colListRaw = sql[sig[i].Start+1 : sig[closeIdx].Start]
	ok = true
	return
}

// findReferences finds all REFERENCES <ident_path> [(<cols>)] patterns
// in the significant tokens. Returns a slice of (tablePath, colListRaw) pairs.
type refMatch struct {
	tablePath  string
	colListRaw string
}

func findReferences(sig []sqltok.Token, sql string) []refMatch {
	var matches []refMatch
	for i := 0; i < len(sig); i++ {
		if tokUpper(sig[i], sql) != "REFERENCES" {
			continue
		}
		i++
		path, end := readIdentPath(sig, sql, i)
		if path == "" {
			continue
		}
		i = end
		var cols string
		if i < len(sig) && sig[i].Kind == sqltok.LParen {
			parenStart := sig[i].Start
			depth := 0
			for j := i; j < len(sig); j++ {
				if sig[j].Kind == sqltok.LParen {
					depth++
				} else if sig[j].Kind == sqltok.RParen {
					depth--
					if depth == 0 {
						cols = sql[parenStart+1 : sig[j].Start]
						i = j + 1
						break
					}
				}
			}
		}
		matches = append(matches, refMatch{tablePath: path, colListRaw: cols})
	}
	return matches
}

// findSelectKWOffset finds the byte offset of the first SELECT keyword
// in the significant tokens. Returns -1 if not found.
func findSelectKWOffset(sig []sqltok.Token, sql string) int {
	for _, tok := range sig {
		if tokUpper(tok, sql) == "SELECT" {
			return tok.Start
		}
	}
	return -1
}

// findFromJoinWithAlias scans for FROM/JOIN keywords and extracts
// (tablePath, alias) pairs.
type tableAlias struct {
	tablePath string
	alias     string
}

// hasSubquerySource reports whether a top-level FROM or JOIN clause draws from a
// parenthesized source — a derived table / subquery `FROM (…) alias` — rather than
// a plain table name. Such a source defeats the flat column scanner (its alias and
// inner tables get misread as columns), so callers disable bare-column validation
// for the statement (issue #793 D3).
func hasSubquerySource(sig []sqltok.Token, sql string) bool {
	depth := 0
	var from fromClauseTracker
	for i := 0; i < len(sig); i++ {
		// A comma continuing a FROM source list introduces a source too
		// (`FROM a, (SELECT …) x`).
		if from.sourceComma(sig[i], sql) && depth == 0 && i+1 < len(sig) && sig[i+1].Kind == sqltok.LParen {
			return true
		}
		switch sig[i].Kind {
		case sqltok.LParen:
			depth++
			continue
		case sqltok.RParen:
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth != 0 {
			continue
		}
		if u := tokUpper(sig[i], sql); u == "FROM" || u == "JOIN" {
			if i+1 < len(sig) && sig[i+1].Kind == sqltok.LParen {
				return true
			}
		}
	}
	return false
}

// fromClauseTracker follows which paren depths have an open FROM clause, so a
// comma that continues the source list after a JOIN condition
// (`FROM a JOIN b ON a.x = b.x, c`) is recognized as starting another source.
// Commas directly after a source are consumed by the extractors themselves.
type fromClauseTracker struct {
	depth int
	open  map[int]bool
}

// fromClauseEnd lists the keywords that close a FROM clause at their depth.
var fromClauseEnd = map[string]bool{
	"WHERE": true, "GROUP": true, "HAVING": true, "QUALIFY": true, "ORDER": true,
	"LIMIT": true, "OFFSET": true, "FETCH": true, "UNION": true, "INTERSECT": true,
	"EXCEPT": true, "MINUS": true, "SELECT": true, "WINDOW": true, "START": true,
	"CONNECT": true,
}

// sourceComma observes the next token and reports whether it is a comma inside
// an open FROM clause at the current depth.
func (t *fromClauseTracker) sourceComma(tok sqltok.Token, sql string) bool {
	switch tok.Kind {
	case sqltok.LParen:
		t.depth++
	case sqltok.RParen:
		delete(t.open, t.depth)
		t.depth = max(t.depth-1, 0)
	case sqltok.Comma:
		return t.open[t.depth]
	case sqltok.Semicolon:
		// A statement boundary closes every clause (callers may pass multi-
		// statement text, e.g. the editor content up to the cursor).
		t.depth, t.open = 0, nil
	default:
		if u := tokUpper(tok, sql); u == "FROM" {
			if t.open == nil {
				t.open = map[int]bool{}
			}
			t.open[t.depth] = true
		} else if fromClauseEnd[u] {
			delete(t.open, t.depth)
		}
	}
	return false
}

func findFromJoinWithAlias(sig []sqltok.Token, sql string) []tableAlias {
	return scanFromSources(sig, sql, fromSingleKW, sourceTwoPartKW)
}

// findFromJoinTables2 is like findFromJoinWithAlias but uses the barecolrefs
// FROM/JOIN keyword set (includes TRUNCATE TABLE, DESCRIBE TABLE, etc.) and
// returns only the paths.
func findFromJoinTables2(sig []sqltok.Token, sql string) []string {
	return sourcePaths(scanFromSources(sig, sql, fromSingleKW, sourceTwoPartKW))
}

// Keywords that start a FROM/JOIN clause (single-word). USING introduces the
// MERGE source table (`MERGE INTO t USING s …`); the `JOIN … USING (cols)`
// form is not mis-captured because the next token there is `(`, not an
// identifier (see the isIdent guard in scanFromSources).
var fromSingleKW = map[string]bool{
	"FROM": true, "JOIN": true, "UPDATE": true, "USING": true,
}

// Two-word source introducers: first word → accepted second words. One set for
// both scope scanners, so a form added here can't reach only one of them.
var sourceTwoPartKW = map[string][]string{
	"CROSS":    {"JOIN"},
	"INSERT":   {"INTO"},
	"TRUNCATE": {"TABLE"},
	"DELETE":   {"FROM"},
	"MERGE":    {"INTO"},
	"DESCRIBE": {"TABLE", "VIEW"},
	"DESC":     {"TABLE", "VIEW"},
}

// topLevelTokens returns the tokens of sig outside any parentheses, so a source
// scan sees only a query's own FROM/JOIN sources — not those of a scalar
// subquery in its select list or a nested subquery in its WHERE clause. Each
// outermost group is kept as an empty `( )` pair: dropping it outright would
// leave a derived table's alias (`FROM a, (SELECT …) x`) looking like a plain
// source named `x`.
func topLevelTokens(sig []sqltok.Token) []sqltok.Token {
	var out []sqltok.Token
	depth := 0
	for _, t := range sig {
		switch t.Kind {
		case sqltok.LParen:
			if depth == 0 {
				out = append(out, t)
			}
			depth++
		case sqltok.RParen:
			depth = max(depth-1, 0)
			if depth == 0 {
				out = append(out, t)
			}
		default:
			if depth == 0 {
				out = append(out, t)
			}
		}
	}
	return out
}

// scanFromSources reads every table source introduced by a singleKW / a
// twoPartKW pair, including comma-joined source lists (`FROM a x, b y`, and a
// comma after a JOIN condition via fromClauseTracker — issue #916), with its
// optional `[AS] alias`.
func scanFromSources(sig []sqltok.Token, sql string, singleKW map[string]bool, twoPartKW map[string][]string) []tableAlias {
	var results []tableAlias
	var from fromClauseTracker
	for i := 0; i < len(sig); i++ {
		u := tokUpper(sig[i], sql)
		matched := from.sourceComma(sig[i], sql)
		if matched {
			i++
		} else if singleKW[u] {
			matched = true
			i++
		} else if i+1 < len(sig) && slices.Contains(twoPartKW[u], tokUpper(sig[i+1], sql)) {
			matched = true
			i += 2
		} else if u == "INSERT" && i+2 < len(sig) && tokUpper(sig[i+1], sql) == "OVERWRITE" &&
			slices.Contains(twoPartKW["INSERT"], tokUpper(sig[i+2], sql)) {
			matched = true
			i += 3
		}
		if !matched {
			continue
		}
		if i >= len(sig) || !isIdent(sig[i]) {
			// Not a plain source (e.g. a derived table's `(`): hand the token
			// back to the loop so the tracker still sees it.
			i--
			continue
		}
		for matched && i < len(sig) && isIdent(sig[i]) {
			path, end := readIdentPath(sig, sql, i)
			if path == "" {
				break
			}
			i = end

			// Check for optional alias: [AS] <alias>. An implicit alias must be an
			// Identifier or QuotedIdent — never a bare keyword — so a following clause
			// keyword (FROM mytable WHERE …) is not captured as the alias.
			var alias string
			if i < len(sig) {
				if tokUpper(sig[i], sql) == "AS" {
					i++
					if i < len(sig) && isAliasTok(sig[i]) {
						alias = sig[i].Text(sql)
						i++
					}
				} else if isAliasTok(sig[i]) {
					alias = sig[i].Text(sql)
					i++
				}
			}
			results = append(results, tableAlias{tablePath: path, alias: alias})
			matched = i+1 < len(sig) && sig[i].Kind == sqltok.Comma
			if matched {
				i++
			}
		}
		i-- // loop will i++
	}
	return results
}

// findAsAliases finds all AS <alias> patterns and returns the byte offsets
// of the AS keyword start and the alias identifier start.
type asAliasLoc struct {
	asStart    int // byte offset of AS keyword
	aliasStart int // byte offset of alias identifier
	aliasEnd   int // byte offset past alias identifier
}

func findAsAliases(sig []sqltok.Token, sql string) []asAliasLoc {
	var locs []asAliasLoc
	// The implicit-alias branch may only fire inside a SELECT projection list.
	// Two adjacent bare identifiers elsewhere (ORDER BY / GROUP BY x, a table
	// alias, a subquery body) must NOT be read as an output alias, or a genuine
	// "column not found" diagnostic on the trailing identifier gets suppressed
	// (PR #739). Track paren depth and whether we're before the first clause
	// boundary at depth 0. Both callers start armed: sqleditor.go passes the whole
	// statement (opens with SELECT/WITH; re-armed at each depth-0 SELECT, disarmed
	// at FROM/WHERE/GROUP/ORDER/…), and barecolrefs.go passes the already-sliced
	// projection text (no depth-0 FROM, so it simply stays armed).
	depth := 0
	inProj := true
	for i := 0; i < len(sig); i++ {
		switch sig[i].Kind {
		case sqltok.LParen:
			depth++
		case sqltok.RParen:
			if depth > 0 {
				depth--
			}
		case sqltok.Keyword:
			if depth == 0 {
				switch tokUpper(sig[i], sql) {
				case "SELECT":
					inProj = true
				case "FROM", "WHERE", "GROUP", "ORDER", "HAVING", "QUALIFY",
					"LIMIT", "WINDOW", "OFFSET", "FETCH", "SAMPLE", "INTO",
					"UNION", "INTERSECT", "EXCEPT", "MINUS", "CONNECT", "START":
					inProj = false
				}
			}
		}

		// Explicit "AS <alias>" — recognized anywhere (also table aliases).
		if i+1 < len(sig) && tokUpper(sig[i], sql) == "AS" && isIdent(sig[i+1]) {
			locs = append(locs, asAliasLoc{
				asStart:    sig[i].Start,
				aliasStart: sig[i+1].Start,
				aliasEnd:   sig[i+1].End,
			})
			continue
		}
		// Implicit "<expr> <alias>" (no AS): a bare/quoted identifier that closes
		// a select-list item — preceded by an expression terminator and followed
		// by a list boundary (comma, clause keyword, ), ; or end). This catches
		// `SELECT ID employee_id` and `SELECT COUNT(*) cnt` without misreading
		// `db.sch.tbl` dotted refs (the ident before a dotted part is a Dot, not
		// an expression terminator) or clause keywords (never expression ends).
		// Gated to depth 0 + projection list so ORDER BY / GROUP BY / subquery
		// trailing idents are left alone (PR #739).
		if depth == 0 && inProj &&
			isAliasTok(sig[i]) && i > 0 && isExprEndAt(sig, i-1, sql) && isListItemBoundary(sig, i+1) {
			locs = append(locs, asAliasLoc{
				asStart:    sig[i].Start,
				aliasStart: sig[i].Start,
				aliasEnd:   sig[i].End,
			})
		}
	}
	return locs
}

// isExprEndAt reports whether sig[i] terminates a SQL value expression, so a
// following bare/quoted identifier reads as an implicit (AS-less) output alias
// rather than as part of the expression.
//
// Most keywords are deliberately NOT expression ends: clause keywords (FROM,
// GROUP, ORDER, …) and operator keywords (AND, OR, IN, IS, …) must never let a
// following bare identifier be misread as an alias (e.g. `SELECT DISTINCT col`).
// But a small enumerated set of keywords legitimately closes a *value*
// expression, and excluding those blanket-style left common implicit-alias
// patterns un-fixed (PR #739 follow-up):
//   - literal keywords: NULL, TRUE, FALSE      (`SELECT NULL flag`)
//   - the CASE terminator END                  (`CASE … END sign`)
//   - a data-type keyword closing a `::` cast   (`ID::VARCHAR name`)
//
// Data-type names (VARCHAR, INT, …) are lexed as keywords, so the cast case is
// recognized by the `::` operator immediately preceding the type keyword rather
// than by enumerating every type name.
func isExprEndAt(sig []sqltok.Token, i int, sql string) bool {
	if i < 0 || i >= len(sig) {
		return false
	}
	switch sig[i].Kind {
	case sqltok.Identifier, sqltok.QuotedIdent, sqltok.RParen,
		sqltok.NumberLit, sqltok.StringLit, sqltok.RBracket:
		return true
	case sqltok.Keyword:
		switch tokUpper(sig[i], sql) {
		case "NULL", "TRUE", "FALSE", "END":
			return true
		}
		// `<expr>::<TYPE>` — the type name is a keyword; the `::` cast operator
		// one token back marks it as the end of a value expression.
		if i >= 1 && sig[i-1].Kind == sqltok.Operator && sig[i-1].Text(sql) == "::" {
			return true
		}
	}
	return false
}

// isListItemBoundary reports whether sig[next] ends the current select-list item
// (comma, clause keyword, ), ; or end-of-tokens).
func isListItemBoundary(sig []sqltok.Token, next int) bool {
	if next >= len(sig) {
		return true
	}
	switch sig[next].Kind {
	case sqltok.Comma, sqltok.RParen, sqltok.Semicolon, sqltok.Keyword:
		return true
	}
	return false
}

// ── Statement guard factories ─────────────────────────────────────────────────
//
// These functions create guard predicates that check whether the first few
// significant tokens of a statement match a specific keyword pattern.

// guardCreate returns a guard for CREATE [OR REPLACE] <objKWs...>.
// The OR REPLACE modifier is optional. For CREATE TASK, CREATE ALERT, etc.
func guardCreate(objKWs ...string) func([]sqltok.Token, string) bool {
	return func(sig []sqltok.Token, sql string) bool {
		i := 0
		if i >= len(sig) || tokUpper(sig[i], sql) != "CREATE" {
			return false
		}
		i++
		if i < len(sig) && tokUpper(sig[i], sql) == "OR" {
			i++ // skip OR
			if i < len(sig) {
				u := tokUpper(sig[i], sql)
				if u == "REPLACE" || u == "ALTER" {
					i++
				}
			}
		}
		for _, kw := range objKWs {
			if i >= len(sig) || tokUpper(sig[i], sql) != kw {
				return false
			}
			i++
		}
		return true
	}
}

// guardCreateWithMods returns a guard for CREATE with optional modifiers
// before the final object keyword(s). Used for patterns like:
// CREATE [OR REPLACE] [LOCAL|GLOBAL] [TEMP|TEMPORARY|VOLATILE|TRANSIENT] TABLE
func guardCreateWithMods(modSets [][]string, objKWs ...string) func([]sqltok.Token, string) bool {
	return func(sig []sqltok.Token, sql string) bool {
		i := 0
		if i >= len(sig) || tokUpper(sig[i], sql) != "CREATE" {
			return false
		}
		i++
		// Skip OR REPLACE / OR ALTER
		if i < len(sig) && tokUpper(sig[i], sql) == "OR" {
			i++
			if i < len(sig) {
				u := tokUpper(sig[i], sql)
				if u == "REPLACE" || u == "ALTER" {
					i++
				}
			}
		}
		// Check optional modifier groups
		for _, modSet := range modSets {
			if i < len(sig) {
				u := tokUpper(sig[i], sql)
				for _, m := range modSet {
					if u == m {
						i++
						break
					}
				}
			}
		}
		// Check required object keywords
		for _, kw := range objKWs {
			if i >= len(sig) || tokUpper(sig[i], sql) != kw {
				return false
			}
			i++
		}
		return true
	}
}

// ── Policy / clause helpers ──────────────────────────────────────────────────

// parenInnerRange returns the half-open token range [start, end) strictly inside
// the parenthesised group whose opening "(" is sig[openIdx], plus closeIdx (the
// index of the matching ")"). start == openIdx+1 and end == closeIdx. ok is
// false if sig[openIdx] is not "(" or the group is unterminated. It replaces the
// recurring inline "scan for the matching close paren and slice the body" loop.
func parenInnerRange(sig []sqltok.Token, openIdx int) (start, closeIdx int, ok bool) {
	if openIdx < 0 || openIdx >= len(sig) || sig[openIdx].Kind != sqltok.LParen {
		return 0, 0, false
	}
	depth := 0
	for j := openIdx; j < len(sig); j++ {
		switch sig[j].Kind {
		case sqltok.LParen:
			depth++
		case sqltok.RParen:
			depth--
			if depth == 0 {
				return openIdx + 1, j, true
			}
		}
	}
	return 0, 0, false
}

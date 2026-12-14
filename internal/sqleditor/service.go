// SPDX-License-Identifier: GPL-3.0-or-later

package sqleditor

import "thaw/internal/snowflake"

// Service is a Wails-bound service that exposes SQL editor diagnostics,
// autocomplete helpers, and JOIN suggestion endpoints to the frontend.
// All methods are stateless — no Snowflake connection is required.
type Service struct{}

// NewService creates a new sqleditor Service instance for Wails binding.
func NewService() *Service {
	return &Service{}
}

// AnalyzeSqlSyntax runs the custom Snowflake SQL tokenizer on the given text
// and returns structural error markers (unclosed strings, unmatched parens,
// bad scripting assignments, etc.).
func (s *Service) AnalyzeSqlSyntax(sql string) []DiagMarker {
	return ValidateSyntax(sql)
}

// ParseJoinTableRefs extracts all FROM/JOIN table references (with aliases)
// from the given SQL text.
func (s *Service) ParseJoinTableRefs(sql string) []JoinTableRef {
	return ParseJoinTables(sql)
}

// ComputeJoinOnConditions computes JOIN ON / USING condition suggestions using
// FK constraints, PK naming heuristics, and type-compatible same-name columns.
// The caller is responsible for fetching and passing FK and column data.
func (s *Service) ComputeJoinOnConditions(req JoinOnSuggestionsReq) []JoinCondition {
	return ComputeJoinOnConditions(req)
}

// AnalyzeSqlSemantics validates alias.column references in SQL against the
// provided column info, returning Warning markers for unrecognized column names.
func (s *Service) AnalyzeSqlSemantics(sql string, resolvedRefs []ResolvedRef, colEntries []ColEntry) []DiagMarker {
	return ValidateSemantics(sql, resolvedRefs, colEntries)
}

// ValidateDataTypes checks CREATE TABLE, ALTER TABLE ADD COLUMN, CAST(), and
// shorthand cast (::) expressions for unrecognized Snowflake data type names.
func (s *Service) ValidateDataTypes(sql string, stmtRanges []StatementRange) []DiagMarker {
	return ValidateDataTypes(sql, stmtRanges)
}

// ValidateGrammar validates each statement against the recursive-descent
// Snowflake grammar (internal/sqlgrammar): recognized statements that don't
// conform yield a Warning marker at the furthest position the grammar reached.
func (s *Service) ValidateGrammar(sql string, stmtRanges []StatementRange) []DiagMarker {
	return ValidateGrammar(sql, stmtRanges)
}

// ValidateAntiPatterns runs the semantic Snowflake anti-pattern checks the
// grammar can't perform (MERGE clause actions, QUALIFY placement, FLATTEN/LATERAL
// usage, variant-path traversal, unknown Cortex functions).
func (s *Service) ValidateAntiPatterns(sql string, stmtRanges []StatementRange) []DiagMarker {
	return ValidateAntiPatterns(sql, stmtRanges)
}

// ValidateTablesExist checks SELECT/CREATE/ALTER/DROP/UNDROP statements for
// references to databases, schemas, or tables that are absent from the resolved
// references or known catalogs.
func (s *Service) ValidateTablesExist(req ValidateTablesExistRequest) []DiagMarker {
	return ValidateTablesExist(req)
}

// ValidateBareColumnRefs checks INSERT column lists and CREATE TABLE REFERENCES
// column lists against the column info cache.  It also builds an in-script
// column cache from CREATE TABLE statements so that subsequent INSERTs can
// validate against tables created earlier in the same script.
func (s *Service) ValidateBareColumnRefs(req ValidateBareColsRequest) []DiagMarker {
	return ValidateBareColumnRefs(req)
}

// GetSqlStatementRanges splits sql into per-statement line ranges and byte offsets.
func (s *Service) GetSqlStatementRanges(sql string) []StatementRange {
	return GetStatementRanges(sql)
}

// GetIdentifierAtColumn parses the dot-separated identifier (e.g. db.schema.table)
// under the 1-based Monaco cursor position (line, col) in sql, each part carrying
// whether the source quoted it. Returns nil when the cursor is not on an
// identifier — including when it sits inside a comment or a string literal.
func (s *Service) GetIdentifierAtColumn(sql string, line, col int) []snowflake.IdentPart {
	return GetIdentifierAtColumn(sql, line, col)
}

// StarSelectAt reports whether the token at the 1-based Monaco cursor position
// (line, col) is a select-list wildcard (`*` or `alias.*`), returning its span
// and any qualifier, or nil. Backs the editor's "Expand *" context menu.
func (s *Service) StarSelectAt(sql string, line, col int) *StarSelect {
	return StarSelectAt(sql, line, col)
}

// FromSourceCount returns the number of table sources in the statement's
// top-level FROM clause, or -1 when a bare `*` can't be safely expanded (nested
// SELECT / no FROM). The "Expand *" command compares it against the resolved-ref
// count to avoid writing an incomplete column list.
func (s *Service) FromSourceCount(sql string) int {
	return FromSourceCount(sql)
}

// GetActiveFunctionCall parses the SQL prefix (text from document start to
// cursor) and returns the innermost open function call with its active parameter
// index.  Returns nil when the cursor is not inside a named function call.
func (s *Service) GetActiveFunctionCall(prefix string) *FunctionCallContext {
	return GetActiveFunctionCall(prefix)
}

// ParseSignatureParams extracts the byte spans of each parameter within a
// function signature string for Monaco parameter-label highlighting.
func (s *Service) ParseSignatureParams(sig string) []SignatureParam {
	return ParseSignatureParams(sig)
}

// ApplySqlCasing applies token-level keyword/identifier/function casing to a
// formatted SQL string.  Quoted identifiers, string literals, dollar-quoted
// blocks, and comments are passed through unchanged.
func (s *Service) ApplySqlCasing(sql, keywordCase, identifierCase, functionCase string) string {
	return ApplyCasing(sql, keywordCase, identifierCase, functionCase)
}

// GetAutocompleteContextFull extends GetAutocompleteContext with ref resolution
// and in-editor CREATE TABLE column extraction, reducing the frontend to a thin
// wrapper. It resolves unqualified table refs against store objects, UseContext,
// and session context, and extracts columns from CREATE TABLE statements in the
// editor text.
func (s *Service) GetAutocompleteContextFull(req AutocompleteContextRequest) AutocompleteContext {
	return GetAutocompleteContextFull(req)
}

// ResolveTableRefs resolves an array of table references against store objects,
// UseContext, and session context. Used by hover/diagnostics paths that already
// have refs but need qualification.
func (s *Service) ResolveTableRefs(refs []JoinTableRef, storeObjects []StoreObject, useCtx *UseContext, session *SessionContext) []ResolvedRef {
	return ResolveTableRefs(refs, storeObjects, useCtx, session)
}

// ResolveStoreObject resolves the dotted identifier under the editor cursor to a
// known store object of any kind, scoped to the namespace the name would really
// resolve against. Backs the hover identity tooltip and its cmd/ctrl DDL link; a
// miss names the schema the caller should load on demand before retrying.
func (s *Service) ResolveStoreObject(parts []snowflake.IdentPart, storeObjects []StoreObject, useCtx *UseContext, session *SessionContext) HoverObject {
	return ResolveStoreObject(parts, storeObjects, useCtx, session)
}

// ResolveStoreObjectWithKinds resolves the dotted identifier under the editor
// cursor to a known store object, prioritizing objects whose kind matches
// preferredKinds (e.g. from `DESC <kind> <name>` or `GRANT ... ON <kind> <name>`).
func (s *Service) ResolveStoreObjectWithKinds(parts []snowflake.IdentPart, preferredKinds []string, storeObjects []StoreObject, useCtx *UseContext, session *SessionContext) HoverObject {
	return ResolveStoreObjectWithKinds(parts, preferredKinds, storeObjects, useCtx, session)
}

// GetExpectedKindsAtPosition returns the grammar-expected kind labels for the
// dotted identifier under the 1-based Monaco position (line, col).
func (s *Service) GetExpectedKindsAtPosition(sql string, line, col int) []string {
	return GetExpectedKindsAtPosition(sql, line, col)
}

// GetUseContextAt returns the in-script USE DATABASE/SCHEMA context in effect at
// cursorOffset. The hover path resolves names against it so a not-yet-run
// worksheet that opens with USE SCHEMA X still links its bare names.
func (s *Service) GetUseContextAt(sql string, cursorOffset int) *UseContext {
	return UseContextAt(sql, cursorOffset)
}

// GetSnowflakeKeywords returns the full list of Snowflake SQL reserved keywords.
func (s *Service) GetSnowflakeKeywords() []string {
	return snowflake.ReservedKeywords()
}

// ComputeGitLineDiff computes a line-level diff between HEAD and current content
// using an LCS algorithm. Returns 1-based line numbers for added, modified, and
// deleted regions. Returns empty slices if either input exceeds maxLines.
func (s *Service) ComputeGitLineDiff(headLines, currentLines []string, maxLines int) LineDiff {
	return ComputeGitLineDiff(headLines, currentLines, maxLines)
}

// IsDatatypeContext, IsInJoinOnClause, and DetectUsingClause are intentionally
// not exposed as standalone IPC methods: the frontend consumes them via the
// bundled GetAutocompleteContextFull (which computes all three) to avoid extra
// round-trips. The package-level functions remain for that consumer.

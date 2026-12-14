# internal/sqlgrammar

Recursive-descent grammar engine for Snowflake SQL. Consumes the significant-token
stream from [`internal/sqltok`](../sqltok/README.md) and validates that a statement
conforms to a known Snowflake grammar.

## Responsibility

SQL allows nested structures (parenthesised expressions, subqueries, nested option
lists), so a plain finite-state machine isn't enough — this is a **pushdown
automaton realised as recursive descent**: Go's call stack is the automaton's
memory, the `pos` cursor is the state pointer, and the per-command `Parse*` rules
are the state transitions.

It is a **leaf package**: it imports only `internal/sqltok` and must never import
`internal/sqleditor` (import cycle). It has two consumers:

1. **Diagnostics** — `internal/sqleditor.ValidateGrammar` flags statements that
   don't conform (`[]DiagMarker`).
2. **Autocomplete** — `Validator.ExpectedAt(cursorOffset)` answers "what is valid
   next at the cursor?" by parsing the prefix before the cursor and returning the
   `furthest`/`expected` set. `internal/sqleditor.GrammarExpectedAt` classifies
   that set into keyword vs token-kind completions for the frontend provider.

## Key files

| File | Purpose |
|------|---------|
| `engine.go` | The `Validator` type, terminals (`Match`/`MatchKeyword`/`MatchWord`/`MatchOp`), combinators (`Sequence`/`Choice`/`Optional`/`ZeroOrMore`/`unorderedOnce` — the last for order-independent parameter lists where each option may appear at most once, so duplicates are rejected and `ExpectedAt` stops offering a parameter already set), `furthest`/`expected` tracking + `Failure`, kind-aware name-slot constants (`KindRole`, `KindDatabaseRole`, `KindApplicationRole`, `KindServiceRole`, `KindUser`, `KindShare`, `KindWarehouse`, `KindDatabase`, `KindSchema`, `KindTable`, `KindView`, `KindStage`, `KindSemanticView`, …) and helpers (`parseIdentKind`, `parseIdentKindN`, `parseIdentKindExcluding` — rejects sibling clause keywords when a preceding keyword is optional, `parseIdentKinds`, `parseIdentKindsExcluding` — multi-kind required slots such as `FROM <table>|<view>|<stream>`, `parseIdentOrStringKind`, `parseServiceRoleName` for `service!role`, `parseUserProperties` / `parseDefaultSecondaryRoles` shared by `CREATE USER` and `ALTER USER SET`), and shared helpers (`parseIdentPath` and its part-bounded variant `parseIdentPathN(maxParts)` — used e.g. by `USE DATABASE`/`ROLE`/`WAREHOUSE` (single part) and `USE SCHEMA` (≤2 parts) so a dot-qualified name like `USE DATABASE db.schema` is rejected, issue #765; `parseUseTargetName` further rejects a bare object-type keyword as the name so a dangling `USE DATABASE`/`USE ROLE` is flagged instead of swallowing the keyword, issue #793 B17), `parseScalar` — which accepts a Scripting bind reference `:<name>`, `$<name>` (`parseDollarVar`), and the `IDENTIFIER( … )` wrapper as atoms (`parseBindVar`/`parseIdentifierFn`), `option`, `wordsValue`, `phrase`, `tagClause`, `matchIdentLike` (identifier-or-keyword atom), `parseStageRef` (`@`-prefixed stage path recording `KindStage` after `@`, incl. adjacent `-` path segments), `clusterByClause` (`CLUSTER BY [ LINEAR ] <parens>`), `consumeBalancedParens`, `consumeRest`, `showTrailers`, …) |
| `dispatch.go` | `Recognized()` + `ParseTopLevel()`: a leading-keyword → candidate-rules registry (bulk families by `Parse*` prefix via reflection, DML/misc leaders enumerated explicitly — including the documented `LS`/`RM` abbreviations of `LIST`/`REMOVE` so they are grammar-checked rather than passing silently, issue #793 C); `ExpectedAt(cursorOffset)` — the autocomplete "valid next" accessor (also invokes `narrowGrantRevokePrivileges` when the cursor sits in a `GRANT`/`REVOKE` privilege list ahead of an `ON [ALL\|FUTURE] <object_type>` target, narrowing privilege suggestions to those valid for that object type — issue #1103); plus `IdentifyStatement()` — the effective-verb classifier that looks past a leading `WITH`/CTE prefix |
| `create.go`, `alter.go`, `drop.go`, `show.go`, `describe.go`, `undrop.go`, `dml.go`, `grant_revoke.go`, `query_constructs.go`, `data_loading.go`, `execute.go`, `session.go`, `transactions.go`, `scripting.go` | One `func (v *Validator) ParseXxx() bool` per Snowflake command reference; the doc-comment header carries the command's documented syntax and verified Snowflake doc URL. `grant_revoke.go`, `show.go` (`ParseShowGrants`), `session.go` (`USE ROLE`/`USE SECONDARY ROLES`/`USE WAREHOUSE`/`USE DATABASE`/`USE SCHEMA`), `describe.go` (every `DESC`/`DESCRIBE <kind>` rule), and `CREATE`/`ALTER`/`DROP` for `USER`/`ROLE`/`DATABASE ROLE` use kind-aware name slots and structured securable/privilege/property parsers (issue #1103). ~717 rules total |
| `scripting.go` | Snowflake Scripting procedural constructs — a separate grammar layer. `ParseScriptingBlock` is the structural core: `[ DECLARE … ] BEGIN <stmt>; … [ EXCEPTION … ] END`, whose optional trailing handler is `ParseException` (`EXCEPTION WHEN <exc> [ OR <exc> … ] [ {EXIT|CONTINUE} ] THEN <stmt>; … [ WHEN … ]` — `WHEN OTHER` is just the reserved name; invoked via `Optional` from the block, not the statement `Choice` or dispatch). It is dispatched under `BEGIN` (alongside the transaction `ParseBegin`) and `DECLARE`, and recursing as a nested block. `parseScriptingStatement` is the **shared block-body `Choice`** the loop/branch/cursor issues extend by inserting their construct ahead of the permissive statement-span catch-all. `ParseDeclare` models the `DECLARE` section (and standalone rule): one-or-more `;`-terminated declarations, each dispatched by the token after `<name>` — cursor (`CURSOR FOR <query>`), RESULTSET (`RESULTSET [ {DEFAULT|:=} [ASYNC] (<query>) ]`), nested procedure (`PROCEDURE ( … ) RETURNS … AS <block>`), exception (`EXCEPTION [ (<num>, '<msg>') ]`), or the catch-all variable (`<name> [<type>] [ {DEFAULT|:=} <expr> ]`); types/queries/exprs are permissive spans (`:=` is a Colon+`=` token pair). Other constructs (`AWAIT`, `BREAK`/`EXIT`, `CANCEL`, `CASE`, `CLOSE`, `CONTINUE`/`ITERATE`, `FETCH` (`FETCH <cursor> INTO <var> [ , <var> … ]`), `FOR`, `IF`, `LET`, `LOOP`, `NULL`, `OPEN`, `RAISE`, `REPEAT`, `RETURN`, `WHILE` — the latter sixteen wired into the block-body `Choice`; `CASE` covers both the simple `CASE (<operand>) WHEN … THEN …` and searched `CASE WHEN <bool> THEN …` forms with `END [ CASE ]`, its operand/conditions consumed via `consumeExprSpan` and `ELSE` added as a branch-body boundary; `FOR` covers both the cursor-based `FOR <var> IN <cursor> DO <stmt>; … END FOR [<label>]` and counter-based `FOR <var> IN [REVERSE] <start> TO <end> {DO|LOOP} <stmt>; … END {FOR|LOOP} [<label>]` forms, the cursor form tried first so a numeric range falls through, `<start>`/`<end>` consumed via `consumeExprSpan`; `IF` covers `IF <condition> THEN <stmt>; … [ ELSEIF <condition> THEN … ] [ ELSE … ] END IF`, conditions consumed via `consumeExprSpan` up to `THEN` and `ELSEIF`/`ELSE` added as branch-body boundaries; `LET` covers the three assignment forms `LET <name> [<type>] {DEFAULT|:=} <expr>`, `LET <name> CURSOR FOR <query>`, and `LET <name> RESULTSET {DEFAULT|:=} [ASYNC] (<query>)` — like `DECLARE` but the assignment is **required**, the variable branch tried last so `<type>` cannot shadow the `CURSOR`/`RESULTSET` forms; `LOOP` covers the infinite loop `LOOP <stmt>; … END LOOP [<label>]`, exited via `BREAK`/`RETURN`; `NULL` is the no-op statement `NULL`; `OPEN` covers `OPEN <cursor> [ USING (<bind> [, <bind> …]) ]`, opening a cursor by running its query; `RAISE` covers `RAISE [ <exception_name> ]`, raising a named exception (or, with the name omitted, re-raising the current one in a handler) to halt block execution; `REPEAT` covers the post-test loop `REPEAT <stmt>; … UNTIL (<condition>) END REPEAT [<label>]` — body runs at least once, the required parenthesized condition consumed as a balanced-paren span; `RETURN` covers `RETURN <expression>`, exiting the block and returning the expression's value to the caller, the expression consumed as a permissive span up to `;`; `WHILE` covers the pre-test loop `WHILE (<condition>) {DO|LOOP} <stmt>; … END {WHILE|LOOP} [<label>]`, the required parenthesized condition consumed as a balanced-paren span like `REPEAT`; plus the standalone `ParseAssignment` — the variable update `<name> := <expr>` (`:=` only — `walrus`, never `DEFAULT`), tried before the catch-all so it gets a precise rule, …) live here too. **Variable references** (issue #648): a Scripting bind `:<name>` and `IDENTIFIER(:<name>)` are accepted as atoms in `parseScalar`; inside SQL statement bodies (VALUES, WHERE, function args, array-spread bind lists) they are already tolerated by the permissive statement/expression spans, so no per-statement change is needed |
| `ctenames.go` | `CollectCTENames(src, sig)` — the single structural CTE-alias-name scanner (handles `WITH RECURSIVE`, CTE column lists, nested WITH, unterminated bodies mid-typing). Shared by `internal/snowflake` lineage extraction and `internal/sqleditor` table-existence diagnostics (issue #559); callers apply their own normalisation. `CollectCTEDefs(src, sig)` — span-returning sibling walking the same positions; returns each member's `CTEDef` (name plus byte-offset column-list and body spans) so `internal/sqleditor` CTE-projection extraction can slice out the body without its own regex (issue #673). `CollectInsertUsingAliases(src, sig)` / `CollectInsertUsingDefs(src, sig)` — matching structural scanners for conditional `INSERT OVERWRITE INTO <target> [ AS <target_alias> ] USING ( <using_query> ) [ AS ] <delta_alias>` clauses (issue #1070), sharing the same `CTEDef` shape so `<delta_alias>` is treated as a local relation alias by lineage, table-existence, semantic validation, and autocomplete |
| `doc.go` | Package doc + `thaw:domain` annotation |

## Engine API

```go
v := sqlgrammar.New(stmt)        // tokenizes stmt into significant tokens
if v.Recognized() && !v.ParseTopLevel() {
    f := v.Failure()             // furthest token reached + expected labels
    msg := f.Message()           // "unexpected 'GROUP', expected FROM" / "unexpected end of statement, expected one of: …"
}

kind := v.IdentifyStatement()    // StmtSelect/Insert/Update/Delete/Merge (past a WITH/CTE prefix), else StmtOther

expected := v.ExpectedAt(cursor) // autocomplete: keywords/kinds valid at byte offset `cursor`
                                 // (parses the prefix before the cursor; drops the half-typed word abutting it)
```

The message names both what was **found** (the furthest token, quoted, or
`end of statement`) and what was **expected** there — naming the offending token is
what makes it actionable, since backtracking would otherwise rewind to token 0.

- **Terminals** advance on match and record an `expect` label on miss. `MatchKeyword`
  matches a lexer-classified `Keyword`; **`MatchWord`** matches any identifier-like
  token by text — use it for option/clause words, since many Snowflake words
  (`SHOW`, `SET`, `LISTING`, option names, …) are lexed as `Identifier`, not `Keyword`.
- **Combinators** save & restore `pos` so a failed attempt consumes nothing
  (backtracking) — the capability the single-pass `sqleditor/tokmatch.go` scanners lack.
- `furthest`/`expected` track the furthest position reached across all attempts, so
  a failed parse yields a useful `Failure` for diagnostics and completion.

## Dispatch & conservatism

`ParseTopLevel` tries **every** rule the leading keyword selects and accepts the
statement if any rule consumes it to the end (a single trailing `;` is tolerated),
so overlapping variants (`CREATE DATABASE` vs `CREATE DATABASE ROLE`, the several
`CREATE TABLE` forms) disambiguate by longest full match.

The grammar is lenient about **free-form spans** — `AS <query>`, procedure bodies,
policy expressions, ALTER actions are consumed via `consumeBalancedParens`/
`consumeRest` rather than modelled token-for-token. But it is **strict about
statement skeletons**: the generic `CREATE/ALTER/DROP/… <object>` index-page rules
(`ParseCreateObj`, `ParseAlterObj`, …) are excluded from dispatch (see
`dispatchExclude` in `dispatch.go`) so the specific per-command rules govern.
Consequently the validator flags unknown object types, missing required
actions/bodies, and malformed column lists — e.g. `CREATE TABLE t` (no body),
`CREATE TABLE t (dsdfssf)` (column with no data type), and `CREATE WIDGET w` are all
reported. `CREATE TABLE` requires a real column-definition list (each column
`<name> <datatype>`, the data-type *name* validated by `sqleditor.ValidateDataTypes`),
a CTAS column-alias list followed by `AS <query>`, or `AS`/`LIKE`/`CLONE`/
`USING TEMPLATE`/`FROM ARCHIVE`. `CLUSTER BY (…)` is accepted both after the column
list and — as `GET_DDL` / Snowsight "Copy DDL" emits it — before it
(`CREATE TABLE t CLUSTER BY (c) ( … )`, issue #776); the `LIKE`/`CLONE` forms take
the same trailing-option loop (`COPY GRANTS`, `CLUSTER BY`, …). The `CREATE OR ALTER`
form is accepted everywhere via `orReplace`. The same before-the-column-list
`CLUSTER BY` tolerance is applied to the other clustered table flavors that
round-trip via `GET_DDL` — dynamic (`ParseCreateDynamicTable`), Iceberg
(`ParseCreateIcebergTable` / `…SnowflakeCatalog`), interactive
(`ParseCreateInteractiveTable`, where `CLUSTER BY` is required so it is accepted in
exactly one of the two positions), and materialized views
(`ParseCreateMaterializedView`); event tables have no user column list, so their
`CLUSTER BY` already sits directly after the name (issue #776).

`SELECT` and `WITH` are modelled as structured query grammars (`ParseSelect` in `dml.go`, `ParseWith` and query-construct sub-clauses in `query_constructs.go`, issue #1105): `SELECT [ ALL | DISTINCT ] [ TOP <n> ] <projection> [ INTO :<var> [, …] ]` (supporting Snowflake's trailing comma in a projection list before a clause boundary, e.g. `SELECT a, b, FROM t`, while keeping a trailing comma at EOF incomplete for mid-typing autocomplete and committing to `TOP <n>` only when followed by a number, bind/session variable, or EOF so bare `SELECT top FROM t` and `SELECT TOP 1 top FROM t` remain valid) followed by structured `FROM` (`objectReference` emitting `KindTable`/`KindView`/`KindStream` incl. double-dot default-PUBLIC shorthand `db..t`, `KindStage` after `@` — plus single-quoted `'@stage/path'` — with `FILE_FORMAT`/`PATTERN` stage params and in `DIRECTORY(@…)`, `KindSemanticView` in `SEMANTIC_VIEW(…)` requiring at least one of `METRICS`/`FACTS`/`DIMENSIONS`, plus `LATERAL`, `TABLE(…)`, `ERROR_TABLE(…)`, `DYNAMIC_TABLE_REFRESH_BOUNDARY(…)`, `IDENTIFIER(…)` incl. `?` binds, parenthesized and unparenthesized `VALUES (…)` with non-empty tuples, subqueries incl. parenthesized set operations `((SELECT …) UNION …)`, parenthesized joins, `AT`/`BEFORE` incl. Iceberg `VERSION_TAG`/`VERSION_REF`/`VERSION` for `AT` and `TIMESTAMP`/`OFFSET`/`STATEMENT` for `BEFORE`, `CHANGES … {AT|BEFORE (STATEMENT => …)} [END]` and `AT|BEFORE … CHANGES [END]`, `MATCH_RECOGNIZE`, chained `PIVOT`/`UNPIVOT [INCLUDE|EXCLUDE NULLS]`, `RESAMPLE` with `IS_GENERATED()`/`BUCKET_START()` `METADATA_COLUMNS`, `SAMPLE`/`TABLESAMPLE` with numeric/`:var`/`$var`/`?` binds and `ROWS` disallowed on `SYSTEM`/`BLOCK` and `SEED`/`REPEATABLE` disallowed after `ROWS`, all `JOIN` modifiers requiring a join type before `DIRECTED` and read-order `FIRST`/`LAST` gated on `DIRECTED`, `ASOF JOIN … MATCH_CONDITION` requiring `<`/`<=`/`>`/`>=` and `ON` equality conditions joined only with `AND`, and `START WITH` / `CONNECT BY` requiring `PRIOR` once per expression), optional `WHERE` / `GROUP BY` (`ALL`, `CUBE(…)`, `ROLLUP(…)`, `GROUPING SETS(…)`, committing to extensions only when `(` or `SETS` follows so bare `GROUP BY cube` / `GROUP BY cube ORDER BY 1` / `GROUP BY grouping` remain valid column names) / `HAVING` / `QUALIFY`, ordered trailing `[ ORDER BY … [ASC|DESC] [NULLS FIRST|LAST] ] [ LIMIT/OFFSET/FETCH (incl. NULL, '', $$$$, bind vars) ] [ FOR UPDATE [NOWAIT|WAIT <n>] ]`, and set operators (`UNION` / `INTERSECT` / `EXCEPT` / `MINUS`, each with optional `[ ALL | DISTINCT ] [ BY NAME ]` — issue #793 F). `ParseWith` parses CTE bodies through the same query grammar and requires a trailing query or DML statement. Non-reserved words (`LIMIT`, `OFFSET`, `FETCH`, `EXCEPT`, `SAMPLE`, `TOP`, `CUBE`, `ROLLUP`, `GROUPING`, `MATCH_RECOGNIZE`, `RESAMPLE`, …) remain valid unquoted identifiers in column, table, and alias positions while clause keywords and construct sub-options are surfaced accurately by `ExpectedAt`. A trailing comma in a `FROM` list or at EOF of a projection stays incomplete so `ExpectedAt` offers another item (`expression`, `table`/`view`/`stream`) instead of the next clause's keyword. Known leniencies / trade-offs: `SAMPLE [BERNOULLI|ROW] (10) REPEATABLE|SEED (<seed>)` is tolerated even when `SYSTEM`/`BLOCK` is omitted; `(VALUES (1), (DEFAULT))` is tolerated because `VALUES` tuple bodies are parsed as balanced parens; and `DIRECTED` is intentionally excluded as a bare (`AS`-less) table alias so `a DIRECTED JOIN b` without a join type is diagnosed (use `AS directed` or `"directed"`).

## Tests

- Per-family `*_test.go` files (e.g. `create_batch_*_test.go`, `show_batch_*_test.go`)
  with valid + invalid cases per rule, via the shared `assertValid`/`assertInvalid`
  helpers in `grammar_test.go`.
- `create_meta_test.go` — reflection meta-test asserting **every** `Parse*` rule
  rejects input with no significant tokens or a non-command leading word (guards
  against stubs and over-leniency).
- `dispatch_test.go` — `Recognized`/`ParseTopLevel` across all families.
- `classify_test.go` — `IdentifyStatement` (incl. the WITH/CTE bypass) and the
  `Failure.Message` token naming.

## Gotchas

- `sqltok.Token` has **no `Value` field** — recover text with `tok.Text(src)`.
- `->` lexes as **two** operator tokens (`-` then `>`); match with `MatchOp("-")`
  then `MatchOp(">")`.
- `=` and `=>` are `Operator` tokens distinguished by text (`MatchOp`).
- New per-command rules go in the matching `<verb>.go` file; sub-rules should be
  **function-local closures** (package-level helpers live in `engine.go`).

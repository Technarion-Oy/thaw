package sqlgrammar

import (
	"strings"

	"thaw/internal/sqltok"
)

// Query syntax constructs (SELECT / WITH sub-clauses).
//
// Each exported Parse* function corresponds to one Snowflake query-construct
// reference page (https://docs.snowflake.com/en/sql-reference/constructs — see
// each function's header comment for its documented syntax and URL). The
// chainable internal helpers below compose the same construct grammar directly
// into ParseSelect (dml.go) and ParseWith so live diagnostics and ExpectedAt
// autocomplete cover FROM objectReference / joins, time travel, CHANGES,
// MATCH_RECOGNIZE, PIVOT / UNPIVOT, SAMPLE / TABLESAMPLE, RESAMPLE,
// SEMANTIC_VIEW, START WITH / CONNECT BY, GROUP BY (CUBE / ROLLUP / GROUPING
// SETS), ORDER BY, LIMIT / OFFSET / FETCH, INTO, TOP, and FOR UPDATE.

// ParseWith validates the Snowflake `WITH` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/with
//
// Syntax:
//
//	[ WITH
//	       <cte_name1> [ ( <cte_column_list> ) ] AS ( SELECT ...  )
//	   [ , <cte_name2> [ ( <cte_column_list> ) ] AS ( SELECT ...  ) ]
//	   [ , <cte_nameN> [ ( <cte_column_list> ) ] AS ( SELECT ...  ) ]
//	]
//	SELECT ...
//
//	[ WITH [ RECURSIVE ]
//	       <cte_name1> ( <cte_column_list> ) AS ( anchorClause UNION ALL recursiveClause )
//	   [ , <cte_name2> ( <cte_column_list> ) AS ( anchorClause UNION ALL recursiveClause ) ]
//	   [ , <cte_nameN> ( <cte_column_list> ) AS ( anchorClause UNION ALL recursiveClause ) ]
//	]
//	SELECT ...
//
//	anchorClause ::=
//	    SELECT <anchor_column_list> FROM ...
//
//	recursiveClause ::=
//	    SELECT <recursive_column_list> FROM ... [ JOIN ... ]
func (v *Validator) ParseWith() bool {
	cte := func() bool {
		return v.Sequence(
			func() bool { return v.parseIdentPathN(1) },
			func() bool { return v.Optional(func() bool { return v.parseNonEmptyParens("column") }) },
			func() bool { return v.MatchWord("AS") },
			func() bool { return v.Match(sqltok.LParen) },
			v.parseSubqueryBody,
			func() bool { return v.Match(sqltok.RParen) },
		)
	}
	return v.Sequence(
		func() bool { return v.MatchKeyword("WITH") },
		func() bool { return v.Optional(func() bool { return v.MatchWord("RECURSIVE") }) },
		cte,
		func() bool {
			return v.ZeroOrMore(func() bool {
				return v.Sequence(func() bool { return v.Match(sqltok.Comma) }, cte)
			})
		},
		v.parseWithTrailingStmt,
	)
}

// ParseTopN validates the Snowflake `TOP_N` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/top_n
//
// Syntax:
//
//	SELECT
//	  [ TOP <n> ]
//	    ...
//	FROM ...
//	[ ORDER BY ... ]
//	[ ... ]
func (v *Validator) ParseTopN() bool {
	return v.ParseSelect()
}

// ParseInto validates the Snowflake `INTO` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/into
//
// Syntax:
//
//	SELECT <expression1>
//	   [ , <expression2> ]
//	   [ , <expressionN> ]
//	[ INTO :<variable1> ]
//	   [ , :<variable2> ]
//	   [ , :<variableN> ]
//	FROM ...
//	WHERE ...
//	[ ... ]
func (v *Validator) ParseInto() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("SELECT") },
		func() bool { return v.Optional(v.wordsValue("ALL", "DISTINCT")) },
		v.selectTopClause,
		func() bool { return v.consumeClauseBodyOpts(true, "expression", true, false) },
		v.selectIntoClause,
		func() bool { return v.Optional(v.selectFromClause) },
		func() bool { return v.Optional(v.selectWhereClause) },
		func() bool { return v.Optional(v.selectGroupByClause) },
		func() bool { return v.Optional(v.selectHavingClause) },
		func() bool { return v.Optional(v.selectQualifyClause) },
		v.parseSelectTail,
	)
}

// ParseFrom validates the Snowflake `FROM` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/from
//
// Syntax:
//
//	SELECT ...
//	FROM objectReference [ JOIN objectReference [ ... ] ]
//	[ ... ]
//
//	objectReference ::=
//	   {
//	      [<namespace>.]<object_name>
//	           [ AT | BEFORE ( <object_state> ) ]
//	           [ CHANGES ( <change_tracking_type> ) ]
//	           [ MATCH_RECOGNIZE ]
//	           [ PIVOT | UNPIVOT ]
//	           [ RESAMPLE ]
//	           [ [ AS ] <alias_name> ]
//	           [ SAMPLE ]
//	      | <table_function>
//	           [ PIVOT | UNPIVOT ]
//	           [ [ AS ] <alias_name> ]
//	           [ SAMPLE ]
//	      | ( VALUES (...) )
//	           [ SAMPLE ]
//	      | [ LATERAL ] ( <subquery> )
//	           [ [ AS ] <alias_name> ]
//	      | @[<namespace>.]<stage_name>[/<path>]
//	           [ ( FILE_FORMAT => <format_name>, PATTERN => '<regex_pattern>' ) ]
//	           [ [ AS ] <alias_name> ]
//	      | DIRECTORY( @<stage_name> )
//	      | SEMANTIC_VIEW( ... )
//	      | ERROR_TABLE( <base_table_name> )
//	      | DYNAMIC_TABLE_REFRESH_BOUNDARY( <object_name> )
//	           [ AT | BEFORE ( <object_state> ) ]
//	           [ CHANGES ( <change_tracking_type> ) ]
//	           [ [ AS ] <alias_name> ]
//	   }
func (v *Validator) ParseFrom() bool {
	return v.Sequence(
		v.selectFromClause,
		v.consumeRest,
	)
}

// ParseAtBefore validates the Snowflake `AT_BEFORE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/at-before
//
// Syntax:
//
//	SELECT ...
//	FROM ...
//	  { AT (
//	      { TIMESTAMP => <timestamp> |
//	        OFFSET => <time_difference> |
//	        STATEMENT => <id> |
//	        STREAM => '<name>' |
//	        VERSION_TAG => '<tag_name>' |
//	        VERSION_REF => '<ref_name>' |
//	        VERSION => <snapshot_id> }
//	    )
//	  | BEFORE (
//	      { TIMESTAMP => <timestamp> |
//	        OFFSET => <time_difference> |
//	        STATEMENT => <id> }
//	    ) }
//	[ ... ]
func (v *Validator) ParseAtBefore() bool {
	return v.Sequence(
		v.parseAtBeforeClause,
		v.consumeRest,
	)
}

// ParseChanges validates the Snowflake `CHANGES` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/changes
//
// Syntax:
//
//	SELECT ...
//	FROM ...
//	   CHANGES ( INFORMATION => { DEFAULT | APPEND_ONLY } )
//	   AT ( { TIMESTAMP => <timestamp> | OFFSET => <time_difference> | STATEMENT => <id> | STREAM => '<name>' } ) | BEFORE ( STATEMENT => <id> )
//	   [ END( { TIMESTAMP => <timestamp> | OFFSET => <time_difference> | STATEMENT => <id> } ) ]
//	[ ... ]
func (v *Validator) ParseChanges() bool {
	return v.Sequence(
		v.parseChangesClause,
		v.consumeRest,
	)
}

// ParseConnectBy validates the Snowflake `CONNECT_BY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/connect-by
//
// Syntax:
//
//	SELECT <column_list> [ , <level_expression> ]
//	  FROM <data_source>
//	    [ START WITH <predicate> ]
//	    CONNECT BY [ PRIOR ] <col1_identifier> = [ PRIOR ] <col2_identifier>
//	           [ , [ PRIOR ] <col3_identifier> = [ PRIOR ] <col4_identifier> ]
//	           ...
//	  ...
func (v *Validator) ParseConnectBy() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("SELECT") },
		func() bool { return v.Optional(v.wordsValue("ALL", "DISTINCT")) },
		v.selectTopClause,
		func() bool { return v.consumeClauseBodyOpts(true, "expression", true, false) },
		func() bool { return v.Optional(v.selectIntoClause) },
		func() bool { return v.MatchWord("FROM") },
		v.parseTableExprList,
		v.parseHierarchicalClause,
		v.consumeRest,
	)
}

// ParseJoin validates the Snowflake `JOIN` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/join
//
// Syntax:
//
//	SELECT ...
//	FROM <object_ref1> [
//	                     {
//	                       INNER
//	                       | { LEFT | RIGHT | FULL } [ OUTER ]
//	                     }
//	                     [ DIRECTED ]
//	                   ]
//	                   JOIN <object_ref2>
//	  [ ON <condition> ]
//	  [ { FIRST | LAST } ( <alias> ) ]
//	[ ... ]
//
//	SELECT *
//	FROM <object_ref1> [
//	                     {
//	                       INNER
//	                       | { LEFT | RIGHT | FULL } [ OUTER ]
//	                     }
//	                     [ DIRECTED ]
//	                   ]
//	                   JOIN <object_ref2>
//	  [ USING( <column_list> ) ]
//	  [ { FIRST | LAST } ( <alias> ) ]
//	[ ... ]
//
//	SELECT ...
//	FROM <object_ref1> [
//	                     {
//	                       NATURAL [
//	                                 {
//	                                   INNER
//	                                   | { LEFT | RIGHT | FULL } [ OUTER ]
//	                                 }
//	                                 [ DIRECTED ]
//	                               ]
//	                       | CROSS  [ DIRECTED ]
//	                     }
//	                   ]
//	                   JOIN <object_ref2>
//	[ ... ]
func (v *Validator) ParseJoin() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("FROM") },
		v.parseTablePrimary,
		v.parseRegularJoinClause,
		func() bool { return v.ZeroOrMore(v.parseJoinClause) },
		v.consumeRest,
	)
}

// ParseAsofJoin validates the Snowflake `ASOF_JOIN` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/asof-join
//
// Syntax:
//
//	FROM <left_table> ASOF JOIN <right_table>
//	  MATCH_CONDITION ( <left_table.timecol> <comparison_operator> <right_table.timecol> )
//	  [ ON <table.col> = <table.col> [ AND ... ] | USING ( <column_list> ) ]
func (v *Validator) ParseAsofJoin() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("FROM") },
		v.parseTablePrimary,
		v.parseAsofJoinClause,
		func() bool { return v.ZeroOrMore(v.parseJoinClause) },
		v.consumeRest,
	)
}

// ParseLateral validates the Snowflake `LATERAL` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/join-lateral
//
// Syntax:
//
//	SELECT ...
//	  FROM <left_hand_table_expression>, LATERAL ( <inline_view> )
//	...
func (v *Validator) ParseLateral() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("FROM") },
		v.parseTableExpr,
		func() bool { return v.Match(sqltok.Comma) },
		v.parseLateralPrimary,
		v.parseTablePrimaryModifiers,
		v.consumeRest,
	)
}

// ParseMatchRecognize validates the Snowflake `MATCH_RECOGNIZE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/match_recognize
//
// Syntax:
//
//	MATCH_RECOGNIZE (
//	    [ PARTITION BY <expr> [, ... ] ]
//	    [ ORDER BY <expr> [, ... ] ]
//	    [ MEASURES <expr> [AS] <alias> [, ... ] ]
//	    [ ONE ROW PER MATCH |
//	      ALL ROWS PER MATCH [ { SHOW EMPTY MATCHES | OMIT EMPTY MATCHES | WITH UNMATCHED ROWS } ]
//	      ]
//	    [ AFTER MATCH SKIP
//	          {
//	          PAST LAST ROW   |
//	          TO NEXT ROW   |
//	          TO [ { FIRST | LAST} ] <symbol>
//	          }
//	      ]
//	    PATTERN ( <pattern> )
//	    DEFINE <symbol> AS <expr> [, ... ]
//	)
func (v *Validator) ParseMatchRecognize() bool {
	return v.Sequence(
		v.parseMatchRecognizeClause,
		v.consumeRest,
	)
}

// ParsePivot validates the Snowflake `PIVOT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/pivot
//
// Syntax:
//
//	SELECT ...
//	FROM ...
//	   PIVOT ( <aggregate_function> ( <pivot_column> ) [ [ AS ] <alias> ]
//	            FOR <value_column> IN (
//	              <pivot_value_1> [ [ AS ] <alias> ] [ , <pivot_value_2> [ [ AS ] <alias> ] ... ]
//	              | ANY [ ORDER BY ... ]
//	              | <subquery>
//	            )
//	            [ DEFAULT ON NULL (<value>) ]
//	         )
//
//	[ ... ]
func (v *Validator) ParsePivot() bool {
	return v.Sequence(
		v.parsePivotClause,
		v.consumeRest,
	)
}

// ParseUnpivot validates the Snowflake `UNPIVOT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/unpivot
//
// Syntax:
//
//	SELECT ...
//	FROM ...
//	    UNPIVOT [ { INCLUDE | EXCLUDE } NULLS ]
//	      ( <value_column>
//	        FOR <name_column> IN (
//	          <col> [ [ AS ] <col_alias> ],
//	          ...
//	        )
//	      )
//
//	[ ... ]
func (v *Validator) ParseUnpivot() bool {
	return v.Sequence(
		v.parseUnpivotClause,
		v.consumeRest,
	)
}

// ParseValues validates the Snowflake `VALUES` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/values
//
// Syntax:
//
//	SELECT ...
//	FROM ( VALUES ( <expr> [ , <expr> [ , ... ] ] ) [ , ( ... ) ] )
//	  [ [ AS ] <table_alias> [ ( <column_alias> [ , ... ] ) ] ]
//	[ ... ]
func (v *Validator) ParseValues() bool {
	return v.Choice(
		// Standalone VALUES query: VALUES ( … ) [ , ( … ) ]* [ ORDER BY / LIMIT … ]
		func() bool {
			return v.Sequence(
				v.parseValuesBody,
				v.consumeRest,
			)
		},
		// Table-source form: FROM ( VALUES ( … ) [ , ( … ) ]* ) [ [AS] alias [(cols)] ]
		func() bool {
			return v.Sequence(
				func() bool { return v.MatchKeyword("FROM") },
				func() bool { return v.Match(sqltok.LParen) },
				v.parseValuesBody,
				func() bool { return v.Match(sqltok.RParen) },
				v.consumeRest,
			)
		},
	)
}

// ParseSample validates the Snowflake `SAMPLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/sample
//
// Syntax:
//
//	SELECT ...
//	FROM ...
//	  { SAMPLE | TABLESAMPLE } [ samplingMethod ]
//	[ ... ]
//
//	samplingMethod ::= { { BERNOULLI | ROW } ( { <probability> | <num> ROWS } ) |
//	                     { SYSTEM | BLOCK } ( <probability> ) [ { REPEATABLE | SEED } ( <seed> ) ] }
func (v *Validator) ParseSample() bool {
	return v.Sequence(
		v.parseSampleClause,
		v.consumeRest,
	)
}

// ParseResample validates the Snowflake `RESAMPLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/resample
//
// Syntax:
//
//	FROM <object_reference> [ [ AS ] <alias_name> ]
//	  RESAMPLE(
//	    USING <time_series_column>
//	    INCREMENT BY <time_series_constant>
//	    [ PARTITION BY <partition_column> [ , ... ] ]
//	    [ METADATA_COLUMNS
//	        { IS_GENERATED() | BUCKET_START() } [ [ AS ] <alias_name> ] [ , ... ] ]
//	    )
func (v *Validator) ParseResample() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("FROM") },
		v.parseTablePrimaryBase,
		func() bool { return v.Optional(func() bool { return v.parseTableAlias(false) }) },
		v.parseResampleClause,
		v.consumeRest,
	)
}

// ParseSemanticView validates the Snowflake `SEMANTIC_VIEW` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/semantic_view
//
// Syntax:
//
//	SEMANTIC_VIEW(
//	  [<namespace>.]<semantic_view_name>
//	  [
//	    {
//	      METRICS <metric_expr> [ [ AS ] <alias> ] [ , ... ] |
//	      FACTS <fact_expr>  [ , ... ]
//	    }
//	  ]
//	  [ DIMENSIONS <dimension_expr>  [ [ AS ] <alias> ] [ , ... ] ]
//	  [ WHERE <predicate> ]
//	  [ VARIABLES <variable> { = | => } <value> [ , ... ] ]
//	)
func (v *Validator) ParseSemanticView() bool {
	return v.Sequence(
		v.parseSemanticViewPrimary,
		v.consumeRest,
	)
}

// ParseWhere validates the Snowflake `WHERE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/where
//
// Syntax:
//
//	...
//	WHERE <predicate>
//	[ ... ]
func (v *Validator) ParseWhere() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("WHERE") },
		func() bool { return !v.AtEnd() }, // require at least one predicate token
		v.consumeRest,
	)
}

// ParseGroupBy validates the Snowflake `GROUP_BY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/group-by
//
// Syntax:
//
//	SELECT ...
//	  FROM ...
//	  [ ... ]
//	  GROUP BY groupItem [ , groupItem [ , ... ] ]
//	  [ ... ]
//
//	SELECT ...
//	  FROM ...
//	  [ ... ]
//	  GROUP BY ALL
//	  [ ... ]
//
//	groupItem ::= { <column_alias> | <position> | <expr> }
func (v *Validator) ParseGroupBy() bool {
	return v.Sequence(
		v.selectGroupByClause,
		v.consumeRest,
	)
}

// ParseGroupByCube validates the Snowflake `GROUP_BY_CUBE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/group-by-cube
//
// Syntax:
//
//	SELECT ...
//	FROM ...
//	[ ... ]
//	GROUP BY [ groupItem [ , groupItem [ , ... ] ] , ] CUBE ( groupItem [ , groupItem [ , ... ] ] )
//	[ ... ]
//
//	groupItem ::= { <column_alias> | <position> | <expr> }
func (v *Validator) ParseGroupByCube() bool {
	upTo := func() bool {
		if v.AtEnd() {
			return false
		}
		t := v.Peek()
		if t.Kind.IsIdentLike() && strings.EqualFold(t.Text(v.src), "CUBE") {
			return false
		}
		if t.Kind == sqltok.LParen {
			return v.consumeBalancedParens()
		}
		v.advance()
		return true
	}
	return v.Sequence(
		func() bool { return v.phrase("GROUP", "BY") },
		func() bool { return v.ZeroOrMore(upTo) },
		func() bool { return v.MatchWord("CUBE") },
		func() bool { return v.parseNonEmptyParens("grouping element") },
		v.consumeRest,
	)
}

// ParseGroupByGroupingSets validates the Snowflake `GROUP_BY_GROUPING_SETS` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/group-by-grouping-sets
//
// Syntax:
//
//	SELECT ...
//	FROM ...
//	[ ... ]
//	GROUP BY [ groupItem [ , groupItem [ , ... ] ] , ] GROUPING SETS ( groupSet [ , groupSet [ , ... ] ] )
//	[ ... ]
//
//	groupItem ::= { <column_alias> | <position> | <expr> }
//
//	groupSet ::= groupItem | ( groupItem [ , groupItem [ , ... ] ] )
func (v *Validator) ParseGroupByGroupingSets() bool {
	upTo := func() bool {
		if v.AtEnd() {
			return false
		}
		t := v.Peek()
		if t.Kind.IsIdentLike() && strings.EqualFold(t.Text(v.src), "GROUPING") {
			return false
		}
		if t.Kind == sqltok.LParen {
			return v.consumeBalancedParens()
		}
		v.advance()
		return true
	}
	return v.Sequence(
		func() bool { return v.phrase("GROUP", "BY") },
		func() bool { return v.ZeroOrMore(upTo) },
		func() bool { return v.phrase("GROUPING", "SETS") },
		func() bool { return v.parseNonEmptyParens("grouping set") },
		v.consumeRest,
	)
}

// ParseGroupByRollup validates the Snowflake `GROUP_BY_ROLLUP` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/group-by-rollup
//
// Syntax:
//
//	SELECT ...
//	FROM ...
//	[ ... ]
//	GROUP BY [ groupItem [ , groupItem [ , ... ] ] , ] ROLLUP ( groupItem [ , groupItem [ , ... ] ] )
//	[ ... ]
//
//	groupItem ::= { <column_alias> | <position> | <expr> }
func (v *Validator) ParseGroupByRollup() bool {
	upTo := func() bool {
		if v.AtEnd() {
			return false
		}
		t := v.Peek()
		if t.Kind.IsIdentLike() && strings.EqualFold(t.Text(v.src), "ROLLUP") {
			return false
		}
		if t.Kind == sqltok.LParen {
			return v.consumeBalancedParens()
		}
		v.advance()
		return true
	}
	return v.Sequence(
		func() bool { return v.phrase("GROUP", "BY") },
		func() bool { return v.ZeroOrMore(upTo) },
		func() bool { return v.MatchWord("ROLLUP") },
		func() bool { return v.parseNonEmptyParens("grouping element") },
		v.consumeRest,
	)
}

// ParseHaving validates the Snowflake `HAVING` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/having
//
// Syntax:
//
//	SELECT ...
//	FROM ...
//	GROUP BY ...
//	HAVING <predicate>
//	[ ... ]
func (v *Validator) ParseHaving() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("HAVING") },
		func() bool { return !v.AtEnd() },
		v.consumeRest,
	)
}

// ParseQualify validates the Snowflake `QUALIFY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/qualify
//
// Syntax:
//
//	QUALIFY <predicate>
//
//	SELECT <column_list>
//	  FROM <data_source>
//	  [GROUP BY ...]
//	  [HAVING ...]
//	  QUALIFY <predicate>
//	  [ ... ]
func (v *Validator) ParseQualify() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("QUALIFY") },
		func() bool { return !v.AtEnd() },
		v.consumeRest,
	)
}

// ParseOrderBy validates the Snowflake `ORDER_BY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/order-by
//
// Syntax:
//
//	SELECT ...
//	  FROM ...
//	  ORDER BY orderItem [ , orderItem , ... ]
//	  [ ... ]
//
//	orderItem ::= { <column_alias> | <position> | <expr> } [ { ASC | DESC } ] [ NULLS { FIRST | LAST } ]
//
//	SELECT ...
//	  FROM ...
//	  ORDER BY ALL [ { ASC | DESC } ] [ NULLS { FIRST | LAST } ]
//	  [ ... ]
func (v *Validator) ParseOrderBy() bool {
	return v.Sequence(
		v.selectOrderByClause,
		v.consumeRest,
	)
}

// ParseLimitFetch validates the Snowflake `LIMIT_FETCH` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/limit
//
// Syntax:
//
//	SELECT ...
//	FROM ...
//	[ ORDER BY ... ]
//	LIMIT <count> [ OFFSET <start> ]
//	[ ... ]
//
//	SELECT ...
//	FROM ...
//	[ ORDER BY ... ]
//	[ OFFSET <start> [ { ROW | ROWS } ] ] [ FETCH [ { FIRST | NEXT } ] <count> [ { ROW | ROWS } ] [ ONLY ] ]
//	[ ... ]
//
// Both <count> and <start> accept a non-negative integer constant, NULL, empty
// string (''), empty dollar-quoted string ($$$$), or a bind variable (:var, ?, $var).
func (v *Validator) ParseLimitFetch() bool {
	return v.Sequence(
		v.selectLimitFetchClause,
		v.consumeRest,
	)
}

// ParseForUpdate validates the Snowflake `FOR_UPDATE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/constructs/for-update
//
// Syntax:
//
//	SELECT ...
//	  FROM ...
//	  [ ... ]
//	  FOR UPDATE [ NOWAIT | WAIT <wait_time> ]
func (v *Validator) ParseForUpdate() bool {
	return v.selectForUpdateClause()
}

// -- SELECT statement composition (consumed by ParseSelect in dml.go and ParseWith) --

// selectClauseBoundaries are the reserved keywords that unconditionally begin a
// top-level SELECT clause or a set operator. Non-reserved words that also start
// clauses — LIMIT, OFFSET, FETCH (row limits) and EXCEPT (set operator) — are
// NOT listed unconditionally because they are legal unquoted identifiers; they
// are handled contextually by exceptBeginsSetOp and rowLimitBeginsClause.
var selectClauseBoundaries = map[string]bool{
	"FROM": true, "WHERE": true, "GROUP": true, "HAVING": true, "QUALIFY": true,
	"ORDER": true, "FOR": true,
	"UNION": true, "INTERSECT": true, "MINUS": true,
}

// rowLimitPrevConnectors are words that expect an expression operand next, so a
// following LIMIT/OFFSET/FETCH is an identifier in that expression rather than
// the start of a row-limit clause.
var rowLimitPrevConnectors = map[string]bool{
	"AS": true, "AND": true, "OR": true, "NOT": true, "IS": true, "IN": true,
	"LIKE": true, "ILIKE": true, "RLIKE": true, "REGEXP": true, "BETWEEN": true,
	"CASE": true, "WHEN": true, "THEN": true, "ELSE": true, "BY": true,
	"ON": true, "USING": true, "SELECT": true, "DISTINCT": true, "WHERE": true,
	"HAVING": true, "QUALIFY": true, "PRIOR": true, "COLLATE": true, "ESCAPE": true,
	"EXISTS": true, "ANY": true, "SOME": true,
}

// fromTableNameExcluded lists unquoted reserved keywords that cannot start a
// table/view/stream name in FROM/JOIN (preventing dangling clauses such as
// `FROM a JOIN WHERE x = 1` from swallowing a clause keyword as a table name).
// Non-reserved words (LIMIT, OFFSET, FETCH, EXCEPT, SAMPLE, AT, BEFORE, etc.)
// are deliberately NOT excluded so `SELECT * FROM limit` / `FROM sample` stay valid.
var fromTableNameExcluded = []string{
	"SELECT", "FROM", "WHERE", "GROUP", "HAVING", "QUALIFY", "ORDER", "FOR",
	"UNION", "INTERSECT", "MINUS", "INTO",
	"JOIN", "INNER", "LEFT", "RIGHT", "FULL", "OUTER", "CROSS", "NATURAL", "ASOF", "ON", "USING",
	"LATERAL",
	"WHEN", "THEN", "ELSE", "END", "AND", "OR", "NOT", "AS", "BY",
	"SET", "UPDATE", "DELETE", "INSERT", "CREATE", "ALTER", "DROP", "GRANT", "REVOKE",
	"WITH", "DISTINCT", "ALL", "CASE", "VALUES",
}

// fromAsAliasExcluded lists unquoted reserved keywords that cannot be used as
// an alias even after an explicit `AS` (so `FROM t AS WHERE ...` is rejected,
// while non-reserved aliases like `AS key`, `AS first`, `AS limit` remain valid).
var fromAsAliasExcluded = map[string]bool{
	"SELECT": true, "FROM": true, "WHERE": true, "GROUP": true, "HAVING": true,
	"QUALIFY": true, "ORDER": true, "FOR": true, "UNION": true, "INTERSECT": true,
	"MINUS": true, "INTO": true, "JOIN": true, "ON": true, "USING": true,
	"WHEN": true, "THEN": true, "ELSE": true, "END": true, "AND": true, "OR": true,
	"NOT": true, "AS": true, "BY": true,
}

// fromBareAliasExcluded lists unquoted keywords that cannot be parsed as an
// AS-less table alias after a FROM/JOIN object reference, so construct and
// clause keywords (including malformed/dangling ones like `FROM t SAMPLE`,
// `FROM t AT`, `FROM t LIMIT`, `FROM t PIVOT`, `FROM a OUTER JOIN b`) are never
// silently swallowed as aliases.
var fromBareAliasExcluded = map[string]bool{
	"SELECT": true, "FROM": true, "WHERE": true, "GROUP": true, "HAVING": true,
	"QUALIFY": true, "ORDER": true, "FOR": true, "UNION": true, "INTERSECT": true,
	"EXCEPT": true, "MINUS": true, "INTO": true,
	"LIMIT": true, "OFFSET": true, "FETCH": true,
	"JOIN": true, "INNER": true, "LEFT": true, "RIGHT": true, "FULL": true,
	"OUTER": true, "CROSS": true, "NATURAL": true, "DIRECTED": true, "ASOF": true,
	"ON": true, "USING": true, "MATCH_CONDITION": true,
	"AT": true, "BEFORE": true, "CHANGES": true, "END": true,
	"PIVOT": true, "UNPIVOT": true,
	"SAMPLE": true, "TABLESAMPLE": true, "LATERAL": true,
	"REPEATABLE": true, "SEED": true,
	"START": true, "CONNECT": true, "PRIOR": true,
	"AS": true, "SET": true, "VALUES": true, "WITH": true,
	"WHEN": true, "THEN": true, "ELSE": true, "AND": true, "OR": true, "NOT": true, "BY": true,
}

// peekUnquotedWord reports whether the token at v.pos is an unquoted
// identifier-like token matching word (case-insensitive), without moving pos or
// recording an expectation.
func (v *Validator) peekUnquotedWord(word string) bool {
	return v.peekUnquotedWordAt(v.pos, word)
}

func (v *Validator) peekUnquotedWordAt(idx int, word string) bool {
	if idx < 0 || idx >= len(v.tokens) {
		return false
	}
	t := v.tokens[idx]
	return t.Kind != sqltok.QuotedIdent && t.Kind.IsIdentLike() && strings.EqualFold(t.Text(v.src), word)
}

// parseNonEmptyParens matches a balanced `( … )` group containing at least one
// token inside, recording label on empty `()` and `)` on unclosed parens.
func (v *Validator) parseNonEmptyParens(label string) bool {
	if !v.Match(sqltok.LParen) {
		return false
	}
	if v.AtEnd() || v.Peek().Kind == sqltok.RParen {
		v.expect(label)
		return false
	}
	depth := 1
	for depth > 0 {
		if v.AtEnd() {
			v.expect(")")
			return false
		}
		switch v.Peek().Kind {
		case sqltok.LParen:
			depth++
		case sqltok.RParen:
			depth--
		}
		v.advance()
	}
	return true
}

// atSelectBoundary reports whether the cursor sits at a top-level clause
// boundary: a reserved clause / set-operator keyword, a closing paren (the end of
// an enclosing subquery), a semicolon, or end of input.
func (v *Validator) atSelectBoundary() bool {
	if v.AtEnd() {
		return true
	}
	t := v.Peek()
	switch t.Kind {
	case sqltok.RParen, sqltok.Semicolon:
		return true
	}
	if !t.Kind.IsIdentLike() || t.Kind == sqltok.QuotedIdent {
		return false
	}
	w := strings.ToUpper(t.Text(v.src))
	if w == "EXCEPT" {
		return v.exceptBeginsSetOp()
	}
	if w == "GROUP" && v.pos > 0 && strings.EqualFold(v.tokens[v.pos-1].Text(v.src), "WITHIN") {
		return false
	}
	if w == "FROM" && v.pos > 0 && strings.EqualFold(v.tokens[v.pos-1].Text(v.src), "DISTINCT") {
		return false
	}
	return selectClauseBoundaries[w]
}

// exceptBeginsSetOp decides whether an EXCEPT at the cursor is the set operator
// (a clause boundary) rather than an identifier or a `* EXCEPT (cols)` exclusion.
func (v *Validator) exceptBeginsSetOp() bool {
	next := v.pos + 1
	if next >= len(v.tokens) {
		return false
	}
	nt := v.tokens[next]
	if nt.Kind.IsIdentLike() {
		switch strings.ToUpper(nt.Text(v.src)) {
		case "SELECT", "WITH", "VALUES", "ALL", "DISTINCT":
			return true
		}
		return false
	}
	if nt.Kind == sqltok.LParen && next+1 < len(v.tokens) {
		inner := v.tokens[next+1]
		if inner.Kind.IsIdentLike() {
			switch strings.ToUpper(inner.Text(v.src)) {
			case "SELECT", "WITH", "VALUES":
				return true
			}
		}
	}
	return false
}

// rowLimitBeginsClause reports whether an unquoted LIMIT, OFFSET, or FETCH at
// v.pos begins a trailing row-limit clause rather than being used as an
// identifier (column name or projection alias).
func (v *Validator) rowLimitBeginsClause(clauseStart int, inProjection bool) bool {
	if v.pos <= clauseStart || v.AtEnd() {
		return false
	}
	t := v.Peek()
	if t.Kind == sqltok.QuotedIdent || !t.Kind.IsIdentLike() {
		return false
	}
	w := strings.ToUpper(t.Text(v.src))
	if w != "LIMIT" && w != "OFFSET" && w != "FETCH" {
		return false
	}
	prev := v.tokens[v.pos-1]
	switch prev.Kind {
	case sqltok.Comma, sqltok.Dot, sqltok.LParen, sqltok.LBracket, sqltok.Colon, sqltok.At:
		return false
	case sqltok.Operator:
		if prev.Text(v.src) != "*" {
			return false
		}
	default:
		if prev.Kind != sqltok.QuotedIdent && prev.Kind.IsIdentLike() {
			if rowLimitPrevConnectors[strings.ToUpper(prev.Text(v.src))] {
				return false
			}
		}
	}
	if v.pos+1 < len(v.tokens) {
		nt := v.tokens[v.pos+1]
		switch nt.Kind {
		case sqltok.Dot, sqltok.LParen, sqltok.Comma, sqltok.Operator:
			return false
		}
		if nt.Kind != sqltok.QuotedIdent && nt.Kind.IsIdentLike() {
			nw := strings.ToUpper(nt.Text(v.src))
			if nw == "AS" {
				return false
			}
			if inProjection && (nw == "FROM" || nw == "INTO" || nw == "WHERE" ||
				nw == "GROUP" || nw == "HAVING" || nw == "QUALIFY" || nw == "ORDER") {
				return false
			}
		}
	}
	return true
}

// consumeClauseBody consumes one clause body up to the next top-level boundary.
func (v *Validator) consumeClauseBody(requireOne bool, label string) bool {
	return v.consumeClauseBodyOpts(requireOne, label, false, true)
}

func (v *Validator) consumeClauseBodyOpts(requireOne bool, label string, stopAtInto bool, stopAtRowLimit bool) bool {
	start := v.pos
	// In the SELECT projection list, a second leading ALL / DISTINCT modifier
	// (e.g. `SELECT DISTINCT ALL a`) or a leading comma (`SELECT , a`) is invalid.
	if stopAtInto && (v.peekUnquotedWord("ALL") || v.peekUnquotedWord("DISTINCT") || v.Peek().Kind == sqltok.Comma) {
		v.expect(label)
		return false
	}
	for !v.atSelectBoundary() {
		if stopAtInto && v.peekUnquotedWord("INTO") {
			break
		}
		if stopAtRowLimit && v.rowLimitBeginsClause(start, stopAtInto) {
			break
		}
		if stopAtInto && v.Peek().Kind == sqltok.Comma && v.pos > start && v.tokens[v.pos-1].Kind == sqltok.Comma {
			v.expect(label)
			return false
		}
		if v.Peek().Kind == sqltok.LParen {
			if !v.consumeBalancedParens() {
				return false
			}
			continue
		}
		v.advance()
	}
	if requireOne && v.pos == start {
		v.expect(label)
		return false
	}
	if label != "" && v.pos > start && v.tokens[v.pos-1].Kind == sqltok.Comma {
		// Snowflake supports a trailing comma in a SELECT projection list
		// (e.g. `SELECT a, b, FROM t`), provided at least one expression item
		// precedes it and a clause boundary follows (not EOF, so mid-typing
		// `SELECT a, |` still offers another expression instead of FROM).
		if stopAtInto && !v.AtEnd() && v.pos-start >= 2 && v.tokens[v.pos-2].Kind != sqltok.Comma {
			return true
		}
		v.expect(label)
		return false
	}
	return true
}

// parseSubqueryBody parses the inside of a parenthesized query `( <query> )`,
// including parenthesized set operations such as `((SELECT 1) UNION ALL (SELECT 2))`.
func (v *Validator) parseSubqueryBody() bool {
	return v.Choice(
		v.ParseWith,
		v.ParseSelect,
		v.parseValuesBody,
		v.parseParenSetQuery,
	)
}

// parseParenQuery matches a single parenthesized query `( <subqueryBody> )`.
func (v *Validator) parseParenQuery() bool {
	return v.Sequence(
		func() bool { return v.Match(sqltok.LParen) },
		v.parseSubqueryBody,
		func() bool { return v.Match(sqltok.RParen) },
	)
}

// parseParenSetQuery matches `( <query> ) [ setOp { ( <query> ) | <selectCore> } ]* [ tail ]`.
func (v *Validator) parseParenSetQuery() bool {
	return v.Sequence(
		v.parseParenQuery,
		func() bool {
			return v.ZeroOrMore(func() bool {
				return v.Sequence(
					v.parseSetOperator,
					func() bool { return v.Choice(v.parseParenQuery, v.parseSelectCore) },
				)
			})
		},
		v.parseSelectTail,
	)
}

// parseWithTrailingStmt parses the main query or DML statement required after a
// WITH CTE list.
func (v *Validator) parseWithTrailingStmt() bool {
	return v.Choice(
		v.ParseSelect,
		v.parseParenSetQuery,
		v.ParseValues,
		v.ParseInsert,
		v.ParseInsertMultiTable,
		v.ParseUpdate,
		v.ParseDelete,
		v.ParseMerge,
	)
}

// selectTopClause matches the optional `TOP <n>` modifier after SELECT
// [ALL|DISTINCT]. Because TOP is non-reserved in Snowflake (`SELECT top FROM t`,
// `SELECT TOP 1 top FROM t`), it commits to TOP <n> only when followed by a
// number literal, bind/session variable (`:v`, `$v`, `?`), or EOF (so
// `SELECT TOP |` offers NumberLit without FROM/WHERE). Also rejects a
// duplicate `TOP <n>` modifier (`SELECT TOP 5 TOP 5 a`).
func (v *Validator) selectTopClause() bool {
	isTopCountStart := func(idx int) bool {
		if idx >= len(v.tokens) {
			return true // EOF (`SELECT TOP |`)
		}
		nt := v.tokens[idx]
		if nt.Kind == sqltok.NumberLit || nt.Kind == sqltok.Colon {
			return true
		}
		if nt.Kind == sqltok.Other {
			txt := nt.Text(v.src)
			if txt == "?" || txt == "$" {
				return true
			}
		}
		return false
	}
	isTopModifier := func() bool {
		return v.peekUnquotedWord("TOP") && isTopCountStart(v.pos+1)
	}
	topCount := func() bool {
		colonBind := func() bool {
			return v.Sequence(
				func() bool { return v.Match(sqltok.Colon) },
				func() bool {
					return v.Choice(
						func() bool { return v.parseIdentPathN(1) },
						func() bool { return v.Match(sqltok.NumberLit) },
					)
				},
			)
		}
		qmarkBind := func() bool {
			t := v.Peek()
			if t.Kind == sqltok.Other && t.Text(v.src) == "?" {
				v.advance()
				return true
			}
			return false
		}
		return v.Choice(
			func() bool { return v.Match(sqltok.NumberLit) },
			colonBind,
			qmarkBind,
			v.parseDollarVar,
		)
	}
	if !isTopModifier() {
		if v.AtEnd() {
			v.expect("TOP")
		}
		return true
	}
	v.advance() // consume TOP
	if !topCount() {
		return false
	}
	// Reject a second TOP modifier immediately following TOP <n>.
	if isTopModifier() {
		v.expect("expression")
		return false
	}
	return true
}

// selectIntoClause matches `INTO :<var> [ , :<var> ]*`.
func (v *Validator) selectIntoClause() bool {
	intoVar := func() bool {
		return v.Sequence(
			func() bool { return v.Match(sqltok.Colon) },
			func() bool { return v.parseIdentPathN(1) },
		)
	}
	return v.Sequence(
		func() bool { return v.MatchWord("INTO") },
		intoVar,
		func() bool {
			return v.ZeroOrMore(func() bool {
				return v.Sequence(func() bool { return v.Match(sqltok.Comma) }, intoVar)
			})
		},
	)
}

// parseSelectCore parses one query block:
//
//	SELECT [ ALL | DISTINCT ] [ TOP <n> ] <projection>
//	  [ INTO :<var> [, ...] ]
//	  [ FROM <tableExprList> [ START WITH ... CONNECT BY ... | CONNECT BY ... ] ]
//	  [ WHERE <predicate> ]
//	  [ GROUP BY ... ]
//	  [ HAVING <predicate> ]
//	  [ QUALIFY <predicate> ]
//	  [ ORDER BY ... ]
//	  [ LIMIT / OFFSET / FETCH ... ]
//	  [ FOR UPDATE [ NOWAIT | WAIT <n> ] ]
func (v *Validator) parseSelectCore() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("SELECT") },
		func() bool { return v.Optional(v.wordsValue("ALL", "DISTINCT")) },
		v.selectTopClause,
		// Projection list — required; stops at INTO, row-limit clauses, or reserved boundaries.
		func() bool { return v.consumeClauseBodyOpts(true, "expression", true, true) },
		func() bool { return v.Optional(v.selectIntoClause) },
		func() bool { return v.Optional(v.selectFromClause) },
		func() bool { return v.Optional(v.selectWhereClause) },
		func() bool { return v.Optional(v.selectGroupByClause) },
		func() bool { return v.Optional(v.selectHavingClause) },
		func() bool { return v.Optional(v.selectQualifyClause) },
		v.parseSelectTail,
	)
}

// parseSelectTail consumes the ordered trailing clauses of a query block:
// `[ ORDER BY ... ] [ LIMIT / OFFSET / FETCH ... ] [ FOR UPDATE ... ]`.
func (v *Validator) parseSelectTail() bool {
	return v.Sequence(
		func() bool { return v.Optional(v.selectOrderByClause) },
		func() bool { return v.Optional(v.selectLimitFetchClause) },
		func() bool { return v.Optional(v.selectForUpdateClause) },
	)
}

// -- FROM clause: objectReference, joins, time travel, transforms, hierarchical --

func (v *Validator) selectFromClause() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("FROM") },
		v.parseTableExprList,
		func() bool { return v.Optional(v.parseHierarchicalClause) },
	)
}

func (v *Validator) parseTableExprList() bool {
	return v.Sequence(
		v.parseTableExpr,
		func() bool {
			return v.ZeroOrMore(func() bool {
				return v.Sequence(func() bool { return v.Match(sqltok.Comma) }, v.parseTableExpr)
			})
		},
	)
}

func (v *Validator) parseTableExpr() bool {
	return v.Sequence(
		v.parseTablePrimary,
		func() bool { return v.ZeroOrMore(v.parseJoinClause) },
	)
}

func (v *Validator) parseTablePrimary() bool {
	return v.Sequence(
		v.parseTablePrimaryBase,
		v.parseTablePrimaryModifiers,
	)
}

func (v *Validator) parseTablePrimaryBase() bool {
	return v.Choice(
		v.parseLateralPrimary,
		v.parseSemanticViewPrimary,
		v.parseDirectoryPrimary,
		v.parseErrorTablePrimary,
		v.parseDynamicTableRefreshBoundaryPrimary,
		v.parseTableFnPrimary,
		v.parseIdentifierFn,
		v.parseStagePrimary,
		v.parseValuesBody, // unparenthesized `FROM VALUES (1, 'one'), (2, 'two')`
		v.parseParenTablePrimary,
		v.parseNamedObjectPrimary,
	)
}

// parseLateralPrimary matches `LATERAL ( <subquery> )` or
// `LATERAL [ TABLE ( ... ) | <table_function>(...) [ OVER (...) ] ]`.
func (v *Validator) parseLateralPrimary() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("LATERAL") },
		func() bool {
			return v.Choice(
				v.parseTableFnPrimary,
				v.parseParenQuery,
				func() bool {
					return v.Sequence(
						v.parseIdentPath,
						v.consumeBalancedParens,
						func() bool {
							return v.Optional(func() bool {
								return v.Sequence(func() bool { return v.MatchWord("OVER") }, v.consumeBalancedParens)
							})
						},
					)
				},
			)
		},
	)
}

// parseSemanticViewPrimary matches:
//
//	SEMANTIC_VIEW (
//	  [<namespace>.]<semantic_view_name>
//	  [ METRICS <expr> [, ...] | FACTS <expr> [, ...] ]
//	  [ DIMENSIONS <expr> [, ...] ]
//	  [ WHERE <predicate> ]
//	  [ VARIABLES <var> { = | => } <value> [, ...] ]
//	)
func (v *Validator) parseSemanticViewPrimary() bool {
	atSVClauseBoundary := func() bool {
		if v.AtEnd() || v.Peek().Kind == sqltok.RParen {
			return true
		}
		t := v.Peek()
		if t.Kind == sqltok.QuotedIdent || !t.Kind.IsIdentLike() {
			return false
		}
		switch strings.ToUpper(t.Text(v.src)) {
		case "METRICS", "FACTS", "DIMENSIONS", "WHERE", "VARIABLES":
			return true
		}
		return false
	}
	consumeSVBody := func(label string) bool {
		start := v.pos
		for !atSVClauseBoundary() {
			if v.Peek().Kind == sqltok.LParen {
				if !v.consumeBalancedParens() {
					return false
				}
				continue
			}
			v.advance()
		}
		if v.pos == start {
			v.expect(label)
			return false
		}
		if v.tokens[v.pos-1].Kind == sqltok.Comma {
			v.expect(label)
			return false
		}
		return true
	}
	svVarAssign := func() bool {
		return v.Sequence(
			v.parseIdentPath,
			func() bool {
				return v.Choice(
					func() bool { return v.MatchOp("=>") },
					func() bool { return v.MatchOp("=") },
				)
			},
			func() bool {
				start := v.pos
				for !atSVClauseBoundary() && v.Peek().Kind != sqltok.Comma {
					if v.Peek().Kind == sqltok.LParen {
						if !v.consumeBalancedParens() {
							return false
						}
						continue
					}
					v.advance()
				}
				if v.pos == start {
					v.expect("value")
					return false
				}
				return true
			},
		)
	}
	hasProjection := false
	return v.Sequence(
		func() bool { return v.MatchWord("SEMANTIC_VIEW") },
		func() bool { return v.Match(sqltok.LParen) },
		v.parseIdentKind(KindSemanticView),
		func() bool {
			return v.unorderedOnce(
				func() bool {
					if v.Choice(
						func() bool {
							return v.Sequence(
								func() bool { return v.MatchWord("METRICS") },
								func() bool { return consumeSVBody("metric") },
							)
						},
						func() bool {
							return v.Sequence(
								func() bool { return v.MatchWord("FACTS") },
								func() bool { return consumeSVBody("fact") },
							)
						},
					) {
						hasProjection = true
						return true
					}
					return false
				},
				func() bool {
					if v.Sequence(
						func() bool { return v.MatchWord("DIMENSIONS") },
						func() bool { return consumeSVBody("dimension") },
					) {
						hasProjection = true
						return true
					}
					return false
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("WHERE") },
						func() bool { return consumeSVBody("predicate") },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("VARIABLES") },
						svVarAssign,
						func() bool {
							return v.ZeroOrMore(func() bool {
								return v.Sequence(func() bool { return v.Match(sqltok.Comma) }, svVarAssign)
							})
						},
					)
				},
			)
		},
		func() bool {
			if !hasProjection {
				v.expect("METRICS")
				v.expect("FACTS")
				v.expect("DIMENSIONS")
				return false
			}
			return true
		},
		func() bool { return v.Match(sqltok.RParen) },
	)
}

func (v *Validator) parseDirectoryPrimary() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("DIRECTORY") },
		func() bool { return v.Match(sqltok.LParen) },
		v.parseStageRef,
		func() bool { return v.Match(sqltok.RParen) },
	)
}

func (v *Validator) parseErrorTablePrimary() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("ERROR_TABLE") },
		func() bool { return v.Match(sqltok.LParen) },
		v.parseIdentKind(KindTable),
		func() bool { return v.Match(sqltok.RParen) },
	)
}

func (v *Validator) parseDynamicTableRefreshBoundaryPrimary() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("DYNAMIC_TABLE_REFRESH_BOUNDARY") },
		func() bool { return v.Match(sqltok.LParen) },
		func() bool { return v.parseIdentKinds(KindDynamicTable, KindTable) },
		func() bool { return v.Match(sqltok.RParen) },
	)
}

func (v *Validator) parseTableFnPrimary() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("TABLE") },
		func() bool { return v.parseNonEmptyParens("table function or name") },
		func() bool {
			return v.Optional(func() bool {
				return v.Sequence(func() bool { return v.MatchWord("OVER") }, v.consumeBalancedParens)
			})
		},
	)
}

// parseStagePrimary matches `@[<namespace>.]<stage>[/<path>]` or a single-quoted
// `'@<stage>[/<path>]'` stage reference, with optional `( FILE_FORMAT => ..., PATTERN => ... )`.
func (v *Validator) parseStagePrimary() bool {
	quotedStageRef := func() bool {
		t := v.Peek()
		if t.Kind != sqltok.StringLit {
			return false
		}
		txt := t.Text(v.src)
		if len(txt) < 3 || txt[0] != '\'' || txt[1] != '@' {
			return false
		}
		v.advance()
		return true
	}
	stageParam := func() bool {
		return v.Sequence(
			v.wordsValue("FILE_FORMAT", "PATTERN"),
			func() bool { return v.MatchOp("=>") },
			v.parseParenArgExpr,
		)
	}
	stageParams := func() bool {
		return v.Sequence(
			func() bool { return v.Match(sqltok.LParen) },
			stageParam,
			func() bool {
				return v.ZeroOrMore(func() bool {
					return v.Sequence(func() bool { return v.Match(sqltok.Comma) }, stageParam)
				})
			},
			func() bool { return v.Match(sqltok.RParen) },
		)
	}
	return v.Sequence(
		func() bool { return v.Choice(v.parseStageRef, quotedStageRef) },
		func() bool { return v.Optional(stageParams) },
	)
}

// parseValuesBody matches `VALUES ( <expr>, ... ) [ , ( <expr>, ... ) ]*`.
func (v *Validator) parseValuesBody() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("VALUES") },
		func() bool { return v.parseNonEmptyParens("value") },
		func() bool {
			return v.ZeroOrMore(func() bool {
				return v.Sequence(
					func() bool { return v.Match(sqltok.Comma) },
					func() bool { return v.parseNonEmptyParens("value") },
				)
			})
		},
	)
}

// parseParenTablePrimary matches `( VALUES ... )`, `( <subquery> )`, or a
// parenthesized join expression `( <tableExpr> )`.
func (v *Validator) parseParenTablePrimary() bool {
	return v.Sequence(
		func() bool { return v.Match(sqltok.LParen) },
		func() bool {
			return v.Choice(
				v.parseValuesBody,
				v.parseSubqueryBody,
				v.parseTableExpr,
			)
		},
		func() bool { return v.Match(sqltok.RParen) },
	)
}

// parseNamedObjectPrimary matches `[<namespace>.]<object_name> [ ( <args> ) [ OVER (...) ] ]`,
// emitting KindTable, KindView, KindStream on miss to drive FROM-slot completion.
func (v *Validator) parseNamedObjectPrimary() bool {
	// Never swallow a malformed special FROM construct (`SEMANTIC_VIEW()`,
	// `DIRECTORY()`, `ERROR_TABLE()`, `DYNAMIC_TABLE_REFRESH_BOUNDARY()`,
	// `TABLE()`, `IDENTIFIER()`) as a generic table function call.
	if v.pos+1 < len(v.tokens) && v.tokens[v.pos+1].Kind == sqltok.LParen {
		if v.peekUnquotedWord("SEMANTIC_VIEW") ||
			v.peekUnquotedWord("DIRECTORY") ||
			v.peekUnquotedWord("ERROR_TABLE") ||
			v.peekUnquotedWord("DYNAMIC_TABLE_REFRESH_BOUNDARY") ||
			v.peekUnquotedWord("TABLE") ||
			v.peekUnquotedWord("IDENTIFIER") ||
			v.peekUnquotedWord("VALUES") {
			return false
		}
	}
	return v.Sequence(
		func() bool {
			return v.parseIdentKindsExcluding(
				[]string{KindTable, KindView, KindStream},
				fromTableNameExcluded...,
			)
		},
		func() bool {
			return v.Optional(func() bool {
				return v.Sequence(
					v.consumeBalancedParens,
					func() bool {
						return v.Optional(func() bool {
							return v.Sequence(func() bool { return v.MatchWord("OVER") }, v.consumeBalancedParens)
						})
					},
				)
			})
		},
	)
}

// parseTablePrimaryModifiers parses the optional clauses that may follow an
// objectReference: Time Travel / CHANGES (in either order: CHANGES ... AT|BEFORE
// [END] per the CHANGES docs, or AT|BEFORE [CHANGES ... [END]] per the FROM docs),
// MATCH_RECOGNIZE, PIVOT / UNPIVOT, RESAMPLE, SAMPLE / TABLESAMPLE, and table
// alias `[ AS ] <alias> [ (<cols>) ]`.
func (v *Validator) parseTablePrimaryModifiers() bool {
	v.Optional(func() bool {
		return v.Choice(
			v.parseChangesClause,
			func() bool {
				return v.Sequence(
					v.parseAtBeforeClause,
					func() bool {
						return v.Optional(func() bool {
							return v.Sequence(
								v.parseChangesHeader,
								func() bool { return v.Optional(v.parseChangesEndClause) },
							)
						})
					},
				)
			},
		)
	})
	hasAlias := v.parseTableAlias(true)
	if v.parseMatchRecognizeClause() {
		hasAlias = false
	}
	v.ZeroOrMore(func() bool {
		if v.Choice(v.parsePivotClause, v.parseUnpivotClause) {
			hasAlias = false
			return true
		}
		return false
	})
	if v.parseResampleClause() {
		hasAlias = false
	}
	if !hasAlias && v.parseTableAlias(true) {
		hasAlias = true
	}
	v.Optional(v.parseSampleClause)
	if !hasAlias {
		v.Optional(func() bool { return v.parseTableAlias(true) })
	}
	return true
}

// parseTableAlias matches `[ AS ] <alias> [ ( <col_alias> [, ...] ) ]`.
func (v *Validator) parseTableAlias(allowColList bool) bool {
	colList := func() bool {
		if !allowColList {
			return true
		}
		return v.Optional(func() bool { return v.parseNonEmptyParens("column alias") })
	}
	asForm := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("AS") },
			func() bool {
				t := v.Peek()
				if t.Kind != sqltok.QuotedIdent && t.Kind.IsIdentLike() {
					if fromAsAliasExcluded[strings.ToUpper(t.Text(v.src))] {
						v.expect("identifier")
						return false
					}
				}
				return v.parseIdentPathN(1)
			},
			colList,
		)
	}
	bareForm := func() bool {
		t := v.Peek()
		if !t.Kind.IsIdentLike() {
			return false
		}
		if t.Kind != sqltok.QuotedIdent {
			u := strings.ToUpper(t.Text(v.src))
			if fromBareAliasExcluded[u] {
				return false
			}
			// FIRST(...) / LAST(...) after a DIRECTED JOIN is a read-order clause, not a bare alias.
			// MATCH_RECOGNIZE(...) and RESAMPLE(...) are constructs only when followed by `(`;
			// without `(`, they remain valid non-reserved bare aliases (`FROM t resample`).
			if (u == "FIRST" || u == "LAST" || u == "MATCH_RECOGNIZE" || u == "RESAMPLE") &&
				v.pos+1 < len(v.tokens) && v.tokens[v.pos+1].Kind == sqltok.LParen {
				return false
			}
		}
		return v.Sequence(
			func() bool { return v.parseIdentPathN(1) },
			colList,
		)
	}
	return v.Choice(asForm, bareForm)
}

// parseParenArgExpr consumes a non-empty balanced expression inside `( … )`
// stopping at a depth-0 `)` or `,`.
func (v *Validator) parseParenArgExpr() bool {
	start := v.pos
	for !v.AtEnd() {
		t := v.Peek()
		if t.Kind == sqltok.RParen || t.Kind == sqltok.Comma {
			break
		}
		if t.Kind == sqltok.LParen {
			if !v.consumeBalancedParens() {
				return false
			}
			continue
		}
		v.advance()
	}
	if v.pos == start {
		v.expect("expression")
		return false
	}
	return true
}

// parseAtBeforeClause matches plain Time Travel:
//
//	AT ( { TIMESTAMP | OFFSET | STATEMENT | STREAM | VERSION_TAG | VERSION_REF | VERSION } => <expr> )
//	| BEFORE ( { TIMESTAMP | OFFSET | STATEMENT } => <expr> )
func (v *Validator) parseAtBeforeClause() bool {
	atForm := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("AT") },
			func() bool { return v.Match(sqltok.LParen) },
			v.wordsValue("TIMESTAMP", "OFFSET", "STATEMENT", "STREAM", "VERSION_TAG", "VERSION_REF", "VERSION"),
			func() bool { return v.MatchOp("=>") },
			v.parseParenArgExpr,
			func() bool { return v.Match(sqltok.RParen) },
		)
	}
	beforeForm := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("BEFORE") },
			func() bool { return v.Match(sqltok.LParen) },
			v.wordsValue("TIMESTAMP", "OFFSET", "STATEMENT"),
			func() bool { return v.MatchOp("=>") },
			v.parseParenArgExpr,
			func() bool { return v.Match(sqltok.RParen) },
		)
	}
	return v.Choice(atForm, beforeForm)
}

// parseChangesAtBeforeClause matches the AT / BEFORE clause inside CHANGES,
// where BEFORE accepts only `STATEMENT => <id>` per the CHANGES docs.
func (v *Validator) parseChangesAtBeforeClause() bool {
	atForm := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("AT") },
			func() bool { return v.Match(sqltok.LParen) },
			v.wordsValue("TIMESTAMP", "OFFSET", "STATEMENT", "STREAM"),
			func() bool { return v.MatchOp("=>") },
			v.parseParenArgExpr,
			func() bool { return v.Match(sqltok.RParen) },
		)
	}
	beforeForm := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("BEFORE") },
			func() bool { return v.Match(sqltok.LParen) },
			func() bool { return v.MatchWord("STATEMENT") },
			func() bool { return v.MatchOp("=>") },
			v.parseParenArgExpr,
			func() bool { return v.Match(sqltok.RParen) },
		)
	}
	return v.Choice(atForm, beforeForm)
}

// parseChangesHeader matches `CHANGES ( INFORMATION => { DEFAULT | APPEND_ONLY } )`.
func (v *Validator) parseChangesHeader() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("CHANGES") },
		func() bool { return v.Match(sqltok.LParen) },
		func() bool { return v.MatchWord("INFORMATION") },
		func() bool { return v.MatchOp("=>") },
		v.wordsValue("DEFAULT", "APPEND_ONLY"),
		func() bool { return v.Match(sqltok.RParen) },
	)
}

// parseChangesEndClause matches `END ( { TIMESTAMP | OFFSET | STATEMENT } => <expr> )`.
func (v *Validator) parseChangesEndClause() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("END") },
		func() bool { return v.Match(sqltok.LParen) },
		v.wordsValue("TIMESTAMP", "OFFSET", "STATEMENT"),
		func() bool { return v.MatchOp("=>") },
		v.parseParenArgExpr,
		func() bool { return v.Match(sqltok.RParen) },
	)
}

// parseChangesClause matches:
//
//	CHANGES ( INFORMATION => { DEFAULT | APPEND_ONLY } )
//	{ AT ( ... ) | BEFORE ( STATEMENT => ... ) }
//	[ END ( { TIMESTAMP | OFFSET | STATEMENT } => <expr> ) ]
func (v *Validator) parseChangesClause() bool {
	return v.Sequence(
		v.parseChangesHeader,
		v.parseChangesAtBeforeClause,
		func() bool { return v.Optional(v.parseChangesEndClause) },
	)
}

// parseSampleClause matches:
//
//	{ SAMPLE | TABLESAMPLE }
//	  { [ BERNOULLI | ROW ] ( { <probability> | <num> ROWS } )
//	  | { SYSTEM | BLOCK } ( <probability> ) }
//	  [ { REPEATABLE | SEED } ( <seed> ) ]
//
// Probability, row count, and seed accept numeric literals or session/bind
// variables (:var, :1, $var, ?). Fixed-size `<num> ROWS` is rejected for
// SYSTEM / BLOCK sampling.
func (v *Validator) parseSampleClause() bool {
	numOrBind := func() bool {
		colonBind := func() bool {
			return v.Sequence(
				func() bool { return v.Match(sqltok.Colon) },
				func() bool {
					return v.Choice(
						func() bool { return v.parseIdentPathN(1) },
						func() bool { return v.Match(sqltok.NumberLit) },
					)
				},
			)
		}
		qmarkBind := func() bool {
			t := v.Peek()
			if t.Kind == sqltok.Other && t.Text(v.src) == "?" {
				v.advance()
				return true
			}
			return false
		}
		return v.Choice(
			func() bool { return v.Match(sqltok.NumberLit) },
			colonBind,
			qmarkBind,
			v.parseDollarVar,
		)
	}
	isBlock := false
	hasRows := false
	return v.Sequence(
		v.wordsValue("SAMPLE", "TABLESAMPLE"),
		func() bool {
			return v.Optional(func() bool {
				return v.Choice(
					func() bool { return v.MatchWord("BERNOULLI") },
					func() bool { return v.MatchWord("ROW") },
					func() bool {
						if v.MatchWord("SYSTEM") {
							isBlock = true
							return true
						}
						return false
					},
					func() bool {
						if v.MatchWord("BLOCK") {
							isBlock = true
							return true
						}
						return false
					},
				)
			})
		},
		func() bool { return v.Match(sqltok.LParen) },
		numOrBind,
		func() bool {
			if isBlock {
				return true
			}
			return v.Optional(func() bool {
				if v.MatchWord("ROWS") {
					hasRows = true
					return true
				}
				return false
			})
		},
		func() bool { return v.Match(sqltok.RParen) },
		func() bool {
			if hasRows {
				return true
			}
			return v.Optional(func() bool {
				return v.Sequence(
					v.wordsValue("REPEATABLE", "SEED"),
					func() bool { return v.Match(sqltok.LParen) },
					numOrBind,
					func() bool { return v.Match(sqltok.RParen) },
				)
			})
		},
	)
}

// parsePivotClause matches:
//
//	PIVOT ( <agg>(<col>) [[AS] <alias>] FOR <col> IN ( <vals> | ANY [ORDER BY ...] | <subquery> ) [ DEFAULT ON NULL (<val>) ] )
func (v *Validator) parsePivotClause() bool {
	consumeUpToWord := func(stopWord, label string) bool {
		start := v.pos
		for !v.AtEnd() && v.Peek().Kind != sqltok.RParen {
			if v.peekUnquotedWord(stopWord) {
				break
			}
			if v.Peek().Kind == sqltok.LParen {
				if !v.consumeBalancedParens() {
					return false
				}
				continue
			}
			v.advance()
		}
		if v.pos == start {
			v.expect(label)
			return false
		}
		return true
	}
	inListBody := func() bool {
		return v.Choice(
			func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("ANY") },
					func() bool {
						return v.Optional(func() bool {
							return v.Sequence(
								func() bool { return v.phrase("ORDER", "BY") },
								func() bool { return v.parseOrderByItems(true) },
							)
						})
					},
				)
			},
			v.parseSubqueryBody,
			func() bool {
				start := v.pos
				for !v.AtEnd() && v.Peek().Kind != sqltok.RParen {
					if v.Peek().Kind == sqltok.LParen {
						if !v.consumeBalancedParens() {
							return false
						}
						continue
					}
					v.advance()
				}
				if v.pos == start {
					v.expect("value")
					return false
				}
				if v.tokens[v.pos-1].Kind == sqltok.Comma {
					v.expect("value")
					return false
				}
				return true
			},
		)
	}
	defaultOnNull := func() bool {
		return v.Sequence(
			func() bool { return v.phrase("DEFAULT", "ON", "NULL") },
			func() bool { return v.parseNonEmptyParens("value") },
		)
	}
	return v.Sequence(
		func() bool { return v.MatchWord("PIVOT") },
		func() bool { return v.Match(sqltok.LParen) },
		func() bool { return consumeUpToWord("FOR", "aggregate expression") },
		func() bool { return v.MatchWord("FOR") },
		func() bool { return consumeUpToWord("IN", "column") },
		func() bool { return v.MatchWord("IN") },
		func() bool { return v.Match(sqltok.LParen) },
		inListBody,
		func() bool { return v.Match(sqltok.RParen) },
		func() bool { return v.Optional(defaultOnNull) },
		func() bool { return v.Match(sqltok.RParen) },
	)
}

// parseUnpivotClause matches:
//
//	UNPIVOT [ { INCLUDE | EXCLUDE } NULLS ] ( <value_col> FOR <name_col> IN ( <col_list> ) )
func (v *Validator) parseUnpivotClause() bool {
	consumeUpToWord := func(stopWord, label string) bool {
		start := v.pos
		for !v.AtEnd() && v.Peek().Kind != sqltok.RParen {
			if v.peekUnquotedWord(stopWord) {
				break
			}
			if v.Peek().Kind == sqltok.LParen {
				if !v.consumeBalancedParens() {
					return false
				}
				continue
			}
			v.advance()
		}
		if v.pos == start {
			v.expect(label)
			return false
		}
		return true
	}
	return v.Sequence(
		func() bool { return v.MatchWord("UNPIVOT") },
		func() bool {
			return v.Optional(func() bool {
				return v.Sequence(
					v.wordsValue("INCLUDE", "EXCLUDE"),
					func() bool { return v.MatchWord("NULLS") },
				)
			})
		},
		func() bool { return v.Match(sqltok.LParen) },
		func() bool { return consumeUpToWord("FOR", "value column") },
		func() bool { return v.MatchWord("FOR") },
		func() bool { return consumeUpToWord("IN", "name column") },
		func() bool { return v.MatchWord("IN") },
		func() bool { return v.parseNonEmptyParens("column") },
		func() bool { return v.Match(sqltok.RParen) },
	)
}

// parseMatchRecognizeClause matches:
//
//	MATCH_RECOGNIZE (
//	  [ PARTITION BY <expr> [, ...] ]
//	  [ ORDER BY <orderItem> [, ...] ]
//	  [ MEASURES <expr> [[AS] <alias>] [, ...] ]
//	  [ ONE ROW PER MATCH | ALL ROWS PER MATCH [ SHOW EMPTY MATCHES | OMIT EMPTY MATCHES | WITH UNMATCHED ROWS ] ]
//	  [ AFTER MATCH SKIP { PAST LAST ROW | TO NEXT ROW | TO [ FIRST | LAST ] <symbol> } ]
//	  PATTERN ( <pattern> )
//	  DEFINE <symbol> AS <expr> [, ...]
//	)
func (v *Validator) parseMatchRecognizeClause() bool {
	atMRBoundary := func() bool {
		if v.AtEnd() || v.Peek().Kind == sqltok.RParen {
			return true
		}
		if v.peekUnquotedWord("ORDER") && (v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "BY")) {
			return true
		}
		if v.peekUnquotedWord("MEASURES") || v.peekUnquotedWord("PATTERN") || v.peekUnquotedWord("DEFINE") {
			return true
		}
		if v.peekUnquotedWord("ONE") && (v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "ROW")) {
			return true
		}
		if v.peekUnquotedWord("ALL") && (v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "ROWS")) {
			return true
		}
		if v.peekUnquotedWord("AFTER") && (v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "MATCH")) {
			return true
		}
		return false
	}
	consumeMRBody := func(label string) bool {
		start := v.pos
		for !atMRBoundary() {
			if v.Peek().Kind == sqltok.LParen {
				if !v.consumeBalancedParens() {
					return false
				}
				continue
			}
			v.advance()
		}
		if v.pos == start {
			v.expect(label)
			return false
		}
		if v.tokens[v.pos-1].Kind == sqltok.Comma {
			v.expect(label)
			return false
		}
		return true
	}
	rowsPerMatch := func() bool {
		return v.Choice(
			func() bool { return v.phrase("ONE", "ROW", "PER", "MATCH") },
			func() bool {
				return v.Sequence(
					func() bool { return v.phrase("ALL", "ROWS", "PER", "MATCH") },
					func() bool {
						return v.Optional(func() bool {
							return v.Choice(
								func() bool { return v.phrase("SHOW", "EMPTY", "MATCHES") },
								func() bool { return v.phrase("OMIT", "EMPTY", "MATCHES") },
								func() bool { return v.phrase("WITH", "UNMATCHED", "ROWS") },
							)
						})
					},
				)
			},
		)
	}
	afterMatchSkip := func() bool {
		return v.Sequence(
			func() bool { return v.phrase("AFTER", "MATCH", "SKIP") },
			func() bool {
				return v.Choice(
					func() bool { return v.phrase("PAST", "LAST", "ROW") },
					func() bool { return v.phrase("TO", "NEXT", "ROW") },
					func() bool {
						return v.Sequence(
							func() bool { return v.MatchWord("TO") },
							func() bool { return v.Optional(v.wordsValue("FIRST", "LAST")) },
							func() bool { return v.parseIdentPathN(1) },
						)
					},
				)
			},
		)
	}
	defineBody := func() bool {
		return v.Sequence(
			func() bool { return v.parseIdentPathN(1) },
			func() bool { return v.MatchWord("AS") },
			func() bool {
				start := v.pos
				for !v.AtEnd() && v.Peek().Kind != sqltok.RParen {
					if v.Peek().Kind == sqltok.LParen {
						if !v.consumeBalancedParens() {
							return false
						}
						continue
					}
					v.advance()
				}
				if v.pos == start {
					v.expect("predicate")
					return false
				}
				if v.tokens[v.pos-1].Kind == sqltok.Comma {
					v.expect("symbol")
					return false
				}
				return true
			},
		)
	}
	return v.Sequence(
		func() bool { return v.MatchWord("MATCH_RECOGNIZE") },
		func() bool { return v.Match(sqltok.LParen) },
		func() bool {
			return v.Optional(func() bool {
				return v.Sequence(
					func() bool { return v.phrase("PARTITION", "BY") },
					func() bool { return consumeMRBody("expression") },
				)
			})
		},
		func() bool {
			return v.Optional(func() bool {
				return v.Sequence(
					func() bool { return v.phrase("ORDER", "BY") },
					func() bool { return consumeMRBody("sort key") },
				)
			})
		},
		func() bool {
			return v.Optional(func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("MEASURES") },
					func() bool { return consumeMRBody("measure") },
				)
			})
		},
		func() bool { return v.Optional(rowsPerMatch) },
		func() bool { return v.Optional(afterMatchSkip) },
		func() bool { return v.MatchWord("PATTERN") },
		func() bool { return v.parseNonEmptyParens("pattern") },
		func() bool { return v.MatchWord("DEFINE") },
		defineBody,
		func() bool { return v.Match(sqltok.RParen) },
	)
}

// parseResampleClause matches:
//
//	RESAMPLE (
//	  USING <time_series_column>
//	  INCREMENT BY <time_series_constant>
//	  [ PARTITION BY <partition_column> [, ...] ]
//	  [ METADATA_COLUMNS { IS_GENERATED() | BUCKET_START() } [[AS] <alias>] [, ...] ]
//	)
func (v *Validator) parseResampleClause() bool {
	atResampleBoundary := func() bool {
		if v.AtEnd() || v.Peek().Kind == sqltok.RParen {
			return true
		}
		if v.peekUnquotedWord("USING") || v.peekUnquotedWord("METADATA_COLUMNS") {
			return true
		}
		if v.peekUnquotedWord("INCREMENT") && (v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "BY")) {
			return true
		}
		if v.peekUnquotedWord("PARTITION") && (v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "BY")) {
			return true
		}
		return false
	}
	consumeResampleBody := func(label string) bool {
		start := v.pos
		for !atResampleBoundary() {
			if v.Peek().Kind == sqltok.LParen {
				if !v.consumeBalancedParens() {
					return false
				}
				continue
			}
			v.advance()
		}
		if v.pos == start {
			v.expect(label)
			return false
		}
		if v.tokens[v.pos-1].Kind == sqltok.Comma {
			v.expect(label)
			return false
		}
		return true
	}
	hasUsing := false
	hasIncrement := false
	return v.Sequence(
		func() bool { return v.MatchWord("RESAMPLE") },
		func() bool { return v.Match(sqltok.LParen) },
		func() bool {
			return v.unorderedOnce(
				func() bool {
					if v.Sequence(
						func() bool { return v.MatchWord("USING") },
						func() bool { return consumeResampleBody("time series column") },
					) {
						hasUsing = true
						return true
					}
					return false
				},
				func() bool {
					if v.Sequence(
						func() bool { return v.phrase("INCREMENT", "BY") },
						func() bool { return consumeResampleBody("time series constant") },
					) {
						hasIncrement = true
						return true
					}
					return false
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("PARTITION", "BY") },
						func() bool { return consumeResampleBody("partition column") },
					)
				},
				func() bool {
					metaAlias := func() bool {
						return v.Choice(
							func() bool {
								return v.Sequence(
									func() bool { return v.MatchWord("AS") },
									func() bool { return v.parseIdentPathN(1) },
								)
							},
							func() bool {
								if atResampleBoundary() || v.Peek().Kind == sqltok.Comma {
									return false
								}
								return v.parseIdentPathN(1)
							},
						)
					}
					metaItem := func() bool {
						return v.Sequence(
							v.wordsValue("IS_GENERATED", "BUCKET_START"),
							func() bool { return v.Match(sqltok.LParen) },
							func() bool { return v.Match(sqltok.RParen) },
							func() bool { return v.Optional(metaAlias) },
						)
					}
					return v.Sequence(
						func() bool { return v.MatchWord("METADATA_COLUMNS") },
						metaItem,
						func() bool {
							return v.ZeroOrMore(func() bool {
								return v.Sequence(func() bool { return v.Match(sqltok.Comma) }, metaItem)
							})
						},
					)
				},
			)
		},
		func() bool {
			if !hasUsing {
				v.expect("USING")
				return false
			}
			if !hasIncrement {
				v.expect("INCREMENT")
				return false
			}
			return true
		},
		func() bool { return v.Match(sqltok.RParen) },
	)
}

// -- JOIN & ASOF JOIN --

func (v *Validator) parseJoinClause() bool {
	return v.Choice(
		v.parseAsofJoinClause,
		v.parseRegularJoinClause,
	)
}

// parseAsofJoinClause matches:
//
//	ASOF JOIN <tablePrimary>
//	  MATCH_CONDITION ( <left_expr> { < | <= | > | >= } <right_expr> )
//	  [ ON <condition> | USING ( <column_list> ) ]
func (v *Validator) parseAsofJoinClause() bool {
	matchCondition := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("MATCH_CONDITION") },
			func() bool { return v.Match(sqltok.LParen) },
			func() bool {
				start := v.pos
				for !v.AtEnd() && v.Peek().Kind != sqltok.RParen {
					t := v.Peek()
					if t.Kind == sqltok.LParen {
						if !v.consumeBalancedParens() {
							return false
						}
						continue
					}
					if t.Kind == sqltok.Operator {
						op := t.Text(v.src)
						if op == "<" || op == "<=" || op == ">" || op == ">=" || op == "=" || op == "!=" || op == "<>" {
							break
						}
					}
					v.advance()
				}
				if v.pos == start {
					v.expect("expression")
					return false
				}
				return true
			},
			func() bool {
				return v.Choice(
					func() bool { return v.MatchOp("<=") },
					func() bool { return v.MatchOp(">=") },
					func() bool { return v.MatchOp("<") },
					func() bool { return v.MatchOp(">") },
				)
			},
			func() bool {
				start := v.pos
				for !v.AtEnd() && v.Peek().Kind != sqltok.RParen {
					if v.Peek().Kind == sqltok.LParen {
						if !v.consumeBalancedParens() {
							return false
						}
						continue
					}
					v.advance()
				}
				if v.pos == start {
					v.expect("expression")
					return false
				}
				return true
			},
			func() bool { return v.Match(sqltok.RParen) },
		)
	}
	return v.Sequence(
		func() bool { return v.MatchWord("ASOF") },
		func() bool { return v.MatchWord("JOIN") },
		v.parseTablePrimary,
		matchCondition,
		func() bool {
			return v.Optional(func() bool {
				return v.Choice(
					func() bool {
						return v.Sequence(
							func() bool { return v.MatchWord("ON") },
							v.parseAsofOnCondition,
						)
					},
					func() bool {
						return v.Sequence(
							func() bool { return v.MatchWord("USING") },
							func() bool { return v.parseNonEmptyParens("column") },
						)
					},
				)
			})
		},
	)
}

// parseAsofOnCondition matches ASOF JOIN's restricted ON clause: one or more
// equality conditions joined exclusively with AND (`a.k = b.k [ AND ... ]`).
// OR and non-equality comparisons are rejected per Snowflake ASOF JOIN docs.
func (v *Validator) parseAsofOnCondition() bool {
	atAsofStop := func(start int) bool {
		if v.atSelectBoundary() || v.Peek().Kind == sqltok.Comma {
			return true
		}
		if v.rowLimitBeginsClause(start, false) {
			return true
		}
		if v.pos > start && v.tokens[v.pos-1].Kind != sqltok.Dot && v.Peek().Kind != sqltok.QuotedIdent && v.Peek().Kind.IsIdentLike() {
			u := strings.ToUpper(v.Peek().Text(v.src))
			nextIsLParen := v.pos+1 < len(v.tokens) && v.tokens[v.pos+1].Kind == sqltok.LParen
			switch u {
			case "AND", "OR", "USING":
				return true
			case "JOIN", "INNER", "LEFT", "RIGHT", "FULL", "OUTER", "CROSS", "NATURAL", "DIRECTED", "ASOF":
				if !nextIsLParen {
					return true
				}
			case "START":
				if v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "WITH") {
					return true
				}
			case "CONNECT":
				if v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "BY") {
					return true
				}
			}
		}
		return false
	}
	eqCond := func() bool {
		return v.Sequence(
			func() bool {
				start := v.pos
				for !atAsofStop(start) {
					t := v.Peek()
					if t.Kind == sqltok.Operator {
						op := t.Text(v.src)
						if op == "=" || op == "<" || op == "<=" || op == ">" || op == ">=" || op == "!=" || op == "<>" {
							break
						}
					}
					if t.Kind == sqltok.LParen {
						if !v.consumeBalancedParens() {
							return false
						}
						continue
					}
					v.advance()
				}
				if v.pos == start {
					v.expect("expression")
					return false
				}
				return true
			},
			func() bool { return v.MatchOp("=") },
			func() bool {
				start := v.pos
				for !atAsofStop(start) {
					if v.Peek().Kind == sqltok.LParen {
						if !v.consumeBalancedParens() {
							return false
						}
						continue
					}
					v.advance()
				}
				if v.pos == start {
					v.expect("expression")
					return false
				}
				return true
			},
		)
	}
	eqOrParen := func() bool {
		return v.Choice(
			func() bool {
				return v.Sequence(
					func() bool { return v.Match(sqltok.LParen) },
					v.parseAsofOnCondition,
					func() bool { return v.Match(sqltok.RParen) },
				)
			},
			eqCond,
		)
	}
	return v.Sequence(
		eqOrParen,
		func() bool {
			return v.ZeroOrMore(func() bool {
				return v.Sequence(func() bool { return v.MatchWord("AND") }, eqOrParen)
			})
		},
	)
}

// parseRegularJoinClause matches:
//
//	CROSS [ DIRECTED ] JOIN <tablePrimary>
//	| NATURAL [ { INNER | { LEFT | RIGHT | FULL } [ OUTER ] } [ DIRECTED ] ] JOIN <tablePrimary>
//	| [ { INNER | { LEFT | RIGHT | FULL } [ OUTER ] } [ DIRECTED ] ] JOIN <tablePrimary>
//	    [ ON <condition> | USING ( <col_list> ) ] [ { FIRST | LAST } ( <alias> ) ]
//
// Per Snowflake JOIN docs, DIRECTED requires an explicit join type (INNER,
// LEFT/RIGHT/FULL [OUTER], or CROSS); bare `a DIRECTED JOIN b` is rejected.
func (v *Validator) parseRegularJoinClause() bool {
	crossJoin := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("CROSS") },
			func() bool { return v.Optional(func() bool { return v.MatchWord("DIRECTED") }) },
			func() bool { return v.MatchWord("JOIN") },
			v.parseTablePrimary,
		)
	}
	naturalJoin := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("NATURAL") },
			func() bool {
				return v.Optional(func() bool {
					return v.Sequence(
						func() bool {
							return v.Choice(
								func() bool { return v.MatchWord("INNER") },
								func() bool {
									return v.Sequence(
										v.wordsValue("LEFT", "RIGHT", "FULL"),
										func() bool { return v.Optional(func() bool { return v.MatchWord("OUTER") }) },
									)
								},
							)
						},
						func() bool { return v.Optional(func() bool { return v.MatchWord("DIRECTED") }) },
					)
				})
			},
			func() bool { return v.MatchWord("JOIN") },
			v.parseTablePrimary,
		)
	}
	standardJoin := func() bool {
		directed := false
		hasCond := false
		return v.Sequence(
			func() bool {
				return v.Optional(func() bool {
					return v.Sequence(
						func() bool {
							return v.Choice(
								func() bool { return v.MatchWord("INNER") },
								func() bool {
									return v.Sequence(
										v.wordsValue("LEFT", "RIGHT", "FULL"),
										func() bool { return v.Optional(func() bool { return v.MatchWord("OUTER") }) },
									)
								},
							)
						},
						func() bool {
							return v.Optional(func() bool {
								if v.MatchWord("DIRECTED") {
									directed = true
									return true
								}
								return false
							})
						},
					)
				})
			},
			func() bool { return v.MatchWord("JOIN") },
			v.parseTablePrimary,
			func() bool {
				return v.Optional(func() bool {
					if v.Choice(
						func() bool {
							return v.Sequence(
								func() bool { return v.MatchWord("ON") },
								func() bool { return v.parseJoinOnCondition() },
							)
						},
						func() bool {
							return v.Sequence(
								func() bool { return v.MatchWord("USING") },
								func() bool { return v.parseNonEmptyParens("column") },
							)
						},
					) {
						hasCond = true
						return true
					}
					return false
				})
			},
			func() bool {
				if !directed || !hasCond {
					return true
				}
				return v.Optional(func() bool {
					return v.Sequence(
						v.wordsValue("FIRST", "LAST"),
						func() bool { return v.Match(sqltok.LParen) },
						func() bool { return v.parseIdentPathN(1) },
						func() bool { return v.Match(sqltok.RParen) },
					)
				})
			},
		)
	}
	return v.Choice(crossJoin, naturalJoin, standardJoin)
}

// parseJoinOnCondition consumes a non-empty JOIN ON condition up to the next
// join keyword, USING, comma, START WITH / CONNECT BY, read-order FIRST/LAST
// following a value, or SELECT clause boundary. Function calls like
// LEFT(a.s, 2) / RIGHT(b.s, 2) and qualified columns like a.left are NOT
// treated as join boundaries.
func (v *Validator) parseJoinOnCondition() bool {
	start := v.pos
	for !v.atSelectBoundary() {
		if v.Peek().Kind == sqltok.Comma {
			break
		}
		if v.rowLimitBeginsClause(start, false) {
			break
		}
		if v.pos > start && v.tokens[v.pos-1].Kind != sqltok.Dot && v.Peek().Kind != sqltok.QuotedIdent && v.Peek().Kind.IsIdentLike() {
			u := strings.ToUpper(v.Peek().Text(v.src))
			nextIsLParen := v.pos+1 < len(v.tokens) && v.tokens[v.pos+1].Kind == sqltok.LParen
			switch u {
			case "USING":
				return true
			case "JOIN", "INNER", "LEFT", "RIGHT", "FULL", "OUTER", "CROSS", "NATURAL", "DIRECTED", "ASOF":
				if !nextIsLParen {
					return true
				}
			case "START":
				if v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "WITH") {
					return true
				}
			case "CONNECT":
				if v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "BY") {
					return true
				}
			case "FIRST", "LAST":
				// Stop at a trailing `FIRST(alias)` / `LAST(alias)` read-order clause
				// after a completed value token (not after `=` / `AND` / etc.).
				if nextIsLParen {
					prev := v.tokens[v.pos-1]
					prevIsValue := prev.Kind == sqltok.Identifier || prev.Kind == sqltok.QuotedIdent ||
						prev.Kind == sqltok.NumberLit || prev.Kind == sqltok.StringLit ||
						prev.Kind == sqltok.RParen || prev.Kind == sqltok.RBracket
					if prevIsValue {
						return true
					}
				}
			}
		}
		if v.Peek().Kind == sqltok.LParen {
			if !v.consumeBalancedParens() {
				return false
			}
			continue
		}
		v.advance()
	}
	if v.pos == start {
		v.expect("condition")
		return false
	}
	return true
}

// -- START WITH / CONNECT BY --

func (v *Validator) parseHierarchicalClause() bool {
	consumeUntil := func(stopWord, stopNext, label string) bool {
		start := v.pos
		for !v.atSelectBoundary() {
			if v.rowLimitBeginsClause(start, false) {
				break
			}
			if stopWord != "" && v.peekUnquotedWord(stopWord) &&
				(v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, stopNext)) {
				break
			}
			if v.Peek().Kind == sqltok.LParen {
				if !v.consumeBalancedParens() {
					return false
				}
				continue
			}
			v.advance()
		}
		if v.pos == start {
			v.expect(label)
			return false
		}
		return true
	}
	// Each CONNECT BY relationship expression (separated by `,` or `AND`) must
	// contain PRIOR exactly once (on either side of `=`, never zero or twice).
	connectByCond := func(stopAtStart bool) bool {
		if v.AtEnd() {
			v.expect("PRIOR")
			v.expect("predicate")
			return false
		}
		start := v.pos
		priorCount := 0
		nonPriorTokens := 0
		for !v.atSelectBoundary() {
			if v.Peek().Kind == sqltok.Comma {
				break
			}
			if v.peekUnquotedWord("AND") {
				break
			}
			if v.rowLimitBeginsClause(start, false) {
				break
			}
			if stopAtStart && v.peekUnquotedWord("START") &&
				(v.pos+1 >= len(v.tokens) || v.peekUnquotedWordAt(v.pos+1, "WITH")) {
				break
			}
			if v.peekUnquotedWord("PRIOR") {
				priorCount++
				if priorCount > 1 {
					v.expect("expression")
					return false
				}
				v.advance()
				continue
			}
			if v.Peek().Kind == sqltok.LParen {
				parenStart := v.pos
				if !v.consumeBalancedParens() {
					return false
				}
				for i := parenStart + 1; i < v.pos-1; i++ {
					if v.peekUnquotedWordAt(i, "PRIOR") {
						priorCount++
					} else {
						nonPriorTokens++
					}
				}
				if priorCount > 1 {
					return false
				}
				continue
			}
			nonPriorTokens++
			v.advance()
		}
		if v.pos == start || nonPriorTokens == 0 {
			v.expect("predicate")
			return false
		}
		if priorCount != 1 {
			v.expect("PRIOR")
			return false
		}
		return true
	}
	connectByBody := func(stopAtStart bool) bool {
		return v.Sequence(
			func() bool { return connectByCond(stopAtStart) },
			func() bool {
				return v.ZeroOrMore(func() bool {
					return v.Sequence(
						func() bool {
							return v.Choice(
								func() bool { return v.Match(sqltok.Comma) },
								func() bool { return v.MatchWord("AND") },
							)
						},
						func() bool { return connectByCond(stopAtStart) },
					)
				})
			},
		)
	}
	return v.Choice(
		// START WITH <pred> CONNECT BY <pred>
		func() bool {
			return v.Sequence(
				func() bool { return v.phrase("START", "WITH") },
				func() bool { return consumeUntil("CONNECT", "BY", "predicate") },
				func() bool { return v.phrase("CONNECT", "BY") },
				func() bool { return connectByBody(false) },
			)
		},
		// CONNECT BY <pred> [ START WITH <pred> ]
		func() bool {
			return v.Sequence(
				func() bool { return v.phrase("CONNECT", "BY") },
				func() bool { return connectByBody(true) },
				func() bool {
					return v.Optional(func() bool {
						return v.Sequence(
							func() bool { return v.phrase("START", "WITH") },
							func() bool { return consumeUntil("", "", "predicate") },
						)
					})
				},
			)
		},
	)
}

// -- WHERE / GROUP BY / HAVING / QUALIFY --

func (v *Validator) selectWhereClause() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("WHERE") },
		func() bool { return v.consumeClauseBody(true, "predicate") },
	)
}

// selectGroupByClause matches:
//
//	GROUP BY ALL
//	| GROUP BY <groupElem> [ , <groupElem> ]*
//
// where <groupElem> is `CUBE (...)`, `ROLLUP (...)`, `GROUPING SETS (...)`, or
// an expression. CUBE / ROLLUP / GROUPING are non-reserved in Snowflake, so
// bare `GROUP BY cube`, `GROUP BY cube ORDER BY 1`, and `GROUP BY grouping`
// parse as column names; the extension form is committed only when `(` or
// `SETS` follows (`GROUP BY CUBE ()`, `GROUP BY GROUPING SETS`).
func (v *Validator) selectGroupByClause() bool {
	groupElem := func() bool {
		return v.Choice(
			func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("CUBE") },
					func() bool { return v.parseNonEmptyParens("grouping element") },
				)
			},
			func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("ROLLUP") },
					func() bool { return v.parseNonEmptyParens("grouping element") },
				)
			},
			func() bool {
				return v.Sequence(
					func() bool { return v.phrase("GROUPING", "SETS") },
					func() bool { return v.parseNonEmptyParens("grouping set") },
				)
			},
			func() bool {
				// Commit to the extension (and flag missing/empty parens) only when
				// `(` follows CUBE/ROLLUP or `SETS` follows GROUPING.
				if (v.peekUnquotedWord("CUBE") || v.peekUnquotedWord("ROLLUP")) &&
					v.pos+1 < len(v.tokens) && v.tokens[v.pos+1].Kind == sqltok.LParen {
					return false
				}
				if v.peekUnquotedWord("GROUPING") && v.peekUnquotedWordAt(v.pos+1, "SETS") {
					return false
				}
				start := v.pos
				for !v.atSelectBoundary() {
					if v.Peek().Kind == sqltok.Comma {
						break
					}
					if v.rowLimitBeginsClause(start, false) {
						break
					}
					if v.Peek().Kind == sqltok.LParen {
						if !v.consumeBalancedParens() {
							return false
						}
						continue
					}
					v.advance()
				}
				if v.pos == start {
					v.expect("grouping element")
					return false
				}
				return true
			},
		)
	}
	return v.Sequence(
		func() bool { return v.phrase("GROUP", "BY") },
		func() bool {
			return v.Choice(
				func() bool { return v.MatchWord("ALL") },
				func() bool {
					return v.Sequence(
						groupElem,
						func() bool {
							return v.ZeroOrMore(func() bool {
								return v.Sequence(
									func() bool { return v.Match(sqltok.Comma) },
									groupElem,
								)
							})
						},
					)
				},
			)
		},
	)
}

func (v *Validator) selectHavingClause() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("HAVING") },
		func() bool { return v.consumeClauseBody(true, "predicate") },
	)
}

func (v *Validator) selectQualifyClause() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("QUALIFY") },
		func() bool { return v.consumeClauseBody(true, "predicate") },
	)
}

// -- ORDER BY --

func (v *Validator) selectOrderByClause() bool {
	return v.Sequence(
		func() bool { return v.phrase("ORDER", "BY") },
		func() bool { return v.parseOrderByItems(false) },
	)
}

// parseOrderByItems matches:
//
//	ALL [ ASC | DESC ] [ NULLS { FIRST | LAST } ]
//	| <orderItem> [ , <orderItem> ]*
func (v *Validator) parseOrderByItems(inParens bool) bool {
	dirAndNulls := func() bool {
		return v.Sequence(
			func() bool { return v.Optional(v.wordsValue("ASC", "DESC")) },
			func() bool {
				return v.Optional(func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("NULLS") },
						v.wordsValue("FIRST", "LAST"),
					)
				})
			},
		)
	}
	orderItem := func() bool {
		return v.Sequence(
			func() bool {
				start := v.pos
				for !v.atSelectBoundary() {
					if v.Peek().Kind == sqltok.Comma {
						break
					}
					if !inParens && v.rowLimitBeginsClause(start, false) {
						break
					}
					if v.pos > start && v.tokens[v.pos-1].Kind != sqltok.Dot &&
						(v.peekUnquotedWord("ASC") || v.peekUnquotedWord("DESC") || v.peekUnquotedWord("NULLS")) {
						break
					}
					if v.Peek().Kind == sqltok.LParen {
						if !v.consumeBalancedParens() {
							return false
						}
						continue
					}
					v.advance()
				}
				if v.pos == start {
					v.expect("sort key")
					return false
				}
				return true
			},
			dirAndNulls,
		)
	}
	return v.Choice(
		func() bool {
			return v.Sequence(
				func() bool { return v.MatchWord("ALL") },
				dirAndNulls,
			)
		},
		func() bool {
			return v.Sequence(
				orderItem,
				func() bool {
					return v.ZeroOrMore(func() bool {
						return v.Sequence(func() bool { return v.Match(sqltok.Comma) }, orderItem)
					})
				},
			)
		},
	)
}

// -- LIMIT / OFFSET / FETCH --

// parseLimitValue matches a valid LIMIT / OFFSET / FETCH count or start value:
// a non-negative integer constant, NULL, empty string (''), empty dollar-quoted
// string ($$$$), or a bind variable (:var, :1, ?, $var).
func (v *Validator) parseLimitValue() bool {
	emptyStr := func() bool {
		t := v.Peek()
		if t.Kind == sqltok.StringLit && t.Text(v.src) == "''" {
			v.advance()
			return true
		}
		return false
	}
	emptyDollar := func() bool {
		t := v.Peek()
		if t.Kind == sqltok.DollarQuoted && t.Text(v.src) == "$$$$" {
			v.advance()
			return true
		}
		return false
	}
	colonBind := func() bool {
		return v.Sequence(
			func() bool { return v.Match(sqltok.Colon) },
			func() bool {
				return v.Choice(
					func() bool { return v.parseIdentPathN(1) },
					func() bool { return v.Match(sqltok.NumberLit) },
				)
			},
		)
	}
	qmarkBind := func() bool {
		t := v.Peek()
		if t.Kind == sqltok.Other && t.Text(v.src) == "?" {
			v.advance()
			return true
		}
		return false
	}
	return v.Choice(
		func() bool { return v.Match(sqltok.NumberLit) },
		func() bool { return v.MatchWord("NULL") },
		emptyStr,
		emptyDollar,
		colonBind,
		qmarkBind,
		v.parseDollarVar,
	)
}

// selectLimitFetchClause matches:
//
//	LIMIT <count> [ OFFSET <start> ]
//	| OFFSET <start> [ ROW | ROWS ] [ FETCH [ FIRST | NEXT ] <count> [ ROW | ROWS ] [ ONLY ] ]
//	| FETCH [ FIRST | NEXT ] <count> [ ROW | ROWS ] [ ONLY ]
func (v *Validator) selectLimitFetchClause() bool {
	rowOrRows := func() bool { return v.Optional(v.wordsValue("ROW", "ROWS")) }
	fetchTail := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("FETCH") },
			func() bool { return v.Optional(v.wordsValue("FIRST", "NEXT")) },
			v.parseLimitValue,
			rowOrRows,
			func() bool { return v.Optional(func() bool { return v.MatchWord("ONLY") }) },
		)
	}
	limitForm := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("LIMIT") },
			v.parseLimitValue,
			func() bool {
				return v.Optional(func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("OFFSET") },
						v.parseLimitValue,
					)
				})
			},
		)
	}
	offsetForm := func() bool {
		return v.Sequence(
			func() bool { return v.MatchWord("OFFSET") },
			v.parseLimitValue,
			rowOrRows,
			func() bool { return v.Optional(fetchTail) },
		)
	}
	return v.Choice(limitForm, offsetForm, fetchTail)
}

// -- FOR UPDATE --

func (v *Validator) selectForUpdateClause() bool {
	return v.Sequence(
		func() bool { return v.phrase("FOR", "UPDATE") },
		func() bool {
			return v.Optional(func() bool {
				return v.Choice(
					func() bool { return v.MatchWord("NOWAIT") },
					func() bool {
						return v.Sequence(
							func() bool { return v.MatchWord("WAIT") },
							func() bool {
								return v.Choice(
									func() bool { return v.Match(sqltok.NumberLit) },
									v.parseBindVar,
								)
							},
						)
					},
				)
			})
		},
	)
}

// parseSetOperator matches a set operator joining two query blocks:
// { UNION | INTERSECT | EXCEPT } [ ALL | DISTINCT ] [ BY NAME ] | MINUS.
// The optional BY NAME matches by column name rather than position (GA 2025).
func (v *Validator) parseSetOperator() bool {
	return v.Choice(
		func() bool {
			return v.Sequence(
				v.wordsValue("UNION", "INTERSECT", "EXCEPT"),
				func() bool { return v.Optional(v.wordsValue("ALL", "DISTINCT")) },
				func() bool {
					return v.Optional(func() bool {
						return v.Sequence(
							func() bool { return v.MatchWord("BY") },
							func() bool { return v.MatchWord("NAME") },
						)
					})
				},
			)
		},
		func() bool { return v.MatchWord("MINUS") },
	)
}

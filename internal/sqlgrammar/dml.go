package sqlgrammar

import (
	"strings"

	"thaw/internal/sqltok"
)

// Data Manipulation Language (DML) — grammar-rule stubs for issue #556.
//
// Each function corresponds to one Snowflake command reference (see the per-
// function header comment for the command name and its documentation URL).
// These are STUBS: they return true unconditionally. The recursive-descent
// grammar bodies are to be implemented per the ParseCopyInto pattern in #556.

// ParseDelete validates the Snowflake `DELETE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/delete
//
// Syntax:
//
//	DELETE FROM <table_name>
//	            [ USING <additional_table_or_query> [, <additional_table_or_query> ] ]
//	            [ WHERE <condition> ]
func (v *Validator) ParseDelete() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("DELETE") },
		func() bool { return v.MatchWord("FROM") },
		v.parseIdentPath,
		// [ USING <tables> ] [ WHERE <condition> ] — free-form tail.
		func() bool { return v.consumeRest() },
	)
}

// ParseInsert validates the Snowflake `INSERT` command, including conditional
// `INSERT OVERWRITE ... DELETING WHERE`.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/insert
//
// Syntax:
//
//	INSERT [ OVERWRITE ] INTO <target_table> [ ( <target_col_name> [ , ... ] ) ]
//	       {
//	           VALUES ( { <value> | DEFAULT | NULL } [ , ... ] ) [ , ( ... ) ]
//	         | <query>
//	       }
//
//	INSERT OVERWRITE INTO <target_table> [ AS <target_alias> ]
//	       [ USING ( <using_query> ) [ AS ] <delta_alias> ]
//	       DELETING WHERE ( <predicate> )
//	       [ ( <target_col_name> [ , ... ] ) ]
//	       {
//	           VALUES ( { <value> | DEFAULT | NULL } [ , ... ] ) [ , ( ... ) ]
//	         | <query>
//	       }
func (v *Validator) ParseInsert() bool {
	peekWord := func(word string) bool {
		saved := v.save()
		ok := v.MatchWord(word)
		v.restore(saved)
		return ok
	}
	// nonEmptyParens matches a balanced `( ... )` group with at least one token
	// inside, recording label as expected when empty or unterminated.
	nonEmptyParens := func(label string) bool {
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
	// sourceClause matches `{ VALUES ... | SELECT ... | WITH ... | ( <query> ) ... }`.
	sourceClause := func() bool {
		return v.Choice(
			func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("VALUES") },
					func() bool {
						if v.AtEnd() {
							v.expect("(")
							return false
						}
						return v.consumeRest()
					},
				)
			},
			func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("SELECT") },
					func() bool {
						if v.AtEnd() {
							v.expect("expression")
							return false
						}
						return v.consumeRest()
					},
				)
			},
			func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("WITH") },
					func() bool {
						if v.AtEnd() {
							v.expect("identifier")
							return false
						}
						return v.consumeRest()
					},
				)
			},
			// Parenthesized subquery: INSERT INTO t (SELECT 1) [ UNION ... ].
			// Peek inside '(' so a bare column list with no trailing source
			// (`INSERT INTO t (a, b)`) is not accepted as a query.
			func() bool {
				if v.Peek().Kind != sqltok.LParen {
					return false
				}
				if v.pos+1 < len(v.tokens) {
					inner := v.tokens[v.pos+1]
					if inner.Kind == sqltok.LParen ||
						(inner.Kind.IsIdentLike() &&
							(strings.EqualFold(inner.Text(v.src), "SELECT") ||
								strings.EqualFold(inner.Text(v.src), "WITH") ||
								strings.EqualFold(inner.Text(v.src), "VALUES"))) {
						return v.Sequence(
							v.consumeBalancedParens,
							v.consumeRest,
						)
					}
				}
				return false
			},
		)
	}
	// colsAndSource matches `[ ( <target_col_name> [, ...] ) ] { VALUES ... | <query> }`.
	colsAndSource := func() bool {
		return v.Choice(
			func() bool {
				return v.Sequence(
					func() bool { return nonEmptyParens("column") },
					sourceClause,
				)
			},
			sourceClause,
		)
	}
	// conditionalOverwrite matches the INSERT OVERWRITE conditional-overwrite tail:
	// [ AS <target_alias> ] [ USING ( <using_query> ) [ AS ] <delta_alias> ]
	// DELETING WHERE ( <predicate> ) [ ( <target_col_name> [, ...] ) ] { VALUES | <query> }.
	conditionalOverwrite := func() bool {
		return v.Sequence(
			func() bool {
				return v.Optional(func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("AS") },
						func() bool {
							if peekWord("USING") || peekWord("DELETING") {
								v.expect("identifier")
								return false
							}
							return v.parseIdentPathN(1)
						},
					)
				})
			},
			func() bool {
				return v.Optional(func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("USING") },
						func() bool { return nonEmptyParens("query") },
						func() bool { return v.Optional(func() bool { return v.MatchWord("AS") }) },
						func() bool {
							if peekWord("DELETING") {
								v.expect("identifier")
								return false
							}
							return v.parseIdentPathN(1)
						},
					)
				})
			},
			func() bool { return v.MatchWord("DELETING") },
			func() bool { return v.MatchWord("WHERE") },
			func() bool { return nonEmptyParens("predicate") },
			colsAndSource,
		)
	}

	hasOverwrite := false
	return v.Sequence(
		func() bool { return v.MatchWord("INSERT") },
		func() bool {
			hasOverwrite = v.MatchWord("OVERWRITE")
			return true
		},
		func() bool { return v.MatchWord("INTO") },
		v.parseIdentPath,
		func() bool {
			if hasOverwrite {
				return v.Choice(conditionalOverwrite, colsAndSource)
			}
			return colsAndSource()
		},
	)
}

// ParseInsertMultiTable validates the Snowflake `INSERT (multi-table)` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/insert-multi-table
//
// Syntax:
//
//	-- Unconditional multi-table insert
//	INSERT [ OVERWRITE ] ALL
//	  intoClause [ ... ]
//	<subquery>
//
//	-- Conditional multi-table insert
//	INSERT [ OVERWRITE ] { FIRST | ALL }
//	  { WHEN <condition> THEN intoClause [ ... ] }
//	  [ ... ]
//	  [ ELSE intoClause ]
//	<subquery>
//
//	Where:
//
//	intoClause ::=
//	  INTO <target_table> [ ( <target_col_name> [ , ... ] ) ] [ VALUES ( { <source_col_name> | DEFAULT | NULL } [ , ... ] ) ]
func (v *Validator) ParseInsertMultiTable() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("INSERT") },
		func() bool { return v.Optional(func() bool { return v.MatchWord("OVERWRITE") }) },
		// { ALL | FIRST | ALL } — require the multi-table selector.
		v.wordsValue("ALL", "FIRST"),
		// The WHEN/THEN/ELSE intoClauses and the trailing <subquery>: free-form.
		func() bool {
			if v.AtEnd() {
				v.expect("intoClause or subquery")
				return false
			}
			return v.consumeRest()
		},
	)
}

// ParseMerge validates the Snowflake `MERGE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/merge
//
// Syntax:
//
//	MERGE INTO <target_table> [ [ AS ] <target_alias> ]
//	  USING <source>
//	  ON <join_expr>
//	  { matchedClause | notMatchedClause } [ ... ]
//
//	Where:
//
//	matchedClause ::=
//	  WHEN MATCHED
//	    [ AND <case_predicate> ]
//	    THEN { UPDATE { ALL BY NAME | SET <col_name> = <expr> [ , <col_name> = <expr> ... ] } | DELETE } [ ... ]
//
//	notMatchedClause ::=
//	   WHEN NOT MATCHED
//	     [ AND <case_predicate> ]
//	     THEN INSERT { ALL BY NAME | [ ( <col_name> [ , ... ] ) ] VALUES ( <expr> [ , ... ] ) }
func (v *Validator) ParseMerge() bool {
	// peekWord reports (without consuming) whether the next token is word.
	peekWord := func(word string) bool {
		saved := v.save()
		ok := v.MatchWord(word)
		v.restore(saved)
		return ok
	}
	return v.Sequence(
		func() bool { return v.MatchWord("MERGE") },
		func() bool { return v.MatchWord("INTO") },
		v.parseIdentPath,
		// Optional target alias: MERGE INTO <target> [ [AS] <alias> ] USING …
		// (Snowflake accepts an alias on the target). Guarded so it never eats the
		// required USING keyword that follows an unaliased target.
		func() bool {
			return v.Optional(func() bool {
				return v.Sequence(
					func() bool { return v.Optional(func() bool { return v.MatchWord("AS") }) },
					func() bool {
						if peekWord("USING") {
							return false
						}
						return v.parseIdentPathN(1)
					},
				)
			})
		},
		func() bool { return v.MatchWord("USING") },
		// <source> may be a table name or a parenthesized subquery.
		func() bool {
			return v.Choice(
				func() bool { return v.consumeBalancedParens() },
				v.parseIdentPath,
			)
		},
		// [ [AS] <alias> ] ON <join_expr> { matched | notMatched } [ ... ] —
		// free-form, but require the ON keyword somewhere ahead.
		func() bool {
			for !v.AtEnd() {
				if v.MatchWord("ON") {
					return v.consumeRest()
				}
				v.advance()
			}
			v.expect("ON")
			return false
		},
	)
}

// ParseSelect validates the Snowflake `SELECT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/select
//
// Syntax:
//
//	[ ... ]
//	SELECT [ { ALL | DISTINCT } ]
//	       [ TOP <n> ]
//	       [{<object_name>|<alias>}.].*
//
//	       [ ILIKE '<pattern>' ]
//
//	       [ EXCLUDE
//	         {
//	           <col_name> | ( <col_name>, <col_name>, ... )
//	         }
//	       ]
//
//	       [ REPLACE
//	         {
//	           ( <expr> AS <col_name> [ , <expr> AS <col_name>, ... ] )
//	         }
//	       ]
//
//	       [ RENAME
//	         {
//	           <col_name> AS <col_alias>
//	           | ( <col_name> AS <col_alias>, <col_name> AS <col_alias>, ... )
//	         }
//	       ]
//
//	[ ... ]
//	SELECT [ { ALL | DISTINCT } ]
//	       [ TOP <n> ]
//	       {
//	         [{<object_name>|<alias>}.]<col_name>
//	         | [{<object_name>|<alias>}.]$<col_position>
//	         | <expr>
//	       }
//	       [ [ AS ] <col_alias> ]
//	       [ , ... ]
//	[ ... ]
//
// A SELECT statement is one or more query blocks combined by set operators
// (UNION / INTERSECT / EXCEPT / MINUS), followed by trailing ORDER BY / LIMIT /
// FOR clauses when the final set-op operand is parenthesized. Each query block —
// the projection list plus INTO / FROM (objectReference, joins, time travel,
// CHANGES, MATCH_RECOGNIZE, PIVOT/UNPIVOT, SAMPLE, RESAMPLE, START WITH /
// CONNECT BY) / WHERE / GROUP BY (ALL, CUBE, ROLLUP, GROUPING SETS) / HAVING /
// QUALIFY and its own trailing ORDER BY / LIMIT / OFFSET / FETCH / FOR UPDATE
// clauses — is parsed by parseSelectCore (query_constructs.go).
func (v *Validator) ParseSelect() bool {
	lastWasParen := false
	return v.Sequence(
		v.parseSelectCore,
		// Set operators chain additional query blocks. Each member is another
		// query block or a parenthesized subquery: SELECT … UNION ( SELECT … ).
		func() bool {
			return v.ZeroOrMore(func() bool {
				return v.Sequence(
					v.parseSetOperator,
					func() bool {
						if v.parseParenQuery() {
							lastWasParen = true
							return true
						}
						if v.parseSelectCore() {
							lastWasParen = false
							return true
						}
						return false
					},
				)
			})
		},
		// ORDER BY / LIMIT / OFFSET / FETCH / FOR UPDATE may trail the whole set
		// expression — only when the final member was parenthesized, since an
		// unparenthesized trailing query block already absorbed its own tail.
		func() bool {
			if !lastWasParen {
				return true
			}
			return v.parseSelectTail()
		},
	)
}

// ParseTruncateTable validates the Snowflake `TRUNCATE TABLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/truncate-table
//
// Syntax:
//
//	TRUNCATE [ TABLE ] [ IF EXISTS ] <name>
//
//	TRUNCATE [ TABLE ] [ IF EXISTS ] ERROR_TABLE( <base_table_name> )
func (v *Validator) ParseTruncateTable() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("TRUNCATE") },
		func() bool { return v.Optional(func() bool { return v.MatchWord("TABLE") }) },
		v.ifExists,
		// <name>  |  ERROR_TABLE( <base_table_name> )
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ERROR_TABLE") },
						func() bool { return v.consumeBalancedParens() },
					)
				},
				v.parseIdentPath,
			)
		},
	)
}

// ParseUpdate validates the Snowflake `UPDATE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/update
//
// Syntax:
//
//	UPDATE <target_table>
//	       SET <col_name> = <value> [ , <col_name> = <value> , ... ]
//	        [ FROM <additional_tables> ]
//	        [ WHERE <condition> ]
func (v *Validator) ParseUpdate() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("UPDATE") },
		v.parseIdentPath,
		func() bool { return v.MatchWord("SET") },
		// SET <col> = <value> [, ...] [ FROM ... ] [ WHERE ... ] — free-form, but
		// require at least one token (the first assignment) after SET.
		func() bool {
			if v.AtEnd() {
				v.expect("column assignment")
				return false
			}
			return v.consumeRest()
		},
	)
}

// ParseTruncateMaterializedView validates the Snowflake `TRUNCATE MATERIALIZED VIEW` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/truncate-materialized-view
//
// Syntax:
//
//	TRUNCATE MATERIALIZED VIEW <name>
func (v *Validator) ParseTruncateMaterializedView() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("TRUNCATE") },
		func() bool { return v.MatchWord("MATERIALIZED") },
		func() bool { return v.MatchWord("VIEW") },
		v.parseIdentPath,
	)
}

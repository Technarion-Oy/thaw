package sqlgrammar

import (
	"strings"

	"thaw/internal/sqltok"
)

// Sessions & context commands (USE, SET, UNSET).
// Each function corresponds to one Snowflake command reference (see per-function
// doc comments for the verified documentation URL).

// ParseSet validates the Snowflake `SET` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/set
//
// Syntax:
//
//	SET <var> = <expr>
//
//	SET ( <var> [ , <var> ... ] ) = ( <expr> [ , <expr> ... ] )
func (v *Validator) ParseSet() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("SET") },
		func() bool {
			return v.Choice(
				// SET ( <var>, ... ) = ( <expr>, ... )
				func() bool {
					return v.Sequence(
						func() bool { return v.parseParenList(v.parseIdentPath) },
						func() bool { return v.MatchOp("=") },
						v.consumeBalancedParens,
					)
				},
				// SET <var> = <expr>
				func() bool {
					return v.Sequence(
						v.parseIdentPath,
						func() bool { return v.MatchOp("=") },
						v.consumeRest,
					)
				},
			)
		},
	)
}

// ParseUnset validates the Snowflake `UNSET` command (drops a session variable).
// Reference: https://docs.snowflake.com/en/sql-reference/sql/unset
//
// Syntax:
//
//	UNSET <var>
//
//	UNSET ( <var> [ , <var> ... ] )
func (v *Validator) ParseUnset() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("UNSET") },
		func() bool {
			return v.Choice(
				// UNSET ( <var>, ... )
				func() bool { return v.parseParenList(v.parseIdentPath) },
				// UNSET <var>
				v.parseIdentPath,
			)
		},
	)
}

// ParseUse validates the Snowflake `USE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/use
//
// Syntax:
//
//	USE <object>
func (v *Validator) ParseUse() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("USE") },
		func() bool {
			return v.Choice(
				// USE SECONDARY ROLES { ALL | NONE | <role> [, ...] }
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("SECONDARY") },
						func() bool { return v.MatchWord("ROLES") },
						func() bool {
							return v.Choice(
								func() bool { return v.MatchWord("ALL") },
								func() bool { return v.MatchWord("NONE") },
								func() bool {
									return v.Sequence(
										func() bool { return v.parseIdentKindN(KindRole, 1) },
										func() bool {
											return v.ZeroOrMore(func() bool {
												return v.Sequence(
													func() bool { return v.Match(sqltok.Comma) },
													func() bool { return v.parseIdentKindN(KindRole, 1) },
												)
											})
										},
									)
								},
							)
						},
					)
				},
				// USE { ROLE | WAREHOUSE | DATABASE } <name> — account-level single identifier
				// (issue #765), each with its own kind-aware name slot.
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("WAREHOUSE") },
						func() bool { return v.parseIdentKindN(KindWarehouse, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("DATABASE") },
						func() bool { return v.parseIdentKindN(KindDatabase, 1) },
					)
				},
				// USE SCHEMA [<db_name>.]<name>
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("SCHEMA") },
						func() bool { return v.parseIdentKindN(KindSchema, 2) },
					)
				},
				// USE [<db_name>.]<name> — the bare form sets the database or schema.
				func() bool { return v.parseUseTargetName(2) },
			)
		},
	)
}

// parseUseTargetName matches a [<db>.]<name> USE target (of at most maxParts
// segments), but rejects a leading object-type keyword (DATABASE/ROLE/WAREHOUSE/
// SCHEMA/SECONDARY) as the name — that means the specific USE form's name is
// missing (`USE DATABASE`, `USE ROLE`, …), so the statement is incomplete rather
// than a USE of an object literally so named (issue #793 B17). A real object
// named DATABASE must be quoted, which arrives as a QuotedIdent, not a Keyword.
func (v *Validator) parseUseTargetName(maxParts int) bool {
	return v.parseUseTargetKind("identifier", maxParts)
}

func (v *Validator) parseUseTargetKind(kind string, maxParts int) bool {
	if t := v.Peek(); t.Kind == sqltok.Keyword {
		switch strings.ToUpper(t.Text(v.src)) {
		case "DATABASE", "ROLE", "WAREHOUSE", "SCHEMA", "SECONDARY":
			return false
		}
	}
	return v.parseIdentKindN(kind, maxParts)
}

// ParseUseDatabase validates the Snowflake `USE DATABASE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/use-database
//
// Syntax:
//
//	USE [ DATABASE ] <name>
func (v *Validator) ParseUseDatabase() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("USE") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("DATABASE") },
						func() bool { return v.parseIdentKindN(KindDatabase, 1) },
					)
				},
				func() bool { return v.parseUseTargetKind(KindDatabase, 1) },
			)
		},
	)
}

// ParseUseRole validates the Snowflake `USE ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/use-role
//
// Syntax:
//
//	USE ROLE <name>
func (v *Validator) ParseUseRole() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("USE") },
		func() bool { return v.MatchWord("ROLE") },
		func() bool { return v.parseIdentKindN(KindRole, 1) },
	)
}

// ParseUseSchema validates the Snowflake `USE SCHEMA` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/use-schema
//
// Syntax:
//
//	USE [ SCHEMA ] [<db_name>.]<name>
func (v *Validator) ParseUseSchema() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("USE") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("SCHEMA") },
						func() bool { return v.parseIdentKindN(KindSchema, 2) },
					)
				},
				func() bool { return v.parseUseTargetKind(KindSchema, 2) },
			)
		},
	)
}

// ParseUseSecondaryRoles validates the Snowflake `USE SECONDARY ROLES` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/use-secondary-roles
//
// Syntax:
//
//	USE SECONDARY ROLES {
//	      ALL
//	    | NONE
//	    | <role_name> [ , <role_name> ... ]
//	  }
func (v *Validator) ParseUseSecondaryRoles() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("USE") },
		func() bool { return v.MatchWord("SECONDARY") },
		func() bool { return v.MatchWord("ROLES") },
		func() bool {
			return v.Choice(
				func() bool { return v.MatchWord("ALL") },
				func() bool { return v.MatchWord("NONE") },
				func() bool {
					return v.Sequence(
						func() bool { return v.parseIdentKindN(KindRole, 1) },
						func() bool {
							return v.ZeroOrMore(func() bool {
								return v.Sequence(
									func() bool { return v.Match(sqltok.Comma) },
									func() bool { return v.parseIdentKindN(KindRole, 1) },
								)
							})
						},
					)
				},
			)
		},
	)
}

// ParseUseWarehouse validates the Snowflake `USE WAREHOUSE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/use-warehouse
//
// Syntax:
//
//	USE WAREHOUSE <name>
func (v *Validator) ParseUseWarehouse() bool {
	return v.Sequence(
		func() bool { return v.MatchKeyword("USE") },
		func() bool { return v.MatchWord("WAREHOUSE") },
		func() bool { return v.parseIdentKindN(KindWarehouse, 1) },
	)
}

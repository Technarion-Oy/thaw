// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/snowflake"
)

// AlterSequence runs an ALTER SEQUENCE statement for the given sequence. clause
// is everything that follows the sequence name, e.g. "SET INCREMENT = 2",
// "SET COMMENT = '...'", "UNSET COMMENT", or "RENAME TO ...". The caller is
// responsible for correct SQL quoting inside the clause; this method only
// double-quotes the sequence identifier.
func (s *ObjectsService) AlterSequence(database, schema, name, clause string) error {
	return s.app.alterObject("SEQUENCE", database, schema, name, clause)
}

// ListAccountSequences returns every sequence in the account via SHOW SEQUENCES
// IN ACCOUNT (name, database_name, schema_name, next_value, interval, owner,
// comment, …). It backs the sequence-default picker in the column properties
// editor: an ALTER TABLE … ALTER COLUMN … SET DEFAULT on an existing column only
// accepts a sequence reference (<seq>.NEXTVAL), so this is the one default
// expression Snowflake permits there. Sequences require privileges, so accounts
// without access may see only a subset.
func (s *ObjectsService) ListAccountSequences() (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.QuerySingle(s.app.fctx(FeatureObjectEditor), "SHOW SEQUENCES IN ACCOUNT")
}

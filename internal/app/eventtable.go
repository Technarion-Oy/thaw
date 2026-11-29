// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"

	"thaw/internal/apperrors"
	"thaw/internal/snowflake"
)

// AlterEventTable runs an ALTER TABLE statement for the given event table. Event
// tables have no dedicated ALTER EVENT TABLE statement — they are altered through
// the plain TABLE grammar — so clause is everything that follows the table name.
// It accepts any valid ALTER TABLE clause (e.g. "SET COMMENT = 'note'",
// "UNSET COMMENT", "SET CHANGE_TRACKING = TRUE", "RENAME TO <new>"). The caller
// is responsible for correct SQL quoting inside the clause; this method only
// double-quotes the table identifier.
func (s *ObjectsService) AlterEventTable(database, schema, name, clause string) error {
	return s.app.alterObject("TABLE", database, schema, name, clause)
}

// GetEventTableParameters returns the table-level parameters for an event table
// via SHOW PARAMETERS IN TABLE. SHOW EVENT TABLES reports only a minimal column
// set (owner, comment, …) and omits the configurable parameters, so the
// properties panel reads the current DATA_RETENTION_TIME_IN_DAYS,
// MAX_DATA_EXTENSION_TIME_IN_DAYS, and CHANGE_TRACKING values from here instead.
// The raw QueryResult is returned (key / value / default / level / … columns) so
// the caller can pick out the parameters it cares about without the backend
// pinning a fixed shape.
func (s *ObjectsService) GetEventTableParameters(database, schema, name string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	sql := fmt.Sprintf("SHOW PARAMETERS IN TABLE %s.%s.%s",
		snowflake.QuoteIdent(database), snowflake.QuoteIdent(schema), snowflake.QuoteIdent(name))
	return client.Execute(s.app.fctx(FeatureObjectEditor), sql)
}

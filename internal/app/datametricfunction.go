// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"

	"thaw/internal/apperrors"
	"thaw/internal/snowflake"
)

// AlterDataMetricFunction runs an ALTER FUNCTION statement for the given data
// metric function. DMFs have no dedicated ALTER DATA METRIC FUNCTION statement —
// they are altered through the plain FUNCTION grammar — so clause is everything
// that follows the function signature (e.g. "SET COMMENT = 'note'", "UNSET
// COMMENT", "SET SECURE", "UNSET SECURE", "RENAME TO new_name"). args is the
// TABLE argument signature that resolves the overload (e.g. "TABLE(NUMBER)"); DMFs
// always have at least one argument. The caller is responsible for correct SQL
// quoting inside the clause; this method only double-quotes the function
// identifier and interpolates args into the signature parentheses.
func (s *ObjectsService) AlterDataMetricFunction(database, schema, name, args, clause string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	if !isValidRoutineArgTypes(args) {
		return fmt.Errorf("invalid data metric function argument signature")
	}
	sql := fmt.Sprintf("ALTER FUNCTION %s.%s.%s(%s) %s",
		snowflake.QuoteIdent(database), snowflake.QuoteIdent(schema), snowflake.QuoteIdent(name), args, clause)
	_, err := client.Execute(s.app.fctx(FeatureObjectEditor), sql)
	return err
}

// DescribeDataMetricFunction returns the DESCRIBE FUNCTION result for a data
// metric function. SHOW DATA METRIC FUNCTIONS reports only a minimal column set
// and omits the body expression, so the properties panel reads the signature,
// return type, language, and body from DESCRIBE instead. args is the TABLE
// argument signature that resolves the overload (e.g. "TABLE(NUMBER)"). The raw
// QueryResult is returned (property / value columns) so the caller can render
// every row without the backend pinning a fixed shape.
func (s *ObjectsService) DescribeDataMetricFunction(database, schema, name, args string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	if !isValidRoutineArgTypes(args) {
		return nil, fmt.Errorf("invalid data metric function argument signature")
	}
	sql := fmt.Sprintf("DESCRIBE FUNCTION %s.%s.%s(%s)",
		snowflake.QuoteIdent(database), snowflake.QuoteIdent(schema), snowflake.QuoteIdent(name), args)
	return client.Execute(s.app.fctx(FeatureObjectEditor), sql)
}

// GetDataMetricFunctionReferences returns the tables and views the given data
// metric function is scheduled against, from
// SNOWFLAKE.ACCOUNT_USAGE.DATA_METRIC_FUNCTION_REFERENCES. A DMF stores no
// associations itself — they live on the table side (ALTER TABLE … ADD DATA
// METRIC FUNCTION) — so this account-usage view is the only place to enumerate
// them by DMF. Reads require access to the SNOWFLAKE database (governance
// privilege) and the view carries the usual ACCOUNT_USAGE latency; the caller
// renders the result on demand and treats an error as "no associations
// available". The raw QueryResult is returned so the caller can render every
// column without the backend pinning a fixed shape.
func (s *ObjectsService) GetDataMetricFunctionReferences(database, schema, name string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	sql := fmt.Sprintf(
		"SELECT ref_database_name, ref_schema_name, ref_entity_name, ref_entity_domain, schedule "+
			"FROM SNOWFLAKE.ACCOUNT_USAGE.DATA_METRIC_FUNCTION_REFERENCES "+
			"WHERE metric_database_name = '%s' AND metric_schema_name = '%s' AND metric_name = '%s' "+
			"ORDER BY ref_database_name, ref_schema_name, ref_entity_name",
		snowflake.EscapeTextLit(database), snowflake.EscapeTextLit(schema), snowflake.EscapeTextLit(name))
	return client.Execute(s.app.fctx(FeatureObjectEditor), sql)
}

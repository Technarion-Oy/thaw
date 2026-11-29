// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"

	"thaw/internal/apperrors"
	"thaw/internal/snowflake"
)

// AlterSemanticView runs an ALTER SEMANTIC VIEW statement for the given view.
// clause is everything that follows the view name, e.g. "RENAME TO <new>",
// "SET COMMENT = '...'", "UNSET COMMENT", "SET TAG <tag> = '...'",
// "UNSET TAG <tag>", "SET MAX_STALENESS = <n>", or
// "DROP/SUSPEND/RESUME/REFRESH MATERIALIZATION <name>". Adding a
// materialization is a multi-part statement, not a single clause — that goes
// through BuildAddSemanticViewMaterializationSql (builders.go) + ExecDDL
// instead. The definition body (TABLES/RELATIONSHIPS/FACTS/DIMENSIONS/METRICS)
// is still only changed via CREATE OR REPLACE, not ALTER. The caller is
// responsible for correct SQL quoting inside the clause; this method only
// double-quotes the view identifier.
func (s *ObjectsService) AlterSemanticView(database, schema, name, clause string) error {
	return s.app.alterObject("SEMANTIC VIEW", database, schema, name, clause)
}

// DescribeSemanticView runs DESCRIBE SEMANTIC VIEW and returns the raw
// QueryResult. SHOW SEMANTIC VIEWS reports only metadata (owner, comment), so
// this is the source for the view's full structure: one row per property of a
// logical table, relationship, dimension, fact, or metric. Columns are
// object_kind / object_name / parent_entity / property / property_value.
func (s *ObjectsService) DescribeSemanticView(database, schema, name string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	sql := fmt.Sprintf("DESCRIBE SEMANTIC VIEW %s",
		snowflake.Qualify(database, schema, name))
	return client.Execute(s.app.fctx(FeatureObjectEditor), sql)
}

// ListSemanticDimensions runs SHOW SEMANTIC DIMENSIONS IN <fqn> and returns the
// raw QueryResult (columns database_name / schema_name / semantic_view_name /
// table_name / name / data_type / synonyms / comment), rendered by the
// properties panel's Dimensions table.
func (s *ObjectsService) ListSemanticDimensions(database, schema, name string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	sql := fmt.Sprintf("SHOW SEMANTIC DIMENSIONS IN %s",
		snowflake.Qualify(database, schema, name))
	return client.Execute(s.app.fctx(FeatureObjectEditor), sql)
}

// ListSemanticFacts runs SHOW SEMANTIC FACTS IN <fqn> and returns the raw
// QueryResult (same column shape as SHOW SEMANTIC DIMENSIONS), rendered by the
// properties panel's Facts table.
func (s *ObjectsService) ListSemanticFacts(database, schema, name string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	sql := fmt.Sprintf("SHOW SEMANTIC FACTS IN %s",
		snowflake.Qualify(database, schema, name))
	return client.Execute(s.app.fctx(FeatureObjectEditor), sql)
}

// ListSemanticMetrics runs SHOW SEMANTIC METRICS IN <fqn> and returns the raw
// QueryResult (same column shape as SHOW SEMANTIC DIMENSIONS), rendered by the
// properties panel's Metrics table.
func (s *ObjectsService) ListSemanticMetrics(database, schema, name string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	sql := fmt.Sprintf("SHOW SEMANTIC METRICS IN %s",
		snowflake.Qualify(database, schema, name))
	return client.Execute(s.app.fctx(FeatureObjectEditor), sql)
}

// ListSemanticDimensionsForMetric runs SHOW SEMANTIC DIMENSIONS IN <fqn> FOR
// METRIC <metric> and returns the raw QueryResult (columns table_name / name /
// data_type / required / synonyms / comment). It identifies which dimensions can
// be queried alongside a specific metric. The metric name is double-quoted as an
// identifier.
func (s *ObjectsService) ListSemanticDimensionsForMetric(database, schema, name, metric string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	sql := fmt.Sprintf("SHOW SEMANTIC DIMENSIONS IN %s FOR METRIC %s",
		snowflake.Qualify(database, schema, name), snowflake.QuoteIdent(metric))
	return client.Execute(s.app.fctx(FeatureObjectEditor), sql)
}

// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/snowflake"
	"thaw/internal/table"
)

// GetDatabaseTableSummary returns detailed information about every table *and
// view* in the specified database — one row per INFORMATION_SCHEMA.TABLES entry,
// so BASE TABLE, TEMPORARY TABLE, EXTERNAL TABLE, EVENT TABLE, VIEW and
// MATERIALIZED VIEW are all included. The report filters them client side.
func (s *ObjectsService) GetDatabaseTableSummary(dbName string) ([]table.TableSummary, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return table.GetDatabaseTableSummary(s.app.fctx(FeatureObjectEditor), client, dbName)
}

// AlterTable runs an `ALTER TABLE <db>.<schema>.<name> <clause>` statement.
// clause is everything after the table name, e.g. "SET TAG "DB"."S"."PII" = 'x'"
// or "UNSET TAG "DB"."S"."PII"". The caller is responsible for correct SQL
// quoting inside the clause; this method only double-quotes the table identifier.
// It backs the Tags section of the base-table Properties modal (the object-level
// tag editor for tables), alongside the field-specific AlterTableProperty writes.
func (s *ObjectsService) AlterTable(database, schema, name, clause string) error {
	return s.app.alterObject("TABLE", database, schema, name, clause)
}

// GetTableSettings reads the current values of all modifiable table properties
// by running SHOW TABLES and (for collation) SHOW PARAMETERS.
func (s *ObjectsService) GetTableSettings(database, schema, tbl string) (table.TableSettings, error) {
	client := s.app.currentClient()
	if client == nil {
		return table.TableSettings{}, apperrors.ErrNotConnected
	}
	return table.GetTableSettings(s.app.fctx(FeatureObjectEditor), client, database, schema, tbl)
}

// AlterTableProperty applies a single ALTER TABLE SET change.
// property must be one of: clusterBy, enableSchemaEvolution, dataRetentionDays,
// maxDataExtensionDays, changeTracking, defaultDDLCollation, comment.
func (s *ObjectsService) AlterTableProperty(database, schema, tbl, property, value string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return table.AlterProperty(s.app.fctx(FeatureObjectEditor), client, database, schema, tbl, property, value)
}

// ExportTableData exports a Snowflake table to the local filesystem using a
// temporary internal stage. The stage is dropped automatically after the
// download completes or on error.
func (s *ObjectsService) ExportTableData(params snowflake.ExportTableParams) (snowflake.ExportTableResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return snowflake.ExportTableResult{}, apperrors.ErrNotConnected
	}
	return client.ExportTableData(s.app.fctx(FeatureObjectEditor), params)
}

// ImportTableData imports a local file into a Snowflake table using a temporary
// internal stage. The stage is dropped automatically after the upload completes
// or on error.
func (s *ObjectsService) ImportTableData(params snowflake.ImportTableParams) (snowflake.ImportTableResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return snowflake.ImportTableResult{}, apperrors.ErrNotConnected
	}
	return client.ImportTableData(s.app.fctx(FeatureObjectEditor), params)
}

// ExecDDL executes an arbitrary DDL/DML statement and discards the result set.
// It is intended for one-shot statements (CREATE, ALTER, DROP, etc.) where the
// caller needs to know whether the statement succeeded without routing the SQL
// through the editor's query pipeline.
func (s *ObjectsService) ExecDDL(sql string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	_, err := client.Execute(s.app.fctx(FeatureObjectEditor), sql)
	return err
}

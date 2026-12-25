// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"

	"thaw/internal/apperrors"
	"thaw/internal/snowflake"
	"thaw/internal/warehouse"
)

// GetRoleDDL returns the DDL definition of a Snowflake role.
func (s *AccountService) GetRoleDDL(name string) (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	return client.GetRoleDDL(s.app.fctx(FeatureWarehouses), name)
}

// GetWarehouseDDL returns the DDL definition of a Snowflake warehouse.
func (s *AccountService) GetWarehouseDDL(name string) (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	return client.GetWarehouseDDL(s.app.fctx(FeatureWarehouses), name)
}

// BuildCreateWarehouseSQL returns the CREATE [INTERACTIVE] WAREHOUSE DDL for
// live preview without executing it.
func (s *AccountService) BuildCreateWarehouseSQL(params warehouse.CreateParams) (string, error) {
	return warehouse.BuildCreateWarehouseSQL(params)
}

// CreateWarehouse builds and executes CREATE [INTERACTIVE] WAREHOUSE.
func (s *AccountService) CreateWarehouse(params warehouse.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return warehouse.Create(s.app.fctx(FeatureWarehouses), client, params)
}

// DropWarehouse drops the named warehouse.
func (s *AccountService) DropWarehouse(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return warehouse.Drop(s.app.fctx(FeatureWarehouses), client, name)
}

// AlterWarehouseProperty applies a single SET property to a warehouse.
// property must be one of: size, warehouseType, autoSuspend, autoResume, comment,
// maxClusterCount, minClusterCount, scalingPolicy, resourceMonitor,
// enableQueryAcceleration, queryAccelerationMaxScaleFactor,
// maxConcurrencyLevel, statementQueuedTimeout, statementTimeout.
func (s *AccountService) AlterWarehouseProperty(name, property, value string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return warehouse.AlterProperty(s.app.fctx(FeatureWarehouses), client, name, property, value)
}

// AlterWarehouse runs an `ALTER WAREHOUSE <name> <clause>` statement. clause is
// everything after the warehouse name, e.g. "SET TAG "DB"."S"."COST_CENTER" = 'x'"
// or "UNSET TAG "DB"."S"."COST_CENTER"". A warehouse is account-level, so the name
// is a bare double-quoted identifier (no database / schema qualification). It backs
// the Tags section of the Warehouse Properties modal; the caller is responsible for
// correct SQL quoting inside the clause.
func (s *AccountService) AlterWarehouse(name, clause string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	_, err := client.Execute(s.app.fctx(FeatureWarehouses),
		fmt.Sprintf("ALTER WAREHOUSE %s %s", snowflake.QuoteIdent(name), clause))
	return err
}

// AlterWarehouseSuspend suspends the named warehouse.
func (s *AccountService) AlterWarehouseSuspend(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return warehouse.Suspend(s.app.fctx(FeatureWarehouses), client, name)
}

// AlterWarehouseResume resumes the named warehouse if it is suspended.
func (s *AccountService) AlterWarehouseResume(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return warehouse.Resume(s.app.fctx(FeatureWarehouses), client, name)
}

// AlterWarehouseAbortAllQueries issues ABORT ALL QUERIES on the named warehouse.
func (s *AccountService) AlterWarehouseAbortAllQueries(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return warehouse.AbortAllQueries(s.app.fctx(FeatureWarehouses), client, name)
}

// AlterWarehouseRename renames a warehouse and returns the new name.
func (s *AccountService) AlterWarehouseRename(name, newName string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return warehouse.Rename(s.app.fctx(FeatureWarehouses), client, name, newName)
}

// GetWarehouseParameters returns per-warehouse parameter overrides (MAX_CONCURRENCY_LEVEL,
// STATEMENT_QUEUED_TIMEOUT_IN_SECONDS, STATEMENT_TIMEOUT_IN_SECONDS) sourced from
// SHOW PARAMETERS IN WAREHOUSE.
func (s *AccountService) GetWarehouseParameters(name string) ([]snowflake.PropertyPair, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return warehouse.GetParameters(s.app.fctx(FeatureWarehouses), client, name)
}

// GetWarehouseMeteringHistory returns hourly credit usage records from
// SNOWFLAKE.ACCOUNT_USAGE.WAREHOUSE_METERING_HISTORY. Rows are ordered by
// START_TIME ascending. warehouse, startDate, and endDate are all optional
// filters; dates must be RFC3339 strings when provided.
func (s *AccountService) GetWarehouseMeteringHistory(wh, startDate, endDate string) ([]warehouse.WarehouseMeteringRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return warehouse.GetMeteringHistory(s.app.fctx(FeatureWarehouses), client, wh, startDate, endDate)
}

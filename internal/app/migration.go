// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"

	"thaw/internal/apperrors"
	"thaw/internal/migration"
)

// MigrationService exposes schema migration scanning, diff analysis, snapshot
// creation, execution, cancellation, and script generation as a Wails-bound
// service.
type MigrationService struct {
	app     *App
	backend *migration.Service
}

// NewMigrationService creates a MigrationService backed by app. Its inner
// migration.Service backend is initialized in App.startup once the Wails event
// emitter is ready.
func NewMigrationService(app *App) *MigrationService {
	return &MigrationService{app: app}
}

// ScanMigrationSource walks dir and returns one MigrationObject per DDL statement.
func (s *MigrationService) ScanMigrationSource(dir string) ([]migration.MigrationObject, error) {
	return s.backend.ScanSource(dir)
}

// AnalyzeMigration diffs local objects against the live Snowflake database.
func (s *MigrationService) AnalyzeMigration(objects []migration.MigrationObject, database string) ([]migration.MigrationDiffItem, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindMigration,
		Label: "Migration analysis",
	})
	items, err := s.backend.Analyze(client, objects, database)
	var summary string
	if err == nil && len(items) > 0 {
		if len(items) == 1 {
			summary = "1 object"
		} else {
			summary = formatIntCommas(len(items)) + " objects"
		}
	}
	work.Finish(WorkOutcome{
		Err:      err,
		Canceled: s.backend.WasCanceled(),
		Summary:  summary,
	})
	return items, err
}

// CreateMigrationSnapshot optionally creates a backup set and/or a zero-copy
// clone of the target database as a safety net before deployment.
func (s *MigrationService) CreateMigrationSnapshot(database, backupSetDB, backupSetSchema, backupSetName string, doBackup bool, cloneDB string, doClone bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindMigration,
		Label: "Migration snapshot",
	})
	err := s.backend.CreateSnapshot(client, database, backupSetDB, backupSetSchema, backupSetName, doBackup, cloneDB, doClone)
	work.Finish(WorkOutcome{Err: err})
	return err
}

// ExecuteMigration deploys the selected objects to Snowflake.
func (s *MigrationService) ExecuteMigration(selected []migration.MigrationObject, database string, maxPasses int, strategy migration.TableMigrationStrategy) ([]migration.MigrationExecEvent, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindMigration,
		Label: "Schema migration",
	})
	events, err := s.backend.Execute(client, selected, database, maxPasses, strategy)
	var succeeded, failed int
	for _, ev := range events {
		switch ev.Status {
		case "success":
			succeeded++
		case "failed":
			failed++
		}
	}
	outcome := WorkOutcome{
		Err:      err,
		Canceled: s.backend.WasCanceled(),
	}
	if err == nil {
		if failed > 0 {
			outcome.Failed = true
			outcome.FailureSummary = fmt.Sprintf("%d failed, %d succeeded", failed, succeeded)
		} else if succeeded > 0 {
			if succeeded == 1 {
				outcome.Summary = "1 object"
			} else {
				outcome.Summary = formatIntCommas(succeeded) + " objects"
			}
		}
	}
	work.Finish(outcome)
	return events, err
}

// CancelMigration cancels an in-flight schema migration.
func (s *MigrationService) CancelMigration() error {
	return s.backend.Cancel()
}

// GenerateMigrationScript returns a human-readable migration script.
func (s *MigrationService) GenerateMigrationScript(items []migration.MigrationDiffItem, database string, strategy migration.TableMigrationStrategy) string {
	return migration.GenerateScript(items, database, strategy)
}

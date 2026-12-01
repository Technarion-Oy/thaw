// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"sync"

	"thaw/internal/apperrors"
	"thaw/internal/config"
	"thaw/internal/ddl"
	"thaw/internal/snowflake"
)

// DDLService exposes DDL export, cross-schema dependency analysis, SQL DDL
// builders, and pure SQL string-formatting helpers as a Wails-bound service.
type DDLService struct {
	app *App

	exportCancelMu   sync.Mutex
	exportCancelFunc context.CancelFunc // cancels an in-flight DDL export
}

// NewDDLService creates a DDLService backed by app.
func NewDDLService(app *App) *DDLService {
	return &DDLService{app: app}
}

// CancelExport aborts an in-progress DDL export started by ExportAllDatabasesDDL
// or ExportDatabaseDDL. It is a no-op if no export is running.
func (s *DDLService) CancelExport() {
	s.exportCancelMu.Lock()
	cancel := s.exportCancelFunc
	s.exportCancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *DDLService) setExportCancel(cancel context.CancelFunc) {
	s.exportCancelMu.Lock()
	s.exportCancelFunc = cancel
	s.exportCancelMu.Unlock()
}

// ExportAccountObjectsDDL exports all accessible roles and warehouses as SQL files
// under <outputDir>/_account/roles/ and <outputDir>/_account/warehouses/.
func (s *DDLService) ExportAccountObjectsDDL(outputDir string) (ddl.AccountExportResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return ddl.AccountExportResult{}, apperrors.ErrNotConnected
	}
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindDDLExport,
		Label: "Account DDL export",
	})
	res, err := ddl.ExportAccountObjects(s.app.fctx(FeatureDDLExport), client, outputDir)
	work.Finish(WorkOutcome{Err: err})
	return res, err
}

// ddlProgressEvent is the Wails event name emitted during export.
const ddlProgressEvent = "ddl:progress"

// DDLProgressPayload is the structure emitted with each ddl:progress event.
type DDLProgressPayload struct {
	Done   int              `json:"done"`
	Total  int              `json:"total"`
	Result ddl.ExportResult `json:"result"`
}

// ExportDatabaseDDL fetches the complete DDL for a single database via
// GET_DDL, splits it into one file per object, and writes the files under
// outputDir/<database>/.
//
// Progress is also emitted as a "ddl:progress" Wails event so the frontend
// can update a progress indicator in real time.
func (s *DDLService) ExportDatabaseDDL(database, outputDir string) (ddl.ExportResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return ddl.ExportResult{}, apperrors.ErrNotConnected
	}

	// Temporarily scale up pool for parallel DDL fetching.
	client.SetPoolLimits(32, 32)
	defer client.SetPoolLimits(snowflake.DefaultMaxOpenConns, snowflake.DefaultMaxIdleConns)

	ctx, cancel := context.WithCancel(s.app.fctx(FeatureDDLExport))
	s.setExportCancel(cancel)
	defer func() {
		cancel()
		s.setExportCancel(nil)
	}()

	var pathTemplate, overloadNaming string
	if cfg, err := config.Load(); err == nil {
		pathTemplate = cfg.Git.ExportPathTemplate
		overloadNaming = cfg.Git.ExportOverloadNaming
	}
	opts := ddl.ExportOptions{
		OutputDir:      outputDir,
		PathTemplate:   pathTemplate,
		OverloadNaming: ddl.OverloadNaming(overloadNaming),
	}

	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindDDLExport,
		Label: "DDL export",
	})

	var result ddl.ExportResult
	ddl.ExportDatabases(
		ctx,
		[]string{database},
		client.GetCompleteDatabaseDDL,
		opts,
		func(done, total int, res ddl.ExportResult) {
			result = res
			s.app.emit(ddlProgressEvent, DDLProgressPayload{
				Done:   done,
				Total:  total,
				Result: res,
			})
		},
	)

	outcome := WorkOutcome{
		Canceled: ctx.Err() != nil,
		Failed:   len(result.Errors) > 0,
	}
	if !outcome.Failed && result.Files > 0 {
		if result.Files == 1 {
			outcome.Summary = "1 file"
		} else {
			outcome.Summary = formatIntCommas(result.Files) + " files"
		}
	}
	work.Finish(outcome)

	return result, nil
}

// ListExportableDatabases returns the names of all databases that can be
// exported (own databases; shared/imported databases such as
// SNOWFLAKE_SAMPLE_DATA are excluded).  The frontend uses this list to
// populate the database-selection checkboxes in the Export DDL panel.
func (s *DDLService) ListExportableDatabases() ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListExportableDatabases(s.app.fctx(FeatureDDLExport))
}

// DDLExportOptions carries the per-export choices made in the frontend's
// pre-export options dialog. All fields are optional; the zero value
// reproduces the historical behavior (all types, all schemas, overwrite,
// session warehouse, configured path template).
type DDLExportOptions struct {
	// ObjectTypes restricts export to these kinds (ddl.Kind strings such as
	// "TABLE", "FILE FORMAT"). Empty = all. Post-fetch filter only.
	ObjectTypes []string `json:"objectTypes"`
	// Schemas restricts export to these schema names (case-insensitive).
	// Empty = all. Post-fetch filter only.
	Schemas []string `json:"schemas"`
	// SkipExisting leaves already-existing files untouched instead of
	// overwriting them.
	SkipExisting bool `json:"skipExisting"`
	// Warehouse runs the export on this warehouse. USE WAREHOUSE is issued on
	// each fetch connection (not the shared session), so it never affects other
	// operations; the connection is restored to the session warehouse before
	// returning to the pool. Empty = session warehouse.
	Warehouse string `json:"warehouse"`
	// PathTemplate overrides the configured export path template for this
	// export only. Empty = configured template.
	PathTemplate string `json:"pathTemplate"`
	// OverloadNaming overrides the configured overloaded-function/procedure
	// naming strategy for this export only — a ddl.OverloadNaming value
	// ("argtypes", "signature", "grouped"). Empty = configured strategy, and an
	// unknown value falls back to the ddl package default.
	OverloadNaming string `json:"overloadNaming"`
	// DollarQuoteBodies writes FUNCTION / PROCEDURE bodies in dollar-quoted
	// ($$…$$) form instead of the single-quoted string literal GET_DDL returns.
	// Per-export only; false = GET_DDL's own form.
	DollarQuoteBodies bool `json:"dollarQuoteBodies"`
}

// ExportAllDatabasesDDL exports DDL for the given databases in parallel.
// When databases is nil or empty every exportable database owned by the
// account is exported (same behavior as before database selection was added).
//
// Progress events ("ddl:progress") are emitted after each database completes,
// allowing the frontend to show a live progress bar.
func (s *DDLService) ExportAllDatabasesDDL(outputDir string, databases []string, options DDLExportOptions) ([]ddl.ExportResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}

	// Resolve the fetch function. A warehouse override is applied per fetch
	// connection (see GetCompleteDatabaseDDLOnWarehouse) rather than by mutating
	// the shared session connector, so it can never race a query the user runs
	// elsewhere in the app while the export is in flight.
	fetch := client.GetCompleteDatabaseDDL
	if options.Warehouse != "" {
		prev, err := client.CurrentWarehouse(s.app.fctx(FeatureDDLExport))
		if err != nil {
			return nil, err
		}
		fetch = func(ctx context.Context, database string) (string, error) {
			return client.GetCompleteDatabaseDDLOnWarehouse(ctx, database, options.Warehouse, prev)
		}
		if prev == "" {
			// The session had no warehouse to restore to, so an export
			// connection may return to the pool still carrying the override.
			// Purge idle connections once the export finishes.
			defer client.FlushIdleConns()
		}
	}

	// Temporarily scale up pool for parallel DDL fetching.
	client.SetPoolLimits(32, 32)
	defer client.SetPoolLimits(snowflake.DefaultMaxOpenConns, snowflake.DefaultMaxIdleConns)

	if len(databases) == 0 {
		var err error
		databases, err = client.ListExportableDatabases(s.app.fctx(FeatureDDLExport))
		if err != nil {
			return nil, err
		}
	}

	ctx, cancel := context.WithCancel(s.app.fctx(FeatureDDLExport))
	s.setExportCancel(cancel)
	defer func() {
		cancel()
		s.setExportCancel(nil)
	}()

	// Both naming settings fall back to the persisted preference when the dialog
	// sent nothing, so a sidebar-initiated export matches the configured layout.
	pathTemplate := options.PathTemplate
	overloadNaming := options.OverloadNaming
	if pathTemplate == "" || overloadNaming == "" {
		if cfg, err := config.Load(); err == nil {
			if pathTemplate == "" {
				pathTemplate = cfg.Git.ExportPathTemplate
			}
			if overloadNaming == "" {
				overloadNaming = cfg.Git.ExportOverloadNaming
			}
		}
	}
	kinds := make([]ddl.Kind, len(options.ObjectTypes))
	for i, t := range options.ObjectTypes {
		kinds[i] = ddl.Kind(t)
	}
	opts := ddl.ExportOptions{
		OutputDir:         outputDir,
		PathTemplate:      pathTemplate,
		OverloadNaming:    ddl.OverloadNaming(overloadNaming),
		ObjectTypes:       kinds,
		Schemas:           options.Schemas,
		SkipExisting:      options.SkipExisting,
		DollarQuoteBodies: options.DollarQuoteBodies,
	}

	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindDDLExport,
		Label: "DDL export",
	})

	results := ddl.ExportDatabases(
		ctx,
		databases,
		fetch,
		opts,
		func(done, total int, res ddl.ExportResult) {
			s.app.emit(ddlProgressEvent, DDLProgressPayload{
				Done:   done,
				Total:  total,
				Result: res,
			})
		},
	)

	var failedCount int
	for _, r := range results {
		if len(r.Errors) > 0 {
			failedCount++
		}
	}
	outcome := WorkOutcome{
		Canceled: ctx.Err() != nil,
	}
	if failedCount > 0 {
		outcome.Failed = true
		outcome.FailureSummary = fmt.Sprintf("%d of %d databases failed", failedCount, len(results))
	} else if len(results) == 1 {
		outcome.Summary = "1 database"
	} else if len(results) > 1 {
		outcome.Summary = formatIntCommas(len(results)) + " databases"
	}
	work.Finish(outcome)

	return results, nil
}

// GetSchemaCrossDeps returns the unique (database, schema) pairs referenced
// by views in the given schema that fall outside that schema.
func (s *DDLService) GetSchemaCrossDeps(db, schema string) ([]snowflake.SchemaRef, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetSchemaCrossDeps(s.app.fctx(FeatureDDLExport), db, schema)
}

// GetDatabaseCrossDeps analyses all given schemas in db sequentially.
func (s *DDLService) GetDatabaseCrossDeps(db string, schemas []string) ([]snowflake.SchemaRef, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetDatabaseCrossDeps(s.app.fctx(FeatureDDLExport), db, schemas)
}

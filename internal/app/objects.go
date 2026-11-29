// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"strings"
	"sync"

	"thaw/internal/apperrors"
	"thaw/internal/objects"
	"thaw/internal/snowflake"
)

// ObjectsService exposes Snowflake object-browser exploration, cache
// management, object parameters, function metadata lookup, and schema-scoped
// object lifecycle IPC as a Wails-bound service.
type ObjectsService struct {
	app *App

	// Git repository commit filters (repoKey -> commitHash).
	// repoKey format: "db.schema.repo"
	gitCommitFiltersMu sync.Mutex
	gitCommitFilters   map[string]string
}

// NewObjectsService creates an ObjectsService backed by app.
func NewObjectsService(app *App) *ObjectsService {
	return &ObjectsService{
		app:              app,
		gitCommitFilters: make(map[string]string),
	}
}

// DropDatabase drops a database. mode must be "CASCADE" or "RESTRICT".
func (s *ObjectsService) DropDatabase(name string, mode string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return client.DropDatabase(s.app.fctx(FeatureObjectBrowser), name, mode)
}

// DropSchema drops a schema. mode must be "CASCADE" or "RESTRICT".
func (s *ObjectsService) DropSchema(database, schema string, mode string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return client.DropSchema(s.app.fctx(FeatureObjectBrowser), database, schema, mode)
}

// ListDatabases returns all databases visible to the current role.
func (s *ObjectsService) ListDatabases() ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListDatabases(s.app.fctx(FeatureObjectBrowser))
}

// ListUserDatabases returns the user-managed databases visible to the current
// role — all databases except shared / imported ones (non-empty origin, e.g.
// SNOWFLAKE_SAMPLE_DATA), which cannot be altered or swapped. Use it when
// offering databases as targets for DDL / governance operations (e.g. the
// SWAP WITH picker) rather than as a raw catalog list.
func (s *ObjectsService) ListUserDatabases() ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListUserDatabases(s.app.fctx(FeatureObjectBrowser))
}

// ListSchemas returns all schemas in the given database.
func (s *ObjectsService) ListSchemas(database string) ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListSchemas(s.app.fctx(FeatureObjectBrowser), database)
}

// ListUserSchemas returns the user-managed schemas in the given database — all
// schemas except the read-only INFORMATION_SCHEMA. Use it when offering schemas
// as targets for object / DDL / governance operations (e.g. the Apply-tag
// picker) rather than as a raw catalog list.
func (s *ObjectsService) ListUserSchemas(database string) ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListUserSchemas(s.app.fctx(FeatureObjectBrowser), database)
}

// ListFileFormats returns all file formats in the given schema.
func (s *ObjectsService) ListFileFormats(database, schema string) ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListFileFormats(s.app.fctx(FeatureObjectBrowser), database, schema)
}

// ListObjects returns tables, views, etc. inside a schema.
func (s *ObjectsService) ListObjects(database, schema string) ([]snowflake.SnowflakeObject, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListObjects(s.app.fctx(FeatureObjectBrowser), database, schema)
}

// ListBasicObjects returns the basic objects (TABLE, VIEW, SEQUENCE, etc.)
// inside a schema via a single SHOW OBJECTS IN SCHEMA command.
func (s *ObjectsService) ListBasicObjects(database, schema string) ([]snowflake.SnowflakeObject, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListBasicObjects(s.app.fctx(FeatureObjectBrowser), database, schema)
}

// SearchAccountObjects finds objects across the whole account for the sidebar
// object-browser search. It runs one SHOW … IN ACCOUNT query per object kind
// (instead of walking every schema of every database), optionally pushing a
// case-insensitive substring LIKE filter to the server. Pass an empty namePattern
// to fetch all objects of the requested kinds (the frontend then filters names
// client-side, e.g. for regex mode); pass an empty kinds slice to search every
// kind. Each result carries its Database/Schema.
func (s *ObjectsService) SearchAccountObjects(namePattern string, kinds []string) (snowflake.SearchAccountResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return snowflake.SearchAccountResult{}, apperrors.ErrNotConnected
	}
	return client.SearchAccountObjects(s.app.fctx(FeatureObjectBrowser), namePattern, kinds)
}

// ClearObjectCache removes all cached object listings from the Snowflake client,
// forcing the next ListObjects/ListBasicObjects call to re-query Snowflake.
func (s *ObjectsService) ClearObjectCache() {
	client := s.app.currentClient()
	if client == nil {
		return
	}
	client.ClearObjectCache()
}

// ClearObjectCacheForDatabase removes all cached object listings for every
// schema under the given database, forcing subsequent calls to re-query Snowflake.
func (s *ObjectsService) ClearObjectCacheForDatabase(database string) {
	client := s.app.currentClient()
	if client == nil {
		return
	}
	client.ClearObjectCacheForDatabase(database)
}

// GetDatabaseRetentionDays returns the DATA_RETENTION_TIME_IN_DAYS parameter
// for the given database. Returns 1 if the value cannot be determined.
func (s *ObjectsService) GetDatabaseRetentionDays(dbName string) (int, error) {
	client := s.app.currentClient()
	if client == nil {
		return 0, apperrors.ErrNotConnected
	}
	return client.GetDatabaseRetentionDays(s.app.fctx(FeatureObjectBrowser), dbName)
}

// GetSchemaRetentionDays returns the DATA_RETENTION_TIME_IN_DAYS parameter
// for the given schema. Returns 1 if the value cannot be determined.
func (s *ObjectsService) GetSchemaRetentionDays(database, schema string) (int, error) {
	client := s.app.currentClient()
	if client == nil {
		return 0, apperrors.ErrNotConnected
	}
	return client.GetSchemaRetentionDays(s.app.fctx(FeatureObjectBrowser), database, schema)
}

// GetTableRetentionDays returns the Time Travel data retention period in days
// for the given table. Returns 1 if the value cannot be determined.
func (s *ObjectsService) GetTableRetentionDays(database, schema, name string) (int, error) {
	client := s.app.currentClient()
	if client == nil {
		return 0, apperrors.ErrNotConnected
	}
	return client.GetTableRetentionDays(s.app.fctx(FeatureObjectBrowser), database, schema, name)
}

// ListDroppedTables returns tables in the schema that are within the Time Travel
// retention window and can be recovered with UNDROP TABLE.
func (s *ObjectsService) ListDroppedTables(database, schema string) ([]snowflake.DroppedTable, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListDroppedTables(s.app.fctx(FeatureObjectBrowser), database, schema)
}

// ListDroppedSchemas returns schemas in the database that are within the Time
// Travel retention window and can be recovered with UNDROP SCHEMA.
func (s *ObjectsService) ListDroppedSchemas(database string) ([]snowflake.DroppedTable, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListDroppedSchemas(s.app.fctx(FeatureObjectBrowser), database)
}

// ListDroppedDatabases returns databases that are within the Time Travel
// retention window and can be recovered with UNDROP DATABASE.
func (s *ObjectsService) ListDroppedDatabases() ([]snowflake.DroppedTable, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListDroppedDatabases(s.app.fctx(FeatureObjectBrowser))
}

// GetProcedureParams fetches the DDL for a stored procedure and returns its
// parameter list with real parameter names parsed from the DDL.
func (s *ObjectsService) GetProcedureParams(database, schema, name, argTypes string) ([]snowflake.ProcParam, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetProcedureParams(s.app.fctx(FeatureObjectBrowser), database, schema, name, argTypes)
}

// GetTableColumns returns the ordered column names for a table or view.
func (s *ObjectsService) GetTableColumns(database, schema, name string) ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetTableColumns(s.app.fctx(FeatureObjectBrowser), database, schema, name)
}

// GetTableForeignKeys returns the foreign keys where the given table is the
// referencing side. Used by the editor's JOIN ON autocomplete.
func (s *ObjectsService) GetTableForeignKeys(database, schema, table string) ([]snowflake.TableForeignKey, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetTableForeignKeys(s.app.fctx(FeatureObjectBrowser), database, schema, table)
}

// GetTableColumnsWithTypes returns ordered column names and data types for a
// table or view. Used by the editor's JOIN ON autocomplete for type-compatible
// same-name column suggestions.
func (s *ObjectsService) GetTableColumnsWithTypes(database, schema, name string) ([]snowflake.ColumnInfo, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetTableColumnsWithTypes(s.app.fctx(FeatureObjectBrowser), database, schema, name)
}

// GetColumnDetails returns the DEFAULT expression and masking policy attached to
// a single column, backing the column properties editor's Default and Masking
// Policy sections.
func (s *ObjectsService) GetColumnDetails(database, schema, table, column string) (snowflake.ColumnDetails, error) {
	client := s.app.currentClient()
	if client == nil {
		return snowflake.ColumnDetails{}, apperrors.ErrNotConnected
	}
	return client.GetColumnDetails(s.app.fctx(FeatureObjectBrowser), database, schema, table, column)
}

// ListGitRepoEntries returns the immediate children (files and directories) at
// dirPath inside the git repository stage @database.schema.repoName/dirPath.
// Pass an empty dirPath to list the root.
func (s *ObjectsService) ListGitRepoEntries(database, schema, repoName, dirPath string) ([]snowflake.GitRepoEntry, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}

	// If we are listing the root of the "commits" virtual folder,
	// check if a filter has been set.
	if strings.HasPrefix(dirPath, "commits") {
		parts := strings.Split(strings.Trim(dirPath, "/"), "/")
		if len(parts) == 1 { // listing "commits/"
			s.gitCommitFiltersMu.Lock()
			repoKey := fmt.Sprintf("%s.%s.%s", database, schema, repoName)
			commitHash := s.gitCommitFilters[repoKey]
			s.gitCommitFiltersMu.Unlock()

			if commitHash == "" {
				// Return an empty list or a special entry indicating no filter?
				// For now, return empty. The frontend will handle the "Set Filter" UI.
				return []snowflake.GitRepoEntry{}, nil
			}
			// If we have a hash, we want to list @repo/commits/<hash>/
			// but ListGitRepoEntries will be called with "commits/<hash>/" next.
		}
	}

	return client.ListGitRepoEntries(s.app.fctx(FeatureObjectBrowser), database, schema, repoName, dirPath)
}

// ListGitBranches returns all branches in the given git repository.
func (s *ObjectsService) ListGitBranches(database, schema, repoName string) ([]snowflake.GitBranch, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListGitBranches(s.app.fctx(FeatureObjectBrowser), database, schema, repoName)
}

// ListGitTags returns all tags in the given git repository.
func (s *ObjectsService) ListGitTags(database, schema, repoName string) ([]snowflake.GitTag, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListGitTags(s.app.fctx(FeatureObjectBrowser), database, schema, repoName)
}

// SetGitCommitFilter sets a commit hash filter for a specific repository.
func (s *ObjectsService) SetGitCommitFilter(database, schema, repoName, commitHash string) {
	s.gitCommitFiltersMu.Lock()
	defer s.gitCommitFiltersMu.Unlock()
	repoKey := fmt.Sprintf("%s.%s.%s", database, schema, repoName)
	if commitHash == "" {
		delete(s.gitCommitFilters, repoKey)
	} else {
		s.gitCommitFilters[repoKey] = commitHash
	}
}

// GetGitCommitFilter returns the current commit hash filter for a repository.
func (s *ObjectsService) GetGitCommitFilter(database, schema, repoName string) string {
	s.gitCommitFiltersMu.Lock()
	defer s.gitCommitFiltersMu.Unlock()
	repoKey := fmt.Sprintf("%s.%s.%s", database, schema, repoName)
	return s.gitCommitFilters[repoKey]
}

// GetGitFileContent reads a file from a git repository and returns its content.
func (s *ObjectsService) GetGitFileContent(database, schema, repoName, filePath string) (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	return client.GetGitFileContent(s.app.fctx(FeatureObjectBrowser), database, schema, repoName, filePath)
}

// ExecuteGitFile executes a SQL file from a git repository.
func (s *ObjectsService) ExecuteGitFile(database, schema, repoName, filePath string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return client.ExecuteGitFile(s.app.fctx(FeatureObjectBrowser), database, schema, repoName, filePath)
}

// GetSchemaForeignKeys returns all FK→PK column mappings in the given schema
// from INFORMATION_SCHEMA. Used by the editor to bulk-warm FK data for the
// JOIN ON autocomplete instead of issuing per-table SHOW IMPORTED KEYS calls.
func (s *ObjectsService) GetSchemaForeignKeys(database, schema string) ([]snowflake.TableForeignKey, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetSchemaForeignKeys(s.app.fctx(FeatureObjectBrowser), database, schema)
}

// GetFunctionInfo fetches the DDL for a user-defined function and returns its
// parameter list together with a flag indicating whether it is a table function.
func (s *ObjectsService) GetFunctionInfo(database, schema, name, argTypes string) (*snowflake.FunctionInfo, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetFunctionInfo(s.app.fctx(FeatureObjectBrowser), database, schema, name, argTypes)
}

// GetObjectDDL returns the definition of a single schema object using
// Snowflake's GET_DDL function. kind is any object kind carrying a GET_DDL type
// in the canonical registry (internal/objectkind) — the kinds GET_DDL has no
// type for (image repositories, services, models, MCP servers, …) are rejected
// by Client.GetObjectDDL rather than turned into a doomed query.
// For procedures and functions, arguments must be the parameter type list
// (e.g. "NUMBER, VARCHAR") so Snowflake can resolve the correct overload.
// Pass an empty string for all other object kinds.
func (s *ObjectsService) GetObjectDDL(database, schema, kind, name, arguments string) (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	return client.GetObjectDDL(s.app.fctx(FeatureObjectBrowser), database, schema, kind, name, arguments)
}

// GetObjectDependencies parses the DDL of a VIEW, PROCEDURE, or FUNCTION and
// returns a recursive tree of objects it depends on.  Tables are leaf nodes;
// views and SQL-language procedures/functions are expanded recursively.
// arguments should be the parameter type list for procedures/functions
// (e.g. "NUMBER, VARCHAR") or an empty string for views.
func (s *ObjectsService) GetObjectDependencies(database, schema, kind, name, arguments string) (snowflake.DependencyNode, error) {
	client := s.app.currentClient()
	if client == nil {
		return snowflake.DependencyNode{}, apperrors.ErrNotConnected
	}
	return client.GetObjectDependencies(s.app.fctx(FeatureObjectBrowser), database, schema, kind, name, arguments)
}

// GetObjectUsageDependencies resolves object dependencies from
// SNOWFLAKE.ACCOUNT_USAGE.OBJECT_DEPENDENCIES in the requested direction —
// "depends_on" (downstream: objects this one references) or "referenced_by"
// (upstream: objects that reference this one). It complements the DDL-parsing
// GetObjectDependencies by covering tables and non-SQL bodies the parser cannot
// read, and by resolving the reverse direction, at the cost of governance
// privileges (grant on the SNOWFLAKE database / ACCOUNTADMIN) and propagation
// latency. The result is a flat, de-duplicated list of direct edges.
func (s *ObjectsService) GetObjectUsageDependencies(database, schema, name, direction string) ([]snowflake.ObjectDependencyRef, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetObjectUsageDependencies(
		s.app.fctx(FeatureObjectBrowser), database, schema, name,
		snowflake.UsageDependencyDirection(direction),
	)
}

// GetObjectProperties returns structured metadata for any Snowflake object by
// running the appropriate SHOW or DESCRIBE command and returning the result as
// key/value pairs. kind is one of: TABLE, VIEW, DYNAMIC TABLE, EXTERNAL TABLE,
// MATERIALIZED VIEW, ALERT, TAG, FUNCTION, PROCEDURE, SEQUENCE, STAGE, STREAM, TASK,
// FILE FORMAT, PIPE, WAREHOUSE, ROLE, USER.
func (s *ObjectsService) GetObjectProperties(database, schema, kind, name string) ([]snowflake.PropertyPair, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return objects.GetObjectProperties(s.app.fctx(FeatureObjectBrowser), client, database, schema, kind, name)
}

// GetRoutineProperties returns SHOW metadata for one specific overload of a
// FUNCTION or PROCEDURE, selected by its argument-type signature (args, e.g.
// "NUMBER, VARCHAR"). Overloaded routines return one SHOW row per signature;
// this picks the matching one so the properties panel reflects the overload the
// user acted on rather than always the first. Pass the same signature threaded
// into AlterFunction / AlterProcedure.
func (s *ObjectsService) GetRoutineProperties(database, schema, kind, name, args string) ([]snowflake.PropertyPair, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return objects.GetRoutineProperties(s.app.fctx(FeatureObjectBrowser), client, database, schema, kind, name, args)
}

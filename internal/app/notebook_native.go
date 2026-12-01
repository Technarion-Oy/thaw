// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"

	"thaw/internal/apperrors"
	"thaw/internal/snowflake"
)

// ExecuteNotebook runs EXECUTE NOTEBOOK against a Snowflake Notebook object and
// returns the resulting query ID. Each element of params is treated as a string
// literal value and is automatically single-quoted in the generated SQL.
func (s *SnowparkService) ExecuteNotebook(database, schema, name string, params []string) (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindNotebook,
		Label: "Snowflake notebook",
	})
	qid, err := client.ExecuteNotebook(s.app.fctx(FeatureNotebooks), database, schema, name, params)
	work.Finish(WorkOutcome{Err: err})
	return qid, err
}

// GetNotebookQueryWarehouse returns the QUERY_WAREHOUSE currently configured on
// the given Snowflake Notebook, or an empty string if none is set.
func (s *SnowparkService) GetNotebookQueryWarehouse(database, schema, name string) (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	return client.GetNotebookQueryWarehouse(s.app.fctx(FeatureNotebooks), database, schema, name)
}

// SetNotebookQueryWarehouse updates the QUERY_WAREHOUSE property of the given
// Snowflake Notebook via ALTER NOTEBOOK … SET QUERY_WAREHOUSE.
func (s *SnowparkService) SetNotebookQueryWarehouse(database, schema, name, warehouse string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return client.SetNotebookQueryWarehouse(s.app.fctx(FeatureNotebooks), database, schema, name, warehouse)
}

// MakeNotebookLive promotes the latest saved version of the notebook to the
// live version via ALTER NOTEBOOK … ADD LIVE VERSION FROM LAST.
func (s *SnowparkService) MakeNotebookLive(database, schema, name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	sql := fmt.Sprintf("ALTER NOTEBOOK %s.%s.%s ADD LIVE VERSION FROM LAST", snowflake.QuoteIdent(database), snowflake.QuoteIdent(schema), snowflake.QuoteIdent(name))
	_, err := client.Execute(s.app.fctx(FeatureNotebooks), sql)
	return err
}

// FetchNotebookContent retrieves the content of a Snowflake Notebook object.
// It describes the notebook to find its stage URI, downloads the .ipynb file
// to a temporary local directory, reads the file, and returns the nbformat JSON.
// The temporary directory is cleaned up automatically.
func (s *SnowparkService) FetchNotebookContent(database, schema, name string) (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	return client.FetchNotebookContent(s.app.fctx(FeatureNotebooks), database, schema, name)
}

// DeployNotebook uploads a local .ipynb file to a temporary Snowflake internal
// stage and creates a NOTEBOOK object from it. The temporary stage is dropped
// automatically after the notebook is created (or on error).
func (s *SnowparkService) DeployNotebook(params snowflake.DeployNotebookParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindSnowpark,
		Label: "Notebook deployment",
	})
	err := client.DeployNotebook(s.app.fctx(FeatureNotebooks), params)
	work.Finish(WorkOutcome{Err: err})
	return err
}

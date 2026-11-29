// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/erdesigner"
	"thaw/internal/mcp"
	"thaw/internal/snowflake"
)

// ERDesignerService exposes ER diagram metadata loading, ER designer MCP state
// sync, and visual join pathfinding / SQL generation as a Wails-bound service.
type ERDesignerService struct {
	app *App
}

// NewERDesignerService creates an ERDesignerService backed by app.
func NewERDesignerService(app *App) *ERDesignerService {
	return &ERDesignerService{app: app}
}

// GetERDiagramData fetches column metadata, primary keys, and foreign keys for
// every table in the database and returns the data needed to render an Entity
// Relationship Diagram on the frontend.
func (s *ERDesignerService) GetERDiagramData(database string) (snowflake.ERDiagramData, error) {
	client := s.app.currentClient()
	if client == nil {
		return snowflake.ERDiagramData{}, apperrors.ErrNotConnected
	}
	return client.GetERDiagramData(s.app.fctx(FeatureERDiagram), database)
}

// UpdateERDesignerState pushes the current ER designer state into the MCP
// manager's cache. Called by the frontend on mount, on debounced table
// changes, and before unmount.
func (s *ERDesignerService) UpdateERDesignerState(database string, tables []mcp.ERDesignerTableOut) {
	if s.app.mcpManager == nil {
		return
	}
	s.app.mcpManager.ERDesignerState().Set(&mcp.ERDesignerState{
		Database: database,
		Tables:   tables,
	})
}

// ClearERDesignerState removes the ER designer state from the MCP manager's
// cache, indicating the designer is closed. Called by the frontend on
// unmount.
func (s *ERDesignerService) ClearERDesignerState() {
	if s.app.mcpManager == nil {
		return
	}
	s.app.mcpManager.ERDesignerState().Clear()
}

// FindJoinPaths finds join paths connecting selected tables via FK
// relationships. Pure computation — no database access required.
func (s *ERDesignerService) FindJoinPaths(
	selectedTables []erdesigner.TableRef,
	fks []snowflake.ERForeignKey,
) []erdesigner.JoinPath {
	return erdesigner.FindJoinPaths(selectedTables, fks)
}

// BuildJoinState converts a join path into a JoinQueryState for SQL
// generation. Pure computation — no database access required.
func (s *ERDesignerService) BuildJoinState(
	path erdesigner.JoinPath,
	selectedTables []erdesigner.TableRef,
	database string,
) erdesigner.JoinQueryState {
	return erdesigner.BuildJoinState(path, selectedTables, database)
}

// BuildJoinSQL generates a formatted SELECT ... JOIN ... SQL string from a
// JoinQueryState. Pure computation — no database access required.
func (s *ERDesignerService) BuildJoinSQL(state erdesigner.JoinQueryState) string {
	return erdesigner.BuildJoinSQL(state)
}

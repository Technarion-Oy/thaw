// SPDX-License-Identifier: GPL-3.0-or-later

package app

import "thaw/internal/mcp"

// UpdateEditorContext sets the active editor tab and its SQL content.
// Called by the frontend when the user switches tabs.
func (s *MCPService) UpdateEditorContext(tabID, sql string) {
	if s.app == nil || s.app.mcpManager == nil {
		return
	}
	s.app.mcpManager.EditorContext().SetActiveTab(tabID, sql)
}

// UpdateEditorTabSQL updates the SQL content for a specific tab without
// changing the active tab. Called by the frontend on debounced text changes.
func (s *MCPService) UpdateEditorTabSQL(tabID, sql string) {
	if s.app == nil || s.app.mcpManager == nil {
		return
	}
	s.app.mcpManager.EditorContext().SetTabSQL(tabID, sql)
}

// UpdateQueryResult stores a condensed result summary for a tab. Called
// by the frontend after a query completes.
func (s *MCPService) UpdateQueryResult(tabID string, columns []string, rowCount int, truncated bool, sampleRows [][]any, queryID string) {
	if s.app == nil || s.app.mcpManager == nil {
		return
	}
	s.app.mcpManager.EditorContext().SetTabResult(tabID, &mcp.ResultSummary{
		TabID:      tabID,
		Columns:    columns,
		RowCount:   rowCount,
		Truncated:  truncated,
		SampleRows: sampleRows,
		QueryID:    queryID,
	})
}

// ClearQueryResult removes the result summary for a tab without
// affecting its SQL content. Called by the frontend when a new query
// starts executing, so that MCP clients don't see stale results from
// a previous execution.
func (s *MCPService) ClearQueryResult(tabID string) {
	if s.app == nil || s.app.mcpManager == nil {
		return
	}
	s.app.mcpManager.EditorContext().ClearTabResult(tabID)
}

// RemoveEditorTab removes all editor context state for a tab. Called by
// the frontend when a tab is closed.
func (s *MCPService) RemoveEditorTab(tabID string) {
	if s.app == nil || s.app.mcpManager == nil {
		return
	}
	s.app.mcpManager.EditorContext().RemoveTab(tabID)
}

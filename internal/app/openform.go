// SPDX-License-Identifier: GPL-3.0-or-later

package app

import "thaw/internal/mcp"

// UpdateOpenFormState pushes the open create dialog's field values into the
// MCP manager's cache (get_open_form / fill_open_form). Called by the
// frontend's useMcpFormSync hook on mount and on debounced changes.
func (s *MCPService) UpdateOpenFormState(state mcp.OpenFormState) {
	if s.app == nil || s.app.mcpManager == nil {
		return
	}
	s.app.mcpManager.OpenForm().Set(&state)
}

// ClearOpenFormState marks no form as open. Called on dialog unmount.
func (s *MCPService) ClearOpenFormState() {
	if s.app == nil || s.app.mcpManager == nil {
		return
	}
	s.app.mcpManager.OpenForm().Clear()
}

// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/filesystem"
	"thaw/internal/querylog"
)

// GetQueryLogEntries returns all entries in the session query log.
func (s *QueryService) GetQueryLogEntries() []querylog.Entry {
	return s.queryLog.Entries()
}

// ClearQueryLog removes all entries from the session query log.
func (s *QueryService) ClearQueryLog() {
	s.queryLog.Clear()
}

// IsQueryLogEnabled reports whether the query log is currently active.
func (s *QueryService) IsQueryLogEnabled() bool {
	return s.queryLog.IsEnabled()
}

// SetQueryLogEnabled enables or disables the query log, emits a state event,
// and keeps the native menu checkbox in sync.
func (s *QueryService) SetQueryLogEnabled(enabled bool) {
	s.queryLog.SetEnabled(enabled)
	if s.app.setQueryLogMenuCheck != nil {
		s.app.setQueryLogMenuCheck(enabled)
	}
	s.app.emit("querylog:state", querylog.StatePayload{
		Enabled: enabled,
	})
}

// PickQueryLogExportFile opens a native save-file dialog with log/text filters
// and returns the chosen path, or an empty string if the user cancels.
func (s *QueryService) PickQueryLogExportFile(defaultName string) string {
	path, err := s.app.saveFileDialog(saveDialogOpts{
		title:           "Export Query Log",
		defaultFilename: defaultName,
		filters: []fileFilter{
			{displayName: "Log Files (*.log)", pattern: "*.log"},
			{displayName: "Text Files (*.txt)", pattern: "*.txt"},
			{displayName: "All Files (*.*)", pattern: "*.*"},
		},
	})
	if err != nil {
		return ""
	}
	return path
}

// ExportQueryLog writes the assembled query-log text to path with credential
// literals masked (redactSQLSecrets). The live in-memory log and its UI panel
// stay unredacted for readability, but an exported file is the same
// bug-report-artifact class as thaw.log, so secrets are scrubbed on the way out.
// The redactor matches KEYWORD=<literal> anywhere in the text, so it works on
// the already-formatted export blob regardless of the surrounding layout. See
// issue #804 F1.
func (s *QueryService) ExportQueryLog(path, content string) error {
	return filesystem.WriteFile(path, redactSQLSecrets(content))
}

// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"strings"

	"thaw/internal/fnmeta"
)

// GetFunctionSuggestions returns up to 50 Snowflake functions whose name
// starts with prefix (case-insensitive). It reads the local SQLite cache so
// results are available instantly, even before a connection is established.
func (s *ObjectsService) GetFunctionSuggestions(prefix string) ([]fnmeta.FunctionMeta, error) {
	if s.app.fnStore == nil {
		return nil, nil
	}
	return s.app.fnStore.Search(strings.ToUpper(prefix))
}

// GetAllFunctionNames returns every distinct function name and type in the
// local SQLite cache. Used by the editor to build its decoration/highlight set.
func (s *ObjectsService) GetAllFunctionNames() ([]fnmeta.FunctionMeta, error) {
	if s.app.fnStore == nil {
		return nil, nil
	}
	return s.app.fnStore.GetAllNames()
}

// GetFunctionTooltip returns all overloads for the given Snowflake function
// name. The name is matched case-insensitively via an exact lookup in the
// local SQLite cache.
func (s *ObjectsService) GetFunctionTooltip(name string) ([]fnmeta.FunctionMeta, error) {
	if s.app.fnStore == nil {
		return nil, nil
	}
	return s.app.fnStore.Lookup(strings.ToUpper(name))
}

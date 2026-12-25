// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"

	"thaw/internal/apperrors"
	"thaw/internal/role"
	"thaw/internal/snowflake"
)

// BuildCreateRoleSQL returns the CREATE ROLE DDL for live preview without
// executing it.
func (s *AccountService) BuildCreateRoleSQL(params role.CreateParams) (string, error) {
	return role.BuildCreateSQL(params)
}

// CreateRole builds and executes CREATE ROLE.
func (s *AccountService) CreateRole(params role.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return role.Create(s.app.fctx(FeatureUsersRoles), client, params)
}

// AlterRoleComment sets or unsets the COMMENT of a role.
func (s *AccountService) AlterRoleComment(name, comment string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return role.AlterComment(s.app.fctx(FeatureUsersRoles), client, name, comment)
}

// RenameRole renames a role via ALTER ROLE ... RENAME TO.
func (s *AccountService) RenameRole(name, newName string, caseSensitive bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return role.Rename(s.app.fctx(FeatureUsersRoles), client, name, newName, caseSensitive)
}

// AlterRole runs ALTER ROLE <name> <clause>. Used by the shared useObjectTags
// hook for SET/UNSET TAG on roles.
func (s *AccountService) AlterRole(name, clause string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return client.ExecDDL(s.app.fctx(FeatureUsersRoles),
		fmt.Sprintf("ALTER ROLE %s %s", snowflake.QuoteIdent(name), clause))
}

// DropRole drops the named role.
func (s *AccountService) DropRole(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return role.Drop(s.app.fctx(FeatureUsersRoles), client, name)
}

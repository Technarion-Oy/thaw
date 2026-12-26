// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/grants"
)

// GetGrantObjectTypeSpecs returns the canonical catalog of Snowflake securable
// object types, their plural forms for future grants, and documented privileges.
// Connection-free.
func (s *AccountService) GetGrantObjectTypeSpecs() []grants.ObjectTypeSpec {
	return grants.ObjectTypeSpecs()
}

// BuildGrantRoleSQL builds `GRANT ROLE "<role>" TO { USER | ROLE } "<grantee>"`
// for live SQL preview without executing it.
func (s *AccountService) BuildGrantRoleSQL(params grants.RoleGrantParams) (string, error) {
	return grants.BuildGrantRoleSQL(params)
}

// BuildRevokeRoleSQL builds `REVOKE ROLE "<role>" FROM { USER | ROLE } "<grantee>"`
// for live SQL preview without executing it.
func (s *AccountService) BuildRevokeRoleSQL(params grants.RoleGrantParams) (string, error) {
	return grants.BuildRevokeRoleSQL(params)
}

// BuildGrantPrivilegeSQL builds a GRANT <privileges> ON ... statement for live
// SQL preview without executing it.
func (s *AccountService) BuildGrantPrivilegeSQL(params grants.PrivilegeGrantParams) (string, error) {
	return grants.BuildGrantPrivilegeSQL(params)
}

// BuildRevokePrivilegeSQL builds a REVOKE [GRANT OPTION FOR] <privileges> ON ...
// statement for live SQL preview without executing it.
func (s *AccountService) BuildRevokePrivilegeSQL(params grants.PrivilegeGrantParams) (string, error) {
	return grants.BuildRevokePrivilegeSQL(params)
}

// ListGrantsToUser runs SHOW GRANTS TO USER "<user>" and returns the roles
// granted to the user.
func (s *AccountService) ListGrantsToUser(user string) ([]grants.RoleGrant, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return grants.ShowGrantsToUser(s.app.fctx(FeatureUsersRoles), client, user)
}

// ListGrantsOfRole runs SHOW GRANTS OF ROLE "<role>" and returns every user and
// parent role to whom the role has been granted.
func (s *AccountService) ListGrantsOfRole(role string) ([]grants.RoleGrant, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return grants.ShowGrantsOfRole(s.app.fctx(FeatureUsersRoles), client, role)
}

// ListGrantsToRole runs SHOW GRANTS TO ROLE "<role>" and returns all privileges
// and child roles granted to the role.
func (s *AccountService) ListGrantsToRole(role string) ([]grants.PrivilegeGrant, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return grants.ShowGrantsToRole(s.app.fctx(FeatureUsersRoles), client, role)
}

// ListFutureGrantsToRole runs SHOW FUTURE GRANTS TO ROLE "<role>".
func (s *AccountService) ListFutureGrantsToRole(role string) ([]grants.PrivilegeGrant, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return grants.ShowFutureGrantsToRole(s.app.fctx(FeatureUsersRoles), client, role)
}

// ListGrantsOnObject runs SHOW GRANTS ON ACCOUNT or SHOW GRANTS ON <type> <name>.
func (s *AccountService) ListGrantsOnObject(target grants.ObjectTarget) ([]grants.PrivilegeGrant, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return grants.ShowGrantsOnObject(s.app.fctx(FeatureUsersRoles), client, target)
}

// ListFutureGrantsInContainer runs SHOW FUTURE GRANTS IN DATABASE|SCHEMA.
func (s *AccountService) ListFutureGrantsInContainer(scope, database, schema string) ([]grants.PrivilegeGrant, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return grants.ShowFutureGrantsInContainer(s.app.fctx(FeatureUsersRoles), client, scope, database, schema)
}

// GrantRole executes GRANT ROLE "<role>" TO { USER | ROLE } "<grantee>".
func (s *AccountService) GrantRole(params grants.RoleGrantParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return grants.GrantRole(s.app.fctx(FeatureUsersRoles), client, params)
}

// RevokeRole executes REVOKE ROLE "<role>" FROM { USER | ROLE } "<grantee>".
func (s *AccountService) RevokeRole(params grants.RoleGrantParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return grants.RevokeRole(s.app.fctx(FeatureUsersRoles), client, params)
}

// GrantPrivilege executes GRANT <privileges> ON ... TO <grantee> [WITH GRANT OPTION].
func (s *AccountService) GrantPrivilege(params grants.PrivilegeGrantParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return grants.GrantPrivilege(s.app.fctx(FeatureUsersRoles), client, params)
}

// RevokePrivilege executes REVOKE [GRANT OPTION FOR] <privileges> ON ... FROM <grantee> [CASCADE|RESTRICT].
func (s *AccountService) RevokePrivilege(params grants.PrivilegeGrantParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return grants.RevokePrivilege(s.app.fctx(FeatureUsersRoles), client, params)
}

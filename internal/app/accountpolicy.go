// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/accountpolicy"
	"thaw/internal/apperrors"
	"thaw/internal/snowflake"
)

// ListAccountPolicies returns all policies currently attached at the account
// level (combining SHOW PARAMETERS LIKE 'NETWORK_POLICY' IN ACCOUNT with
// INFORMATION_SCHEMA.POLICY_REFERENCES for REF_ENTITY_DOMAIN => 'ACCOUNT',
// falling back to SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES when the table
// function is unauthorized or no host database is accessible), along with any
// non-fatal probe warnings or fallback notice.
func (s *AccountService) ListAccountPolicies() (accountpolicy.ListResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return accountpolicy.ListResult{}, apperrors.ErrNotConnected
	}
	ctx := s.app.fctx(FeatureAccountAdmin)
	hostDB, hostDBErr := accountLevelFuncDatabase(ctx, client)
	return accountpolicy.ListAttached(ctx, client, hostDB, hostDBErr)
}

// BuildSetAccountPolicySQL returns ALTER ACCOUNT SET ... POLICY SQL for live preview.
func (s *AccountService) BuildSetAccountPolicySQL(params accountpolicy.SetPolicyParams) (string, error) {
	return accountpolicy.BuildSetAccountPolicySQL(params)
}

// BuildUnsetAccountPolicySQL returns ALTER ACCOUNT UNSET ... POLICY SQL for live preview.
func (s *AccountService) BuildUnsetAccountPolicySQL(params accountpolicy.UnsetPolicyParams) (string, error) {
	return accountpolicy.BuildUnsetAccountPolicySQL(params)
}

// SetAccountPolicy attaches a policy at the account level via ALTER ACCOUNT SET.
func (s *AccountService) SetAccountPolicy(params accountpolicy.SetPolicyParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return accountpolicy.Set(s.app.fctx(FeatureAccountAdmin), client, params)
}

// UnsetAccountPolicy detaches a policy at the account level via ALTER ACCOUNT UNSET.
func (s *AccountService) UnsetAccountPolicy(params accountpolicy.UnsetPolicyParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return accountpolicy.Unset(s.app.fctx(FeatureAccountAdmin), client, params)
}

// ListAccountPackagesPolicies returns all packages policies across the account
// via SHOW PACKAGES POLICIES IN ACCOUNT.
func (s *PolicyService) ListAccountPackagesPolicies() (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.QuerySingle(s.app.fctx(FeatureAccountAdmin), "SHOW PACKAGES POLICIES IN ACCOUNT")
}

// ListAccountFeaturePolicies returns all feature policies across the account
// via SHOW FEATURE POLICIES IN ACCOUNT.
func (s *PolicyService) ListAccountFeaturePolicies() (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.QuerySingle(s.app.fctx(FeatureAccountAdmin), "SHOW FEATURE POLICIES IN ACCOUNT")
}

// ListAccountMaintenancePolicies returns all maintenance policies across the
// account via SHOW MAINTENANCE POLICIES IN ACCOUNT.
func (s *PolicyService) ListAccountMaintenancePolicies() (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.QuerySingle(s.app.fctx(FeatureAccountAdmin), "SHOW MAINTENANCE POLICIES IN ACCOUNT")
}

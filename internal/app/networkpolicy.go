// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"

	"thaw/internal/apperrors"
	"thaw/internal/networkpolicy"
	"thaw/internal/snowflake"
)

// ListNetworkPolicies returns structured rows from SHOW NETWORK POLICIES.
func (s *AccountService) ListNetworkPolicies() ([]networkpolicy.NetworkPolicyRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return networkpolicy.List(s.app.fctx(FeatureUsersRoles), client)
}

// ListAccountNetworkRules returns all network rules across the account via
// SHOW NETWORK RULES IN ACCOUNT to populate network policy rule pickers.
func (s *AccountService) ListAccountNetworkRules() ([]networkpolicy.AccountNetworkRule, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return networkpolicy.ListAccountNetworkRules(s.app.fctx(FeatureUsersRoles), client)
}

// DescribeNetworkPolicy runs DESCRIBE NETWORK POLICY <name> and returns parsed
// rule/IP lists and raw property pairs.
func (s *AccountService) DescribeNetworkPolicy(name string) (networkpolicy.DescribeResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return networkpolicy.DescribeResult{}, apperrors.ErrNotConnected
	}
	return networkpolicy.Describe(s.app.fctx(FeatureUsersRoles), client, name)
}

// BuildCreateNetworkPolicySQL returns the CREATE NETWORK POLICY DDL for live
// preview without executing it.
func (s *AccountService) BuildCreateNetworkPolicySQL(params networkpolicy.CreateParams) (string, error) {
	return networkpolicy.BuildCreateSQL(params)
}

// CreateNetworkPolicy builds and executes CREATE NETWORK POLICY.
func (s *AccountService) CreateNetworkPolicy(params networkpolicy.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return networkpolicy.Create(s.app.fctx(FeatureUsersRoles), client, params)
}

// AlterNetworkPolicyList updates one of ALLOWED_NETWORK_RULE_LIST,
// BLOCKED_NETWORK_RULE_LIST, ALLOWED_IP_LIST, or BLOCKED_IP_LIST.
func (s *AccountService) AlterNetworkPolicyList(name, property string, items []string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return networkpolicy.AlterList(s.app.fctx(FeatureUsersRoles), client, name, property, items)
}

// AlterNetworkPolicyComment sets or unsets the COMMENT of a network policy.
func (s *AccountService) AlterNetworkPolicyComment(name, comment string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return networkpolicy.AlterComment(s.app.fctx(FeatureUsersRoles), client, name, comment)
}

// RenameNetworkPolicy renames a network policy.
func (s *AccountService) RenameNetworkPolicy(name, newName string, caseSensitive bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return networkpolicy.Rename(s.app.fctx(FeatureUsersRoles), client, name, newName, caseSensitive)
}

// AlterNetworkPolicy runs ALTER NETWORK POLICY <name> <clause>. Used by the
// shared useObjectTags hook for SET/UNSET TAG on network policies.
func (s *AccountService) AlterNetworkPolicy(name, clause string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return client.ExecDDL(s.app.fctx(FeatureUsersRoles),
		fmt.Sprintf("ALTER NETWORK POLICY %s %s", snowflake.QuoteIdent(name), clause))
}

// DropNetworkPolicy drops the named network policy.
func (s *AccountService) DropNetworkPolicy(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return networkpolicy.Drop(s.app.fctx(FeatureUsersRoles), client, name)
}

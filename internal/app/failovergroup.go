// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/failovergroup"
)

// ListFailoverGroups returns structured rows from SHOW FAILOVER GROUPS.
func (s *AccountService) ListFailoverGroups() ([]failovergroup.FailoverGroupRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return failovergroup.List(s.app.fctx(FeatureReplication), client)
}

// ListFailoverGroupObjects returns databases and shares assigned to a failover group.
func (s *AccountService) ListFailoverGroupObjects(name string) (failovergroup.ObjectsResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return failovergroup.ObjectsResult{}, apperrors.ErrNotConnected
	}
	return failovergroup.ListObjects(s.app.fctx(FeatureReplication), client, name)
}

// BuildCreateFailoverGroupSQL returns CREATE FAILOVER GROUP DDL for live preview.
func (s *AccountService) BuildCreateFailoverGroupSQL(params failovergroup.CreateParams) (string, error) {
	return failovergroup.BuildCreateSQL(params)
}

// CreateFailoverGroup builds and executes CREATE FAILOVER GROUP.
func (s *AccountService) CreateFailoverGroup(params failovergroup.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.Create(s.app.fctx(FeatureReplication), client, params)
}

// AlterFailoverGroupObjects updates OBJECT_TYPES and allowed object lists on a failover group.
func (s *AccountService) AlterFailoverGroupObjects(params failovergroup.AlterSetParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.AlterSetObjects(s.app.fctx(FeatureReplication), client, params)
}

// AlterFailoverGroupMembers adds or removes items on ALLOWED_DATABASES,
// ALLOWED_SHARES, or ALLOWED_ACCOUNTS.
func (s *AccountService) AlterFailoverGroupMembers(name, op, target string, items []string, ignoreEditionCheck bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.AlterListMember(s.app.fctx(FeatureReplication), client, name, op, target, items, ignoreEditionCheck)
}

// AlterFailoverGroupSchedule sets or unsets REPLICATION_SCHEDULE on a failover group.
func (s *AccountService) AlterFailoverGroupSchedule(name, schedule string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.AlterSchedule(s.app.fctx(FeatureReplication), client, name, schedule)
}

// AlterFailoverGroupOptimizedRefresh sets or unsets OPTIMIZED_REFRESH on a failover group.
func (s *AccountService) AlterFailoverGroupOptimizedRefresh(name, value string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.AlterOptimizedRefresh(s.app.fctx(FeatureReplication), client, name, value)
}

// AlterFailoverGroupErrorIntegration sets or unsets ERROR_INTEGRATION on a failover group.
func (s *AccountService) AlterFailoverGroupErrorIntegration(name, integration string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.AlterErrorIntegration(s.app.fctx(FeatureReplication), client, name, integration)
}

// AlterFailoverGroupComment sets or unsets COMMENT on a failover group.
func (s *AccountService) AlterFailoverGroupComment(name, comment string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.AlterComment(s.app.fctx(FeatureReplication), client, name, comment)
}

// RenameFailoverGroup renames a failover group.
func (s *AccountService) RenameFailoverGroup(name, newName string, caseSensitive bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.Rename(s.app.fctx(FeatureReplication), client, name, newName, caseSensitive)
}

// RefreshFailoverGroup manually refreshes a secondary failover group.
func (s *AccountService) RefreshFailoverGroup(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.Refresh(s.app.fctx(FeatureReplication), client, name)
}

// PromoteFailoverGroupPrimary promotes a secondary failover group to PRIMARY.
func (s *AccountService) PromoteFailoverGroupPrimary(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.PromotePrimary(s.app.fctx(FeatureReplication), client, name)
}

// SuspendFailoverGroup suspends scheduled refresh on a secondary failover group.
func (s *AccountService) SuspendFailoverGroup(name string, immediate bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.Suspend(s.app.fctx(FeatureReplication), client, name, immediate)
}

// ResumeFailoverGroup resumes scheduled refresh on a secondary failover group.
func (s *AccountService) ResumeFailoverGroup(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.Resume(s.app.fctx(FeatureReplication), client, name)
}

// DropFailoverGroup drops the named failover group.
func (s *AccountService) DropFailoverGroup(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return failovergroup.Drop(s.app.fctx(FeatureReplication), client, name)
}

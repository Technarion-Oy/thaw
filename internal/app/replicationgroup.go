// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/replicationgroup"
)

// ListReplicationGroups returns REPLICATION-type rows from SHOW REPLICATION GROUPS.
func (s *AccountService) ListReplicationGroups() ([]replicationgroup.ReplicationGroupRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return replicationgroup.List(s.app.fctx(FeatureReplication), client)
}

// ListReplicationGroupObjects returns databases and shares assigned to a replication group.
func (s *AccountService) ListReplicationGroupObjects(name string) (replicationgroup.ObjectsResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return replicationgroup.ObjectsResult{}, apperrors.ErrNotConnected
	}
	return replicationgroup.ListObjects(s.app.fctx(FeatureReplication), client, name)
}

// BuildCreateReplicationGroupSQL returns CREATE REPLICATION GROUP DDL for live preview.
func (s *AccountService) BuildCreateReplicationGroupSQL(params replicationgroup.CreateParams) (string, error) {
	return replicationgroup.BuildCreateSQL(params)
}

// CreateReplicationGroup builds and executes CREATE REPLICATION GROUP.
func (s *AccountService) CreateReplicationGroup(params replicationgroup.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.Create(s.app.fctx(FeatureReplication), client, params)
}

// AlterReplicationGroupObjects updates OBJECT_TYPES and allowed object lists on a replication group.
func (s *AccountService) AlterReplicationGroupObjects(params replicationgroup.AlterSetParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.AlterSetObjects(s.app.fctx(FeatureReplication), client, params)
}

// AlterReplicationGroupMembers adds or removes items on ALLOWED_DATABASES,
// ALLOWED_SHARES, or ALLOWED_ACCOUNTS.
func (s *AccountService) AlterReplicationGroupMembers(name, op, target string, items []string, ignoreEditionCheck bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.AlterListMember(s.app.fctx(FeatureReplication), client, name, op, target, items, ignoreEditionCheck)
}

// AlterReplicationGroupSchedule sets or unsets REPLICATION_SCHEDULE on a replication group.
func (s *AccountService) AlterReplicationGroupSchedule(name, schedule string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.AlterSchedule(s.app.fctx(FeatureReplication), client, name, schedule)
}

// AlterReplicationGroupErrorIntegration sets or unsets ERROR_INTEGRATION on a replication group.
func (s *AccountService) AlterReplicationGroupErrorIntegration(name, integration string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.AlterErrorIntegration(s.app.fctx(FeatureReplication), client, name, integration)
}

// AlterReplicationGroupComment sets or unsets COMMENT on a replication group.
func (s *AccountService) AlterReplicationGroupComment(name, comment string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.AlterComment(s.app.fctx(FeatureReplication), client, name, comment)
}

// RenameReplicationGroup renames a replication group.
func (s *AccountService) RenameReplicationGroup(name, newName string, caseSensitive bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.Rename(s.app.fctx(FeatureReplication), client, name, newName, caseSensitive)
}

// RefreshReplicationGroup manually refreshes a secondary replication group.
func (s *AccountService) RefreshReplicationGroup(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.Refresh(s.app.fctx(FeatureReplication), client, name)
}

// SuspendReplicationGroup suspends scheduled refresh on a secondary replication group.
func (s *AccountService) SuspendReplicationGroup(name string, immediate bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.Suspend(s.app.fctx(FeatureReplication), client, name, immediate)
}

// ResumeReplicationGroup resumes scheduled refresh on a secondary replication group.
func (s *AccountService) ResumeReplicationGroup(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.Resume(s.app.fctx(FeatureReplication), client, name)
}

// DropReplicationGroup drops the named replication group.
func (s *AccountService) DropReplicationGroup(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return replicationgroup.Drop(s.app.fctx(FeatureReplication), client, name)
}

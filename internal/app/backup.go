// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/backup"
)

// ListBackupSets returns backup sets whose backed-up object matches the
// right-clicked item, optionally filtered by the backup set's name.
func (s *AccountService) ListBackupSets(scopeType, db, schema, table, nameFilter string) ([]backup.BackupSetRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return backup.ListBackupSets(s.app.fctx(FeatureBackup), client, scopeType, db, schema, table, nameFilter)
}

// CreateBackupSet creates a new backup set for a DATABASE, SCHEMA, or TABLE. When
// backupPolicy is non-blank, that policy is applied to the new set in the same
// call (so the applied name matches how CREATE stored the set's name).
func (s *AccountService) CreateBackupSet(name, nameDb, nameSchema, forType, objectFQN, db, backupPolicy string, orReplace, ifNotExists, caseSensitive bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindBackup,
		Label: "Backup set creation",
	})
	err := backup.CreateBackupSet(s.app.fctx(FeatureBackup), client, name, nameDb, nameSchema, forType, objectFQN, db, backupPolicy, orReplace, ifNotExists, caseSensitive)
	work.Finish(WorkOutcome{Err: err})
	return err
}

// DropBackupSet drops the named backup set.
func (s *AccountService) DropBackupSet(name, bsDb, bsSchema string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return backup.DropBackupSet(s.app.fctx(FeatureBackup), client, name, bsDb, bsSchema)
}

// AlterBackupSet executes ALTER BACKUP SET <fqn> <alteration>.
func (s *AccountService) AlterBackupSet(name, bsDb, bsSchema, alteration string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return backup.AlterBackupSet(s.app.fctx(FeatureBackup), client, name, bsDb, bsSchema, alteration)
}

// ListBackupPolicies runs SHOW BACKUP POLICIES and returns all visible policies.
func (s *AccountService) ListBackupPolicies() ([]backup.BackupPolicyRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return backup.ListBackupPolicies(s.app.fctx(FeatureBackup), client)
}

// CreateBackupPolicy creates a new backup policy.
func (s *AccountService) CreateBackupPolicy(name, schedule string, expireAfterDays int64, retentionLock bool, comment, tags string, orReplace, ifNotExists, caseSensitive bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return backup.CreateBackupPolicy(s.app.fctx(FeatureBackup), client, name, schedule, expireAfterDays, retentionLock, comment, tags, orReplace, ifNotExists, caseSensitive)
}

// DropBackupPolicy drops the named backup policy.
func (s *AccountService) DropBackupPolicy(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return backup.DropBackupPolicy(s.app.fctx(FeatureBackup), client, name)
}

// AlterBackupPolicy executes ALTER BACKUP POLICY <name> <alteration>.
func (s *AccountService) AlterBackupPolicy(name, alteration string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return backup.AlterBackupPolicy(s.app.fctx(FeatureBackup), client, name, alteration)
}

// ListBackups runs SHOW BACKUPS IN BACKUP SET <fqn> and returns the result.
func (s *AccountService) ListBackups(backupSetName, bsDb, bsSchema string) ([]backup.BackupRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return backup.ListBackups(s.app.fctx(FeatureBackup), client, backupSetName, bsDb, bsSchema)
}

// AddBackup triggers ALTER BACKUP SET <fqn> ADD BACKUP to create a new snapshot.
func (s *AccountService) AddBackup(backupSetName, bsDb, bsSchema string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindBackup,
		Label: "Backup",
	})
	err := backup.AddBackup(s.app.fctx(FeatureBackup), client, backupSetName, bsDb, bsSchema)
	work.Finish(WorkOutcome{Err: err})
	return err
}

// RestoreFromBackup creates a new object from a specific backup.
func (s *AccountService) RestoreFromBackup(objectType, targetName, backupSetName, bsDb, bsSchema, backupID, db string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindBackup,
		Label: "Backup restore",
	})
	err := backup.RestoreFromBackup(s.app.fctx(FeatureBackup), client, objectType, targetName, backupSetName, bsDb, bsSchema, backupID, db)
	work.Finish(WorkOutcome{Err: err})
	return err
}

// DeleteOldestBackup finds the oldest backup in the set with no legal hold and
// deletes it.
func (s *AccountService) DeleteOldestBackup(backupSetName, bsDb, bsSchema string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return backup.DeleteOldestBackup(s.app.fctx(FeatureBackup), client, backupSetName, bsDb, bsSchema)
}

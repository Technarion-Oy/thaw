// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"strings"

	"thaw/internal/apperrors"
	"thaw/internal/postgresinstance"
	"thaw/internal/snowflake"
)

// ListPostgresInstances returns rows from SHOW POSTGRES INSTANCES.
func (s *AccountService) ListPostgresInstances() ([]postgresinstance.PostgresInstanceRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return postgresinstance.List(s.app.fctx(FeatureAccountAdmin), client)
}

// DescribePostgresInstance returns property/value rows from DESCRIBE POSTGRES INSTANCE.
func (s *AccountService) DescribePostgresInstance(name string) ([]snowflake.PropertyPair, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return postgresinstance.Describe(s.app.fctx(FeatureAccountAdmin), client, name)
}

// BuildCreatePostgresInstanceSQL returns CREATE POSTGRES INSTANCE DDL for live preview.
func (s *AccountService) BuildCreatePostgresInstanceSQL(params postgresinstance.CreateParams) (string, error) {
	return postgresinstance.BuildCreateSQL(params)
}

// CreatePostgresInstance builds and executes CREATE POSTGRES INSTANCE and returns
// Snowflake's status message (which may include initial admin credentials).
func (s *AccountService) CreatePostgresInstance(params postgresinstance.CreateParams) (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	return postgresinstance.Create(s.app.fctx(FeatureAccountAdmin), client, params)
}

// AlterPostgresInstanceProperty applies a single SET/UNSET property change.
func (s *AccountService) AlterPostgresInstanceProperty(params postgresinstance.AlterPropertyParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return postgresinstance.AlterProperty(s.app.fctx(FeatureAccountAdmin), client, params)
}

// RenamePostgresInstance renames a Postgres instance.
func (s *AccountService) RenamePostgresInstance(name, newName string, caseSensitive bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return postgresinstance.Rename(s.app.fctx(FeatureAccountAdmin), client, name, newName, caseSensitive)
}

// SuspendPostgresInstance suspends the named Postgres instance.
func (s *AccountService) SuspendPostgresInstance(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return postgresinstance.Suspend(s.app.fctx(FeatureAccountAdmin), client, name)
}

// ResumePostgresInstance resumes the named Postgres instance.
func (s *AccountService) ResumePostgresInstance(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return postgresinstance.Resume(s.app.fctx(FeatureAccountAdmin), client, name)
}

// ResetPostgresInstanceAccess resets credentials for 'snowflake_admin' or
// 'application' and returns Snowflake's response message.
func (s *AccountService) ResetPostgresInstanceAccess(name, role string) (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	return postgresinstance.ResetAccess(s.app.fctx(FeatureAccountAdmin), client, name, role)
}

// AlterPostgresInstance runs a free-form ALTER POSTGRES INSTANCE <name> <clause>
// statement (used by the shared TagsRow / useObjectTags editor).
func (s *AccountService) AlterPostgresInstance(name, clause string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("Postgres instance name is required")
	}
	return client.ExecDDL(s.app.fctx(FeatureAccountAdmin),
		"ALTER POSTGRES INSTANCE "+snowflake.QuoteIdent(name)+" "+strings.TrimSpace(clause))
}

// DropPostgresInstance drops the named Postgres instance.
func (s *AccountService) DropPostgresInstance(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return postgresinstance.Drop(s.app.fctx(FeatureAccountAdmin), client, name)
}

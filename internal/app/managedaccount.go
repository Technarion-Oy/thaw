// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/managedaccount"
)

// ListManagedAccounts returns structured rows from SHOW MANAGED ACCOUNTS.
func (s *AccountService) ListManagedAccounts() ([]managedaccount.ManagedAccountRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return managedaccount.List(s.app.fctx(FeatureReplication), client)
}

// BuildCreateManagedAccountSQL returns CREATE MANAGED ACCOUNT DDL for live preview.
func (s *AccountService) BuildCreateManagedAccountSQL(params managedaccount.CreateParams) (string, error) {
	return managedaccount.BuildCreateSQL(params)
}

// CreateManagedAccount builds and executes CREATE MANAGED ACCOUNT.
func (s *AccountService) CreateManagedAccount(params managedaccount.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return managedaccount.Create(s.app.fctx(FeatureReplication), client, params)
}

// DropManagedAccount drops the named managed reader account.
func (s *AccountService) DropManagedAccount(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return managedaccount.Drop(s.app.fctx(FeatureReplication), client, name)
}

// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/sfconnection"
)

// ListSnowflakeConnections returns structured rows from SHOW CONNECTIONS.
func (s *AccountService) ListSnowflakeConnections() ([]sfconnection.ConnectionRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return sfconnection.List(s.app.fctx(FeatureReplication), client)
}

// BuildCreateSnowflakeConnectionSQL returns CREATE CONNECTION DDL for live preview.
func (s *AccountService) BuildCreateSnowflakeConnectionSQL(params sfconnection.CreateParams) (string, error) {
	return sfconnection.BuildCreateSQL(params)
}

// CreateSnowflakeConnection builds and executes CREATE CONNECTION.
func (s *AccountService) CreateSnowflakeConnection(params sfconnection.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return sfconnection.Create(s.app.fctx(FeatureReplication), client, params)
}

// EnableSnowflakeConnectionFailover enables failover to the given accounts.
func (s *AccountService) EnableSnowflakeConnectionFailover(name string, accounts []string, ignoreEditionCheck bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return sfconnection.EnableFailover(s.app.fctx(FeatureReplication), client, name, accounts, ignoreEditionCheck)
}

// DisableSnowflakeConnectionFailover disables failover for all accounts (when
// accounts is empty) or for the specified accounts.
func (s *AccountService) DisableSnowflakeConnectionFailover(name string, accounts []string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return sfconnection.DisableFailover(s.app.fctx(FeatureReplication), client, name, accounts)
}

// PromoteSnowflakeConnectionPrimary promotes a secondary connection to PRIMARY.
func (s *AccountService) PromoteSnowflakeConnectionPrimary(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return sfconnection.PromotePrimary(s.app.fctx(FeatureReplication), client, name)
}

// AlterSnowflakeConnectionComment sets or unsets COMMENT on a connection.
func (s *AccountService) AlterSnowflakeConnectionComment(name, comment string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return sfconnection.AlterComment(s.app.fctx(FeatureReplication), client, name, comment)
}

// DropSnowflakeConnection drops the named Client Redirect connection.
func (s *AccountService) DropSnowflakeConnection(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return sfconnection.Drop(s.app.fctx(FeatureReplication), client, name)
}

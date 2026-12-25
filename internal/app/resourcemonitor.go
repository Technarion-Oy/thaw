// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/resourcemonitor"
)

// ListResourceMonitors returns structured rows from SHOW RESOURCE MONITORS.
func (s *AccountService) ListResourceMonitors() ([]resourcemonitor.ResourceMonitorRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return resourcemonitor.List(s.app.fctx(FeatureWarehouses), client)
}

// BuildCreateResourceMonitorSQL returns the CREATE RESOURCE MONITOR DDL for
// live preview without executing it.
func (s *AccountService) BuildCreateResourceMonitorSQL(params resourcemonitor.CreateParams) (string, error) {
	return resourcemonitor.BuildCreateSQL(params)
}

// CreateResourceMonitor builds and executes CREATE RESOURCE MONITOR.
func (s *AccountService) CreateResourceMonitor(params resourcemonitor.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return resourcemonitor.Create(s.app.fctx(FeatureWarehouses), client, params)
}

// AlterResourceMonitor builds and executes ALTER RESOURCE MONITOR.
func (s *AccountService) AlterResourceMonitor(params resourcemonitor.AlterParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return resourcemonitor.Alter(s.app.fctx(FeatureWarehouses), client, params)
}

// DropResourceMonitor drops the named resource monitor.
func (s *AccountService) DropResourceMonitor(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return resourcemonitor.Drop(s.app.fctx(FeatureWarehouses), client, name)
}

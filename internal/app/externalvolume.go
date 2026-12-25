// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/externalvolume"
)

// ListExternalVolumesDetailed returns structured rows from SHOW EXTERNAL VOLUMES.
func (s *AccountService) ListExternalVolumesDetailed() ([]externalvolume.ExternalVolumeRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return externalvolume.List(s.app.fctx(FeatureIntegrations), client)
}

// DescribeExternalVolume runs DESCRIBE EXTERNAL VOLUME <name> and returns
// parsed properties and storage-location detail cards.
func (s *AccountService) DescribeExternalVolume(name string) (externalvolume.DescribeResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return externalvolume.DescribeResult{}, apperrors.ErrNotConnected
	}
	return externalvolume.Describe(s.app.fctx(FeatureIntegrations), client, name)
}

// BuildCreateExternalVolumeSQL returns the CREATE EXTERNAL VOLUME DDL for live
// preview without executing it.
func (s *AccountService) BuildCreateExternalVolumeSQL(params externalvolume.CreateParams) (string, error) {
	return externalvolume.BuildCreateSQL(params)
}

// CreateExternalVolume builds and executes CREATE EXTERNAL VOLUME.
func (s *AccountService) CreateExternalVolume(params externalvolume.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return externalvolume.Create(s.app.fctx(FeatureIntegrations), client, params)
}

// AlterExternalVolumeProperty updates an allow-listed property ("allowWrites"
// or "comment") on an external volume.
func (s *AccountService) AlterExternalVolumeProperty(name, property, value string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return externalvolume.AlterProperty(s.app.fctx(FeatureIntegrations), client, name, property, value)
}

// AddExternalVolumeStorageLocation adds a named storage location to an external volume.
func (s *AccountService) AddExternalVolumeStorageLocation(name string, loc externalvolume.StorageLocation) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return externalvolume.AddStorageLocation(s.app.fctx(FeatureIntegrations), client, name, loc)
}

// RemoveExternalVolumeStorageLocation removes a named storage location from an external volume.
func (s *AccountService) RemoveExternalVolumeStorageLocation(name, locationName string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return externalvolume.RemoveStorageLocation(s.app.fctx(FeatureIntegrations), client, name, locationName)
}

// VerifyExternalVolume runs SELECT SYSTEM$VERIFY_EXTERNAL_VOLUME('<name>') and
// returns structured pass/fail diagnostics.
func (s *AccountService) VerifyExternalVolume(name string) (externalvolume.VerifyResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return externalvolume.VerifyResult{}, apperrors.ErrNotConnected
	}
	return externalvolume.Verify(s.app.fctx(FeatureIntegrations), client, name)
}

// DropExternalVolume drops the named external volume.
func (s *AccountService) DropExternalVolume(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return externalvolume.Drop(s.app.fctx(FeatureIntegrations), client, name)
}

// UndropExternalVolume restores a previously dropped external volume by name.
func (s *AccountService) UndropExternalVolume(name string, caseSensitive bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return externalvolume.Undrop(s.app.fctx(FeatureIntegrations), client, name, caseSensitive)
}

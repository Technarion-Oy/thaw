// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/listing"
)

// ListListings returns provider/accessible rows from SHOW LISTINGS.
func (s *AccountService) ListListings() ([]listing.ListingRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return listing.List(s.app.fctx(FeatureApplications), client)
}

// ListAvailableListings returns consumer/marketplace rows from SHOW AVAILABLE LISTINGS.
func (s *AccountService) ListAvailableListings(filter string, limit int) ([]listing.AvailableListingRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return listing.ListAvailable(s.app.fctx(FeatureApplications), client, filter, limit)
}

// DescribeListing returns metadata and YAML manifest from DESCRIBE LISTING.
func (s *AccountService) DescribeListing(name, revision string) (listing.ListingDetail, error) {
	client := s.app.currentClient()
	if client == nil {
		return listing.ListingDetail{}, apperrors.ErrNotConnected
	}
	return listing.Describe(s.app.fctx(FeatureApplications), client, name, revision)
}

// DescribeAvailableListing returns metadata from DESCRIBE AVAILABLE LISTING.
func (s *AccountService) DescribeAvailableListing(globalName string) (listing.ListingDetail, error) {
	client := s.app.currentClient()
	if client == nil {
		return listing.ListingDetail{}, apperrors.ErrNotConnected
	}
	return listing.DescribeAvailable(s.app.fctx(FeatureApplications), client, globalName)
}

// BuildCreateListingSQL returns CREATE EXTERNAL LISTING DDL for live preview.
func (s *AccountService) BuildCreateListingSQL(params listing.CreateParams) (string, error) {
	return listing.BuildCreateSQL(params)
}

// CreateListing builds and executes CREATE EXTERNAL LISTING.
func (s *AccountService) CreateListing(params listing.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return listing.Create(s.app.fctx(FeatureApplications), client, params)
}

// AlterListingAction runs ALTER LISTING <name> { PUBLISH | UNPUBLISH | REVIEW }.
func (s *AccountService) AlterListingAction(name, action string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return listing.AlterAction(s.app.fctx(FeatureApplications), client, name, action)
}

// AlterListingComment sets the COMMENT on a listing.
func (s *AccountService) AlterListingComment(name, comment string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return listing.AlterComment(s.app.fctx(FeatureApplications), client, name, comment)
}

// RenameListing renames a listing.
func (s *AccountService) RenameListing(name, newName string, caseSensitive bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return listing.Rename(s.app.fctx(FeatureApplications), client, name, newName, caseSensitive)
}

// AlterListingManifest updates the YAML manifest on a listing via ALTER LISTING ... AS ...
func (s *AccountService) AlterListingManifest(params listing.AlterManifestParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return listing.AlterManifest(s.app.fctx(FeatureApplications), client, params)
}

// DropListing drops the named listing.
func (s *AccountService) DropListing(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return listing.Drop(s.app.fctx(FeatureApplications), client, name)
}

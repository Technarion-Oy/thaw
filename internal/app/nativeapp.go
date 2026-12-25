// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"strings"

	"thaw/internal/apperrors"
	"thaw/internal/nativeapp"
	"thaw/internal/snowflake"
)

// ListApplications returns rows from SHOW APPLICATIONS.
func (s *AccountService) ListApplications() ([]nativeapp.ApplicationRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return nativeapp.ListApplications(s.app.fctx(FeatureApplications), client)
}

// DescribeApplication returns property/value rows from DESCRIBE APPLICATION.
func (s *AccountService) DescribeApplication(name string) ([]snowflake.PropertyPair, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return nativeapp.DescribeApplication(s.app.fctx(FeatureApplications), client, name)
}

// BuildCreateApplicationSQL returns CREATE APPLICATION DDL for live preview.
func (s *AccountService) BuildCreateApplicationSQL(params nativeapp.CreateApplicationParams) (string, error) {
	return nativeapp.BuildCreateApplicationSQL(params)
}

// CreateApplication builds and executes CREATE APPLICATION.
func (s *AccountService) CreateApplication(params nativeapp.CreateApplicationParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return nativeapp.CreateApplication(s.app.fctx(FeatureApplications), client, params)
}

// AlterApplicationProperty applies a single SET/UNSET property change to an application.
func (s *AccountService) AlterApplicationProperty(name, property, value string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return nativeapp.AlterApplicationProperty(s.app.fctx(FeatureApplications), client, name, property, value)
}

// RenameApplication renames a Snowflake Native App.
func (s *AccountService) RenameApplication(name, newName string, caseSensitive bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return nativeapp.RenameApplication(s.app.fctx(FeatureApplications), client, name, newName, caseSensitive)
}

// UpgradeApplication runs ALTER APPLICATION <name> UPGRADE ...
func (s *AccountService) UpgradeApplication(params nativeapp.UpgradeApplicationParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return nativeapp.UpgradeApplication(s.app.fctx(FeatureApplications), client, params)
}

// SetApplicationPolicy attaches a FEATURE or MAINTENANCE policy to an application.
func (s *AccountService) SetApplicationPolicy(name, kind, policyName string, force bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return nativeapp.SetApplicationPolicy(s.app.fctx(FeatureApplications), client, name, kind, policyName, force)
}

// UnsetApplicationPolicy detaches a FEATURE or MAINTENANCE policy from an application.
func (s *AccountService) UnsetApplicationPolicy(name, kind string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return nativeapp.UnsetApplicationPolicy(s.app.fctx(FeatureApplications), client, name, kind)
}

// AlterApplication runs a free-form ALTER APPLICATION <name> <clause> statement
// (used by the shared TagsRow / useObjectTags editor).
func (s *AccountService) AlterApplication(name, clause string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("application name is required")
	}
	return client.ExecDDL(s.app.fctx(FeatureApplications),
		"ALTER APPLICATION "+snowflake.QuoteIdent(name)+" "+strings.TrimSpace(clause))
}

// DropApplication drops the named application.
func (s *AccountService) DropApplication(name string, cascade bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return nativeapp.DropApplication(s.app.fctx(FeatureApplications), client, name, cascade)
}

// ListApplicationPackages returns rows from SHOW APPLICATION PACKAGES.
func (s *AccountService) ListApplicationPackages() ([]nativeapp.ApplicationPackageRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return nativeapp.ListPackages(s.app.fctx(FeatureApplications), client)
}

// DescribeApplicationPackage returns property/value rows from DESCRIBE APPLICATION PACKAGE.
func (s *AccountService) DescribeApplicationPackage(name string) ([]snowflake.PropertyPair, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return nativeapp.DescribePackage(s.app.fctx(FeatureApplications), client, name)
}

// BuildCreateApplicationPackageSQL returns CREATE APPLICATION PACKAGE DDL for live preview.
func (s *AccountService) BuildCreateApplicationPackageSQL(params nativeapp.CreatePackageParams) (string, error) {
	return nativeapp.BuildCreatePackageSQL(params)
}

// CreateApplicationPackage builds and executes CREATE APPLICATION PACKAGE.
func (s *AccountService) CreateApplicationPackage(params nativeapp.CreatePackageParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return nativeapp.CreatePackage(s.app.fctx(FeatureApplications), client, params)
}

// AlterApplicationPackageProperty applies a single SET/UNSET property change to an application package.
func (s *AccountService) AlterApplicationPackageProperty(name, property, value string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return nativeapp.AlterPackageProperty(s.app.fctx(FeatureApplications), client, name, property, value)
}

// AlterApplicationPackage runs a free-form ALTER APPLICATION PACKAGE <name> <clause>
// statement (used by the shared TagsRow / useObjectTags editor).
func (s *AccountService) AlterApplicationPackage(name, clause string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("application package name is required")
	}
	return client.ExecDDL(s.app.fctx(FeatureApplications),
		"ALTER APPLICATION PACKAGE "+snowflake.QuoteIdent(name)+" "+strings.TrimSpace(clause))
}

// DropApplicationPackage drops the named application package.
func (s *AccountService) DropApplicationPackage(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return nativeapp.DropPackage(s.app.fctx(FeatureApplications), client, name)
}

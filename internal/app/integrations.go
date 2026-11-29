// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"thaw/internal/apperrors"
	"thaw/internal/integrations"
	"thaw/internal/snowflake"
	"time"
)

// ListSecurityIntegrations returns all security integrations.
func (s *AccountService) ListSecurityIntegrations() ([]snowflake.SecurityIntegration, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListSecurityIntegrations(s.app.fctx(FeatureIntegrations))
}

// ListApiIntegrations returns all API integrations visible to the current role.
func (s *AccountService) ListApiIntegrations() ([]snowflake.ApiIntegration, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListApiIntegrations(s.app.fctx(FeatureIntegrations))
}

// ListSecretsInAccount returns all secrets visible to the current role across the account.
func (s *AccountService) ListSecretsInAccount() ([]snowflake.AccountSecret, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListSecretsInAccount(s.app.fctx(FeatureIntegrations))
}

// ListExternalAccessIntegrations returns all EXTERNAL ACCESS integrations.
func (s *AccountService) ListExternalAccessIntegrations() ([]snowflake.IntegrationRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListIntegrations(s.app.fctx(FeatureIntegrations), "EXTERNAL ACCESS")
}

// ListNotificationIntegrations returns the names of all notification integrations.
func (s *AccountService) ListNotificationIntegrations() ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListNotificationIntegrations(s.app.fctx(FeatureIntegrations))
}

// ListExternalVolumes returns the names of all external volumes visible to the current role.
func (s *AccountService) ListExternalVolumes() ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListExternalVolumes(s.app.fctx(FeatureIntegrations))
}

// ListIntegrations runs SHOW <kind> INTEGRATIONS and returns structured rows.
// kind may be "STORAGE", "API", "CATALOG", "EXTERNAL ACCESS", "NOTIFICATION", or "SECURITY".
func (s *AccountService) ListIntegrations(kind string) ([]snowflake.IntegrationRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListIntegrations(s.app.fctx(FeatureIntegrations), kind)
}

// DescribeIntegration runs DESCRIBE INTEGRATION for the named integration and
// returns its rows (property, type, value, default) annotated with the edit
// hints for the given kind — which rows are editable, with which editor — from
// the integrations allow-list. Backs the Integration Properties modal.
func (s *AccountService) DescribeIntegration(kind, name string) ([]integrations.Property, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	res, err := client.Execute(s.app.fctx(FeatureIntegrations), "DESCRIBE INTEGRATION "+snowflake.QuoteIdent(name))
	if err != nil {
		return nil, err
	}
	toString := func(v interface{}) string {
		if v == nil {
			return ""
		}
		switch t := v.(type) {
		case []byte:
			return string(t)
		case string:
			return t
		case time.Time:
			return t.Format(time.RFC3339)
		default:
			return fmt.Sprintf("%v", t)
		}
	}
	// DESCRIBE INTEGRATION returns rows of (property, property_type, property_value, property_default).
	rows := make([]integrations.Property, 0, len(res.Rows))
	for _, row := range res.Rows {
		if len(row) < 3 || toString(row[0]) == "" {
			continue
		}
		p := integrations.Property{Name: toString(row[0]), Type: toString(row[1]), Value: toString(row[2])}
		if len(row) > 3 {
			p.Default = toString(row[3])
		}
		rows = append(rows, p)
	}
	return integrations.AnnotateProperties(kind, rows), nil
}

// AlterIntegrationProperty sets (or, for an empty value, unsets) one property
// of an integration via ALTER <kind> INTEGRATION. Only properties in the
// integrations allow-list are accepted.
func (s *AccountService) AlterIntegrationProperty(kind, name, property, value string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	sql, err := integrations.BuildAlterIntegrationPropertySQL(kind, name, property, value)
	if err != nil {
		return err
	}
	return client.ExecDDL(s.app.fctx(FeatureIntegrations), sql)
}

// AlterIntegration runs ALTER <kind> INTEGRATION <name> <clause>. clause is
// everything after the name — used for `SET TAG …` / `UNSET TAG …` by the
// Properties modal's tag editor (like AlterWarehouse). The caller is
// responsible for quoting inside the clause.
func (s *AccountService) AlterIntegration(kind, name, clause string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	k, err := integrations.NormalizeKind(kind)
	if err != nil {
		return err
	}
	return client.ExecDDL(s.app.fctx(FeatureIntegrations),
		fmt.Sprintf("ALTER %s INTEGRATION %s %s", k, snowflake.QuoteIdent(name), clause))
}

// DropIntegration drops the named integration.
func (s *AccountService) DropIntegration(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return client.DropIntegration(s.app.fctx(FeatureIntegrations), name)
}

// CreateStorageIntegration builds and executes a CREATE STORAGE INTEGRATION DDL.
func (s *AccountService) CreateStorageIntegration(params integrations.StorageIntegrationParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	sql, err := integrations.BuildStorageIntegrationSQL(params)
	if err != nil {
		return err
	}
	return client.ExecDDL(s.app.fctx(FeatureIntegrations), sql)
}

// CreateApiIntegration builds and executes a CREATE API INTEGRATION DDL.
func (s *AccountService) CreateApiIntegration(params integrations.ApiIntegrationParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	sql, err := integrations.BuildApiIntegrationSQL(params)
	if err != nil {
		return err
	}
	return client.ExecDDL(s.app.fctx(FeatureIntegrations), sql)
}

// CreateCatalogIntegration builds and executes a CREATE CATALOG INTEGRATION DDL.
func (s *AccountService) CreateCatalogIntegration(params integrations.CatalogIntegrationParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	sql, err := integrations.BuildCatalogIntegrationSQL(params)
	if err != nil {
		return err
	}
	return client.ExecDDL(s.app.fctx(FeatureIntegrations), sql)
}

// CreateExternalAccessIntegration builds and executes a CREATE EXTERNAL ACCESS INTEGRATION DDL.
func (s *AccountService) CreateExternalAccessIntegration(params integrations.ExternalAccessIntegrationParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	sql, err := integrations.BuildExternalAccessIntegrationSQL(params)
	if err != nil {
		return err
	}
	return client.ExecDDL(s.app.fctx(FeatureIntegrations), sql)
}

// CreateNotificationIntegration builds and executes a CREATE NOTIFICATION INTEGRATION DDL.
func (s *AccountService) CreateNotificationIntegration(params integrations.NotificationIntegrationParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	sql, err := integrations.BuildNotificationIntegrationSQL(params)
	if err != nil {
		return err
	}
	return client.ExecDDL(s.app.fctx(FeatureIntegrations), sql)
}

// CreateSecurityIntegration builds and executes a CREATE SECURITY INTEGRATION DDL.
func (s *AccountService) CreateSecurityIntegration(params integrations.SecurityIntegrationParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	sql, err := integrations.BuildSecurityIntegrationSQL(params)
	if err != nil {
		return err
	}
	return client.ExecDDL(s.app.fctx(FeatureIntegrations), sql)
}

// BuildApiIntegrationPreviewSQL returns the DDL that would be executed for the
// given API integration parameters, without executing it. Used for live SQL preview.
func (s *AccountService) BuildApiIntegrationPreviewSQL(params integrations.ApiIntegrationParams) (string, error) {
	return integrations.BuildApiIntegrationSQL(params)
}

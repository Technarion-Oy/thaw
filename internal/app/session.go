// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"fmt"

	"thaw/internal/apperrors"
	"thaw/internal/logger"
	"thaw/internal/snowflake"
)

// GetClientVersionInfo returns Snowflake's supported / recommended client &
// driver versions by running SELECT SYSTEM$CLIENT_VERSION_INFO(). General
// account-level info exposed for reuse — any feature needing client version data
// (e.g. the authentication-policy CLIENT_POLICY editor) can call it.
func (s *ConnectionService) GetClientVersionInfo() ([]snowflake.ClientVersionInfo, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetClientVersionInfo(s.app.fctx(FeatureSessionSetup))
}

// GetSessionContext returns the currently active role, warehouse, database and
// schema for the given tab's isolated session.
// Fast path: if the tab session hasn't been created yet but the shared client
// is available (i.e. immediately after Connect()), use client to avoid
// triggering a full NewClient re-login just to read session variables.
func (s *ConnectionService) GetSessionContext(tabId string) (snowflake.SessionContext, error) {
	if _, ok := s.app.tabSessions.Load(tabId); !ok {
		// Return cached context from an evicted session if available.
		if val, ok := s.app.evictedContexts.Load(tabId); ok {
			return val.(snowflake.SessionContext), nil
		}
		if client := s.app.currentClient(); client != nil {
			return client.GetSessionContext(s.app.fctx(FeatureSessionSetup))
		}
		return snowflake.SessionContext{}, apperrors.ErrNotConnected
	}
	ts, err := s.app.getOrInitTabSession(tabId)
	if err != nil {
		return snowflake.SessionContext{}, err
	}
	ts.inUse.Add(1)
	defer ts.inUse.Add(-1)
	return ts.client.GetSessionContext(s.app.fctx(FeatureSessionSetup))
}

// GetTabSessionID returns the Snowflake session ID for the given tab.
// Returns an empty string (no error) when the tab has no active session.
func (s *ConnectionService) GetTabSessionID(tabId string) (string, error) {
	val, ok := s.app.tabSessions.Load(tabId)
	if !ok {
		return "", nil
	}
	ts := val.(*tabSession)
	ts.inUse.Add(1)
	defer ts.inUse.Add(-1)
	return ts.client.GetSessionID(s.app.fctx(FeatureSessionSetup))
}

// GetQuotedIdentifiersIgnoreCase returns true when the current session's
// QUOTED_IDENTIFIERS_IGNORE_CASE parameter is TRUE, meaning Snowflake treats
// quoted identifiers as case-insensitive (double-quoting does not preserve
// case). The frontend uses this to warn users when creating objects.
func (s *ConnectionService) GetQuotedIdentifiersIgnoreCase() (bool, error) {
	client := s.app.currentClient()
	if client == nil {
		return false, apperrors.ErrNotConnected
	}
	return client.GetQuotedIdentifiersIgnoreCase(s.app.fctx(FeatureSessionSetup))
}

// ListRoles returns all roles visible to the current role (SHOW ROLES).
// Used for informational displays and user-management role pickers.
func (s *ConnectionService) ListRoles() ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListRoles(s.app.fctx(FeatureSessionSetup))
}

// ListAvailableRoles returns only the roles the current user can switch to
// (CURRENT_AVAILABLE_ROLES). Used for the role-selection toolbar dropdown.
func (s *ConnectionService) ListAvailableRoles() ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListAvailableRoles(s.app.fctx(FeatureSessionSetup))
}

// ListWarehouses returns all warehouses visible to the current role.
func (s *ConnectionService) ListWarehouses() ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListWarehouses(s.app.fctx(FeatureSessionSetup))
}

// ListComputePools returns all compute pools visible to the current role. Used
// by the Create Service modal to populate the compute-pool picker.
func (s *ConnectionService) ListComputePools() ([]string, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.ListComputePools(s.app.fctx(FeatureSessionSetup))
}

// UseRole switches the given tab's isolated session to the specified role.
func (s *ConnectionService) UseRole(tabId string, role string) error {
	ts, err := s.app.getOrInitTabSession(tabId)
	if err != nil {
		return err
	}
	ts.inUse.Add(1)
	defer ts.inUse.Add(-1)
	return ts.client.UseRole(s.app.fctx(FeatureSessionSetup), role)
}

// UseWarehouse switches the active warehouse. When the shared client has no
// active warehouse (e.g. the user connected without a default warehouse, or a
// previous warehouse was dropped and hit 000606), or when tabId is empty, the
// choice is applied to the shared client, persisted on connectParams for future
// tab sessions, and synced to any open tab session that has no warehouse (plus
// tabId if already initialized). Otherwise it switches only tabId's isolated
// session, preserving per-tab warehouse isolation.
func (s *ConnectionService) UseWarehouse(tabId string, warehouse string) error {
	shared := s.app.currentClient()
	if shared == nil {
		return apperrors.ErrNotConnected
	}
	ctx := s.app.fctx(FeatureSessionSetup)
	sharedEmpty := shared.GetCachedSessionContext().Warehouse == ""

	if tabId == "" || sharedEmpty {
		if err := shared.UseWarehouse(ctx, warehouse); err != nil {
			return err
		}
		s.app.setDefaultWarehouse(warehouse)
		return s.syncEmptyTabWarehouses(ctx, tabId, warehouse)
	}

	ts, err := s.app.getOrInitTabSession(tabId)
	if err != nil {
		return err
	}
	ts.inUse.Add(1)
	defer ts.inUse.Add(-1)
	return ts.client.UseWarehouse(ctx, warehouse)
}

// syncEmptyTabWarehouses applies warehouse to any already-open non-shared tab
// session that currently has no active warehouse (or matches targetTabId), and
// updates evicted contexts that lacked a warehouse so restoring them inherits
// the new default. Errors on targetTabId are returned; background tabs are
// updated best-effort so a tab switched to a different role never blocks
// recovery.
func (s *ConnectionService) syncEmptyTabWarehouses(ctx context.Context, targetTabId, warehouse string) error {
	var targetErr error
	s.app.tabSessions.Range(func(key, val any) bool {
		tid := key.(string)
		ts := val.(*tabSession)
		if ts.shared || ts.client == nil {
			return true
		}
		if isTabSessionRunning(ts) {
			if tid == targetTabId {
				targetErr = fmt.Errorf("cannot switch warehouse while a query is running in this tab")
			}
			return true
		}
		if tid != targetTabId && ts.client.GetCachedSessionContext().Warehouse != "" {
			return true
		}
		ts.inUse.Add(1)
		err := ts.client.UseWarehouse(ctx, warehouse)
		ts.inUse.Add(-1)
		if err != nil {
			if tid == targetTabId {
				targetErr = err
			} else {
				logger.L.Debug("syncEmptyTabWarehouses: failed to sync tab warehouse", "tabId", tid, "warehouse", warehouse, "err", err)
			}
		}
		return true
	})

	s.app.evictedContexts.Range(func(key, val any) bool {
		tid := key.(string)
		sctx := val.(snowflake.SessionContext)
		if tid == targetTabId || sctx.Warehouse == "" {
			sctx.Warehouse = warehouse
			s.app.evictedContexts.Store(tid, sctx)
		}
		return true
	})

	return targetErr
}

// UseDatabase switches the given tab's isolated session to the specified database.
func (s *ConnectionService) UseDatabase(tabId string, database string) error {
	ts, err := s.app.getOrInitTabSession(tabId)
	if err != nil {
		return err
	}
	ts.inUse.Add(1)
	defer ts.inUse.Add(-1)
	return ts.client.UseDatabase(s.app.fctx(FeatureSessionSetup), database)
}

// UseSchema switches the given tab's isolated session to the specified schema.
func (s *ConnectionService) UseSchema(tabId string, schema string) error {
	ts, err := s.app.getOrInitTabSession(tabId)
	if err != nil {
		return err
	}
	ts.inUse.Add(1)
	defer ts.inUse.Add(-1)
	return ts.client.UseSchema(s.app.fctx(FeatureSessionSetup), schema)
}

// GetCurrentRegion returns the result of SELECT CURRENT_REGION(), which
// encodes both the cloud provider and the deployment region, e.g.
// "AWS_US_EAST_1", "AZURE_EASTUS2", or "GCP_US_CENTRAL1".
func (s *ConnectionService) GetCurrentRegion() (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	qr, err := client.Execute(s.app.fctx(FeatureSessionSetup), `SELECT CURRENT_REGION()`)
	if err != nil {
		return "", err
	}
	if len(qr.Rows) > 0 && len(qr.Rows[0]) > 0 && qr.Rows[0][0] != nil {
		return fmt.Sprint(qr.Rows[0][0]), nil
	}
	return "", nil
}

// GetSnowsightURL returns the Snowsight URL for the current account in the
// canonical new-style form https://app.snowflake.com/<org>/<account> using
// CURRENT_ORGANIZATION_NAME() and CURRENT_ACCOUNT_NAME(). The older
// https://<org>-<account>.snowflakecomputing.com host simply redirects here, so
// emitting the new form directly avoids the redirect hop and yields URLs that
// concatenate cleanly with Snowsight route fragments (e.g. the Streamlit
// deep-link "/#/streamlit-apps/<DB>.<SCHEMA>.<NAME>"). No trailing slash is
// appended so callers can suffix a "/#/…" fragment without doubling the slash.
func (s *ConnectionService) GetSnowsightURL() (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	qr, err := client.Execute(s.app.fctx(FeatureSessionSetup), `SELECT 'https://app.snowflake.com/' || LOWER(CURRENT_ORGANIZATION_NAME()) || '/' || LOWER(CURRENT_ACCOUNT_NAME())`)
	if err != nil {
		return "", err
	}
	if len(qr.Rows) > 0 && len(qr.Rows[0]) > 0 && qr.Rows[0][0] != nil {
		return fmt.Sprint(qr.Rows[0][0]), nil
	}
	return "", nil
}

// GetCurrentUser returns the result of SELECT CURRENT_USER(), which reflects
// the canonical Snowflake username exactly as stored (preserving case). Cached
// for the connection's lifetime — the user is constant, so repeated callers
// (e.g. each Query Activity modal open) don't re-run the round-trip.
func (s *ConnectionService) GetCurrentUser() (string, error) {
	client := s.app.currentClient()
	if client == nil {
		return "", apperrors.ErrNotConnected
	}
	return client.GetCurrentUserCached(s.app.fctx(FeatureSessionSetup))
}

// GetSessionParameters returns the current session parameters from SHOW PARAMETERS IN SESSION.
func (s *ConnectionService) GetSessionParameters() ([]snowflake.SessionParam, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetSessionParameters(s.app.fctx(FeatureSessionSetup))
}

// GetAccountParameters returns the account-level parameters from
// SHOW PARAMETERS IN ACCOUNT. Read-only: altering account parameters requires
// ACCOUNTADMIN and ALTER ACCOUNT SET. Unprivileged roles may see limited or no
// rows, which the frontend renders gracefully.
func (s *ConnectionService) GetAccountParameters() ([]snowflake.SessionParam, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetAccountParameters(s.app.fctx(FeatureSessionSetup))
}

// GetSessionVariables returns the current session variables from SHOW VARIABLES.
func (s *ConnectionService) GetSessionVariables() ([]snowflake.SessionVar, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.GetSessionVariables(s.app.fctx(FeatureSessionSetup))
}

// SetAccountParameter applies ALTER ACCOUNT SET key = value for the given
// parameter. Requires the ACCOUNTADMIN role (or a role with the MANAGE
// ACCOUNT-level privilege); Snowflake returns a privilege error otherwise,
// which the frontend surfaces via message.error.
func (s *ConnectionService) SetAccountParameter(name, value, paramType string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	valExpr := snowflake.QuoteSessionParamValue(value, paramType)
	_, err := client.Execute(s.app.fctx(FeatureSessionSetup), "ALTER ACCOUNT SET "+name+" = "+valExpr)
	return err
}

// SetSessionParameter applies ALTER SESSION SET key = value for the given parameter.
func (s *ConnectionService) SetSessionParameter(name, value, paramType string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	valExpr := snowflake.QuoteSessionParamValue(value, paramType)
	_, err := client.Execute(s.app.fctx(FeatureSessionSetup), "ALTER SESSION SET "+name+" = "+valExpr)
	return err
}

// SetSessionVariable applies SET name = value for the given session variable.
func (s *ConnectionService) SetSessionVariable(name, value, varType string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	valExpr := snowflake.QuoteSessionParamValue(value, varType)
	_, err := client.Execute(s.app.fctx(FeatureSessionSetup), "SET "+name+" = "+valExpr)
	return err
}

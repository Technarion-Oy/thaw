// SPDX-License-Identifier: GPL-3.0-or-later

package snowflake

import (
	"context"
	"strings"
)

// AccountIdentity identifies the currently connected Snowflake account, used
// to distinguish local rows from remote-account rows in organization-wide
// SHOW commands (SHOW FAILOVER GROUPS, SHOW REPLICATION GROUPS, SHOW CONNECTIONS).
type AccountIdentity struct {
	OrganizationName string `json:"organizationName"`
	AccountName      string `json:"accountName"`
	AccountLocator   string `json:"accountLocator"`
}

// MatchesRow reports whether a SHOW row's organization/account metadata matches
// this connected account. Fails closed (returns false) when identity metadata
// is unavailable so callers never treat an unknown row as locally mutable.
func (id AccountIdentity) MatchesRow(org, accountName, accountLocator string) bool {
	idOrg := strings.TrimSpace(id.OrganizationName)
	idAcct := strings.TrimSpace(id.AccountName)
	idLoc := strings.TrimSpace(id.AccountLocator)
	rowOrg := strings.TrimSpace(org)
	rowAcct := strings.TrimSpace(accountName)
	rowLoc := strings.TrimSpace(accountLocator)

	if idOrg != "" && rowOrg != "" && !strings.EqualFold(idOrg, rowOrg) {
		return false
	}
	if idLoc != "" && rowLoc != "" {
		return strings.EqualFold(idLoc, rowLoc)
	}
	if idAcct != "" && rowAcct != "" {
		return strings.EqualFold(idAcct, rowAcct)
	}
	return false
}

// CurrentAccountIdentity queries CURRENT_ORGANIZATION_NAME(),
// CURRENT_ACCOUNT_NAME(), and CURRENT_ACCOUNT() for the connected session.
func (c *Client) CurrentAccountIdentity(ctx context.Context) (AccountIdentity, error) {
	res, err := c.Execute(ctx, "SELECT CURRENT_ORGANIZATION_NAME(), CURRENT_ACCOUNT_NAME(), CURRENT_ACCOUNT()")
	if err != nil {
		return AccountIdentity{}, err
	}
	if res == nil || len(res.Rows) == 0 {
		return AccountIdentity{}, nil
	}
	row := res.Rows[0]
	return AccountIdentity{
		OrganizationName: Cell(row, 0),
		AccountName:      Cell(row, 1),
		AccountLocator:   Cell(row, 2),
	}, nil
}

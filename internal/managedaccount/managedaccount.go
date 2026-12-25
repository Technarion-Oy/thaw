// SPDX-License-Identifier: GPL-3.0-or-later

package managedaccount

import (
	"context"
	"fmt"
	"strings"

	"thaw/internal/snowflake"
)

// ManagedAccountRow holds one row from SHOW MANAGED ACCOUNTS.
type ManagedAccountRow struct {
	AccountName       string `json:"accountName"`
	Cloud             string `json:"cloud"`
	Region            string `json:"region"`
	AccountLocator    string `json:"accountLocator"`
	CreatedOn         string `json:"createdOn"`
	AccountURL        string `json:"accountUrl"`
	AccountLocatorURL string `json:"accountLocatorUrl"`
	Comment           string `json:"comment"`
	IsReader          bool   `json:"isReader"`
}

// CreateParams holds parameters for CREATE MANAGED ACCOUNT … TYPE = READER.
type CreateParams struct {
	Name          string `json:"name"`
	CaseSensitive bool   `json:"caseSensitive"`
	AdminName     string `json:"adminName"`
	AdminPassword string `json:"adminPassword"`
	Comment       string `json:"comment"`
}

// BuildCreateSQL builds CREATE MANAGED ACCOUNT <name> ADMIN_NAME = ...,
// ADMIN_PASSWORD = ..., TYPE = READER [, COMMENT = '...'].
func BuildCreateSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("managed account name is required")
	}
	adminName := strings.TrimSpace(p.AdminName)
	if adminName == "" {
		return "", fmt.Errorf("admin name is required")
	}
	if p.AdminPassword == "" {
		return "", fmt.Errorf("admin password is required")
	}

	var b strings.Builder
	b.WriteString("CREATE MANAGED ACCOUNT ")
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))
	b.WriteString("\n  ADMIN_NAME = ")
	b.WriteString(snowflake.QuoteTextLit(adminName))
	b.WriteString(",\n  ADMIN_PASSWORD = ")
	b.WriteString(snowflake.QuoteTextLit(p.AdminPassword))
	b.WriteString(",\n  TYPE = READER")
	if comment := strings.TrimSpace(p.Comment); comment != "" {
		b.WriteString(",\n  COMMENT = ")
		b.WriteString(snowflake.QuoteTextLit(comment))
	}
	return b.String(), nil
}

// BuildDropSQL builds DROP MANAGED ACCOUNT <name>.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("managed account name is required")
	}
	return fmt.Sprintf("DROP MANAGED ACCOUNT %s", snowflake.QuoteIdent(n)), nil
}

// ParseShowResult parses SHOW MANAGED ACCOUNTS rows, accepting both the modern
// column names (account_name, account_locator, account_url) and legacy aliases
// (name, locator, url).
func ParseShowResult(res *snowflake.QueryResult) []ManagedAccountRow {
	if res == nil || len(res.Rows) == 0 {
		return []ManagedAccountRow{}
	}
	nameIdx := snowflake.ColIdx(res.Columns, "account_name", "name")
	cloudIdx := snowflake.ColIdx(res.Columns, "cloud")
	regionIdx := snowflake.ColIdx(res.Columns, "region")
	locatorIdx := snowflake.ColIdx(res.Columns, "account_locator", "locator")
	createdIdx := snowflake.ColIdx(res.Columns, "created_on")
	urlIdx := snowflake.ColIdx(res.Columns, "account_url", "url")
	locURLIdx := snowflake.ColIdx(res.Columns, "account_locator_url")
	commentIdx := snowflake.ColIdx(res.Columns, "comment")
	isReaderIdx := snowflake.ColIdx(res.Columns, "is_reader")

	out := make([]ManagedAccountRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, nameIdx)
		if name == "" {
			continue
		}
		isReader := true
		if isReaderIdx >= 0 && isReaderIdx < len(row) {
			isReader = snowflake.CellBool(row[isReaderIdx])
		}
		out = append(out, ManagedAccountRow{
			AccountName:       name,
			Cloud:             snowflake.Cell(row, cloudIdx),
			Region:            snowflake.Cell(row, regionIdx),
			AccountLocator:    snowflake.Cell(row, locatorIdx),
			CreatedOn:         snowflake.Cell(row, createdIdx),
			AccountURL:        snowflake.Cell(row, urlIdx),
			AccountLocatorURL: snowflake.Cell(row, locURLIdx),
			Comment:           snowflake.Cell(row, commentIdx),
			IsReader:          isReader,
		})
	}
	return out
}

// ── Live execution helpers ────────────────────────────────────────────────────

// List runs SHOW MANAGED ACCOUNTS and returns structured rows.
func List(ctx context.Context, client *snowflake.Client) ([]ManagedAccountRow, error) {
	res, err := client.Execute(ctx, "SHOW MANAGED ACCOUNTS")
	if err != nil {
		return nil, err
	}
	return ParseShowResult(res), nil
}

// Create builds and executes CREATE MANAGED ACCOUNT.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) error {
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Drop runs DROP MANAGED ACCOUNT <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

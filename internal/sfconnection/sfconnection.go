// SPDX-License-Identifier: GPL-3.0-or-later

package sfconnection

import (
	"context"
	"fmt"
	"strings"

	"thaw/internal/snowflake"
)

// ConnectionRow holds one row from SHOW CONNECTIONS.
type ConnectionRow struct {
	RegionGroup               string   `json:"regionGroup"`
	SnowflakeRegion           string   `json:"snowflakeRegion"`
	CreatedOn                 string   `json:"createdOn"`
	AccountName               string   `json:"accountName"`
	Name                      string   `json:"name"`
	ConnectionURL             string   `json:"connectionUrl"`
	IsPrimary                 bool     `json:"isPrimary"`
	Primary                   string   `json:"primary"`
	FailoverAllowedToAccounts []string `json:"failoverAllowedToAccounts"`
	OrganizationName          string   `json:"organizationName"`
	AccountLocator            string   `json:"accountLocator"`
	Comment                   string   `json:"comment"`
	IsLocal                   bool     `json:"isLocal"`
}

// CreateParams holds parameters for CREATE CONNECTION (primary or replica).
type CreateParams struct {
	Name          string `json:"name"`
	IfNotExists   bool   `json:"ifNotExists"`
	CaseSensitive bool   `json:"caseSensitive"`
	AsReplica     bool   `json:"asReplica"`
	ReplicaOf     string `json:"replicaOf"`
	Comment       string `json:"comment"`
}

func renderAccountList(accounts []string) ([]string, error) {
	cleaned := snowflake.CleanList(accounts)
	if len(cleaned) == 0 {
		return nil, fmt.Errorf("at least one target account (org.account) is required")
	}
	out := make([]string, 0, len(cleaned))
	for _, a := range cleaned {
		rendered, err := snowflake.RenderQualifiedName("account", a, 2)
		if err != nil {
			return nil, err
		}
		out = append(out, rendered)
	}
	return out, nil
}

func renderReplicaSource(ref string) (string, error) {
	parts, err := snowflake.SplitQualifiedName(ref, 3)
	if err != nil || len(parts) != 3 {
		return "", fmt.Errorf("replica source must be in <org_name>.<source_account_name>.<connection_name> format")
	}
	rendered := make([]string, len(parts))
	for i, p := range parts {
		if p.Quoted {
			rendered[i] = snowflake.QuoteIdent(p.Text)
		} else {
			rendered[i] = snowflake.QuoteOrBare(p.Text, false)
		}
	}
	return strings.Join(rendered, "."), nil
}

// BuildCreateSQL builds CREATE CONNECTION [IF NOT EXISTS] <name>
// [AS REPLICA OF <org>.<account>.<name>] [COMMENT = '...'].
func BuildCreateSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("connection name is required")
	}
	var b strings.Builder
	b.WriteString("CREATE CONNECTION ")
	if p.IfNotExists {
		b.WriteString("IF NOT EXISTS ")
	}
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))
	if p.AsReplica {
		src, err := renderReplicaSource(p.ReplicaOf)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  AS REPLICA OF ")
		b.WriteString(src)
	}
	if comment := strings.TrimSpace(p.Comment); comment != "" {
		b.WriteString(snowflake.CommentClause(comment))
	}
	return b.String(), nil
}

// BuildEnableFailoverSQL builds ALTER CONNECTION <name> ENABLE FAILOVER TO
// ACCOUNTS <org>.<acct>, ... [IGNORE EDITION CHECK].
func BuildEnableFailoverSQL(name string, accounts []string, ignoreEditionCheck bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("connection name is required")
	}
	accts, err := renderAccountList(accounts)
	if err != nil {
		return "", err
	}
	sql := fmt.Sprintf("ALTER CONNECTION %s ENABLE FAILOVER TO ACCOUNTS %s",
		snowflake.QuoteIdent(n), strings.Join(accts, ", "))
	if ignoreEditionCheck {
		sql += " IGNORE EDITION CHECK"
	}
	return sql, nil
}

// BuildDisableFailoverSQL builds ALTER CONNECTION <name> DISABLE FAILOVER
// [TO ACCOUNTS <org>.<acct>, ...]. When accounts is empty, disables failover
// to all accounts.
func BuildDisableFailoverSQL(name string, accounts []string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("connection name is required")
	}
	if !snowflake.HasNonBlankToken(accounts) {
		return fmt.Sprintf("ALTER CONNECTION %s DISABLE FAILOVER", snowflake.QuoteIdent(n)), nil
	}
	accts, err := renderAccountList(accounts)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ALTER CONNECTION %s DISABLE FAILOVER TO ACCOUNTS %s",
		snowflake.QuoteIdent(n), strings.Join(accts, ", ")), nil
}

// BuildPromotePrimarySQL builds ALTER CONNECTION <name> PRIMARY.
func BuildPromotePrimarySQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("connection name is required")
	}
	return fmt.Sprintf("ALTER CONNECTION %s PRIMARY", snowflake.QuoteIdent(n)), nil
}

// BuildAlterCommentSQL builds SET/UNSET COMMENT on a connection.
func BuildAlterCommentSQL(name, comment string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("connection name is required")
	}
	if comment == "" {
		return fmt.Sprintf("ALTER CONNECTION %s UNSET COMMENT", snowflake.QuoteIdent(n)), nil
	}
	return fmt.Sprintf("ALTER CONNECTION %s SET COMMENT = %s",
		snowflake.QuoteIdent(n), snowflake.QuoteTextLit(comment)), nil
}

// BuildDropSQL builds DROP CONNECTION <name>.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("connection name is required")
	}
	return fmt.Sprintf("DROP CONNECTION %s", snowflake.QuoteIdent(n)), nil
}

func parseListCell(raw string) []string {
	parsed := snowflake.ParseSqlListVerbatim(raw)
	if len(parsed) == 0 {
		return []string{}
	}
	return parsed
}

// ParseShowResult parses SHOW CONNECTIONS rows.
func ParseShowResult(res *snowflake.QueryResult) []ConnectionRow {
	if res == nil || len(res.Rows) == 0 {
		return []ConnectionRow{}
	}
	regionGroupIdx := snowflake.ColIdx(res.Columns, "region_group")
	sfRegionIdx := snowflake.ColIdx(res.Columns, "snowflake_region")
	createdIdx := snowflake.ColIdx(res.Columns, "created_on")
	accountIdx := snowflake.ColIdx(res.Columns, "account_name")
	nameIdx := snowflake.ColIdx(res.Columns, "name")
	urlIdx := snowflake.ColIdx(res.Columns, "connection_url")
	isPrimaryIdx := snowflake.ColIdx(res.Columns, "is_primary")
	primaryIdx := snowflake.ColIdx(res.Columns, "primary")
	failoverIdx := snowflake.ColIdx(res.Columns, "failover_allowed_to_accounts")
	orgIdx := snowflake.ColIdx(res.Columns, "organization_name")
	locatorIdx := snowflake.ColIdx(res.Columns, "account_locator")
	commentIdx := snowflake.ColIdx(res.Columns, "comment")

	out := make([]ConnectionRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, nameIdx)
		if name == "" {
			continue
		}
		var isPrimary bool
		if isPrimaryIdx >= 0 && isPrimaryIdx < len(row) {
			isPrimary = snowflake.CellBool(row[isPrimaryIdx])
		}
		out = append(out, ConnectionRow{
			RegionGroup:               snowflake.Cell(row, regionGroupIdx),
			SnowflakeRegion:           snowflake.Cell(row, sfRegionIdx),
			CreatedOn:                 snowflake.Cell(row, createdIdx),
			AccountName:               snowflake.Cell(row, accountIdx),
			Name:                      name,
			ConnectionURL:             snowflake.Cell(row, urlIdx),
			IsPrimary:                 isPrimary,
			Primary:                   snowflake.Cell(row, primaryIdx),
			FailoverAllowedToAccounts: parseListCell(snowflake.Cell(row, failoverIdx)),
			OrganizationName:          snowflake.Cell(row, orgIdx),
			AccountLocator:            snowflake.Cell(row, locatorIdx),
			Comment:                   snowflake.Cell(row, commentIdx),
		})
	}
	return out
}

// MarkLocalRows sets IsLocal on each row by matching against the connected
// account's identity. Fails closed (IsLocal = false) when id is empty.
func MarkLocalRows(rows []ConnectionRow, id snowflake.AccountIdentity) []ConnectionRow {
	for i := range rows {
		rows[i].IsLocal = id.MatchesRow(rows[i].OrganizationName, rows[i].AccountName, rows[i].AccountLocator)
	}
	return rows
}

// ── Live execution helpers ────────────────────────────────────────────────────

// List runs SHOW CONNECTIONS and marks rows belonging to the connected account
// via CurrentAccountIdentity (failing closed if identity lookup fails).
func List(ctx context.Context, client *snowflake.Client) ([]ConnectionRow, error) {
	res, err := client.Execute(ctx, "SHOW CONNECTIONS")
	if err != nil {
		return nil, err
	}
	rows := ParseShowResult(res)
	if id, idErr := client.CurrentAccountIdentity(ctx); idErr == nil {
		rows = MarkLocalRows(rows, id)
	}
	return rows, nil
}

// Create builds and executes CREATE CONNECTION.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) error {
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// EnableFailover runs ALTER CONNECTION <name> ENABLE FAILOVER TO ACCOUNTS ...
func EnableFailover(ctx context.Context, client *snowflake.Client, name string, accounts []string, ignoreEditionCheck bool) error {
	sql, err := BuildEnableFailoverSQL(name, accounts, ignoreEditionCheck)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// DisableFailover runs ALTER CONNECTION <name> DISABLE FAILOVER [TO ACCOUNTS ...].
func DisableFailover(ctx context.Context, client *snowflake.Client, name string, accounts []string) error {
	sql, err := BuildDisableFailoverSQL(name, accounts)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// PromotePrimary promotes a secondary connection to PRIMARY.
func PromotePrimary(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildPromotePrimarySQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterComment updates or unsets COMMENT on a connection.
func AlterComment(ctx context.Context, client *snowflake.Client, name, comment string) error {
	sql, err := BuildAlterCommentSQL(name, comment)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Drop runs DROP CONNECTION <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

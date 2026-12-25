// SPDX-License-Identifier: GPL-3.0-or-later

package networkpolicy

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thaw/internal/snowflake"
)

// NetworkPolicyRow holds one row from SHOW NETWORK POLICIES.
type NetworkPolicyRow struct {
	Name                         string `json:"name"`
	CreatedOn                    string `json:"createdOn"`
	Comment                      string `json:"comment"`
	EntriesInAllowedIpList       string `json:"entriesInAllowedIpList"`
	EntriesInBlockedIpList       string `json:"entriesInBlockedIpList"`
	EntriesInAllowedNetworkRules string `json:"entriesInAllowedNetworkRules"`
	EntriesInBlockedNetworkRules string `json:"entriesInBlockedNetworkRules"`
}

// AccountNetworkRule holds one row from SHOW NETWORK RULES IN ACCOUNT, used to
// populate ALLOWED_NETWORK_RULE_LIST / BLOCKED_NETWORK_RULE_LIST pickers.
type AccountNetworkRule struct {
	FQN          string `json:"fqn"`
	DatabaseName string `json:"databaseName"`
	SchemaName   string `json:"schemaName"`
	Name         string `json:"name"`
	Type         string `json:"type"`
	Mode         string `json:"mode"`
	Comment      string `json:"comment"`
}

// DescribeResult holds the parsed DESCRIBE NETWORK POLICY output.
type DescribeResult struct {
	AllowedNetworkRuleList []string                 `json:"allowedNetworkRuleList"`
	BlockedNetworkRuleList []string                 `json:"blockedNetworkRuleList"`
	AllowedIPList          []string                 `json:"allowedIpList"`
	BlockedIPList          []string                 `json:"blockedIpList"`
	Properties             []snowflake.PropertyPair `json:"properties"`
}

// CreateParams holds the form parameters for CREATE NETWORK POLICY.
type CreateParams struct {
	Name                string   `json:"name"`
	OrReplace           bool     `json:"orReplace"`
	IfNotExists         bool     `json:"ifNotExists"`
	CaseSensitive       bool     `json:"caseSensitive"`
	AllowedNetworkRules []string `json:"allowedNetworkRules"`
	BlockedNetworkRules []string `json:"blockedNetworkRules"`
	AllowedIPList       []string `json:"allowedIpList"`
	BlockedIPList       []string `json:"blockedIpList"`
	Comment             string   `json:"comment"`
}

// BuildCreateSQL builds a CREATE NETWORK POLICY DDL statement.
func BuildCreateSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("network policy name is required")
	}
	if p.OrReplace && p.IfNotExists {
		return "", fmt.Errorf("OR REPLACE and IF NOT EXISTS are mutually exclusive")
	}

	var b strings.Builder
	b.WriteString("CREATE ")
	if p.OrReplace {
		b.WriteString("OR REPLACE ")
	}
	b.WriteString("NETWORK POLICY ")
	if p.IfNotExists {
		b.WriteString("IF NOT EXISTS ")
	}
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))

	if snowflake.HasNonBlankToken(p.AllowedNetworkRules) {
		b.WriteString("\n  ALLOWED_NETWORK_RULE_LIST = ")
		b.WriteString(snowflake.FormatStringLitList(p.AllowedNetworkRules))
	}
	if snowflake.HasNonBlankToken(p.BlockedNetworkRules) {
		b.WriteString("\n  BLOCKED_NETWORK_RULE_LIST = ")
		b.WriteString(snowflake.FormatStringLitList(p.BlockedNetworkRules))
	}
	if snowflake.HasNonBlankToken(p.AllowedIPList) {
		b.WriteString("\n  ALLOWED_IP_LIST = ")
		b.WriteString(snowflake.FormatStringLitList(p.AllowedIPList))
	}
	if snowflake.HasNonBlankToken(p.BlockedIPList) {
		b.WriteString("\n  BLOCKED_IP_LIST = ")
		b.WriteString(snowflake.FormatStringLitList(p.BlockedIPList))
	}
	if comment := strings.TrimSpace(p.Comment); comment != "" {
		b.WriteString(snowflake.CommentClause(comment))
	}
	return b.String(), nil
}

// BuildAlterListSQL builds ALTER NETWORK POLICY <name> SET <LIST_PROP> = (...).
// An empty items slice emits `()` which clears the list in Snowflake.
func BuildAlterListSQL(name, property string, items []string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("network policy name is required")
	}
	prop, err := snowflake.ValidateEnumValue(
		"network policy list property", property,
		"ALLOWED_NETWORK_RULE_LIST", "BLOCKED_NETWORK_RULE_LIST",
		"ALLOWED_IP_LIST", "BLOCKED_IP_LIST",
	)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ALTER NETWORK POLICY %s SET %s = %s",
		snowflake.QuoteIdent(n), prop, snowflake.FormatStringLitList(items)), nil
}

// BuildAlterCommentSQL builds ALTER NETWORK POLICY <name> SET COMMENT = '...'
// or UNSET COMMENT when comment is empty.
func BuildAlterCommentSQL(name, comment string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("network policy name is required")
	}
	if comment == "" {
		return fmt.Sprintf("ALTER NETWORK POLICY %s UNSET COMMENT", snowflake.QuoteIdent(n)), nil
	}
	return fmt.Sprintf("ALTER NETWORK POLICY %s SET COMMENT = %s", snowflake.QuoteIdent(n), snowflake.QuoteTextLit(comment)), nil
}

// BuildRenameSQL builds ALTER NETWORK POLICY <name> RENAME TO <newName>.
func BuildRenameSQL(name, newName string, caseSensitive bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("network policy name is required")
	}
	nn := strings.TrimSpace(newName)
	if nn == "" {
		return "", fmt.Errorf("new network policy name is required")
	}
	return fmt.Sprintf("ALTER NETWORK POLICY %s RENAME TO %s",
		snowflake.QuoteIdent(n), snowflake.QuoteOrBare(nn, caseSensitive)), nil
}

// BuildDropSQL builds DROP NETWORK POLICY <name>.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("network policy name is required")
	}
	return fmt.Sprintf("DROP NETWORK POLICY %s", snowflake.QuoteIdent(n)), nil
}

// BuildDescribeSQL builds DESCRIBE NETWORK POLICY <name>.
func BuildDescribeSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("network policy name is required")
	}
	return fmt.Sprintf("DESCRIBE NETWORK POLICY %s", snowflake.QuoteIdent(n)), nil
}

// ParseShowResult parses SHOW NETWORK POLICIES rows.
func ParseShowResult(res *snowflake.QueryResult) []NetworkPolicyRow {
	if res == nil || len(res.Rows) == 0 {
		return []NetworkPolicyRow{}
	}
	nameIdx := snowflake.ColIdx(res.Columns, "name")
	createdIdx := snowflake.ColIdx(res.Columns, "created_on")
	commentIdx := snowflake.ColIdx(res.Columns, "comment")
	allowIpIdx := snowflake.ColIdx(res.Columns, "entries_in_allowed_ip_list")
	blockIpIdx := snowflake.ColIdx(res.Columns, "entries_in_blocked_ip_list")
	allowRuleIdx := snowflake.ColIdx(res.Columns, "entries_in_allowed_network_rules")
	blockRuleIdx := snowflake.ColIdx(res.Columns, "entries_in_blocked_network_rules")

	out := make([]NetworkPolicyRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, nameIdx)
		if name == "" {
			continue
		}
		out = append(out, NetworkPolicyRow{
			Name:                         name,
			CreatedOn:                    snowflake.Cell(row, createdIdx),
			Comment:                      snowflake.Cell(row, commentIdx),
			EntriesInAllowedIpList:       snowflake.Cell(row, allowIpIdx),
			EntriesInBlockedIpList:       snowflake.Cell(row, blockIpIdx),
			EntriesInAllowedNetworkRules: snowflake.Cell(row, allowRuleIdx),
			EntriesInBlockedNetworkRules: snowflake.Cell(row, blockRuleIdx),
		})
	}
	return out
}

// ParseNetworkRulesResult parses SHOW NETWORK RULES IN ACCOUNT rows.
func ParseNetworkRulesResult(res *snowflake.QueryResult) []AccountNetworkRule {
	if res == nil || len(res.Rows) == 0 {
		return []AccountNetworkRule{}
	}
	nameIdx := snowflake.ColIdx(res.Columns, "name")
	dbIdx := snowflake.ColIdx(res.Columns, "database_name")
	scIdx := snowflake.ColIdx(res.Columns, "schema_name")
	typeIdx := snowflake.ColIdx(res.Columns, "type")
	modeIdx := snowflake.ColIdx(res.Columns, "mode")
	commentIdx := snowflake.ColIdx(res.Columns, "comment")

	out := make([]AccountNetworkRule, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, nameIdx)
		if name == "" {
			continue
		}
		db := snowflake.Cell(row, dbIdx)
		sc := snowflake.Cell(row, scIdx)
		var parts []string
		for _, p := range []string{db, sc, name} {
			if p != "" {
				if snowflake.NeedsQuoting(p) {
					parts = append(parts, snowflake.QuoteIdent(p))
				} else {
					parts = append(parts, p)
				}
			}
		}
		out = append(out, AccountNetworkRule{
			FQN:          strings.Join(parts, "."),
			DatabaseName: db,
			SchemaName:   sc,
			Name:         name,
			Type:         snowflake.Cell(row, typeIdx),
			Mode:         snowflake.Cell(row, modeIdx),
			Comment:      snowflake.Cell(row, commentIdx),
		})
	}
	return out
}

// parseRuleListValue parses Snowflake's DESCRIBE NETWORK POLICY value for
// ALLOWED_NETWORK_RULE_LIST / BLOCKED_NETWORK_RULE_LIST, which may be either a
// JSON array of objects (`[{"fullyQualifiedRuleName":"DB.SCH.R1"}]`), a JSON
// array of strings, or a comma-separated string.
func parseRuleListValue(raw string) []string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return []string{}
	}
	if strings.HasPrefix(s, "[") {
		var objs []map[string]any
		if err := json.Unmarshal([]byte(s), &objs); err == nil {
			out := make([]string, 0, len(objs))
			for _, obj := range objs {
				for _, k := range []string{"fullyQualifiedRuleName", "fully_qualified_rule_name", "name"} {
					if v, ok := obj[k]; ok && v != nil {
						if str := strings.TrimSpace(snowflake.CellString(v)); str != "" {
							out = append(out, str)
							break
						}
					}
				}
			}
			return out
		}
		var strs []string
		if err := json.Unmarshal([]byte(s), &strs); err == nil {
			return snowflake.CleanList(strs)
		}
	}
	return snowflake.SplitValues(s)
}

// ParseDescribeResult parses DESCRIBE NETWORK POLICY rows (columns: name, value).
func ParseDescribeResult(res *snowflake.QueryResult) DescribeResult {
	out := DescribeResult{
		AllowedNetworkRuleList: []string{},
		BlockedNetworkRuleList: []string{},
		AllowedIPList:          []string{},
		BlockedIPList:          []string{},
		Properties:             []snowflake.PropertyPair{},
	}
	if res == nil || len(res.Rows) == 0 {
		return out
	}
	nameIdx := snowflake.ColIdx(res.Columns, "name", "property")
	valIdx := snowflake.ColIdx(res.Columns, "value")
	if nameIdx < 0 || valIdx < 0 {
		return out
	}
	for _, row := range res.Rows {
		k := snowflake.Cell(row, nameIdx)
		if k == "" {
			continue
		}
		v := snowflake.Cell(row, valIdx)
		out.Properties = append(out.Properties, snowflake.PropertyPair{Key: k, Value: v})
		switch strings.ToUpper(k) {
		case "ALLOWED_NETWORK_RULE_LIST":
			out.AllowedNetworkRuleList = parseRuleListValue(v)
		case "BLOCKED_NETWORK_RULE_LIST":
			out.BlockedNetworkRuleList = parseRuleListValue(v)
		case "ALLOWED_IP_LIST":
			out.AllowedIPList = snowflake.SplitValues(v)
		case "BLOCKED_IP_LIST":
			out.BlockedIPList = snowflake.SplitValues(v)
		}
	}
	return out
}

// ── Live execution helpers ────────────────────────────────────────────────────

// List runs SHOW NETWORK POLICIES and returns structured rows.
func List(ctx context.Context, client *snowflake.Client) ([]NetworkPolicyRow, error) {
	res, err := client.Execute(ctx, "SHOW NETWORK POLICIES")
	if err != nil {
		return nil, err
	}
	return ParseShowResult(res), nil
}

// ListAccountNetworkRules runs SHOW NETWORK RULES IN ACCOUNT.
func ListAccountNetworkRules(ctx context.Context, client *snowflake.Client) ([]AccountNetworkRule, error) {
	res, err := client.Execute(ctx, "SHOW NETWORK RULES IN ACCOUNT")
	if err != nil {
		return nil, err
	}
	return ParseNetworkRulesResult(res), nil
}

// Describe runs DESCRIBE NETWORK POLICY <name>.
func Describe(ctx context.Context, client *snowflake.Client, name string) (DescribeResult, error) {
	sql, err := BuildDescribeSQL(name)
	if err != nil {
		return DescribeResult{}, err
	}
	res, err := client.Execute(ctx, sql)
	if err != nil {
		return DescribeResult{}, err
	}
	return ParseDescribeResult(res), nil
}

// Create builds and executes CREATE NETWORK POLICY.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) error {
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterList builds and executes ALTER NETWORK POLICY <name> SET <prop> = (...).
func AlterList(ctx context.Context, client *snowflake.Client, name, property string, items []string) error {
	sql, err := BuildAlterListSQL(name, property, items)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterComment builds and executes ALTER NETWORK POLICY <name> SET/UNSET COMMENT.
func AlterComment(ctx context.Context, client *snowflake.Client, name, comment string) error {
	sql, err := BuildAlterCommentSQL(name, comment)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Rename builds and executes ALTER NETWORK POLICY <name> RENAME TO <newName>.
func Rename(ctx context.Context, client *snowflake.Client, name, newName string, caseSensitive bool) error {
	sql, err := BuildRenameSQL(name, newName, caseSensitive)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Drop runs DROP NETWORK POLICY <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

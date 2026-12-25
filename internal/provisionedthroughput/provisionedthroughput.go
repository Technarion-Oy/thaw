// SPDX-License-Identifier: GPL-3.0-or-later

package provisionedthroughput

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"thaw/internal/snowflake"
)

// ProvisionedThroughputRow holds one row from SHOW PROVISIONED THROUGHPUT.
type ProvisionedThroughputRow struct {
	Name          string                   `json:"name"`
	ID            string                   `json:"id"`
	CloudProvider string                   `json:"cloudProvider"`
	Model         string                   `json:"model"`
	PTUs          string                   `json:"ptus"`
	TermStart     string                   `json:"termStart"`
	TermEnd       string                   `json:"termEnd"`
	State         string                   `json:"state"`
	CreatedOn     string                   `json:"createdOn"`
	Owner         string                   `json:"owner"`
	DatabaseName  string                   `json:"databaseName"`
	SchemaName    string                   `json:"schemaName"`
	Comment       string                   `json:"comment"`
	RawProperties []snowflake.PropertyPair `json:"rawProperties"`
}

// CreateParams holds parameters for CREATE [OR REPLACE] PROVISIONED THROUGHPUT.
type CreateParams struct {
	Name          string `json:"name"`
	OrReplace     bool   `json:"orReplace"`
	CaseSensitive bool   `json:"caseSensitive"`
	CloudProvider string `json:"cloudProvider"` // e.g. "aws", "azure"
	Model         string `json:"model"`
	PTUs          string `json:"ptus"`
	TermStart     string `json:"termStart"` // YYYY-MM-DD
	TermEnd       string `json:"termEnd"`   // YYYY-MM-DD
}

// BuildCreateSQL builds CREATE [OR REPLACE] PROVISIONED THROUGHPUT <name> ...
func BuildCreateSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("provisioned throughput name is required")
	}
	cp := strings.TrimSpace(p.CloudProvider)
	if cp == "" {
		return "", fmt.Errorf("CLOUD_PROVIDER is required")
	}
	model := strings.TrimSpace(p.Model)
	if model == "" {
		return "", fmt.Errorf("MODEL is required")
	}
	ptus, err := strconv.Atoi(strings.TrimSpace(p.PTUs))
	if err != nil || ptus <= 0 {
		return "", fmt.Errorf("PTUS must be a positive integer")
	}
	termStart := strings.TrimSpace(p.TermStart)
	if termStart == "" {
		return "", fmt.Errorf("TERM_START is required")
	}
	termEnd := strings.TrimSpace(p.TermEnd)
	if termEnd == "" {
		return "", fmt.Errorf("TERM_END is required")
	}

	var b strings.Builder
	b.WriteString("CREATE ")
	if p.OrReplace {
		b.WriteString("OR REPLACE ")
	}
	b.WriteString("PROVISIONED THROUGHPUT ")
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))
	b.WriteString("\n  CLOUD_PROVIDER = ")
	b.WriteString(snowflake.QuoteTextLit(cp))
	b.WriteString("\n  MODEL = ")
	b.WriteString(snowflake.QuoteTextLit(model))
	b.WriteString(fmt.Sprintf("\n  PTUS = %d", ptus))
	b.WriteString("\n  TERM_START = ")
	b.WriteString(snowflake.QuoteTextLit(termStart))
	b.WriteString("\n  TERM_END = ")
	b.WriteString(snowflake.QuoteTextLit(termEnd))
	return b.String(), nil
}

// BuildDescribeSQL builds DESCRIBE PROVISIONED THROUGHPUT <name>.
func BuildDescribeSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("provisioned throughput name is required")
	}
	return "DESCRIBE PROVISIONED THROUGHPUT " + snowflake.QuoteIdent(n), nil
}

// BuildDropSQL builds DROP PROVISIONED THROUGHPUT <name>.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("provisioned throughput name is required")
	}
	return "DROP PROVISIONED THROUGHPUT " + snowflake.QuoteIdent(n), nil
}

// ── Parsers ──────────────────────────────────────────────────────────────────

// ParseShowResult parses SHOW PROVISIONED THROUGHPUT rows.
func ParseShowResult(res *snowflake.QueryResult) []ProvisionedThroughputRow {
	if res == nil || len(res.Rows) == 0 {
		return []ProvisionedThroughputRow{}
	}
	c := snowflake.ColumnIndexes(res,
		"name", "id", "cloud_provider", "model", "ptus",
		"term_start", "term_end", "state", "status", "created_on",
		"owner", "database_name", "schema_name", "comment",
	)
	out := make([]ProvisionedThroughputRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, c["name"])
		id := snowflake.Cell(row, c["id"])
		if name == "" && id == "" {
			continue
		}
		if name == "" {
			name = id
		}
		state := snowflake.Cell(row, c["state"])
		if state == "" {
			state = snowflake.Cell(row, c["status"])
		}
		raw := make([]snowflake.PropertyPair, 0, len(res.Columns))
		for i, col := range res.Columns {
			raw = append(raw, snowflake.PropertyPair{
				Key:   col,
				Value: snowflake.Cell(row, i),
			})
		}
		out = append(out, ProvisionedThroughputRow{
			Name:          name,
			ID:            id,
			CloudProvider: snowflake.Cell(row, c["cloud_provider"]),
			Model:         snowflake.Cell(row, c["model"]),
			PTUs:          snowflake.Cell(row, c["ptus"]),
			TermStart:     snowflake.Cell(row, c["term_start"]),
			TermEnd:       snowflake.Cell(row, c["term_end"]),
			State:         state,
			CreatedOn:     snowflake.Cell(row, c["created_on"]),
			Owner:         snowflake.Cell(row, c["owner"]),
			DatabaseName:  snowflake.Cell(row, c["database_name"]),
			SchemaName:    snowflake.Cell(row, c["schema_name"]),
			Comment:       snowflake.Cell(row, c["comment"]),
			RawProperties: raw,
		})
	}
	return out
}

// ParseDescribeResult parses DESCRIBE PROVISIONED THROUGHPUT (both property/value
// and single-row tabular shapes).
func ParseDescribeResult(res *snowflake.QueryResult) []snowflake.PropertyPair {
	if res == nil || len(res.Rows) == 0 {
		return []snowflake.PropertyPair{}
	}
	if snowflake.ColIdx(res.Columns, "property") >= 0 && snowflake.ColIdx(res.Columns, "value") >= 0 {
		pairs := snowflake.ResultPropertyValueRows(res)
		if len(pairs) == 0 {
			return []snowflake.PropertyPair{}
		}
		return pairs
	}
	row := res.Rows[0]
	pairs := make([]snowflake.PropertyPair, 0, len(res.Columns))
	for i, col := range res.Columns {
		pairs = append(pairs, snowflake.PropertyPair{
			Key:   col,
			Value: snowflake.Cell(row, i),
		})
	}
	return pairs
}

// ── Live execution helpers ───────────────────────────────────────────────────

// List runs SHOW PROVISIONED THROUGHPUT.
func List(ctx context.Context, client *snowflake.Client) ([]ProvisionedThroughputRow, error) {
	res, err := client.Execute(ctx, "SHOW PROVISIONED THROUGHPUT")
	if err != nil {
		return nil, err
	}
	return ParseShowResult(res), nil
}

// Describe runs DESCRIBE PROVISIONED THROUGHPUT <name>.
func Describe(ctx context.Context, client *snowflake.Client, name string) ([]snowflake.PropertyPair, error) {
	sql, err := BuildDescribeSQL(name)
	if err != nil {
		return nil, err
	}
	res, err := client.Execute(ctx, sql)
	if err != nil {
		return nil, err
	}
	return ParseDescribeResult(res), nil
}

// Create builds and executes CREATE [OR REPLACE] PROVISIONED THROUGHPUT.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) error {
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Drop runs DROP PROVISIONED THROUGHPUT <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

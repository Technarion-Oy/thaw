// SPDX-License-Identifier: GPL-3.0-or-later

package provisionedthroughput

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"thaw/internal/snowflake"
)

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

// renderCreateName renders a CreateParams target name as a Snowflake SQL
// identifier. Any input containing "." or starting with `"` is parsed as a
// 1-to-3 part qualified reference via snowflake.RenderQualifiedName
// (CaseSensitive is ignored; to create a single identifier containing a literal
// dot, wrap it explicitly in double quotes, e.g. `"a.b"`). Otherwise it is
// rendered as a single identifier via snowflake.QuoteOrBare.
func renderCreateName(raw string, caseSensitive bool) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("provisioned throughput name is required")
	}
	if strings.Contains(name, ".") || strings.HasPrefix(name, `"`) {
		return snowflake.RenderQualifiedName("provisioned throughput name", name, 3)
	}
	return snowflake.QuoteOrBare(name, caseSensitive), nil
}

// BuildCreateSQL builds CREATE [OR REPLACE] PROVISIONED THROUGHPUT <name> ...
// Accepts a bare identifier (quoting with CaseSensitive / NeedsQuoting) or a
// 1-to-3 part qualified/quoted reference (e.g. DB.SCHEMA.NAME or `"a.b"`).
// When the input contains "." or starts with `"`, it is parsed as a qualified
// SQL reference and CaseSensitive is ignored.
func BuildCreateSQL(p CreateParams) (string, error) {
	renderedName, err := renderCreateName(p.Name, p.CaseSensitive)
	if err != nil {
		return "", err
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
	b.WriteString(renderedName)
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
// Accepts a 1-to-3 part Snowflake identifier path.
func BuildDescribeSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("provisioned throughput name is required")
	}
	ref, err := snowflake.RenderQualifiedName("provisioned throughput name", n, 3)
	if err != nil {
		return "", err
	}
	return "DESCRIBE PROVISIONED THROUGHPUT " + ref, nil
}

// BuildDropSQL builds DROP PROVISIONED THROUGHPUT <name>.
// Accepts a 1-to-3 part Snowflake identifier path.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("provisioned throughput name is required")
	}
	ref, err := snowflake.RenderQualifiedName("provisioned throughput name", n, 3)
	if err != nil {
		return "", err
	}
	return "DROP PROVISIONED THROUGHPUT " + ref, nil
}

// ── Parsers ──────────────────────────────────────────────────────────────────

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

// Create builds and executes CREATE [OR REPLACE] PROVISIONED THROUGHPUT,
// returning the rendered Snowflake SQL identifier (e.g. `cortex_prod`,
// `"myPtu"`, or `db.sch."My PTU"`) so callers can safely target the exact same
// object in subsequent DESCRIBE / REPLACE / DROP calls.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) (string, error) {
	renderedName, err := renderCreateName(p.Name, p.CaseSensitive)
	if err != nil {
		return "", err
	}
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return "", err
	}
	if err := client.ExecDDL(ctx, sql); err != nil {
		return "", err
	}
	return renderedName, nil
}

// Drop runs DROP PROVISIONED THROUGHPUT <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

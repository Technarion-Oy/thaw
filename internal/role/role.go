// SPDX-License-Identifier: GPL-3.0-or-later

package role

import (
	"context"
	"fmt"
	"strings"

	"thaw/internal/snowflake"
)

// CreateParams holds the form parameters for CREATE ROLE.
type CreateParams struct {
	Name          string `json:"name"`
	OrReplace     bool   `json:"orReplace"`
	IfNotExists   bool   `json:"ifNotExists"`
	CaseSensitive bool   `json:"caseSensitive"`
	Comment       string `json:"comment"`
}

// BuildCreateSQL builds a CREATE ROLE DDL statement.
func BuildCreateSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("role name is required")
	}
	if p.OrReplace && p.IfNotExists {
		return "", fmt.Errorf("OR REPLACE and IF NOT EXISTS are mutually exclusive")
	}

	var b strings.Builder
	b.WriteString("CREATE ")
	if p.OrReplace {
		b.WriteString("OR REPLACE ")
	}
	b.WriteString("ROLE ")
	if p.IfNotExists {
		b.WriteString("IF NOT EXISTS ")
	}
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))
	if comment := strings.TrimSpace(p.Comment); comment != "" {
		b.WriteString(snowflake.CommentClause(comment))
	}
	return b.String(), nil
}

// BuildAlterCommentSQL builds ALTER ROLE <name> SET COMMENT = '...' or UNSET
// COMMENT when comment is empty.
func BuildAlterCommentSQL(name, comment string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("role name is required")
	}
	if comment == "" {
		return fmt.Sprintf("ALTER ROLE %s UNSET COMMENT", snowflake.QuoteIdent(n)), nil
	}
	return fmt.Sprintf("ALTER ROLE %s SET COMMENT = %s", snowflake.QuoteIdent(n), snowflake.QuoteTextLit(comment)), nil
}

// BuildRenameSQL builds ALTER ROLE <name> RENAME TO <newName>.
func BuildRenameSQL(name, newName string, caseSensitive bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("role name is required")
	}
	nn := strings.TrimSpace(newName)
	if nn == "" {
		return "", fmt.Errorf("new role name is required")
	}
	return fmt.Sprintf("ALTER ROLE %s RENAME TO %s",
		snowflake.QuoteIdent(n), snowflake.QuoteOrBare(nn, caseSensitive)), nil
}

// BuildDropSQL builds DROP ROLE <name>.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("role name is required")
	}
	return fmt.Sprintf("DROP ROLE %s", snowflake.QuoteIdent(n)), nil
}

// ── Live execution helpers ────────────────────────────────────────────────────

// Create builds and executes CREATE ROLE.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) error {
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterComment builds and executes ALTER ROLE <name> SET/UNSET COMMENT.
func AlterComment(ctx context.Context, client *snowflake.Client, name, comment string) error {
	sql, err := BuildAlterCommentSQL(name, comment)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Rename builds and executes ALTER ROLE <name> RENAME TO <newName>.
func Rename(ctx context.Context, client *snowflake.Client, name, newName string, caseSensitive bool) error {
	sql, err := BuildRenameSQL(name, newName, caseSensitive)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Drop runs DROP ROLE <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

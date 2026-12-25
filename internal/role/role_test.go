// SPDX-License-Identifier: GPL-3.0-or-later

package role

import (
	"testing"

	"thaw/internal/sqlgrammar"
)

func assertValidSQL(t *testing.T, sql string) {
	t.Helper()
	v := sqlgrammar.New(sql)
	if !v.ParseTopLevel() {
		t.Fatalf("generated SQL failed sqlgrammar validation:\n%s", sql)
	}
}

func TestBuildRoleSQL(t *testing.T) {
	sql, err := BuildCreateSQL(CreateParams{
		Name:      "analyst_role",
		OrReplace: true,
		Comment:   "read-only analyst",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sql != "CREATE OR REPLACE ROLE analyst_role\n  COMMENT = 'read-only analyst'" {
		t.Errorf("got %q", sql)
	}
	assertValidSQL(t, sql)

	sqlCS, err := BuildCreateSQL(CreateParams{
		Name:          "MixedRole",
		IfNotExists:   true,
		CaseSensitive: true,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sqlCS != `CREATE ROLE IF NOT EXISTS "MixedRole"` {
		t.Errorf("got %q", sqlCS)
	}
	assertValidSQL(t, sqlCS)

	if _, err := BuildCreateSQL(CreateParams{}); err == nil {
		t.Error("expected error for missing name")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "r", OrReplace: true, IfNotExists: true}); err == nil {
		t.Error("expected error for mutually exclusive flags")
	}

	setC, err := BuildAlterCommentSQL("ANALYST", "new comment")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if setC != `ALTER ROLE "ANALYST" SET COMMENT = 'new comment'` {
		t.Errorf("got %q", setC)
	}
	assertValidSQL(t, setC)

	unsetC, err := BuildAlterCommentSQL("ANALYST", "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if unsetC != `ALTER ROLE "ANALYST" UNSET COMMENT` {
		t.Errorf("got %q", unsetC)
	}
	assertValidSQL(t, unsetC)

	ren, err := BuildRenameSQL("ANALYST", "BI_ANALYST", false)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if ren != `ALTER ROLE "ANALYST" RENAME TO BI_ANALYST` {
		t.Errorf("got %q", ren)
	}
	assertValidSQL(t, ren)

	drop, err := BuildDropSQL("ANALYST")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if drop != `DROP ROLE "ANALYST"` {
		t.Errorf("got %q", drop)
	}
	assertValidSQL(t, drop)
}

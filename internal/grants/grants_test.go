// SPDX-License-Identifier: GPL-3.0-or-later

package grants

import (
	"strings"
	"testing"

	"thaw/internal/snowflake"
	"thaw/internal/sqlgrammar"
)

func assertValidSnowflakeSQL(t *testing.T, sql string) {
	t.Helper()
	v := sqlgrammar.New(sql)
	if !v.ParseTopLevel() {
		t.Errorf("sqlgrammar rejected %q: %+v", sql, v.Failure())
	}
}

func TestBuildRoleGrantAndRevokeSQL(t *testing.T) {
	tests := []struct {
		name       string
		params     RoleGrantParams
		wantGrant  string
		wantRevoke string
		wantErr    bool
	}{
		{
			name:       "role to user",
			params:     RoleGrantParams{Role: "ANALYST", GranteeKind: "USER", GranteeName: "JANE"},
			wantGrant:  `GRANT ROLE "ANALYST" TO USER "JANE"`,
			wantRevoke: `REVOKE ROLE "ANALYST" FROM USER "JANE"`,
		},
		{
			name:       "role to role lowercase kind",
			params:     RoleGrantParams{Role: "ANALYST", GranteeKind: "role", GranteeName: "SYSADMIN"},
			wantGrant:  `GRANT ROLE "ANALYST" TO ROLE "SYSADMIN"`,
			wantRevoke: `REVOKE ROLE "ANALYST" FROM ROLE "SYSADMIN"`,
		},
		{
			name:       "mixed case and embedded quotes",
			params:     RoleGrantParams{Role: `My"Role`, GranteeKind: "USER", GranteeName: `Jane "Doe"`},
			wantGrant:  `GRANT ROLE "My""Role" TO USER "Jane ""Doe"""`,
			wantRevoke: `REVOKE ROLE "My""Role" FROM USER "Jane ""Doe"""`,
		},
		{
			name:    "missing role",
			params:  RoleGrantParams{Role: " ", GranteeKind: "USER", GranteeName: "JANE"},
			wantErr: true,
		},
		{
			name:    "missing grantee",
			params:  RoleGrantParams{Role: "ANALYST", GranteeKind: "USER", GranteeName: ""},
			wantErr: true,
		},
		{
			name:    "invalid grantee kind",
			params:  RoleGrantParams{Role: "ANALYST", GranteeKind: "SHARE", GranteeName: "S1"},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, err := BuildGrantRoleSQL(tc.params)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", g)
				}
				if _, rerr := BuildRevokeRoleSQL(tc.params); rerr == nil {
					t.Fatalf("expected revoke error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected grant error: %v", err)
			}
			if g != tc.wantGrant {
				t.Errorf("grant = %q, want %q", g, tc.wantGrant)
			}
			assertValidSnowflakeSQL(t, g)

			r, err := BuildRevokeRoleSQL(tc.params)
			if err != nil {
				t.Fatalf("unexpected revoke error: %v", err)
			}
			if r != tc.wantRevoke {
				t.Errorf("revoke = %q, want %q", r, tc.wantRevoke)
			}
			assertValidSnowflakeSQL(t, r)
		})
	}
}

func TestBuildShowGrantsSQL(t *testing.T) {
	sql, err := BuildShowGrantsToUserSQL(`Jane "Doe"`)
	if err != nil || sql != `SHOW GRANTS TO USER "Jane ""Doe"""` {
		t.Fatalf("BuildShowGrantsToUserSQL = (%q, %v)", sql, err)
	}
	assertValidSnowflakeSQL(t, sql)

	sql, err = BuildShowGrantsOfRoleSQL("ANALYST")
	if err != nil || sql != `SHOW GRANTS OF ROLE "ANALYST"` {
		t.Fatalf("BuildShowGrantsOfRoleSQL = (%q, %v)", sql, err)
	}
	assertValidSnowflakeSQL(t, sql)

	sql, err = BuildShowGrantsToRoleSQL("ANALYST")
	if err != nil || sql != `SHOW GRANTS TO ROLE "ANALYST"` {
		t.Fatalf("BuildShowGrantsToRoleSQL = (%q, %v)", sql, err)
	}
	assertValidSnowflakeSQL(t, sql)

	sql, err = BuildShowFutureGrantsToRoleSQL("ANALYST")
	if err != nil || sql != `SHOW FUTURE GRANTS TO ROLE "ANALYST"` {
		t.Fatalf("BuildShowFutureGrantsToRoleSQL = (%q, %v)", sql, err)
	}
	assertValidSnowflakeSQL(t, sql)

	sql, err = BuildShowGrantsOnObjectSQL(ObjectTarget{ObjectType: "ACCOUNT"})
	if err != nil || sql != `SHOW GRANTS ON ACCOUNT` {
		t.Fatalf("SHOW GRANTS ON ACCOUNT = (%q, %v)", sql, err)
	}
	assertValidSnowflakeSQL(t, sql)

	sql, err = BuildShowGrantsOnObjectSQL(ObjectTarget{ObjectType: "TABLE", Database: "DB", Schema: "PUB", Name: "T1"})
	if err != nil || sql != `SHOW GRANTS ON TABLE "DB"."PUB"."T1"` {
		t.Fatalf("SHOW GRANTS ON TABLE = (%q, %v)", sql, err)
	}
	assertValidSnowflakeSQL(t, sql)

	sql, err = BuildShowGrantsOnObjectSQL(ObjectTarget{ObjectType: "FUNCTION", Database: "DB", Schema: "PUB", Name: "ADD_ONE", Args: "NUMBER"})
	if err != nil || sql != `SHOW GRANTS ON FUNCTION "DB"."PUB"."ADD_ONE"(NUMBER)` {
		t.Fatalf("SHOW GRANTS ON FUNCTION = (%q, %v)", sql, err)
	}
	assertValidSnowflakeSQL(t, sql)

	sql, err = BuildShowFutureGrantsInContainerSQL("DATABASE", "MY_DB", "")
	if err != nil || sql != `SHOW FUTURE GRANTS IN DATABASE "MY_DB"` {
		t.Fatalf("SHOW FUTURE GRANTS IN DATABASE = (%q, %v)", sql, err)
	}
	assertValidSnowflakeSQL(t, sql)

	sql, err = BuildShowFutureGrantsInContainerSQL("SCHEMA", "MY_DB", "PUBLIC")
	if err != nil || sql != `SHOW FUTURE GRANTS IN SCHEMA "MY_DB"."PUBLIC"` {
		t.Fatalf("SHOW FUTURE GRANTS IN SCHEMA = (%q, %v)", sql, err)
	}
	assertValidSnowflakeSQL(t, sql)
}

func TestBuildGrantAndRevokePrivilegeSQL(t *testing.T) {
	tests := []struct {
		name       string
		params     PrivilegeGrantParams
		wantGrant  string
		wantRevoke string
		skipRevoke bool
	}{
		{
			name: "account privilege with grant option",
			params: PrivilegeGrantParams{
				Privileges:      []string{"CREATE DATABASE", "MANAGE GRANTS"},
				Target:          ObjectTarget{ObjectType: "ACCOUNT"},
				GranteeName:     "SYSADMIN",
				WithGrantOption: true,
			},
			wantGrant:  `GRANT CREATE DATABASE, MANAGE GRANTS ON ACCOUNT TO ROLE "SYSADMIN" WITH GRANT OPTION`,
			wantRevoke: `REVOKE CREATE DATABASE, MANAGE GRANTS ON ACCOUNT FROM ROLE "SYSADMIN"`,
		},
		{
			name: "table privileges with deduplication",
			params: PrivilegeGrantParams{
				Privileges:  []string{"select", "INSERT", "SELECT"},
				Target:      ObjectTarget{ObjectType: "TABLE", Database: "PROD", Schema: "PUBLIC", Name: "ORDERS"},
				GranteeName: "ANALYST",
			},
			wantGrant:  `GRANT SELECT, INSERT ON TABLE "PROD"."PUBLIC"."ORDERS" TO ROLE "ANALYST"`,
			wantRevoke: `REVOKE SELECT, INSERT ON TABLE "PROD"."PUBLIC"."ORDERS" FROM ROLE "ANALYST"`,
		},
		{
			name: "dynamic table normalized from underscore",
			params: PrivilegeGrantParams{
				Privileges:  []string{"SELECT", "OPERATE"},
				Target:      ObjectTarget{ObjectType: "DYNAMIC_TABLE", Database: "DB", Schema: "S", Name: "DT1"},
				GranteeName: "ENG",
			},
			wantGrant:  `GRANT SELECT, OPERATE ON DYNAMIC TABLE "DB"."S"."DT1" TO ROLE "ENG"`,
			wantRevoke: `REVOKE SELECT, OPERATE ON DYNAMIC TABLE "DB"."S"."DT1" FROM ROLE "ENG"`,
		},
		{
			name: "warehouse privilege",
			params: PrivilegeGrantParams{
				Privileges:  []string{"USAGE", "OPERATE"},
				Target:      ObjectTarget{ObjectType: "WAREHOUSE", Name: "COMPUTE_WH"},
				GranteeName: "ANALYST",
			},
			wantGrant:  `GRANT USAGE, OPERATE ON WAREHOUSE "COMPUTE_WH" TO ROLE "ANALYST"`,
			wantRevoke: `REVOKE USAGE, OPERATE ON WAREHOUSE "COMPUTE_WH" FROM ROLE "ANALYST"`,
		},
		{
			name: "database privilege",
			params: PrivilegeGrantParams{
				Privileges:  []string{"USAGE", "CREATE SCHEMA"},
				Target:      ObjectTarget{ObjectType: "DATABASE", Database: "ANALYTICS"},
				GranteeName: "DEV",
			},
			wantGrant:  `GRANT USAGE, CREATE SCHEMA ON DATABASE "ANALYTICS" TO ROLE "DEV"`,
			wantRevoke: `REVOKE USAGE, CREATE SCHEMA ON DATABASE "ANALYTICS" FROM ROLE "DEV"`,
		},
		{
			name: "schema privilege",
			params: PrivilegeGrantParams{
				Privileges:  []string{"USAGE", "CREATE TABLE"},
				Target:      ObjectTarget{ObjectType: "SCHEMA", Database: "ANALYTICS", Schema: "CORE"},
				GranteeName: "DEV",
			},
			wantGrant:  `GRANT USAGE, CREATE TABLE ON SCHEMA "ANALYTICS"."CORE" TO ROLE "DEV"`,
			wantRevoke: `REVOKE USAGE, CREATE TABLE ON SCHEMA "ANALYTICS"."CORE" FROM ROLE "DEV"`,
		},
		{
			name: "function with args",
			params: PrivilegeGrantParams{
				Privileges:  []string{"USAGE"},
				Target:      ObjectTarget{ObjectType: "FUNCTION", Database: "DB", Schema: "S", Name: "CALC", Args: "NUMBER, VARCHAR"},
				GranteeName: "ANALYST",
			},
			wantGrant:  `GRANT USAGE ON FUNCTION "DB"."S"."CALC"(NUMBER, VARCHAR) TO ROLE "ANALYST"`,
			wantRevoke: `REVOKE USAGE ON FUNCTION "DB"."S"."CALC"(NUMBER, VARCHAR) FROM ROLE "ANALYST"`,
		},
		{
			name: "database role grantee",
			params: PrivilegeGrantParams{
				Privileges:  []string{"SELECT"},
				Target:      ObjectTarget{ObjectType: "TABLE", Database: "DB", Schema: "S", Name: "T"},
				GranteeKind: "DATABASE ROLE",
				GranteeName: "DB.READER",
			},
			wantGrant:  `GRANT SELECT ON TABLE "DB"."S"."T" TO DATABASE ROLE "DB"."READER"`,
			wantRevoke: `REVOKE SELECT ON TABLE "DB"."S"."T" FROM DATABASE ROLE "DB"."READER"`,
		},
		{
			name: "future tables in schema with grant option",
			params: PrivilegeGrantParams{
				Privileges:       []string{"SELECT"},
				Target:           ObjectTarget{Database: "DB", Schema: "RAW"},
				GranteeName:      "ANALYST",
				WithGrantOption:  true,
				IsFuture:         true,
				FutureScope:      "SCHEMA",
				FutureObjectType: "TABLE",
			},
			wantGrant:  `GRANT SELECT ON FUTURE TABLES IN SCHEMA "DB"."RAW" TO ROLE "ANALYST" WITH GRANT OPTION`,
			wantRevoke: `REVOKE SELECT ON FUTURE TABLES IN SCHEMA "DB"."RAW" FROM ROLE "ANALYST"`,
		},
		{
			name: "future schemas in database",
			params: PrivilegeGrantParams{
				Privileges:       []string{"USAGE"},
				Target:           ObjectTarget{Database: "DB"},
				GranteeName:      "ANALYST",
				IsFuture:         true,
				FutureScope:      "DATABASE",
				FutureObjectType: "SCHEMAS",
			},
			wantGrant:  `GRANT USAGE ON FUTURE SCHEMAS IN DATABASE "DB" TO ROLE "ANALYST"`,
			wantRevoke: `REVOKE USAGE ON FUTURE SCHEMAS IN DATABASE "DB" FROM ROLE "ANALYST"`,
		},
		{
			name: "revoke grant option for with cascade",
			params: PrivilegeGrantParams{
				Privileges:      []string{"SELECT"},
				Target:          ObjectTarget{ObjectType: "TABLE", RawName: `"MY.DB".PUBLIC.T1`},
				GranteeName:     "ANALYST",
				GrantOptionOnly: true,
				CascadeMode:     "CASCADE",
			},
			wantGrant:  `GRANT SELECT ON TABLE "MY.DB"."PUBLIC"."T1" TO ROLE "ANALYST"`,
			wantRevoke: `REVOKE GRANT OPTION FOR SELECT ON TABLE "MY.DB"."PUBLIC"."T1" FROM ROLE "ANALYST" CASCADE`,
		},
		{
			name: "raw callable name from SHOW GRANTS with return type",
			params: PrivilegeGrantParams{
				Privileges:  []string{"USAGE"},
				Target:      ObjectTarget{ObjectType: "FUNCTION", RawName: `MY_DB.PUBLIC."MY_FN(VARCHAR, NUMBER):VARCHAR"`},
				GranteeName: "ANALYST",
			},
			wantGrant:  `GRANT USAGE ON FUNCTION "MY_DB"."PUBLIC"."MY_FN"(VARCHAR, NUMBER) TO ROLE "ANALYST"`,
			wantRevoke: `REVOKE USAGE ON FUNCTION "MY_DB"."PUBLIC"."MY_FN"(VARCHAR, NUMBER) FROM ROLE "ANALYST"`,
		},
		{
			name: "raw callable name from SHOW GRANTS with named arguments and precision",
			params: PrivilegeGrantParams{
				Privileges:  []string{"USAGE"},
				Target:      ObjectTarget{ObjectType: "FUNCTION", RawName: `DB.S."FN(X NUMBER(38, 0), Y VARCHAR(100)):NUMBER(38,0)"`},
				GranteeName: "ANALYST",
			},
			wantGrant:  `GRANT USAGE ON FUNCTION "DB"."S"."FN"(NUMBER(38, 0), VARCHAR(100)) TO ROLE "ANALYST"`,
			wantRevoke: `REVOKE USAGE ON FUNCTION "DB"."S"."FN"(NUMBER(38, 0), VARCHAR(100)) FROM ROLE "ANALYST"`,
		},
		{
			name: "raw callable name with defaults, quoted arg name, and multi-word types",
			params: PrivilegeGrantParams{
				Privileges:  []string{"USAGE"},
				Target:      ObjectTarget{ObjectType: "PROCEDURE", RawName: `DB.S."SP(""x"" NUMBER DEFAULT 1, Y DOUBLE PRECISION, DOUBLE PRECISION, Z CHARACTER VARYING(50)):VARCHAR"`},
				GranteeName: "ANALYST",
			},
			wantGrant:  `GRANT USAGE ON PROCEDURE "DB"."S"."SP"(NUMBER, DOUBLE PRECISION, DOUBLE PRECISION, CHARACTER VARYING(50)) TO ROLE "ANALYST"`,
			wantRevoke: `REVOKE USAGE ON PROCEDURE "DB"."S"."SP"(NUMBER, DOUBLE PRECISION, DOUBLE PRECISION, CHARACTER VARYING(50)) FROM ROLE "ANALYST"`,
		},
		{
			name: "raw DMF callable name with named TABLE argument and column names",
			params: PrivilegeGrantParams{
				Privileges:  []string{"USAGE"},
				Target:      ObjectTarget{ObjectType: "DATA_METRIC_FUNCTION", RawName: `DB.S."MY_DMF(ARG_T TABLE(COL1 NUMBER, COL2 VARCHAR)):NUMBER"`},
				GranteeName: "ANALYST",
			},
			wantGrant:  `GRANT USAGE ON DATA METRIC FUNCTION "DB"."S"."MY_DMF"(TABLE(NUMBER, VARCHAR)) TO ROLE "ANALYST"`,
			wantRevoke: `REVOKE USAGE ON DATA METRIC FUNCTION "DB"."S"."MY_DMF"(TABLE(NUMBER, VARCHAR)) FROM ROLE "ANALYST"`,
		},
		{
			name: "database role membership from SHOW GRANTS TO ROLE",
			params: PrivilegeGrantParams{
				Privileges:  []string{"USAGE"},
				Target:      ObjectTarget{ObjectType: "DATABASE_ROLE", RawName: `"MY.DB".READER`},
				GranteeName: "ANALYST",
			},
			wantGrant:  `GRANT DATABASE ROLE "MY.DB"."READER" TO ROLE "ANALYST"`,
			wantRevoke: `REVOKE DATABASE ROLE "MY.DB"."READER" FROM ROLE "ANALYST"`,
		},
		{
			name: "database role membership with structured fields",
			params: PrivilegeGrantParams{
				Privileges:  []string{"USAGE"},
				Target:      ObjectTarget{ObjectType: "DATABASE ROLE", Database: "ANALYTICS", Name: "VIEWER"},
				GranteeName: "BI_ROLE",
			},
			wantGrant:  `GRANT DATABASE ROLE "ANALYTICS"."VIEWER" TO ROLE "BI_ROLE"`,
			wantRevoke: `REVOKE DATABASE ROLE "ANALYTICS"."VIEWER" FROM ROLE "BI_ROLE"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, err := BuildGrantPrivilegeSQL(tc.params)
			if err != nil {
				t.Fatalf("BuildGrantPrivilegeSQL error: %v", err)
			}
			if g != tc.wantGrant {
				t.Errorf("grant = %q, want %q", g, tc.wantGrant)
			}
			assertValidSnowflakeSQL(t, g)

			if !tc.skipRevoke {
				r, err := BuildRevokePrivilegeSQL(tc.params)
				if err != nil {
					t.Fatalf("BuildRevokePrivilegeSQL error: %v", err)
				}
				if r != tc.wantRevoke {
					t.Errorf("revoke = %q, want %q", r, tc.wantRevoke)
				}
				assertValidSnowflakeSQL(t, r)
			}
		})
	}
}

func TestBuildPrivilegeSQLValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		fn      func() (string, error)
		wantSub string
	}{
		{
			name: "empty privileges",
			fn: func() (string, error) {
				return BuildGrantPrivilegeSQL(PrivilegeGrantParams{
					Target: ObjectTarget{ObjectType: "ACCOUNT"}, GranteeName: "R",
				})
			},
			wantSub: "at least one privilege",
		},
		{
			name: "injection in privilege",
			fn: func() (string, error) {
				return BuildGrantPrivilegeSQL(PrivilegeGrantParams{
					Privileges: []string{"SELECT; DROP TABLE X"}, Target: ObjectTarget{ObjectType: "ACCOUNT"}, GranteeName: "R",
				})
			},
			wantSub: "invalid privilege",
		},
		{
			name: "grant ownership returns grant-specific message",
			fn: func() (string, error) {
				return BuildGrantPrivilegeSQL(PrivilegeGrantParams{
					Privileges: []string{"OWNERSHIP"}, Target: ObjectTarget{ObjectType: "WAREHOUSE", Name: "WH"}, GranteeName: "R",
				})
			},
			wantSub: "OWNERSHIP is not supported here",
		},
		{
			name: "revoke ownership rejected",
			fn: func() (string, error) {
				return BuildRevokePrivilegeSQL(PrivilegeGrantParams{
					Privileges: []string{"OWNERSHIP"}, Target: ObjectTarget{ObjectType: "WAREHOUSE", Name: "WH"}, GranteeName: "R",
				})
			},
			wantSub: "OWNERSHIP cannot be revoked",
		},
		{
			name: "grant database role rejects WITH GRANT OPTION",
			fn: func() (string, error) {
				return BuildGrantPrivilegeSQL(PrivilegeGrantParams{
					Privileges:      []string{"USAGE"},
					Target:          ObjectTarget{ObjectType: "DATABASE ROLE", Database: "DB", Name: "R1"},
					GranteeName:     "ANALYST",
					WithGrantOption: true,
				})
			},
			wantSub: "WITH GRANT OPTION is not supported for GRANT DATABASE ROLE",
		},
		{
			name: "revoke database role rejects CASCADE",
			fn: func() (string, error) {
				return BuildRevokePrivilegeSQL(PrivilegeGrantParams{
					Privileges:  []string{"USAGE"},
					Target:      ObjectTarget{ObjectType: "DATABASE ROLE", Database: "DB", Name: "R1"},
					GranteeName: "ANALYST",
					CascadeMode: "CASCADE",
				})
			},
			wantSub: "CASCADE/RESTRICT is not supported for REVOKE DATABASE ROLE",
		},
		{
			name: "future schemas in schema rejected",
			fn: func() (string, error) {
				return BuildGrantPrivilegeSQL(PrivilegeGrantParams{
					Privileges:       []string{"USAGE"},
					Target:           ObjectTarget{Database: "DB", Schema: "S"},
					GranteeName:      "R",
					IsFuture:         true,
					FutureScope:      "SCHEMA",
					FutureObjectType: "SCHEMAS",
				})
			},
			wantSub: "not supported at schema scope",
		},
		{
			name: "cascade on future revoke rejected",
			fn: func() (string, error) {
				return BuildRevokePrivilegeSQL(PrivilegeGrantParams{
					Privileges:       []string{"SELECT"},
					Target:           ObjectTarget{Database: "DB", Schema: "S"},
					GranteeName:      "R",
					IsFuture:         true,
					FutureScope:      "SCHEMA",
					FutureObjectType: "TABLES",
					CascadeMode:      "CASCADE",
				})
			},
			wantSub: "not supported for REVOKE ON FUTURE",
		},
		{
			name: "injection in args rejected",
			fn: func() (string, error) {
				return BuildGrantPrivilegeSQL(PrivilegeGrantParams{
					Privileges:  []string{"USAGE"},
					Target:      ObjectTarget{ObjectType: "FUNCTION", Database: "DB", Schema: "S", Name: "F", Args: "NUMBER); DROP TABLE T --"},
					GranteeName: "R",
				})
			},
			wantSub: "invalid argument signature",
		},
		{
			name: "unqualified database role rejected",
			fn: func() (string, error) {
				return BuildGrantPrivilegeSQL(PrivilegeGrantParams{
					Privileges:  []string{"SELECT"},
					Target:      ObjectTarget{ObjectType: "TABLE", Database: "DB", Schema: "S", Name: "T"},
					GranteeKind: "DATABASE ROLE",
					GranteeName: "READER",
				})
			},
			wantSub: "PARENT.ROLE",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sql, err := tc.fn()
			if err == nil {
				t.Fatalf("expected error containing %q, got sql %q", tc.wantSub, sql)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestParseRoleGrants(t *testing.T) {
	if got := ParseRoleGrants(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil result should return empty non-nil slice, got %#v", got)
	}

	res := &snowflake.QueryResult{
		Columns: []string{"created_on", "role", "granted_to", "grantee_name", "granted_by"},
		Rows: [][]any{
			{"2026-01-01T00:00:00Z", "ANALYST", "USER", "JANE", "SECURITYADMIN"},
			{"2026-01-02T00:00:00Z", "ANALYST", "ROLE", "SYSADMIN", "SECURITYADMIN"},
		},
	}
	got := ParseRoleGrants(res)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Role != "ANALYST" || got[0].GrantedTo != "USER" || got[0].GranteeName != "JANE" || got[0].GrantedBy != "SECURITYADMIN" {
		t.Errorf("row 0 = %+v", got[0])
	}
	if got[1].GrantedTo != "ROLE" || got[1].GranteeName != "SYSADMIN" {
		t.Errorf("row 1 = %+v", got[1])
	}
}

func TestParsePrivilegeGrantsAndFutureGrants(t *testing.T) {
	if got := ParsePrivilegeGrants(nil, false); got == nil || len(got) != 0 {
		t.Fatalf("nil result should return empty non-nil slice, got %#v", got)
	}

	regular := &snowflake.QueryResult{
		Columns: []string{"created_on", "privilege", "granted_on", "name", "granted_to", "grantee_name", "grant_option", "granted_by"},
		Rows: [][]any{
			{"2026-01-01T00:00:00Z", "SELECT", "DYNAMIC_TABLE", "DB.PUB.DT1", "ROLE", "ANALYST", "true", "SYSADMIN"},
			{"2026-01-02T00:00:00Z", "USAGE", "ROLE", "CHILD_ROLE", "ROLE", "PARENT_ROLE", "false", "SECURITYADMIN"},
		},
	}
	got := ParsePrivilegeGrants(regular, false)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].GrantedOn != "DYNAMIC TABLE" || !got[0].GrantOption || got[0].IsFuture {
		t.Errorf("regular row 0 = %+v", got[0])
	}
	if got[1].GrantedOn != "ROLE" || got[1].Privilege != "USAGE" || got[1].ObjectName != "CHILD_ROLE" {
		t.Errorf("regular row 1 = %+v", got[1])
	}

	// SHOW FUTURE GRANTS uses `grant_on` and `grant_to`.
	future := &snowflake.QueryResult{
		Columns: []string{"created_on", "privilege", "grant_on", "name", "grant_to", "grantee_name", "grant_option"},
		Rows: [][]any{
			{"2026-01-03T00:00:00Z", "SELECT", "TABLE", `"MY.DB".PUBLIC.<TABLE>`, "ROLE", "ANALYST", "true"},
			{"2026-01-04T00:00:00Z", "USAGE", "SCHEMA", `ANALYTICS.<SCHEMA>`, "ROLE", "READER", "false"},
		},
	}
	fgot := ParsePrivilegeGrants(future, true)
	if len(fgot) != 2 {
		t.Fatalf("future len = %d, want 2", len(fgot))
	}
	if !fgot[0].IsFuture || fgot[0].GrantedOn != "TABLE" || fgot[0].FutureScope != ScopeSchema || fgot[0].FutureDB != "MY.DB" || fgot[0].FutureSchema != "PUBLIC" || !fgot[0].GrantOption {
		t.Errorf("future row 0 = %+v", fgot[0])
	}
	if !fgot[1].IsFuture || fgot[1].GrantedOn != "SCHEMA" || fgot[1].FutureScope != ScopeDatabase || fgot[1].FutureDB != "ANALYTICS" || fgot[1].FutureSchema != "" {
		t.Errorf("future row 1 = %+v", fgot[1])
	}
}

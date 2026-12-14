package sqleditor

import (
	"slices"
	"strings"
	"testing"
)

// TestIssue1103_AccessManagementAutocomplete verifies that GrammarExpectedAt
// and GetAutocompleteContext surface the right Keywords and kind-aware Kinds
// across access-management commands, including mid-statement privilege
// narrowing when `ON <object_type>` appears after the cursor.
func TestIssue1103_AccessManagementAutocomplete(t *testing.T) {
	tests := []struct {
		name         string
		sql          string // `|` marks cursor position (or end of string if omitted)
		wantKeywords []string
		notKeywords  []string
		wantKinds    []string
		notKinds     []string
	}{
		{
			name:        "GRANT ROLE | expects role kind, no TO keyword",
			sql:         "GRANT ROLE |",
			notKeywords: []string{"TO", "USER", "WITH"},
			wantKinds:   []string{"role"},
			notKinds:    []string{"identifier"},
		},
		{
			name:         "GRANT ROLE SYSADMIN TO | expects ROLE and USER keywords",
			sql:          "GRANT ROLE SYSADMIN TO |",
			wantKeywords: []string{"ROLE", "USER"},
			notKeywords:  []string{"SHARE", "APPLICATION", "DATABASE", "WITH"},
			notKinds:     []string{"identifier", "role", "user"},
		},
		{
			name:        "GRANT ROLE SYSADMIN TO USER | expects user kind only",
			sql:         "GRANT ROLE SYSADMIN TO USER |",
			notKeywords: []string{"WITH", "ROLE", "USER"},
			wantKinds:   []string{"user"},
			notKinds:    []string{"identifier", "role"},
		},
		{
			name:         "REVOKE ROLE SYSADMIN FROM | expects ROLE and USER keywords",
			sql:          "REVOKE ROLE SYSADMIN FROM |",
			wantKeywords: []string{"ROLE", "USER"},
			notKeywords:  []string{"CASCADE", "RESTRICT", "SHARE"},
		},
		{
			name:        "REVOKE ROLE SYSADMIN FROM USER | expects user kind",
			sql:         "REVOKE ROLE SYSADMIN FROM USER |",
			notKeywords: []string{"CASCADE", "RESTRICT"},
			wantKinds:   []string{"user"},
		},
		{
			name:         "mid-statement GRANT | ON WAREHOUSE narrows privileges via GetAutocompleteContext",
			sql:          "GRANT | ON WAREHOUSE my_wh TO ROLE analyst",
			wantKeywords: []string{"USAGE", "OPERATE", "MODIFY", "MONITOR", "ALL", "OWNERSHIP"},
			notKeywords:  []string{"SELECT", "INSERT", "DELETE", "TRUNCATE"},
		},
		{
			name:         "mid-statement GRANT | ON DATABASE ... TO SHARE narrows to share privileges",
			sql:          "GRANT | ON DATABASE my_db TO SHARE my_share",
			wantKeywords: []string{"USAGE", "REFERENCE_USAGE"},
			notKeywords:  []string{"SELECT", "MODIFY", "ALL", "OWNERSHIP"},
		},
		{
			name:         "SHOW GRANTS TO | expects grantee keywords",
			sql:          "SHOW GRANTS TO |",
			wantKeywords: []string{"ROLE", "DATABASE", "USER", "APPLICATION", "SERVICE", "SHARE"},
			notKinds:     []string{"identifier"},
		},
		{
			name:      "SHOW GRANTS TO USER | expects user kind",
			sql:       "SHOW GRANTS TO USER |",
			wantKinds: []string{"user"},
			notKinds:  []string{"identifier"},
		},
		{
			name:      "ALTER USER alice SET DEFAULT_ROLE = | expects role kind",
			sql:       "ALTER USER alice SET DEFAULT_ROLE = |",
			wantKinds: []string{"role"},
			notKinds:  []string{"identifier"},
		},
		{
			name:         "USE SECONDARY ROLES | expects ALL, NONE, and role kind",
			sql:          "USE SECONDARY ROLES |",
			wantKeywords: []string{"ALL", "NONE"},
			wantKinds:    []string{"role"},
			notKinds:     []string{"identifier"},
		},
		{
			name:      "multi-statement SQL uses cursor statement",
			sql:       "SELECT 1;\nGRANT ROLE SYSADMIN TO USER |",
			wantKinds: []string{"user"},
			notKinds:  []string{"identifier"},
		},
		// ── DESC / DESCRIBE completion (issue #1103 comment) ──
		{
			name:         "desc | offers object-kind keywords",
			sql:          "desc |",
			wantKeywords: []string{"TABLE", "VIEW", "SCHEMA", "DATABASE", "WAREHOUSE", "STAGE", "FUNCTION", "PROCEDURE", "USER"},
			notKinds:     []string{"identifier"},
		},
		{
			name:         "DESCRIBE | offers object-kind keywords",
			sql:          "DESCRIBE |",
			wantKeywords: []string{"TABLE", "VIEW", "SCHEMA", "DATABASE", "WAREHOUSE", "STAGE", "FUNCTION", "PROCEDURE", "USER"},
			notKinds:     []string{"identifier"},
		},
		{
			name:        "desc table | offers table kind (lower-case abbreviated)",
			sql:         "desc table |",
			notKeywords: []string{"TYPE", "COLUMNS", "STAGE"},
			wantKinds:   []string{"table"},
			notKinds:    []string{"identifier"},
		},
		{
			name:        "DESCRIBE TABLE | offers table kind (upper-case full)",
			sql:         "DESCRIBE TABLE |",
			notKeywords: []string{"TYPE", "COLUMNS", "STAGE"},
			wantKinds:   []string{"table"},
			notKinds:    []string{"identifier"},
		},
		{
			name:         "desc table xyz | offers TYPE keyword",
			sql:          "desc table xyz |",
			wantKeywords: []string{"TYPE"},
			notKinds:     []string{"table", "identifier"},
		},
		{
			name:      "desc view | offers view kind",
			sql:       "desc view |",
			wantKinds: []string{"view"},
			notKinds:  []string{"identifier"},
		},
		{
			name:      "desc schema | offers schema kind",
			sql:       "desc schema |",
			wantKinds: []string{"schema"},
			notKinds:  []string{"identifier"},
		},
		{
			name:      "desc database | offers database kind",
			sql:       "desc database |",
			wantKinds: []string{"database"},
			notKinds:  []string{"identifier"},
		},
		{
			name:      "desc warehouse | offers warehouse kind",
			sql:       "desc warehouse |",
			wantKinds: []string{"warehouse"},
			notKinds:  []string{"identifier"},
		},
		{
			name:      "desc stage | offers stage kind",
			sql:       "desc stage |",
			wantKinds: []string{"stage"},
			notKinds:  []string{"identifier"},
		},
		{
			name:      "desc function | offers function kind",
			sql:       "desc function |",
			wantKinds: []string{"function"},
			notKinds:  []string{"identifier"},
		},
		{
			name:      "desc procedure | offers procedure kind",
			sql:       "desc procedure |",
			wantKinds: []string{"procedure"},
			notKinds:  []string{"identifier"},
		},
		{
			name:      "desc stream | offers stream kind",
			sql:       "desc stream |",
			wantKinds: []string{"stream"},
			notKinds:  []string{"identifier"},
		},
		{
			name:      "desc task | offers task kind",
			sql:       "desc task |",
			wantKinds: []string{"task"},
			notKinds:  []string{"identifier"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sql := tt.sql
			offset := len([]rune(sql))
			if idx := strings.IndexByte(sql, '|'); idx >= 0 {
				offset = len([]rune(sql[:idx]))
				sql = sql[:idx] + sql[idx+1:]
			}
			ctx := GetAutocompleteContext(sql, offset)
			if ctx.GrammarExpected == nil {
				t.Fatalf("GetAutocompleteContext(%q, %d): expected non-nil GrammarExpected", sql, offset)
			}
			for _, kw := range tt.wantKeywords {
				if !grammarExpHas(ctx.GrammarExpected, kw) {
					t.Errorf("missing keyword %q in %+v", kw, ctx.GrammarExpected)
				}
			}
			for _, kw := range tt.notKeywords {
				if grammarExpHas(ctx.GrammarExpected, kw) {
					t.Errorf("unexpected keyword %q in %+v", kw, ctx.GrammarExpected)
				}
			}
			for _, k := range tt.wantKinds {
				if !grammarKindHas(ctx.GrammarExpected, k) {
					t.Errorf("missing kind %q in %+v", k, ctx.GrammarExpected)
				}
			}
			for _, k := range tt.notKinds {
				if grammarKindHas(ctx.GrammarExpected, k) {
					t.Errorf("unexpected kind %q in %+v", k, ctx.GrammarExpected)
				}
			}
		})
	}
}

// TestIssue1103_DescribeHover verifies end-to-end backend hover resolution for
// `desc` / `DESCRIBE` statements (both lower-case abbreviated and upper-case
// full spellings), including kind-disambiguation when a stream and table share
// a name, table/view flavor matching, callable kinds, qualified paths, and
// non-store kinds via GetExpectedKindsAtPosition.
func TestIssue1103_DescribeHover(t *testing.T) {
	sess := &SessionContext{Database: "ANALYTICS", Schema: "PUBLIC"}
	objects := []StoreObject{
		{DB: "ANALYTICS", Schema: "PUBLIC", Name: "XYZ", Kind: "TABLE"},
		{DB: "RAW", Schema: "LANDING", Name: "XYZ", Kind: "TABLE"},
		{DB: "ANALYTICS", Schema: "PUBLIC", Name: "DYN_T", Kind: "DYNAMIC TABLE"},
		{DB: "ANALYTICS", Schema: "PUBLIC", Name: "ORDERS", Kind: "TABLE"},
		{DB: "ANALYTICS", Schema: "PUBLIC", Name: "ORDERS", Kind: "STREAM"},
		{DB: "ANALYTICS", Schema: "PUBLIC", Name: "V_ORDERS", Kind: "VIEW"},
		{DB: "ANALYTICS", Schema: "PUBLIC", Name: "MV_ORDERS", Kind: "MATERIALIZED VIEW"},
		{DB: "ANALYTICS", Schema: "PUBLIC", Name: "MY_STAGE", Kind: "STAGE"},
		{DB: "ANALYTICS", Schema: "PUBLIC", Name: "MY_FN", Kind: "FUNCTION"},
		{DB: "ANALYTICS", Schema: "PUBLIC", Name: "MY_PROC", Kind: "PROCEDURE"},
	}

	// Helper: `|` marks the 1-based hover column inside the SQL snippet.
	splitCursor := func(s string) (string, int, int) {
		idx := strings.IndexByte(s, '|')
		if idx < 0 {
			t.Fatalf("missing | cursor marker in %q", s)
		}
		before := s[:idx]
		line := strings.Count(before, "\n") + 1
		lastNL := strings.LastIndexByte(before, '\n')
		col := len(before) - lastNL // 1-based UTF-16 column (ASCII)
		return s[:idx] + s[idx+1:], line, col
	}

	storeCases := []struct {
		name      string
		sql       string
		wantKind  string
		wantDB    string
		wantSch   string
		wantName  string
		wantExp   string
	}{
		{
			name:     "desc table xyz; (lower-case abbreviated)",
			sql:      "desc table x|yz;",
			wantKind: "TABLE", wantDB: "ANALYTICS", wantSch: "PUBLIC", wantName: "XYZ", wantExp: "table",
		},
		{
			name:     "DESCRIBE TABLE xyz; (upper-case full)",
			sql:      "DESCRIBE TABLE x|yz;",
			wantKind: "TABLE", wantDB: "ANALYTICS", wantSch: "PUBLIC", wantName: "XYZ", wantExp: "table",
		},
		{
			name:     "desc table qualified 3-part raw.landing.xyz;",
			sql:      "desc table raw.landing.x|yz;",
			wantKind: "TABLE", wantDB: "RAW", wantSch: "LANDING", wantName: "XYZ", wantExp: "table",
		},
		{
			name:     "desc table matches DYNAMIC TABLE flavor",
			sql:      "desc table dyn|_t;",
			wantKind: "DYNAMIC TABLE", wantDB: "ANALYTICS", wantSch: "PUBLIC", wantName: "DYN_T", wantExp: "table",
		},
		{
			name:     "desc view matches MATERIALIZED VIEW flavor",
			sql:      "desc view mv|_orders;",
			wantKind: "MATERIALIZED VIEW", wantDB: "ANALYTICS", wantSch: "PUBLIC", wantName: "MV_ORDERS", wantExp: "view",
		},
		{
			name:     "desc stream orders; prefers STREAM over same-named TABLE",
			sql:      "desc stream ord|ers;",
			wantKind: "STREAM", wantDB: "ANALYTICS", wantSch: "PUBLIC", wantName: "ORDERS", wantExp: "stream",
		},
		{
			name:     "desc table orders; prefers TABLE over same-named STREAM",
			sql:      "desc table ord|ers;",
			wantKind: "TABLE", wantDB: "ANALYTICS", wantSch: "PUBLIC", wantName: "ORDERS", wantExp: "table",
		},
		{
			name:     "desc stage my_stage;",
			sql:      "desc stage my|_stage;",
			wantKind: "STAGE", wantDB: "ANALYTICS", wantSch: "PUBLIC", wantName: "MY_STAGE", wantExp: "stage",
		},
		{
			name:     "desc function my_fn(INT); resolves callable FUNCTION when preferred",
			sql:      "desc function my|_fn(INT);",
			wantKind: "FUNCTION", wantDB: "ANALYTICS", wantSch: "PUBLIC", wantName: "MY_FN", wantExp: "function",
		},
		{
			name:     "DESCRIBE PROCEDURE my_proc(); resolves callable PROCEDURE when preferred",
			sql:      "DESCRIBE PROCEDURE my|_proc();",
			wantKind: "PROCEDURE", wantDB: "ANALYTICS", wantSch: "PUBLIC", wantName: "MY_PROC", wantExp: "procedure",
		},
		{
			name:     "multi-statement file resolves desc table on line 2",
			sql:      "SELECT 1;\ndesc table x|yz;",
			wantKind: "TABLE", wantDB: "ANALYTICS", wantSch: "PUBLIC", wantName: "XYZ", wantExp: "table",
		},
	}

	for _, tc := range storeCases {
		t.Run(tc.name, func(t *testing.T) {
			sql, line, col := splitCursor(tc.sql)
			parts := GetIdentifierAtColumn(sql, line, col)
			if len(parts) == 0 {
				t.Fatalf("GetIdentifierAtColumn(%q, %d, %d) returned empty", sql, line, col)
			}
			expKinds := GetExpectedKindsAtPosition(sql, line, col)
			if !slices.Contains(expKinds, tc.wantExp) {
				t.Fatalf("GetExpectedKindsAtPosition(%q, %d, %d) = %v; want %q", sql, line, col, expKinds, tc.wantExp)
			}
			got := ResolveStoreObjectWithKinds(parts, expKinds, objects, nil, sess)
			if !got.Found {
				t.Fatalf("ResolveStoreObjectWithKinds(%+v, %v) not found", parts, expKinds)
			}
			if got.Kind != tc.wantKind || got.DB != tc.wantDB || got.Schema != tc.wantSch || got.Name != tc.wantName {
				t.Errorf("got %+v; want {DB:%s Schema:%s Kind:%s Name:%s}", got, tc.wantDB, tc.wantSch, tc.wantKind, tc.wantName)
			}
		})
	}

	// Verify bare ResolveStoreObject (preferredKinds=nil) still excludes callables.
	if got := ResolveStoreObject(bareParts("MY_FN"), objects, nil, sess); got.Found {
		t.Errorf("ResolveStoreObject without preferredKinds must still exclude FUNCTION, got %+v", got)
	}

	// Non-store kinds & trailing-dot chains reported by GetExpectedKindsAtPosition.
	kindCases := []struct {
		name string
		sql  string
		want string
	}{
		{"desc database my_db", "desc database my|_db;", "database"},
		{"DESCRIBE SCHEMA db.sch", "DESCRIBE SCHEMA my_db.my|_sch;", "schema"},
		{"desc warehouse compute_wh", "desc warehouse compute|_wh;", "warehouse"},
		{"desc user video_user", "desc user video|_user;", "user"},
		{"desc share outbound", "desc share out|bound;", "share"},
		{"trailing dot desc table db.sch.|", "desc table raw.landing.|", "table"},
		{"trailing dot desc stage db.sch.|", "desc stage raw.landing.|", "stage"},
		{"GRANT ROLE sysadmin hover", "GRANT ROLE sys|admin TO USER video_user;", "role"},
		{"GRANT ROLE ... TO USER hover", "GRANT ROLE sysadmin TO USER video|_user;", "user"},
	}
	for _, tc := range kindCases {
		t.Run(tc.name, func(t *testing.T) {
			sql, line, col := splitCursor(tc.sql)
			got := GetExpectedKindsAtPosition(sql, line, col)
			if !slices.Contains(got, tc.want) {
				t.Errorf("GetExpectedKindsAtPosition(%q, %d, %d) = %v; want %q", sql, line, col, got, tc.want)
			}
		})
	}
}

func TestIssue1103_DescribeParseJoinTables(t *testing.T) {
	t.Run("captures desc/DESCRIBE table and view refs without swallowing TYPE as alias", func(t *testing.T) {
		sql := "desc table raw.landing.xyz;\nDESCRIBE TABLE analytics.public.orders TYPE = COLUMNS;\ndesc dynamic table dyn_t;\ndesc view v_orders;"
		refs := ParseJoinTables(sql)
		if len(refs) != 4 {
			t.Fatalf("ParseJoinTables returned %d refs %+v; want 4", len(refs), refs)
		}
		if refs[0].DB != "RAW" || refs[0].Schema != "LANDING" || refs[0].Name != "XYZ" || refs[0].Alias != "" {
			t.Errorf("ref[0] = %+v; want RAW.LANDING.XYZ with empty alias", refs[0])
		}
		if refs[1].DB != "ANALYTICS" || refs[1].Schema != "PUBLIC" || refs[1].Name != "ORDERS" || refs[1].Alias != "" {
			t.Errorf("ref[1] = %+v; want ANALYTICS.PUBLIC.ORDERS with empty alias", refs[1])
		}
		if refs[2].Name != "DYN_T" || refs[2].Alias != "" {
			t.Errorf("ref[2] = %+v; want DYN_T with empty alias", refs[2])
		}
		if refs[3].Name != "V_ORDERS" || refs[3].Alias != "" {
			t.Errorf("ref[3] = %+v; want V_ORDERS with empty alias", refs[3])
		}
	})

	t.Run("does not confuse ORDER BY col DESC with DESCRIBE", func(t *testing.T) {
		refs := ParseJoinTables("SELECT a FROM orders ORDER BY a DESC")
		if len(refs) != 1 || refs[0].Name != "ORDERS" {
			t.Errorf("ParseJoinTables on ORDER BY DESC = %+v; want only [ORDERS]", refs)
		}
	})
}

func TestIssue1103_ScriptingNeedsColonDesc(t *testing.T) {
	if !scriptingNeedsColon("BEGIN\n  DESC TABLE ") {
		t.Error("expected scriptingNeedsColon to be true inside statement-leading `DESC TABLE `")
	}
	if !scriptingNeedsColon("BEGIN\n  DESCRIBE TABLE ") {
		t.Error("expected scriptingNeedsColon to be true inside statement-leading `DESCRIBE TABLE `")
	}
	if scriptingNeedsColon("BEGIN\n  LET x := 1;\n  IF (x = 1) THEN\n    RETURN ") {
		// Sanity: RETURN is not in colonRequiredKeywords.
		t.Error("unexpected scriptingNeedsColon true for RETURN")
	}
	if scriptingNeedsColon("BEGIN\n  IF (a = 1 ORDER BY a DESC ") {
		t.Error("ORDER BY a DESC must not trigger statement-leading DESC colon rule")
	}
}

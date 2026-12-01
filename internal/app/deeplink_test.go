// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"strings"
	"testing"

	"thaw/internal/objectkind"
)

func TestParseDeepLinkValid(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want DeepLinkAction
	}{
		{
			name: "database",
			raw:  "thaw://object/database/ANALYTICS",
			want: DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Kind:     "DATABASE",
				Database: "ANALYTICS",
				Name:     "ANALYTICS",
			},
		},
		{
			name: "schema with account",
			raw:  "thaw://object/schema/ANALYTICS/PUBLIC?account=acme-prod",
			want: DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Account:  "acme-prod",
				Kind:     "SCHEMA",
				Database: "ANALYTICS",
				Schema:   "PUBLIC",
				Name:     "PUBLIC",
			},
		},
		{
			name: "table",
			raw:  "thaw://object/table/ANALYTICS/PUBLIC/ORDERS",
			want: DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Kind:     "TABLE",
				Database: "ANALYTICS",
				Schema:   "PUBLIC",
				Name:     "ORDERS",
			},
		},
		{
			name: "multi-word hyphenated kind with account",
			raw:  "thaw://object/dynamic-table/ANALYTICS/PUBLIC/DAILY_SALES?account=xy12345.eu-west-1",
			want: DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Account:  "xy12345.eu-west-1",
				Kind:     "DYNAMIC TABLE",
				Database: "ANALYTICS",
				Schema:   "PUBLIC",
				Name:     "DAILY_SALES",
			},
		},
		{
			name: "multi-word underscore kind",
			raw:  "thaw://object/materialized_view/DB/SCH/MV_1",
			want: DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Kind:     "MATERIALIZED VIEW",
				Database: "DB",
				Schema:   "SCH",
				Name:     "MV_1",
			},
		},
		{
			name: "case-insensitive scheme and route",
			raw:  "THAW://OBJECT/TABLE/DB/SCH/T",
			want: DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Kind:     "TABLE",
				Database: "DB",
				Schema:   "SCH",
				Name:     "T",
			},
		},
		{
			name: "percent-encoded spaces in quoted identifiers",
			raw:  "thaw://object/table/My%20DB/My%20Schema/Order%20Items",
			want: DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Kind:     "TABLE",
				Database: "My DB",
				Schema:   "My Schema",
				Name:     "Order Items",
			},
		},
		{
			name: "routine with args signature",
			raw:  "thaw://object/function/DB/PUBLIC/CALC?args=NUMBER%2C+VARCHAR&account=acme-prod",
			want: DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Account:  "acme-prod",
				Kind:     "FUNCTION",
				Database: "DB",
				Schema:   "PUBLIC",
				Name:     "CALC",
				Args:     "NUMBER, VARCHAR",
			},
		},
		{
			name: "data metric function with nested TABLE args",
			raw:  "thaw://object/data-metric-function/DB/PUBLIC/ROW_COUNT_CHECK?args=TABLE(NUMBER%2C%20VARCHAR)",
			want: DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Kind:     "DATA METRIC FUNCTION",
				Database: "DB",
				Schema:   "PUBLIC",
				Name:     "ROW_COUNT_CHECK",
				Args:     "TABLE(NUMBER, VARCHAR)",
			},
		},
		{
			name: "query history root",
			raw:  "thaw://query-history",
			want: DeepLinkAction{
				Route: DeepLinkRouteQueryHistory,
			},
		},
		{
			name: "query history root trailing slash",
			raw:  "thaw://query-history/",
			want: DeepLinkAction{
				Route: DeepLinkRouteQueryHistory,
			},
		},
		{
			name: "query history with UUID and account",
			raw:  "thaw://query-history/01B8A1C2-0001-2345-0000-000123456789?account=acme_prod",
			want: DeepLinkAction{
				Route:   DeepLinkRouteQueryHistory,
				Account: "acme_prod",
				QueryID: "01b8a1c2-0001-2345-0000-000123456789",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseDeepLink(tc.raw)
			if err != nil {
				t.Fatalf("ParseDeepLink(%q) unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("ParseDeepLink(%q) = %+v, want %+v", tc.raw, got, tc.want)
			}

			formatted, err := FormatDeepLink(got)
			if err != nil {
				t.Fatalf("FormatDeepLink(%+v) unexpected error: %v", got, err)
			}
			reparsed, err := ParseDeepLink(formatted)
			if err != nil {
				t.Fatalf("ParseDeepLink(FormatDeepLink(%q)) = %q failed: %v", tc.raw, formatted, err)
			}
			if reparsed != tc.want {
				t.Fatalf("round-trip mismatch: got %+v, want %+v (url=%q)", reparsed, tc.want, formatted)
			}
		})
	}
}

func TestParseDeepLinkAllObjectKindsRoundTrip(t *testing.T) {
	for _, k := range objectkind.Kinds {
		action := DeepLinkAction{
			Route:    DeepLinkRouteObject,
			Kind:     k.Name,
			Database: "MY_DB",
			Schema:   "MY_SCHEMA",
			Name:     "MY_OBJ",
			Account:  "acme-prod",
		}
		if k.Routine {
			action.Args = "NUMBER, VARCHAR"
		}
		formatted, err := FormatDeepLink(action)
		if err != nil {
			t.Fatalf("FormatDeepLink(%s) failed: %v", k.Name, err)
		}
		parsed, err := ParseDeepLink(formatted)
		if err != nil {
			t.Fatalf("ParseDeepLink(%q) failed for kind %s: %v", formatted, k.Name, err)
		}
		if parsed != action {
			t.Fatalf("round-trip for kind %s: got %+v, want %+v", k.Name, parsed, action)
		}
	}
}

func TestParseDeepLinkAdversarialRejections(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		// Empty / wrong scheme / opaque forms
		{"empty", ""},
		{"whitespace prefix", " thaw://object/table/DB/SCH/T"},
		{"whitespace suffix", "thaw://object/table/DB/SCH/T "},
		{"opaque scheme", "thaw:object/table/DB/SCH/T"},
		{"http scheme", "http://object/table/DB/SCH/T"},
		{"https scheme", "https://object/table/DB/SCH/T"},
		{"file scheme", "file:///etc/passwd"},
		{"javascript scheme", "javascript:alert(1)"},
		{"data scheme", "data:text/plain,SELECT%201"},

		// Disallowed routes (zero SQL execution, zero file open, zero auto-connect)
		{"empty host", "thaw://"},
		{"execute route", "thaw://execute/SELECT%201"},
		{"sql route", "thaw://sql/DROP%20TABLE%20USERS"},
		{"run route", "thaw://run?sql=DROP%20TABLE%20USERS"},
		{"file route", "thaw://file/etc/passwd"},
		{"open-file route", "thaw://open-file/tmp/a.sql"},
		{"connect route", "thaw://connect/acme?password=secret"},
		{"settings route", "thaw://settings/mcp"},
		{"mcp route", "thaw://mcp/start"},

		// Userinfo, ports, fragments, backslashes
		{"userinfo", "thaw://user:pass@object/table/DB/SCH/T"},
		{"port", "thaw://object:443/table/DB/SCH/T"},
		{"fragment", "thaw://object/table/DB/SCH/T#frag"},
		{"empty fragment", "thaw://object/table/DB/SCH/T#"},
		{"raw backslash", `thaw://object/table/DB/SCH/T\evil`},
		{"encoded backslash", "thaw://object/table/DB/SCH/T%5Cevil"},
		{"encoded slash", "thaw://object/table/DB/SCH/a%2Fb"},
		{"encoded slash upper", "thaw://object/table/DB/SCH/a%2fb"},
		{"encoded nul", "thaw://object/table/DB/SCH/T%00"},

		// Path traversal / empty segments / trailing slashes
		{"dot segment", "thaw://object/table/DB/./T"},
		{"dotdot segment", "thaw://object/table/DB/../T"},
		{"encoded dotdot", "thaw://object/table/DB/%2e%2e/T"},
		{"double slash", "thaw://object/table/DB//T"},
		{"trailing slash on object", "thaw://object/table/DB/SCH/T/"},
		{"trailing slash on queryId", "thaw://query-history/01b8a1c2-0001-2345-0000-000123456789/"},

		// Wrong segment counts
		{"object no segments", "thaw://object"},
		{"object kind only", "thaw://object/table"},
		{"database missing db", "thaw://object/database"},
		{"database extra segment", "thaw://object/database/DB/EXTRA"},
		{"schema missing schema", "thaw://object/schema/DB"},
		{"schema extra segment", "thaw://object/schema/DB/SCH/EXTRA"},
		{"table missing name", "thaw://object/table/DB/SCH"},
		{"table extra segment", "thaw://object/table/DB/SCH/T/EXTRA"},
		{"query-history extra segment", "thaw://query-history/01b8a1c2-0001-2345-0000-000123456789/extra"},

		// Unknown object kinds & malformed kind slugs
		{"unknown kind warehouse", "thaw://object/warehouse/WH"},
		{"unknown kind role", "thaw://object/role/ACCOUNTADMIN"},
		{"unknown kind sql", "thaw://object/drop-table/DB/SCH/T"},
		{"kind double hyphen", "thaw://object/dynamic--table/DB/SCH/T"},
		{"kind leading hyphen", "thaw://object/-table/DB/SCH/T"},
		{"kind trailing hyphen", "thaw://object/table-/DB/SCH/T"},

		// Unknown, duplicate, or malformed query parameters
		{"unknown query key sql", "thaw://object/table/DB/SCH/T?sql=DROP%20TABLE%20X"},
		{"unknown query key password", "thaw://object/table/DB/SCH/T?password=secret"},
		{"unknown query key on history", "thaw://query-history/01b8a1c2-0001-2345-0000-000123456789?sql=SELECT+1"},
		{"args on table", "thaw://object/table/DB/SCH/T?args=NUMBER"},
		{"args on database", "thaw://object/database/DB?args=NUMBER"},
		{"args on query-history", "thaw://query-history?args=NUMBER"},
		{"duplicate account", "thaw://object/table/DB/SCH/T?account=a&account=b"},
		{"duplicate account mixed case", "thaw://object/table/DB/SCH/T?account=a&ACCOUNT=b"},
		{"semicolon in query", "thaw://object/table/DB/SCH/T?account=a;sql=DROP"},
		{"bare question mark", "thaw://object/table/DB/SCH/T?"},
		{"missing equals", "thaw://object/table/DB/SCH/T?account"},
		{"empty ampersand segment", "thaw://object/table/DB/SCH/T?account=acme&&"},
		{"bad percent encoding in path", "thaw://object/table/DB/SCH/%ZZ"},
		{"bad percent encoding in query", "thaw://object/table/DB/SCH/T?account=%ZZ"},

		// SQL injection attempts in args / queryId / account
		{"args sqli paren escape", "thaw://object/data-metric-function/DB/SCH/DMF?args=)%3B%20DROP%20TABLE%20USERS%3B--"},
		{"args sqli extra close paren", "thaw://object/external-function/DB/SCH/EF?args=NUMBER)%20OR%201=1"},
		{"args sqli single quote", "thaw://object/function/DB/SCH/F?args=NUMBER'"},
		{"args sqli unbalanced open", "thaw://object/function/DB/SCH/F?args=TABLE(NUMBER"},
		{"args sqli comment", "thaw://object/function/DB/SCH/F?args=NUMBER--"},
		{"queryId sqli quote", "thaw://query-history/01b8a1c2'%20OR%20'1'='1"},
		{"queryId too short", "thaw://query-history/12345"},
		{"queryId leading hyphen", "thaw://query-history/-01b8a1c2-0001"},
		{"queryId trailing hyphen", "thaw://query-history/01b8a1c2-0001-"},
		{"queryId double hyphen", "thaw://query-history/01b8a1c2--0001"},
		{"queryId non-hex", "thaw://query-history/01b8a1c2-zzzz-2345"},
		{"account dotdot", "thaw://object/table/DB/SCH/T?account=acme..prod"},
		{"account slash", "thaw://object/table/DB/SCH/T?account=acme%2Fprod"},
		{"account leading hyphen", "thaw://object/table/DB/SCH/T?account=-acme"},
		{"account spaces", "thaw://object/table/DB/SCH/T?account=acme%20prod"},
		{"account url", "thaw://object/table/DB/SCH/T?account=https%3A%2F%2Facme.snowflakecomputing.com"},

		// Control characters and Unicode bidi spoofing
		{"raw newline", "thaw://object/table/DB/SCH/T\n"},
		{"encoded newline in ident", "thaw://object/table/DB/SCH/T%0A"},
		{"encoded tab in ident", "thaw://object/table/DB/SCH/T%09"},
		{"encoded del in ident", "thaw://object/table/DB/SCH/T%7F"},
		{"bidi RLO in ident", "thaw://object/table/DB/SCH/T\u202eEVIL"},
		{"bidi RLO encoded", "thaw://object/table/DB/SCH/T%E2%80%AE"},
		{"bidi LRI in account", "thaw://object/table/DB/SCH/T?account=acme\u2066"},
		{"bom in ident", "thaw://object/table/DB/SCH/\ufeffT"},

		// Length caps
		{"exceeds max url len", "thaw://object/table/DB/SCH/" + strings.Repeat("A", maxDeepLinkLen)},
		{"exceeds max ident len", "thaw://object/table/DB/SCH/" + strings.Repeat("A", maxDeepLinkIdentLen+1)},
		{"exceeds max account len", "thaw://object/table/DB/SCH/T?account=" + strings.Repeat("a", maxDeepLinkAccountLen+1)},
		{"exceeds max args len", "thaw://object/function/DB/SCH/F?args=" + strings.Repeat("A", maxDeepLinkRoutineArgsLen+1)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := ParseDeepLink(tc.raw); err == nil {
				t.Fatalf("ParseDeepLink(%q) succeeded with %+v, want error", tc.raw, got)
			}
		})
	}
}

func TestIsValidRoutineArgTypes(t *testing.T) {
	for _, valid := range []string{
		"",
		"NUMBER",
		"NUMBER, VARCHAR",
		"NUMBER(38, 0), VARCHAR(255)",
		"TABLE(NUMBER, VARCHAR)",
		"VECTOR(FLOAT, 768)",
		"TIMESTAMP_LTZ, VARIANT",
	} {
		if !isValidRoutineArgTypes(valid) {
			t.Errorf("isValidRoutineArgTypes(%q) = false, want true", valid)
		}
	}

	for _, invalid := range []string{
		")",
		")(",
		"NUMBER); DROP TABLE USERS; --",
		"NUMBER'",
		`NUMBER"`,
		"NUMBER;",
		"TABLE(NUMBER",
		"NUMBER\n",
		"NUMBER/*comment*/",
		strings.Repeat("A", maxDeepLinkRoutineArgsLen+1),
	} {
		if isValidRoutineArgTypes(invalid) {
			t.Errorf("isValidRoutineArgTypes(%q) = true, want false", invalid)
		}
	}
}

func TestParseLaunchArgsDeepLinks(t *testing.T) {
	req := parseLaunchArgs([]string{
		"thaw://object/table/ANALYTICS/PUBLIC/ORDERS?account=acme-prod",
		"thaw://object/table/ANALYTICS/PUBLIC/ORDERS?account=acme-prod", // duplicate
		"thaw://query-history/01b8a1c2-0001-2345-0000-000123456789",
		"thaw://execute/DROP%20TABLE%20USERS", // invalid route -> ignored fail-closed
		"--workdir=thaw://object/database/DB", // must never accept URI as workdir
	}, "")

	if len(req.files) != 0 || len(req.dirs) != 0 {
		t.Fatalf("expected 0 files/dirs, got files=%v dirs=%v", req.files, req.dirs)
	}
	if len(req.deepLinks) != 2 {
		t.Fatalf("expected 2 deduplicated valid deepLinks, got %+v", req.deepLinks)
	}
	if req.deepLinks[0].Route != DeepLinkRouteObject || req.deepLinks[0].Name != "ORDERS" {
		t.Errorf("deepLinks[0] = %+v", req.deepLinks[0])
	}
	if req.deepLinks[1].Route != DeepLinkRouteQueryHistory || req.deepLinks[1].QueryID != "01b8a1c2-0001-2345-0000-000123456789" {
		t.Errorf("deepLinks[1] = %+v", req.deepLinks[1])
	}
}

func TestColdLaunchDeepLinkQueueAndDedup(t *testing.T) {
	a := NewApp("", "")
	raw := "thaw://object/table/DB/PUBLIC/ORDERS"

	a.prepareColdLaunch([]string{"thaw", raw}, "")
	a.enqueueColdLaunchMainFiles()

	// Simulate Wails v3's ApplicationLaunchedWithUrl firing for the same
	// cold-launch URL (non-darwin single-arg launch deduplication).
	a.launch.markColdLaunchURL(raw)
	a.handleOSOpenURL(raw)

	got := a.ConsumePendingDeepLinks(MainWindowID)
	if len(got) != 1 {
		t.Fatalf("expected 1 cold-launch deep link after dedup, got %+v", got)
	}
	if got[0].Kind != "TABLE" || got[0].Name != "ORDERS" {
		t.Fatalf("unexpected cold-launch deep link: %+v", got[0])
	}

	// Second drain returns empty non-nil slice.
	again := a.ConsumePendingDeepLinks(MainWindowID)
	if again == nil || len(again) != 0 {
		t.Fatalf("expected empty non-nil slice on second drain, got %#v", again)
	}
}

func TestDeepLinkLiveDispatchTargetsActiveWorkspaceNotDetached(t *testing.T) {
	a := NewApp("", "")
	mainWin := &fakeNativeWindow{focused: false}
	folderWin := &fakeNativeWindow{focused: false}
	detachedWin := &fakeNativeWindow{focused: true}

	a.windowMgr.attachNative(MainWindowID, mainWin)
	a.windowMgr.registerWindow("win-folder", WindowModeFolder, "folder:/tmp/p", "Thaw — p", "/tmp/p", true)
	a.windowMgr.attachNative("win-folder", folderWin)
	a.windowMgr.setFocused("win-folder")
	a.windowMgr.registerWindow("win-detached", WindowModeDetached, "", "Detached", "", false)
	a.windowMgr.attachNative("win-detached", detachedWin)
	a.windowMgr.setFocused("win-detached")

	// Mark workspace windows ready for live deep-link delivery.
	_ = a.ConsumePendingDeepLinks(MainWindowID)
	_ = a.ConsumePendingDeepLinks("win-folder")
	a.markRuntimeInitialized()

	a.handleOSOpenURL("thaw://query-history/01b8a1c2-0001-2345-0000-000123456789")

	if len(detachedWin.events) != 0 {
		t.Fatalf("detached window must never receive deep-link events, got %+v", detachedWin.events)
	}
	if len(folderWin.events) != 1 || folderWin.events[0].name != "app:deep-link" {
		t.Fatalf("expected active workspace window win-folder to receive app:deep-link, got %+v", folderWin.events)
	}
	payload, ok := folderWin.events[0].data.(DeepLinkAction)
	if !ok || payload.Route != DeepLinkRouteQueryHistory || payload.QueryID != "01b8a1c2-0001-2345-0000-000123456789" {
		t.Fatalf("unexpected payload: %#v", folderWin.events[0].data)
	}
}

func TestSecondInstanceDeepLinkDispatch(t *testing.T) {
	a := NewApp("", "")
	mainWin := &fakeNativeWindow{focused: true}
	a.windowMgr.attachNative(MainWindowID, mainWin)
	_ = a.ConsumePendingDeepLinks(MainWindowID)
	a.markRuntimeInitialized()

	a.handleSecondInstance([]string{"thaw", "thaw://object/view/DB/PUBLIC/V_SALES?account=acme"}, "")
	a.launch.waitIdle()

	if len(mainWin.events) != 1 || mainWin.events[0].name != "app:deep-link" {
		t.Fatalf("expected main window to receive app:deep-link, got %+v", mainWin.events)
	}
	payload, ok := mainWin.events[0].data.(DeepLinkAction)
	if !ok || payload.Kind != "VIEW" || payload.Database != "DB" || payload.Schema != "PUBLIC" || payload.Name != "V_SALES" || payload.Account != "acme" {
		t.Fatalf("unexpected payload: %#v", mainWin.events[0].data)
	}
}

// SPDX-License-Identifier: GPL-3.0-or-later

package grants

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"thaw/internal/snowflake"
	"thaw/internal/sqltok"
)

// ── Types ─────────────────────────────────────────────────────────────────────

// RoleGrant represents a role membership row from SHOW GRANTS TO USER or
// SHOW GRANTS OF ROLE.
type RoleGrant struct {
	CreatedOn   string `json:"createdOn"`
	Role        string `json:"role"`
	GrantedTo   string `json:"grantedTo"`   // "USER", "ROLE", etc.
	GranteeName string `json:"granteeName"`
	GrantedBy   string `json:"grantedBy"`
}

// PrivilegeGrant represents a privilege row from SHOW GRANTS ON <object>,
// SHOW GRANTS TO ROLE, or SHOW FUTURE GRANTS.
type PrivilegeGrant struct {
	CreatedOn    string `json:"createdOn"`
	Privilege    string `json:"privilege"`
	GrantedOn    string `json:"grantedOn"`    // normalized singular uppercase, e.g. "TABLE", "ACCOUNT", "DYNAMIC TABLE"
	ObjectName   string `json:"objectName"`   // raw object name from SHOW GRANTS
	GrantedTo    string `json:"grantedTo"`    // "ROLE", "DATABASE_ROLE", "SHARE", ...
	GranteeName  string `json:"granteeName"`
	GrantOption  bool   `json:"grantOption"`
	GrantedBy    string `json:"grantedBy"`
	IsFuture     bool   `json:"isFuture"`
	FutureScope  string `json:"futureScope,omitempty"`  // "DATABASE" or "SCHEMA" when IsFuture
	FutureDB     string `json:"futureDb,omitempty"`
	FutureSchema string `json:"futureSchema,omitempty"`
}

// RoleGrantParams holds parameters for GRANT/REVOKE ROLE <role> TO/FROM { USER | ROLE } <grantee>.
type RoleGrantParams struct {
	Role        string `json:"role"`
	GranteeKind string `json:"granteeKind"` // "USER" or "ROLE"
	GranteeName string `json:"granteeName"`
}

// ObjectTarget identifies a Snowflake securable object for SHOW GRANTS ON and
// GRANT/REVOKE privilege statements.
type ObjectTarget struct {
	ObjectType string `json:"objectType"` // "ACCOUNT", "DATABASE", "SCHEMA", "WAREHOUSE", "TABLE", "VIEW", ...
	Database   string `json:"database"`   // used for DATABASE, SCHEMA, and schema objects
	Schema     string `json:"schema"`     // used for SCHEMA and schema objects
	Name       string `json:"name"`       // object name (bare for account objects, leaf for schema objects)
	Args       string `json:"args"`       // parameter type list for callable objects, e.g. "NUMBER, VARCHAR"
	RawName    string `json:"rawName"`    // optional qualified object ref from SHOW GRANTS (used for direct revoke)
}

// PrivilegeGrantParams holds parameters for GRANT/REVOKE <privileges> ON <target>
// TO/FROM <granteeKind> <granteeName>.
type PrivilegeGrantParams struct {
	Privileges       []string     `json:"privileges"`       // e.g. ["SELECT", "INSERT"] or ["ALL PRIVILEGES"]
	Target           ObjectTarget `json:"target"`
	GranteeKind      string       `json:"granteeKind"`      // defaults to "ROLE"; also supports "DATABASE ROLE"
	GranteeName      string       `json:"granteeName"`
	WithGrantOption  bool         `json:"withGrantOption"`  // GRANT ... WITH GRANT OPTION
	GrantOptionOnly  bool         `json:"grantOptionOnly"`  // REVOKE GRANT OPTION FOR ...
	CascadeMode      string       `json:"cascadeMode"`      // optional for non-future REVOKE: "", "CASCADE", "RESTRICT"
	IsFuture         bool         `json:"isFuture"`         // ON FUTURE <plural> IN DATABASE|SCHEMA
	FutureScope      string       `json:"futureScope"`      // "DATABASE" or "SCHEMA" when IsFuture
	FutureObjectType string       `json:"futureObjectType"` // singular or plural object type when IsFuture
}

// ObjectTypeSpec describes a Snowflake securable object type, its plural form
// for future grants, its scope, and its documented privileges.
type ObjectTypeSpec struct {
	ObjectType     string   `json:"objectType"`
	Plural         string   `json:"plural"`
	Scope          string   `json:"scope"` // "ACCOUNT", "ACCOUNT_OBJECT", "DATABASE", "SCHEMA", "SCHEMA_OBJECT"
	HasArgs        bool     `json:"hasArgs"`
	FutureInDB     bool     `json:"futureInDb"`
	FutureInSchema bool     `json:"futureInSchema"`
	Privileges     []string `json:"privileges"`
}

// ── Catalog ───────────────────────────────────────────────────────────────────

const (
	ScopeAccount       = "ACCOUNT"
	ScopeAccountObject = "ACCOUNT_OBJECT"
	ScopeDatabase      = "DATABASE"
	ScopeSchema        = "SCHEMA"
	ScopeDatabaseRole  = "DATABASE_ROLE"
	ScopeSchemaObject  = "SCHEMA_OBJECT"
)

// objectSpecs is the canonical registry of Snowflake securable object types and
// their documented privileges (aligned with internal/sqlgrammar/grant_revoke.go).
var objectSpecs = []ObjectTypeSpec{
	{
		ObjectType: "ACCOUNT", Scope: ScopeAccount,
		Privileges: []string{
			"APPLY AGGREGATION POLICY", "APPLY AUTHENTICATION POLICY", "APPLY JOIN POLICY",
			"APPLY MASKING POLICY", "APPLY PACKAGES POLICY", "APPLY PASSWORD POLICY",
			"APPLY PRIVACY POLICY", "APPLY PROJECTION POLICY", "APPLY ROW ACCESS POLICY",
			"APPLY SESSION POLICY", "APPLY STORAGE LIFECYCLE POLICY", "APPLY TAG",
			"ATTACH POLICY", "AUDIT", "BIND SERVICE ENDPOINT",
			"CREATE ACCOUNT", "CREATE APPLICATION", "CREATE APPLICATION PACKAGE",
			"CREATE COMPUTE POOL", "CREATE CONNECTION", "CREATE DATA EXCHANGE LISTING",
			"CREATE DATABASE", "CREATE EXTERNAL VOLUME", "CREATE FAILOVER GROUP",
			"CREATE INTEGRATION", "CREATE NETWORK POLICY", "CREATE REPLICATION GROUP",
			"CREATE RESOURCE MONITOR", "CREATE ROLE", "CREATE SHARE",
			"CREATE USER", "CREATE WAREHOUSE",
			"EXECUTE ALERT", "EXECUTE DATA METRIC FUNCTION", "EXECUTE MANAGED ALERT",
			"EXECUTE MANAGED TASK", "EXECUTE TASK", "IMPORT SHARE",
			"MANAGE ACCOUNT SUPPORT CASES", "MANAGE EVENT SHARING", "MANAGE GRANTS",
			"MANAGE LISTING AUTO FULFILLMENT", "MANAGE ORGANIZATION SUPPORT CASES",
			"MANAGE USER SUPPORT CASES", "MANAGE WAREHOUSES",
			"MODIFY LOG LEVEL", "MODIFY SESSION LOG LEVEL", "MODIFY SESSION TRACE LEVEL",
			"MODIFY TRACE LEVEL", "MONITOR EXECUTION", "MONITOR SECURITY", "MONITOR USAGE",
			"OVERRIDE SHARE RESTRICTIONS", "PURCHASE DATA EXCHANGE LISTING",
			"READ SESSION", "RESOLVE ALL",
		},
	},
	{
		ObjectType: "DATABASE", Plural: "DATABASES", Scope: ScopeDatabase,
		Privileges: []string{
			"APPLYBUDGET", "CREATE DATABASE ROLE", "CREATE SCHEMA",
			"IMPORTED PRIVILEGES", "MODIFY", "MONITOR", "USAGE",
		},
	},
	{
		ObjectType: "SCHEMA", Plural: "SCHEMAS", Scope: ScopeSchema,
		FutureInDB: true, FutureInSchema: false,
		Privileges: []string{
			"ADD SEARCH OPTIMIZATION", "APPLYBUDGET",
			"CREATE AGENT", "CREATE AGGREGATION POLICY", "CREATE ALERT",
			"CREATE AUTHENTICATION POLICY", "CREATE CONTACT", "CREATE CORTEX SEARCH SERVICE",
			"CREATE DATA METRIC FUNCTION", "CREATE DATASET", "CREATE DBT PROJECT",
			"CREATE DYNAMIC TABLE", "CREATE EVENT TABLE", "CREATE EXTERNAL FUNCTION",
			"CREATE EXTERNAL TABLE", "CREATE FILE FORMAT", "CREATE FUNCTION",
			"CREATE GATEWAY", "CREATE GIT REPOSITORY", "CREATE HYBRID TABLE",
			"CREATE ICEBERG TABLE", "CREATE IMAGE REPOSITORY", "CREATE JOIN POLICY",
			"CREATE MASKING POLICY", "CREATE MATERIALIZED VIEW", "CREATE MCP SERVER",
			"CREATE MODEL", "CREATE NETWORK RULE", "CREATE NOTEBOOK",
			"CREATE PACKAGES POLICY", "CREATE PASSWORD POLICY", "CREATE PIPE",
			"CREATE PRIVACY POLICY", "CREATE PROCEDURE", "CREATE PROJECTION POLICY",
			"CREATE ROW ACCESS POLICY", "CREATE SECRET", "CREATE SEMANTIC VIEW",
			"CREATE SEQUENCE", "CREATE SERVICE", "CREATE SESSION POLICY",
			"CREATE SNAPSHOT", "CREATE STAGE", "CREATE STORAGE LIFECYCLE POLICY",
			"CREATE STREAM", "CREATE STREAMLIT", "CREATE TABLE", "CREATE TAG",
			"CREATE TASK", "CREATE VIEW",
			"MODIFY", "MONITOR", "USAGE",
		},
	},

	// Account-level objects
	{ObjectType: "WAREHOUSE", Plural: "WAREHOUSES", Scope: ScopeAccountObject, Privileges: []string{"APPLYBUDGET", "MODIFY", "MONITOR", "OPERATE", "USAGE"}},
	{ObjectType: "USER", Plural: "USERS", Scope: ScopeAccountObject, Privileges: []string{"MONITOR"}},
	{ObjectType: "ROLE", Plural: "ROLES", Scope: ScopeAccountObject, Privileges: []string{"USAGE"}},
	{ObjectType: "DATABASE ROLE", Plural: "DATABASE ROLES", Scope: ScopeDatabaseRole, Privileges: []string{"USAGE"}},
	{ObjectType: "COMPUTE POOL", Plural: "COMPUTE POOLS", Scope: ScopeAccountObject, Privileges: []string{"APPLYBUDGET", "MODIFY", "MONITOR", "OPERATE", "USAGE"}},
	{ObjectType: "RESOURCE MONITOR", Plural: "RESOURCE MONITORS", Scope: ScopeAccountObject, Privileges: []string{"MODIFY", "MONITOR"}},
	{ObjectType: "INTEGRATION", Plural: "INTEGRATIONS", Scope: ScopeAccountObject, Privileges: []string{"USAGE", "USE_ANY_ROLE"}},
	{ObjectType: "EXTERNAL VOLUME", Plural: "EXTERNAL VOLUMES", Scope: ScopeAccountObject, Privileges: []string{"USAGE"}},
	{ObjectType: "NETWORK POLICY", Plural: "NETWORK POLICIES", Scope: ScopeAccountObject, Privileges: []string{"APPLY"}},
	{ObjectType: "FAILOVER GROUP", Plural: "FAILOVER GROUPS", Scope: ScopeAccountObject, Privileges: []string{"FAILOVER", "MODIFY", "MONITOR", "REPLICATE"}},
	{ObjectType: "REPLICATION GROUP", Plural: "REPLICATION GROUPS", Scope: ScopeAccountObject, Privileges: []string{"MODIFY", "MONITOR", "REPLICATE"}},
	{ObjectType: "CONNECTION", Plural: "CONNECTIONS", Scope: ScopeAccountObject, Privileges: []string{"FAILOVER"}},
	{ObjectType: "APPLICATION", Plural: "APPLICATIONS", Scope: ScopeAccountObject, Privileges: []string{"MODIFY", "MONITOR", "USAGE"}},
	{ObjectType: "APPLICATION PACKAGE", Plural: "APPLICATION PACKAGES", Scope: ScopeAccountObject, Privileges: []string{"CREATE RELEASE DIRECTIVE", "DEVELOP", "INSTALL", "MANAGE RELEASES", "MANAGE VERSIONS"}},
	{ObjectType: "DATA EXCHANGE LISTING", Plural: "DATA EXCHANGE LISTINGS", Scope: ScopeAccountObject, Privileges: []string{"MODIFY", "MONITOR", "USAGE"}},

	// Schema-level objects
	{ObjectType: "TABLE", Plural: "TABLES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLYBUDGET", "DELETE", "EVOLVE SCHEMA", "INSERT", "REBUILD", "REFERENCES", "SELECT", "TRUNCATE", "UPDATE"}},
	{ObjectType: "DYNAMIC TABLE", Plural: "DYNAMIC TABLES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLYBUDGET", "MONITOR", "OPERATE", "SELECT"}},
	{ObjectType: "EXTERNAL TABLE", Plural: "EXTERNAL TABLES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"REFERENCES", "SELECT"}},
	{ObjectType: "ICEBERG TABLE", Plural: "ICEBERG TABLES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLYBUDGET", "DELETE", "EVOLVE SCHEMA", "INSERT", "REBUILD", "REFERENCES", "SELECT", "TRUNCATE", "UPDATE"}},
	{ObjectType: "HYBRID TABLE", Plural: "HYBRID TABLES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"DELETE", "INSERT", "REFERENCES", "SELECT", "TRUNCATE", "UPDATE"}},
	{ObjectType: "EVENT TABLE", Plural: "EVENT TABLES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"DELETE", "INSERT", "SELECT", "TRUNCATE"}},
	{ObjectType: "VIEW", Plural: "VIEWS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"REBUILD", "REFERENCES", "SELECT"}},
	{ObjectType: "MATERIALIZED VIEW", Plural: "MATERIALIZED VIEWS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLYBUDGET", "REBUILD", "REFERENCES", "SELECT"}},
	{ObjectType: "SEMANTIC VIEW", Plural: "SEMANTIC VIEWS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"REFERENCES", "SELECT"}},
	{ObjectType: "STAGE", Plural: "STAGES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"READ", "USAGE", "WRITE"}},
	{ObjectType: "FILE FORMAT", Plural: "FILE FORMATS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "FUNCTION", Plural: "FUNCTIONS", Scope: ScopeSchemaObject, HasArgs: true, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "EXTERNAL FUNCTION", Plural: "EXTERNAL FUNCTIONS", Scope: ScopeSchemaObject, HasArgs: true, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "DATA METRIC FUNCTION", Plural: "DATA METRIC FUNCTIONS", Scope: ScopeSchemaObject, HasArgs: true, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "PROCEDURE", Plural: "PROCEDURES", Scope: ScopeSchemaObject, HasArgs: true, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "SEQUENCE", Plural: "SEQUENCES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "STREAM", Plural: "STREAMS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"SELECT"}},
	{ObjectType: "TASK", Plural: "TASKS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLYBUDGET", "MONITOR", "OPERATE"}},
	{ObjectType: "PIPE", Plural: "PIPES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLYBUDGET", "MONITOR", "OPERATE"}},
	{ObjectType: "ALERT", Plural: "ALERTS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"MONITOR", "OPERATE"}},
	{ObjectType: "SECRET", Plural: "SECRETS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"READ", "USAGE"}},
	{ObjectType: "TAG", Plural: "TAGS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY", "READ"}},
	{ObjectType: "NETWORK RULE", Plural: "NETWORK RULES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "STREAMLIT", Plural: "STREAMLITS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "NOTEBOOK", Plural: "NOTEBOOKS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"MONITOR", "USAGE"}},
	{ObjectType: "IMAGE REPOSITORY", Plural: "IMAGE REPOSITORIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"READ", "WRITE"}},
	{ObjectType: "SERVICE", Plural: "SERVICES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"MONITOR", "OPERATE", "USAGE"}},
	{ObjectType: "CORTEX SEARCH SERVICE", Plural: "CORTEX SEARCH SERVICES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "MODEL", Plural: "MODELS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"MODIFY", "USAGE"}},
	{ObjectType: "DATASET", Plural: "DATASETS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "AGENT", Plural: "AGENTS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"MODIFY", "MONITOR", "USAGE"}},
	{ObjectType: "GIT REPOSITORY", Plural: "GIT REPOSITORIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"READ", "WRITE"}},
	{ObjectType: "DBT PROJECT", Plural: "DBT PROJECTS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"MODIFY", "MONITOR", "USAGE"}},
	{ObjectType: "SNAPSHOT", Plural: "SNAPSHOTS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY", "USAGE"}},
	{ObjectType: "CONTACT", Plural: "CONTACTS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "MCP SERVER", Plural: "MCP SERVERS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"USAGE"}},
	{ObjectType: "GATEWAY", Plural: "GATEWAYS", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"MODIFY", "MONITOR", "USAGE"}},
	{ObjectType: "MASKING POLICY", Plural: "MASKING POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "ROW ACCESS POLICY", Plural: "ROW ACCESS POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "AGGREGATION POLICY", Plural: "AGGREGATION POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "AUTHENTICATION POLICY", Plural: "AUTHENTICATION POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "JOIN POLICY", Plural: "JOIN POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "PACKAGES POLICY", Plural: "PACKAGES POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "PASSWORD POLICY", Plural: "PASSWORD POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "PRIVACY POLICY", Plural: "PRIVACY POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "PROJECTION POLICY", Plural: "PROJECTION POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "SESSION POLICY", Plural: "SESSION POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
	{ObjectType: "STORAGE LIFECYCLE POLICY", Plural: "STORAGE LIFECYCLE POLICIES", Scope: ScopeSchemaObject, FutureInDB: true, FutureInSchema: true, Privileges: []string{"APPLY"}},
}

var (
	specBySingular = make(map[string]ObjectTypeSpec, len(objectSpecs))
	specByPlural   = make(map[string]ObjectTypeSpec, len(objectSpecs))
)

func init() {
	for _, s := range objectSpecs {
		specBySingular[s.ObjectType] = s
		if s.Plural != "" {
			specByPlural[s.Plural] = s
		}
	}
}

// ObjectTypeSpecs returns a copy of the canonical securable object type catalog
// for frontend dropdowns and privilege pickers.
func ObjectTypeSpecs() []ObjectTypeSpec {
	out := make([]ObjectTypeSpec, len(objectSpecs))
	for i, s := range objectSpecs {
		cp := s
		cp.Privileges = append([]string(nil), s.Privileges...)
		out[i] = cp
	}
	return out
}

// NormalizeObjectType converts a raw object type string (including Snowflake
// SHOW GRANTS underscored values like "DYNAMIC_TABLE" or "MASKING_POLICY", or
// plural forms like "TABLES") into the canonical uppercase singular DDL keyword
// (e.g. "DYNAMIC TABLE", "MASKING POLICY", "TABLE"). Returns the normalized
// string and whether it matched a known catalog entry.
func NormalizeObjectType(raw string) (ObjectTypeSpec, bool) {
	cleaned := strings.ToUpper(strings.TrimSpace(raw))
	cleaned = strings.ReplaceAll(cleaned, "_", " ")
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	if cleaned == "" {
		return ObjectTypeSpec{}, false
	}
	if s, ok := specBySingular[cleaned]; ok {
		return s, true
	}
	if s, ok := specByPlural[cleaned]; ok {
		return s, true
	}
	return ObjectTypeSpec{}, false
}

// rePrivilege matches a safe Snowflake privilege keyword phrase: letters,
// digits, underscores, and single spaces (e.g. "SELECT", "CREATE TABLE",
// "USE_ANY_ROLE", "ALL PRIVILEGES"). Disallows quotes, semicolons, comments.
var rePrivilege = regexp.MustCompile(`^[A-Z][A-Z0-9_]*(?: [A-Z][A-Z0-9_]*)*$`)

// reArgTypes matches a safe Snowflake callable argument type signature inside
// parentheses (e.g. "", "NUMBER, VARCHAR", "VARCHAR(16777216), NUMBER(38, 0)",
// "TABLE(NUMBER)"). Rejects quotes, semicolons, comment markers, and newlines.
var reArgTypes = regexp.MustCompile(`^[A-Za-z0-9_,\s\(\)]*$`)

func normalizePrivilege(raw string) (string, error) {
	p := strings.Join(strings.Fields(strings.ToUpper(strings.TrimSpace(raw))), " ")
	if p == "" {
		return "", fmt.Errorf("privilege cannot be empty")
	}
	if !rePrivilege.MatchString(p) {
		return "", fmt.Errorf("invalid privilege %q", raw)
	}
	return p, nil
}

func validateArgs(args string) (string, error) {
	trimmed := strings.TrimSpace(args)
	// Strip outer parentheses if the caller passed "(VARCHAR, NUMBER)".
	if strings.HasPrefix(trimmed, "(") && strings.HasSuffix(trimmed, ")") {
		trimmed = strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	}
	if strings.Contains(trimmed, "--") || strings.Contains(trimmed, "/*") || strings.Contains(trimmed, "*/") {
		return "", fmt.Errorf("invalid argument signature %q", args)
	}
	if !reArgTypes.MatchString(trimmed) {
		return "", fmt.Errorf("invalid argument signature %q", args)
	}
	// Verify balanced parentheses.
	depth := 0
	for _, r := range trimmed {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return "", fmt.Errorf("unbalanced parentheses in argument signature %q", args)
			}
		}
	}
	if depth != 0 {
		return "", fmt.Errorf("unbalanced parentheses in argument signature %q", args)
	}
	return trimmed, nil
}

// ── Role Grant Builders ───────────────────────────────────────────────────────

func normalizeRoleGranteeKind(kind string) (string, error) {
	k := strings.ToUpper(strings.TrimSpace(kind))
	if k == "USER" || k == "ROLE" {
		return k, nil
	}
	return "", fmt.Errorf("grantee kind must be USER or ROLE, got %q", kind)
}

// BuildGrantRoleSQL builds `GRANT ROLE "<role>" TO { USER | ROLE } "<grantee>"`.
func BuildGrantRoleSQL(p RoleGrantParams) (string, error) {
	role := strings.TrimSpace(p.Role)
	if role == "" {
		return "", fmt.Errorf("role name is required")
	}
	kind, err := normalizeRoleGranteeKind(p.GranteeKind)
	if err != nil {
		return "", err
	}
	grantee := strings.TrimSpace(p.GranteeName)
	if grantee == "" {
		return "", fmt.Errorf("grantee name is required")
	}
	return fmt.Sprintf("GRANT ROLE %s TO %s %s",
		snowflake.QuoteIdent(role), kind, snowflake.QuoteIdent(grantee)), nil
}

// BuildRevokeRoleSQL builds `REVOKE ROLE "<role>" FROM { USER | ROLE } "<grantee>"`.
func BuildRevokeRoleSQL(p RoleGrantParams) (string, error) {
	role := strings.TrimSpace(p.Role)
	if role == "" {
		return "", fmt.Errorf("role name is required")
	}
	kind, err := normalizeRoleGranteeKind(p.GranteeKind)
	if err != nil {
		return "", err
	}
	grantee := strings.TrimSpace(p.GranteeName)
	if grantee == "" {
		return "", fmt.Errorf("grantee name is required")
	}
	return fmt.Sprintf("REVOKE ROLE %s FROM %s %s",
		snowflake.QuoteIdent(role), kind, snowflake.QuoteIdent(grantee)), nil
}

// ── SHOW GRANTS Builders ──────────────────────────────────────────────────────

// BuildShowGrantsToUserSQL builds `SHOW GRANTS TO USER "<user>"`.
func BuildShowGrantsToUserSQL(user string) (string, error) {
	u := strings.TrimSpace(user)
	if u == "" {
		return "", fmt.Errorf("user name is required")
	}
	return "SHOW GRANTS TO USER " + snowflake.QuoteIdent(u), nil
}

// BuildShowGrantsOfRoleSQL builds `SHOW GRANTS OF ROLE "<role>"`.
func BuildShowGrantsOfRoleSQL(role string) (string, error) {
	r := strings.TrimSpace(role)
	if r == "" {
		return "", fmt.Errorf("role name is required")
	}
	return "SHOW GRANTS OF ROLE " + snowflake.QuoteIdent(r), nil
}

// BuildShowGrantsToRoleSQL builds `SHOW GRANTS TO ROLE "<role>"`.
func BuildShowGrantsToRoleSQL(role string) (string, error) {
	r := strings.TrimSpace(role)
	if r == "" {
		return "", fmt.Errorf("role name is required")
	}
	return "SHOW GRANTS TO ROLE " + snowflake.QuoteIdent(r), nil
}

// BuildShowFutureGrantsToRoleSQL builds `SHOW FUTURE GRANTS TO ROLE "<role>"`.
func BuildShowFutureGrantsToRoleSQL(role string) (string, error) {
	r := strings.TrimSpace(role)
	if r == "" {
		return "", fmt.Errorf("role name is required")
	}
	return "SHOW FUTURE GRANTS TO ROLE " + snowflake.QuoteIdent(r), nil
}

// BuildShowGrantsOnObjectSQL builds `SHOW GRANTS ON ACCOUNT` or
// `SHOW GRANTS ON <object_type> <object_name>`.
func BuildShowGrantsOnObjectSQL(target ObjectTarget) (string, error) {
	onClause, err := buildObjectOnClause(target)
	if err != nil {
		return "", err
	}
	return "SHOW GRANTS " + onClause, nil
}

// BuildShowFutureGrantsInContainerSQL builds
// `SHOW FUTURE GRANTS IN DATABASE "<db>"` or
// `SHOW FUTURE GRANTS IN SCHEMA "<db>"."<schema>"`.
func BuildShowFutureGrantsInContainerSQL(scope, database, schema string) (string, error) {
	sc := strings.ToUpper(strings.TrimSpace(scope))
	db := strings.TrimSpace(database)
	sch := strings.TrimSpace(schema)
	switch sc {
	case ScopeDatabase:
		if db == "" {
			return "", fmt.Errorf("database name is required")
		}
		return "SHOW FUTURE GRANTS IN DATABASE " + snowflake.QuoteIdent(db), nil
	case ScopeSchema:
		if db == "" || sch == "" {
			return "", fmt.Errorf("database and schema names are required")
		}
		return "SHOW FUTURE GRANTS IN SCHEMA " + snowflake.Qualify(db, sch), nil
	default:
		return "", fmt.Errorf("future grants container scope must be DATABASE or SCHEMA, got %q", scope)
	}
}

// ── Privilege Grant / Revoke Builders ─────────────────────────────────────────

// formatRawObjectRef parses a raw object reference (typically returned by SHOW
// GRANTS TO ROLE, e.g. `MY_DB.PUBLIC.MY_TABLE` or `MY_DB.PUBLIC."F(VARCHAR):NUMBER"`)
// and returns a safely quoted Snowflake reference for GRANT/REVOKE.
func formatRawObjectRef(spec ObjectTypeSpec, rawName string) (string, error) {
	raw := strings.TrimSpace(rawName)
	if raw == "" {
		return "", fmt.Errorf("object name is required for %s", spec.ObjectType)
	}

	switch spec.Scope {
	case ScopeAccount:
		return "", nil
	case ScopeDatabase, ScopeAccountObject:
		// Account objects and databases are single-part names. SHOW GRANTS
		// returns bare identifiers even for mixed-case or space-containing names.
		if parts, err := snowflake.SplitQualifiedName(raw, 1); err == nil && len(parts) == 1 {
			return snowflake.QuoteIdent(parts[0].Text), nil
		}
		return snowflake.QuoteIdent(raw), nil
	case ScopeSchema:
		parts, err := snowflake.SplitQualifiedName(raw, 2)
		if err != nil || len(parts) != 2 {
			return "", fmt.Errorf("invalid schema name %q: expected DATABASE.SCHEMA", rawName)
		}
		return snowflake.Qualify(parts[0].Text, parts[1].Text), nil
	case ScopeDatabaseRole:
		parts, err := snowflake.SplitQualifiedName(raw, 2)
		if err != nil || len(parts) != 2 {
			return "", fmt.Errorf("invalid database role name %q: expected DATABASE.ROLE", rawName)
		}
		return snowflake.Qualify(parts[0].Text, parts[1].Text), nil
	case ScopeSchemaObject:
		if spec.HasArgs {
			return formatRawCallableRef(raw)
		}
		parts, err := snowflake.SplitQualifiedName(raw, 3)
		if err != nil || len(parts) < 1 {
			return "", fmt.Errorf("invalid %s name %q", spec.ObjectType, rawName)
		}
		segs := make([]string, len(parts))
		for i, p := range parts {
			segs[i] = p.Text
		}
		return snowflake.Qualify(segs...), nil
	default:
		return "", fmt.Errorf("unsupported object scope %q", spec.Scope)
	}
}

// formatRawCallableRef formats a callable object name from SHOW GRANTS, which
// Snowflake returns as e.g. `DB.SCHEMA."FN(NUMBER, VARCHAR):VARCHAR"` or
// `DB.SCHEMA.FN(NUMBER, VARCHAR):VARCHAR` or `DB.SCHEMA.FN()`.
func formatRawCallableRef(raw string) (string, error) {
	// Split on the first '(' outside quotes, OR unwrap a final quoted segment
	// that embeds "(args):ret" (Snowflake SHOW GRANTS quotes the whole
	// `FN(VARCHAR):NUMBER` leaf as one quoted identifier in some versions).
	openIdx := strings.IndexByte(raw, '(')
	if openIdx < 0 {
		// No argument signature present; quote as qualified name with empty ().
		parts, err := snowflake.SplitQualifiedName(raw, 3)
		if err != nil || len(parts) == 0 {
			return "", fmt.Errorf("invalid callable name %q", raw)
		}
		segs := make([]string, len(parts))
		for i, p := range parts {
			segs[i] = p.Text
		}
		return snowflake.Qualify(segs...) + "()", nil
	}

	// Find the matching ')' for openIdx.
	depth := 0
	closeIdx := -1
	for i := openIdx; i < len(raw); i++ {
		switch raw[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				closeIdx = i
			}
		}
		if closeIdx >= 0 {
			break
		}
	}
	if closeIdx < 0 {
		return "", fmt.Errorf("unbalanced parentheses in callable name %q", raw)
	}

	namePart := strings.TrimSpace(raw[:openIdx])
	argsPart := raw[openIdx+1 : closeIdx]

	// Handle Snowflake's quoted-leaf pattern `DB.SCHEMA."FN(NUMBER):NUMBER"`:
	// namePart ends with an unterminated opening quote like `DB.SCHEMA."FN`,
	// and any embedded quotes inside argsPart are doubled (`""x""`).
	if strings.Count(namePart, `"`)%2 == 1 {
		namePart += `"`
		argsPart = strings.ReplaceAll(argsPart, `""`, `"`)
	}

	parts, err := snowflake.SplitQualifiedName(namePart, 3)
	if err != nil || len(parts) == 0 {
		return "", fmt.Errorf("invalid callable name %q", raw)
	}
	segs := make([]string, len(parts))
	for i, p := range parts {
		segs[i] = p.Text
	}
	validArgs, err := validateArgs(stripCallableArgNames(argsPart))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s(%s)", snowflake.Qualify(segs...), validArgs), nil
}

// stripCallableArgNames converts a Snowflake SHOW GRANTS callable argument list
// (which in recent Snowflake versions includes parameter names and optional
// DEFAULT values, e.g. `X NUMBER, Y VARCHAR(100) DEFAULT 'a'` or
// `ARG1 TABLE(COL1 NUMBER, COL2 VARCHAR)`) into the types-only signature that
// GRANT/REVOKE ON FUNCTION/PROCEDURE expects (`NUMBER, VARCHAR(100)`,
// `TABLE(NUMBER, VARCHAR)`). Types-only input (`VARCHAR, NUMBER`,
// `DOUBLE PRECISION`) passes through unchanged.
func stripCallableArgNames(rawArgs string) string {
	trimmed := strings.TrimSpace(rawArgs)
	if trimmed == "" {
		return ""
	}
	params := splitTopLevelCommas(trimmed)
	out := make([]string, 0, len(params))
	for _, p := range params {
		if t := stripSingleParamName(p); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, ", ")
}

func splitTopLevelCommas(s string) []string {
	var parts []string
	depth := 0
	inSingle := false
	inDouble := false
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inSingle:
			if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
				} else {
					inSingle = false
				}
			}
		case inDouble:
			if c == '"' {
				if i+1 < len(s) && s[i+1] == '"' {
					i++
				} else {
					inDouble = false
				}
			}
		default:
			switch c {
			case '\'':
				inSingle = true
			case '"':
				inDouble = true
			case '(':
				depth++
			case ')':
				if depth > 0 {
					depth--
				}
			case ',':
				if depth == 0 {
					parts = append(parts, strings.TrimSpace(s[start:i]))
					start = i + 1
				}
			}
		}
	}
	if tail := strings.TrimSpace(s[start:]); tail != "" {
		parts = append(parts, tail)
	}
	return parts
}

func stripSingleParamName(param string) string {
	src := strings.TrimSpace(param)
	if src == "" {
		return ""
	}
	toks := sqltok.SignificantTokens(src)
	if len(toks) == 0 {
		return src
	}

	// Trim any trailing DEFAULT <expr> clause at paren depth 0.
	depth := 0
	endTok := len(toks)
	for i, tk := range toks {
		switch tk.Kind {
		case sqltok.LParen:
			depth++
		case sqltok.RParen:
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && tk.Kind.IsIdentLike() && strings.EqualFold(tk.Text(src), "DEFAULT") {
				endTok = i
			}
		}
		if endTok < len(toks) {
			break
		}
	}
	toks = toks[:endTok]
	if len(toks) == 0 {
		return ""
	}

	// Determine whether toks[0] is a parameter name rather than a type keyword.
	// Types-only cases:
	//   - single token (`NUMBER`)
	//   - token immediately followed by `(` (`VARCHAR(100)`, `TABLE(...)`)
	//   - multi-word SQL data type starting at toks[0] (`DOUBLE PRECISION`,
	//     `CHARACTER VARYING`, `TIMESTAMP WITH TIME ZONE`, ...)
	startTok := 0
	if len(toks) >= 2 && toks[1].Kind != sqltok.LParen {
		if toks[0].Kind == sqltok.QuotedIdent || !startsWithMultiWordType(src, toks) {
			startTok = 1
		}
	}

	typeSlice := strings.TrimSpace(src[toks[startTok].Start:toks[len(toks)-1].End])
	// Recursively strip column names inside TABLE(COL1 NUMBER, COL2 VARCHAR).
	if len(toks)-startTok >= 3 &&
		toks[startTok].Kind.IsIdentLike() &&
		strings.EqualFold(toks[startTok].Text(src), "TABLE") &&
		toks[startTok+1].Kind == sqltok.LParen &&
		toks[len(toks)-1].Kind == sqltok.RParen {
		inner := src[toks[startTok+1].End:toks[len(toks)-1].Start]
		return fmt.Sprintf("TABLE(%s)", stripCallableArgNames(inner))
	}
	return typeSlice
}

func startsWithMultiWordType(src string, toks []sqltok.Token) bool {
	word := func(i int) string {
		if i >= len(toks) || toks[i].Kind == sqltok.QuotedIdent || !toks[i].Kind.IsIdentLike() {
			return ""
		}
		return strings.ToUpper(toks[i].Text(src))
	}
	w0, w1 := word(0), word(1)
	switch w0 {
	case "DOUBLE":
		return w1 == "PRECISION"
	case "CHARACTER", "CHAR", "NCHAR":
		return w1 == "VARYING"
	case "NATIONAL":
		return w1 == "CHAR" || w1 == "CHARACTER"
	case "TIME", "TIMESTAMP":
		return (w1 == "WITH" || w1 == "WITHOUT") && (word(2) == "TIME" || word(2) == "LOCAL")
	default:
		return false
	}
}

func buildObjectOnClause(target ObjectTarget) (string, error) {
	spec, ok := NormalizeObjectType(target.ObjectType)
	if !ok {
		return "", fmt.Errorf("unsupported object type %q", target.ObjectType)
	}
	if spec.Scope == ScopeAccount {
		return "ON ACCOUNT", nil
	}

	// When RawName is provided (e.g. direct revoke from SHOW GRANTS TO ROLE),
	// prefer it if structured fields aren't populated.
	db := strings.TrimSpace(target.Database)
	sch := strings.TrimSpace(target.Schema)
	name := strings.TrimSpace(target.Name)
	raw := strings.TrimSpace(target.RawName)

	switch spec.Scope {
	case ScopeDatabase:
		if db == "" {
			db = name
		}
		if db == "" && raw != "" {
			ref, err := formatRawObjectRef(spec, raw)
			if err != nil {
				return "", err
			}
			return "ON DATABASE " + ref, nil
		}
		if db == "" {
			return "", fmt.Errorf("database name is required")
		}
		return "ON DATABASE " + snowflake.QuoteIdent(db), nil

	case ScopeSchema:
		if db != "" && sch != "" {
			return "ON SCHEMA " + snowflake.Qualify(db, sch), nil
		}
		if db != "" && name != "" {
			return "ON SCHEMA " + snowflake.Qualify(db, name), nil
		}
		if raw != "" {
			ref, err := formatRawObjectRef(spec, raw)
			if err != nil {
				return "", err
			}
			return "ON SCHEMA " + ref, nil
		}
		return "", fmt.Errorf("database and schema names are required")

	case ScopeDatabaseRole:
		ref, err := formatDatabaseRoleRef(target)
		if err != nil {
			return "", err
		}
		return "ON DATABASE ROLE " + ref, nil

	case ScopeAccountObject:
		if name == "" && raw != "" {
			ref, err := formatRawObjectRef(spec, raw)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("ON %s %s", spec.ObjectType, ref), nil
		}
		if name == "" {
			return "", fmt.Errorf("%s name is required", strings.ToLower(spec.ObjectType))
		}
		return fmt.Sprintf("ON %s %s", spec.ObjectType, snowflake.QuoteIdent(name)), nil

	case ScopeSchemaObject:
		if db != "" && sch != "" && name != "" {
			ref := snowflake.Qualify(db, sch, name)
			if spec.HasArgs {
				validArgs, err := validateArgs(target.Args)
				if err != nil {
					return "", err
				}
				ref = fmt.Sprintf("%s(%s)", ref, validArgs)
			}
			return fmt.Sprintf("ON %s %s", spec.ObjectType, ref), nil
		}
		if raw != "" {
			ref, err := formatRawObjectRef(spec, raw)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("ON %s %s", spec.ObjectType, ref), nil
		}
		return "", fmt.Errorf("database, schema, and object name are required for %s", spec.ObjectType)

	default:
		return "", fmt.Errorf("unsupported object type %q", target.ObjectType)
	}
}

func buildFutureOnClause(p PrivilegeGrantParams) (string, error) {
	spec, ok := NormalizeObjectType(p.FutureObjectType)
	if !ok || spec.Plural == "" {
		return "", fmt.Errorf("unsupported future object type %q", p.FutureObjectType)
	}
	scope := strings.ToUpper(strings.TrimSpace(p.FutureScope))
	db := strings.TrimSpace(p.Target.Database)
	sch := strings.TrimSpace(p.Target.Schema)

	switch scope {
	case ScopeDatabase:
		if !spec.FutureInDB {
			return "", fmt.Errorf("future %s grants are not supported at database scope", spec.Plural)
		}
		if db == "" {
			return "", fmt.Errorf("database name is required for database-level future grants")
		}
		return fmt.Sprintf("ON FUTURE %s IN DATABASE %s", spec.Plural, snowflake.QuoteIdent(db)), nil

	case ScopeSchema:
		if !spec.FutureInSchema {
			return "", fmt.Errorf("future %s grants are not supported at schema scope", spec.Plural)
		}
		if db == "" || sch == "" {
			return "", fmt.Errorf("database and schema names are required for schema-level future grants")
		}
		return fmt.Sprintf("ON FUTURE %s IN SCHEMA %s", spec.Plural, snowflake.Qualify(db, sch)), nil

	default:
		return "", fmt.Errorf("future grant scope must be DATABASE or SCHEMA, got %q", p.FutureScope)
	}
}

func formatPrivilegeGrantee(kind, name string) (string, error) {
	k := strings.ToUpper(strings.TrimSpace(kind))
	k = strings.ReplaceAll(k, "_", " ")
	k = strings.Join(strings.Fields(k), " ")
	if k == "" {
		k = "ROLE"
	}
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("grantee name is required")
	}

	switch k {
	case "ROLE", "USER", "SHARE", "APPLICATION":
		return fmt.Sprintf("%s %s", k, snowflake.QuoteIdent(n)), nil
	case "DATABASE ROLE", "APPLICATION ROLE":
		parts, err := snowflake.SplitQualifiedName(n, 2)
		if err != nil || len(parts) != 2 {
			return "", fmt.Errorf("%s name must be qualified as PARENT.ROLE, got %q", k, name)
		}
		return fmt.Sprintf("%s %s", k, snowflake.Qualify(parts[0].Text, parts[1].Text)), nil
	default:
		return "", fmt.Errorf("unsupported grantee kind %q", kind)
	}
}

func formatDatabaseRoleRef(target ObjectTarget) (string, error) {
	db := strings.TrimSpace(target.Database)
	name := strings.TrimSpace(target.Name)
	if name == "" {
		name = strings.TrimSpace(target.Schema)
	}
	if db != "" && name != "" {
		return snowflake.Qualify(db, name), nil
	}
	if raw := strings.TrimSpace(target.RawName); raw != "" {
		spec, _ := NormalizeObjectType("DATABASE ROLE")
		return formatRawObjectRef(spec, raw)
	}
	return "", fmt.Errorf("database and database role names are required")
}

func isDatabaseRoleUsage(p PrivilegeGrantParams, privs []string) bool {
	if p.IsFuture || len(privs) != 1 || privs[0] != "USAGE" {
		return false
	}
	spec, ok := NormalizeObjectType(p.Target.ObjectType)
	return ok && spec.Scope == ScopeDatabaseRole
}

func buildPrivilegeList(privs []string, action string) ([]string, error) {
	if len(privs) == 0 {
		return nil, fmt.Errorf("at least one privilege is required")
	}
	cleaned := make([]string, 0, len(privs))
	for _, raw := range privs {
		p, err := normalizePrivilege(raw)
		if err != nil {
			return nil, err
		}
		if p == "OWNERSHIP" {
			if action == "grant" {
				return nil, fmt.Errorf("OWNERSHIP is not supported here; transfer ownership with GRANT OWNERSHIP")
			}
			return nil, fmt.Errorf("OWNERSHIP cannot be revoked in Snowflake; transfer ownership with GRANT OWNERSHIP")
		}
		if !slices.Contains(cleaned, p) {
			cleaned = append(cleaned, p)
		}
	}
	return cleaned, nil
}

// BuildGrantPrivilegeSQL builds a GRANT <privileges> ON ... TO <grantee>
// [WITH GRANT OPTION] statement (or `GRANT DATABASE ROLE <db>.<role> TO <grantee>`
// for USAGE on a DATABASE ROLE).
func BuildGrantPrivilegeSQL(p PrivilegeGrantParams) (string, error) {
	cleaned, err := buildPrivilegeList(p.Privileges, "grant")
	if err != nil {
		return "", err
	}
	grantee, err := formatPrivilegeGrantee(p.GranteeKind, p.GranteeName)
	if err != nil {
		return "", err
	}
	if isDatabaseRoleUsage(p, cleaned) {
		if p.WithGrantOption {
			return "", fmt.Errorf("WITH GRANT OPTION is not supported for GRANT DATABASE ROLE")
		}
		ref, err := formatDatabaseRoleRef(p.Target)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("GRANT DATABASE ROLE %s TO %s", ref, grantee), nil
	}
	var onClause string
	if p.IsFuture {
		onClause, err = buildFutureOnClause(p)
	} else {
		onClause, err = buildObjectOnClause(p.Target)
	}
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "GRANT %s %s TO %s", strings.Join(cleaned, ", "), onClause, grantee)
	if p.WithGrantOption {
		b.WriteString(" WITH GRANT OPTION")
	}
	return b.String(), nil
}

// BuildRevokePrivilegeSQL builds a REVOKE [GRANT OPTION FOR] <privileges> ON ...
// FROM <grantee> [CASCADE | RESTRICT] statement (or `REVOKE DATABASE ROLE
// <db>.<role> FROM <grantee>` for USAGE on a DATABASE ROLE).
func BuildRevokePrivilegeSQL(p PrivilegeGrantParams) (string, error) {
	cleaned, err := buildPrivilegeList(p.Privileges, "revoke")
	if err != nil {
		return "", err
	}
	grantee, err := formatPrivilegeGrantee(p.GranteeKind, p.GranteeName)
	if err != nil {
		return "", err
	}
	cascade := strings.ToUpper(strings.TrimSpace(p.CascadeMode))
	if cascade != "" && cascade != "CASCADE" && cascade != "RESTRICT" {
		return "", fmt.Errorf("invalid cascade mode %q: expected CASCADE or RESTRICT", p.CascadeMode)
	}
	if isDatabaseRoleUsage(p, cleaned) {
		if p.GrantOptionOnly {
			return "", fmt.Errorf("GRANT OPTION FOR is not supported for REVOKE DATABASE ROLE")
		}
		if cascade != "" {
			return "", fmt.Errorf("CASCADE/RESTRICT is not supported for REVOKE DATABASE ROLE")
		}
		ref, err := formatDatabaseRoleRef(p.Target)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("REVOKE DATABASE ROLE %s FROM %s", ref, grantee), nil
	}
	var onClause string
	if p.IsFuture {
		onClause, err = buildFutureOnClause(p)
	} else {
		onClause, err = buildObjectOnClause(p.Target)
	}
	if err != nil {
		return "", err
	}
	if p.IsFuture && cascade != "" {
		return "", fmt.Errorf("CASCADE/RESTRICT is not supported for REVOKE ON FUTURE grants")
	}

	var b strings.Builder
	b.WriteString("REVOKE ")
	if p.GrantOptionOnly {
		b.WriteString("GRANT OPTION FOR ")
	}
	fmt.Fprintf(&b, "%s %s FROM %s", strings.Join(cleaned, ", "), onClause, grantee)
	if cascade != "" {
		b.WriteString(" ")
		b.WriteString(cascade)
	}
	return b.String(), nil
}

// ── Result Parsers ────────────────────────────────────────────────────────────

// ParseRoleGrants converts a SHOW GRANTS TO USER or SHOW GRANTS OF ROLE result
// into typed RoleGrant rows. Always returns a non-nil slice.
func ParseRoleGrants(res *snowflake.QueryResult) []RoleGrant {
	if res == nil || len(res.Rows) == 0 {
		return []RoleGrant{}
	}
	cols := res.Columns
	iCreated := snowflake.ColIdx(cols, "created_on")
	iRole := snowflake.ColIdx(cols, "role")
	iGrantedTo := snowflake.ColIdx(cols, "granted_to")
	iGrantee := snowflake.ColIdx(cols, "grantee_name")
	iGrantedBy := snowflake.ColIdx(cols, "granted_by")

	out := make([]RoleGrant, 0, len(res.Rows))
	for _, row := range res.Rows {
		role := snowflake.Cell(row, iRole)
		grantee := snowflake.Cell(row, iGrantee)
		if role == "" && grantee == "" {
			continue
		}
		out = append(out, RoleGrant{
			CreatedOn:   snowflake.Cell(row, iCreated),
			Role:        role,
			GrantedTo:   strings.ToUpper(strings.TrimSpace(snowflake.Cell(row, iGrantedTo))),
			GranteeName: grantee,
			GrantedBy:   snowflake.Cell(row, iGrantedBy),
		})
	}
	return out
}

// ParseFutureGrantScope parses Snowflake's SHOW FUTURE GRANTS `name` column
// (e.g. `MY_DB.<TABLE>` or `MY_DB.PUBLIC.<TABLE>` or `"MY.DB"."S".<VIEW>`)
// into its container scope ("DATABASE" or "SCHEMA"), database, and schema.
func ParseFutureGrantScope(rawName string) (scope, db, schema string) {
	trimmed := strings.TrimSpace(rawName)
	idx := strings.LastIndex(trimmed, ".<")
	if idx <= 0 {
		return "", "", ""
	}
	container := trimmed[:idx]
	parts, err := snowflake.SplitQualifiedName(container, 2)
	if err != nil {
		return "", "", ""
	}
	switch len(parts) {
	case 1:
		return ScopeDatabase, parts[0].Text, ""
	case 2:
		return ScopeSchema, parts[0].Text, parts[1].Text
	default:
		return "", "", ""
	}
}

// ParsePrivilegeGrants converts a SHOW GRANTS ON <object>, SHOW GRANTS TO ROLE,
// or SHOW FUTURE GRANTS result into typed PrivilegeGrant rows. Always returns a
// non-nil slice.
func ParsePrivilegeGrants(res *snowflake.QueryResult, isFuture bool) []PrivilegeGrant {
	if res == nil || len(res.Rows) == 0 {
		return []PrivilegeGrant{}
	}
	cols := res.Columns
	iCreated := snowflake.ColIdx(cols, "created_on")
	iPriv := snowflake.ColIdx(cols, "privilege")
	// SHOW FUTURE GRANTS uses `grant_on` and `grant_to`; regular SHOW GRANTS uses
	// `granted_on` and `granted_to`.
	iOn := snowflake.ColIdx(cols, "granted_on", "grant_on")
	iName := snowflake.ColIdx(cols, "name")
	iTo := snowflake.ColIdx(cols, "granted_to", "grant_to")
	iGrantee := snowflake.ColIdx(cols, "grantee_name")
	iOpt := snowflake.ColIdx(cols, "grant_option")
	iBy := snowflake.ColIdx(cols, "granted_by")

	out := make([]PrivilegeGrant, 0, len(res.Rows))
	for _, row := range res.Rows {
		priv := strings.TrimSpace(snowflake.Cell(row, iPriv))
		rawOn := strings.TrimSpace(snowflake.Cell(row, iOn))
		if priv == "" && rawOn == "" {
			continue
		}
		grantedOn := strings.ToUpper(strings.ReplaceAll(rawOn, "_", " "))
		if spec, ok := NormalizeObjectType(rawOn); ok {
			grantedOn = spec.ObjectType
		}
		objName := snowflake.Cell(row, iName)
		grantedTo := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(snowflake.Cell(row, iTo)), "_", " "))

		g := PrivilegeGrant{
			CreatedOn:   snowflake.Cell(row, iCreated),
			Privilege:   priv,
			GrantedOn:   grantedOn,
			ObjectName:  objName,
			GrantedTo:   grantedTo,
			GranteeName: snowflake.Cell(row, iGrantee),
			GrantOption: snowflake.CellBool(cellAny(row, iOpt)),
			GrantedBy:   snowflake.Cell(row, iBy),
			IsFuture:    isFuture,
		}
		if isFuture {
			g.FutureScope, g.FutureDB, g.FutureSchema = ParseFutureGrantScope(objName)
		}
		out = append(out, g)
	}
	return out
}

func cellAny(row []any, idx int) any {
	if idx < 0 || idx >= len(row) {
		return nil
	}
	return row[idx]
}

// ── Live Execution Helpers ────────────────────────────────────────────────────

// ShowGrantsToUser runs SHOW GRANTS TO USER "<user>" and parses the rows.
func ShowGrantsToUser(ctx context.Context, client *snowflake.Client, user string) ([]RoleGrant, error) {
	sql, err := BuildShowGrantsToUserSQL(user)
	if err != nil {
		return nil, err
	}
	res, err := client.QuerySingle(ctx, sql)
	if err != nil {
		return nil, err
	}
	return ParseRoleGrants(res), nil
}

// ShowGrantsOfRole runs SHOW GRANTS OF ROLE "<role>" and parses the rows.
func ShowGrantsOfRole(ctx context.Context, client *snowflake.Client, role string) ([]RoleGrant, error) {
	sql, err := BuildShowGrantsOfRoleSQL(role)
	if err != nil {
		return nil, err
	}
	res, err := client.QuerySingle(ctx, sql)
	if err != nil {
		return nil, err
	}
	return ParseRoleGrants(res), nil
}

// ShowGrantsToRole runs SHOW GRANTS TO ROLE "<role>" and parses the rows.
func ShowGrantsToRole(ctx context.Context, client *snowflake.Client, role string) ([]PrivilegeGrant, error) {
	sql, err := BuildShowGrantsToRoleSQL(role)
	if err != nil {
		return nil, err
	}
	res, err := client.QuerySingle(ctx, sql)
	if err != nil {
		return nil, err
	}
	return ParsePrivilegeGrants(res, false), nil
}

// ShowFutureGrantsToRole runs SHOW FUTURE GRANTS TO ROLE "<role>" and parses the rows.
func ShowFutureGrantsToRole(ctx context.Context, client *snowflake.Client, role string) ([]PrivilegeGrant, error) {
	sql, err := BuildShowFutureGrantsToRoleSQL(role)
	if err != nil {
		return nil, err
	}
	res, err := client.QuerySingle(ctx, sql)
	if err != nil {
		return nil, err
	}
	return ParsePrivilegeGrants(res, true), nil
}

// ShowGrantsOnObject runs SHOW GRANTS ON ACCOUNT / SHOW GRANTS ON <type> <name>.
func ShowGrantsOnObject(ctx context.Context, client *snowflake.Client, target ObjectTarget) ([]PrivilegeGrant, error) {
	sql, err := BuildShowGrantsOnObjectSQL(target)
	if err != nil {
		return nil, err
	}
	res, err := client.QuerySingle(ctx, sql)
	if err != nil {
		return nil, err
	}
	return ParsePrivilegeGrants(res, false), nil
}

// ShowFutureGrantsInContainer runs SHOW FUTURE GRANTS IN DATABASE|SCHEMA.
func ShowFutureGrantsInContainer(ctx context.Context, client *snowflake.Client, scope, database, schema string) ([]PrivilegeGrant, error) {
	sql, err := BuildShowFutureGrantsInContainerSQL(scope, database, schema)
	if err != nil {
		return nil, err
	}
	res, err := client.QuerySingle(ctx, sql)
	if err != nil {
		return nil, err
	}
	return ParsePrivilegeGrants(res, true), nil
}

// GrantRole executes GRANT ROLE "<role>" TO { USER | ROLE } "<grantee>".
func GrantRole(ctx context.Context, client *snowflake.Client, p RoleGrantParams) error {
	sql, err := BuildGrantRoleSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// RevokeRole executes REVOKE ROLE "<role>" FROM { USER | ROLE } "<grantee>".
func RevokeRole(ctx context.Context, client *snowflake.Client, p RoleGrantParams) error {
	sql, err := BuildRevokeRoleSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// GrantPrivilege executes GRANT <privileges> ON ... TO <grantee> [WITH GRANT OPTION].
func GrantPrivilege(ctx context.Context, client *snowflake.Client, p PrivilegeGrantParams) error {
	sql, err := BuildGrantPrivilegeSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// RevokePrivilege executes REVOKE [GRANT OPTION FOR] <privileges> ON ... FROM <grantee> [CASCADE|RESTRICT].
func RevokePrivilege(ctx context.Context, client *snowflake.Client, p PrivilegeGrantParams) error {
	sql, err := BuildRevokePrivilegeSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

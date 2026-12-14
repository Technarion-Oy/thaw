package sqlgrammar

import (
	"slices"
	"strings"

	"thaw/internal/sqltok"
)

// GRANT / REVOKE commands and shared access-control securable/privilege helpers.
//
// Each ParseGrant* / ParseRevoke* rule cites the Snowflake SQL reference page it
// was verified against, uses kind-aware name slots (KindRole, KindDatabaseRole,
// KindUser, KindShare, KindWarehouse, KindTable, …) so Validator.ExpectedAt
// reports the exact object kind expected at the cursor, and avoids blind
// catch-all consumers that would leak across sibling GRANT/REVOKE rules.

type grantObjectScope uint8

const (
	scopeAccountObj grantObjectScope = iota // WAREHOUSE, DATABASE, USER, …
	scopeSchema                             // SCHEMA
	scopeSchemaObj                          // TABLE, VIEW, STAGE, FUNCTION, …
	scopeRoleLike                           // ROLE, DATABASE ROLE, SHARE (for OWNERSHIP / SHOW GRANTS ON)
)

type grantObjectSpec struct {
	singular         []string         // e.g. ["DYNAMIC", "TABLE"]
	plural           []string         // e.g. ["DYNAMIC", "TABLES"] (nil if no plural form)
	kind             string           // Kind* constant for name slot
	maxParts         int              // 1=account, 2=schema/db-role, 3=schema-object
	hasArgs          bool             // accepts optional (arg_types) signature
	scope            grantObjectScope // securable scope
	shareAllowed     bool             // valid in GRANT/REVOKE ... TO/FROM SHARE
	shareBulkAllowed bool             // valid in ALL <plural> IN SCHEMA ... TO/FROM SHARE
}

// grantObjectSpecs lists Snowflake securable object types. Multi-word types
// whose prefix collides with a shorter type (e.g. DATABASE ROLE before DATABASE,
// APPLICATION PACKAGE before APPLICATION) are ordered longest-first.
var grantObjectSpecs = []grantObjectSpec{
	// Role-like / share (valid in SHOW GRANTS ON and GRANT OWNERSHIP ON, not standard privilege grants)
	{singular: []string{"DATABASE", "ROLE"}, plural: []string{"DATABASE", "ROLES"}, kind: KindDatabaseRole, maxParts: 2, scope: scopeRoleLike},
	{singular: []string{"ROLE"}, plural: []string{"ROLES"}, kind: KindRole, maxParts: 1, scope: scopeRoleLike},
	{singular: []string{"SHARE"}, plural: []string{"SHARES"}, kind: KindShare, maxParts: 1, scope: scopeRoleLike},

	// Account-level objects
	{singular: []string{"DATABASE"}, plural: []string{"DATABASES"}, kind: KindDatabase, maxParts: 1, scope: scopeAccountObj, shareAllowed: true},
	{singular: []string{"WAREHOUSE"}, plural: []string{"WAREHOUSES"}, kind: KindWarehouse, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"USER"}, plural: []string{"USERS"}, kind: KindUser, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"COMPUTE", "POOL"}, plural: []string{"COMPUTE", "POOLS"}, kind: KindComputePool, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"RESOURCE", "MONITOR"}, plural: []string{"RESOURCE", "MONITORS"}, kind: KindResourceMonitor, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"EXTERNAL", "VOLUME"}, plural: []string{"EXTERNAL", "VOLUMES"}, kind: KindExternalVolume, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"FAILOVER", "GROUP"}, plural: []string{"FAILOVER", "GROUPS"}, kind: KindFailoverGroup, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"REPLICATION", "GROUP"}, plural: []string{"REPLICATION", "GROUPS"}, kind: KindReplicationGroup, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"DATA", "EXCHANGE", "LISTING"}, plural: []string{"DATA", "EXCHANGE", "LISTINGS"}, kind: KindDataExchangeListing, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"APPLICATION", "PACKAGE"}, plural: []string{"APPLICATION", "PACKAGES"}, kind: KindApplicationPackage, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"APPLICATION"}, plural: []string{"APPLICATIONS"}, kind: KindApplication, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"INTEGRATION"}, plural: []string{"INTEGRATIONS"}, kind: KindIntegration, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"CONNECTION"}, plural: []string{"CONNECTIONS"}, kind: KindConnection, maxParts: 1, scope: scopeAccountObj},
	{singular: []string{"NETWORK", "POLICY"}, plural: []string{"NETWORK", "POLICIES"}, kind: KindNetworkPolicy, maxParts: 1, scope: scopeAccountObj},

	// Schema
	{singular: []string{"SCHEMA"}, plural: []string{"SCHEMAS"}, kind: KindSchema, maxParts: 2, scope: scopeSchema, shareAllowed: true},

	// Schema-level objects (multi-word before shorter prefixes)
	{singular: []string{"DYNAMIC", "TABLE"}, plural: []string{"DYNAMIC", "TABLES"}, kind: KindDynamicTable, maxParts: 3, scope: scopeSchemaObj, shareAllowed: true, shareBulkAllowed: true},
	{singular: []string{"EXTERNAL", "TABLE"}, plural: []string{"EXTERNAL", "TABLES"}, kind: KindExternalTable, maxParts: 3, scope: scopeSchemaObj, shareAllowed: true, shareBulkAllowed: true},
	{singular: []string{"ICEBERG", "TABLE"}, plural: []string{"ICEBERG", "TABLES"}, kind: KindIcebergTable, maxParts: 3, scope: scopeSchemaObj, shareAllowed: true, shareBulkAllowed: true},
	{singular: []string{"HYBRID", "TABLE"}, plural: []string{"HYBRID", "TABLES"}, kind: KindHybridTable, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"EVENT", "TABLE"}, plural: []string{"EVENT", "TABLES"}, kind: KindEventTable, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"TABLE"}, plural: []string{"TABLES"}, kind: KindTable, maxParts: 3, scope: scopeSchemaObj, shareAllowed: true, shareBulkAllowed: true},
	{singular: []string{"MATERIALIZED", "VIEW"}, plural: []string{"MATERIALIZED", "VIEWS"}, kind: KindMaterializedView, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"SEMANTIC", "VIEW"}, plural: []string{"SEMANTIC", "VIEWS"}, kind: KindSemanticView, maxParts: 3, scope: scopeSchemaObj, shareAllowed: true},
	{singular: []string{"VIEW"}, plural: []string{"VIEWS"}, kind: KindView, maxParts: 3, scope: scopeSchemaObj, shareAllowed: true, shareBulkAllowed: true},
	{singular: []string{"STAGE"}, plural: []string{"STAGES"}, kind: KindStage, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"FILE", "FORMAT"}, plural: []string{"FILE", "FORMATS"}, kind: KindFileFormat, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"EXTERNAL", "FUNCTION"}, plural: []string{"EXTERNAL", "FUNCTIONS"}, kind: KindExternalFunction, maxParts: 3, hasArgs: true, scope: scopeSchemaObj},
	{singular: []string{"DATA", "METRIC", "FUNCTION"}, plural: []string{"DATA", "METRIC", "FUNCTIONS"}, kind: KindDataMetricFunction, maxParts: 3, hasArgs: true, scope: scopeSchemaObj},
	{singular: []string{"FUNCTION"}, plural: []string{"FUNCTIONS"}, kind: KindFunction, maxParts: 3, hasArgs: true, scope: scopeSchemaObj, shareAllowed: true},
	{singular: []string{"PROCEDURE"}, plural: []string{"PROCEDURES"}, kind: KindProcedure, maxParts: 3, hasArgs: true, scope: scopeSchemaObj},
	{singular: []string{"SEQUENCE"}, plural: []string{"SEQUENCES"}, kind: KindSequence, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"STREAM"}, plural: []string{"STREAMS"}, kind: KindStream, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"TASK"}, plural: []string{"TASKS"}, kind: KindTask, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"PIPE"}, plural: []string{"PIPES"}, kind: KindPipe, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"ALERT"}, plural: []string{"ALERTS"}, kind: KindAlert, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"SECRET"}, plural: []string{"SECRETS"}, kind: KindSecret, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"TAG"}, plural: []string{"TAGS"}, kind: KindTag, maxParts: 3, scope: scopeSchemaObj, shareAllowed: true},
	{singular: []string{"NETWORK", "RULE"}, plural: []string{"NETWORK", "RULES"}, kind: KindNetworkRule, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"STREAMLIT"}, plural: []string{"STREAMLITS"}, kind: KindStreamlit, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"NOTEBOOK"}, plural: []string{"NOTEBOOKS"}, kind: KindNotebook, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"IMAGE", "REPOSITORY"}, plural: []string{"IMAGE", "REPOSITORIES"}, kind: KindImageRepository, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"CORTEX", "SEARCH", "SERVICE"}, plural: []string{"CORTEX", "SEARCH", "SERVICES"}, kind: KindCortexSearchService, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"SERVICE"}, plural: []string{"SERVICES"}, kind: KindService, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"MODEL"}, plural: []string{"MODELS"}, kind: KindModel, maxParts: 3, scope: scopeSchemaObj, shareAllowed: true},
	{singular: []string{"DATASET"}, plural: []string{"DATASETS"}, kind: KindDataset, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"AGENT"}, plural: []string{"AGENTS"}, kind: KindAgent, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"GIT", "REPOSITORY"}, plural: []string{"GIT", "REPOSITORIES"}, kind: KindGitRepository, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"DBT", "PROJECT"}, plural: []string{"DBT", "PROJECTS"}, kind: KindDbtProject, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"SNAPSHOT"}, plural: []string{"SNAPSHOTS"}, kind: KindSnapshot, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"MASKING", "POLICY"}, plural: []string{"MASKING", "POLICIES"}, kind: KindMaskingPolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"ROW", "ACCESS", "POLICY"}, plural: []string{"ROW", "ACCESS", "POLICIES"}, kind: KindRowAccessPolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"AGGREGATION", "POLICY"}, plural: []string{"AGGREGATION", "POLICIES"}, kind: KindAggregationPolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"AUTHENTICATION", "POLICY"}, plural: []string{"AUTHENTICATION", "POLICIES"}, kind: KindAuthenticationPolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"JOIN", "POLICY"}, plural: []string{"JOIN", "POLICIES"}, kind: KindJoinPolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"PACKAGES", "POLICY"}, plural: []string{"PACKAGES", "POLICIES"}, kind: KindPackagesPolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"PASSWORD", "POLICY"}, plural: []string{"PASSWORD", "POLICIES"}, kind: KindPasswordPolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"PRIVACY", "POLICY"}, plural: []string{"PRIVACY", "POLICIES"}, kind: KindPrivacyPolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"PROJECTION", "POLICY"}, plural: []string{"PROJECTION", "POLICIES"}, kind: KindProjectionPolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"SESSION", "POLICY"}, plural: []string{"SESSION", "POLICIES"}, kind: KindSessionPolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"STORAGE", "LIFECYCLE", "POLICY"}, plural: []string{"STORAGE", "LIFECYCLE", "POLICIES"}, kind: KindStorageLifecyclePolicy, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"CONTACT"}, plural: []string{"CONTACTS"}, kind: KindContact, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"MCP", "SERVER"}, plural: []string{"MCP", "SERVERS"}, kind: KindMcpServer, maxParts: 3, scope: scopeSchemaObj},
	{singular: []string{"GATEWAY"}, plural: []string{"GATEWAYS"}, kind: KindGateway, maxParts: 3, scope: scopeSchemaObj},
}

// privilegesByObjectType maps an uppercased singular object type (or "ACCOUNT")
// to the documented Snowflake privileges valid on that securable.
// Reference: https://docs.snowflake.com/en/user-guide/security-access-control-privileges
var privilegesByObjectType = map[string][][]string{
	"ACCOUNT": {
		{"APPLY", "AGGREGATION", "POLICY"},
		{"APPLY", "AUTHENTICATION", "POLICY"},
		{"APPLY", "JOIN", "POLICY"},
		{"APPLY", "MASKING", "POLICY"},
		{"APPLY", "PACKAGES", "POLICY"},
		{"APPLY", "PASSWORD", "POLICY"},
		{"APPLY", "PRIVACY", "POLICY"},
		{"APPLY", "PROJECTION", "POLICY"},
		{"APPLY", "ROW", "ACCESS", "POLICY"},
		{"APPLY", "SESSION", "POLICY"},
		{"APPLY", "STORAGE", "LIFECYCLE", "POLICY"},
		{"APPLY", "TAG"},
		{"ATTACH", "POLICY"},
		{"AUDIT"},
		{"BIND", "SERVICE", "ENDPOINT"},
		{"CREATE", "ACCOUNT"},
		{"CREATE", "APPLICATION"},
		{"CREATE", "APPLICATION", "PACKAGE"},
		{"CREATE", "COMPUTE", "POOL"},
		{"CREATE", "CONNECTION"},
		{"CREATE", "DATA", "EXCHANGE", "LISTING"},
		{"CREATE", "DATABASE"},
		{"CREATE", "EXTERNAL", "VOLUME"},
		{"CREATE", "FAILOVER", "GROUP"},
		{"CREATE", "INTEGRATION"},
		{"CREATE", "NETWORK", "POLICY"},
		{"CREATE", "REPLICATION", "GROUP"},
		{"CREATE", "RESOURCE", "MONITOR"},
		{"CREATE", "ROLE"},
		{"CREATE", "SHARE"},
		{"CREATE", "USER"},
		{"CREATE", "WAREHOUSE"},
		{"EXECUTE", "ALERT"},
		{"EXECUTE", "DATA", "METRIC", "FUNCTION"},
		{"EXECUTE", "MANAGED", "ALERT"},
		{"EXECUTE", "MANAGED", "TASK"},
		{"EXECUTE", "TASK"},
		{"IMPORT", "SHARE"},
		{"MANAGE", "ACCOUNT", "SUPPORT", "CASES"},
		{"MANAGE", "EVENT", "SHARING"},
		{"MANAGE", "GRANTS"},
		{"MANAGE", "LISTING", "AUTO", "FULFILLMENT"},
		{"MANAGE", "ORGANIZATION", "SUPPORT", "CASES"},
		{"MANAGE", "USER", "SUPPORT", "CASES"},
		{"MANAGE", "WAREHOUSES"},
		{"MODIFY", "LOG", "LEVEL"},
		{"MODIFY", "SESSION", "LOG", "LEVEL"},
		{"MODIFY", "SESSION", "TRACE", "LEVEL"},
		{"MODIFY", "TRACE", "LEVEL"},
		{"MONITOR", "EXECUTION"},
		{"MONITOR", "SECURITY"},
		{"MONITOR", "USAGE"},
		{"OVERRIDE", "SHARE", "RESTRICTIONS"},
		{"PURCHASE", "DATA", "EXCHANGE", "LISTING"},
		{"READ", "SESSION"},
		{"RESOLVE", "ALL"},
	},
	"WAREHOUSE": {
		{"MODIFY"}, {"MONITOR"}, {"OPERATE"}, {"USAGE"}, {"APPLYBUDGET"},
	},
	"COMPUTE POOL": {
		{"MODIFY"}, {"MONITOR"}, {"OPERATE"}, {"USAGE"}, {"APPLYBUDGET"},
	},
	"DATABASE": {
		{"CREATE", "DATABASE", "ROLE"},
		{"CREATE", "SCHEMA"},
		{"IMPORTED", "PRIVILEGES"},
		{"MODIFY"},
		{"MONITOR"},
		{"USAGE"},
		{"APPLYBUDGET"},
	},
	"SCHEMA": {
		{"ADD", "SEARCH", "OPTIMIZATION"},
		{"APPLYBUDGET"},
		{"CREATE", "AGENT"},
		{"CREATE", "AGGREGATION", "POLICY"},
		{"CREATE", "ALERT"},
		{"CREATE", "AUTHENTICATION", "POLICY"},
		{"CREATE", "CONTACT"},
		{"CREATE", "CORTEX", "SEARCH", "SERVICE"},
		{"CREATE", "DATA", "METRIC", "FUNCTION"},
		{"CREATE", "DATASET"},
		{"CREATE", "DBT", "PROJECT"},
		{"CREATE", "DYNAMIC", "TABLE"},
		{"CREATE", "EVENT", "TABLE"},
		{"CREATE", "EXTERNAL", "FUNCTION"},
		{"CREATE", "EXTERNAL", "TABLE"},
		{"CREATE", "FILE", "FORMAT"},
		{"CREATE", "FUNCTION"},
		{"CREATE", "GATEWAY"},
		{"CREATE", "GIT", "REPOSITORY"},
		{"CREATE", "HYBRID", "TABLE"},
		{"CREATE", "ICEBERG", "TABLE"},
		{"CREATE", "IMAGE", "REPOSITORY"},
		{"CREATE", "JOIN", "POLICY"},
		{"CREATE", "MASKING", "POLICY"},
		{"CREATE", "MATERIALIZED", "VIEW"},
		{"CREATE", "MCP", "SERVER"},
		{"CREATE", "MODEL"},
		{"CREATE", "NETWORK", "RULE"},
		{"CREATE", "NOTEBOOK"},
		{"CREATE", "PACKAGES", "POLICY"},
		{"CREATE", "PASSWORD", "POLICY"},
		{"CREATE", "PIPE"},
		{"CREATE", "PRIVACY", "POLICY"},
		{"CREATE", "PROCEDURE"},
		{"CREATE", "PROJECTION", "POLICY"},
		{"CREATE", "ROW", "ACCESS", "POLICY"},
		{"CREATE", "SECRET"},
		{"CREATE", "SEMANTIC", "VIEW"},
		{"CREATE", "SEQUENCE"},
		{"CREATE", "SERVICE"},
		{"CREATE", "SESSION", "POLICY"},
		{"CREATE", "SNAPSHOT"},
		{"CREATE", "STAGE"},
		{"CREATE", "STORAGE", "LIFECYCLE", "POLICY"},
		{"CREATE", "STREAM"},
		{"CREATE", "STREAMLIT"},
		{"CREATE", "TABLE"},
		{"CREATE", "TAG"},
		{"CREATE", "TASK"},
		{"CREATE", "VIEW"},
		{"MODIFY"},
		{"MONITOR"},
		{"USAGE"},
	},
	"TABLE": {
		{"SELECT"}, {"INSERT"}, {"UPDATE"}, {"DELETE"}, {"TRUNCATE"},
		{"REFERENCES"}, {"REBUILD"}, {"EVOLVE", "SCHEMA"}, {"APPLYBUDGET"},
	},
	"DYNAMIC TABLE": {
		{"SELECT"}, {"MONITOR"}, {"OPERATE"}, {"APPLYBUDGET"},
	},
	"EXTERNAL TABLE": {
		{"SELECT"}, {"REFERENCES"},
	},
	"ICEBERG TABLE": {
		{"SELECT"}, {"INSERT"}, {"UPDATE"}, {"DELETE"}, {"TRUNCATE"},
		{"REFERENCES"}, {"EVOLVE", "SCHEMA"}, {"APPLYBUDGET"},
	},
	"HYBRID TABLE": {
		{"SELECT"}, {"INSERT"}, {"UPDATE"}, {"DELETE"}, {"TRUNCATE"}, {"REFERENCES"},
	},
	"EVENT TABLE": {
		{"SELECT"}, {"INSERT"}, {"DELETE"}, {"TRUNCATE"},
	},
	"VIEW": {
		{"SELECT"}, {"REFERENCES"}, {"REBUILD"},
	},
	"MATERIALIZED VIEW": {
		{"SELECT"}, {"REFERENCES"}, {"REBUILD"}, {"APPLYBUDGET"},
	},
	"SEMANTIC VIEW": {
		{"SELECT"}, {"REFERENCES"},
	},
	"STAGE": {
		{"READ"}, {"WRITE"}, {"USAGE"},
	},
	"FILE FORMAT": {
		{"USAGE"},
	},
	"FUNCTION": {
		{"USAGE"},
	},
	"EXTERNAL FUNCTION": {
		{"USAGE"},
	},
	"DATA METRIC FUNCTION": {
		{"USAGE"},
	},
	"PROCEDURE": {
		{"USAGE"},
	},
	"SEQUENCE": {
		{"USAGE"},
	},
	"STREAM": {
		{"SELECT"},
	},
	"TASK": {
		{"MONITOR"}, {"OPERATE"}, {"APPLYBUDGET"},
	},
	"PIPE": {
		{"MONITOR"}, {"OPERATE"}, {"APPLYBUDGET"},
	},
	"ALERT": {
		{"MONITOR"}, {"OPERATE"},
	},
	"SECRET": {
		{"READ"}, {"USAGE"},
	},
	"TAG": {
		{"APPLY"}, {"READ"},
	},
	"NETWORK RULE": {
		{"USAGE"},
	},
	"STREAMLIT": {
		{"USAGE"},
	},
	"NOTEBOOK": {
		{"USAGE"}, {"MONITOR"},
	},
	"IMAGE REPOSITORY": {
		{"READ"}, {"WRITE"},
	},
	"SERVICE": {
		{"MONITOR"}, {"OPERATE"}, {"USAGE"},
	},
	"CORTEX SEARCH SERVICE": {
		{"USAGE"},
	},
	"MODEL": {
		{"USAGE"}, {"MODIFY"},
	},
	"DATASET": {
		{"USAGE"},
	},
	"AGENT": {
		{"USAGE"}, {"MODIFY"}, {"MONITOR"},
	},
	"GIT REPOSITORY": {
		{"READ"}, {"WRITE"},
	},
	"DBT PROJECT": {
		{"USAGE"}, {"MODIFY"}, {"MONITOR"},
	},
	"SNAPSHOT": {
		{"USAGE"}, {"APPLY"},
	},
	"CONTACT": {
		{"APPLY"},
	},
	"MCP SERVER": {
		{"USAGE"},
	},
	"GATEWAY": {
		{"USAGE"}, {"MONITOR"}, {"MODIFY"},
	},
	"MASKING POLICY":           {{"APPLY"}},
	"ROW ACCESS POLICY":        {{"APPLY"}},
	"AGGREGATION POLICY":       {{"APPLY"}},
	"AUTHENTICATION POLICY":    {{"APPLY"}},
	"JOIN POLICY":              {{"APPLY"}},
	"PACKAGES POLICY":          {{"APPLY"}},
	"PASSWORD POLICY":          {{"APPLY"}},
	"PRIVACY POLICY":           {{"APPLY"}},
	"PROJECTION POLICY":        {{"APPLY"}},
	"SESSION POLICY":           {{"APPLY"}},
	"STORAGE LIFECYCLE POLICY": {{"APPLY"}},
	"NETWORK POLICY":           {{"APPLY"}},
	"USER":                     {{"MONITOR"}},
	"RESOURCE MONITOR":         {{"MODIFY"}, {"MONITOR"}},
	"INTEGRATION":              {{"USAGE"}, {"USE_ANY_ROLE"}},
	"EXTERNAL VOLUME":          {{"USAGE"}},
	"CONNECTION":               {{"FAILOVER"}},
	"FAILOVER GROUP":           {{"FAILOVER"}, {"MODIFY"}, {"MONITOR"}, {"REPLICATE"}},
	"REPLICATION GROUP":        {{"MODIFY"}, {"MONITOR"}, {"REPLICATE"}},
	"DATA EXCHANGE LISTING":    {{"MODIFY"}, {"MONITOR"}, {"USAGE"}},
	"APPLICATION":              {{"USAGE"}, {"MODIFY"}, {"MONITOR"}},
	"APPLICATION PACKAGE":      {{"CREATE", "RELEASE", "DIRECTIVE"}, {"DEVELOP"}, {"INSTALL"}, {"MANAGE", "RELEASES"}, {"MANAGE", "VERSIONS"}},
}

// sharePrivilegesByObjectType maps an uppercased singular object type to the
// privileges valid in `GRANT/REVOKE <privilege> ON <obj> TO/FROM SHARE`.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-privilege-share
var sharePrivilegesByObjectType = map[string][][]string{
	"DATABASE":       {{"USAGE"}, {"REFERENCE_USAGE"}},
	"SCHEMA":         {{"USAGE"}},
	"FUNCTION":       {{"USAGE"}},
	"MODEL":          {{"USAGE"}},
	"SEMANTIC VIEW":  {{"REFERENCES"}, {"SELECT"}},
	"TABLE":          {{"SELECT"}, {"EVOLVE", "SCHEMA"}},
	"EXTERNAL TABLE": {{"SELECT"}},
	"ICEBERG TABLE":  {{"SELECT"}},
	"DYNAMIC TABLE":  {{"SELECT"}},
	"VIEW":           {{"SELECT"}},
	"TAG":            {{"READ"}},
}

// allPrivilegePhrases is the deduplicated union of all documented Snowflake
// privilege phrases (longest-first within shared first words so e.g.
// `CREATE DATABASE ROLE` is tried before `CREATE DATABASE`).
var allPrivilegePhrases = buildAllPrivilegePhrases()

func buildAllPrivilegePhrases() [][]string {
	seen := make(map[string]struct{})
	var list [][]string
	add := func(p []string) {
		key := strings.Join(p, " ")
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		list = append(list, p)
	}
	for _, group := range privilegesByObjectType {
		for _, p := range group {
			add(p)
		}
	}
	for _, group := range sharePrivilegesByObjectType {
		for _, p := range group {
			add(p)
		}
	}
	// Longest phrases first so multi-word privileges win over single-word prefixes
	// (e.g. `MODIFY LOG LEVEL` before `MODIFY`, `CREATE DATABASE ROLE` before `CREATE DATABASE`).
	slices.SortStableFunc(list, func(a, b []string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(strings.Join(a, " "), strings.Join(b, " "))
	})
	return list
}

// granteeKindKeywords are keywords that introduce a grantee clause (`TO ROLE`,
// `TO USER`, `TO DATABASE ROLE`, `TO APPLICATION [ROLE]`, `TO SHARE`). A bare
// grantee name (when ROLE or USER is omitted) must never consume one of these.
var granteeKindKeywords = []string{"ROLE", "USER", "DATABASE", "APPLICATION", "SHARE"}

// nonPrivilegeGrantStarters cannot begin a privilege list in GRANT/REVOKE
// because they exclusively belong to dedicated GRANT/REVOKE command forms.
func (v *Validator) isNonPrivilegeGrantStart() bool {
	if v.AtEnd() {
		return false
	}
	t := v.Peek()
	if t.Kind == sqltok.QuotedIdent || !t.Kind.IsIdentLike() {
		return false
	}
	w := strings.ToUpper(t.Text(v.src))
	switch w {
	case "ROLE", "OWNERSHIP", "CALLER", "INHERITED", "ON", "TO", "FROM", "GRANT":
		return true
	case "DATABASE", "APPLICATION", "SERVICE":
		// DATABASE ROLE / APPLICATION ROLE / SERVICE ROLE are role-grant forms.
		if v.pos+1 < len(v.tokens) && v.tokens[v.pos+1].Kind.IsIdentLike() &&
			strings.EqualFold(v.tokens[v.pos+1].Text(v.src), "ROLE") {
			return true
		}
		// Incomplete `GRANT DATABASE |`, `GRANT APPLICATION |`, `GRANT SERVICE |`
		// at EOF belongs to the corresponding role-grant rule, not a privilege.
		if v.pos+1 >= len(v.tokens) {
			return true
		}
	case "ALL":
		// `ALL CALLER` / `ALL INHERITED` belong to ParseGrantCaller / ParseRevokeCaller.
		if v.pos+1 < len(v.tokens) && v.tokens[v.pos+1].Kind.IsIdentLike() {
			next := strings.ToUpper(v.tokens[v.pos+1].Text(v.src))
			if next == "CALLER" || next == "INHERITED" {
				return true
			}
		}
	}
	return false
}

// parseSinglePrivilege matches one privilege item: `ALL [ PRIVILEGES ]`, any
// documented privilege phrase, or (only when non-EOF and not a clause boundary)
// an unknown future privilege word sequence up to `,` or `ON`.
func (v *Validator) parseSinglePrivilege(allowAll bool) bool {
	if allowAll {
		if v.Sequence(
			func() bool { return v.MatchWord("ALL") },
			func() bool { return v.Optional(func() bool { return v.MatchWord("PRIVILEGES") }) },
		) {
			return true
		}
	}
	for _, p := range allPrivilegePhrases {
		if v.phrase(p...) {
			return true
		}
	}
	// Non-EOF fallback for future/unlisted Snowflake privileges (prevents false
	// positive diagnostics without polluting ExpectedAt with "identifier").
	if !v.AtEnd() && v.Peek().Kind.IsIdentLike() {
		w := strings.ToUpper(v.Peek().Text(v.src))
		if w != "ON" && w != "TO" && w != "FROM" && w != "ROLE" && w != "OWNERSHIP" && w != "CALLER" && w != "INHERITED" {
			v.advance()
			for !v.AtEnd() && v.Peek().Kind.IsIdentLike() {
				nw := strings.ToUpper(v.Peek().Text(v.src))
				if nw == "ON" || nw == "TO" || nw == "FROM" {
					break
				}
				v.advance()
			}
			return true
		}
	}
	return false
}

// parsePrivilegeList matches a comma-separated list of one or more privileges
// (or `ALL [ PRIVILEGES ]`). Rejects non-privilege GRANT/REVOKE starters so
// role/ownership/caller commands never leak into privilege rules.
func (v *Validator) parsePrivilegeList(allowAll bool) bool {
	if v.isNonPrivilegeGrantStart() {
		return false
	}
	if !v.parseSinglePrivilege(allowAll) {
		return false
	}
	return v.ZeroOrMore(func() bool {
		return v.Sequence(
			func() bool { return v.Match(sqltok.Comma) },
			func() bool { return v.parseSinglePrivilege(false) },
		)
	})
}

type securableOptions struct {
	allowAccount          bool // ON ACCOUNT
	allowAccountObjs      bool // ON WAREHOUSE / DATABASE / USER / …
	allowSchema           bool // ON SCHEMA / ALL|FUTURE SCHEMAS
	allowSchemaObjs       bool // ON TABLE / VIEW / …
	allowRoleLike         bool // ON ROLE / DATABASE ROLE / SHARE (OWNERSHIP / SHOW GRANTS ON)
	allowAll              bool // ON ALL <plural> IN …
	allowFuture           bool // ON FUTURE <plural> IN …
	allowAllInAccount     bool // ON ALL <plural> IN ACCOUNT / APPLICATION [PACKAGE] (caller grants)
	allowAllInDatabase    bool // ON ALL <plural> IN DATABASE <db>
	allowFutureInDatabase bool // ON FUTURE <plural> IN DATABASE <db>
	shareOnly             bool // restrict to share-allowed securables
	boundary              string
}

// parseGrantSecurable parses the securable target after `ON` in GRANT, REVOKE,
// GRANT OWNERSHIP, GRANT/REVOKE CALLER, and SHOW GRANTS ON.
func (v *Validator) parseGrantSecurable(opts securableOptions) bool {
	specAllowed := func(s grantObjectSpec) bool {
		if opts.shareOnly {
			return s.shareAllowed
		}
		switch s.scope {
		case scopeAccountObj:
			return opts.allowAccountObjs
		case scopeSchema:
			return opts.allowSchema
		case scopeSchemaObj:
			return opts.allowSchemaObjs
		case scopeRoleLike:
			return opts.allowRoleLike
		}
		return false
	}
	pluralAllowed := func(s grantObjectSpec) bool {
		if len(s.plural) == 0 {
			return false
		}
		if opts.shareOnly {
			return s.shareBulkAllowed
		}
		return (s.scope == scopeSchema && opts.allowSchema) ||
			(s.scope == scopeSchemaObj && opts.allowSchemaObjs) ||
			(s.scope == scopeAccountObj && opts.allowAllInAccount)
	}

	parseInScope := func(isFuture bool) bool {
		return v.Sequence(
			func() bool { return v.MatchWord("IN") },
			func() bool {
				var alts []Rule
				if !isFuture && opts.allowAllInAccount {
					alts = append(alts,
						func() bool { return v.MatchWord("ACCOUNT") },
						func() bool {
							return v.Sequence(
								func() bool { return v.phrase("APPLICATION", "PACKAGE") },
								func() bool { return v.parseIdentKindN(KindApplicationPackage, 1) },
							)
						},
						func() bool {
							return v.Sequence(
								func() bool { return v.MatchWord("APPLICATION") },
								func() bool { return v.parseIdentKindExcluding(KindApplication, 1, "PACKAGE") },
							)
						},
					)
				}
				allowDB := (!isFuture && opts.allowAllInDatabase) || (isFuture && opts.allowFutureInDatabase)
				if allowDB {
					alts = append(alts, func() bool {
						return v.Sequence(
							func() bool { return v.MatchWord("DATABASE") },
							func() bool { return v.parseIdentKindN(KindDatabase, 1) },
						)
					})
				}
				alts = append(alts, func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("SCHEMA") },
						func() bool { return v.parseIdentKindN(KindSchema, 2) },
					)
				})
				return v.Choice(alts...)
			},
		)
	}

	parsePluralTarget := func(isFuture bool) bool {
		// Match any allowed plural object type, then `IN ...`.
		var alts []Rule
		for _, spec := range grantObjectSpecs {
			if !pluralAllowed(spec) {
				continue
			}
			sp := spec
			alts = append(alts, func() bool {
				if !v.phrase(sp.plural...) {
					return false
				}
				// `ALL/FUTURE SCHEMAS` is only valid IN DATABASE.
				if sp.scope == scopeSchema {
					return v.Sequence(
						func() bool { return v.MatchWord("IN") },
						func() bool { return v.MatchWord("DATABASE") },
						func() bool { return v.parseIdentKindN(KindDatabase, 1) },
					)
				}
				return parseInScope(isFuture)
			})
		}
		if v.Choice(alts...) {
			return true
		}
		// Non-EOF fallback for future plural object types (e.g. `ALL OPENFLOW DEPLOYMENTS IN ...`).
		if !v.AtEnd() && v.Peek().Kind.IsIdentLike() {
			saved := v.save()
			consumed := false
			for !v.AtEnd() && v.Peek().Kind.IsIdentLike() {
				w := strings.ToUpper(v.Peek().Text(v.src))
				if w == "IN" || w == opts.boundary {
					break
				}
				v.advance()
				consumed = true
			}
			if consumed && parseInScope(isFuture) {
				return true
			}
			v.restore(saved)
		}
		return false
	}

	var topAlts []Rule

	if opts.allowAccount {
		topAlts = append(topAlts, func() bool { return v.MatchWord("ACCOUNT") })
	}
	if opts.allowAll {
		topAlts = append(topAlts, func() bool {
			return v.Sequence(
				func() bool { return v.MatchWord("ALL") },
				func() bool { return parsePluralTarget(false) },
			)
		})
	}
	if opts.allowFuture {
		topAlts = append(topAlts, func() bool {
			return v.Sequence(
				func() bool { return v.MatchWord("FUTURE") },
				func() bool { return parsePluralTarget(true) },
			)
		})
	}
	for _, spec := range grantObjectSpecs {
		if !specAllowed(spec) {
			continue
		}
		sp := spec
		topAlts = append(topAlts, func() bool {
			return v.Sequence(
				func() bool { return v.phrase(sp.singular...) },
				func() bool {
					// Avoid swallowing the second word of a longer sibling type
					// (e.g. `ON DATABASE ROLE` vs `ON DATABASE <db>`).
					if len(sp.singular) == 1 && sp.singular[0] == "DATABASE" && opts.allowRoleLike {
						return v.parseIdentKindExcluding(sp.kind, sp.maxParts, "ROLE")
					}
					if len(sp.singular) == 1 && sp.singular[0] == "APPLICATION" && opts.allowAccountObjs {
						return v.parseIdentKindExcluding(sp.kind, sp.maxParts, "PACKAGE", "ROLE")
					}
					return v.parseIdentKindN(sp.kind, sp.maxParts)
				},
				func() bool {
					if !sp.hasArgs {
						return true
					}
					return v.Optional(v.consumeBalancedParens)
				},
			)
		})
	}

	if v.Choice(topAlts...) {
		return true
	}

	// Non-EOF fallback for `CLASS <class_name> <instance_name>` or future
	// Snowflake object types (e.g. `OPENFLOW DEPLOYMENT <name>`). Requires the
	// boundary keyword (TO/FROM) to be present when opts.boundary != "" so an
	// incomplete securable prefix like `ON COMPUTE POOL |` or `ON ALL TABLES IN |`
	// never triggers the fallback and never leaks `TO`/`FROM` into ExpectedAt.
	if !v.AtEnd() && v.Peek().Kind.IsIdentLike() {
		w := strings.ToUpper(v.Peek().Text(v.src))
		if w != opts.boundary && w != "TO" && w != "FROM" && w != "LIMIT" && w != "ALL" && w != "FUTURE" {
			saved := v.save()
			depth := 0
			consumed := 0
			hitBoundary := false
			for !v.AtEnd() {
				t := v.Peek()
				if depth == 0 && t.Kind.IsIdentLike() {
					tw := strings.ToUpper(t.Text(v.src))
					if (opts.boundary != "" && tw == opts.boundary) ||
						(opts.boundary == "" && tw == "LIMIT") {
						hitBoundary = true
						break
					}
				}
				switch t.Kind {
				case sqltok.LParen:
					depth++
				case sqltok.RParen:
					if depth > 0 {
						depth--
					}
				}
				v.advance()
				consumed++
			}
			// Require at least `<type> <name>` (≥2 tokens), balanced parens, and
			// an explicit boundary when one is expected (so incomplete prefixes fail).
			if consumed >= 2 && depth == 0 && (opts.boundary == "" || hitBoundary) {
				return true
			}
			v.restore(saved)
		}
	}
	return false
}

// narrowGrantRevokePrivileges refines ExpectedAt when the cursor sits inside the
// privilege list of a GRANT or REVOKE statement and `ON [ALL|FUTURE] <object_type>`
// already appears after the cursor. When matched, only privileges valid for that
// target object type (and target SHARE if `TO/FROM SHARE` follows) are returned.
func (v *Validator) narrowGrantRevokePrivileges(end int, base []string) ([]string, bool) {
	if end < 1 || end >= len(v.tokens) {
		return nil, false
	}
	lead := strings.ToUpper(v.tokens[0].Text(v.src))
	if lead != "GRANT" && lead != "REVOKE" {
		return nil, false
	}

	// Skip past the statement header (GRANT | REVOKE [GRANT OPTION FOR] |
	// [ALL] [INHERITED] CALLER) to find where the privilege list begins.
	privStart := 1
	isCaller := false
	if lead == "REVOKE" &&
		privStart+2 < end &&
		strings.EqualFold(v.tokens[privStart].Text(v.src), "GRANT") &&
		strings.EqualFold(v.tokens[privStart+1].Text(v.src), "OPTION") &&
		strings.EqualFold(v.tokens[privStart+2].Text(v.src), "FOR") {
		privStart += 3
	}
	if privStart < end && strings.EqualFold(v.tokens[privStart].Text(v.src), "ALL") {
		// Check for `ALL [INHERITED] CALLER`.
		if privStart+1 < end && strings.EqualFold(v.tokens[privStart+1].Text(v.src), "CALLER") {
			return nil, false
		}
		if privStart+2 < end &&
			strings.EqualFold(v.tokens[privStart+1].Text(v.src), "INHERITED") &&
			strings.EqualFold(v.tokens[privStart+2].Text(v.src), "CALLER") {
			return nil, false
		}
	}
	if privStart < end && strings.EqualFold(v.tokens[privStart].Text(v.src), "INHERITED") {
		if privStart+1 < end && strings.EqualFold(v.tokens[privStart+1].Text(v.src), "CALLER") {
			privStart += 2
			isCaller = true
		} else {
			return nil, false
		}
	} else if privStart < end && strings.EqualFold(v.tokens[privStart].Text(v.src), "CALLER") {
		privStart++
		isCaller = true
	}

	// If `ON` already appeared before the cursor, we are past the privilege list.
	for i := privStart; i < end; i++ {
		if v.tokens[i].Kind.IsIdentLike() && strings.EqualFold(v.tokens[i].Text(v.src), "ON") {
			return nil, false
		}
	}

	// Find `ON` at paren-depth 0 in the suffix tokens after the cursor.
	onIdx := -1
	depth := 0
	for i := end; i < len(v.tokens); i++ {
		t := v.tokens[i]
		if depth == 0 && t.Kind.IsIdentLike() && strings.EqualFold(t.Text(v.src), "ON") {
			onIdx = i
			break
		}
		switch t.Kind {
		case sqltok.LParen:
			depth++
		case sqltok.RParen:
			if depth > 0 {
				depth--
			}
		}
	}
	if onIdx < 0 || onIdx+1 >= len(v.tokens) {
		return nil, false
	}

	// Determine the target object type right after `ON [ALL | FUTURE]`.
	objType := v.detectSecurableObjectType(onIdx + 1)
	if objType == "" {
		return nil, false
	}

	// Check whether `TO SHARE` or `FROM SHARE` follows later in the statement.
	toShare := false
	granteeVerb := "TO"
	if lead == "REVOKE" {
		granteeVerb = "FROM"
	}
	for i := onIdx + 1; i+1 < len(v.tokens); i++ {
		if v.tokens[i].Kind.IsIdentLike() && strings.EqualFold(v.tokens[i].Text(v.src), granteeVerb) &&
			v.tokens[i+1].Kind.IsIdentLike() && strings.EqualFold(v.tokens[i+1].Text(v.src), "SHARE") {
			toShare = true
			break
		}
	}

	var allowed [][]string
	if toShare {
		allowed = sharePrivilegesByObjectType[objType]
	} else {
		allowed = privilegesByObjectType[objType]
	}
	if len(allowed) == 0 {
		return nil, false
	}

	// Split the prefix privilege tokens [privStart:end] by commas to collect
	// already-entered privileges and the partial words of the current item.
	alreadyUsed := make(map[string]bool)
	var curWords []string
	itemCount := 0
	for i := privStart; i < end; i++ {
		t := v.tokens[i]
		if t.Kind == sqltok.Comma {
			if len(curWords) > 0 {
				alreadyUsed[strings.Join(curWords, " ")] = true
				curWords = nil
			}
			itemCount++
			continue
		}
		if t.Kind.IsIdentLike() {
			curWords = append(curWords, strings.ToUpper(t.Text(v.src)))
		}
	}

	// Build narrowed keyword suggestions for curWords against allowed phrases.
	seen := make(map[string]struct{})
	var out []string
	addKW := func(w string) {
		if _, ok := seen[w]; ok {
			return
		}
		seen[w] = struct{}{}
		out = append(out, w)
	}

	if len(curWords) == 0 {
		if itemCount == 0 && !toShare {
			addKW("ALL")
		}
		for _, p := range allowed {
			if alreadyUsed[strings.Join(p, " ")] {
				continue
			}
			addKW(p[0])
		}
		if itemCount == 0 && !toShare && !isCaller && lead == "GRANT" && objType != "ACCOUNT" {
			addKW("OWNERSHIP")
		}
		if itemCount == 0 && !toShare && !isCaller && lead == "REVOKE" && privStart == 1 {
			addKW("GRANT")
		}
		return out, true
	}

	// Check `ALL` -> `PRIVILEGES`.
	if len(curWords) == 1 && curWords[0] == "ALL" && itemCount == 0 && !toShare {
		addKW("PRIVILEGES")
		return out, true
	}

	// Match multi-word privilege prefixes (e.g. `CREATE | ON SCHEMA s`).
	matchedComplete := false
	for _, p := range allowed {
		if len(p) < len(curWords) {
			continue
		}
		match := true
		for i := range curWords {
			if p[i] != curWords[i] {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if len(p) == len(curWords) {
			matchedComplete = true
		} else {
			addKW(p[len(curWords)])
		}
	}
	if matchedComplete {
		addKW(",")
		if onIdx > end {
			addKW("ON")
		}
	}
	if len(out) > 0 {
		return out, true
	}
	return base, false
}

// detectSecurableObjectType reads the securable object type starting at token
// index start (right after `ON`), returning the canonical uppercased singular
// name (e.g. "ACCOUNT", "WAREHOUSE", "TABLE", "DYNAMIC TABLE") or "".
func (v *Validator) detectSecurableObjectType(start int) string {
	if start >= len(v.tokens) || !v.tokens[start].Kind.IsIdentLike() {
		return ""
	}
	first := strings.ToUpper(v.tokens[start].Text(v.src))
	if first == "ACCOUNT" {
		return "ACCOUNT"
	}
	idx := start
	isPlural := false
	if first == "ALL" || first == "FUTURE" {
		idx++
		isPlural = true
		if idx >= len(v.tokens) {
			return ""
		}
	}
	matchWords := func(words []string) bool {
		if idx+len(words) > len(v.tokens) {
			return false
		}
		for i, w := range words {
			if !v.tokens[idx+i].Kind.IsIdentLike() || !strings.EqualFold(v.tokens[idx+i].Text(v.src), w) {
				return false
			}
		}
		return true
	}
	for _, sp := range grantObjectSpecs {
		if isPlural {
			if len(sp.plural) > 0 && matchWords(sp.plural) {
				return strings.Join(sp.singular, " ")
			}
		} else {
			if matchWords(sp.singular) {
				return strings.Join(sp.singular, " ")
			}
		}
	}
	return ""
}

// ParseGrantApplicationRole validates the Snowflake `GRANT APPLICATION ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-application-role
//
// Syntax:
//
//	GRANT APPLICATION ROLE <name>
//	  TO { ROLE <parent_role_name>
//	     | APPLICATION ROLE <application_role_name>
//	     | APPLICATION <application_name>
//	     | USER <user_name> }
func (v *Validator) ParseGrantApplicationRole() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.phrase("APPLICATION", "ROLE") },
		func() bool { return v.parseIdentKindN(KindApplicationRole, 2) },
		func() bool { return v.MatchWord("TO") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("APPLICATION", "ROLE") },
						func() bool { return v.parseIdentKindN(KindApplicationRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("APPLICATION") },
						func() bool { return v.parseIdentKindExcluding(KindApplication, 1, "ROLE") },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("USER") },
						func() bool { return v.parseIdentKindN(KindUser, 1) },
					)
				},
			)
		},
	)
}

// ParseGrantCaller validates the Snowflake `GRANT CALLER` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-caller
//
// Syntax:
//
//	GRANT CALLER <object_privilege> [ , <object_privilege> ... ]
//	  ON <object_type> <object_name>
//	  TO { ROLE <role_name> | DATABASE ROLE <db_role_name> | APPLICATION <app_name> }
//
//	GRANT ALL CALLER PRIVILEGES
//	  ON <object_type> <object_name>
//	  TO { ROLE <role_name> | DATABASE ROLE <db_role_name> | APPLICATION <app_name> }
//
//	GRANT INHERITED CALLER <object_privilege> [ , <object_privilege> ... ]
//	  ON ALL <object_type_plural>
//	  IN { ACCOUNT | DATABASE <db_name> | SCHEMA <schema_name> | APPLICATION <app_name> | APPLICATION PACKAGE <app_pkg_name> }
//	  TO { ROLE <role_name> | DATABASE ROLE <db_role_name> | APPLICATION <app_name> }
//
//	GRANT ALL INHERITED CALLER PRIVILEGES
//	  ON ALL <object_type_plural>
//	  IN { ACCOUNT | DATABASE <db_name> | SCHEMA <schema_name> | APPLICATION <app_name> | APPLICATION PACKAGE <app_pkg_name> }
//	  TO { ROLE <role_name> | DATABASE ROLE <db_role_name> | APPLICATION <app_name> }
func (v *Validator) ParseGrantCaller() bool {
	callerGrantee := func() bool {
		return v.Choice(
			func() bool {
				return v.Sequence(
					func() bool { return v.phrase("DATABASE", "ROLE") },
					func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
				)
			},
			func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("ROLE") },
					func() bool { return v.parseIdentKindN(KindRole, 1) },
				)
			},
			func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("APPLICATION") },
					func() bool { return v.parseIdentKindN(KindApplication, 1) },
				)
			},
		)
	}
	directSecurable := securableOptions{
		allowAccount:     true,
		allowAccountObjs: true,
		allowSchema:      true,
		allowSchemaObjs:  true,
		boundary:         "TO",
	}
	inheritedSecurable := securableOptions{
		allowAccountObjs:   true,
		allowSchema:        true,
		allowSchemaObjs:    true,
		allowAll:           true,
		allowAllInAccount:  true,
		allowAllInDatabase: true,
		boundary:           "TO",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool {
			return v.Choice(
				// GRANT ALL INHERITED CALLER PRIVILEGES ON ALL ...
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("ALL", "INHERITED", "CALLER", "PRIVILEGES") },
						func() bool { return v.MatchWord("ON") },
						func() bool { return v.parseGrantSecurable(inheritedSecurable) },
					)
				},
				// GRANT ALL CALLER PRIVILEGES ON <object_type> <object_name>
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("ALL", "CALLER", "PRIVILEGES") },
						func() bool { return v.MatchWord("ON") },
						func() bool { return v.parseGrantSecurable(directSecurable) },
					)
				},
				// GRANT INHERITED CALLER <privs> ON ALL ...
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("INHERITED", "CALLER") },
						func() bool { return v.parsePrivilegeList(false) },
						func() bool { return v.MatchWord("ON") },
						func() bool { return v.parseGrantSecurable(inheritedSecurable) },
					)
				},
				// GRANT CALLER <privs> ON <object_type> <object_name>
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("CALLER") },
						func() bool { return v.parsePrivilegeList(false) },
						func() bool { return v.MatchWord("ON") },
						func() bool { return v.parseGrantSecurable(directSecurable) },
					)
				},
			)
		},
		func() bool { return v.MatchWord("TO") },
		callerGrantee,
	)
}

// ParseGrantDatabaseRole validates the Snowflake `GRANT DATABASE ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-database-role
//
// Syntax:
//
//	GRANT DATABASE ROLE <name>
//	  TO { DATABASE ROLE <parent_role_name>
//	     | ROLE <parent_role_name>
//	     | USER <user_name>
//	     | APPLICATION <app_name> }
func (v *Validator) ParseGrantDatabaseRole() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.phrase("DATABASE", "ROLE") },
		func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
		func() bool { return v.MatchWord("TO") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("DATABASE", "ROLE") },
						func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("USER") },
						func() bool { return v.parseIdentKindN(KindUser, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("APPLICATION") },
						func() bool { return v.parseIdentKindN(KindApplication, 1) },
					)
				},
			)
		},
	)
}

// ParseGrantDatabaseRoleToShare validates the Snowflake `GRANT DATABASE ROLE TO SHARE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-database-role-share
//
// Syntax:
//
//	GRANT DATABASE ROLE <name>
//	  TO SHARE <share_name>
func (v *Validator) ParseGrantDatabaseRoleToShare() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.phrase("DATABASE", "ROLE") },
		func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
		func() bool { return v.MatchWord("TO") },
		func() bool { return v.MatchWord("SHARE") },
		func() bool { return v.parseIdentKindN(KindShare, 1) },
	)
}

// ParseGrantOwnership validates the Snowflake `GRANT OWNERSHIP` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-ownership
//
// Syntax:
//
//	GRANT OWNERSHIP
//	  { ON {
//	            <object_type> <object_name>
//	          | ALL <object_type_plural> IN { DATABASE <database_name> | SCHEMA <schema_name> }
//	       }
//	    | ON FUTURE <object_type_plural> IN { DATABASE <database_name> | SCHEMA <schema_name> }
//	  }
//	  TO { ROLE <role_name> | DATABASE ROLE <database_role_name> }
//	  [ { REVOKE | COPY } CURRENT GRANTS ]
//
//	GRANT OWNERSHIP
//	  ON <class_name> <instance_name>
//	  TO { ROLE <role_name> | DATABASE ROLE <database_role_name> }
//	  [ { REVOKE | COPY } CURRENT GRANTS ]
func (v *Validator) ParseGrantOwnership() bool {
	ownershipSecurable := securableOptions{
		allowAccountObjs:      true,
		allowSchema:           true,
		allowSchemaObjs:       true,
		allowRoleLike:         true,
		allowAll:              true,
		allowFuture:           true,
		allowAllInDatabase:    true,
		allowFutureInDatabase: true,
		boundary:              "TO",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.MatchWord("OWNERSHIP") },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(ownershipSecurable) },
		func() bool { return v.MatchWord("TO") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("DATABASE", "ROLE") },
						func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
			)
		},
		func() bool {
			return v.Optional(func() bool {
				return v.Sequence(
					v.wordsValue("REVOKE", "COPY"),
					func() bool { return v.phrase("CURRENT", "GRANTS") },
				)
			})
		},
	)
}

// ParseGrantPrivsToRole validates the Snowflake `GRANT <privileges> TO ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-privilege
//
// Syntax:
//
//	GRANT {  { globalPrivileges         | ALL [ PRIVILEGES ] } ON ACCOUNT
//	       | { accountObjectPrivileges  | ALL [ PRIVILEGES ] } ON { USER | RESOURCE MONITOR | WAREHOUSE | COMPUTE POOL | DATABASE | DATA EXCHANGE LISTING | INTEGRATION | CONNECTION | FAILOVER GROUP | REPLICATION GROUP | EXTERNAL VOLUME } <object_name>
//	       | { schemaPrivileges         | ALL [ PRIVILEGES ] } ON { SCHEMA <schema_name> | ALL SCHEMAS IN DATABASE <db_name> | FUTURE SCHEMAS IN DATABASE <db_name> }
//	       | { schemaObjectPrivileges   | ALL [ PRIVILEGES ] } ON { <object_type> <object_name> | ALL <object_type_plural> IN { DATABASE <db_name> | SCHEMA <schema_name> } | FUTURE <object_type_plural> IN { DATABASE <db_name> | SCHEMA <schema_name> } }
//	      }
//	  TO { [ ROLE ] <role_name> | DATABASE ROLE <database_role_name> }
//	  [ WITH GRANT OPTION ]
func (v *Validator) ParseGrantPrivsToRole() bool {
	sec := securableOptions{
		allowAccount:          true,
		allowAccountObjs:      true,
		allowSchema:           true,
		allowSchemaObjs:       true,
		allowAll:              true,
		allowFuture:           true,
		allowAllInDatabase:    true,
		allowFutureInDatabase: true,
		boundary:              "TO",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.parsePrivilegeList(true) },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(sec) },
		func() bool { return v.MatchWord("TO") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("DATABASE", "ROLE") },
						func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
				func() bool {
					return v.parseIdentKindExcluding(KindRole, 1, granteeKindKeywords...)
				},
			)
		},
		func() bool {
			return v.Optional(func() bool { return v.phrase("WITH", "GRANT", "OPTION") })
		},
	)
}

// ParseGrantPrivsToApplication validates the Snowflake `GRANT <privileges> TO APPLICATION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-privilege-application
//
// Syntax:
//
//	GRANT {  { globalPrivileges } ON ACCOUNT
//	       | { accountObjectPrivileges  | ALL [ PRIVILEGES ] } ON { USER | RESOURCE MONITOR | WAREHOUSE | COMPUTE POOL | DATABASE | INTEGRATION | CONNECTION | FAILOVER GROUP | REPLICATION GROUP | EXTERNAL VOLUME } <object_name>
//	       | { schemaPrivileges         | ALL [ PRIVILEGES ] } ON { SCHEMA <schema_name> | ALL SCHEMAS IN DATABASE <db_name> }
//	       | { schemaObjectPrivileges   | ALL [ PRIVILEGES ] } ON { <object_type> <object_name> | ALL <object_type_plural> IN { DATABASE <db_name> | SCHEMA <schema_name> } }
//	      }
//	  TO APPLICATION <app_name>
func (v *Validator) ParseGrantPrivsToApplication() bool {
	sec := securableOptions{
		allowAccount:       true,
		allowAccountObjs:   true,
		allowSchema:        true,
		allowSchemaObjs:    true,
		allowAll:           true,
		allowAllInDatabase: true,
		boundary:           "TO",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.parsePrivilegeList(true) },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(sec) },
		func() bool { return v.MatchWord("TO") },
		func() bool { return v.MatchWord("APPLICATION") },
		func() bool { return v.parseIdentKindExcluding(KindApplication, 1, "ROLE") },
		func() bool {
			return v.Optional(func() bool { return v.phrase("WITH", "GRANT", "OPTION") })
		},
	)
}

// ParseGrantPrivsToApplicationRole validates the Snowflake `GRANT <privileges> TO APPLICATION ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-privilege-application-role
//
// Syntax:
//
//	GRANT {
//	        { schemaPrivileges         | ALL [ PRIVILEGES ] } ON SCHEMA <schema_name>
//	        | { schemaObjectPrivileges | ALL [ PRIVILEGES ] } ON { <object_type> <object_name> | ALL <object_type_plural> IN { DATABASE <db_name> | SCHEMA <schema_name> } }
//	        | { schemaObjectPrivileges | ALL [ PRIVILEGES ] } ON FUTURE <object_type_plural> IN SCHEMA <schema_name>
//	      }
//	  TO APPLICATION ROLE <name> [ WITH GRANT OPTION ]
func (v *Validator) ParseGrantPrivsToApplicationRole() bool {
	sec := securableOptions{
		allowAccountObjs:      true,
		allowSchema:           true,
		allowSchemaObjs:       true,
		allowAll:              true,
		allowFuture:           true,
		allowAllInDatabase:    true,
		allowFutureInDatabase: true,
		boundary:              "TO",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.parsePrivilegeList(true) },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(sec) },
		func() bool { return v.MatchWord("TO") },
		func() bool { return v.phrase("APPLICATION", "ROLE") },
		func() bool { return v.parseIdentKindN(KindApplicationRole, 2) },
		func() bool {
			return v.Optional(func() bool { return v.phrase("WITH", "GRANT", "OPTION") })
		},
	)
}

// ParseGrantPrivToShare validates the Snowflake `GRANT <privilege> TO SHARE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-privilege-share
//
// Syntax:
//
//	GRANT <objectPrivilege> ON
//	     {  DATABASE <name>
//	      | SCHEMA <name>
//	      | FUNCTION <name>
//	      | MODEL <name>
//	      | SEMANTIC VIEW <name>
//	      | { TABLE <name> | ALL TABLES IN SCHEMA <schema_name> }
//	      | { EXTERNAL TABLE <name> | ALL EXTERNAL TABLES IN SCHEMA <schema_name> }
//	      | { ICEBERG TABLE <name> | ALL ICEBERG TABLES IN SCHEMA <schema_name> }
//	      | { DYNAMIC TABLE <name> | ALL DYNAMIC TABLES IN SCHEMA <schema_name> }
//	      | TAG <name>
//	      | VIEW <name> }
//	  TO SHARE <share_name>
func (v *Validator) ParseGrantPrivToShare() bool {
	sec := securableOptions{
		shareOnly: true,
		allowAll:  true,
		boundary:  "TO",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.parsePrivilegeList(false) },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(sec) },
		func() bool { return v.MatchWord("TO") },
		func() bool { return v.MatchWord("SHARE") },
		func() bool { return v.parseIdentKindN(KindShare, 1) },
	)
}

// ParseGrantPrivsToUser validates the Snowflake `GRANT <privileges> TO USER` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-privilege-user
//
// Syntax:
//
//	GRANT {  { globalPrivileges         | ALL [ PRIVILEGES ] } ON ACCOUNT
//	       | { accountObjectPrivileges  | ALL [ PRIVILEGES ] } ON { USER | RESOURCE MONITOR | WAREHOUSE | COMPUTE POOL | DATABASE | INTEGRATION | CONNECTION | FAILOVER GROUP | REPLICATION GROUP | EXTERNAL VOLUME } <object_name>
//	       | { schemaPrivileges         | ALL [ PRIVILEGES ] } ON { SCHEMA <schema_name> | ALL SCHEMAS IN DATABASE <db_name> }
//	       | { schemaObjectPrivileges   | ALL [ PRIVILEGES ] } ON { <object_type> <object_name> | ALL <object_type_plural> IN { DATABASE <db_name> | SCHEMA <schema_name> } }
//	      }
//	  TO [ USER ] <user_name> [ WITH GRANT OPTION ]
func (v *Validator) ParseGrantPrivsToUser() bool {
	sec := securableOptions{
		allowAccount:       true,
		allowAccountObjs:   true,
		allowSchema:        true,
		allowSchemaObjs:    true,
		allowAll:           true,
		allowAllInDatabase: true,
		boundary:           "TO",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.parsePrivilegeList(true) },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(sec) },
		func() bool { return v.MatchWord("TO") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("USER") },
						func() bool { return v.parseIdentKindN(KindUser, 1) },
					)
				},
				func() bool {
					return v.parseIdentKindExcluding(KindUser, 1, granteeKindKeywords...)
				},
			)
		},
		func() bool {
			return v.Optional(func() bool { return v.phrase("WITH", "GRANT", "OPTION") })
		},
	)
}

// ParseGrantRole validates the Snowflake `GRANT ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-role
//
// Syntax:
//
//	GRANT ROLE <name> TO { ROLE <parent_role_name> | USER <user_name> }
func (v *Validator) ParseGrantRole() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.MatchWord("ROLE") },
		func() bool { return v.parseIdentKindN(KindRole, 1) },
		func() bool { return v.MatchWord("TO") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("USER") },
						func() bool { return v.parseIdentKindN(KindUser, 1) },
					)
				},
			)
		},
	)
}

// ParseGrantServiceRole validates the Snowflake `GRANT SERVICE ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/grant-service-role
//
// Syntax:
//
//	GRANT SERVICE ROLE <service_name>!<service_role_name>
//	  TO { ROLE <role_name>
//	     | APPLICATION ROLE <application_role_name>
//	     | DATABASE ROLE <database_role_name> }
func (v *Validator) ParseGrantServiceRole() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("GRANT") },
		func() bool { return v.phrase("SERVICE", "ROLE") },
		v.parseServiceRoleName,
		func() bool { return v.MatchWord("TO") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("APPLICATION", "ROLE") },
						func() bool { return v.parseIdentKindN(KindApplicationRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("DATABASE", "ROLE") },
						func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
			)
		},
	)
}

// ParseRevokeApplicationRole validates the Snowflake `REVOKE APPLICATION ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-application-role
//
// Syntax:
//
//	REVOKE APPLICATION ROLE <name>
//	  FROM { ROLE <parent_role_name>
//	       | APPLICATION ROLE <application_role_name>
//	       | APPLICATION <application_name>
//	       | USER <user_name> }
func (v *Validator) ParseRevokeApplicationRole() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool { return v.phrase("APPLICATION", "ROLE") },
		func() bool { return v.parseIdentKindN(KindApplicationRole, 2) },
		func() bool { return v.MatchWord("FROM") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("APPLICATION", "ROLE") },
						func() bool { return v.parseIdentKindN(KindApplicationRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("APPLICATION") },
						func() bool { return v.parseIdentKindExcluding(KindApplication, 1, "ROLE") },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("USER") },
						func() bool { return v.parseIdentKindN(KindUser, 1) },
					)
				},
			)
		},
	)
}

// ParseRevokeCaller validates the Snowflake `REVOKE CALLER` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-caller
//
// Syntax:
//
//	REVOKE CALLER <object_privilege> [ , <object_privilege> ... ]
//	  ON <object_type> <object_name>
//	  FROM { ROLE <role_name> | DATABASE ROLE <db_role_name> | APPLICATION <app_name> }
//
//	REVOKE ALL CALLER PRIVILEGES
//	  ON <object_type> <object_name>
//	  FROM { ROLE <role_name> | DATABASE ROLE <db_role_name> | APPLICATION <app_name> }
//
//	REVOKE INHERITED CALLER <object_privilege> [ , <object_privilege> ... ]
//	  ON ALL <object_type_plural>
//	  IN { ACCOUNT | DATABASE <db_name> | SCHEMA <schema_name> | APPLICATION <app_name> | APPLICATION PACKAGE <app_pkg_name> }
//	  FROM { ROLE <role_name> | DATABASE ROLE <db_role_name> | APPLICATION <app_name> }
//
//	REVOKE ALL INHERITED CALLER PRIVILEGES
//	  ON ALL <object_type_plural>
//	  IN { ACCOUNT | DATABASE <db_name> | SCHEMA <schema_name> | APPLICATION <app_name> | APPLICATION PACKAGE <app_pkg_name> }
//	  FROM { ROLE <role_name> | DATABASE ROLE <db_role_name> | APPLICATION <app_name> }
func (v *Validator) ParseRevokeCaller() bool {
	callerGrantee := func() bool {
		return v.Choice(
			func() bool {
				return v.Sequence(
					func() bool { return v.phrase("DATABASE", "ROLE") },
					func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
				)
			},
			func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("ROLE") },
					func() bool { return v.parseIdentKindN(KindRole, 1) },
				)
			},
			func() bool {
				return v.Sequence(
					func() bool { return v.MatchWord("APPLICATION") },
					func() bool { return v.parseIdentKindN(KindApplication, 1) },
				)
			},
		)
	}
	directSecurable := securableOptions{
		allowAccount:     true,
		allowAccountObjs: true,
		allowSchema:      true,
		allowSchemaObjs:  true,
		boundary:         "FROM",
	}
	inheritedSecurable := securableOptions{
		allowAccountObjs:   true,
		allowSchema:        true,
		allowSchemaObjs:    true,
		allowAll:           true,
		allowAllInAccount:  true,
		allowAllInDatabase: true,
		boundary:           "FROM",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("ALL", "INHERITED", "CALLER", "PRIVILEGES") },
						func() bool { return v.MatchWord("ON") },
						func() bool { return v.parseGrantSecurable(inheritedSecurable) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("ALL", "CALLER", "PRIVILEGES") },
						func() bool { return v.MatchWord("ON") },
						func() bool { return v.parseGrantSecurable(directSecurable) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("INHERITED", "CALLER") },
						func() bool { return v.parsePrivilegeList(false) },
						func() bool { return v.MatchWord("ON") },
						func() bool { return v.parseGrantSecurable(inheritedSecurable) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("CALLER") },
						func() bool { return v.parsePrivilegeList(false) },
						func() bool { return v.MatchWord("ON") },
						func() bool { return v.parseGrantSecurable(directSecurable) },
					)
				},
			)
		},
		func() bool { return v.MatchWord("FROM") },
		callerGrantee,
	)
}

// ParseRevokeDatabaseRole validates the Snowflake `REVOKE DATABASE ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-database-role
//
// Syntax:
//
//	REVOKE DATABASE ROLE <name>
//	  FROM { DATABASE ROLE <parent_role_name>
//	       | ROLE <parent_role_name>
//	       | USER <user_name>
//	       | APPLICATION <app_name> }
func (v *Validator) ParseRevokeDatabaseRole() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool { return v.phrase("DATABASE", "ROLE") },
		func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
		func() bool { return v.MatchWord("FROM") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("DATABASE", "ROLE") },
						func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("USER") },
						func() bool { return v.parseIdentKindN(KindUser, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("APPLICATION") },
						func() bool { return v.parseIdentKindN(KindApplication, 1) },
					)
				},
			)
		},
	)
}

// ParseRevokeDatabaseRoleFromShare validates the Snowflake `REVOKE DATABASE ROLE FROM SHARE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-database-role-share
//
// Syntax:
//
//	REVOKE DATABASE ROLE <name>
//	  FROM SHARE <share_name>
func (v *Validator) ParseRevokeDatabaseRoleFromShare() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool { return v.phrase("DATABASE", "ROLE") },
		func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
		func() bool { return v.MatchWord("FROM") },
		func() bool { return v.MatchWord("SHARE") },
		func() bool { return v.parseIdentKindN(KindShare, 1) },
	)
}

// ParseRevokePrivsFromRole validates the Snowflake `REVOKE <privileges> FROM ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-privilege
//
// Syntax:
//
//	REVOKE [ GRANT OPTION FOR ]
//	    {
//	       { globalPrivileges         | ALL [ PRIVILEGES ] } ON ACCOUNT
//	     | { accountObjectPrivileges  | ALL [ PRIVILEGES ] } ON { USER | RESOURCE MONITOR | WAREHOUSE | COMPUTE POOL | DATABASE | DATA EXCHANGE LISTING | INTEGRATION | CONNECTION | FAILOVER GROUP | REPLICATION GROUP | EXTERNAL VOLUME } <object_name>
//	     | { schemaPrivileges         | ALL [ PRIVILEGES ] } ON { SCHEMA <schema_name> | ALL SCHEMAS IN DATABASE <db_name> | FUTURE SCHEMAS IN DATABASE <db_name> }
//	     | { schemaObjectPrivileges   | ALL [ PRIVILEGES ] } ON { <object_type> <object_name> | ALL <object_type_plural> IN { DATABASE <db_name> | SCHEMA <schema_name> } | FUTURE <object_type_plural> IN { DATABASE <db_name> | SCHEMA <schema_name> } }
//	    }
//	  FROM { [ ROLE ] <role_name> | DATABASE ROLE <database_role_name> }
//	  [ RESTRICT | CASCADE ]
func (v *Validator) ParseRevokePrivsFromRole() bool {
	sec := securableOptions{
		allowAccount:          true,
		allowAccountObjs:      true,
		allowSchema:           true,
		allowSchemaObjs:       true,
		allowAll:              true,
		allowFuture:           true,
		allowAllInDatabase:    true,
		allowFutureInDatabase: true,
		boundary:              "FROM",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool {
			return v.Optional(func() bool { return v.phrase("GRANT", "OPTION", "FOR") })
		},
		func() bool { return v.parsePrivilegeList(true) },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(sec) },
		func() bool { return v.MatchWord("FROM") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("DATABASE", "ROLE") },
						func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
				func() bool {
					return v.parseIdentKindExcluding(KindRole, 1, granteeKindKeywords...)
				},
			)
		},
		func() bool {
			return v.Optional(v.wordsValue("RESTRICT", "CASCADE"))
		},
	)
}

// ParseRevokePrivsFromApplication validates the Snowflake `REVOKE <privileges> FROM APPLICATION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-privilege-application
//
// Syntax:
//
//	REVOKE [ GRANT OPTION FOR ]
//	    {  { globalPrivileges } ON ACCOUNT
//	     | { accountObjectPrivileges  | ALL [ PRIVILEGES ] } ON { USER | RESOURCE MONITOR | WAREHOUSE | COMPUTE POOL | DATABASE | INTEGRATION | CONNECTION | FAILOVER GROUP | REPLICATION GROUP | EXTERNAL VOLUME } <object_name>
//	     | { schemaPrivileges         | ALL [ PRIVILEGES ] } ON { SCHEMA <schema_name> | ALL SCHEMAS IN DATABASE <db_name> }
//	     | { schemaObjectPrivileges   | ALL [ PRIVILEGES ] } ON { <object_type> <object_name> | ALL <object_type_plural> IN { DATABASE <db_name> | SCHEMA <schema_name> } }
//	    }
//	  FROM APPLICATION <app_name> [ RESTRICT | CASCADE ]
func (v *Validator) ParseRevokePrivsFromApplication() bool {
	sec := securableOptions{
		allowAccount:       true,
		allowAccountObjs:   true,
		allowSchema:        true,
		allowSchemaObjs:    true,
		allowAll:           true,
		allowAllInDatabase: true,
		boundary:           "FROM",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool {
			return v.Optional(func() bool { return v.phrase("GRANT", "OPTION", "FOR") })
		},
		func() bool { return v.parsePrivilegeList(true) },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(sec) },
		func() bool { return v.MatchWord("FROM") },
		func() bool { return v.MatchWord("APPLICATION") },
		func() bool { return v.parseIdentKindExcluding(KindApplication, 1, "ROLE") },
		func() bool {
			return v.Optional(v.wordsValue("RESTRICT", "CASCADE"))
		},
	)
}

// ParseRevokePrivsFromApplicationRole validates the Snowflake `REVOKE <privileges> FROM APPLICATION ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-privilege-application-role
//
// Syntax:
//
//	REVOKE [ GRANT OPTION FOR ]
//	    {  { schemaPrivileges         | ALL [ PRIVILEGES ] } ON { SCHEMA <schema_name> | ALL SCHEMAS IN DATABASE <db_name> | FUTURE SCHEMAS IN DATABASE <db_name> }
//	     | { schemaObjectPrivileges   | ALL [ PRIVILEGES ] } ON { <object_type> <object_name> | ALL <object_type_plural> IN { DATABASE <db_name> | SCHEMA <schema_name> } | FUTURE <object_type_plural> IN { DATABASE <db_name> | SCHEMA <schema_name> } }
//	    }
//	  FROM APPLICATION ROLE <name> [ RESTRICT | CASCADE ]
func (v *Validator) ParseRevokePrivsFromApplicationRole() bool {
	sec := securableOptions{
		allowAccountObjs:      true,
		allowSchema:           true,
		allowSchemaObjs:       true,
		allowAll:              true,
		allowFuture:           true,
		allowAllInDatabase:    true,
		allowFutureInDatabase: true,
		boundary:              "FROM",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool {
			return v.Optional(func() bool { return v.phrase("GRANT", "OPTION", "FOR") })
		},
		func() bool { return v.parsePrivilegeList(true) },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(sec) },
		func() bool { return v.MatchWord("FROM") },
		func() bool { return v.phrase("APPLICATION", "ROLE") },
		func() bool { return v.parseIdentKindN(KindApplicationRole, 2) },
		func() bool {
			return v.Optional(v.wordsValue("RESTRICT", "CASCADE"))
		},
	)
}

// ParseRevokePrivFromShare validates the Snowflake `REVOKE <privilege> FROM SHARE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-privilege-share
//
// Syntax:
//
//	REVOKE <objectPrivilege> ON
//	     {  DATABASE <name>
//	      | SCHEMA <name>
//	      | FUNCTION <name>
//	      | MODEL <name>
//	      | SEMANTIC VIEW <name>
//	      | { TABLE <name> | ALL TABLES IN SCHEMA <schema_name> }
//	      | { EXTERNAL TABLE <name> | ALL EXTERNAL TABLES IN SCHEMA <schema_name> }
//	      | { ICEBERG TABLE <name> | ALL ICEBERG TABLES IN SCHEMA <schema_name> }
//	      | { DYNAMIC TABLE <name> | ALL DYNAMIC TABLES IN SCHEMA <schema_name> }
//	      | TAG <name>
//	      | { VIEW <name> | ALL VIEWS IN SCHEMA <schema_name> } }
//	  FROM SHARE <share_name>
func (v *Validator) ParseRevokePrivFromShare() bool {
	sec := securableOptions{
		shareOnly: true,
		allowAll:  true,
		boundary:  "FROM",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool { return v.parsePrivilegeList(false) },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(sec) },
		func() bool { return v.MatchWord("FROM") },
		func() bool { return v.MatchWord("SHARE") },
		func() bool { return v.parseIdentKindN(KindShare, 1) },
	)
}

// ParseRevokePrivsFromUser validates the Snowflake `REVOKE <privileges> FROM USER` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-privilege-user
//
// Syntax:
//
//	REVOKE [ GRANT OPTION FOR ]
//	    {
//	       { globalPrivileges         | ALL [ PRIVILEGES ] } ON ACCOUNT
//	     | { accountObjectPrivileges  | ALL [ PRIVILEGES ] } ON { USER | RESOURCE MONITOR | WAREHOUSE | COMPUTE POOL | DATABASE | INTEGRATION | CONNECTION | FAILOVER GROUP | REPLICATION GROUP | EXTERNAL VOLUME } <object_name>
//	     | { schemaPrivileges         | ALL [ PRIVILEGES ] } ON { SCHEMA <schema_name> | ALL SCHEMAS IN DATABASE <db_name> }
//	     | { schemaObjectPrivileges   | ALL [ PRIVILEGES ] } ON { <object_type> <object_name> | ALL <object_type_plural> IN SCHEMA <schema_name> }
//	    }
//	  FROM [ USER ] <user_name> [ RESTRICT | CASCADE ]
func (v *Validator) ParseRevokePrivsFromUser() bool {
	sec := securableOptions{
		allowAccount:       true,
		allowAccountObjs:   true,
		allowSchema:        true,
		allowSchemaObjs:    true,
		allowAll:           true,
		allowAllInDatabase: true,
		boundary:           "FROM",
	}
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool {
			return v.Optional(func() bool { return v.phrase("GRANT", "OPTION", "FOR") })
		},
		func() bool { return v.parsePrivilegeList(true) },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseGrantSecurable(sec) },
		func() bool { return v.MatchWord("FROM") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("USER") },
						func() bool { return v.parseIdentKindN(KindUser, 1) },
					)
				},
				func() bool {
					return v.parseIdentKindExcluding(KindUser, 1, granteeKindKeywords...)
				},
			)
		},
		func() bool {
			return v.Optional(v.wordsValue("RESTRICT", "CASCADE"))
		},
	)
}

// ParseRevokeRole validates the Snowflake `REVOKE ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-role
//
// Syntax:
//
//	REVOKE ROLE <name> FROM { ROLE <parent_role_name> | USER <user_name> }
func (v *Validator) ParseRevokeRole() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool { return v.MatchWord("ROLE") },
		func() bool { return v.parseIdentKindN(KindRole, 1) },
		func() bool { return v.MatchWord("FROM") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("USER") },
						func() bool { return v.parseIdentKindN(KindUser, 1) },
					)
				},
			)
		},
	)
}

// ParseRevokeServiceRole validates the Snowflake `REVOKE SERVICE ROLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/revoke-service-role
//
// Syntax:
//
//	REVOKE SERVICE ROLE <service_name>!<service_role_name>
//	  FROM { ROLE <role_name>
//	       | APPLICATION ROLE <application_role_name>
//	       | DATABASE ROLE <database_role_name> }
func (v *Validator) ParseRevokeServiceRole() bool {
	return v.Sequence(
		func() bool { return v.MatchWord("REVOKE") },
		func() bool { return v.phrase("SERVICE", "ROLE") },
		v.parseServiceRoleName,
		func() bool { return v.MatchWord("FROM") },
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("APPLICATION", "ROLE") },
						func() bool { return v.parseIdentKindN(KindApplicationRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("DATABASE", "ROLE") },
						func() bool { return v.parseIdentKindN(KindDatabaseRole, 2) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("ROLE") },
						func() bool { return v.parseIdentKindN(KindRole, 1) },
					)
				},
			)
		},
	)
}

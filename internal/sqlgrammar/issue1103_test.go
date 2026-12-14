package sqlgrammar

import (
	"slices"
	"strings"
	"testing"
)

// TestIssue1103_AccessManagementCompletions verifies ExpectedAt keywords and
// kind-aware name slots at every cursor position across all Snowflake
// access-management commands (issue #1103).
func TestIssue1103_AccessManagementCompletions(t *testing.T) {
	tests := []struct {
		name    string
		sql     string // contains `|` marking the cursor position (or end of string if omitted)
		want    []string
		notWant []string
	}{
		// ── Issue #1103 motivating example: GRANT ROLE SYSADMIN TO USER video_user ──
		{
			name:    "GRANT ROLE | offers roles only",
			sql:     "GRANT ROLE |",
			want:    []string{KindRole},
			notWant: []string{"TO", "USER", "WITH", "identifier"},
		},
		{
			name:    "GRANT ROLE SYSADMIN | offers TO",
			sql:     "GRANT ROLE SYSADMIN |",
			want:    []string{"TO"},
			notWant: []string{"ROLE", "USER", "WITH", "FROM"},
		},
		{
			name:    "GRANT ROLE SYSADMIN TO | offers ROLE and USER only",
			sql:     "GRANT ROLE SYSADMIN TO |",
			want:    []string{"ROLE", "USER"},
			notWant: []string{"DATABASE", "APPLICATION", "SHARE", "WITH", "identifier"},
		},
		{
			name:    "GRANT ROLE SYSADMIN TO USER | offers users only",
			sql:     "GRANT ROLE SYSADMIN TO USER |",
			want:    []string{KindUser},
			notWant: []string{"WITH", "ROLE", "identifier"},
		},
		{
			name:    "GRANT ROLE SYSADMIN TO ROLE | offers roles only",
			sql:     "GRANT ROLE SYSADMIN TO ROLE |",
			want:    []string{KindRole},
			notWant: []string{"WITH", "USER", "identifier"},
		},

		// ── REVOKE ROLE ──
		{
			name:    "REVOKE ROLE | offers roles",
			sql:     "REVOKE ROLE |",
			want:    []string{KindRole},
			notWant: []string{"FROM", "USER", "identifier"},
		},
		{
			name:    "REVOKE ROLE SYSADMIN | offers FROM",
			sql:     "REVOKE ROLE SYSADMIN |",
			want:    []string{"FROM"},
			notWant: []string{"TO", "ROLE", "USER"},
		},
		{
			name:    "REVOKE ROLE SYSADMIN FROM | offers ROLE and USER",
			sql:     "REVOKE ROLE SYSADMIN FROM |",
			want:    []string{"ROLE", "USER"},
			notWant: []string{"DATABASE", "APPLICATION", "SHARE", "CASCADE", "RESTRICT"},
		},
		{
			name:    "REVOKE ROLE SYSADMIN FROM USER | offers users",
			sql:     "REVOKE ROLE SYSADMIN FROM USER |",
			want:    []string{KindUser},
			notWant: []string{"CASCADE", "RESTRICT", "ROLE", "identifier"},
		},
		{
			name:    "REVOKE ROLE SYSADMIN FROM ROLE | offers roles",
			sql:     "REVOKE ROLE SYSADMIN FROM ROLE |",
			want:    []string{KindRole},
			notWant: []string{"CASCADE", "RESTRICT", "USER", "identifier"},
		},

		// ── GRANT / REVOKE DATABASE ROLE (+ TO/FROM SHARE) ──
		{
			name:    "GRANT DATABASE | offers ROLE",
			sql:     "GRANT DATABASE |",
			want:    []string{"ROLE"},
			notWant: []string{"ON", "TO"},
		},
		{
			name:    "GRANT DATABASE ROLE | offers database roles",
			sql:     "GRANT DATABASE ROLE |",
			want:    []string{KindDatabaseRole},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT DATABASE ROLE db.dr | offers TO",
			sql:     "GRANT DATABASE ROLE db.dr |",
			want:    []string{"TO"},
			notWant: []string{"FROM", "ROLE"},
		},
		{
			name:    "GRANT DATABASE ROLE db.dr TO | offers grantee kinds",
			sql:     "GRANT DATABASE ROLE db.dr TO |",
			want:    []string{"DATABASE", "ROLE", "USER", "APPLICATION", "SHARE"},
			notWant: []string{"WITH", "identifier"},
		},
		{
			name:    "GRANT DATABASE ROLE db.dr TO DATABASE ROLE | offers database roles",
			sql:     "GRANT DATABASE ROLE db.dr TO DATABASE ROLE |",
			want:    []string{KindDatabaseRole},
			notWant: []string{"WITH", "identifier"},
		},
		{
			name:    "GRANT DATABASE ROLE db.dr TO SHARE | offers shares",
			sql:     "GRANT DATABASE ROLE db.dr TO SHARE |",
			want:    []string{KindShare},
			notWant: []string{"WITH", "identifier"},
		},
		{
			name:    "GRANT DATABASE ROLE db.dr TO USER | offers users",
			sql:     "GRANT DATABASE ROLE db.dr TO USER |",
			want:    []string{KindUser},
			notWant: []string{"WITH", "identifier"},
		},
		{
			name:    "REVOKE DATABASE ROLE | offers database roles",
			sql:     "REVOKE DATABASE ROLE |",
			want:    []string{KindDatabaseRole},
			notWant: []string{"FROM", "identifier"},
		},
		{
			name:    "REVOKE DATABASE ROLE db.dr FROM | offers grantee kinds",
			sql:     "REVOKE DATABASE ROLE db.dr FROM |",
			want:    []string{"DATABASE", "ROLE", "USER", "APPLICATION", "SHARE"},
			notWant: []string{"CASCADE", "RESTRICT", "identifier"},
		},
		{
			name:    "REVOKE DATABASE ROLE db.dr FROM SHARE | offers shares",
			sql:     "REVOKE DATABASE ROLE db.dr FROM SHARE |",
			want:    []string{KindShare},
			notWant: []string{"CASCADE", "identifier"},
		},

		// ── GRANT / REVOKE APPLICATION ROLE ──
		{
			name:    "GRANT APPLICATION ROLE | offers application roles",
			sql:     "GRANT APPLICATION ROLE |",
			want:    []string{KindApplicationRole},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT APPLICATION ROLE app.ar TO | offers ROLE, APPLICATION, USER",
			sql:     "GRANT APPLICATION ROLE app.ar TO |",
			want:    []string{"ROLE", "APPLICATION", "USER"},
			notWant: []string{"SHARE", "DATABASE", "WITH"},
		},
		{
			name:    "GRANT APPLICATION ROLE app.ar TO APPLICATION | offers ROLE and application",
			sql:     "GRANT APPLICATION ROLE app.ar TO APPLICATION |",
			want:    []string{"ROLE", KindApplication},
			notWant: []string{"WITH"},
		},
		{
			name:    "GRANT APPLICATION ROLE app.ar TO APPLICATION ROLE | offers application role",
			sql:     "GRANT APPLICATION ROLE app.ar TO APPLICATION ROLE |",
			want:    []string{KindApplicationRole},
			notWant: []string{"WITH", KindApplication},
		},
		{
			name:    "REVOKE APPLICATION ROLE app.ar FROM | offers ROLE, APPLICATION, USER",
			sql:     "REVOKE APPLICATION ROLE app.ar FROM |",
			want:    []string{"ROLE", "APPLICATION", "USER"},
			notWant: []string{"SHARE", "DATABASE", "CASCADE"},
		},
		{
			name:    "REVOKE APPLICATION ROLE app.ar FROM USER | offers users",
			sql:     "REVOKE APPLICATION ROLE app.ar FROM USER |",
			want:    []string{KindUser},
			notWant: []string{"CASCADE", "identifier"},
		},

		// ── GRANT / REVOKE SERVICE ROLE ──
		{
			name:    "GRANT SERVICE ROLE | offers service roles",
			sql:     "GRANT SERVICE ROLE |",
			want:    []string{KindServiceRole},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT SERVICE ROLE svc!sr TO | offers ROLE, DATABASE, APPLICATION",
			sql:     "GRANT SERVICE ROLE svc!sr TO |",
			want:    []string{"ROLE", "DATABASE", "APPLICATION"},
			notWant: []string{"USER", "SHARE", "WITH"},
		},
		{
			name:    "REVOKE SERVICE ROLE svc!sr FROM | offers ROLE, DATABASE, APPLICATION",
			sql:     "REVOKE SERVICE ROLE svc!sr FROM |",
			want:    []string{"ROLE", "DATABASE", "APPLICATION"},
			notWant: []string{"USER", "SHARE", "CASCADE"},
		},

		// ── GRANT OWNERSHIP ──
		{
			name:    "GRANT OWNERSHIP | offers ON",
			sql:     "GRANT OWNERSHIP |",
			want:    []string{"ON"},
			notWant: []string{"TO", "ROLE"},
		},
		{
			name:    "GRANT OWNERSHIP ON | offers ALL, FUTURE, object types",
			sql:     "GRANT OWNERSHIP ON |",
			want:    []string{"ALL", "FUTURE", "TABLE", "VIEW", "SCHEMA", "DATABASE", "WAREHOUSE"},
			notWant: []string{"ACCOUNT", "TO"},
		},
		{
			name:    "GRANT OWNERSHIP ON TABLE | offers tables",
			sql:     "GRANT OWNERSHIP ON TABLE |",
			want:    []string{KindTable},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT OWNERSHIP ON ALL | offers plural object types",
			sql:     "GRANT OWNERSHIP ON ALL |",
			want:    []string{"TABLES", "VIEWS", "SCHEMAS", "STAGES"},
			notWant: []string{"TABLE", "TO"},
		},
		{
			name:    "GRANT OWNERSHIP ON ALL TABLES IN | offers DATABASE and SCHEMA",
			sql:     "GRANT OWNERSHIP ON ALL TABLES IN |",
			want:    []string{"DATABASE", "SCHEMA"},
			notWant: []string{"ACCOUNT", "TO"},
		},
		{
			name:    "GRANT OWNERSHIP ON ALL TABLES IN SCHEMA | offers schemas",
			sql:     "GRANT OWNERSHIP ON ALL TABLES IN SCHEMA |",
			want:    []string{KindSchema},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT OWNERSHIP ON FUTURE TABLES IN DATABASE | offers databases",
			sql:     "GRANT OWNERSHIP ON FUTURE TABLES IN DATABASE |",
			want:    []string{KindDatabase},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT OWNERSHIP ON TABLE t TO | offers ROLE and DATABASE",
			sql:     "GRANT OWNERSHIP ON TABLE t TO |",
			want:    []string{"ROLE", "DATABASE"},
			notWant: []string{"USER", "SHARE", "APPLICATION"},
		},
		{
			name:    "GRANT OWNERSHIP ON TABLE t TO ROLE r | offers COPY and REVOKE",
			sql:     "GRANT OWNERSHIP ON TABLE t TO ROLE r |",
			want:    []string{"COPY", "REVOKE"},
			notWant: []string{"WITH", "CASCADE"},
		},
		{
			name:    "GRANT OWNERSHIP ON TABLE t TO ROLE r COPY | offers CURRENT",
			sql:     "GRANT OWNERSHIP ON TABLE t TO ROLE r COPY |",
			want:    []string{"CURRENT"},
		},
		{
			name:    "GRANT OWNERSHIP ON TABLE t TO ROLE r COPY CURRENT | offers GRANTS",
			sql:     "GRANT OWNERSHIP ON TABLE t TO ROLE r COPY CURRENT |",
			want:    []string{"GRANTS"},
		},

		// ── GRANT / REVOKE CALLER ──
		{
			name:    "GRANT CALLER | offers privileges",
			sql:     "GRANT CALLER |",
			want:    []string{"SELECT", "USAGE", "MODIFY"},
			notWant: []string{"ALL", "ON"},
		},
		{
			name:    "GRANT CALLER SELECT ON TABLE | offers tables",
			sql:     "GRANT CALLER SELECT ON TABLE |",
			want:    []string{KindTable},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT CALLER SELECT ON TABLE t TO | offers ROLE, DATABASE, APPLICATION",
			sql:     "GRANT CALLER SELECT ON TABLE t TO |",
			want:    []string{"ROLE", "DATABASE", "APPLICATION"},
			notWant: []string{"USER", "SHARE"},
		},
		{
			name:    "GRANT INHERITED CALLER SELECT ON ALL TABLES IN | offers ACCOUNT, DATABASE, SCHEMA, APPLICATION",
			sql:     "GRANT INHERITED CALLER SELECT ON ALL TABLES IN |",
			want:    []string{"ACCOUNT", "DATABASE", "SCHEMA", "APPLICATION"},
		},
		{
			name:    "REVOKE CALLER SELECT ON TABLE t FROM | offers ROLE, DATABASE, APPLICATION",
			sql:     "REVOKE CALLER SELECT ON TABLE t FROM |",
			want:    []string{"ROLE", "DATABASE", "APPLICATION"},
			notWant: []string{"USER", "SHARE"},
		},

		// ── GRANT / REVOKE <privileges> ON <securable> TO / FROM <grantee> ──
		{
			name:    "GRANT | offers role/ownership/caller and privilege keywords",
			sql:     "GRANT |",
			want:    []string{"ROLE", "DATABASE", "APPLICATION", "SERVICE", "OWNERSHIP", "CALLER", "INHERITED", "ALL", "SELECT", "USAGE", "CREATE"},
			notWant: []string{"TO", "ON", "identifier"},
		},
		{
			name:    "GRANT SELECT | offers comma and ON",
			sql:     "GRANT SELECT |",
			want:    []string{"ON"},
			notWant: []string{"TO", "ROLE"},
		},
		{
			name:    "GRANT SELECT ON | offers ACCOUNT, ALL, FUTURE, object types",
			sql:     "GRANT SELECT ON |",
			want:    []string{"ACCOUNT", "ALL", "FUTURE", "TABLE", "VIEW", "WAREHOUSE", "DATABASE", "SCHEMA", "STAGE"},
			notWant: []string{"TO"},
		},
		{
			name:    "GRANT USAGE ON WAREHOUSE | offers warehouses",
			sql:     "GRANT USAGE ON WAREHOUSE |",
			want:    []string{KindWarehouse},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT USAGE ON DATABASE | offers databases (not ROLE)",
			sql:     "GRANT USAGE ON DATABASE |",
			want:    []string{KindDatabase},
			notWant: []string{"ROLE", "TO", "identifier"},
		},
		{
			name:    "GRANT USAGE ON SCHEMA | offers schemas",
			sql:     "GRANT USAGE ON SCHEMA |",
			want:    []string{KindSchema},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT READ ON STAGE | offers stages",
			sql:     "GRANT READ ON STAGE |",
			want:    []string{KindStage},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT USAGE ON COMPUTE POOL | offers compute pools",
			sql:     "GRANT USAGE ON COMPUTE POOL |",
			want:    []string{KindComputePool},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT APPLY ON MASKING POLICY | offers masking policies",
			sql:     "GRANT APPLY ON MASKING POLICY |",
			want:    []string{KindMaskingPolicy},
			notWant: []string{"TO", "identifier"},
		},
		{
			name:    "GRANT SELECT ON TABLE t TO | offers all grantee kinds",
			sql:     "GRANT SELECT ON TABLE t TO |",
			want:    []string{"ROLE", "DATABASE", "USER", "APPLICATION", "SHARE", KindRole, KindUser},
			notWant: []string{"WITH"},
		},
		{
			name:    "GRANT SELECT ON TABLE t TO ROLE | offers roles without WITH",
			sql:     "GRANT SELECT ON TABLE t TO ROLE |",
			want:    []string{KindRole},
			notWant: []string{"WITH", KindUser, "identifier"},
		},
		{
			name:    "GRANT SELECT ON TABLE t TO USER | offers users without WITH",
			sql:     "GRANT SELECT ON TABLE t TO USER |",
			want:    []string{KindUser},
			notWant: []string{"WITH", KindRole, "identifier"},
		},
		{
			name:    "GRANT SELECT ON TABLE t TO SHARE | offers shares without WITH",
			sql:     "GRANT SELECT ON TABLE t TO SHARE |",
			want:    []string{KindShare},
			notWant: []string{"WITH", "identifier"},
		},
		{
			name:    "GRANT SELECT ON TABLE t TO DATABASE ROLE | offers database roles",
			sql:     "GRANT SELECT ON TABLE t TO DATABASE ROLE |",
			want:    []string{KindDatabaseRole},
			notWant: []string{"WITH", "identifier"},
		},
		{
			name:    "GRANT SELECT ON TABLE t TO ROLE r | offers WITH",
			sql:     "GRANT SELECT ON TABLE t TO ROLE r |",
			want:    []string{"WITH"},
			notWant: []string{"CASCADE", "RESTRICT"},
		},
		{
			name:    "GRANT SELECT ON TABLE t TO ROLE r WITH | offers GRANT",
			sql:     "GRANT SELECT ON TABLE t TO ROLE r WITH |",
			want:    []string{"GRANT"},
		},
		{
			name:    "GRANT SELECT ON TABLE t TO ROLE r WITH GRANT | offers OPTION",
			sql:     "GRANT SELECT ON TABLE t TO ROLE r WITH GRANT |",
			want:    []string{"OPTION"},
		},
		{
			name:    "REVOKE | offers GRANT OPTION FOR, role/caller and privileges",
			sql:     "REVOKE |",
			want:    []string{"GRANT", "ROLE", "DATABASE", "APPLICATION", "SERVICE", "CALLER", "ALL", "SELECT", "USAGE"},
			notWant: []string{"FROM", "ON"},
		},
		{
			name:    "REVOKE GRANT | offers OPTION",
			sql:     "REVOKE GRANT |",
			want:    []string{"OPTION"},
		},
		{
			name:    "REVOKE GRANT OPTION | offers FOR",
			sql:     "REVOKE GRANT OPTION |",
			want:    []string{"FOR"},
		},
		{
			name:    "REVOKE GRANT OPTION FOR | offers privileges",
			sql:     "REVOKE GRANT OPTION FOR |",
			want:    []string{"ALL", "SELECT", "USAGE"},
			notWant: []string{"ROLE", "FROM"},
		},
		{
			name:    "REVOKE SELECT ON TABLE t FROM ROLE r | offers RESTRICT and CASCADE",
			sql:     "REVOKE SELECT ON TABLE t FROM ROLE r |",
			want:    []string{"RESTRICT", "CASCADE"},
			notWant: []string{"WITH"},
		},

		// ── Object-type-aware privilege narrowing (cursor before ON <object_type>) ──
		{
			name:    "GRANT | ON WAREHOUSE narrows to warehouse privileges",
			sql:     "GRANT | ON WAREHOUSE my_wh TO ROLE r",
			want:    []string{"ALL", "MODIFY", "MONITOR", "OPERATE", "USAGE", "APPLYBUDGET", "OWNERSHIP"},
			notWant: []string{"SELECT", "INSERT", "DELETE", "TRUNCATE", "READ", "WRITE"},
		},
		{
			name:    "GRANT USAGE, | ON WAREHOUSE drops USAGE and OWNERSHIP",
			sql:     "GRANT USAGE, | ON WAREHOUSE my_wh TO ROLE r",
			want:    []string{"MODIFY", "MONITOR", "OPERATE", "APPLYBUDGET"},
			notWant: []string{"USAGE", "ALL", "OWNERSHIP", "SELECT"},
		},
		{
			name:    "GRANT | ON TABLE narrows to table privileges",
			sql:     "GRANT | ON TABLE my_tbl TO ROLE r",
			want:    []string{"ALL", "SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "OWNERSHIP"},
			notWant: []string{"OPERATE", "USAGE", "CREATE", "READ"},
		},
		{
			name:    "GRANT | ON DATABASE ... TO SHARE narrows to share database privileges",
			sql:     "GRANT | ON DATABASE my_db TO SHARE my_sh",
			want:    []string{"USAGE", "REFERENCE_USAGE"},
			notWant: []string{"SELECT", "MODIFY", "ALL", "OWNERSHIP"},
		},
		{
			name:    "GRANT | ON ACCOUNT narrows to global account privileges",
			sql:     "GRANT | ON ACCOUNT TO ROLE r",
			want:    []string{"ALL", "CREATE", "EXECUTE", "MANAGE", "MONITOR", "AUDIT"},
			notWant: []string{"SELECT", "INSERT", "OWNERSHIP"},
		},
		{
			name:    "GRANT CREATE | ON SCHEMA narrows to schema-creatable object types",
			sql:     "GRANT CREATE | ON SCHEMA s TO ROLE r",
			want:    []string{"TABLE", "VIEW", "STAGE", "FUNCTION", "PROCEDURE", "TASK"},
			notWant: []string{"WAREHOUSE", "USER", "ACCOUNT"},
		},
		{
			name:    "GRANT CREATE | ON ACCOUNT narrows to account-creatable object types",
			sql:     "GRANT CREATE | ON ACCOUNT TO ROLE r",
			want:    []string{"DATABASE", "WAREHOUSE", "ROLE", "USER", "INTEGRATION"},
			notWant: []string{"TABLE", "VIEW"},
		},
		{
			name:    "REVOKE | ON TABLE narrows to table privileges + GRANT",
			sql:     "REVOKE | ON TABLE my_tbl FROM ROLE r",
			want:    []string{"ALL", "SELECT", "INSERT", "UPDATE", "DELETE", "GRANT"},
			notWant: []string{"OPERATE", "OWNERSHIP", "USAGE"},
		},

		// ── SHOW GRANTS / SHOW FUTURE GRANTS ──
		{
			name:    "SHOW GRANTS | offers ON, TO, OF, LIMIT",
			sql:     "SHOW GRANTS |",
			want:    []string{"ON", "TO", "OF", "LIMIT"},
		},
		{
			name:    "SHOW GRANTS ON | offers ACCOUNT and object types",
			sql:     "SHOW GRANTS ON |",
			want:    []string{"ACCOUNT", "TABLE", "VIEW", "WAREHOUSE", "DATABASE", "SCHEMA", "ROLE", "USER"},
		},
		{
			name:    "SHOW GRANTS ON TABLE | offers tables",
			sql:     "SHOW GRANTS ON TABLE |",
			want:    []string{KindTable},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW GRANTS ON WAREHOUSE | offers warehouses",
			sql:     "SHOW GRANTS ON WAREHOUSE |",
			want:    []string{KindWarehouse},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW GRANTS ON ROLE | offers roles",
			sql:     "SHOW GRANTS ON ROLE |",
			want:    []string{KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW GRANTS TO | offers grantee kinds",
			sql:     "SHOW GRANTS TO |",
			want:    []string{"ROLE", "DATABASE", "USER", "APPLICATION", "SERVICE", "SHARE"},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW GRANTS TO ROLE | offers roles",
			sql:     "SHOW GRANTS TO ROLE |",
			want:    []string{KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW GRANTS TO USER | offers users",
			sql:     "SHOW GRANTS TO USER |",
			want:    []string{KindUser},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW GRANTS TO DATABASE ROLE | offers database roles",
			sql:     "SHOW GRANTS TO DATABASE ROLE |",
			want:    []string{KindDatabaseRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW GRANTS TO ROLE r | offers INCLUDE and LIMIT",
			sql:     "SHOW GRANTS TO ROLE r |",
			want:    []string{"INCLUDE", "LIMIT"},
		},
		{
			name:    "SHOW GRANTS OF | offers role/share kinds",
			sql:     "SHOW GRANTS OF |",
			want:    []string{"ROLE", "DATABASE", "APPLICATION", "SERVICE", "SHARE"},
			notWant: []string{"USER", "identifier"},
		},
		{
			name:    "SHOW GRANTS OF ROLE | offers roles",
			sql:     "SHOW GRANTS OF ROLE |",
			want:    []string{KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW GRANTS OF DATABASE ROLE | offers database roles",
			sql:     "SHOW GRANTS OF DATABASE ROLE |",
			want:    []string{KindDatabaseRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW GRANTS OF SHARE | offers shares",
			sql:     "SHOW GRANTS OF SHARE |",
			want:    []string{KindShare},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW FUTURE GRANTS | offers IN and TO",
			sql:     "SHOW FUTURE GRANTS |",
			want:    []string{"IN", "TO"},
			notWant: []string{"ON", "OF"},
		},
		{
			name:    "SHOW FUTURE GRANTS IN | offers SCHEMA and DATABASE",
			sql:     "SHOW FUTURE GRANTS IN |",
			want:    []string{"SCHEMA", "DATABASE"},
		},
		{
			name:    "SHOW FUTURE GRANTS IN SCHEMA | offers schemas",
			sql:     "SHOW FUTURE GRANTS IN SCHEMA |",
			want:    []string{KindSchema},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW FUTURE GRANTS IN DATABASE | offers databases",
			sql:     "SHOW FUTURE GRANTS IN DATABASE |",
			want:    []string{KindDatabase},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW FUTURE GRANTS TO | offers ROLE and DATABASE",
			sql:     "SHOW FUTURE GRANTS TO |",
			want:    []string{"ROLE", "DATABASE"},
			notWant: []string{"USER", "SHARE"},
		},
		{
			name:    "SHOW FUTURE GRANTS TO ROLE | offers roles",
			sql:     "SHOW FUTURE GRANTS TO ROLE |",
			want:    []string{KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "SHOW FUTURE GRANTS TO DATABASE ROLE | offers database roles",
			sql:     "SHOW FUTURE GRANTS TO DATABASE ROLE |",
			want:    []string{KindDatabaseRole},
			notWant: []string{"identifier"},
		},

		// ── CREATE / ALTER / DROP / DESCRIBE for USER, ROLE, DATABASE ROLE ──
		{
			name:    "CREATE USER | offers IF and user kind",
			sql:     "CREATE USER |",
			want:    []string{"IF", KindUser},
		},
		{
			name:    "CREATE USER alice | offers user properties",
			sql:     "CREATE USER alice |",
			want:    []string{"DEFAULT_ROLE", "DEFAULT_SECONDARY_ROLES", "DEFAULT_WAREHOUSE", "DEFAULT_NAMESPACE", "LOGIN_NAME", "PASSWORD", "COMMENT", "TAG"},
			notWant: []string{"identifier"},
		},
		{
			name:    "CREATE USER alice DEFAULT_ROLE = | offers roles",
			sql:     "CREATE USER alice DEFAULT_ROLE = |",
			want:    []string{KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "CREATE USER alice DEFAULT_WAREHOUSE = | offers warehouses",
			sql:     "CREATE USER alice DEFAULT_WAREHOUSE = |",
			want:    []string{KindWarehouse},
			notWant: []string{"identifier"},
		},
		{
			name:    "CREATE USER alice DEFAULT_SECONDARY_ROLES = ( | offers ALL and role",
			sql:     "CREATE USER alice DEFAULT_SECONDARY_ROLES = ( |",
			want:    []string{"ALL", KindRole},
		},
		{
			name:    "ALTER USER | offers IF, user kind, and actions",
			sql:     "ALTER USER |",
			want:    []string{"IF", KindUser, "SET", "UNSET", "RENAME", "RESET", "ABORT"},
		},
		{
			name:    "ALTER USER alice | offers action verbs",
			sql:     "ALTER USER alice |",
			want:    []string{"RENAME", "RESET", "ABORT", "SET", "UNSET", "ADD", "REMOVE"},
		},
		{
			name:    "ALTER USER alice SET | offers user properties and policies",
			sql:     "ALTER USER alice SET |",
			want:    []string{"DEFAULT_ROLE", "DEFAULT_SECONDARY_ROLES", "DEFAULT_WAREHOUSE", "AUTHENTICATION", "PASSWORD", "SESSION", "TAG"},
		},
		{
			name:    "ALTER USER alice SET DEFAULT_ROLE = | offers roles",
			sql:     "ALTER USER alice SET DEFAULT_ROLE = |",
			want:    []string{KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "ALTER USER alice SET DEFAULT_WAREHOUSE = | offers warehouses",
			sql:     "ALTER USER alice SET DEFAULT_WAREHOUSE = |",
			want:    []string{KindWarehouse},
			notWant: []string{"identifier"},
		},
		{
			name:    "ALTER USER alice SET AUTHENTICATION POLICY | offers authentication policies",
			sql:     "ALTER USER alice SET AUTHENTICATION POLICY |",
			want:    []string{KindAuthenticationPolicy},
			notWant: []string{"identifier"},
		},
		{
			name:    "ALTER USER alice ADD DELEGATED AUTHORIZATION OF ROLE | offers roles",
			sql:     "ALTER USER alice ADD DELEGATED AUTHORIZATION OF ROLE |",
			want:    []string{KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "ALTER USER alice ADD DELEGATED AUTHORIZATION OF ROLE r TO SECURITY INTEGRATION | offers security integrations",
			sql:     "ALTER USER alice ADD DELEGATED AUTHORIZATION OF ROLE r TO SECURITY INTEGRATION |",
			want:    []string{KindSecurityIntegration},
			notWant: []string{"identifier"},
		},
		{
			name:    "DROP USER | offers IF and user kind",
			sql:     "DROP USER |",
			want:    []string{"IF", KindUser},
			notWant: []string{"identifier"},
		},
		{
			name:    "DESCRIBE USER | offers user kind",
			sql:     "DESCRIBE USER |",
			want:    []string{KindUser},
			notWant: []string{"identifier"},
		},
		{
			name:    "DESC USER | offers user kind",
			sql:     "DESC USER |",
			want:    []string{KindUser},
			notWant: []string{"identifier"},
		},
		{
			name:    "CREATE ROLE | offers IF and role kind",
			sql:     "CREATE ROLE |",
			want:    []string{"IF", KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "ALTER ROLE | offers IF and role kind",
			sql:     "ALTER ROLE |",
			want:    []string{"IF", KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "ALTER ROLE my_role | offers RENAME, SET, UNSET",
			sql:     "ALTER ROLE my_role |",
			want:    []string{"RENAME", "SET", "UNSET"},
		},
		{
			name:    "DROP ROLE | offers IF and role kind",
			sql:     "DROP ROLE |",
			want:    []string{"IF", KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "CREATE DATABASE ROLE | offers IF and database role kind",
			sql:     "CREATE DATABASE ROLE |",
			want:    []string{"IF", KindDatabaseRole},
			notWant: []string{"identifier", "LINKED_CATALOG", "CLONE"},
		},
		{
			name:    "ALTER DATABASE ROLE | offers IF and database role kind",
			sql:     "ALTER DATABASE ROLE |",
			want:    []string{"IF", KindDatabaseRole},
			notWant: []string{"identifier", "RENAME", "SET", "UNSET", "SWAP"},
		},
		{
			name:    "DROP DATABASE ROLE | offers IF and database role kind",
			sql:     "DROP DATABASE ROLE |",
			want:    []string{"IF", KindDatabaseRole},
			notWant: []string{"identifier", "CASCADE", "RESTRICT"},
		},

		// ── USE ROLE / USE SECONDARY ROLES / USE WAREHOUSE / USE DATABASE / USE SCHEMA ──
		{
			name:    "USE ROLE | offers roles",
			sql:     "USE ROLE |",
			want:    []string{KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "USE SECONDARY ROLES | offers ALL, NONE, and roles",
			sql:     "USE SECONDARY ROLES |",
			want:    []string{"ALL", "NONE", KindRole},
			notWant: []string{"identifier"},
		},
		{
			name:    "USE SECONDARY ROLES ANALYST, | offers roles only",
			sql:     "USE SECONDARY ROLES ANALYST, |",
			want:    []string{KindRole},
			notWant: []string{"ALL", "NONE", "identifier"},
		},
		{
			name:    "USE WAREHOUSE | offers warehouses",
			sql:     "USE WAREHOUSE |",
			want:    []string{KindWarehouse},
			notWant: []string{"identifier"},
		},
		{
			name:    "USE DATABASE | offers databases",
			sql:     "USE DATABASE |",
			want:    []string{KindDatabase},
			notWant: []string{"identifier"},
		},
		{
			name:    "USE SCHEMA | offers schemas",
			sql:     "USE SCHEMA |",
			want:    []string{KindSchema},
			notWant: []string{"identifier"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := tt.sql
			offset := len(src)
			if idx := strings.IndexByte(src, '|'); idx >= 0 {
				offset = idx
				src = src[:idx] + src[idx+1:]
			}
			got := New(src).ExpectedAt(offset)
			for _, w := range tt.want {
				if !slices.Contains(got, w) {
					t.Errorf("ExpectedAt(%q, %d) = %v; missing %q", src, offset, got, w)
				}
			}
			for _, nw := range tt.notWant {
				if slices.Contains(got, nw) {
					t.Errorf("ExpectedAt(%q, %d) = %v; unexpected %q", src, offset, got, nw)
				}
			}
		})
	}
}

// TestIssue1103_ValidStatements ensures newly verified Snowflake access-management
// forms (service role `!`, database/application role to/from user, SHOW GRANTS
// INCLUDE HIERARCHY, CREATE/ALTER USER DEFAULT_SECONDARY_ROLES, delegated
// authorizations, function signatures in GRANT) parse cleanly with zero false positives.
func TestIssue1103_ValidStatements(t *testing.T) {
	valid := []string{
		`GRANT ROLE sysadmin TO USER video_user`,
		`REVOKE ROLE sysadmin FROM USER video_user`,
		`GRANT DATABASE ROLE my_db.dr1 TO USER video_user`,
		`REVOKE DATABASE ROLE my_db.dr1 FROM USER video_user`,
		`REVOKE APPLICATION ROLE my_app.ar1 FROM USER video_user`,
		`GRANT SERVICE ROLE my_db.my_sch.my_svc!my_sr TO ROLE analyst`,
		`REVOKE SERVICE ROLE my_db.my_sch.my_svc!my_sr FROM DATABASE ROLE my_db.dr1`,
		`GRANT USAGE ON FUNCTION my_db.my_sch.my_fn(INT, VARCHAR) TO ROLE analyst`,
		`GRANT SELECT, INSERT ON ALL TABLES IN SCHEMA my_db.my_sch TO ROLE analyst WITH GRANT OPTION`,
		`GRANT SELECT ON FUTURE TABLES IN DATABASE my_db TO DATABASE ROLE my_db.reader`,
		`REVOKE GRANT OPTION FOR SELECT ON TABLE my_db.my_sch.orders FROM ROLE analyst CASCADE`,
		`GRANT OWNERSHIP ON FUTURE VIEWS IN SCHEMA my_db.my_sch TO ROLE owner_rl COPY CURRENT GRANTS`,
		`GRANT INHERITED CALLER SELECT ON ALL TABLES IN ACCOUNT TO ROLE caller_rl`,
		`SHOW GRANTS TO ROLE analyst INCLUDE HIERARCHY LIMIT 50`,
		`SHOW GRANTS TO DATABASE ROLE my_db.dr1 INCLUDE HIERARCHY`,
		`SHOW GRANTS OF DATABASE ROLE my_db.dr1`,
		`SHOW GRANTS OF SERVICE ROLE my_db.my_sch.my_svc!my_sr`,
		`SHOW GRANTS OF SHARE my_share`,
		`SHOW GRANTS ON WAREHOUSE compute_wh`,
		`SHOW FUTURE GRANTS TO DATABASE ROLE my_db.dr1 INCLUDE HIERARCHY`,
		`CREATE USER alice DEFAULT_ROLE = 'SYSADMIN' DEFAULT_SECONDARY_ROLES = ('ALL') DEFAULT_WAREHOUSE = compute_wh TYPE = PERSON`,
		`CREATE USER svc_user DEFAULT_SECONDARY_ROLES = () TYPE = SERVICE COMMENT = 'bot'`,
		`ALTER USER alice SET DEFAULT_ROLE = analyst DEFAULT_SECONDARY_ROLES = ('ALL')`,
		`ALTER USER alice UNSET DEFAULT_ROLE, DEFAULT_SECONDARY_ROLES`,
		`ALTER USER alice SET AUTHENTICATION POLICY sec_db.pol.auth_pol FORCE`,
		`ALTER USER alice ADD DELEGATED AUTHORIZATION OF ROLE analyst TO SECURITY INTEGRATION oauth_int`,
		`ALTER USER alice REMOVE DELEGATED AUTHORIZATION OF ROLE analyst FROM SECURITY INTEGRATION oauth_int`,
		`ALTER USER alice REMOVE DELEGATED AUTHORIZATIONS OF ANY ROLE FROM SECURITY INTEGRATION oauth_int`,
		`USE SECONDARY ROLES analyst, reporter`,
	}
	for _, stmt := range valid {
		v := New(stmt)
		if !v.ParseTopLevel() {
			t.Errorf("expected valid statement %q to parse, got failure: %s", stmt, v.Failure().Message())
		}
	}
}

// TestIssue1103_DescribeExpectedAt verifies kind-aware autocomplete slots and
// keyword follow-ups for DESC / DESCRIBE across Snowflake object kinds, in both
// abbreviated lower-case (`desc …`) and full upper-case (`DESCRIBE …`) forms.
func TestIssue1103_DescribeExpectedAt(t *testing.T) {
	tests := []struct {
		name    string
		sql     string // `|` marks cursor offset (default: end of string)
		want    []string
		notWant []string
	}{
		{
			name:    "desc | offers object-kind keywords",
			sql:     "desc |",
			want:    []string{"TABLE", "VIEW", "SCHEMA", "DATABASE", "WAREHOUSE", "STAGE", "FUNCTION", "PROCEDURE", "USER", "STREAM", "TASK"},
			notWant: []string{"identifier"},
		},
		{
			name:    "DESCRIBE | offers object-kind keywords",
			sql:     "DESCRIBE |",
			want:    []string{"TABLE", "VIEW", "SCHEMA", "DATABASE", "WAREHOUSE", "STAGE", "FUNCTION", "PROCEDURE", "USER", "STREAM", "TASK"},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc table | offers table kind",
			sql:     "desc table |",
			want:    []string{KindTable},
			notWant: []string{"identifier", "TYPE", "COLUMNS", "STAGE"},
		},
		{
			name:    "DESCRIBE TABLE | offers table kind",
			sql:     "DESCRIBE TABLE |",
			want:    []string{KindTable},
			notWant: []string{"identifier", "TYPE"},
		},
		{
			name:    "desc table xyz | offers TYPE",
			sql:     "desc table xyz |",
			want:    []string{"TYPE"},
			notWant: []string{KindTable, "identifier"},
		},
		{
			name:    "desc table xyz type = | offers COLUMNS and STAGE",
			sql:     "desc table xyz type = |",
			want:    []string{"COLUMNS", "STAGE"},
			notWant: []string{KindTable, "identifier"},
		},
		{
			name:    "desc view | offers view kind",
			sql:     "desc view |",
			want:    []string{KindView},
			notWant: []string{"identifier"},
		},
		{
			name:    "DESCRIBE VIEW | offers view kind",
			sql:     "DESCRIBE VIEW |",
			want:    []string{KindView},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc schema | offers schema kind",
			sql:     "desc schema |",
			want:    []string{KindSchema},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc database | offers database kind",
			sql:     "desc database |",
			want:    []string{KindDatabase},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc warehouse | offers warehouse kind",
			sql:     "desc warehouse |",
			want:    []string{KindWarehouse},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc stage | offers stage kind",
			sql:     "desc stage |",
			want:    []string{KindStage},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc function | offers function kind",
			sql:     "desc function |",
			want:    []string{KindFunction},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc procedure | offers procedure kind",
			sql:     "desc procedure |",
			want:    []string{KindProcedure},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc stream | offers stream kind",
			sql:     "desc stream |",
			want:    []string{KindStream},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc task | offers task kind",
			sql:     "desc task |",
			want:    []string{KindTask},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc pipe | offers pipe kind",
			sql:     "desc pipe |",
			want:    []string{KindPipe},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc sequence | offers sequence kind",
			sql:     "desc sequence |",
			want:    []string{KindSequence},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc file format | offers file format kind",
			sql:     "desc file format |",
			want:    []string{KindFileFormat},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc alert | offers alert kind",
			sql:     "desc alert |",
			want:    []string{KindAlert},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc secret | offers secret kind",
			sql:     "desc secret |",
			want:    []string{KindSecret},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc share | offers share kind",
			sql:     "desc share |",
			want:    []string{KindShare},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc compute pool | offers compute pool kind",
			sql:     "desc compute pool |",
			want:    []string{KindComputePool},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc integration | offers integration kind",
			sql:     "desc integration |",
			want:    []string{KindIntegration},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc security integration | offers security integration kind",
			sql:     "desc security integration |",
			want:    []string{KindSecurityIntegration},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc external volume | offers external volume kind",
			sql:     "desc external volume |",
			want:    []string{KindExternalVolume},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc dynamic table | offers dynamic table kind",
			sql:     "desc dynamic table |",
			want:    []string{KindDynamicTable},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc external table | offers external table kind",
			sql:     "desc external table |",
			want:    []string{KindExternalTable},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc iceberg table | offers iceberg table kind",
			sql:     "desc iceberg table |",
			want:    []string{KindIcebergTable},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc event table | offers event table kind",
			sql:     "desc event table |",
			want:    []string{KindEventTable},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc materialized view | offers materialized view kind",
			sql:     "desc materialized view |",
			want:    []string{KindMaterializedView},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc semantic view | offers semantic view kind",
			sql:     "desc semantic view |",
			want:    []string{KindSemanticView},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc masking policy | offers masking policy kind",
			sql:     "desc masking policy |",
			want:    []string{KindMaskingPolicy},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc row access policy | offers row access policy kind",
			sql:     "desc row access policy |",
			want:    []string{KindRowAccessPolicy},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc network policy | offers network policy kind",
			sql:     "desc network policy |",
			want:    []string{KindNetworkPolicy},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc network rule | offers network rule kind",
			sql:     "desc network rule |",
			want:    []string{KindNetworkRule},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc notebook | offers notebook kind",
			sql:     "desc notebook |",
			want:    []string{KindNotebook},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc streamlit | offers streamlit kind",
			sql:     "desc streamlit |",
			want:    []string{KindStreamlit},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc service | offers service kind",
			sql:     "desc service |",
			want:    []string{KindService},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc cortex search service | offers cortex search service kind",
			sql:     "desc cortex search service |",
			want:    []string{KindCortexSearchService},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc agent | offers agent kind",
			sql:     "desc agent |",
			want:    []string{KindAgent},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc external agent | offers external agent kind",
			sql:     "desc external agent |",
			want:    []string{KindExternalAgent},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc git repository | offers git repository kind",
			sql:     "desc git repository |",
			want:    []string{KindGitRepository},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc dbt project | offers dbt project kind",
			sql:     "desc dbt project |",
			want:    []string{KindDbtProject},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc gateway | offers gateway kind",
			sql:     "desc gateway |",
			want:    []string{KindGateway},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc mcp server | offers mcp server kind",
			sql:     "desc mcp server |",
			want:    []string{KindMcpServer},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc model monitor | offers model monitor kind",
			sql:     "desc model monitor |",
			want:    []string{KindModelMonitor},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc snapshot | offers snapshot kind",
			sql:     "desc snapshot |",
			want:    []string{KindSnapshot},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc application | offers application kind",
			sql:     "desc application |",
			want:    []string{KindApplication},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc application package | offers application package kind",
			sql:     "desc application package |",
			want:    []string{KindApplicationPackage},
			notWant: []string{"identifier"},
		},
		{
			name:    "desc search optimization on | offers table kind",
			sql:     "desc search optimization on |",
			want:    []string{KindTable},
			notWant: []string{"identifier"},
		},
		{
			name:    "DESCRIBE FUNCTION IF EXISTS | offers function and data metric function kinds",
			sql:     "DESCRIBE FUNCTION IF EXISTS |",
			want:    []string{KindFunction, KindDataMetricFunction},
			notWant: []string{"identifier"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := tt.sql
			offset := len(src)
			if idx := strings.IndexByte(src, '|'); idx >= 0 {
				offset = idx
				src = src[:idx] + src[idx+1:]
			}
			got := New(src).ExpectedAt(offset)
			for _, w := range tt.want {
				if !slices.Contains(got, w) {
					t.Errorf("ExpectedAt(%q, %d) = %v; missing %q", src, offset, got, w)
				}
			}
			for _, nw := range tt.notWant {
				if slices.Contains(got, nw) {
					t.Errorf("ExpectedAt(%q, %d) = %v; unexpected %q", src, offset, got, nw)
				}
			}
		})
	}
}

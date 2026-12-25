package sqlgrammar

// DESCRIBE / DESC commands.
//
// Each function corresponds to one Snowflake command reference (see the per-
// function header comment for the verified documentation URL). Both `DESC` and
// `DESCRIBE` spellings are accepted via `wordsValue("DESC", "DESCRIBE")`, and
// object name slots use kind-aware `parseIdentKindN` matchers so
// `Validator.ExpectedAt` and editor hover/autocomplete know the exact object
// kind being described.

// ParseDescribeObj validates the Snowflake `DESCRIBE <object>` index command.
// Excluded from top-level dispatch (see dispatchExclude in dispatch.go).
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc
//
// Syntax:
//
//	{ DESC | DESCRIBE } <object>
func (v *Validator) ParseDescribeObj() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		v.parseIdentPath,
	)
}

// ParseDescribeAgent validates the Snowflake `DESCRIBE AGENT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-agent
//
// Syntax:
//
//	{ DESC | DESCRIBE } AGENT <name>
func (v *Validator) ParseDescribeAgent() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("AGENT") },
		func() bool { return v.parseIdentKindN(KindAgent, 3) },
	)
}

// ParseDescribeAggregationPolicy validates the Snowflake `DESCRIBE AGGREGATION POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-aggregation-policy
//
// Syntax:
//
//	DESC[RIBE] AGGREGATION POLICY <name>
func (v *Validator) ParseDescribeAggregationPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("AGGREGATION", "POLICY") },
		func() bool { return v.parseIdentKindN(KindAggregationPolicy, 3) },
	)
}

// ParseDescribeAlert validates the Snowflake `DESCRIBE ALERT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-alert
//
// Syntax:
//
//	DESC[RIBE] ALERT <name>
func (v *Validator) ParseDescribeAlert() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("ALERT") },
		func() bool { return v.parseIdentKindN(KindAlert, 3) },
	)
}

// ParseDescribeApplication validates the Snowflake `DESCRIBE APPLICATION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-application
//
// Syntax:
//
//	DESC[RIBE] APPLICATION <name>
func (v *Validator) ParseDescribeApplication() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("APPLICATION") },
		func() bool { return v.parseIdentKindExcluding(KindApplication, 1, "PACKAGE", "SERVICE") },
	)
}

// ParseDescribeApplicationPackage validates the Snowflake `DESCRIBE APPLICATION PACKAGE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-application-package
//
// Syntax:
//
//	DESC[RIBE] APPLICATION PACKAGE <name>
func (v *Validator) ParseDescribeApplicationPackage() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("APPLICATION", "PACKAGE") },
		func() bool { return v.parseIdentKindN(KindApplicationPackage, 1) },
	)
}

// ParseDescribeAuthenticationPolicy validates the Snowflake `DESCRIBE AUTHENTICATION POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-authentication-policy
//
// Syntax:
//
//	{ DESC | DESCRIBE } AUTHENTICATION POLICY <name>
func (v *Validator) ParseDescribeAuthenticationPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("AUTHENTICATION", "POLICY") },
		func() bool { return v.parseIdentKindN(KindAuthenticationPolicy, 3) },
	)
}

// ParseDescribeAvailableListing validates the Snowflake `DESCRIBE AVAILABLE LISTING` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-available-listing
//
// Syntax:
//
//	{ DESC | DESCRIBE } AVAILABLE LISTING <listing_global_name>
func (v *Validator) ParseDescribeAvailableListing() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("AVAILABLE", "LISTING") },
		func() bool { return v.parseIdentKindN(KindDataExchangeListing, 0) },
	)
}

// ParseDescribeAvailableOrganizationProfile validates the Snowflake `DESCRIBE AVAILABLE ORGANIZATION PROFILE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-available-organization-profile
//
// Syntax:
//
//	{ DESC | DESCRIBE } AVAILABLE ORGANIZATION PROFILE <name>
func (v *Validator) ParseDescribeAvailableOrganizationProfile() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("AVAILABLE", "ORGANIZATION", "PROFILE") },
		v.parseIdentPath,
	)
}

// ParseDescribeBackupPolicy validates the Snowflake `DESCRIBE BACKUP POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-backup-policy
//
// Syntax:
//
//	DESC[RIBE] BACKUP POLICY <name>
func (v *Validator) ParseDescribeBackupPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("BACKUP", "POLICY") },
		v.parseIdentPath,
	)
}

// ParseDescribeBackupSet validates the Snowflake `DESCRIBE BACKUP SET` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-backup-set
//
// Syntax:
//
//	DESC[RIBE] BACKUP SET <name>
func (v *Validator) ParseDescribeBackupSet() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("BACKUP", "SET") },
		v.parseIdentPath,
	)
}

// ParseDescribeCatalogIntegration validates the Snowflake `DESCRIBE CATALOG INTEGRATION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-catalog-integration
//
// Syntax:
//
//	DESC[RIBE] CATALOG INTEGRATION <name>
func (v *Validator) ParseDescribeCatalogIntegration() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("CATALOG", "INTEGRATION") },
		func() bool { return v.parseIdentKindN(KindIntegration, 1) },
	)
}

// ParseDescribeComputePool validates the Snowflake `DESCRIBE COMPUTE POOL` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-compute-pool
//
// Syntax:
//
//	DESC[RIBE] COMPUTE POOL <name>
func (v *Validator) ParseDescribeComputePool() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("COMPUTE", "POOL") },
		func() bool { return v.parseIdentKindN(KindComputePool, 1) },
	)
}

// ParseDescribeConfiguration validates the Snowflake `DESCRIBE CONFIGURATION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-configuration
//
// Syntax:
//
//	{ DESC | DESCRIBE } CONFIGURATION <configuration_name> [ IN APPLICATION <app> ]
func (v *Validator) ParseDescribeConfiguration() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("CONFIGURATION") },
		v.parseIdentPath,
		func() bool {
			return v.Optional(func() bool {
				return v.Sequence(
					func() bool { return v.phrase("IN", "APPLICATION") },
					func() bool { return v.parseIdentKindN(KindApplication, 1) },
				)
			})
		},
	)
}

// ParseDescribeCortexSearchService validates the Snowflake `DESCRIBE CORTEX SEARCH SERVICE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-cortex-search
//
// Syntax:
//
//	{ DESC | DESCRIBE } CORTEX SEARCH SERVICE <name>;
func (v *Validator) ParseDescribeCortexSearchService() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("CORTEX", "SEARCH", "SERVICE") },
		func() bool { return v.parseIdentKindN(KindCortexSearchService, 3) },
	)
}

// ParseDescribeDatabase validates the Snowflake `DESCRIBE DATABASE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-database
//
// Syntax:
//
//	DESC[RIBE] DATABASE <database_name>
func (v *Validator) ParseDescribeDatabase() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("DATABASE") },
		func() bool { return v.parseIdentKindN(KindDatabase, 1) },
	)
}

// ParseDescribeDbtProject validates the Snowflake `DESCRIBE DBT PROJECT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-dbt-project
//
// Syntax:
//
//	{ DESC | DESCRIBE } DBT PROJECT <name>
func (v *Validator) ParseDescribeDbtProject() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("DBT", "PROJECT") },
		func() bool { return v.parseIdentKindN(KindDbtProject, 3) },
	)
}

// ParseDescribeDcmProject validates the Snowflake `DESCRIBE DCM PROJECT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-dcm-project
//
// Syntax:
//
//	{ DESCRIBE | DESC } DCM PROJECT <name>
func (v *Validator) ParseDescribeDcmProject() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("DCM", "PROJECT") },
		v.parseIdentPath,
	)
}

// ParseDescribeDynamicTable validates the Snowflake `DESCRIBE DYNAMIC TABLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-dynamic-table
//
// Syntax:
//
//	DESC[RIBE] DYNAMIC TABLE <name>
func (v *Validator) ParseDescribeDynamicTable() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("DYNAMIC", "TABLE") },
		func() bool { return v.parseIdentKindN(KindDynamicTable, 3) },
	)
}

// ParseDescribeEventTable validates the Snowflake `DESCRIBE EVENT TABLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-event-table
//
// Syntax:
//
//	DESC[RIBE] EVENT TABLE <name>
func (v *Validator) ParseDescribeEventTable() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("EVENT", "TABLE") },
		func() bool { return v.parseIdentKindN(KindEventTable, 3) },
	)
}

// ParseDescribeExternalAgent validates the Snowflake `DESCRIBE EXTERNAL AGENT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-external-agent
//
// Syntax:
//
//	{ DESC | DESCRIBE } EXTERNAL AGENT <name>
func (v *Validator) ParseDescribeExternalAgent() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("EXTERNAL", "AGENT") },
		func() bool { return v.parseIdentKindN(KindExternalAgent, 3) },
	)
}

// ParseDescribeExternalTable validates the Snowflake `DESCRIBE EXTERNAL TABLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-external-table
//
// Syntax:
//
//	DESC[RIBE] [ EXTERNAL ] TABLE <name> [ TYPE = { COLUMNS | STAGE } ]
func (v *Validator) ParseDescribeExternalTable() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("EXTERNAL", "TABLE") },
						func() bool { return v.parseIdentKindN(KindExternalTable, 3) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("TABLE") },
						func() bool { return v.parseIdentKindN(KindTable, 3) },
					)
				},
			)
		},
		func() bool {
			return v.Optional(v.option("TYPE", v.wordsValue("COLUMNS", "STAGE")))
		},
	)
}

// ParseDescribeExternalVolume validates the Snowflake `DESCRIBE EXTERNAL VOLUME` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-external-volume
//
// Syntax:
//
//	DESC[RIBE] EXTERNAL VOLUME <name>
func (v *Validator) ParseDescribeExternalVolume() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("EXTERNAL", "VOLUME") },
		func() bool { return v.parseIdentKindN(KindExternalVolume, 1) },
	)
}

// ParseDescribeFeaturePolicy validates the Snowflake `DESCRIBE FEATURE POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-feature-policy
//
// Syntax:
//
//	{ DESC | DESCRIBE } FEATURE POLICY <name>
func (v *Validator) ParseDescribeFeaturePolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("FEATURE", "POLICY") },
		v.parseIdentPath,
	)
}

// ParseDescribeFileFormat validates the Snowflake `DESCRIBE FILE FORMAT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-file-format
//
// Syntax:
//
//	DESC[RIBE] FILE FORMAT <name>
func (v *Validator) ParseDescribeFileFormat() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("FILE", "FORMAT") },
		func() bool { return v.parseIdentKindN(KindFileFormat, 3) },
	)
}

// ParseDescribeFunction validates the Snowflake `DESCRIBE FUNCTION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-function
//
// Syntax:
//
//	DESC[RIBE] FUNCTION <name> ( [ <arg_data_type> ] [ , ... ] )
func (v *Validator) ParseDescribeFunction() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("FUNCTION") },
		func() bool { return v.parseIdentKindN(KindFunction, 3) },
		func() bool { return v.consumeBalancedParens() },
	)
}

// ParseDescribeFunctionDmf validates the Snowflake `DESCRIBE FUNCTION (DMF)` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-function-dmf
//
// Syntax:
//
//	{ DESC | DESCRIBE } FUNCTION [ IF EXISTS ] <name>(
//	  TABLE(  <arg_data_type> [ , ... ] ) [ , TABLE( <arg_data_type> [ , ... ] ) ]
//	  )
func (v *Validator) ParseDescribeFunctionDmf() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("FUNCTION") },
		func() bool { return v.ifExists() },
		func() bool { return v.parseIdentKindN(KindDataMetricFunction, 3) },
		func() bool { return v.consumeBalancedParens() },
	)
}

// ParseDescribeFunctionSnowparkContainerServices validates the Snowflake `DESCRIBE FUNCTION (Snowpark Container Services)` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-function-spcs
//
// Syntax:
//
//	{ DESC | DESCRIBE } FUNCTION [ IF EXISTS ] <name> ( [ <arg_data_type> ] [ , ... ] )
func (v *Validator) ParseDescribeFunctionSnowparkContainerServices() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("FUNCTION") },
		func() bool { return v.ifExists() },
		func() bool { return v.parseIdentKindN(KindFunction, 3) },
		func() bool { return v.consumeBalancedParens() },
	)
}

// ParseDescribeGateway validates the Snowflake `DESCRIBE GATEWAY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-gateway
//
// Syntax:
//
//	DESC[RIBE] GATEWAY <name>
func (v *Validator) ParseDescribeGateway() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("GATEWAY") },
		func() bool { return v.parseIdentKindN(KindGateway, 3) },
	)
}

// ParseDescribeGitRepository validates the Snowflake `DESCRIBE GIT REPOSITORY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-git-repository
//
// Syntax:
//
//	{ DESC | DESCRIBE } GIT REPOSITORY <name>
func (v *Validator) ParseDescribeGitRepository() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("GIT", "REPOSITORY") },
		func() bool { return v.parseIdentKindN(KindGitRepository, 3) },
	)
}

// ParseDescribeIcebergTable validates the Snowflake `DESCRIBE ICEBERG TABLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-iceberg-table
//
// Syntax:
//
//	DESC[RIBE] [ ICEBERG ] TABLE <name> [ TYPE = { COLUMNS | STAGE } ]
func (v *Validator) ParseDescribeIcebergTable() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("ICEBERG", "TABLE") },
						func() bool { return v.parseIdentKindN(KindIcebergTable, 3) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool { return v.MatchWord("TABLE") },
						func() bool { return v.parseIdentKindN(KindTable, 3) },
					)
				},
			)
		},
		func() bool {
			return v.Optional(v.option("TYPE", v.wordsValue("COLUMNS", "STAGE")))
		},
	)
}

// ParseDescribeIntegration validates the Snowflake `DESCRIBE INTEGRATION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-integration
//
// Syntax:
//
//	{ DESC | DESCRIBE } [ { API | CATALOG | EXTERNAL ACCESS | NOTIFICATION | SECURITY | STORAGE } ] INTEGRATION <name>
func (v *Validator) ParseDescribeIntegration() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool {
			return v.Choice(
				func() bool {
					return v.Sequence(
						func() bool { return v.phrase("SECURITY", "INTEGRATION") },
						func() bool { return v.parseIdentKindN(KindSecurityIntegration, 1) },
					)
				},
				func() bool {
					return v.Sequence(
						func() bool {
							return v.Optional(func() bool {
								return v.Choice(
									func() bool { return v.phrase("EXTERNAL", "ACCESS") },
									v.wordsValue("API", "CATALOG", "NOTIFICATION", "STORAGE"),
								)
							})
						},
						func() bool { return v.MatchWord("INTEGRATION") },
						func() bool { return v.parseIdentKindN(KindIntegration, 1) },
					)
				},
			)
		},
	)
}

// ParseDescribeJoinPolicy validates the Snowflake `DESCRIBE JOIN POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-join-policy
//
// Syntax:
//
//	{ DESCRIBE | DESC } JOIN POLICY <name>
func (v *Validator) ParseDescribeJoinPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("JOIN", "POLICY") },
		func() bool { return v.parseIdentKindN(KindJoinPolicy, 3) },
	)
}

// ParseDescribeListing validates the Snowflake `DESCRIBE LISTING` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-listing
//
// Syntax:
//
//	{ DESC | DESCRIBE } LISTING <name> [ REVISION = { DRAFT | PUBLISHED } ]
func (v *Validator) ParseDescribeListing() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("LISTING") },
		func() bool { return v.parseIdentKindN(KindDataExchangeListing, 1) },
		func() bool {
			return v.Optional(v.option("REVISION", v.wordsValue("DRAFT", "PUBLISHED")))
		},
	)
}

// ParseDescribeMaintenancePolicy validates the Snowflake `DESCRIBE MAINTENANCE POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-maintenance-policy
//
// Syntax:
//
//	DESCRIBE MAINTENANCE POLICY <name>
func (v *Validator) ParseDescribeMaintenancePolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("MAINTENANCE", "POLICY") },
		v.parseIdentPath,
	)
}

// ParseDescribeMaskingPolicy validates the Snowflake `DESCRIBE MASKING POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-masking-policy
//
// Syntax:
//
//	DESC[RIBE] MASKING POLICY <name>
func (v *Validator) ParseDescribeMaskingPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("MASKING", "POLICY") },
		func() bool { return v.parseIdentKindN(KindMaskingPolicy, 3) },
	)
}

// ParseDescribeMaterializedView validates the Snowflake `DESCRIBE MATERIALIZED VIEW` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-materialized-view
//
// Syntax:
//
//	DESC[RIBE] MATERIALIZED VIEW <name>
func (v *Validator) ParseDescribeMaterializedView() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("MATERIALIZED", "VIEW") },
		func() bool { return v.parseIdentKindN(KindMaterializedView, 3) },
	)
}

// ParseDescribeMcpServer validates the Snowflake `DESCRIBE MCP SERVER` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-mcp-server
//
// Syntax:
//
//	{ DESC | DESCRIBE } MCP SERVER <name>
func (v *Validator) ParseDescribeMcpServer() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("MCP", "SERVER") },
		func() bool { return v.parseIdentKindN(KindMcpServer, 3) },
	)
}

// ParseDescribeModelMonitor validates the Snowflake `DESCRIBE MODEL MONITOR` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-model-monitor
//
// Syntax:
//
//	{ DESCRIBE | DESC } MODEL MONITOR <monitor_name>
func (v *Validator) ParseDescribeModelMonitor() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("MODEL", "MONITOR") },
		func() bool { return v.parseIdentKindN(KindModelMonitor, 3) },
	)
}

// ParseDescribeNetworkPolicy validates the Snowflake `DESCRIBE NETWORK POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-network-policy
//
// Syntax:
//
//	DESC[RIBE] NETWORK POLICY <name>
func (v *Validator) ParseDescribeNetworkPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("NETWORK", "POLICY") },
		func() bool { return v.parseIdentKindN(KindNetworkPolicy, 0) },
	)
}

// ParseDescribeNetworkRule validates the Snowflake `DESCRIBE NETWORK RULE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-network-rule
//
// Syntax:
//
//	DESC[RIBE] NETWORK RULE <name>
func (v *Validator) ParseDescribeNetworkRule() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("NETWORK", "RULE") },
		func() bool { return v.parseIdentKindN(KindNetworkRule, 3) },
	)
}

// ParseDescribeNotebook validates the Snowflake `DESCRIBE NOTEBOOK` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-notebook
//
// Syntax:
//
//	{ DESC | DESCRIBE } NOTEBOOK <name>
func (v *Validator) ParseDescribeNotebook() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("NOTEBOOK") },
		func() bool { return v.parseIdentKindN(KindNotebook, 3) },
	)
}

// ParseDescribeNotificationIntegration validates the Snowflake `DESCRIBE NOTIFICATION INTEGRATION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-notification-integration
//
// Syntax:
//
//	{ DESC | DESCRIBE } NOTIFICATION INTEGRATION <name>
func (v *Validator) ParseDescribeNotificationIntegration() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("NOTIFICATION", "INTEGRATION") },
		func() bool { return v.parseIdentKindN(KindIntegration, 0) },
	)
}

// ParseDescribeOpenflowDataPlaneIntegration validates the Snowflake `DESCRIBE OPENFLOW DATA PLANE INTEGRATION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-oflow-data-plane-integration
//
// Syntax:
//
//	{ DESC | DESCRIBE } OPENFLOW DATA PLANE INTEGRATION <name>
func (v *Validator) ParseDescribeOpenflowDataPlaneIntegration() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("OPENFLOW", "DATA", "PLANE", "INTEGRATION") },
		func() bool { return v.parseIdentKindN(KindIntegration, 0) },
	)
}

// ParseDescribeOnlineFeatureTable validates the Snowflake `DESCRIBE ONLINE FEATURE TABLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-online-feature-table
//
// Syntax:
//
//	{ DESC | DESCRIBE } ONLINE FEATURE TABLE <name>
func (v *Validator) ParseDescribeOnlineFeatureTable() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("ONLINE", "FEATURE", "TABLE") },
		func() bool { return v.parseIdentKindN(KindTable, 3) },
	)
}

// ParseDescribeOrganizationProfile validates the Snowflake `DESCRIBE ORGANIZATION PROFILE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-organization-profile
//
// Syntax:
//
//	{ DESC | DESCRIBE } ORGANIZATION PROFILE <name>
func (v *Validator) ParseDescribeOrganizationProfile() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("ORGANIZATION", "PROFILE") },
		v.parseIdentPath,
	)
}

// ParseDescribePackagesPolicy validates the Snowflake `DESCRIBE PACKAGES POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-packages-policy
//
// Syntax:
//
//	DESC[RIBE] PACKAGES POLICY <name>
func (v *Validator) ParseDescribePackagesPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("PACKAGES", "POLICY") },
		func() bool { return v.parseIdentKindN(KindPackagesPolicy, 3) },
	)
}

// ParseDescribePasswordPolicy validates the Snowflake `DESCRIBE PASSWORD POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-password-policy
//
// Syntax:
//
//	DESC[RIBE] PASSWORD POLICY <name>
func (v *Validator) ParseDescribePasswordPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("PASSWORD", "POLICY") },
		func() bool { return v.parseIdentKindN(KindPasswordPolicy, 3) },
	)
}

// ParseDescribePipe validates the Snowflake `DESCRIBE PIPE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-pipe
//
// Syntax:
//
//	DESC[RIBE] PIPE <name>
func (v *Validator) ParseDescribePipe() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("PIPE") },
		func() bool { return v.parseIdentKindN(KindPipe, 3) },
	)
}

// ParseDescribePostgresInstance validates the Snowflake `DESCRIBE POSTGRES INSTANCE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-postgres-instance
//
// Syntax:
//
//	{ DESC | DESCRIBE } POSTGRES INSTANCE <name>
func (v *Validator) ParseDescribePostgresInstance() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("POSTGRES", "INSTANCE") },
		v.parseIdentPath,
	)
}

// ParseDescribePrivacyPolicy validates the Snowflake `DESCRIBE PRIVACY POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-privacy-policy
//
// Syntax:
//
//	{ DESC | DESCRIBE } PRIVACY POLICY <name>
func (v *Validator) ParseDescribePrivacyPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("PRIVACY", "POLICY") },
		func() bool { return v.parseIdentKindN(KindPrivacyPolicy, 3) },
	)
}

// ParseDescribeProcedure validates the Snowflake `DESCRIBE PROCEDURE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-procedure
//
// Syntax:
//
//	DESC[RIBE] PROCEDURE <procedure_name> ( [ <arg_data_type> [ , <arg_data_type_2> ... ] ] )
func (v *Validator) ParseDescribeProcedure() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("PROCEDURE") },
		func() bool { return v.parseIdentKindN(KindProcedure, 3) },
		func() bool { return v.consumeBalancedParens() },
	)
}

// ParseDescribeProjectionPolicy validates the Snowflake `DESCRIBE PROJECTION POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-projection-policy
//
// Syntax:
//
//	DESC[RIBE] PROJECTION POLICY <name>
func (v *Validator) ParseDescribeProjectionPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("PROJECTION", "POLICY") },
		func() bool { return v.parseIdentKindN(KindProjectionPolicy, 3) },
	)
}

// ParseDescribeResult validates the Snowflake `DESCRIBE RESULT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-result
//
// Syntax:
//
//	DESC[RIBE] RESULT { '<query_id>' | LAST_QUERY_ID() }
func (v *Validator) ParseDescribeResult() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("RESULT") },
		func() bool {
			return v.Choice(
				v.parseString,
				func() bool {
					return v.Sequence(
						v.parseIdentPath,
						func() bool { return v.consumeBalancedParens() },
					)
				},
			)
		},
	)
}

// ParseDescribeRowAccessPolicy validates the Snowflake `DESCRIBE ROW ACCESS POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-row-access-policy
//
// Syntax:
//
//	DESC[RIBE] ROW ACCESS POLICY <name>;
func (v *Validator) ParseDescribeRowAccessPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("ROW", "ACCESS", "POLICY") },
		func() bool { return v.parseIdentKindN(KindRowAccessPolicy, 3) },
	)
}

// ParseDescribeSchema validates the Snowflake `DESCRIBE SCHEMA` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-schema
//
// Syntax:
//
//	DESC[RIBE] SCHEMA <schema_name>
func (v *Validator) ParseDescribeSchema() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("SCHEMA") },
		func() bool { return v.parseIdentKindN(KindSchema, 2) },
	)
}

// ParseDescribeSearchOptimization validates the Snowflake `DESCRIBE SEARCH OPTIMIZATION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-search-optimization
//
// Syntax:
//
//	DESC[RIBE] SEARCH OPTIMIZATION ON <table_name>;
func (v *Validator) ParseDescribeSearchOptimization() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("SEARCH", "OPTIMIZATION") },
		func() bool { return v.MatchWord("ON") },
		func() bool { return v.parseIdentKindN(KindTable, 3) },
	)
}

// ParseDescribeSecret validates the Snowflake `DESCRIBE SECRET` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-secret
//
// Syntax:
//
//	{ DESC | DESCRIBE } SECRET <name>
func (v *Validator) ParseDescribeSecret() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("SECRET") },
		func() bool { return v.parseIdentKindN(KindSecret, 3) },
	)
}

// ParseDescribeSemanticView validates the Snowflake `DESCRIBE SEMANTIC VIEW` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-semantic-view
//
// Syntax:
//
//	{ DESCRIBE | DESC } SEMANTIC VIEW <name>
func (v *Validator) ParseDescribeSemanticView() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("SEMANTIC", "VIEW") },
		func() bool { return v.parseIdentKindN(KindSemanticView, 3) },
	)
}

// ParseDescribeSequence validates the Snowflake `DESCRIBE SEQUENCE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-sequence
//
// Syntax:
//
//	DESC[RIBE] SEQUENCE <name>
func (v *Validator) ParseDescribeSequence() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("SEQUENCE") },
		func() bool { return v.parseIdentKindN(KindSequence, 3) },
	)
}

// ParseDescribeService validates the Snowflake `DESCRIBE SERVICE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-service
//
// Syntax:
//
//	DESC[RIBE] SERVICE <name>
func (v *Validator) ParseDescribeService() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("SERVICE") },
		func() bool { return v.parseIdentKindN(KindService, 3) },
	)
}

// ParseDescribeSessionPolicy validates the Snowflake `DESCRIBE SESSION POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-session-policy
//
// Syntax:
//
//	{ DESCRIBE | DESC } SESSION POLICY <name>
func (v *Validator) ParseDescribeSessionPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("SESSION", "POLICY") },
		func() bool { return v.parseIdentKindN(KindSessionPolicy, 3) },
	)
}

// ParseDescribeShare validates the Snowflake `DESCRIBE SHARE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-share
//
// Syntax:
//
//	Providers (outbound share):
//
//	DESC[RIBE] SHARE <name>
//
//	Consumers (inbound share):
//
//	DESC[RIBE] SHARE <provider_account>.<share_name>
func (v *Validator) ParseDescribeShare() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("SHARE") },
		func() bool { return v.parseIdentKindN(KindShare, 2) },
	)
}

// ParseDescribeSnapshot validates the Snowflake `DESCRIBE SNAPSHOT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-snapshot
//
// Syntax:
//
//	{ DESC | DESCRIBE } SNAPSHOT <name>
func (v *Validator) ParseDescribeSnapshot() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("SNAPSHOT") },
		func() bool { return v.parseIdentKindExcluding(KindSnapshot, 3, "POLICY", "SET") },
	)
}

// ParseDescribeSnapshotPolicy validates the Snowflake `DESCRIBE SNAPSHOT POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-snapshot-policy
//
// Syntax:
//
//	DESC[RIBE] SNAPSHOT POLICY <name>
func (v *Validator) ParseDescribeSnapshotPolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("SNAPSHOT", "POLICY") },
		v.parseIdentPath,
	)
}

// ParseDescribeSnapshotSet validates the Snowflake `DESCRIBE SNAPSHOT SET` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-snapshot-set
//
// Syntax:
//
//	DESC[RIBE] SNAPSHOT SET <name>
func (v *Validator) ParseDescribeSnapshotSet() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("SNAPSHOT", "SET") },
		v.parseIdentPath,
	)
}

// ParseDescribeSpecification validates the Snowflake `DESCRIBE SPECIFICATION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-specification
//
// Syntax:
//
//	{ DESCRIBE | DESC } SPECIFICATION <name> [ IN APPLICATION <app_name> ];
func (v *Validator) ParseDescribeSpecification() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("SPECIFICATION") },
		v.parseIdentPath,
		func() bool {
			return v.Optional(func() bool {
				return v.Sequence(
					func() bool { return v.phrase("IN", "APPLICATION") },
					func() bool { return v.parseIdentKindN(KindApplication, 1) },
				)
			})
		},
	)
}

// ParseDescribeStage validates the Snowflake `DESCRIBE STAGE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-stage
//
// Syntax:
//
//	DESC[RIBE] STAGE <name>
func (v *Validator) ParseDescribeStage() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("STAGE") },
		func() bool { return v.parseIdentKindN(KindStage, 3) },
	)
}

// ParseDescribeStorageLifecyclePolicy validates the Snowflake `DESCRIBE STORAGE LIFECYCLE POLICY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-storage-lifecycle-policy
//
// Syntax:
//
//	{ DESC | DESCRIBE } STORAGE LIFECYCLE POLICY <policy_name>
func (v *Validator) ParseDescribeStorageLifecyclePolicy() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("STORAGE", "LIFECYCLE", "POLICY") },
		func() bool { return v.parseIdentKindN(KindStorageLifecyclePolicy, 3) },
	)
}

// ParseDescribeStream validates the Snowflake `DESCRIBE STREAM` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-stream
//
// Syntax:
//
//	DESC[RIBE] STREAM <name>
func (v *Validator) ParseDescribeStream() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("STREAM") },
		func() bool { return v.parseIdentKindN(KindStream, 3) },
	)
}

// ParseDescribeStreamlit validates the Snowflake `DESCRIBE STREAMLIT` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-streamlit
//
// Syntax:
//
//	DESC[RIBE] STREAMLIT <name>
func (v *Validator) ParseDescribeStreamlit() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("STREAMLIT") },
		func() bool { return v.parseIdentKindN(KindStreamlit, 3) },
	)
}

// ParseDescribeTable validates the Snowflake `DESCRIBE TABLE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-table
//
// Syntax:
//
//	{ DESCRIBE | DESC } TABLE <name> [ TYPE = { COLUMNS | STAGE } ]
func (v *Validator) ParseDescribeTable() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("TABLE") },
		func() bool { return v.parseIdentKindN(KindTable, 3) },
		func() bool {
			return v.Optional(v.option("TYPE", v.wordsValue("COLUMNS", "STAGE")))
		},
	)
}

// ParseDescribeTask validates the Snowflake `DESCRIBE TASK` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-task
//
// Syntax:
//
//	DESC[RIBE] TASK <name>
func (v *Validator) ParseDescribeTask() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("TASK") },
		func() bool { return v.parseIdentKindN(KindTask, 3) },
	)
}

// ParseDescribeTransaction validates the Snowflake `DESCRIBE TRANSACTION` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-transaction
//
// Syntax:
//
//	{ DESC | DESCRIBE } TRANSACTION <transaction_id>
func (v *Validator) ParseDescribeTransaction() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("TRANSACTION") },
		v.parseScalar,
	)
}

// ParseDescribeType validates the Snowflake `DESCRIBE TYPE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-type
//
// Syntax:
//
//	{ DESC | DESCRIBE } TYPE <name>
func (v *Validator) ParseDescribeType() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("TYPE") },
		v.parseIdentPath,
	)
}

// ParseDescribeUser validates the Snowflake `DESCRIBE USER` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-user
//
// Syntax:
//
//	{ DESC | DESCRIBE } USER <name>
func (v *Validator) ParseDescribeUser() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("USER") },
		func() bool { return v.parseIdentKindN(KindUser, 1) },
	)
}

// ParseDescribeView validates the Snowflake `DESCRIBE VIEW` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-view
//
// Syntax:
//
//	DESC[RIBE] VIEW <name>
func (v *Validator) ParseDescribeView() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("VIEW") },
		func() bool { return v.parseIdentKindN(KindView, 3) },
	)
}

// ParseDescribeWarehouse validates the Snowflake `DESCRIBE WAREHOUSE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-warehouse
//
// Syntax:
//
//	DESC[RIBE] WAREHOUSE <name>
func (v *Validator) ParseDescribeWarehouse() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.MatchWord("WAREHOUSE") },
		func() bool { return v.parseIdentKindN(KindWarehouse, 1) },
	)
}

// ParseDescribeApplicationService validates the Snowflake `DESCRIBE APPLICATION SERVICE` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-application-service
//
// Syntax:
//
//	{ DESC | DESCRIBE } APPLICATION SERVICE <name>
func (v *Validator) ParseDescribeApplicationService() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("APPLICATION", "SERVICE") },
		func() bool { return v.parseIdentKindN(KindService, 3) },
	)
}

// ParseDescribeArtifactRepository validates the Snowflake `DESCRIBE ARTIFACT REPOSITORY` command.
// Reference: https://docs.snowflake.com/en/sql-reference/sql/desc-artifact-repository
//
// Syntax:
//
//	{ DESC | DESCRIBE } ARTIFACT REPOSITORY <name>
func (v *Validator) ParseDescribeArtifactRepository() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("ARTIFACT", "REPOSITORY") },
		v.parseIdentPath,
	)
}

// ParseDescribeProvisionedThroughput validates the Snowflake `DESCRIBE PROVISIONED THROUGHPUT` command.
//
// Syntax:
//
//	{ DESC | DESCRIBE } PROVISIONED THROUGHPUT <name>
func (v *Validator) ParseDescribeProvisionedThroughput() bool {
	return v.Sequence(
		v.wordsValue("DESC", "DESCRIBE"),
		func() bool { return v.phrase("PROVISIONED", "THROUGHPUT") },
		v.parseIdentPath,
	)
}

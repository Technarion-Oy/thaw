// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/agent"
	"thaw/internal/aggregationpolicy"
	"thaw/internal/alert"
	"thaw/internal/authenticationpolicy"
	"thaw/internal/column"
	"thaw/internal/computepool"
	"thaw/internal/contact"
	"thaw/internal/cortexsearchservice"
	"thaw/internal/datametricfunction"
	"thaw/internal/dataset"
	"thaw/internal/dbtproject"
	"thaw/internal/dynamictable"
	"thaw/internal/eventtable"
	"thaw/internal/externalagent"
	"thaw/internal/externalfunction"
	"thaw/internal/externaltable"
	"thaw/internal/fileformat"
	"thaw/internal/gateway"
	"thaw/internal/hybridtable"
	"thaw/internal/icebergtable"
	"thaw/internal/imagerepository"
	"thaw/internal/joinpolicy"
	"thaw/internal/maskingpolicy"
	"thaw/internal/materializedview"
	"thaw/internal/mcpserver"
	"thaw/internal/model"
	"thaw/internal/modelmonitor"
	"thaw/internal/networkrule"
	"thaw/internal/notebook"
	"thaw/internal/packagespolicy"
	"thaw/internal/passwordpolicy"
	"thaw/internal/pipe"
	"thaw/internal/privacypolicy"
	"thaw/internal/procedure"
	"thaw/internal/projectionpolicy"
	"thaw/internal/rowaccesspolicy"
	"thaw/internal/secret"
	"thaw/internal/semanticview"
	"thaw/internal/sequence"
	"thaw/internal/service"
	"thaw/internal/sessionpolicy"
	"thaw/internal/snapshot"
	"thaw/internal/snowflake"
	"thaw/internal/snowgitrepo"
	"thaw/internal/stage"
	"thaw/internal/storagelifecyclepolicy"
	"thaw/internal/stream"
	"thaw/internal/streamlit"
	"thaw/internal/table"
	"thaw/internal/tag"
	"thaw/internal/udf"
	"thaw/internal/view"
)

// BuildCreateSecretSql returns the SQL for creating a secret.
func (s *DDLService) BuildCreateSecretSql(database, schema string, cfg secret.SecretConfig) (string, error) {
	return secret.BuildCreateSecretSql(database, schema, cfg)
}

// BuildModifySecretSql returns one or more SQL statements for modifying a secret.
func (s *DDLService) BuildModifySecretSql(database, schema, name string, cfg secret.SecretConfig, originalComment string) ([]string, error) {
	return secret.BuildModifySecretSql(database, schema, name, cfg, originalComment)
}

// BuildCreateGitRepositorySql returns the SQL for creating a GIT REPOSITORY object.
func (s *DDLService) BuildCreateGitRepositorySql(database, schema string, cfg snowgitrepo.GitRepositoryConfig) (string, error) {
	return snowgitrepo.BuildCreateGitRepositorySql(database, schema, cfg)
}

// BuildModifyGitRepositorySql returns one or more ALTER GIT REPOSITORY statements.
func (s *DDLService) BuildModifyGitRepositorySql(database, schema, name string, cfg snowgitrepo.GitRepositoryConfig, originalComment, originalIntegration, originalCredentials string) ([]string, error) {
	return snowgitrepo.BuildModifyGitRepositorySql(database, schema, name, cfg, originalComment, originalIntegration, originalCredentials)
}

// BuildCreateDbtProjectSql returns the SQL for creating a DBT PROJECT object.
func (s *DDLService) BuildCreateDbtProjectSql(database, schema string, cfg dbtproject.CreateConfig) (string, error) {
	return dbtproject.BuildCreateDbtProjectSql(database, schema, cfg)
}

// BuildAlterDbtProjectSetSql returns one or more ALTER DBT PROJECT SET/UNSET statements.
func (s *DDLService) BuildAlterDbtProjectSetSql(database, schema, name string, cfg dbtproject.AlterSetConfig, origComment, origDbtVersion, origDefaultTarget string, origIntegrations []string) ([]string, error) {
	return dbtproject.BuildAlterDbtProjectSetSql(database, schema, name, cfg, origComment, origDbtVersion, origDefaultTarget, origIntegrations)
}

// BuildExecuteDbtProjectSql returns the SQL for executing a DBT PROJECT.
func (s *DDLService) BuildExecuteDbtProjectSql(database, schema, name string, cfg dbtproject.ExecuteConfig) (string, error) {
	return dbtproject.BuildExecuteDbtProjectSql(database, schema, name, cfg)
}

// BuildAddDbtProjectVersionSql returns the SQL for adding a version to a DBT PROJECT.
func (s *DDLService) BuildAddDbtProjectVersionSql(database, schema, name, versionAlias, sourceLocation string) (string, error) {
	return dbtproject.BuildAddVersionSql(database, schema, name, versionAlias, sourceLocation)
}

// BuildAddColumnSql returns the SQL for an ALTER TABLE ... ADD COLUMN statement.
func (s *DDLService) BuildAddColumnSql(database, schema, table string, cfg column.AddColumnConfig) (string, error) {
	return column.BuildAddColumnSql(database, schema, table, cfg)
}

// BuildDropColumnSql returns the SQL for an ALTER TABLE ... DROP COLUMN statement.
func (s *DDLService) BuildDropColumnSql(database, schema, table, col string) string {
	return column.BuildDropColumnSql(database, schema, table, col)
}

// BuildInsertRowsSql returns the SQL for an INSERT INTO ... VALUES statement
// that inserts one or more rows built from the per-column form values.
func (s *DDLService) BuildInsertRowsSql(database, schema, tableName string, cfg table.InsertRowsConfig) (string, error) {
	return table.BuildInsertRowsSql(database, schema, tableName, cfg)
}

// BuildRenameColumnSql returns the SQL for an ALTER TABLE ... RENAME COLUMN statement.
func (s *DDLService) BuildRenameColumnSql(database, schema, table, oldName, newName string, caseSensitive bool) string {
	return column.BuildRenameColumnSql(database, schema, table, oldName, newName, caseSensitive)
}

// BuildSetColumnNotNullSql returns the SQL for setting a column NOT NULL.
func (s *DDLService) BuildSetColumnNotNullSql(database, schema, table, col string) string {
	return column.BuildSetNotNullSql(database, schema, table, col)
}

// BuildDropColumnNotNullSql returns the SQL for dropping a column's NOT NULL constraint.
func (s *DDLService) BuildDropColumnNotNullSql(database, schema, table, col string) string {
	return column.BuildDropNotNullSql(database, schema, table, col)
}

// BuildSetColumnCommentSql returns the SQL for setting (or UNSETting) a column comment.
func (s *DDLService) BuildSetColumnCommentSql(database, schema, table, col, comment string) string {
	return column.BuildSetColumnCommentSql(database, schema, table, col, comment)
}

// BuildChangeColumnTypeSql returns the SQL for an ALTER COLUMN ... SET DATA TYPE statement.
func (s *DDLService) BuildChangeColumnTypeSql(database, schema, table, col, dataType string) string {
	return column.BuildChangeDataTypeSql(database, schema, table, col, dataType)
}

// BuildSetColumnDefaultSql returns the SQL for an ALTER COLUMN ... SET DEFAULT statement.
func (s *DDLService) BuildSetColumnDefaultSql(database, schema, table, col, expr string) string {
	return column.BuildSetColumnDefaultSql(database, schema, table, col, expr)
}

// BuildDropColumnDefaultSql returns the SQL for an ALTER COLUMN ... DROP DEFAULT statement.
func (s *DDLService) BuildDropColumnDefaultSql(database, schema, table, col string) string {
	return column.BuildDropColumnDefaultSql(database, schema, table, col)
}

// BuildSetColumnMaskingPolicySql returns the SQL for an ALTER COLUMN ... SET MASKING POLICY statement.
func (s *DDLService) BuildSetColumnMaskingPolicySql(database, schema, table, col, policyDb, policySchema, policyName string) string {
	return column.BuildSetColumnMaskingPolicySql(database, schema, table, col, policyDb, policySchema, policyName)
}

// BuildUnsetColumnMaskingPolicySql returns the SQL for an ALTER COLUMN ... UNSET MASKING POLICY statement.
func (s *DDLService) BuildUnsetColumnMaskingPolicySql(database, schema, table, col string) string {
	return column.BuildUnsetColumnMaskingPolicySql(database, schema, table, col)
}

// BuildCreatePipeSql returns the SQL for creating a Snowflake PIPE.
func (s *DDLService) BuildCreatePipeSql(database, schema string, cfg pipe.PipeConfig) (string, error) {
	return pipe.BuildCreatePipeSql(database, schema, cfg)
}

// BuildRefreshPipeSql returns the SQL for an ALTER PIPE ... REFRESH statement.
func (s *DDLService) BuildRefreshPipeSql(database, schema, name string, cfg pipe.RefreshPipeConfig) (string, error) {
	return pipe.BuildRefreshPipeSql(database, schema, name, cfg)
}

// BuildCreateDynamicTableSql returns the SQL for creating a Snowflake DYNAMIC TABLE.
func (s *DDLService) BuildCreateDynamicTableSql(database, schema string, cfg dynamictable.DynamicTableConfig) (string, error) {
	return dynamictable.BuildCreateDynamicTableSql(database, schema, cfg)
}

// BuildCreateExternalTableSql returns the SQL for creating a Snowflake EXTERNAL TABLE.
func (s *DDLService) BuildCreateExternalTableSql(database, schema string, cfg externaltable.ExternalTableConfig) (string, error) {
	return externaltable.BuildCreateExternalTableSql(database, schema, cfg)
}

// BuildCreateIcebergTableSql returns the SQL for creating a Snowflake ICEBERG TABLE.
func (s *DDLService) BuildCreateIcebergTableSql(database, schema string, cfg icebergtable.IcebergTableConfig) (string, error) {
	return icebergtable.BuildCreateIcebergTableSql(database, schema, cfg)
}

// BuildCreateEventTableSql returns the SQL for creating a Snowflake EVENT TABLE.
func (s *DDLService) BuildCreateEventTableSql(database, schema string, cfg eventtable.EventTableConfig) (string, error) {
	return eventtable.BuildCreateEventTableSql(database, schema, cfg)
}

// BuildCreateExternalFunctionSql returns the SQL for creating a Snowflake
// EXTERNAL FUNCTION.
func (s *DDLService) BuildCreateExternalFunctionSql(database, schema string, cfg externalfunction.ExternalFunctionConfig) (string, error) {
	return externalfunction.BuildCreateExternalFunctionSql(database, schema, cfg)
}

// BuildCreateDataMetricFunctionSql returns the SQL for creating a Snowflake DATA
// METRIC FUNCTION.
func (s *DDLService) BuildCreateDataMetricFunctionSql(database, schema string, cfg datametricfunction.DataMetricFunctionConfig) (string, error) {
	return datametricfunction.BuildCreateDataMetricFunctionSql(database, schema, cfg)
}

// BuildCreateHybridTableSql returns the SQL for creating a Snowflake HYBRID TABLE.
func (s *DDLService) BuildCreateHybridTableSql(database, schema string, cfg hybridtable.HybridTableConfig) (string, error) {
	return hybridtable.BuildCreateHybridTableSql(database, schema, cfg)
}

// BuildCreateMaterializedViewSql returns the SQL for creating a Snowflake MATERIALIZED VIEW.
func (s *DDLService) BuildCreateMaterializedViewSql(database, schema string, cfg materializedview.MaterializedViewConfig) (string, error) {
	return materializedview.BuildCreateMaterializedViewSql(database, schema, cfg)
}

// BuildCreateAlertSql returns the SQL for creating a Snowflake ALERT.
func (s *DDLService) BuildCreateAlertSql(database, schema string, cfg alert.AlertConfig) (string, error) {
	return alert.BuildCreateAlertSql(database, schema, cfg)
}

// BuildCreateTagSql returns the SQL for creating a Snowflake TAG.
func (s *DDLService) BuildCreateTagSql(database, schema string, cfg tag.TagConfig) (string, error) {
	return tag.BuildCreateTagSql(database, schema, cfg)
}

// BuildCreateAggregationPolicySql returns the SQL for creating a Snowflake AGGREGATION POLICY.
func (s *DDLService) BuildCreateAggregationPolicySql(database, schema string, cfg aggregationpolicy.AggregationPolicyConfig) (string, error) {
	return aggregationpolicy.BuildCreateAggregationPolicySql(database, schema, cfg)
}

// BuildCreateAuthenticationPolicySql returns the SQL for creating a Snowflake AUTHENTICATION POLICY.
func (s *DDLService) BuildCreateAuthenticationPolicySql(database, schema string, cfg authenticationpolicy.AuthenticationPolicyConfig) (string, error) {
	return authenticationpolicy.BuildCreateAuthenticationPolicySql(database, schema, cfg)
}

// BuildCreateProjectionPolicySql returns the SQL for creating a Snowflake PROJECTION POLICY.
func (s *DDLService) BuildCreateProjectionPolicySql(database, schema string, cfg projectionpolicy.ProjectionPolicyConfig) (string, error) {
	return projectionpolicy.BuildCreateProjectionPolicySql(database, schema, cfg)
}

// BuildCreatePackagesPolicySql returns the SQL for creating a Snowflake PACKAGES POLICY.
func (s *DDLService) BuildCreatePackagesPolicySql(database, schema string, cfg packagespolicy.PackagesPolicyConfig) (string, error) {
	return packagespolicy.BuildCreatePackagesPolicySql(database, schema, cfg)
}

// BuildCreateMaskingPolicySql returns the SQL for creating a Snowflake MASKING POLICY.
func (s *DDLService) BuildCreateMaskingPolicySql(database, schema string, cfg maskingpolicy.MaskingPolicyConfig) (string, error) {
	return maskingpolicy.BuildCreateMaskingPolicySql(database, schema, cfg)
}

// BuildCreateRowAccessPolicySql returns the SQL for creating a Snowflake ROW ACCESS POLICY.
func (s *DDLService) BuildCreateRowAccessPolicySql(database, schema string, cfg rowaccesspolicy.RowAccessPolicyConfig) (string, error) {
	return rowaccesspolicy.BuildCreateRowAccessPolicySql(database, schema, cfg)
}

// BuildCreateJoinPolicySql returns the SQL for creating a Snowflake JOIN POLICY.
func (s *DDLService) BuildCreateJoinPolicySql(database, schema string, cfg joinpolicy.JoinPolicyConfig) (string, error) {
	return joinpolicy.BuildCreateJoinPolicySql(database, schema, cfg)
}

// BuildCreatePrivacyPolicySql returns the SQL for creating a Snowflake PRIVACY POLICY.
func (s *DDLService) BuildCreatePrivacyPolicySql(database, schema string, cfg privacypolicy.PrivacyPolicyConfig) (string, error) {
	return privacypolicy.BuildCreatePrivacyPolicySql(database, schema, cfg)
}

// BuildCreateStorageLifecyclePolicySql returns the SQL for creating a Snowflake STORAGE LIFECYCLE POLICY.
func (s *DDLService) BuildCreateStorageLifecyclePolicySql(database, schema string, cfg storagelifecyclepolicy.StorageLifecyclePolicyConfig) (string, error) {
	return storagelifecyclepolicy.BuildCreateStorageLifecyclePolicySql(database, schema, cfg)
}

// BuildCreatePasswordPolicySql returns the SQL for creating a Snowflake PASSWORD POLICY.
func (s *DDLService) BuildCreatePasswordPolicySql(database, schema string, cfg passwordpolicy.PasswordPolicyConfig) (string, error) {
	return passwordpolicy.BuildCreatePasswordPolicySql(database, schema, cfg)
}

// BuildCreateSessionPolicySql returns the SQL for creating a Snowflake SESSION POLICY.
func (s *DDLService) BuildCreateSessionPolicySql(database, schema string, cfg sessionpolicy.SessionPolicyConfig) (string, error) {
	return sessionpolicy.BuildCreateSessionPolicySql(database, schema, cfg)
}

// BuildCreateNetworkRuleSql returns the SQL for creating a Snowflake NETWORK RULE.
func (s *DDLService) BuildCreateNetworkRuleSql(database, schema string, cfg networkrule.NetworkRuleConfig) (string, error) {
	return networkrule.BuildCreateNetworkRuleSql(database, schema, cfg)
}

// BuildCreateImageRepositorySql returns the SQL for creating a Snowflake IMAGE REPOSITORY.
func (s *DDLService) BuildCreateImageRepositorySql(database, schema string, cfg imagerepository.ImageRepositoryConfig) (string, error) {
	return imagerepository.BuildCreateImageRepositorySql(database, schema, cfg)
}

// BuildCreateModelSql returns the SQL for creating a Snowflake MODEL.
func (s *DDLService) BuildCreateModelSql(database, schema string, cfg model.ModelConfig) (string, error) {
	return model.BuildCreateModelSql(database, schema, cfg)
}

// BuildCreateDatasetSql returns the SQL for creating a Snowflake DATASET.
func (s *DDLService) BuildCreateDatasetSql(database, schema string, cfg dataset.DatasetConfig) (string, error) {
	return dataset.BuildCreateDatasetSql(database, schema, cfg)
}

// BuildCreateSnapshotSql returns the SQL for creating a Snowpark Container
// Services volume SNAPSHOT.
func (s *DDLService) BuildCreateSnapshotSql(database, schema string, cfg snapshot.SnapshotConfig) (string, error) {
	return snapshot.BuildCreateSnapshotSql(database, schema, cfg)
}

// BuildCreateGatewaySql returns the SQL for creating a Snowflake GATEWAY.
func (s *DDLService) BuildCreateGatewaySql(database, schema string, cfg gateway.GatewayConfig) (string, error) {
	return gateway.BuildCreateGatewaySql(database, schema, cfg)
}

// BuildCreateContactSql returns the SQL for creating a Snowflake CONTACT.
func (s *DDLService) BuildCreateContactSql(database, schema string, cfg contact.ContactConfig) (string, error) {
	return contact.BuildCreateContactSql(database, schema, cfg)
}

// FormatContactUsers renders the parenthesised, single-quoted USERS value list
// `('u1', 'u2')` for a contact, exposed so the properties panel can build the
// SET USERS clause without duplicating the quoting rules.
func (s *DDLService) FormatContactUsers(users []string) string {
	return contact.FormatContactUsers(users)
}

// BuildCreateModelMonitorSql returns the SQL for creating a Snowflake MODEL
// MONITOR.
func (s *DDLService) BuildCreateModelMonitorSql(database, schema string, cfg modelmonitor.ModelMonitorConfig) (string, error) {
	return modelmonitor.BuildCreateModelMonitorSql(database, schema, cfg)
}

// BuildCreateAgentSql returns the SQL for creating a Snowflake AGENT (Cortex AI).
func (s *DDLService) BuildCreateAgentSql(database, schema string, cfg agent.AgentConfig) (string, error) {
	return agent.BuildCreateAgentSql(database, schema, cfg)
}

// BuildCreateExternalAgentSql returns the SQL for creating a Snowflake EXTERNAL AGENT.
func (s *DDLService) BuildCreateExternalAgentSql(database, schema string, cfg externalagent.ExternalAgentConfig) (string, error) {
	return externalagent.BuildCreateExternalAgentSql(database, schema, cfg)
}

// BuildCreateMCPServerSql returns the SQL for creating a Snowflake MCP SERVER.
func (s *DDLService) BuildCreateMCPServerSql(database, schema string, cfg mcpserver.MCPServerConfig) (string, error) {
	return mcpserver.BuildCreateMCPServerSql(database, schema, cfg)
}

// BuildCreateSemanticViewSql returns the SQL for creating a Snowflake SEMANTIC
// VIEW.
func (s *DDLService) BuildCreateSemanticViewSql(database, schema string, cfg semanticview.SemanticViewConfig) (string, error) {
	return semanticview.BuildCreateSemanticViewSql(database, schema, cfg)
}

// BuildAddSemanticViewMaterializationSql returns the SQL for an
// ALTER SEMANTIC VIEW ... ADD MATERIALIZATION statement, used by the
// Properties modal's Add materialization form.
func (s *DDLService) BuildAddSemanticViewMaterializationSql(database, schema, name string, cfg semanticview.MaterializationConfig) (string, error) {
	return semanticview.BuildAddMaterializationSql(database, schema, name, cfg)
}

// BuildCreateCortexSearchServiceSql returns the SQL for creating a Snowflake
// CORTEX SEARCH SERVICE.
func (s *DDLService) BuildCreateCortexSearchServiceSql(database, schema string, cfg cortexsearchservice.CortexSearchServiceConfig) (string, error) {
	return cortexsearchservice.BuildCreateCortexSearchServiceSql(database, schema, cfg)
}

// BuildCreateComputePoolSql returns the SQL for creating a Snowflake COMPUTE
// POOL (SPCS).
func (s *DDLService) BuildCreateComputePoolSql(cfg computepool.ComputePoolConfig) (string, error) {
	return computepool.BuildCreateComputePoolSql(cfg)
}

// BuildCreateServiceSql returns the SQL for creating a Snowflake SERVICE (SPCS).
func (s *DDLService) BuildCreateServiceSql(database, schema string, cfg service.ServiceConfig) (string, error) {
	return service.BuildCreateServiceSql(database, schema, cfg)
}

// BuildExecuteJobServiceSql returns the SQL for EXECUTE JOB SERVICE (SPCS).
func (s *DDLService) BuildExecuteJobServiceSql(cfg service.JobServiceConfig) (string, error) {
	return service.BuildExecuteJobServiceSql(cfg)
}

// BuildExecuteInferenceJobServiceSql returns the SQL for EXECUTE INFERENCE JOB SERVICE.
func (s *DDLService) BuildExecuteInferenceJobServiceSql(cfg service.InferenceJobConfig) (string, error) {
	return service.BuildExecuteInferenceJobServiceSql(cfg)
}

// BuildCreateStreamlitSql returns the SQL for creating a Snowflake STREAMLIT app.
func (s *DDLService) BuildCreateStreamlitSql(database, schema string, cfg streamlit.StreamlitConfig) (string, error) {
	return streamlit.BuildCreateStreamlitSql(database, schema, cfg)
}

// BuildCreateNotebookSql returns the SQL for creating a Snowflake NOTEBOOK.
func (s *DDLService) BuildCreateNotebookSql(database, schema string, cfg notebook.NotebookConfig) (string, error) {
	return notebook.BuildCreateNotebookSql(database, schema, cfg)
}

// BuildCreateStageSql returns the CREATE STAGE SQL statement.
func (s *DDLService) BuildCreateStageSql(cfg stage.StageConfig) string {
	return stage.BuildCreateStageSql(cfg)
}

// BuildAlterStageSql returns the ALTER STAGE SQL statement.
func (s *DDLService) BuildAlterStageSql(cfg stage.AlterStageConfig) string {
	return stage.BuildAlterStageSql(cfg)
}

// BuildCreateFileFormatSql returns the CREATE FILE FORMAT SQL statement for the
// given configuration. Only parameters that differ from Snowflake's defaults are
// included, keeping the output concise.
func (s *DDLService) BuildCreateFileFormatSql(database, schema string, cfg fileformat.FileFormatConfig) string {
	return fileformat.BuildCreateFileFormatSql(database, schema, cfg)
}

// BuildCreateViewSql returns the SQL for creating a Snowflake VIEW.
func (s *DDLService) BuildCreateViewSql(database, schema string, cfg view.ViewConfig) (string, error) {
	return view.BuildCreateViewSql(database, schema, cfg)
}

// BuildCreateSequenceSql returns the SQL for creating a Snowflake SEQUENCE.
func (s *DDLService) BuildCreateSequenceSql(database, schema string, cfg sequence.SequenceConfig) (string, error) {
	return sequence.BuildCreateSequenceSql(database, schema, cfg)
}

// BuildCreateStreamSql returns the SQL for creating a Snowflake STREAM.
func (s *DDLService) BuildCreateStreamSql(database, schema string, cfg stream.StreamConfig) (string, error) {
	return stream.BuildCreateStreamSql(database, schema, cfg)
}

// BuildCreateFunctionSql returns the SQL for creating a Snowflake user-defined FUNCTION.
func (s *DDLService) BuildCreateFunctionSql(database, schema string, cfg udf.FunctionConfig) (string, error) {
	return udf.BuildCreateFunctionSql(database, schema, cfg)
}

// BuildCreateProcedureSql returns the SQL for creating a Snowflake stored PROCEDURE.
func (s *DDLService) BuildCreateProcedureSql(database, schema string, cfg procedure.ProcedureConfig) (string, error) {
	return procedure.BuildCreateProcedureSql(database, schema, cfg)
}

// BuildCallStatement constructs a CALL SQL statement for a stored procedure.
func (s *DDLService) BuildCallStatement(db, schema, name string, args []procedure.Argument) string {
	return procedure.BuildCallStatement(db, schema, name, args)
}

// BuildFunctionSelectStatement constructs a SELECT SQL statement for a user-defined function.
func (s *DDLService) BuildFunctionSelectStatement(db, schema, name string, args []procedure.Argument, isTableFunction bool) string {
	return procedure.BuildFunctionSelectStatement(db, schema, name, args, isTableFunction)
}

// IsBoolean reports whether the given Snowflake data type is a boolean.
func (s *DDLService) IsBoolean(dataType string) bool {
	return snowflake.IsBoolean(dataType)
}

// IsNumeric reports whether the given Snowflake data type is a numeric type.
func (s *DDLService) IsNumeric(dataType string) bool {
	return snowflake.IsNumeric(dataType)
}

// NeedsQuotes reports whether a value of the given data type should be quoted in SQL.
func (s *DDLService) NeedsQuotes(dataType string) bool {
	return snowflake.NeedsQuotes(dataType)
}

// GetCollations returns the curated list of Snowflake collation specifications
// for populating the column collation dropdown.
func (s *DDLService) GetCollations() []snowflake.CollationOption {
	return snowflake.Collations()
}

// GetCollationLocales returns the supported collation locales (building blocks
// for assembling a custom collation specification).
func (s *DDLService) GetCollationLocales() []snowflake.CollationLocale {
	return snowflake.CollationLocales()
}

// GetCollationSpecifiers returns the supported collation specifiers (case,
// accent, punctuation, etc.) for assembling a custom collation specification.
func (s *DDLService) GetCollationSpecifiers() []snowflake.CollationSpecifier {
	return snowflake.CollationSpecifiers()
}

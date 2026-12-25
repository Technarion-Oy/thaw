# internal/externalvolume

> SQL builders and result parsers for Snowflake `EXTERNAL VOLUME` objects.

## Responsibility

Provides pure DDL builders (`CREATE`, `ALTER`, `DROP`, `UNDROP`, `DESCRIBE`, `SYSTEM$VERIFY_EXTERNAL_VOLUME`) and query-result parsers for Snowflake External Volumes (`SHOW EXTERNAL VOLUMES`, `DESCRIBE EXTERNAL VOLUME`, and `SYSTEM$VERIFY_EXTERNAL_VOLUME`). All SQL generation and JSON parsing live here so `internal/app/externalvolume.go` stays a thin delegator and every builder/parser is unit-tested without a live Snowflake connection.

## Supported Providers

`STORAGE_LOCATIONS` supports all documented `STORAGE_PROVIDER` values:
- `S3`, `S3GOV`, `S3CHINA` — `STORAGE_AWS_ROLE_ARN`, optional `STORAGE_AWS_ACCESS_POINT_ARN`, `STORAGE_AWS_EXTERNAL_ID`, `ENCRYPTION` (`NONE`, `AWS_SSE_S3`, `AWS_SSE_KMS` + `KMS_KEY_ID`), `USE_PRIVATELINK_ENDPOINT`
- `S3COMPAT` — `STORAGE_ENDPOINT`, `CREDENTIALS = (AWS_KEY_ID = ... AWS_SECRET_KEY = ...)`
- `GCS` — `ENCRYPTION` (`NONE`, `GCS_SSE_KMS` + `KMS_KEY_ID`)
- `AZURE` — `AZURE_TENANT_ID`, optional `USE_PRIVATELINK_ENDPOINT`

## Key Functions

- `BuildCreateSQL`, `BuildAlterPropertySQL`, `BuildAddStorageLocationSQL`, `BuildRemoveStorageLocationSQL`, `BuildDropSQL`, `BuildUndropSQL`, `BuildDescribeSQL`, `BuildVerifySQL`
- `ParseShowResult`, `ParseDescribeResult`, `ParseVerifyResult`
- Live helpers: `List`, `Describe`, `Create`, `AlterProperty`, `AddStorageLocation`, `RemoveStorageLocation`, `Verify`, `Drop`, `Undrop`

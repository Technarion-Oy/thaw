# internal/provisionedthroughput

> Snowflake Cortex AI Provisioned Throughput domain package (`SHOW` / `DESCRIBE` / `CREATE [OR REPLACE]` / `DROP PROVISIONED THROUGHPUT`).

## Responsibility

Owns SQL generation, `SHOW` / `DESCRIBE` result parsing, and live execution for Cortex AI Provisioned Throughput reservations.

## Files

| File | Purpose |
|---|---|
| `doc.go` | Package doc and `// thaw:domain: Object Browser & Administration` annotation. |
| `provisionedthroughput.go` | `ProvisionedThroughputRow`, `CreateParams`, pure `Build*SQL` builders, parsers, and live execution wrappers. |
| `provisionedthroughput_test.go` | Unit tests validating generated SQL against `internal/sqlgrammar` and testing `SHOW` result parsing. |

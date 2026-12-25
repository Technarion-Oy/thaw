# internal/provisionedthroughput

> Snowflake Cortex AI Provisioned Throughput domain package (`DESCRIBE` / `CREATE [OR REPLACE]` / `DROP PROVISIONED THROUGHPUT`).

## Responsibility

Owns SQL generation, `DESCRIBE` result parsing, and live execution for Cortex AI Provisioned Throughput reservations. Snowflake does not provide a `SHOW PROVISIONED THROUGHPUT` command, so discovery is name-based rather than `SHOW`-backed.

## Files

| File | Purpose |
|---|---|
| `doc.go` | Package doc and `// thaw:domain: Object Browser & Administration` annotation. |
| `provisionedthroughput.go` | `CreateParams`, pure `Build*SQL` builders (supporting 1-to-3 part names), `ParseDescribeResult`, and live execution wrappers. |
| `provisionedthroughput_test.go` | Unit tests validating generated SQL against `internal/sqlgrammar` and testing `DESCRIBE` result parsing. |

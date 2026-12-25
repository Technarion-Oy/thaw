# internal/replicationgroup

> SQL builders, SHOW parsers, and execution helpers for Snowflake account-level Replication Groups.

## Responsibility

Implements pure DDL builders, result parsers, and live Snowflake helpers for managing Replication Groups (`SHOW REPLICATION GROUPS`, `SHOW DATABASES / SHARES IN REPLICATION GROUP`, `CREATE REPLICATION GROUP` primary and `AS REPLICA OF` secondary, `ALTER REPLICATION GROUP` for object lists, allowed accounts, schedule, `ERROR_INTEGRATION`, `COMMENT`, `RENAME TO`, `REFRESH`, `SUSPEND [IMMEDIATE]`, `RESUME`, and `DROP REPLICATION GROUP`).

Note: `SHOW REPLICATION GROUPS` in Snowflake returns both `REPLICATION` and `FAILOVER` groups; `ParseShowResult` filters out `FAILOVER` rows (which are managed by `internal/failovergroup` and cannot be altered via `ALTER REPLICATION GROUP`).

## Key files

- `doc.go` — package doc comment and `// thaw:domain: Object Browser & Administration`.
- `replicationgroup.go` — `ReplicationGroupRow`, `CreateParams`, `AlterSetParams`, `ObjectsResult`, pure `Build*SQL` builders, `ParseShowResult` / `ParseNameListResult`, and live helpers.
- `replicationgroup_test.go` — unit tests covering builders, error paths, SHOW parsing (including `FAILOVER` filtering), and `internal/sqlgrammar` validation.

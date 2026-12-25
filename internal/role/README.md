# internal/role

> SQL builders for Snowflake `ROLE` lifecycle operations.

## Responsibility

Provides pure DDL builders and live execution helpers for `CREATE ROLE`, `ALTER ROLE ... SET/UNSET COMMENT`, `ALTER ROLE ... RENAME TO`, and `DROP ROLE`. Tag mutations use the shared `useObjectTags` + `AccountService.AlterRole` path.

## Key Functions

- `BuildCreateSQL`, `BuildAlterCommentSQL`, `BuildRenameSQL`, `BuildDropSQL`
- Live helpers: `Create`, `AlterComment`, `Rename`, `Drop`

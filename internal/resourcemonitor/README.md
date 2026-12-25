# internal/resourcemonitor

> SQL builders and result parsers for Snowflake `RESOURCE MONITOR` objects.

## Responsibility

Provides pure DDL builders (`CREATE`, `ALTER`, `DROP`) and `SHOW RESOURCE MONITORS` result parsing (including parsing `notify_at`, `suspend_at`, and `suspend_immediate_at` trigger columns into structured `[]Trigger` items).

## Key Functions

- `BuildCreateSQL`, `BuildAlterSQL`, `BuildDropSQL`
- `ParseShowResult`, `ParseTriggersFromRow`
- Live helpers: `List`, `Create`, `Alter`, `Drop`

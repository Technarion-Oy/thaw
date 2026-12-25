# internal/listing

> Snowflake Listings domain package: provider listings (`SHOW LISTINGS`) and consumer/marketplace listings (`SHOW AVAILABLE LISTINGS`).

## Responsibility

Owns SQL generation, `SHOW` / `DESCRIBE` result parsing, and live DDL execution for Snowflake Listings (`SHOW [AVAILABLE] LISTINGS`, `DESCRIBE [AVAILABLE] LISTING`, `CREATE EXTERNAL LISTING`, `ALTER LISTING` publish/unpublish/review/rename/comment/manifest update, and `DROP LISTING`).

## Files

| File | Purpose |
|---|---|
| `doc.go` | Package doc and `// thaw:domain: Object Browser & Administration` annotation. |
| `listing.go` | `ListingRow`, `AvailableListingRow`, `ListingDetail`, `CreateParams`, `AlterManifestParams`, pure `Build*SQL` builders, parsers, and live execution wrappers. |
| `listing_test.go` | Unit tests validating generated SQL against `internal/sqlgrammar` and testing `SHOW` / `DESCRIBE` parsers. |

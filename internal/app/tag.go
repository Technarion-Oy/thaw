// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"strings"

	"thaw/internal/apperrors"
	"thaw/internal/snowflake"
	"thaw/internal/tag"
)

// PolicyService exposes Snowflake governance policy and tag management IPC
// (tags, masking, row-access, aggregation, projection, join, privacy, storage
// lifecycle, password, session, authentication, and packages policies) as a
// Wails-bound service.
type PolicyService struct {
	app *App
}

// NewPolicyService creates a PolicyService backed by app.
func NewPolicyService(app *App) *PolicyService {
	return &PolicyService{app: app}
}

// maxTagReferenceRows caps the account-wide TAG_REFERENCES scan used by the
// centralized Tag Management view. ACCOUNT_USAGE.TAG_REFERENCES can hold a very
// large number of rows; the cap keeps the read bounded and the result is
// filtered client-side.
const maxTagReferenceRows = 10000

// AlterTag runs an ALTER TAG statement for the given tag. clause is everything
// that follows the tag name, e.g. "RENAME TO <new>", "SET COMMENT = '...'",
// "UNSET COMMENT", "ADD ALLOWED_VALUES 'a', 'b'", "DROP ALLOWED_VALUES 'a'",
// "UNSET ALLOWED_VALUES", "SET MASKING POLICY <policy>", or "UNSET MASKING
// POLICY <policy>". The caller is responsible for correct SQL quoting inside the
// clause; this method only double-quotes the tag identifier.
func (s *PolicyService) AlterTag(database, schema, name, clause string) error {
	return s.app.alterObject("TAG", database, schema, name, clause)
}

// GetTagReferences returns the objects and columns to which the given tag is
// currently applied, by querying SNOWFLAKE.ACCOUNT_USAGE.TAG_REFERENCES. The
// view requires governance privileges (e.g. the ACCOUNTADMIN role or a grant on
// the SNOWFLAKE database) and has propagation latency, so newly-applied tags may
// not appear immediately. Rows with a non-null OBJECT_DELETED are excluded so
// only live references are returned.
func (s *PolicyService) GetTagReferences(database, schema, name string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	query := fmt.Sprintf(
		"SELECT OBJECT_DATABASE, OBJECT_SCHEMA, OBJECT_NAME, COLUMN_NAME, DOMAIN, TAG_VALUE "+
			"FROM SNOWFLAKE.ACCOUNT_USAGE.TAG_REFERENCES "+
			"WHERE TAG_DATABASE = '%s' AND TAG_SCHEMA = '%s' AND TAG_NAME = '%s' AND OBJECT_DELETED IS NULL "+
			"ORDER BY OBJECT_DATABASE, OBJECT_SCHEMA, OBJECT_NAME, COLUMN_NAME",
		snowflake.EscapeTextLit(database), snowflake.EscapeTextLit(schema), snowflake.EscapeTextLit(name))
	return client.QuerySingle(s.app.fctx(FeatureTags), query)
}

// ListAccountTags returns the tag catalog for the whole account via SHOW TAGS IN
// ACCOUNT — every tag with its database, schema, owner, comment, and allowed
// values. It backs the catalog tab of the centralized Tag Management view.
// SHOW TAGS requires privileges on the tags (or a role that owns/has access to
// them); accounts without governance access may see only a subset.
func (s *PolicyService) ListAccountTags() (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return client.QuerySingle(s.app.fctx(FeatureTags), "SHOW TAGS IN ACCOUNT")
}

// GetAllTagReferences returns every live tag application across the account by
// scanning SNOWFLAKE.ACCOUNT_USAGE.TAG_REFERENCES (tag name/value alongside the
// tagged object's database/schema/name, column, and domain). It backs the
// references browser of the centralized Tag Management view, which applies tag /
// value / database / schema / domain filters client-side. The view requires
// governance privileges and has propagation latency, so very recent changes may
// be missing. The scan is capped at maxTagReferenceRows; QueryResult.Truncated
// reflects whether more references exist than were returned.
//
// The query asks for one row beyond the cap (LIMIT maxTagReferenceRows+1): if
// that extra row comes back, the result is trimmed to the cap and marked
// Truncated. This is needed because QueryResult.Truncated is only set by the
// driver's own row-scan limit (maxQueryRows, far above this cap), so the
// server-side LIMIT alone would never flag truncation.
func (s *PolicyService) GetAllTagReferences() (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	query := fmt.Sprintf(
		"SELECT TAG_DATABASE, TAG_SCHEMA, TAG_NAME, TAG_VALUE, "+
			"OBJECT_DATABASE, OBJECT_SCHEMA, OBJECT_NAME, COLUMN_NAME, DOMAIN "+
			"FROM SNOWFLAKE.ACCOUNT_USAGE.TAG_REFERENCES "+
			"WHERE OBJECT_DELETED IS NULL "+
			"ORDER BY TAG_NAME, OBJECT_DATABASE, OBJECT_SCHEMA, OBJECT_NAME, COLUMN_NAME "+
			"LIMIT %d",
		maxTagReferenceRows+1)
	res, err := client.QuerySingle(s.app.fctx(FeatureTags), query)
	if err != nil {
		return nil, err
	}
	if res != nil && len(res.Rows) > maxTagReferenceRows {
		res.Rows = res.Rows[:maxTagReferenceRows]
		res.Truncated = true
	}
	return res, nil
}

// SetObjectTag applies (or retags, with a new value) the tag identified by
// tagDatabase/tagSchema/tagName on the object described by ref, issuing
// `ALTER <object> SET TAG <tag> = '<value>'`. It backs the apply / change-value
// edit actions of the centralized Tag Management view. ref.Domain selects the
// ALTER object keyword and how the object name is qualified; see
// tag.BuildAlterObjectTagSql.
func (s *PolicyService) SetObjectTag(ref tag.ObjectTagRef, tagDatabase, tagSchema, tagName, value string) error {
	return s.alterObjectTag(ref, tagDatabase, tagSchema, tagName, value, false)
}

// UnsetObjectTag removes the tag identified by tagDatabase/tagSchema/tagName
// from the object described by ref, issuing `ALTER <object> UNSET TAG <tag>`. It
// backs the remove edit action of the centralized Tag Management view.
func (s *PolicyService) UnsetObjectTag(ref tag.ObjectTagRef, tagDatabase, tagSchema, tagName string) error {
	return s.alterObjectTag(ref, tagDatabase, tagSchema, tagName, "", true)
}

// alterObjectTag is the shared body behind SetObjectTag / UnsetObjectTag: it
// builds the fully-qualified tag name, delegates the ALTER statement to
// tag.BuildAlterObjectTagSql, and executes it.
//
// For a column whose parent kind is unknown (the ACCOUNT_USAGE references browser
// reports DOMAIN = COLUMN but not whether the parent is a table or a view), it
// resolves the parent kind from INFORMATION_SCHEMA so a view column emits
// `ALTER VIEW … ALTER COLUMN` rather than a rejected `ALTER TABLE`. A failed or
// empty lookup leaves ParentKind blank, which the builder treats as TABLE.
func (s *PolicyService) alterObjectTag(ref tag.ObjectTagRef, tagDatabase, tagSchema, tagName, value string, unset bool) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	if strings.EqualFold(strings.TrimSpace(ref.Domain), "COLUMN") && strings.TrimSpace(ref.ParentKind) == "" {
		if t, err := client.GetObjectTableType(s.app.fctx(FeatureTags), ref.Database, ref.Schema, ref.Name); err == nil {
			ref.ParentKind = t
		}
	}
	tagFQN := snowflake.Qualify(tagDatabase, tagSchema, tagName)
	sql, err := tag.BuildAlterObjectTagSql(ref, tagFQN, value, unset)
	if err != nil {
		return err
	}
	_, err = client.Execute(s.app.fctx(FeatureTags), sql)
	return err
}

// GetObjectTagReferences returns the tags currently applied to a single object,
// using the INFORMATION_SCHEMA.TAG_REFERENCES table function. Unlike the
// account-wide ACCOUNT_USAGE.TAG_REFERENCES view (GetTagReferences /
// GetAllTagReferences), this function is per-object and has no propagation
// latency, so it reflects tag changes immediately — it backs the per-object
// "Tag References" view in the object browser. domain is the object's Snowflake
// domain (its SHOW kind, e.g. TABLE, VIEW, STAGE, …). LEVEL distinguishes a tag
// set directly on the object from one inherited from a higher level (the schema,
// database, or account).
//
// args is the comma-separated parameter type list for callable objects
// (procedures and functions, e.g. "NUMBER, VARCHAR"); it is required there
// because the object name must carry the argument signature to resolve the
// overload, and is ignored for every other domain. The object-browser kind is
// folded onto the narrow domain set the table function accepts via
// tagReferenceDomain (e.g. EXTERNAL FUNCTION → FUNCTION, ICEBERG TABLE → TABLE).
// Container domains use fewer name parts — DATABASE is a bare `"db"` and SCHEMA
// is `"db"."schema"` — so the object browser can offer this view on database and
// schema nodes as well as individual objects.
//
// The table function lives in the object database's INFORMATION_SCHEMA and takes
// the object name as a string literal; the fully-qualified, double-quoted name is
// embedded so mixed-case / special-character identifiers resolve correctly.
func (s *PolicyService) GetObjectTagReferences(domain, database, schema, name, args string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	ctx := s.app.fctx(FeatureTags)
	d, callable := tagReferenceDomain(domain)
	// The TAG_REFERENCES table function lives in *some* database's
	// INFORMATION_SCHEMA. Schema-level objects use their own database; account-
	// level objects (WAREHOUSE, ROLE, INTEGRATION, ACCOUNT — like USER) don't live
	// in a database, so any accessible database's INFORMATION_SCHEMA is used to host
	// the call — the account-scoped result is identical regardless. A lookup failure
	// (no accessible database) is surfaced; the caller treats it as "no tags shown".
	infoDB := database
	if accountLevelTagDomain(d) {
		db, err := accountLevelFuncDatabase(ctx, client)
		if err != nil {
			return nil, err
		}
		infoDB = db
	}
	objName := tagReferenceObjectName(d, callable, database, schema, name, args)
	query := fmt.Sprintf(
		"SELECT TAG_DATABASE, TAG_SCHEMA, TAG_NAME, TAG_VALUE, LEVEL "+
			"FROM TABLE(%s.INFORMATION_SCHEMA.TAG_REFERENCES('%s', '%s')) "+
			"ORDER BY TAG_NAME",
		snowflake.QuoteIdent(infoDB),
		snowflake.EscapeTextLit(objName),
		snowflake.EscapeTextLit(d))
	return client.QuerySingle(ctx, query)
}

// accountLevelTagDomain reports whether a TAG_REFERENCES domain names an account-
// level object — one with no database / schema qualification, whose name is a bare
// identifier and whose INFORMATION_SCHEMA host database must be resolved separately.
func accountLevelTagDomain(domain string) bool {
	switch strings.ToUpper(strings.TrimSpace(domain)) {
	case "WAREHOUSE", "ROLE", "USER", "INTEGRATION", "ACCOUNT", "COMPUTE POOL", "NETWORK POLICY",
		"APPLICATION", "APPLICATION PACKAGE", "POSTGRES INSTANCE":
		return true
	default:
		return false
	}
}

// tagReferenceObjectName builds the object-name string literal passed to the
// TAG_REFERENCES table function, given the already-resolved domain and its
// callable flag (from tagReferenceDomain). Container domains carry fewer name
// parts than a regular object: DATABASE is the bare database identifier and
// SCHEMA is `"db"."schema"`. Callable objects (procedures / functions) append
// their argument signature so the overload resolves; every other object is the
// standard three-part `"db"."schema"."name"`.
func tagReferenceObjectName(domain string, callable bool, database, schema, name, args string) string {
	switch domain {
	case "DATABASE":
		return snowflake.QuoteIdent(database)
	case "SCHEMA":
		return snowflake.Qualify(database, schema)
	case "WAREHOUSE", "ROLE", "USER", "INTEGRATION", "ACCOUNT", "COMPUTE POOL", "NETWORK POLICY",
		"APPLICATION", "APPLICATION PACKAGE", "POSTGRES INSTANCE":
		// Account-level objects carry only a bare name — no db / schema parts.
		return snowflake.QuoteIdent(name)
	default:
		fqn := snowflake.Qualify(database, schema, name)
		if callable {
			fqn += "(" + args + ")"
		}
		return fqn
	}
}

// GetColumnTagReferences returns the tags applied to every column of a table or
// view via the INFORMATION_SCHEMA.TAG_REFERENCES_ALL_COLUMNS table function — the
// per-table companion to GetObjectTagReferences for column-level tags. Unlike the
// single-object TAG_REFERENCES function, the ALL_COLUMNS variant has propagation
// latency, so a read immediately after a SET/UNSET may still return stale rows;
// callers that mutate tags should update their view optimistically rather than
// refetch. domain is the parent object's browser kind; tagReferenceDomain folds the
// specialized table / view kinds (DYNAMIC TABLE, ICEBERG TABLE, MATERIALIZED
// VIEW, …) onto the TABLE / VIEW domains the function accepts. One row is
// returned per (column, tag).
func (s *PolicyService) GetColumnTagReferences(domain, database, schema, name string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	fqn := snowflake.Qualify(database, schema, name)
	d, _ := tagReferenceDomain(domain)
	query := fmt.Sprintf(
		"SELECT COLUMN_NAME, TAG_DATABASE, TAG_SCHEMA, TAG_NAME, TAG_VALUE "+
			"FROM TABLE(%s.INFORMATION_SCHEMA.TAG_REFERENCES_ALL_COLUMNS('%s', '%s')) "+
			"ORDER BY COLUMN_NAME, TAG_NAME",
		snowflake.QuoteIdent(database),
		snowflake.EscapeStringLit(fqn),
		snowflake.EscapeStringLit(d))
	return client.QuerySingle(s.app.fctx(FeatureTags), query)
}

// tagReferenceDomain maps an object-browser SHOW kind to the object_domain that
// the INFORMATION_SCHEMA.TAG_REFERENCES / TAG_REFERENCES_ALL_COLUMNS table
// functions accept, which is a narrow set. The specialized table kinds (dynamic,
// iceberg, hybrid, event, external) fold onto TABLE and the materialized view
// onto VIEW, since the table functions don't recognize the SHOW kinds directly;
// the function variants fold onto FUNCTION. callable reports whether the domain
// is a procedure / function whose object name needs an argument signature. Any
// other kind is passed through uppercased.
func tagReferenceDomain(kind string) (domain string, callable bool) {
	switch strings.ToUpper(strings.TrimSpace(kind)) {
	case "TABLE", "DYNAMIC TABLE", "EXTERNAL TABLE", "ICEBERG TABLE", "HYBRID TABLE", "EVENT TABLE":
		return "TABLE", false
	case "VIEW", "MATERIALIZED VIEW":
		return "VIEW", false
	case "FUNCTION", "EXTERNAL FUNCTION", "DATA METRIC FUNCTION":
		return "FUNCTION", true
	case "PROCEDURE":
		return "PROCEDURE", true
	default:
		return strings.ToUpper(strings.TrimSpace(kind)), false
	}
}

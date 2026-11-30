// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"thaw/internal/logger"
	"thaw/internal/objectkind"
)

const (
	// DeepLinkScheme is the custom URI protocol registered by Thaw (`thaw://`).
	DeepLinkScheme = "thaw"

	// DeepLinkRouteObject opens a Snowflake database, schema, or schema-scoped
	// object in the Object Browser / Properties view (read-only navigation).
	DeepLinkRouteObject = "object"

	// DeepLinkRouteQueryHistory opens the Query Activity modal, optionally
	// filtered to a specific Snowflake query ID (read-only lookup).
	DeepLinkRouteQueryHistory = "query-history"

	// maxDeepLinkLen caps raw thaw:// URLs before parsing to prevent oversized
	// untrusted inputs from causing excessive allocations or log spam.
	maxDeepLinkLen = 2048

	// maxDeepLinkIdentLen matches Snowflake's 255-character identifier limit.
	maxDeepLinkIdentLen = 255

	// maxDeepLinkAccountLen caps optional ?account= values.
	maxDeepLinkAccountLen = 255

	// maxDeepLinkRoutineArgsLen caps optional ?args= type signatures on routine
	// deep links (FUNCTION, PROCEDURE, EXTERNAL FUNCTION, DATA METRIC FUNCTION).
	maxDeepLinkRoutineArgsLen = 512

	// maxDeepLinkQueryIDLen caps Snowflake query IDs (canonical UUIDs are 36 chars).
	maxDeepLinkQueryIDLen = 64

	// minDeepLinkQueryIDLen rejects trivially short garbage IDs.
	minDeepLinkQueryIDLen = 8

	// maxPendingDeepLinks caps queued thaw:// actions held before a workspace
	// window mounts and calls ConsumePendingDeepLinks.
	maxPendingDeepLinks = 16
)

// DeepLinkAction is the strictly validated, structured payload emitted on the
// "app:deep-link" Wails event and returned by ConsumePendingDeepLinks.
//
// Security invariant: Deep links are strictly read-only UI navigation targets.
// They NEVER auto-execute SQL, NEVER run DDL/DML, NEVER auto-connect with
// embedded credentials, and NEVER open local filesystem paths.
type DeepLinkAction struct {
	// Route is one of the allow-listed routes: "object" or "query-history".
	Route string `json:"route"`

	// Account is an optional Snowflake account identifier (?account=...). Used
	// solely to warn the user on account mismatch or hint which account to
	// connect to; it never initiates an automatic connection.
	Account string `json:"account,omitempty"`

	// Kind is the canonical uppercase Snowflake object kind for Route=="object"
	// ("DATABASE", "SCHEMA", or an entry in internal/objectkind.Kinds).
	Kind string `json:"kind,omitempty"`

	// Database is the database identifier for Route=="object".
	Database string `json:"database,omitempty"`

	// Schema is the schema identifier for schema and schema-scoped objects.
	Schema string `json:"schema,omitempty"`

	// Name is the object identifier for Route=="object" (equal to Database for
	// DATABASE links and equal to Schema for SCHEMA links).
	Name string `json:"name,omitempty"`

	// Args is the optional validated parameter type list for routine kinds
	// (e.g. "NUMBER, VARCHAR" or "TABLE(NUMBER)"). Empty for non-routine kinds.
	Args string `json:"args,omitempty"`

	// QueryID is the optional validated Snowflake query ID for
	// Route=="query-history".
	QueryID string `json:"queryId,omitempty"`
}

// hasBidiOrSpoofChars reports whether s contains Unicode bidirectional control
// or zero-width spoofing characters (e.g. RLO/LRO/isolates/BOM) that could
// visually disguise account names, object names, or links in confirmation
// prompts.
func hasBidiOrSpoofChars(s string) bool {
	for _, r := range s {
		switch {
		case r >= 0x202A && r <= 0x202E: // LRE, RLE, PDF, LRO, RLO
			return true
		case r >= 0x2066 && r <= 0x2069: // LRI, RLI, FSI, PDI
			return true
		case r == 0x200E || r == 0x200F: // LRM, RLM
			return true
		case r == 0x061C || r == 0xFEFF: // ALM, BOM
			return true
		}
	}
	return false
}

// isValidDeepLinkAccount reports whether account is a well-formed Snowflake
// account identifier (e.g. "org-acct", "xy12345.eu-west-1").
func isValidDeepLinkAccount(account string) bool {
	if len(account) == 0 || len(account) > maxDeepLinkAccountLen {
		return false
	}
	if strings.Contains(account, "..") {
		return false
	}
	for i := 0; i < len(account); i++ {
		c := account[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if i == 0 || i == len(account)-1 {
			if !isAlnum {
				return false
			}
			continue
		}
		if !isAlnum && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

// isValidDeepLinkIdent validates a single decoded Snowflake identifier segment
// (database, schema, or object name).
func isValidDeepLinkIdent(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxDeepLinkIdentLen {
		return false
	}
	if hasControlChars(s) || hasBidiOrSpoofChars(s) {
		return false
	}
	if strings.ContainsAny(s, `/\`) {
		return false
	}
	return true
}

// isValidDeepLinkQueryID validates a Snowflake query ID (hex digits and
// hyphens, e.g. "01b8a1c2-0001-2345-0000-000123456789").
func isValidDeepLinkQueryID(id string) bool {
	if len(id) < minDeepLinkQueryIDLen || len(id) > maxDeepLinkQueryIDLen {
		return false
	}
	hasHex := false
	prevHyphen := false
	for i := 0; i < len(id); i++ {
		c := id[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if isHex {
			hasHex = true
			prevHyphen = false
			continue
		}
		if c == '-' {
			if i == 0 || i == len(id)-1 || prevHyphen {
				return false
			}
			prevHyphen = true
			continue
		}
		return false
	}
	return hasHex
}

// isValidRoutineArgTypes reports whether args is a syntactically safe
// Snowflake routine parameter type list (e.g. "", "NUMBER, VARCHAR",
// "TABLE(NUMBER, VARCHAR)", "NUMBER(38, 0)") that can never break out of an
// enclosing `FUNCTION <fqn>(<args>)` signature.
//
// Enforces a strict character allow-list `[A-Za-z0-9_ ,()]` and balanced
// parentheses whose nesting depth never drops below zero, making SQL comment,
// quote, semicolon, or parenthesis-escape injection impossible.
func isValidRoutineArgTypes(args string) bool {
	if len(args) > maxDeepLinkRoutineArgsLen {
		return false
	}
	depth := 0
	for i := 0; i < len(args); i++ {
		c := args[i]
		switch {
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9'):
		case c == '_' || c == ' ' || c == ',':
		case c == '(':
			depth++
		case c == ')':
			depth--
			if depth < 0 {
				return false
			}
		default:
			return false
		}
	}
	return depth == 0
}

// canonicalizeDeepLinkKind maps a URL kind slug (e.g. "table", "dynamic-table",
// "materialized_view", "DATABASE", "schema") to its canonical uppercase kind
// name, strictly allow-listed against DATABASE, SCHEMA, and
// internal/objectkind.Kinds.
//
// Returns (canonicalKind, isRoutine, ok).
func canonicalizeDeepLinkKind(raw string) (string, bool, bool) {
	if raw == "" || len(raw) > 64 {
		return "", false, false
	}
	var b strings.Builder
	b.Grow(len(raw))
	prevSep := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			b.WriteByte(c)
			prevSep = false
		case c == '-' || c == '_' || c == ' ':
			if i == 0 || i == len(raw)-1 || prevSep {
				return "", false, false
			}
			b.WriteByte(' ')
			prevSep = true
		default:
			return "", false, false
		}
	}
	canon := strings.ToUpper(b.String())
	if canon == "DATABASE" || canon == "SCHEMA" {
		return canon, false, true
	}
	if k, ok := objectkind.ByName(canon); ok {
		return k.Name, k.Routine, true
	}
	return "", false, false
}

// parseStrictDeepLinkQuery parses rawQuery fail-closed:
//   - rejects trailing bare `?` (forceQuery && rawQuery == "")
//   - rejects semicolons, empty segments, missing `=`, duplicate keys
//     (case-insensitively), malformed percent escapes, and control/bidi chars
//   - returns lowercase keys mapped to decoded values
func parseStrictDeepLinkQuery(rawQuery string, forceQuery bool) (map[string]string, error) {
	if rawQuery == "" {
		if forceQuery {
			return nil, errors.New("empty query string")
		}
		return nil, nil
	}
	if strings.ContainsRune(rawQuery, ';') {
		return nil, errors.New("semicolons are not permitted in query string")
	}
	parts := strings.Split(rawQuery, "&")
	out := make(map[string]string, len(parts))
	for _, part := range parts {
		if part == "" {
			return nil, errors.New("empty query parameter")
		}
		rawKey, rawVal, hasEq := strings.Cut(part, "=")
		if !hasEq || rawKey == "" {
			return nil, errors.New("malformed query parameter")
		}
		key, err := url.QueryUnescape(rawKey)
		if err != nil {
			return nil, fmt.Errorf("invalid query key encoding: %w", err)
		}
		val, err := url.QueryUnescape(rawVal)
		if err != nil {
			return nil, fmt.Errorf("invalid query value encoding: %w", err)
		}
		if hasControlChars(key) || hasBidiOrSpoofChars(key) || hasControlChars(val) || hasBidiOrSpoofChars(val) {
			return nil, errors.New("disallowed control character in query parameter")
		}
		lk := strings.ToLower(key)
		if _, dup := out[lk]; dup {
			return nil, fmt.Errorf("duplicate query parameter %q", lk)
		}
		out[lk] = val
	}
	return out, nil
}

// parseStrictDeepLinkSegments extracts decoded path segments from an escaped
// URL path while rejecting empty segments (`//`), trailing slashes on non-root
// paths, percent-encoded slashes/backslashes/NULs, dot segments, and control or
// bidi spoofing characters.
func parseStrictDeepLinkSegments(escapedPath string) ([]string, error) {
	if escapedPath == "" || escapedPath == "/" {
		return nil, nil
	}
	if !strings.HasPrefix(escapedPath, "/") {
		return nil, errors.New("path must start with /")
	}
	if strings.HasSuffix(escapedPath, "/") {
		return nil, errors.New("trailing slash is not permitted")
	}
	lower := strings.ToLower(escapedPath)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(lower, "%00") {
		return nil, errors.New("encoded path separator or NUL byte is not permitted")
	}
	rawSegs := strings.Split(escapedPath[1:], "/")
	segs := make([]string, 0, len(rawSegs))
	for _, rawSeg := range rawSegs {
		if rawSeg == "" {
			return nil, errors.New("empty path segment")
		}
		decoded, err := url.PathUnescape(rawSeg)
		if err != nil {
			return nil, fmt.Errorf("invalid path segment encoding: %w", err)
		}
		if decoded == "" || decoded == "." || decoded == ".." {
			return nil, errors.New("invalid path segment")
		}
		if hasControlChars(decoded) || hasBidiOrSpoofChars(decoded) || strings.ContainsAny(decoded, `/\`) {
			return nil, errors.New("disallowed character in path segment")
		}
		segs = append(segs, decoded)
	}
	return segs, nil
}

// ParseDeepLink strictly validates and parses a `thaw://` deep-link URL into a
// typed DeepLinkAction. Any unknown scheme, unknown route, unknown query key,
// malformed encoding, path traversal, control/bidi character, or invalid
// identifier is rejected fail-closed.
//
// Supported allow-listed routes:
//   - `thaw://object/database/<db>[?account=<acct>]`
//   - `thaw://object/schema/<db>/<schema>[?account=<acct>]`
//   - `thaw://object/<kind>/<db>/<schema>/<name>[?account=<acct>&args=<types>]`
//   - `thaw://query-history[/<queryId>][?account=<acct>]`
func ParseDeepLink(raw string) (DeepLinkAction, error) {
	if raw == "" {
		return DeepLinkAction{}, errors.New("empty deep link")
	}
	if len(raw) > maxDeepLinkLen {
		return DeepLinkAction{}, fmt.Errorf("deep link exceeds maximum length of %d bytes", maxDeepLinkLen)
	}
	if !utf8.ValidString(raw) || hasControlChars(raw) || hasBidiOrSpoofChars(raw) {
		return DeepLinkAction{}, errors.New("deep link contains disallowed characters")
	}
	if strings.ContainsAny(raw, ` \`) {
		return DeepLinkAction{}, errors.New("unencoded spaces and backslashes are not permitted in deep links")
	}
	prefix := DeepLinkScheme + "://"
	if len(raw) < len(prefix) || !strings.EqualFold(raw[:len(prefix)], prefix) {
		return DeepLinkAction{}, errors.New("deep link must use the thaw:// scheme")
	}

	u, err := url.Parse(raw)
	if err != nil {
		return DeepLinkAction{}, fmt.Errorf("invalid deep-link URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, DeepLinkScheme) || u.Opaque != "" {
		return DeepLinkAction{}, errors.New("deep link must use the thaw:// scheme")
	}
	if u.User != nil {
		return DeepLinkAction{}, errors.New("userinfo is not permitted in deep links")
	}
	if u.Fragment != "" || strings.ContainsRune(raw, '#') {
		return DeepLinkAction{}, errors.New("fragments are not permitted in deep links")
	}
	if u.Host == "" || u.Host != u.Hostname() {
		return DeepLinkAction{}, errors.New("invalid deep-link route host")
	}

	params, err := parseStrictDeepLinkQuery(u.RawQuery, u.ForceQuery)
	if err != nil {
		return DeepLinkAction{}, err
	}

	var account string
	if acct, ok := params["account"]; ok {
		if !isValidDeepLinkAccount(acct) {
			return DeepLinkAction{}, errors.New("invalid account parameter")
		}
		account = acct
	}

	segs, err := parseStrictDeepLinkSegments(u.EscapedPath())
	if err != nil {
		return DeepLinkAction{}, err
	}

	route := strings.ToLower(u.Hostname())
	switch route {
	case DeepLinkRouteObject:
		for k := range params {
			if k != "account" && k != "args" {
				return DeepLinkAction{}, fmt.Errorf("unsupported query parameter %q for object route", k)
			}
		}
		if len(segs) < 2 {
			return DeepLinkAction{}, errors.New("object deep link requires kind and identifier path segments")
		}
		kind, isRoutine, ok := canonicalizeDeepLinkKind(segs[0])
		if !ok {
			return DeepLinkAction{}, fmt.Errorf("unsupported object kind %q", segs[0])
		}

		argsVal, hasArgs := params["args"]
		if hasArgs {
			if !isRoutine {
				return DeepLinkAction{}, fmt.Errorf("args parameter is only permitted for routine kinds, not %s", kind)
			}
			argsVal = strings.TrimSpace(argsVal)
			if !isValidRoutineArgTypes(argsVal) {
				return DeepLinkAction{}, errors.New("invalid routine args parameter")
			}
		}

		switch kind {
		case "DATABASE":
			if len(segs) != 2 {
				return DeepLinkAction{}, errors.New("database deep link must have format thaw://object/database/<db>")
			}
			db := segs[1]
			if !isValidDeepLinkIdent(db) {
				return DeepLinkAction{}, errors.New("invalid database identifier")
			}
			return DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Account:  account,
				Kind:     "DATABASE",
				Database: db,
				Name:     db,
			}, nil

		case "SCHEMA":
			if len(segs) != 3 {
				return DeepLinkAction{}, errors.New("schema deep link must have format thaw://object/schema/<db>/<schema>")
			}
			db, schema := segs[1], segs[2]
			if !isValidDeepLinkIdent(db) || !isValidDeepLinkIdent(schema) {
				return DeepLinkAction{}, errors.New("invalid database or schema identifier")
			}
			return DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Account:  account,
				Kind:     "SCHEMA",
				Database: db,
				Schema:   schema,
				Name:     schema,
			}, nil

		default:
			if len(segs) != 4 {
				return DeepLinkAction{}, errors.New("object deep link must have format thaw://object/<kind>/<db>/<schema>/<name>")
			}
			db, schema, name := segs[1], segs[2], segs[3]
			if !isValidDeepLinkIdent(db) || !isValidDeepLinkIdent(schema) || !isValidDeepLinkIdent(name) {
				return DeepLinkAction{}, errors.New("invalid object identifier")
			}
			return DeepLinkAction{
				Route:    DeepLinkRouteObject,
				Account:  account,
				Kind:     kind,
				Database: db,
				Schema:   schema,
				Name:     name,
				Args:     argsVal,
			}, nil
		}

	case DeepLinkRouteQueryHistory:
		for k := range params {
			if k != "account" {
				return DeepLinkAction{}, fmt.Errorf("unsupported query parameter %q for query-history route", k)
			}
		}
		if len(segs) > 1 {
			return DeepLinkAction{}, errors.New("query-history deep link accepts at most one queryId path segment")
		}
		var queryID string
		if len(segs) == 1 {
			if !isValidDeepLinkQueryID(segs[0]) {
				return DeepLinkAction{}, errors.New("invalid query ID")
			}
			queryID = strings.ToLower(segs[0])
		}
		return DeepLinkAction{
			Route:   DeepLinkRouteQueryHistory,
			Account: account,
			QueryID: queryID,
		}, nil

	default:
		return DeepLinkAction{}, fmt.Errorf("unsupported deep-link route %q", route)
	}
}

// FormatDeepLink serializes a validated DeepLinkAction into its canonical
// `thaw://` URL string (lowercase hyphen-separated kind slug, RFC 3986
// path-escaped identifier segments, and sorted query parameters).
func FormatDeepLink(action DeepLinkAction) (string, error) {
	q := url.Values{}
	if action.Account != "" {
		if !isValidDeepLinkAccount(action.Account) {
			return "", errors.New("invalid account")
		}
		q.Set("account", action.Account)
	}

	var base string
	switch action.Route {
	case DeepLinkRouteObject:
		kind, isRoutine, ok := canonicalizeDeepLinkKind(action.Kind)
		if !ok {
			return "", fmt.Errorf("unsupported object kind %q", action.Kind)
		}
		slug := strings.ToLower(strings.ReplaceAll(kind, " ", "-"))
		switch kind {
		case "DATABASE":
			db := action.Database
			if db == "" {
				db = action.Name
			}
			if !isValidDeepLinkIdent(db) {
				return "", errors.New("invalid database identifier")
			}
			base = fmt.Sprintf("%s://%s/%s/%s", DeepLinkScheme, DeepLinkRouteObject, slug, url.PathEscape(db))
		case "SCHEMA":
			sch := action.Schema
			if sch == "" {
				sch = action.Name
			}
			if !isValidDeepLinkIdent(action.Database) || !isValidDeepLinkIdent(sch) {
				return "", errors.New("invalid database or schema identifier")
			}
			base = fmt.Sprintf("%s://%s/%s/%s/%s", DeepLinkScheme, DeepLinkRouteObject, slug, url.PathEscape(action.Database), url.PathEscape(sch))
		default:
			if !isValidDeepLinkIdent(action.Database) || !isValidDeepLinkIdent(action.Schema) || !isValidDeepLinkIdent(action.Name) {
				return "", errors.New("invalid object identifier")
			}
			base = fmt.Sprintf("%s://%s/%s/%s/%s/%s",
				DeepLinkScheme, DeepLinkRouteObject, slug,
				url.PathEscape(action.Database), url.PathEscape(action.Schema), url.PathEscape(action.Name))
			if action.Args != "" {
				if !isRoutine || !isValidRoutineArgTypes(action.Args) {
					return "", errors.New("invalid routine args")
				}
				q.Set("args", strings.TrimSpace(action.Args))
			}
		}

	case DeepLinkRouteQueryHistory:
		if action.QueryID != "" {
			if !isValidDeepLinkQueryID(action.QueryID) {
				return "", errors.New("invalid query ID")
			}
			base = fmt.Sprintf("%s://%s/%s", DeepLinkScheme, DeepLinkRouteQueryHistory, strings.ToLower(action.QueryID))
		} else {
			base = fmt.Sprintf("%s://%s", DeepLinkScheme, DeepLinkRouteQueryHistory)
		}

	default:
		return "", fmt.Errorf("unsupported deep-link route %q", action.Route)
	}

	if encoded := q.Encode(); encoded != "" {
		base += "?" + encoded
	}
	if len(base) > maxDeepLinkLen {
		return "", fmt.Errorf("formatted deep link exceeds maximum length of %d bytes", maxDeepLinkLen)
	}
	return base, nil
}

// deepLinkKey returns a deterministic deduplication key for a validated
// DeepLinkAction.
func deepLinkKey(action DeepLinkAction) string {
	if s, err := FormatDeepLink(action); err == nil {
		return s
	}
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s",
		action.Route, action.Account, action.Kind, action.Database, action.Schema, action.Name, action.QueryID)
}

// handleOSOpenURL processes a single custom-protocol URL delivered by the OS
// (macOS kAEGetURL / ApplicationLaunchedWithUrl, or Windows/Linux single-arg
// cold launch). Invalid URLs are logged and dropped fail-closed.
func (a *App) handleOSOpenURL(rawURL string) {
	if a.launch != nil && a.launch.consumeColdLaunchURL(rawURL) {
		return
	}
	action, err := ParseDeepLink(rawURL)
	if err != nil {
		logger.L.Warn("ignoring invalid thaw:// deep link", "err", err)
		return
	}
	logger.L.Info("OS deep-link event received", "route", action.Route, "kind", action.Kind)
	a.showApp()
	a.openDeepLink(action)
}

// openDeepLink dispatches a validated DeepLinkAction to the active workspace
// window (never a detached window), or queues it in launchCoordinator until a
// workspace window mounts and calls ConsumePendingDeepLinks. Retries once if
// the chosen window closes mid-dispatch so deep links are never dropped.
func (a *App) openDeepLink(action DeepLinkAction) {
	if a.launch == nil {
		return
	}
	for attempt := 0; attempt < 2; attempt++ {
		var targetID string
		if a.windowMgr != nil {
			targetID = a.windowMgr.activeWorkspaceWindowID()
		}
		if a.launch.tryMarkDeepLinkForLiveDispatch(targetID, action) {
			if a.emitToWindow(targetID, "app:deep-link", action) {
				if a.windowMgr != nil {
					a.windowMgr.focusWindow(targetID)
				}
				return
			}
			// Target window closed between readiness check and emitToWindow;
			// clear its readiness and retry against any surviving workspace.
			for _, p := range a.launch.markWindowClosed(targetID) {
				a.launch.enqueueForWindow("", p)
			}
			continue
		}

		if a.windowMgr != nil && targetID != "" && a.launch.isRuntimeReady() {
			a.windowMgr.focusWindow(targetID)
		}
		return
	}
	a.launch.enqueueDeepLink(action)
}

// ConsumePendingDeepLinks marks windowID as ready to receive live
// "app:deep-link" events and atomically drains any deep links queued before
// mount (cold-launch URLs or links opened while the license gate was shown).
// Always returns a non-nil slice.
func (a *App) ConsumePendingDeepLinks(windowID string) []DeepLinkAction {
	if a.launch == nil {
		return []DeepLinkAction{}
	}
	return a.launch.markDeepLinkReadyAndDrain(windowID)
}

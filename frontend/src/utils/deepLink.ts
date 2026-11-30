// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Core IPC & App Lifecycle

import type { DeepLinkAction } from "../../bindings/thaw/internal/app/models";

const MAX_DEEP_LINK_LEN = 2048;

/**
 * Normalizes a Snowflake account identifier for case-insensitive comparison.
 * Strips optional protocol prefixes, trailing slashes, and standard Snowflake
 * domain suffixes so `acme-prod` matches `ACME-PROD.snowflakecomputing.com`.
 */
export function normalizeSnowflakeAccount(raw: string): string {
  let s = raw.trim().toLowerCase();
  if (!s) return "";
  s = s.replace(/^https?:\/\//, "");
  s = s.replace(/\/+$/, "");
  // Strip standard Snowflake host suffixes (order matters: privatelink first).
  for (const suffix of [
    ".privatelink.snowflakecomputing.com",
    ".privatelink.snowflakecomputing.cn",
    ".snowflakecomputing.com",
    ".snowflakecomputing.cn",
  ]) {
    if (s.endsWith(suffix)) {
      s = s.slice(0, -suffix.length);
      break;
    }
  }
  return s;
}

/**
 * Reports whether a deep link's optional target account matches the currently
 * connected Snowflake account. Returns true when the link specifies no account.
 */
export function accountsMatch(linkAccount: string | undefined, connectedAccount: string | undefined): boolean {
  const target = normalizeSnowflakeAccount(linkAccount ?? "");
  if (!target) return true;
  const current = normalizeSnowflakeAccount(connectedAccount ?? "");
  return current !== "" && target === current;
}

/**
 * Produces a concise plain-text description of a validated DeepLinkAction for
 * user-facing prompts (connect prompt, account-mismatch warning).
 */
export function describeDeepLink(action: DeepLinkAction): string {
  if (action.route === "object") {
    const kind = action.kind || "OBJECT";
    if (kind === "DATABASE") {
      return `DATABASE ${action.database || action.name || ""}`.trim();
    }
    if (kind === "SCHEMA") {
      return `SCHEMA ${action.database}.${action.schema || action.name || ""}`;
    }
    const base = `${kind} ${action.database}.${action.schema}.${action.name}`;
    return action.args ? `${base}(${action.args})` : base;
  }
  if (action.route === "query-history") {
    return action.queryId
      ? `Query History entry ${action.queryId}`
      : "Query Activity History";
  }
  return "Thaw link";
}

function isValidAccountForLink(acct: string): boolean {
  if (!acct || acct.length > 255 || acct.includes("..")) return false;
  return /^[A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?$/.test(acct);
}

function isValidIdentForLink(s: string): boolean {
  if (!s || s === "." || s === ".." || s.length > 255) return false;
  if (/[/\\]/.test(s)) return false;
  for (let i = 0; i < s.length; i++) {
    const code = s.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) return false;
  }
  return true;
}

function isValidQueryIdForLink(id: string): boolean {
  if (id.length < 8 || id.length > 64) return false;
  if (id.includes("--")) return false;
  return /^[0-9a-fA-F](?:[0-9a-fA-F-]*[0-9a-fA-F])?$/.test(id);
}

/**
 * Builds a canonical `thaw://object/...` deep link for sharing a Snowflake
 * database, schema, or schema-scoped object. Returns null if any input cannot
 * form a valid link.
 */
export function buildObjectDeepLink(opts: {
  kind: string;
  database: string;
  schema?: string;
  name?: string;
  args?: string;
  account?: string;
}): string | null {
  const kindUpper = opts.kind.trim().toUpperCase();
  if (!kindUpper || !/^[A-Z]+(?: [A-Z]+)*$/.test(kindUpper)) return null;
  const slug = kindUpper.toLowerCase().replace(/ /g, "-");

  let base: string;
  if (kindUpper === "DATABASE") {
    const db = opts.database || opts.name || "";
    if (!isValidIdentForLink(db)) return null;
    base = `thaw://object/database/${encodeURIComponent(db)}`;
  } else if (kindUpper === "SCHEMA") {
    const sch = opts.schema || opts.name || "";
    if (!isValidIdentForLink(opts.database) || !isValidIdentForLink(sch)) return null;
    base = `thaw://object/schema/${encodeURIComponent(opts.database)}/${encodeURIComponent(sch)}`;
  } else {
    const sch = opts.schema ?? "";
    const name = opts.name ?? "";
    if (!isValidIdentForLink(opts.database) || !isValidIdentForLink(sch) || !isValidIdentForLink(name)) {
      return null;
    }
    base = `thaw://object/${slug}/${encodeURIComponent(opts.database)}/${encodeURIComponent(sch)}/${encodeURIComponent(name)}`;
  }

  const params = new URLSearchParams();
  const normAccount = normalizeSnowflakeAccount(opts.account ?? "");
  if (normAccount && isValidAccountForLink(normAccount)) {
    params.set("account", normAccount);
  }
  const trimmedArgs = (opts.args ?? "").trim();
  if (
    trimmedArgs &&
    (kindUpper === "FUNCTION" ||
      kindUpper === "PROCEDURE" ||
      kindUpper === "EXTERNAL FUNCTION" ||
      kindUpper === "DATA METRIC FUNCTION")
  ) {
    params.set("args", trimmedArgs);
  }

  const qs = params.toString();
  const full = qs ? `${base}?${qs}` : base;
  return full.length <= MAX_DEEP_LINK_LEN ? full : null;
}

/**
 * Builds a canonical `thaw://query-history/...` deep link for sharing a
 * Snowflake query-history entry (or the Query Activity view itself).
 */
export function buildQueryHistoryDeepLink(opts: {
  queryId?: string;
  account?: string;
}): string | null {
  const qid = (opts.queryId ?? "").trim();
  let base = "thaw://query-history";
  if (qid) {
    if (!isValidQueryIdForLink(qid)) return null;
    base = `thaw://query-history/${qid.toLowerCase()}`;
  }
  const params = new URLSearchParams();
  const normAccount = normalizeSnowflakeAccount(opts.account ?? "");
  if (normAccount && isValidAccountForLink(normAccount)) {
    params.set("account", normAccount);
  }
  const qs = params.toString();
  const full = qs ? `${base}?${qs}` : base;
  return full.length <= MAX_DEEP_LINK_LEN ? full : null;
}

// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Core IPC & App Lifecycle

// Shared error-classification and formatting helpers. Lives in its own module
// so PropertyRows, ConfirmSwitch, SnowflakeErrorAlert, and feature modals can
// share it without circular imports.

/** Canonical message emitted by Go's snowflake.ErrNoActiveWarehouse sentinel. */
export const NO_ACTIVE_WAREHOUSE_MESSAGE =
  "no active warehouse selected in the current session";

/**
 * Reports whether an error from Go IPC represents Snowflake 000606 (SQLSTATE
 * 57P03) — no active warehouse selected in the current session. Matches both
 * the canonical sentinel mapped by internal/snowflake and raw driver text as a
 * belt-and-suspenders fallback.
 */
export function isNoActiveWarehouseError(e: unknown): boolean {
  if (e == null) return false;
  const lower = String(e).toLowerCase();
  if (lower.includes(NO_ACTIVE_WAREHOUSE_MESSAGE)) return true;
  return (
    (lower.includes("000606") || lower.includes("57p03")) &&
    lower.includes("no active warehouse")
  );
}

// Strip gosnowflake noise — show only the human-readable part after the last
// ":" (e.g. "003001 (42501): SQL access control error:\nInsufficient
// privileges…" → "Insufficient privileges…").
export function friendlyError(e: unknown): string {
  if (isNoActiveWarehouseError(e)) {
    return "No active warehouse selected — pick a warehouse to continue.";
  }
  const raw = String(e);
  const priv = raw.match(/Insufficient privileges[^\n]*/i);
  if (priv) return priv[0].trim();
  // The greedy [\s\S]* prefix pushes the match to the LAST colon; capture
  // what follows it (must start with a non-space so an empty tail falls back).
  const m = raw.match(/^[\s\S]*:\s*(\S[\s\S]*)$/);
  return m ? m[1].trim() : raw;
}

// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect } from "vitest";
import {
  NO_ACTIVE_WAREHOUSE_MESSAGE,
  isNoActiveWarehouseError,
  friendlyError,
} from "./errors";

describe("isNoActiveWarehouseError", () => {
  it("matches the canonical Go sentinel message", () => {
    expect(isNoActiveWarehouseError(NO_ACTIVE_WAREHOUSE_MESSAGE)).toBe(true);
    expect(
      isNoActiveWarehouseError(new Error(`GET_DDL(TABLE T): ${NO_ACTIVE_WAREHOUSE_MESSAGE}`)),
    ).toBe(true);
  });

  it("matches raw Snowflake 000606 / 57P03 driver error strings", () => {
    expect(
      isNoActiveWarehouseError(
        "000606 (57P03): No active warehouse selected in the current session. Select an active warehouse with the 'use warehouse' command.",
      ),
    ).toBe(true);
    expect(
      isNoActiveWarehouseError("SQLSTATE 57P03: no active warehouse in session"),
    ).toBe(true);
  });

  it("rejects null, undefined, and unrelated errors", () => {
    expect(isNoActiveWarehouseError(null)).toBe(false);
    expect(isNoActiveWarehouseError(undefined)).toBe(false);
    expect(isNoActiveWarehouseError("")).toBe(false);
    expect(
      isNoActiveWarehouseError("003001 (42501): Insufficient privileges to operate on database"),
    ).toBe(false);
    expect(
      isNoActiveWarehouseError("000606 unrelated code without warehouse text"),
    ).toBe(false);
  });
});

describe("friendlyError", () => {
  it("returns an actionable message for 000606 / ErrNoActiveWarehouse", () => {
    expect(friendlyError(NO_ACTIVE_WAREHOUSE_MESSAGE)).toBe(
      "No active warehouse selected — pick a warehouse to continue.",
    );
    expect(
      friendlyError("000606 (57P03): No active warehouse selected in the current session."),
    ).toBe("No active warehouse selected — pick a warehouse to continue.");
  });

  it("still strips gosnowflake prefixes for other errors", () => {
    expect(
      friendlyError("003001 (42501): SQL access control error:\nInsufficient privileges to operate on warehouse 'WH'"),
    ).toBe("Insufficient privileges to operate on warehouse 'WH'");
    expect(friendlyError("002003 (42S02): Object does not exist")).toBe("Object does not exist");
  });
});

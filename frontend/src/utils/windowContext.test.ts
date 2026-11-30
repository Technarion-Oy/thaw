// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect, beforeEach } from "vitest";
import {
  MAIN_WINDOW_ID,
  getDetachedHandoffId,
  getWindowId,
  getWindowStorageNamespace,
  isDetachedWindow,
  isMainWindow,
  windowStorageKey,
} from "./windowContext";

function installLocationStub(search = ""): void {
  Object.assign(globalThis, {
    window: {
      location: { search },
    },
  });
}

describe("windowContext", () => {
  beforeEach(() => {
    installLocationStub("");
  });

  it("defaults to main when windowId query param is absent", () => {
    expect(getWindowId()).toBe(MAIN_WINDOW_ID);
    expect(isMainWindow()).toBe(true);
    expect(getWindowStorageNamespace()).toBe(MAIN_WINDOW_ID);
    expect(windowStorageKey("thaw-query-store")).toBe("thaw-query-store");
    expect(windowStorageKey("thaw-panel-layout")).toBe("thaw-panel-layout");
  });

  it("uses folder storageKey when provided so folder tabs persist across reopen", () => {
    installLocationStub("?windowId=win-3&storageKey=folder%3A%2FUsers%2Falice%2Fmy+repo");
    expect(getWindowId()).toBe("win-3");
    expect(isMainWindow()).toBe(false);
    expect(getWindowStorageNamespace()).toBe("folder:/Users/alice/my repo");
    expect(windowStorageKey("thaw-query-store")).toBe("thaw-query-store:folder:/Users/alice/my repo");
    expect(windowStorageKey("thaw-panel-layout")).toBe("thaw-panel-layout:folder:/Users/alice/my repo");
  });

  it("falls back to windowId when storageKey is absent on secondary windows", () => {
    installLocationStub("?windowId=win-3");
    expect(getWindowId()).toBe("win-3");
    expect(isMainWindow()).toBe(false);
    expect(windowStorageKey("thaw-query-store")).toBe("thaw-query-store:win-3");
    expect(windowStorageKey("thaw-panel-layout")).toBe("thaw-panel-layout:win-3");
  });

  it("keeps unprefixed keys when windowId is explicitly main", () => {
    installLocationStub("?windowId=main");
    expect(getWindowId()).toBe("main");
    expect(isMainWindow()).toBe(true);
    expect(isDetachedWindow()).toBe(false);
    expect(getDetachedHandoffId()).toBeNull();
    expect(windowStorageKey("thaw-query-store")).toBe("thaw-query-store");
  });

  it("parses detached mode and handoff query parameters", () => {
    installLocationStub("?windowId=win-9&mode=detached&handoff=abc123def");
    expect(getWindowId()).toBe("win-9");
    expect(isMainWindow()).toBe(false);
    expect(isDetachedWindow()).toBe(true);
    expect(getDetachedHandoffId()).toBe("abc123def");
  });
});

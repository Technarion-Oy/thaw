// SPDX-License-Identifier: GPL-3.0-or-later

import { beforeEach, describe, expect, it, vi } from "vitest";

const readFileMock = vi.fn<(path: string) => Promise<string>>();
const readNotebookMock = vi.fn<(path: string) => Promise<string>>();
const getFeatureFlagsMock = vi.fn();
const getAdminLockedFlagsMock = vi.fn();

vi.mock("../../bindings/thaw/internal/app/filesystemservice", () => ({
  ReadFile: (path: string) => readFileMock(path),
}));

vi.mock("../../bindings/thaw/internal/app/snowparkservice", () => ({
  ReadNotebook: (path: string) => readNotebookMock(path),
}));

vi.mock("../../bindings/thaw/internal/app/settingsservice", () => ({
  GetFeatureFlags: () => getFeatureFlagsMock(),
  GetAdminLockedFlags: () => getAdminLockedFlagsMock(),
}));

import { useQueryStore } from "../store/queryStore";
import { useFeatureFlagsStore } from "../store/featureFlagsStore";
import { openExternalFileInTab, openFileInTab } from "./openFileInTab";

describe("openFileInTab / openExternalFileInTab", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useQueryStore.setState({
      tabs: [],
      activeTabId: "",
      splitTabId: null,
      sql: "",
      selectedSql: "",
      currentFile: null,
      result: null,
      error: null,
      isRunning: false,
    });
    const baseFlags = { ...useFeatureFlagsStore.getState().flags, snowparkNotebooks: true };
    const baseLocked = { ...useFeatureFlagsStore.getState().locked, snowparkNotebooks: false };
    getFeatureFlagsMock.mockResolvedValue(baseFlags);
    getAdminLockedFlagsMock.mockResolvedValue(baseLocked);
    useFeatureFlagsStore.setState({ flags: baseFlags, locked: baseLocked });
  });

  it("opens a .sql file in a permanent editor tab and extracts Windows basenames", async () => {
    readFileMock.mockResolvedValue("SELECT 1;");

    const err = await openExternalFileInTab("C:\\Users\\alice\\queries\\report.sql");
    expect(err).toBeNull();
    expect(readFileMock).toHaveBeenCalledWith("C:\\Users\\alice\\queries\\report.sql");

    const state = useQueryStore.getState();
    expect(state.tabs).toHaveLength(1);
    expect(state.tabs[0].title).toBe("report.sql");
    expect(state.tabs[0].kind ?? "sql").toBe("sql");
    expect(state.tabs[0].preview).toBeFalsy();
    expect(state.tabs[0].sql).toBe("SELECT 1;");
  });

  it("opens an .ipynb file as a notebook tab when snowparkNotebooks is enabled", async () => {
    const nbJson = JSON.stringify({ nbformat: 4, cells: [] });
    readNotebookMock.mockResolvedValue(nbJson);

    const err = await openExternalFileInTab("C:\\Work\\analysis.ipynb");
    expect(err).toBeNull();
    expect(getFeatureFlagsMock).toHaveBeenCalledTimes(1);
    expect(readNotebookMock).toHaveBeenCalledWith("C:\\Work\\analysis.ipynb");
    expect(readFileMock).not.toHaveBeenCalled();

    const state = useQueryStore.getState();
    expect(state.tabs).toHaveLength(1);
    expect(state.tabs[0].kind).toBe("notebook");
    expect(state.tabs[0].title).toBe("analysis.ipynb");
    expect(state.tabs[0].sql).toBe(nbJson);
  });

  it("falls back to a plaintext tab for .ipynb when snowparkNotebooks is disabled", async () => {
    const disabledFlags = { ...useFeatureFlagsStore.getState().flags, snowparkNotebooks: false };
    getFeatureFlagsMock.mockResolvedValue(disabledFlags);
    readFileMock.mockResolvedValue('{"cells":[]}');

    const err = await openExternalFileInTab("/tmp/analysis.ipynb");
    expect(err).toBeNull();
    expect(readNotebookMock).not.toHaveBeenCalled();
    expect(readFileMock).toHaveBeenCalledWith("/tmp/analysis.ipynb");

    const state = useQueryStore.getState();
    expect(state.tabs).toHaveLength(1);
    expect(state.tabs[0].kind).toBe("plaintext");
  });

  it("fails closed to a plaintext tab for .ipynb if refreshing feature flags errors", async () => {
    getFeatureFlagsMock.mockRejectedValue(new Error("ipc unavailable"));
    readFileMock.mockResolvedValue('{"cells":[]}');

    const err = await openExternalFileInTab("/tmp/locked.ipynb");
    expect(err).toBeNull();
    expect(readNotebookMock).not.toHaveBeenCalled();
    expect(readFileMock).toHaveBeenCalledWith("/tmp/locked.ipynb");

    const state = useQueryStore.getState();
    expect(state.tabs).toHaveLength(1);
    expect(state.tabs[0].kind).toBe("plaintext");
  });

  it("returns error string when reading fails", async () => {
    readFileMock.mockRejectedValue(new Error("permission denied"));

    const err = await openFileInTab("/restricted/secret.sql");
    expect(err).toContain("permission denied");
    expect(useQueryStore.getState().tabs).toHaveLength(0);
  });
});

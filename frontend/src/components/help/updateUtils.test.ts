// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from "vitest";
import { InstallMode, type CheckResult } from "../../../bindings/thaw/internal/updater/models";
import {
  INITIAL_UPDATER_UI_STATE,
  calcDownloadPercent,
  formatBytes,
  formatRate,
  formatUpdaterErrorStage,
  isBusyPhase,
  reduceUpdaterUIState,
} from "./updateUtils";

const sampleRelease: CheckResult = {
  available: true,
  currentVersion: "0.10.1",
  latestVersion: "0.11.0",
  releaseNotes: "## New\n- Self-update",
  releasePageURL: "https://github.com/Technarion-Oy/thaw/releases/tag/v0.11.0",
  canSelfUpdate: true,
  installMode: InstallMode.InstallModeMacAppBundle,
  assetName: "thaw-0.11.0-darwin-arm64.zip",
  assetSize: 40_000_000,
};

describe("updateUtils formatting", () => {
  it("formats byte sizes cleanly", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(-5)).toBe("0 B");
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(1536)).toBe("1.5 KB");
    expect(formatBytes(42 * 1024 * 1024)).toBe("42.0 MB");
    expect(formatBytes(150 * 1024 * 1024)).toBe("150 MB");
  });

  it("formats transfer rates cleanly", () => {
    expect(formatRate(0)).toBe("");
    expect(formatRate(-1)).toBe("");
    expect(formatRate(2 * 1024 * 1024)).toBe("2.0 MB/s");
  });

  it("clamps download percentages between 0 and 100", () => {
    expect(calcDownloadPercent(0, 0)).toBe(0);
    expect(calcDownloadPercent(50, 100)).toBe(50);
    expect(calcDownloadPercent(150, 100)).toBe(100);
    expect(calcDownloadPercent(-10, 100)).toBe(0);
  });

  it("maps updater error stages to rollback-aware titles", () => {
    expect(formatUpdaterErrorStage("check")).toBe("Update check failed");
    expect(formatUpdaterErrorStage("download")).toBe("Download failed");
    expect(formatUpdaterErrorStage("verify")).toContain("rejected");
    expect(formatUpdaterErrorStage("install")).toContain("kept intact");
    expect(formatUpdaterErrorStage("restart")).toContain("kept intact");
    expect(formatUpdaterErrorStage("")).toContain("kept intact");
  });
});

describe("reduceUpdaterUIState", () => {
  it("walks full check -> download -> verify -> install -> ready -> restart-cancel flow", () => {
    let s = reduceUpdaterUIState(INITIAL_UPDATER_UI_STATE, {
      type: "available",
      result: sampleRelease,
      openModal: true,
    });
    expect(s.phase).toBe("idle");
    expect(s.bannerVisible).toBe(true);
    expect(s.modalOpen).toBe(true);
    expect(s.progress.total).toBe(40_000_000);

    s = reduceUpdaterUIState(s, { type: "downloadStarted", total: 40_000_000 });
    expect(s.phase).toBe("downloading");
    expect(isBusyPhase(s.phase)).toBe(true);

    s = reduceUpdaterUIState(s, {
      type: "downloadProgress",
      written: 20_000_000,
      total: 40_000_000,
      rate: 5_000_000,
    });
    expect(calcDownloadPercent(s.progress.written, s.progress.total)).toBe(50);
    expect(s.progress.rate).toBe(5_000_000);

    s = reduceUpdaterUIState(s, { type: "downloadComplete" });
    expect(s.progress.written).toBe(40_000_000);

    s = reduceUpdaterUIState(s, { type: "verifying" });
    expect(s.phase).toBe("verifying");
    expect(isBusyPhase(s.phase)).toBe(true);

    s = reduceUpdaterUIState(s, { type: "installing" });
    expect(s.phase).toBe("installing");

    s = reduceUpdaterUIState(s, { type: "ready" });
    expect(s.phase).toBe("ready");
    expect(isBusyPhase(s.phase)).toBe(false);
    expect(s.result?.ready).toBe(true);
    expect(s.bannerVisible).toBe(true);

    // Restart initiated, then user declines ShouldQuit running-query guard.
    s = reduceUpdaterUIState(s, { type: "restartStart" });
    expect(s.restarting).toBe(true);
    s = reduceUpdaterUIState(s, { type: "restartCancelled" });
    expect(s.restarting).toBe(false);
    expect(s.phase).toBe("ready");
  });

  it("surfaces verification/install errors and resets cleanly on skip", () => {
    let s = reduceUpdaterUIState(INITIAL_UPDATER_UI_STATE, {
      type: "available",
      result: sampleRelease,
      openModal: true,
    });
    s = reduceUpdaterUIState(s, {
      type: "error",
      stage: "verify",
      message: "ed25519 signature did not verify",
    });
    expect(s.phase).toBe("error");
    expect(s.error).toEqual({
      stage: "verify",
      message: "ed25519 signature did not verify",
    });

    s = reduceUpdaterUIState(s, { type: "skipped" });
    expect(s).toEqual(INITIAL_UPDATER_UI_STATE);
  });

  it("preserves ready phase when rehydrating or receiving ready check result", () => {
    const s = reduceUpdaterUIState(INITIAL_UPDATER_UI_STATE, {
      type: "available",
      result: { ...sampleRelease, ready: true },
      openModal: true,
    });
    expect(s.phase).toBe("ready");
    expect(s.modalOpen).toBe(true);
  });
});

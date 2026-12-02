// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Core IPC & App Lifecycle

import type * as updater from "../../../bindings/thaw/internal/updater/models";

export type UpdaterPhase =
  | "idle"
  | "downloading"
  | "verifying"
  | "installing"
  | "ready"
  | "error";

export interface UpdaterProgress {
  written: number;
  total: number;
  rate: number;
}

export interface UpdaterError {
  stage: string;
  message: string;
}

export interface UpdaterUIState {
  result: updater.CheckResult | null;
  phase: UpdaterPhase;
  progress: UpdaterProgress;
  error: UpdaterError | null;
  bannerVisible: boolean;
  modalOpen: boolean;
  restarting: boolean;
}

export const INITIAL_UPDATER_UI_STATE: UpdaterUIState = {
  result: null,
  phase: "idle",
  progress: { written: 0, total: 0, rate: 0 },
  error: null,
  bannerVisible: false,
  modalOpen: false,
  restarting: false,
};

export type UpdaterUIAction =
  | { type: "available"; result: updater.CheckResult; openModal?: boolean }
  | { type: "rehydrateReady"; result: updater.CheckResult }
  | { type: "downloadStarted"; total?: number }
  | { type: "downloadProgress"; written: number; total: number; rate: number }
  | { type: "downloadComplete" }
  | { type: "verifying" }
  | { type: "installing" }
  | { type: "ready" }
  | { type: "error"; stage: string; message: string }
  | { type: "skipped" }
  | { type: "openModal" }
  | { type: "closeModal" }
  | { type: "dismissBanner" }
  | { type: "restartStart" }
  | { type: "restartCancelled" };

/**
 * Pure state reducer driving UpdateNotification across check, download
 * progress, verification, staging, error/rollback, skip, and restart flows.
 */
export function reduceUpdaterUIState(
  state: UpdaterUIState,
  action: UpdaterUIAction,
): UpdaterUIState {
  switch (action.type) {
    case "available": {
      const nextPhase: UpdaterPhase = action.result.ready ? "ready" : "idle";
      return {
        ...state,
        result: action.result,
        phase: nextPhase,
        error: null,
        progress: {
          written: 0,
          total: action.result.assetSize ?? 0,
          rate: 0,
        },
        bannerVisible: action.result.available,
        modalOpen: action.openModal ? true : state.modalOpen,
        restarting: false,
      };
    }
    case "rehydrateReady":
      return {
        ...state,
        result: { ...action.result, ready: true },
        phase: "ready",
        error: null,
        bannerVisible: true,
        restarting: false,
      };
    case "downloadStarted":
      return {
        ...state,
        phase: "downloading",
        error: null,
        restarting: false,
        progress: {
          written: 0,
          total:
            action.total && action.total > 0
              ? action.total
              : (state.result?.assetSize ?? state.progress.total),
          rate: 0,
        },
      };
    case "downloadProgress":
      return {
        ...state,
        phase: "downloading",
        progress: {
          written: Math.max(0, action.written),
          total:
            action.total > 0
              ? action.total
              : (state.result?.assetSize ?? state.progress.total),
          rate: Math.max(0, action.rate),
        },
      };
    case "downloadComplete":
      return {
        ...state,
        progress: {
          ...state.progress,
          written:
            state.progress.total > 0
              ? state.progress.total
              : state.progress.written,
        },
      };
    case "verifying":
      return { ...state, phase: "verifying", error: null };
    case "installing":
      return { ...state, phase: "installing", error: null };
    case "ready":
      return {
        ...state,
        phase: "ready",
        error: null,
        restarting: false,
        bannerVisible: state.result?.available ? true : state.bannerVisible,
        result: state.result ? { ...state.result, ready: true } : state.result,
      };
    case "error":
      return {
        ...state,
        phase: "error",
        restarting: false,
        error: {
          stage: action.stage || "install",
          message: action.message || "Update failed.",
        },
      };
    case "skipped":
      return {
        ...INITIAL_UPDATER_UI_STATE,
      };
    case "openModal":
      return { ...state, modalOpen: true };
    case "closeModal":
      return { ...state, modalOpen: false };
    case "dismissBanner":
      return { ...state, bannerVisible: false };
    case "restartStart":
      return { ...state, restarting: true, error: null };
    case "restartCancelled":
      return { ...state, restarting: false };
    default:
      return state;
  }
}

export function isBusyPhase(phase: UpdaterPhase): boolean {
  return (
    phase === "downloading" ||
    phase === "verifying" ||
    phase === "installing"
  );
}

/** Formats a byte count into a compact human-readable string (e.g. "42.3 MB"). */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  let value = bytes;
  let idx = 0;
  while (value >= 1024 && idx < units.length - 1) {
    value /= 1024;
    idx++;
  }
  const decimals = idx === 0 ? 0 : value >= 100 ? 0 : 1;
  return `${value.toFixed(decimals)} ${units[idx]}`;
}

/** Formats a download throughput rate in bytes/sec (e.g. "6.2 MB/s"). */
export function formatRate(bytesPerSec: number): string {
  if (!Number.isFinite(bytesPerSec) || bytesPerSec <= 0) return "";
  return `${formatBytes(bytesPerSec)}/s`;
}

/** Computes a clamped integer percentage [0, 100] from written/total bytes. */
export function calcDownloadPercent(written: number, total: number): number {
  if (!Number.isFinite(written) || !Number.isFinite(total) || total <= 0) {
    return 0;
  }
  const pct = Math.round((written / total) * 100);
  return Math.max(0, Math.min(100, pct));
}

/** Maps a Wails updater error stage to a clear user-facing title. */
export function formatUpdaterErrorStage(stage?: string): string {
  switch ((stage ?? "").toLowerCase()) {
    case "check":
      return "Update check failed";
    case "download":
      return "Download failed";
    case "verify":
      return "Verification failed — update rejected";
    case "install":
      return "Installation failed — existing version kept intact";
    case "restart":
      return "Restart failed — existing version kept intact";
    default:
      return "Update failed — existing version kept intact";
  }
}

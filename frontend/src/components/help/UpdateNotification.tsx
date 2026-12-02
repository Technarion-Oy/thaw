// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Core IPC & App Lifecycle

import { useCallback, useEffect, useReducer, useRef, useState } from "react";
import { Alert, Button, Modal, Progress, Spin, message } from "antd";
import {
  CheckCircleOutlined,
  CloudDownloadOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
} from "@ant-design/icons";
import {
  CheckForUpdate,
  DownloadAndInstall,
  GetUpdaterStatus,
  RestartToUpdate,
  SkipVersion,
} from "../../../bindings/thaw/internal/app/updaterservice";
import { BrowserOpenURL, EventsOn } from "../../utils/wailsRuntime";
import {
  INITIAL_UPDATER_UI_STATE,
  calcDownloadPercent,
  formatBytes,
  formatRate,
  formatUpdaterErrorStage,
  isBusyPhase,
  reduceUpdaterUIState,
} from "./updateUtils";

// UpdateNotification renders the in-app self-update UI:
//   - A dismissible floating banner when the background check emits
//     "update:available" (or when a downloaded update is staged and waiting
//     for restart).
//   - A modal (opened from the banner or Help → Check for Updates…) displaying
//     release notes, signed download progress (wails:updater:* events),
//     verification/rollback errors, Skip Version, manual-download fallback for
//     package-managed/non-writable installs, and "Restart to update" honoring
//     ShouldQuit running-query / unsaved-tab close guards.
export default function UpdateNotification() {
  const [state, dispatch] = useReducer(
    reduceUpdaterUIState,
    INITIAL_UPDATER_UI_STATE,
  );
  const [checking, setChecking] = useState(false);
  const sawUpdaterErrorRef = useRef(false);

  // Rehydrate if an update was already verified and staged in this session
  // (e.g. across a frontend reload or secondary window open).
  useEffect(() => {
    let active = true;
    GetUpdaterStatus()
      .then((status) => {
        if (!active || !status?.updatesEnabled) return;
        if (status.state === "ready" && status.pending?.available) {
          dispatch({ type: "rehydrateReady", result: status.pending });
        }
      })
      .catch(() => {
        // Silent: startup status probe must never disturb the UI.
      });
    return () => {
      active = false;
    };
  }, []);

  // Background check found a newer version — surface the banner.
  useEffect(() => {
    const off = EventsOn("update:available", (res) => {
      if (!res?.available) return;
      dispatch({ type: "available", result: res });
    });
    return () => off();
  }, []);

  // On-demand check from Help → Check for Updates….
  useEffect(() => {
    const off = EventsOn("menu:check-for-update", () => {
      setChecking(true);
      CheckForUpdate()
        .then((res) => {
          if (res.available) {
            dispatch({ type: "available", result: res, openModal: true });
          } else {
            void message.success(`You're up to date (v${res.currentVersion}).`);
          }
        })
        .catch((err: unknown) => {
          const detail = err instanceof Error ? err.message : String(err ?? "");
          void message.error(
            detail
              ? `Couldn't check for updates: ${detail}`
              : "Couldn't check for updates. Please try again later.",
          );
        })
        .finally(() => setChecking(false));
    });
    return () => off();
  }, []);

  // Subscribe to Wails v3 pkg/updater lifecycle events.
  useEffect(() => {
    const offs = [
      EventsOn("wails:updater:download-started", (rel) => {
        sawUpdaterErrorRef.current = false;
        dispatch({ type: "downloadStarted", total: rel?.artifact?.size ?? 0 });
      }),
      EventsOn("wails:updater:download-progress", (p) => {
        dispatch({
          type: "downloadProgress",
          written: p?.written ?? 0,
          total: p?.total ?? 0,
          rate: p?.rate ?? 0,
        });
      }),
      EventsOn("wails:updater:download-complete", () => {
        dispatch({ type: "downloadComplete" });
      }),
      EventsOn("wails:updater:verifying", () => {
        dispatch({ type: "verifying" });
      }),
      EventsOn("wails:updater:installing", () => {
        dispatch({ type: "installing" });
      }),
      EventsOn("wails:updater:update-ready", () => {
        dispatch({ type: "ready" });
      }),
      EventsOn("wails:updater:error", (info) => {
        sawUpdaterErrorRef.current = true;
        dispatch({
          type: "error",
          stage: info?.stage ?? "install",
          message: info?.message ?? "Update failed.",
        });
      }),
    ];
    return () => {
      for (const off of offs) off();
    };
  }, []);

  const openManualDownload = useCallback(() => {
    if (state.result?.releasePageURL) {
      BrowserOpenURL(state.result.releasePageURL);
    }
  }, [state.result?.releasePageURL]);

  const handleInstall = useCallback(() => {
    sawUpdaterErrorRef.current = false;
    dispatch({
      type: "downloadStarted",
      total: state.result?.assetSize ?? 0,
    });
    DownloadAndInstall().catch((err: unknown) => {
      // If Wails already emitted wails:updater:error with the exact stage, keep
      // that structured stage; otherwise surface the IPC error directly.
      if (!sawUpdaterErrorRef.current) {
        const msg = err instanceof Error ? err.message : String(err ?? "Update failed.");
        dispatch({ type: "error", stage: "install", message: msg });
      }
    });
  }, [state.result?.assetSize]);

  const handleSkip = useCallback(() => {
    const ver = state.result?.latestVersion;
    if (!ver) return;
    SkipVersion(ver)
      .then(() => {
        dispatch({ type: "skipped" });
        void message.info(`Skipped Thaw v${ver}.`);
      })
      .catch((err: unknown) => {
        const msg = err instanceof Error ? err.message : String(err ?? "");
        void message.error(msg ? `Couldn't skip version: ${msg}` : "Couldn't skip version.");
      });
  }, [state.result?.latestVersion]);

  const handleRestart = useCallback(() => {
    dispatch({ type: "restartStart" });
    RestartToUpdate()
      .then((res) => {
        if (res?.cancelled) {
          // User declined the ShouldQuit running-query or unsaved-tab guard;
          // stay ready so they can restart once their work finishes.
          dispatch({ type: "restartCancelled" });
        }
      })
      .catch((err: unknown) => {
        const msg =
          err instanceof Error ? err.message : String(err ?? "Restart failed.");
        dispatch({ type: "error", stage: "restart", message: msg });
      });
  }, []);

  const { result, phase, progress, error, bannerVisible, modalOpen, restarting } =
    state;
  const busy = isBusyPhase(phase);
  const percent = calcDownloadPercent(progress.written, progress.total);

  const bannerMessage = (() => {
    if (!result) return null;
    if (phase === "ready") {
      return (
        <span>
          Thaw <strong>v{result.latestVersion}</strong> is verified and ready to install.
        </span>
      );
    }
    if (phase === "downloading") {
      return (
        <span>
          Downloading Thaw <strong>v{result.latestVersion}</strong>
          {progress.total > 0 ? ` (${percent}%)` : ""}…
        </span>
      );
    }
    if (phase === "verifying") {
      return (
        <span>
          Verifying Thaw <strong>v{result.latestVersion}</strong>…
        </span>
      );
    }
    if (phase === "installing") {
      return (
        <span>
          Preparing Thaw <strong>v{result.latestVersion}</strong>…
        </span>
      );
    }
    return (
      <span>
        Thaw <strong>v{result.latestVersion}</strong> is available
        {result.currentVersion ? ` (you have v${result.currentVersion})` : ""}.
      </span>
    );
  })();

  const statusText = (() => {
    if (phase === "downloading") {
      const rateStr = formatRate(progress.rate);
      if (progress.total > 0) {
        return `${formatBytes(progress.written)} / ${formatBytes(progress.total)}${rateStr ? ` · ${rateStr}` : ""}`;
      }
      return progress.written > 0
        ? `Downloaded ${formatBytes(progress.written)}${rateStr ? ` · ${rateStr}` : ""}`
        : "Connecting to GitHub Releases…";
    }
    if (phase === "verifying") {
      return "Verifying SHA-256 digest and Ed25519 signature…";
    }
    if (phase === "installing") {
      return "Staging verified update for restart…";
    }
    return "";
  })();

  return (
    <>
      {bannerVisible && result?.available && (
        <div
          style={{
            position: "fixed",
            top: 12,
            left: "50%",
            transform: "translateX(-50%)",
            zIndex: 1100,
            maxWidth: "min(660px, calc(100vw - 32px))",
            boxShadow: "0 4px 16px rgba(0,0,0,0.25)",
            borderRadius: 8,
          }}
        >
          <Alert
            type={phase === "ready" ? "success" : "info"}
            showIcon
            icon={
              phase === "ready" ? (
                <CheckCircleOutlined />
              ) : (
                <CloudDownloadOutlined />
              )
            }
            style={{ borderRadius: 8 }}
            message={bannerMessage}
            action={
              phase === "ready" ? (
                <span style={{ display: "inline-flex", gap: 4 }}>
                  <Button
                    size="small"
                    type="primary"
                    icon={<ReloadOutlined />}
                    loading={restarting}
                    onClick={handleRestart}
                  >
                    Restart to update
                  </Button>
                  <Button
                    size="small"
                    type="link"
                    onClick={() => dispatch({ type: "openModal" })}
                  >
                    Details
                  </Button>
                </span>
              ) : (
                <Button
                  size="small"
                  type="link"
                  onClick={() => dispatch({ type: "openModal" })}
                >
                  {busy ? "Show progress" : "View update"}
                </Button>
              )
            }
            closable={!busy}
            onClose={() => dispatch({ type: "dismissBanner" })}
          />
        </div>
      )}

      {checking && (
        <Modal open destroyOnClose footer={null} closable={false} width={280} centered>
          <div style={{ display: "flex", alignItems: "center", gap: 12, padding: "8px 0" }}>
            <Spin />
            <span>Checking for updates…</span>
          </div>
        </Modal>
      )}

      {modalOpen && result && (
        <Modal
          open
          destroyOnClose
          title={
            <span style={{ display: "flex", alignItems: "center", gap: 8 }}>
              {phase === "ready" || !result.available ? (
                <CheckCircleOutlined />
              ) : (
                <CloudDownloadOutlined />
              )}
              {!result.available
                ? "You're up to date"
                : phase === "ready"
                  ? `Update ready — v${result.latestVersion}`
                  : `Update available — v${result.latestVersion}`}
            </span>
          }
          onCancel={() => dispatch({ type: "closeModal" })}
          width={580}
          footer={
            <div
              style={{
                display: "flex",
                justifyContent: "space-between",
                alignItems: "center",
                gap: 8,
              }}
            >
              <div>
                {result.available && !busy && phase !== "ready" && (
                  <Button type="text" onClick={handleSkip}>
                    Skip this version
                  </Button>
                )}
              </div>
              <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
                {busy ? (
                  <>
                    <Button onClick={() => dispatch({ type: "closeModal" })}>
                      Hide
                    </Button>
                    <Button type="primary" loading disabled>
                      {phase === "verifying"
                        ? "Verifying…"
                        : phase === "installing"
                          ? "Preparing…"
                          : "Downloading…"}
                    </Button>
                  </>
                ) : phase === "ready" ? (
                  <>
                    <Button onClick={() => dispatch({ type: "closeModal" })}>
                      Restart later
                    </Button>
                    <Button
                      type="primary"
                      icon={<ReloadOutlined />}
                      loading={restarting}
                      onClick={handleRestart}
                    >
                      Restart to update
                    </Button>
                  </>
                ) : result.available && result.canSelfUpdate ? (
                  <>
                    <Button onClick={() => dispatch({ type: "closeModal" })}>
                      Later
                    </Button>
                    {phase === "error" && result.releasePageURL && (
                      <Button onClick={openManualDownload}>
                        Download manually
                      </Button>
                    )}
                    <Button
                      type="primary"
                      icon={<CloudDownloadOutlined />}
                      onClick={handleInstall}
                    >
                      {phase === "error" ? "Retry install" : "Install update"}
                    </Button>
                  </>
                ) : (
                  <>
                    <Button onClick={() => dispatch({ type: "closeModal" })}>
                      Close
                    </Button>
                    {result.available && (
                      <Button
                        type="primary"
                        icon={<CloudDownloadOutlined />}
                        onClick={openManualDownload}
                      >
                        Download update
                      </Button>
                    )}
                  </>
                )}
              </div>
            </div>
          }
        >
          <div style={{ marginBottom: 10, fontSize: 13, color: "var(--text-muted, #888)" }}>
            {result.available ? (
              <>
                You have v{result.currentVersion}.
                {result.canSelfUpdate && result.assetName
                  ? ` Package: ${result.assetName}${result.assetSize ? ` (${formatBytes(result.assetSize)})` : ""}.`
                  : ""}
              </>
            ) : (
              `You have the latest version (v${result.currentVersion}).`
            )}
          </div>

          {result.available && !result.canSelfUpdate && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 12 }}
              message={
                result.manualReason ||
                "Automatic installation is unavailable for this installation. Download the update from GitHub."
              }
            />
          )}

          {busy && (
            <div style={{ marginBottom: 12 }}>
              <Progress
                percent={
                  phase === "verifying" || phase === "installing" ? 100 : percent
                }
                status="active"
                showInfo={phase === "downloading" && progress.total > 0}
              />
              <div
                style={{
                  fontSize: 12,
                  color: "var(--text-muted, #888)",
                  display: "flex",
                  alignItems: "center",
                  gap: 6,
                }}
              >
                {phase === "verifying" && <SafetyCertificateOutlined />}
                <span>{statusText}</span>
              </div>
            </div>
          )}

          {phase === "ready" && (
            <Alert
              type="success"
              showIcon
              style={{ marginBottom: 12 }}
              message="Update downloaded and cryptographically verified. Restart Thaw to apply the update."
            />
          )}

          {phase === "error" && error && (
            <Alert
              type="error"
              showIcon
              style={{ marginBottom: 12 }}
              message={formatUpdaterErrorStage(error.stage)}
              description={error.message}
            />
          )}

          {result.releaseNotes && (
            <>
              <div style={{ fontWeight: 600, margin: "8px 0 4px" }}>Release notes</div>
              <pre
                style={{
                  maxHeight: 300,
                  overflow: "auto",
                  whiteSpace: "pre-wrap",
                  wordBreak: "break-word",
                  fontSize: 12,
                  lineHeight: 1.5,
                  margin: 0,
                  padding: 12,
                  borderRadius: 6,
                  background: "var(--bg-subtle, rgba(127,127,127,0.08))",
                  border: "1px solid var(--border-color, #303030)",
                  fontFamily:
                    "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace",
                }}
              >
                {result.releaseNotes}
              </pre>
            </>
          )}
        </Modal>
      )}
    </>
  );
}

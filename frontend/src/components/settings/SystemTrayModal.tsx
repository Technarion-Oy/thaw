// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Core IPC & App Lifecycle

import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Form,
  Modal,
  Space,
  Switch,
  Tag,
  Typography,
  message,
} from "antd";
import {
  GetSystemTrayConfig,
  GetSystemTrayStatus,
  SaveSystemTrayConfig,
} from "../../../bindings/thaw/internal/app/settingsservice";
import type * as appModels from "../../../bindings/thaw/internal/app/models";
import type * as config from "../../../bindings/thaw/internal/config/models";

const { Text } = Typography;

type SystemTrayConfig = config.SystemTrayConfig;
type SystemTrayStatus = appModels.SystemTrayStatus;

export interface SystemTrayModalState {
  showUnavailableBanner: boolean;
  toggleDisabled: boolean;
  saveDisabled: boolean;
  statusTag: "active" | "unavailable" | "off";
}

export function deriveSystemTrayModalState(
  cfg: SystemTrayConfig,
  status: SystemTrayStatus | null,
  initialEnabled: boolean = cfg.enabled,
): SystemTrayModalState {
  if (status && !status.available) {
    // Allow turning a previously persisted enabled=true setting back off even
    // when the tray is currently unavailable on this host; only block enabling
    // or saving enabled=true while unavailable.
    const canDisable = initialEnabled || cfg.enabled;
    return {
      showUnavailableBanner: true,
      toggleDisabled: !canDisable,
      saveDisabled: cfg.enabled || !initialEnabled,
      statusTag: "unavailable",
    };
  }
  return {
    showUnavailableBanner: false,
    toggleDisabled: false,
    saveDisabled: false,
    statusTag: status?.active ? "active" : "off",
  };
}

interface Props {
  onClose: () => void;
}

export default function SystemTrayModal({ onClose }: Props) {
  const [cfg, setCfg] = useState<SystemTrayConfig>({ enabled: false });
  const [initialEnabled, setInitialEnabled] = useState(false);
  const [status, setStatus] = useState<SystemTrayStatus | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    Promise.all([GetSystemTrayConfig(), GetSystemTrayStatus()])
      .then(([c, st]) => {
        if (!active) return;
        setCfg(c);
        setInitialEnabled(c.enabled);
        setStatus(st);
      })
      .catch((e: unknown) => {
        if (active) setError(String(e));
      });
    return () => {
      active = false;
    };
  }, []);

  async function handleSave() {
    setSaving(true);
    setError(null);
    try {
      await SaveSystemTrayConfig(cfg);
      const st = await GetSystemTrayStatus();
      setStatus(st);
      setInitialEnabled(cfg.enabled);
      if (cfg.enabled && !st.available) {
        setError(st.unavailableReason || "System tray is unavailable on this system.");
        return;
      }
      message.success(cfg.enabled ? "System tray icon enabled" : "System tray icon disabled");
      onClose();
    } catch (e: unknown) {
      setError(String(e));
    } finally {
      setSaving(false);
    }
  }

  const { showUnavailableBanner, toggleDisabled, saveDisabled, statusTag } =
    deriveSystemTrayModalState(cfg, status, initialEnabled);

  return (
    <Modal
      open
      title={
        <Space size={8}>
          <span>System Tray</span>
          {statusTag === "active" && <Tag color="green" style={{ margin: 0 }}>Active</Tag>}
          {statusTag === "off" && <Tag style={{ margin: 0 }}>Off</Tag>}
          {statusTag === "unavailable" && <Tag color="warning" style={{ margin: 0 }}>Unavailable</Tag>}
        </Space>
      }
      onCancel={onClose}
      width={520}
      styles={{ body: { paddingTop: 8, maxHeight: "70vh", overflowY: "auto" } }}
      footer={
        <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="primary" loading={saving} disabled={saveDisabled} onClick={handleSave}>
            Save
          </Button>
        </div>
      }
    >
      <Text type="secondary" style={{ fontSize: 12, display: "block", marginBottom: 16 }}>
        Show an optional Thaw icon in your OS menu bar or system tray for live
        connection status, running-query counts, and quick actions (Show Thaw,
        Connect/Switch Snowflake CLI profile, Cancel Running Query, and Quit).
        Off by default — toggling takes effect immediately without restarting
        Thaw.
      </Text>

      {error && (
        <Alert
          type="error"
          showIcon
          message={error}
          closable
          onClose={() => setError(null)}
          style={{ marginBottom: 12 }}
        />
      )}

      {showUnavailableBanner && (
        <Alert
          type="info"
          showIcon
          message="System tray unavailable"
          description={
            status?.unavailableReason ||
            "The OS system tray is not available in this environment."
          }
          style={{ marginBottom: 16 }}
        />
      )}

      <Form layout="vertical" size="small">
        <Form.Item
          label={
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", width: "100%" }}>
              <Text style={{ fontSize: 12 }}>Show system tray icon</Text>
              <Switch
                size="small"
                checked={cfg.enabled}
                disabled={toggleDisabled}
                onChange={(checked) => setCfg({ enabled: checked })}
              />
            </div>
          }
          help={
            <Text type="secondary" style={{ fontSize: 11 }}>
              Uses a monochrome template icon on macOS, light/dark icons on
              Windows, and a light glyph on Linux. On Linux, displaying the icon
              requires a desktop shell or extension with StatusNotifierItem /
              AppIndicator support (e.g. KDE Plasma, XFCE, or GNOME with an
              AppIndicator extension). Quitting from the tray honors
              running-query and unsaved-tab close guards.
            </Text>
          }
          style={{ marginBottom: 8 }}
        />
      </Form>
    </Modal>
  );
}

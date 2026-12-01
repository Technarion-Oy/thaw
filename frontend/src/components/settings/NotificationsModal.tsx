// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Core IPC & App Lifecycle

import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Form,
  InputNumber,
  Modal,
  Space,
  Switch,
  Typography,
  message,
} from "antd";
import {
  GetDefaultNotificationConfig,
  GetNotificationConfig,
  GetNotificationStatus,
  RequestNotificationPermission,
  SaveNotificationConfig,
  SendTestNotification,
} from "../../../bindings/thaw/internal/app/settingsservice";
import type * as appModels from "../../../bindings/thaw/internal/app/models";
import type * as config from "../../../bindings/thaw/internal/config/models";

const { Text } = Typography;

type NotificationConfig = config.NotificationConfig;
type NotificationStatus = appModels.NotificationStatus;

export type NotificationBannerKind =
  | "none"
  | "unavailable"
  | "denied"
  | "not_determined";

export interface NotificationModalControls {
  banner: NotificationBannerKind;
  thresholdDisabled: boolean;
  testDisabled: boolean;
  showDockBadgeToggle: boolean;
}

export function deriveNotificationModalControls(
  cfg: NotificationConfig,
  status: NotificationStatus | null,
): NotificationModalControls {
  let banner: NotificationBannerKind = "none";
  if (status) {
    if (!status.available) {
      banner = "unavailable";
    } else if (status.permission === "denied") {
      banner = "denied";
    } else if (status.permission === "not_determined") {
      banner = "not_determined";
    }
  }
  const showDockBadgeToggle = Boolean(status?.dockBadgeSupported);
  const thresholdDisabled =
    !cfg.enabled && !(showDockBadgeToggle && cfg.dockBadgeEnabled);
  const testDisabled = !status?.available || status.permission === "denied";
  return {
    banner,
    thresholdDisabled,
    testDisabled,
    showDockBadgeToggle,
  };
}

interface Props {
  onClose: () => void;
}

export default function NotificationsModal({ onClose }: Props) {
  const [cfg, setCfg] = useState<NotificationConfig>({
    initialized: true,
    enabled: true,
    thresholdSeconds: 10,
    dockBadgeEnabled: true,
  });
  const [status, setStatus] = useState<NotificationStatus | null>(null);
  const [saving, setSaving] = useState(false);
  const [requestingPerm, setRequestingPerm] = useState(false);
  const [sendingTest, setSendingTest] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    Promise.all([GetNotificationConfig(), GetNotificationStatus()])
      .then(([c, st]) => {
        if (!active) return;
        setCfg(c);
        setStatus(st);
      })
      .catch((e: unknown) => {
        if (active) setError(String(e));
      });
    return () => {
      active = false;
    };
  }, []);

  function set<K extends keyof NotificationConfig>(key: K, value: NotificationConfig[K]) {
    setCfg((prev) => ({ ...prev, [key]: value }));
  }

  async function refreshStatus() {
    try {
      const st = await GetNotificationStatus();
      setStatus(st);
    } catch (e: unknown) {
      setError(String(e));
    }
  }

  async function handleRequestPermission() {
    setRequestingPerm(true);
    setError(null);
    try {
      const st = await RequestNotificationPermission();
      setStatus(st);
      if (st.permission === "granted") {
        message.success("Notification permission granted");
      }
    } catch (e: unknown) {
      setError(String(e));
    } finally {
      setRequestingPerm(false);
    }
  }

  async function handleSendTest() {
    setSendingTest(true);
    setError(null);
    try {
      await SendTestNotification();
      message.success("Test notification sent");
      await refreshStatus();
    } catch (e: unknown) {
      setError(String(e));
      await refreshStatus();
    } finally {
      setSendingTest(false);
    }
  }

  async function handleSave() {
    setSaving(true);
    setError(null);
    try {
      await SaveNotificationConfig(cfg);
      onClose();
    } catch (e: unknown) {
      setError(String(e));
    } finally {
      setSaving(false);
    }
  }

  async function handleReset() {
    try {
      const defaults = await GetDefaultNotificationConfig();
      setCfg(defaults);
    } catch (e: unknown) {
      setError(String(e));
    }
  }

  const {
    banner,
    thresholdDisabled,
    testDisabled,
    showDockBadgeToggle,
  } = deriveNotificationModalControls(cfg, status);

  return (
    <Modal
      open
      title="Notifications"
      onCancel={onClose}
      width={560}
      styles={{ body: { paddingTop: 8, maxHeight: "70vh", overflowY: "auto" } }}
      footer={
        <div style={{ display: "flex", justifyContent: "space-between", gap: 8 }}>
          <Space>
            <Button onClick={handleReset}>Reset to Defaults</Button>
            <Button
              onClick={handleSendTest}
              loading={sendingTest}
              disabled={testDisabled}
            >
              Send Test
            </Button>
          </Space>
          <Space>
            <Button onClick={onClose}>Cancel</Button>
            <Button type="primary" loading={saving} onClick={handleSave}>
              Save
            </Button>
          </Space>
        </div>
      }
    >
      <Text type="secondary" style={{ fontSize: 12, display: "block", marginBottom: 16 }}>
        Notify when long-running queries, schema migrations, DDL exports,
        backups, or Snowpark runs finish or fail while the owning Thaw window is
        in the background. Notifications are never sent while the owning window
        is focused or when you cancel an operation.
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

      {banner === "unavailable" && (
        <Alert
          type="info"
          showIcon
          message="Desktop notifications unavailable"
          description={status?.unavailableReason || "Native OS notifications are not available in this environment."}
          style={{ marginBottom: 16 }}
        />
      )}

      {banner === "denied" && (
        <Alert
          type="warning"
          showIcon
          message="OS notification permission is denied"
          description="Enable notifications for Thaw in your operating system settings (on macOS: System Settings → Notifications → Thaw), then click Re-check."
          action={
            <Button size="small" onClick={refreshStatus}>
              Re-check
            </Button>
          }
          style={{ marginBottom: 16 }}
        />
      )}

      {banner === "not_determined" && (
        <Alert
          type="info"
          showIcon
          message="Notification permission not yet granted"
          description="Thaw will ask the OS for permission when the first background task finishes, or you can grant permission now."
          action={
            <Button size="small" type="primary" loading={requestingPerm} onClick={handleRequestPermission}>
              Grant Permission
            </Button>
          }
          style={{ marginBottom: 16 }}
        />
      )}

      <Form layout="vertical" size="small">
        <Form.Item
          label={
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", width: "100%" }}>
              <Text style={{ fontSize: 12 }}>Enable desktop notifications</Text>
              <Switch
                size="small"
                checked={cfg.enabled}
                onChange={(checked) => set("enabled", checked)}
              />
            </div>
          }
          help={
            <Text type="secondary" style={{ fontSize: 11 }}>
              Clicking a notification brings the owning Thaw window to the front
              and jumps to the relevant tab or dialog.
            </Text>
          }
          style={{ marginBottom: 20 }}
        />

        <Form.Item
          label={<Text style={{ fontSize: 12 }}>Minimum duration (seconds)</Text>}
          help={
            <Text type="secondary" style={{ fontSize: 11 }}>
              Only notify for operations that run at least this long. Set to 0
              to notify for any duration while unfocused. Default: 10 seconds.
            </Text>
          }
          style={{ marginBottom: 20 }}
        >
          <InputNumber
            min={0}
            max={3600}
            step={5}
            disabled={thresholdDisabled}
            value={cfg.thresholdSeconds}
            onChange={(v) => set("thresholdSeconds", v ?? 0)}
            style={{ width: 140 }}
          />
        </Form.Item>

        {showDockBadgeToggle && (
          <Form.Item
            label={
              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", width: "100%" }}>
                <Text style={{ fontSize: 12 }}>Show macOS Dock badge</Text>
                <Switch
                  size="small"
                  checked={cfg.dockBadgeEnabled}
                  onChange={(checked) => set("dockBadgeEnabled", checked)}
                />
              </div>
            }
            help={
              <Text type="secondary" style={{ fontSize: 11 }}>
                Display the combined count of active long-running operations and
                unseen background completions on the Dock icon. Unseen counts
                clear automatically when you focus the window.
              </Text>
            }
            style={{ marginBottom: 8 }}
          />
        )}
      </Form>
    </Modal>
  );
}

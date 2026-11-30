// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Core IPC & App Lifecycle

import type { ReactNode } from "react";
import { Button, Space, Tooltip, Typography } from "antd";
import { ImportOutlined } from "@ant-design/icons";

const { Text } = Typography;

const IS_MAC = typeof navigator !== "undefined" && /Macintosh/i.test(navigator.userAgent);

export interface DetachedWindowBarProps {
  icon?: ReactNode;
  title: string;
  subtitle?: string;
  dirty?: boolean;
  reattachDisabled?: boolean;
  reattachDisabledReason?: string;
  reattaching?: boolean;
  onReattach: () => void;
  extra?: ReactNode;
}

/**
 * Compact header bar rendered at the top of every detached window.
 * Reserves traffic-light inset space on macOS, acts as a native drag handle
 * (`.titlebar-drag`), and exposes a consistent Re-attach action.
 */
export default function DetachedWindowBar({
  icon,
  title,
  subtitle,
  dirty,
  reattachDisabled,
  reattachDisabledReason,
  reattaching,
  onReattach,
  extra,
}: DetachedWindowBarProps) {
  return (
    <div
      className="titlebar-drag"
      style={{
        height: IS_MAC ? 40 : 36,
        paddingLeft: IS_MAC ? 78 : 12,
        paddingRight: 12,
        background: "var(--bg-raised)",
        borderBottom: "1px solid var(--border)",
        display: "flex",
        alignItems: "center",
        gap: 8,
        flexShrink: 0,
        userSelect: "none",
      }}
    >
      <div style={{ display: "flex", alignItems: "center", gap: 6, minWidth: 0, flex: 1 }}>
        {icon && <span style={{ display: "inline-flex", color: "var(--text-muted)", flexShrink: 0 }}>{icon}</span>}
        <Tooltip title={subtitle || title} mouseEnterDelay={0.5}>
          <Text
            strong
            style={{
              fontSize: 12,
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
            }}
          >
            {dirty && <span style={{ color: "var(--accent)", marginRight: 4 }}>•</span>}
            {title}
          </Text>
        </Tooltip>
        {subtitle && (
          <Text
            type="secondary"
            style={{
              fontSize: 11,
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
              opacity: 0.75,
            }}
          >
            {subtitle}
          </Text>
        )}
      </div>

      <Space size={6} className="titlebar-no-drag" style={{ flexShrink: 0 }}>
        {extra}
        <Tooltip title={reattachDisabled && reattachDisabledReason ? reattachDisabledReason : "Re-attach to main window"}>
          <Button
            size="small"
            icon={<ImportOutlined />}
            loading={reattaching}
            disabled={reattachDisabled}
            onClick={onReattach}
          >
            Re-attach
          </Button>
        </Tooltip>
      </Space>
    </div>
  );
}

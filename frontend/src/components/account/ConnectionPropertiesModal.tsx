// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useRef } from "react";
import {
  Alert,
  App as AntApp,
  Button,
  Checkbox,
  Modal,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import {
  CopyOutlined,
  GlobalOutlined,
  MinusOutlined,
  PlusOutlined,
  StopOutlined,
  SwapOutlined,
} from "@ant-design/icons";
import {
  AlterSnowflakeConnectionComment,
  DisableSnowflakeConnectionFailover,
  EnableSnowflakeConnectionFailover,
  PromoteSnowflakeConnectionPrimary,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as sfconnection from "../../../bindings/thaw/internal/sfconnection/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import { connectionActions } from "./accountObjectUtils";

const { Text } = Typography;

interface Props {
  initialRow: sfconnection.ConnectionRow;
  onClose: (changed: boolean) => void;
}

export default function ConnectionPropertiesModal({ initialRow, onClose }: Props) {
  const { modal } = AntApp.useApp();

  const isLocal = Boolean(initialRow.isLocal);
  const name = initialRow.name;
  const [isPrimary, setIsPrimary] = useState(initialRow.isPrimary);
  const [comment, setComment] = useState(initialRow.comment);
  const [failoverAccounts, setFailoverAccounts] = useState<string[]>(initialRow.failoverAllowedToAccounts ?? []);
  const [enableInput, setEnableInput] = useState<string[]>([]);
  const [ignoreEditionCheck, setIgnoreEditionCheck] = useState(false);

  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [errMsg, setErrMsg] = useState<string | null>(null);

  const changed = useRef(false);
  const actions = connectionActions({ isLocal, isPrimary });

  const handleCopyUrl = async () => {
    if (!initialRow.connectionUrl) return;
    await ClipboardSetText(initialRow.connectionUrl);
    message.success("Connection URL copied");
  };

  const handleEnableFailover = async () => {
    if (enableInput.length === 0) return;
    setBusyAction("enable");
    setErrMsg(null);
    try {
      await EnableSnowflakeConnectionFailover(name, enableInput, ignoreEditionCheck);
      changed.current = true;
      setFailoverAccounts((prev) => Array.from(new Set([...prev, ...enableInput])));
      setEnableInput([]);
      message.success("Failover enabled for target account(s)");
    } catch (e) {
      setErrMsg(friendlyError(e));
    } finally {
      setBusyAction(null);
    }
  };

  const handleDisableAccount = (acct: string) => {
    modal.confirm({
      title: `Disable failover to "${acct}"?`,
      content: `Runs ALTER CONNECTION "${name}" DISABLE FAILOVER TO ACCOUNTS ${acct}.`,
      okText: "Disable",
      okButtonProps: { danger: true },
      onOk: async () => {
        setErrMsg(null);
        try {
          await DisableSnowflakeConnectionFailover(name, [acct]);
          changed.current = true;
          setFailoverAccounts((prev) => prev.filter((a) => a !== acct));
          message.success(`Failover disabled for "${acct}"`);
        } catch (e) {
          const msg = friendlyError(e);
          setErrMsg(msg);
          message.error(msg);
        }
      },
    });
  };

  const handleDisableAll = () => {
    modal.confirm({
      title: `Disable failover for all accounts on "${name}"?`,
      content: `Runs ALTER CONNECTION "${name}" DISABLE FAILOVER.`,
      okText: "Disable All",
      okButtonProps: { danger: true },
      onOk: async () => {
        setErrMsg(null);
        try {
          await DisableSnowflakeConnectionFailover(name, []);
          changed.current = true;
          setFailoverAccounts([]);
          message.success("Failover disabled for all accounts");
        } catch (e) {
          const msg = friendlyError(e);
          setErrMsg(msg);
          message.error(msg);
        }
      },
    });
  };

  const handlePromote = () => {
    modal.confirm({
      title: `Promote connection "${name}" to PRIMARY?`,
      content: "Client Redirect traffic for this connection URL will route to the current account.",
      okText: "Promote to Primary",
      okButtonProps: { danger: true },
      onOk: async () => {
        setErrMsg(null);
        try {
          await PromoteSnowflakeConnectionPrimary(name);
          changed.current = true;
          setIsPrimary(true);
          message.success(`Connection "${name}" promoted to PRIMARY`);
        } catch (e) {
          const msg = friendlyError(e);
          setErrMsg(msg);
          message.error(msg);
        }
      },
    });
  };

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };
  const remoteAccountLabel = [initialRow.organizationName, initialRow.accountName].filter(Boolean).join(".") || "another account";

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <GlobalOutlined style={{ color: "var(--link)" }} />
          <span>Connection: {name}</span>
          {!isLocal && <Tag style={{ margin: 0 }}>REMOTE (READ-ONLY)</Tag>}
          <Tag color={isPrimary ? "blue" : "default"} style={{ margin: 0 }}>
            {isPrimary ? "PRIMARY" : "SECONDARY"}
          </Tag>
        </Space>
      }
      onCancel={() => onClose(changed.current)}
      width={680}
      styles={{ body: { maxHeight: "76vh", overflowY: "auto" } }}
      footer={[
        <Button key="close" onClick={() => onClose(changed.current)}>Close</Button>,
      ]}
    >
      {!isLocal && (
        <Alert
          type="info"
          showIcon
          message={`This connection row belongs to ${remoteAccountLabel}. Connect to that account to modify, promote, or drop it.`}
          style={{ marginBottom: 12 }}
        />
      )}

      {(actions.canPromote || actions.canEditFailover) && (
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, marginBottom: 10 }}>
          <Space size={6}>
            {actions.canPromote && (
              <Button size="small" danger icon={<SwapOutlined />} onClick={handlePromote}>
                Promote to Primary…
              </Button>
            )}
            {actions.canEditFailover && (
              <Button size="small" danger icon={<StopOutlined />} onClick={handleDisableAll}>
                Disable All Failover…
              </Button>
            )}
          </Space>
        </div>
      )}

      {errMsg && (
        <Alert
          type="error"
          showIcon
          closable
          onClose={() => setErrMsg(null)}
          message={errMsg}
          style={{ marginBottom: 10 }}
        />
      )}

      {initialRow.connectionUrl && (
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 8,
            padding: "8px 10px",
            marginBottom: 12,
            border: "1px solid var(--border)",
            borderRadius: 6,
            background: "var(--bg)",
          }}
        >
          <Text type="secondary" style={{ fontSize: 11, flexShrink: 0 }}>Connection URL</Text>
          <Text
            style={{
              fontFamily: "monospace",
              fontSize: 12,
              flex: 1,
              overflow: "hidden",
              textOverflow: "ellipsis",
              userSelect: "text",
              WebkitUserSelect: "text",
            } as React.CSSProperties}
          >
            {initialRow.connectionUrl}
          </Text>
          <Button size="small" icon={<CopyOutlined />} onClick={handleCopyUrl}>Copy</Button>
        </div>
      )}

      <div style={SECTION_HEAD}>Failover Target Accounts</div>
      <div style={{ marginBottom: 12 }}>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: actions.canEditFailover ? 8 : 0 }}>
          {failoverAccounts.length === 0 ? (
            <Text type="secondary" style={{ fontSize: 12 }}>No accounts enabled for failover.</Text>
          ) : (
            failoverAccounts.map((acct) => (
              <Tag
                key={acct}
                closable={actions.canEditFailover}
                closeIcon={actions.canEditFailover ? <MinusOutlined /> : undefined}
                onClose={(e) => {
                  e.preventDefault();
                  if (actions.canEditFailover) handleDisableAccount(acct);
                }}
                style={{ fontFamily: "monospace" }}
              >
                {acct}
              </Tag>
            ))
          )}
        </div>
        {actions.canEditFailover && (
          <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
            <Select
              size="small"
              mode="tags"
              tokenSeparators={[",", "\n", " "]}
              value={enableInput}
              onChange={setEnableInput}
              placeholder="ORG.ACCOUNT to enable failover…"
              style={{ flex: 1, minWidth: 220 }}
            />
            <Checkbox checked={ignoreEditionCheck} onChange={(e) => setIgnoreEditionCheck(e.target.checked)}>
              IGNORE EDITION CHECK
            </Checkbox>
            <Button
              size="small"
              type="primary"
              icon={<PlusOutlined />}
              disabled={enableInput.length === 0}
              loading={busyAction === "enable"}
              onClick={handleEnableFailover}
            >
              Enable Failover
            </Button>
          </div>
        )}
      </div>

      <div style={SECTION_HEAD}>General & Metadata</div>
      <table style={tableStyle}>
        <tbody>
          {actions.canEditComment ? (
            <EditRow
              label="Comment"
              value={comment}
              type="text"
              hint="Clear to unset"
              onSave={async (v) => {
                await AlterSnowflakeConnectionComment(name, v);
                setComment(v);
                changed.current = true;
                message.success(v ? "Comment updated" : "Comment unset");
              }}
            />
          ) : (
            <InfoRow label="comment" value={comment} />
          )}
          <InfoRow label="is_primary" value={isPrimary ? "true" : "false"} />
          <InfoRow label="primary" value={initialRow.primary} />
          <InfoRow label="organization_name" value={initialRow.organizationName} />
          <InfoRow label="account_name" value={initialRow.accountName} />
          <InfoRow label="account_locator" value={initialRow.accountLocator} />
          <InfoRow label="snowflake_region" value={initialRow.snowflakeRegion} />
          <InfoRow label="region_group" value={initialRow.regionGroup} />
          <InfoRow label="created_on" value={initialRow.createdOn} />
        </tbody>
      </table>
    </Modal>
  );
}

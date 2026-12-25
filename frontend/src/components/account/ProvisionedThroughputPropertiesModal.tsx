// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useRef } from "react";
import { Alert, App as AntApp, Button, Input, Modal, Space, Spin, Tag } from "antd";
import { CopyOutlined, DashboardOutlined, EditOutlined, SearchOutlined } from "@ant-design/icons";
import { DescribeProvisionedThroughput } from "../../../bindings/thaw/internal/app/accountservice";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { friendlyError, InfoRow, SECTION_HEAD } from "../common/PropertyRows";
import {
  extractProvisionedThroughputDefaults,
  extractProvisionedThroughputState,
} from "./accountObjectUtils";
import CreateProvisionedThroughputModal from "./CreateProvisionedThroughputModal";

interface Props {
  name: string;
  onDescribed?: () => void;
  onReplaced?: (renderedName: string) => void;
  onClose: (changed: boolean) => void;
}

export default function ProvisionedThroughputPropertiesModal({ name, onDescribed, onReplaced, onClose }: Props) {
  const { message } = AntApp.useApp();
  const [rows, setRows] = useState<snowflake.PropertyPair[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [replaceOpen, setReplaceOpen] = useState(false);
  const changed = useRef(false);
  const onDescribedRef = useRef(onDescribed);
  onDescribedRef.current = onDescribed;

  const load = useCallback(async () => {
    setRows(null);
    setError(null);
    try {
      const described = await DescribeProvisionedThroughput(name);
      setRows(described ?? []);
      onDescribedRef.current?.();
    } catch (e) {
      setError(friendlyError(e));
      setRows([]);
    }
  }, [name]);

  useEffect(() => { load(); }, [load]);

  const copyAll = () => {
    if (!rows || rows.length === 0) return;
    const text = rows.map((r) => `${r.key}: ${r.value}`).join("\n");
    ClipboardSetText(text).then(() => message.success("Copied to clipboard"));
  };

  const state = rows ? extractProvisionedThroughputState(rows) : "";
  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };

  return (
    <>
      <Modal
        open
        title={
          <Space size={6}>
            <DashboardOutlined style={{ color: "var(--link)" }} />
            <span>Provisioned Throughput: {name}</span>
            {state && (
              <Tag color={state.toUpperCase() === "ACTIVE" ? "green" : "default"} style={{ margin: 0 }}>
                {state}
              </Tag>
            )}
          </Space>
        }
        onCancel={() => onClose(changed.current)}
        width={640}
        styles={{ body: { maxHeight: "76vh", overflowY: "auto" } }}
        footer={[
          <Button key="replace" icon={<EditOutlined />} onClick={() => setReplaceOpen(true)}>
            Replace Specification…
          </Button>,
          <Button key="copy" icon={<CopyOutlined />} disabled={!rows || rows.length === 0} onClick={copyAll}>Copy</Button>,
          <Button key="close" onClick={() => onClose(changed.current)}>Close</Button>,
        ]}
      >
        {rows === null ? (
          <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>
        ) : error ? (
          <Alert type="error" showIcon message={error} />
        ) : (
          <>
            <Input
              prefix={<SearchOutlined style={{ color: "var(--text-faint)" }} />}
              placeholder="Search properties…"
              allowClear
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              style={{ marginBottom: 12 }}
            />
            <div style={SECTION_HEAD}>Details</div>
            <table style={tableStyle}>
              <tbody>
                {rows.map((r) => (
                  <InfoRow key={r.key} label={r.key} value={r.value} search={search} />
                ))}
              </tbody>
            </table>
          </>
        )}
      </Modal>

      {replaceOpen && (
        <CreateProvisionedThroughputModal
          initial={extractProvisionedThroughputDefaults(name, rows ?? [])}
          onClose={() => setReplaceOpen(false)}
          onSuccess={(renderedName) => {
            changed.current = true;
            setReplaceOpen(false);
            onReplaced?.(renderedName);
            load();
          }}
        />
      )}
    </>
  );
}

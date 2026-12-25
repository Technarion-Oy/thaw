// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useRef } from "react";
import { App as AntApp, Button, Input, Modal, Space, Spin, Tag } from "antd";
import { CopyOutlined, DashboardOutlined, EditOutlined, SearchOutlined } from "@ant-design/icons";
import { DescribeProvisionedThroughput } from "../../../bindings/thaw/internal/app/accountservice";
import type * as provisionedthroughput from "../../../bindings/thaw/internal/provisionedthroughput/models";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { InfoRow, SECTION_HEAD } from "../common/PropertyRows";
import { isCaseSensitiveIdent } from "./accountObjectUtils";
import CreateProvisionedThroughputModal from "./CreateProvisionedThroughputModal";

interface Props {
  initialRow: provisionedthroughput.ProvisionedThroughputRow;
  onClose: (changed: boolean) => void;
}

export default function ProvisionedThroughputPropertiesModal({ initialRow, onClose }: Props) {
  const { message } = AntApp.useApp();
  const name = initialRow.name;
  const [rows, setRows] = useState<snowflake.PropertyPair[] | null>(null);
  const [search, setSearch] = useState("");
  const [replaceOpen, setReplaceOpen] = useState(false);
  const changed = useRef(false);

  const load = useCallback(async () => {
    setRows(null);
    try {
      const described = await DescribeProvisionedThroughput(name);
      if (described && described.length > 0) {
        setRows(described);
        return;
      }
    } catch {
      // Fall back to SHOW PROVISIONED THROUGHPUT columns if DESCRIBE is unavailable.
    }
    setRows(initialRow.rawProperties ?? []);
  }, [name, initialRow]);

  useEffect(() => { load(); }, [load]);

  const copyAll = () => {
    if (!rows) return;
    const text = rows.map((r) => `${r.key}: ${r.value}`).join("\n");
    ClipboardSetText(text).then(() => message.success("Copied to clipboard"));
  };

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };

  return (
    <>
      <Modal
        open
        title={
          <Space size={6}>
            <DashboardOutlined style={{ color: "var(--link)" }} />
            <span>Provisioned Throughput: {name}</span>
            {initialRow.state && (
              <Tag color={initialRow.state.toUpperCase() === "ACTIVE" ? "green" : "default"} style={{ margin: 0 }}>
                {initialRow.state}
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
          <Button key="copy" icon={<CopyOutlined />} disabled={!rows} onClick={copyAll}>Copy</Button>,
          <Button key="close" onClick={() => onClose(changed.current)}>Close</Button>,
        ]}
      >
        {!rows ? (
          <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>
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
          initial={{
            name: initialRow.name,
            orReplace: true,
            caseSensitive: isCaseSensitiveIdent(initialRow.name),
            cloudProvider: initialRow.cloudProvider || "aws",
            model: initialRow.model,
            ptus: initialRow.ptus,
            termStart: initialRow.termStart,
            termEnd: initialRow.termEnd,
          }}
          onClose={() => setReplaceOpen(false)}
          onSuccess={() => {
            changed.current = true;
            setReplaceOpen(false);
            load();
          }}
        />
      )}
    </>
  );
}

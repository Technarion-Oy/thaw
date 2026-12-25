// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback } from "react";
import { Button, Input, Modal, Space, Spin, message } from "antd";
import {
  CheckOutlined,
  CloseOutlined,
  CopyOutlined,
  FontSizeOutlined,
  SearchOutlined,
  TagsOutlined,
  TeamOutlined,
} from "@ant-design/icons";
import { GetObjectProperties } from "../../../bindings/thaw/internal/app/objectsservice";
import {
  AlterRole,
  AlterRoleComment,
  RenameRole,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import TagsRow from "../shared/TagsRow";
import { useQuotedIdentifiers } from "../shared/createModalHooks";
import { useObjectTags } from "../shared/useObjectTags";
import { resolvedIdentName } from "./accountObjectUtils";

interface Props {
  name: string;
  onClose: () => void;
  onRename: (newName: string) => void;
}

export default function RolePropertiesModal({ name: initialName, onClose, onRename }: Props) {
  const quotedIgnoreCase = useQuotedIdentifiers();

  const [name, setName] = useState(initialName);
  const [rows, setRows] = useState<snowflake.PropertyPair[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [search, setSearch] = useState("");

  // Rename state
  const [renaming, setRenaming] = useState(false);
  const [renameVal, setRenameVal] = useState("");
  const [renameCS, setRenameCS] = useState(false);
  const [renameSaving, setRenameSaving] = useState(false);
  const [renameErr, setRenameErr] = useState<string | null>(null);

  const load = useCallback(async (roleName: string) => {
    setRows(null);
    setLoadError(null);
    try {
      const propRows = await GetObjectProperties("", "", "ROLE", roleName);
      setRows(propRows ?? []);
    } catch (e) {
      setLoadError(friendlyError(e));
    }
  }, []);

  useEffect(() => { load(name); }, [name, load]);

  const objTags = useObjectTags({
    kind: "ROLE",
    db: "",
    schema: "",
    name,
    alter: (clause) => AlterRole(name, clause),
  });

  const get = (key: string) =>
    rows?.find((r) => r.key.toLowerCase() === key.toLowerCase())?.value ?? "";

  const saveComment = async (val: string) => {
    await AlterRoleComment(name, val);
    message.success(val ? "Comment updated" : "Comment unset");
    await load(name);
  };

  const saveRename = async () => {
    const trimmed = renameVal.trim();
    if (!trimmed || trimmed === name) {
      setRenaming(false);
      return;
    }
    setRenameSaving(true);
    setRenameErr(null);
    try {
      await RenameRole(name, trimmed, renameCS);
      const nextName = resolvedIdentName(trimmed, renameCS);
      message.success(`Renamed role to ${nextName}`);
      setName(nextName);
      onRename(nextName);
      setRenaming(false);
    } catch (e) {
      setRenameErr(friendlyError(e));
    } finally {
      setRenameSaving(false);
    }
  };

  const copyAll = () => {
    if (!rows) return;
    const text = rows.map((r) => `${r.key}: ${r.value}`).join("\n");
    ClipboardSetText(text).then(() => message.success("Copied to clipboard"));
  };

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };
  const infoKeys = (rows ?? []).filter((r) => r.key.toLowerCase() !== "comment");

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <TeamOutlined style={{ color: "var(--link)" }} />
          <span>Role: {name}</span>
        </Space>
      }
      onCancel={onClose}
      width={620}
      styles={{ body: { maxHeight: "75vh", overflowY: "auto" } }}
      footer={[
        <Button key="copy" icon={<CopyOutlined />} disabled={!rows} onClick={copyAll}>Copy</Button>,
        <Button key="close" onClick={onClose}>Close</Button>,
      ]}
    >
      {!rows && !loadError && (
        <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>
      )}
      {loadError && (
        <div style={{ color: "#f85149", fontFamily: "monospace", fontSize: 12, padding: 8 }}>{loadError}</div>
      )}

      {rows && (
        <>
          <div style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 12 }}>
            <Input
              prefix={<SearchOutlined style={{ color: "var(--text-faint)" }} />}
              placeholder="Search properties…"
              allowClear
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              style={{ flex: 1 }}
            />
            <Button
              size="small"
              icon={<FontSizeOutlined />}
              onClick={() => { setRenaming((v) => !v); setRenameVal(name); setRenameCS(false); setRenameErr(null); }}
            >
              Rename
            </Button>
          </div>

          {renaming && (
            <div style={{ marginBottom: 12, padding: 10, border: "1px solid var(--border)", borderRadius: 6 }}>
              <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
                <Input
                  size="small"
                  value={renameVal}
                  onChange={(e) => { setRenameVal(e.target.value); setRenameErr(null); }}
                  onPressEnter={saveRename}
                  autoFocus
                  addonBefore="New name:"
                  style={{ maxWidth: 300, fontFamily: "monospace", fontSize: 12 }}
                  status={renameErr ? "error" : undefined}
                />
                <Button size="small" type="primary" icon={<CheckOutlined />} loading={renameSaving} onClick={saveRename} />
                <Button size="small" icon={<CloseOutlined />} disabled={renameSaving} onClick={() => setRenaming(false)} />
              </div>
              <ObjectNameCaseControl
                name={renameVal}
                caseSensitive={renameCS}
                onCaseSensitiveChange={setRenameCS}
                quotedIdentifiersIgnoreCase={quotedIgnoreCase}
              />
              {renameErr && (
                <div style={{ color: "#f85149", fontSize: 11, fontFamily: "monospace", marginTop: 4 }}>{renameErr}</div>
              )}
            </div>
          )}

          <div style={SECTION_HEAD}>General</div>
          <table style={tableStyle}>
            <tbody>
              <EditRow
                search={search}
                label="Comment"
                value={get("comment")}
                type="text"
                hint="Clear to unset"
                onSave={saveComment}
              />
            </tbody>
          </table>

          {(!search || "tags".includes(search.toLowerCase())) && (
            <>
              <div style={SECTION_HEAD}><Space size={6}><TagsOutlined />Tags</Space></div>
              <table style={tableStyle}>
                <tbody>
                  <TagsRow
                    hideLabel
                    tags={objTags.tags}
                    nameOptions={objTags.nameOptions}
                    onSetTag={objTags.setTag}
                    onUnsetTag={objTags.unsetTag}
                  />
                </tbody>
              </table>
            </>
          )}

          <div style={SECTION_HEAD}>Info</div>
          <table style={tableStyle}>
            <tbody>
              {infoKeys.map((r) => (
                <InfoRow key={r.key} label={r.key} value={r.value} search={search} />
              ))}
            </tbody>
          </table>
        </>
      )}
    </Modal>
  );
}

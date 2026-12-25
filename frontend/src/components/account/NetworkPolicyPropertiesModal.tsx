// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useRef } from "react";
import {
  Alert,
  Button,
  Input,
  Modal,
  Select,
  Space,
  Spin,
  Typography,
  message,
} from "antd";
import {
  CheckOutlined,
  CloseOutlined,
  FontSizeOutlined,
  SafetyOutlined,
  SaveOutlined,
  TagsOutlined,
} from "@ant-design/icons";
import {
  AlterNetworkPolicy,
  AlterNetworkPolicyComment,
  AlterNetworkPolicyList,
  DescribeNetworkPolicy,
  ListAccountNetworkRules,
  RenameNetworkPolicy,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as networkpolicy from "../../../bindings/thaw/internal/networkpolicy/models";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import TagsRow from "../shared/TagsRow";
import { useQuotedIdentifiers } from "../shared/createModalHooks";
import { useObjectTags } from "../shared/useObjectTags";
import { resolvedIdentName } from "./accountObjectUtils";

const { Text } = Typography;

interface Props {
  initialRow: networkpolicy.NetworkPolicyRow;
  onClose: (changed: boolean) => void;
}

export default function NetworkPolicyPropertiesModal({ initialRow, onClose }: Props) {
  const quotedIgnoreCase = useQuotedIdentifiers();

  const [name, setName] = useState(initialRow.name);
  const [comment, setComment] = useState(initialRow.comment);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [allowedRules, setAllowedRules] = useState<string[]>([]);
  const [blockedRules, setBlockedRules] = useState<string[]>([]);
  const [allowedIPs, setAllowedIPs] = useState<string[]>([]);
  const [blockedIPs, setBlockedIPs] = useState<string[]>([]);
  const [savingKey, setSavingKey] = useState<string | null>(null);
  const [saveErr, setSaveErr] = useState<string | null>(null);

  const [ruleOptions, setRuleOptions] = useState<{ value: string; label: string }[]>([]);

  // Rename state
  const [renaming, setRenaming] = useState(false);
  const [renameVal, setRenameVal] = useState("");
  const [renameCS, setRenameCS] = useState(false);
  const [renameSaving, setRenameSaving] = useState(false);
  const [renameErr, setRenameErr] = useState<string | null>(null);

  const changed = useRef(false);

  const load = useCallback(async (policyName: string) => {
    setLoading(true);
    setLoadError(null);
    try {
      const desc = await DescribeNetworkPolicy(policyName);
      setAllowedRules(desc.allowedNetworkRuleList ?? []);
      setBlockedRules(desc.blockedNetworkRuleList ?? []);
      setAllowedIPs(desc.allowedIpList ?? []);
      setBlockedIPs(desc.blockedIpList ?? []);
    } catch (e) {
      setLoadError(friendlyError(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { load(name); }, [name, load]);

  useEffect(() => {
    ListAccountNetworkRules()
      .then((rules) => {
        setRuleOptions(
          (rules ?? []).map((r) => ({
            value: r.fqn,
            label: r.type || r.mode ? `${r.fqn} (${[r.type, r.mode].filter(Boolean).join(" · ")})` : r.fqn,
          })),
        );
      })
      .catch(() => {});
  }, []);

  const objTags = useObjectTags({
    kind: "NETWORK POLICY",
    db: "",
    schema: "",
    name,
    alter: (clause) => AlterNetworkPolicy(name, clause),
  });

  const saveList = async (
    property: "ALLOWED_NETWORK_RULE_LIST" | "BLOCKED_NETWORK_RULE_LIST" | "ALLOWED_IP_LIST" | "BLOCKED_IP_LIST",
    items: string[],
    label: string,
  ) => {
    setSavingKey(property);
    setSaveErr(null);
    try {
      await AlterNetworkPolicyList(name, property, items);
      changed.current = true;
      message.success(`${label} updated`);
      await load(name);
    } catch (e) {
      setSaveErr(friendlyError(e));
    } finally {
      setSavingKey(null);
    }
  };

  const saveComment = async (val: string) => {
    await AlterNetworkPolicyComment(name, val);
    setComment(val);
    changed.current = true;
    message.success(val ? "Comment updated" : "Comment unset");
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
      await RenameNetworkPolicy(name, trimmed, renameCS);
      changed.current = true;
      const nextName = resolvedIdentName(trimmed, renameCS);
      message.success(`Renamed to ${nextName}`);
      setName(nextName);
      setRenaming(false);
    } catch (e) {
      setRenameErr(friendlyError(e));
    } finally {
      setRenameSaving(false);
    }
  };

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <SafetyOutlined style={{ color: "var(--link)" }} />
          <span>Network Policy: {name}</span>
        </Space>
      }
      onCancel={() => onClose(changed.current)}
      width={720}
      styles={{ body: { maxHeight: "76vh", overflowY: "auto" } }}
      footer={[
        <Button key="close" onClick={() => onClose(changed.current)}>Close</Button>,
      ]}
    >
      <div style={{ display: "flex", justifyContent: "flex-end", marginBottom: 8 }}>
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
              style={{ maxWidth: 320, fontFamily: "monospace", fontSize: 12 }}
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

      {loading && <div style={{ textAlign: "center", padding: "24px 0" }}><Spin /></div>}
      {loadError && <Alert type="error" showIcon message="Failed to describe network policy" description={loadError} />}
      {saveErr && (
        <Alert
          type="error"
          showIcon
          closable
          onClose={() => setSaveErr(null)}
          message={saveErr}
          style={{ marginBottom: 10 }}
        />
      )}

      {!loading && !loadError && (
        <>
          <div style={SECTION_HEAD}>Network Rules</div>
          <div style={{ marginBottom: 10 }}>
            <Text type="secondary" style={{ fontSize: 11, display: "block", marginBottom: 4 }}>
              ALLOWED_NETWORK_RULE_LIST
            </Text>
            <div style={{ display: "flex", gap: 8, alignItems: "flex-start" }}>
              <Select
                size="small"
                mode="tags"
                showSearch
                allowClear
                value={allowedRules}
                onChange={setAllowedRules}
                options={ruleOptions}
                placeholder="No allowed network rules"
                style={{ flex: 1 }}
              />
              <Button
                size="small"
                type="primary"
                icon={<SaveOutlined />}
                loading={savingKey === "ALLOWED_NETWORK_RULE_LIST"}
                onClick={() => saveList("ALLOWED_NETWORK_RULE_LIST", allowedRules, "Allowed network rules")}
              >
                Save
              </Button>
            </div>
          </div>

          <div style={{ marginBottom: 10 }}>
            <Text type="secondary" style={{ fontSize: 11, display: "block", marginBottom: 4 }}>
              BLOCKED_NETWORK_RULE_LIST
            </Text>
            <div style={{ display: "flex", gap: 8, alignItems: "flex-start" }}>
              <Select
                size="small"
                mode="tags"
                showSearch
                allowClear
                value={blockedRules}
                onChange={setBlockedRules}
                options={ruleOptions}
                placeholder="No blocked network rules"
                style={{ flex: 1 }}
              />
              <Button
                size="small"
                type="primary"
                icon={<SaveOutlined />}
                loading={savingKey === "BLOCKED_NETWORK_RULE_LIST"}
                onClick={() => saveList("BLOCKED_NETWORK_RULE_LIST", blockedRules, "Blocked network rules")}
              >
                Save
              </Button>
            </div>
          </div>

          <div style={SECTION_HEAD}>Legacy IP Lists</div>
          <div style={{ marginBottom: 10 }}>
            <Text type="secondary" style={{ fontSize: 11, display: "block", marginBottom: 4 }}>
              ALLOWED_IP_LIST
            </Text>
            <div style={{ display: "flex", gap: 8, alignItems: "flex-start" }}>
              <Select
                size="small"
                mode="tags"
                allowClear
                tokenSeparators={[",", "\n", " "]}
                value={allowedIPs}
                onChange={setAllowedIPs}
                placeholder="No allowed IPs"
                style={{ flex: 1 }}
              />
              <Button
                size="small"
                type="primary"
                icon={<SaveOutlined />}
                loading={savingKey === "ALLOWED_IP_LIST"}
                onClick={() => saveList("ALLOWED_IP_LIST", allowedIPs, "Allowed IP list")}
              >
                Save
              </Button>
            </div>
          </div>

          <div style={{ marginBottom: 10 }}>
            <Text type="secondary" style={{ fontSize: 11, display: "block", marginBottom: 4 }}>
              BLOCKED_IP_LIST
            </Text>
            <div style={{ display: "flex", gap: 8, alignItems: "flex-start" }}>
              <Select
                size="small"
                mode="tags"
                allowClear
                tokenSeparators={[",", "\n", " "]}
                value={blockedIPs}
                onChange={setBlockedIPs}
                placeholder="No blocked IPs"
                style={{ flex: 1 }}
              />
              <Button
                size="small"
                type="primary"
                icon={<SaveOutlined />}
                loading={savingKey === "BLOCKED_IP_LIST"}
                onClick={() => saveList("BLOCKED_IP_LIST", blockedIPs, "Blocked IP list")}
              >
                Save
              </Button>
            </div>
          </div>

          <div style={SECTION_HEAD}>General</div>
          <table style={tableStyle}>
            <tbody>
              <EditRow
                label="Comment"
                value={comment}
                type="text"
                hint="Clear to unset"
                onSave={saveComment}
              />
              <InfoRow label="created_on" value={initialRow.createdOn} />
            </tbody>
          </table>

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
    </Modal>
  );
}

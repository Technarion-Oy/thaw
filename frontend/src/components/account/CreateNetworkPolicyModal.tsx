// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useMemo } from "react";
import { Form, Input, Select, message } from "antd";
import { SafetyOutlined } from "@ant-design/icons";
import {
  BuildCreateNetworkPolicySQL,
  CreateNetworkPolicy,
  ListAccountNetworkRules,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as networkpolicy from "../../../bindings/thaw/internal/networkpolicy/models";
import CreateModalShell from "../shared/CreateModalShell";
import NameWithReplaceOptions from "../shared/NameWithReplaceOptions";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";

interface Props {
  onClose: () => void;
  onSuccess: () => void;
}

export default function CreateNetworkPolicyModal({ onClose, onSuccess }: Props) {
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [name, setName] = useState("");
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [orReplace, setOrReplace] = useState(false);
  const [ifNotExists, setIfNotExists] = useState(false);
  const [allowedRules, setAllowedRules] = useState<string[]>([]);
  const [blockedRules, setBlockedRules] = useState<string[]>([]);
  const [allowedIPs, setAllowedIPs] = useState<string[]>([]);
  const [blockedIPs, setBlockedIPs] = useState<string[]>([]);
  const [comment, setComment] = useState("");

  const [ruleOptions, setRuleOptions] = useState<{ value: string; label: string }[]>([]);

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

  useMcpFormSync("create-network-policy", form, { kind: "NETWORK POLICY" });

  const params: networkpolicy.CreateParams = useMemo(() => ({
    name: name.trim(),
    orReplace,
    ifNotExists,
    caseSensitive,
    allowedNetworkRules: allowedRules,
    blockedNetworkRules: blockedRules,
    allowedIpList: allowedIPs,
    blockedIpList: blockedIPs,
    comment: comment.trim(),
  }), [name, orReplace, ifNotExists, caseSensitive, allowedRules, blockedRules, allowedIPs, blockedIPs, comment]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreateNetworkPolicySQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    await CreateNetworkPolicy(params);
    message.success(`Network policy "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  return (
    <CreateModalShell
      icon={<SafetyOutlined />}
      title="Create Network Policy"
      error={error}
      errorTitle="Network policy creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(previewSql)}
      width={660}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <NameWithReplaceOptions
          label="Network Policy Name"
          placeholder="corp_network_policy"
          name={name}
          onNameChange={setName}
          orReplace={orReplace}
          ifNotExists={ifNotExists}
          onOrReplaceChange={setOrReplace}
          onIfNotExistsChange={setIfNotExists}
        />
        <Form.Item style={{ marginBottom: 12 }}>
          <ObjectNameCaseControl
            name={name}
            caseSensitive={caseSensitive}
            onCaseSensitiveChange={setCaseSensitive}
            quotedIdentifiersIgnoreCase={quotedIgnoreCase}
          />
        </Form.Item>

        <Form.Item
          label="Allowed Network Rules (ALLOWED_NETWORK_RULE_LIST)"
          tooltip="Account-wide network rules whose identifiers are allowed."
        >
          <Select
            mode="tags"
            showSearch
            allowClear
            value={allowedRules}
            onChange={setAllowedRules}
            options={ruleOptions}
            placeholder="Select or type DB.SCHEMA.RULE_NAME…"
          />
        </Form.Item>

        <Form.Item
          label="Blocked Network Rules (BLOCKED_NETWORK_RULE_LIST)"
          tooltip="Account-wide network rules whose identifiers are explicitly blocked."
        >
          <Select
            mode="tags"
            showSearch
            allowClear
            value={blockedRules}
            onChange={setBlockedRules}
            options={ruleOptions}
            placeholder="Select or type DB.SCHEMA.RULE_NAME…"
          />
        </Form.Item>

        <Form.Item
          label="Allowed IP List (legacy ALLOWED_IP_LIST)"
          tooltip="IPv4 addresses or CIDR ranges to allow (e.g. 192.168.1.0/24). Press Enter or comma to add."
        >
          <Select
            mode="tags"
            allowClear
            tokenSeparators={[",", "\n", " "]}
            value={allowedIPs}
            onChange={setAllowedIPs}
            placeholder="e.g. 192.168.1.0/24, 10.0.0.1"
          />
        </Form.Item>

        <Form.Item
          label="Blocked IP List (legacy BLOCKED_IP_LIST)"
          tooltip="IPv4 addresses or CIDR ranges to block. Press Enter or comma to add."
        >
          <Select
            mode="tags"
            allowClear
            tokenSeparators={[",", "\n", " "]}
            value={blockedIPs}
            onChange={setBlockedIPs}
            placeholder="e.g. 192.168.1.99"
          />
        </Form.Item>

        <Form.Item label="Comment (optional)">
          <Input
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder="Optional description…"
          />
        </Form.Item>

        <SqlPreview sql={previewSql} placeholder="-- Enter a network policy name" />
      </Form>
    </CreateModalShell>
  );
}

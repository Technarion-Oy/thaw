// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useMemo } from "react";
import {
  Button,
  Form,
  Input,
  InputNumber,
  Radio,
  Select,
  Space,
  Typography,
  message,
} from "antd";
import {
  DashboardOutlined,
  DeleteOutlined,
  PlusOutlined,
} from "@ant-design/icons";
import {
  BuildCreateResourceMonitorSQL,
  CreateResourceMonitor,
  ListUsers,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as resourcemonitor from "../../../bindings/thaw/internal/resourcemonitor/models";
import CreateModalShell from "../shared/CreateModalShell";
import NameWithReplaceOptions from "../shared/NameWithReplaceOptions";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";
import { addTrigger, removeTriggerAt, updateTriggerAt } from "./accountObjectUtils";

const { Text } = Typography;

export const FREQUENCY_OPTIONS = [
  { value: "", label: "(default / MONTHLY)" },
  { value: "MONTHLY", label: "MONTHLY" },
  { value: "DAILY", label: "DAILY" },
  { value: "WEEKLY", label: "WEEKLY" },
  { value: "YEARLY", label: "YEARLY" },
  { value: "NEVER", label: "NEVER" },
];

export const TRIGGER_ACTION_OPTIONS = [
  { value: "NOTIFY", label: "NOTIFY" },
  { value: "SUSPEND", label: "SUSPEND" },
  { value: "SUSPEND_IMMEDIATE", label: "SUSPEND_IMMEDIATE" },
];

interface TriggerListEditorProps {
  triggers: resourcemonitor.Trigger[];
  onChange: (next: resourcemonitor.Trigger[]) => void;
}

export function TriggerListEditor({ triggers, onChange }: TriggerListEditorProps) {
  const add = () => onChange(addTrigger(triggers));
  const remove = (idx: number) => onChange(removeTriggerAt(triggers, idx));
  const patch = (idx: number, p: Partial<resourcemonitor.Trigger>) =>
    onChange(updateTriggerAt(triggers, idx, p));

  return (
    <div>
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 6 }}>
        <Text strong style={{ fontSize: 12 }}>Triggers ({triggers.length})</Text>
        <Button size="small" icon={<PlusOutlined />} onClick={add}>Add Trigger</Button>
      </div>
      {triggers.length === 0 ? (
        <Text type="secondary" style={{ fontSize: 11 }}>No triggers configured.</Text>
      ) : (
        <Space direction="vertical" size={6} style={{ width: "100%" }}>
          {triggers.map((tr, idx) => (
            <div key={idx} style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <Text style={{ fontSize: 12 }}>ON</Text>
              <InputNumber
                size="small"
                min={1}
                max={1000}
                value={tr.threshold}
                onChange={(v) => patch(idx, { threshold: v ?? 1 })}
                style={{ width: 84 }}
                addonAfter="%"
              />
              <Text style={{ fontSize: 12 }}>DO</Text>
              <Select
                size="small"
                value={tr.action}
                onChange={(v) => patch(idx, { action: v })}
                options={TRIGGER_ACTION_OPTIONS}
                style={{ width: 190 }}
              />
              <Button
                size="small"
                type="text"
                danger
                icon={<DeleteOutlined />}
                onClick={() => remove(idx)}
              />
            </div>
          ))}
        </Space>
      )}
    </div>
  );
}

interface Props {
  onClose: () => void;
  onSuccess: () => void;
}

export default function CreateResourceMonitorModal({ onClose, onSuccess }: Props) {
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [name, setName] = useState("");
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [orReplace, setOrReplace] = useState(false);
  const [ifNotExists, setIfNotExists] = useState(false);
  const [creditQuota, setCreditQuota] = useState("100");
  const [frequency, setFrequency] = useState("MONTHLY");
  const [startMode, setStartMode] = useState<"IMMEDIATELY" | "CUSTOM">("IMMEDIATELY");
  const [startCustom, setStartCustom] = useState("");
  const [endTimestamp, setEndTimestamp] = useState("");
  const [notifyUsers, setNotifyUsers] = useState<string[]>([]);
  const [triggers, setTriggers] = useState<resourcemonitor.Trigger[]>([
    { threshold: 75, action: "NOTIFY" },
    { threshold: 100, action: "SUSPEND" },
  ]);

  const [userOptions, setUserOptions] = useState<{ value: string; label: string }[]>([]);

  useEffect(() => {
    ListUsers()
      .then((us) => {
        setUserOptions(
          (us ?? [])
            .map((u) => ({ value: u.name, label: u.email ? `${u.name} (${u.email})` : u.name }))
            .sort((a, b) => a.value.localeCompare(b.value)),
        );
      })
      .catch(() => {});
  }, []);

  useMcpFormSync("create-resource-monitor", form, { kind: "RESOURCE MONITOR" });

  const startTimestamp = startMode === "IMMEDIATELY" ? "IMMEDIATELY" : startCustom.trim();

  const params: resourcemonitor.CreateParams = useMemo(() => ({
    name: name.trim(),
    orReplace,
    ifNotExists,
    caseSensitive,
    creditQuota: creditQuota.trim(),
    frequency,
    startTimestamp,
    endTimestamp: endTimestamp.trim(),
    notifyUsers,
    triggers,
  }), [name, orReplace, ifNotExists, caseSensitive, creditQuota, frequency, startTimestamp, endTimestamp, notifyUsers, triggers]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreateResourceMonitorSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    await CreateResourceMonitor(params);
    message.success(`Resource monitor "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  return (
    <CreateModalShell
      icon={<DashboardOutlined />}
      title="Create Resource Monitor"
      error={error}
      errorTitle="Resource monitor creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(previewSql)}
      width={660}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <NameWithReplaceOptions
          label="Resource Monitor Name"
          placeholder="monthly_credit_monitor"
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

        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "0 12px" }}>
          <Form.Item label="Credit Quota" tooltip="Number of credits allocated for the specified frequency interval.">
            <Input
              value={creditQuota}
              onChange={(e) => setCreditQuota(e.target.value)}
              placeholder="e.g. 100"
            />
          </Form.Item>
          <Form.Item label="Frequency">
            <Select value={frequency} onChange={setFrequency} options={FREQUENCY_OPTIONS} />
          </Form.Item>
        </div>

        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "0 12px" }}>
          <Form.Item label="Start Timestamp">
            <Space direction="vertical" size={4} style={{ width: "100%" }}>
              <Radio.Group
                size="small"
                value={startMode}
                onChange={(e) => setStartMode(e.target.value)}
              >
                <Radio value="IMMEDIATELY">IMMEDIATELY</Radio>
                <Radio value="CUSTOM">Timestamp</Radio>
              </Radio.Group>
              {startMode === "CUSTOM" && (
                <Input
                  value={startCustom}
                  onChange={(e) => setStartCustom(e.target.value)}
                  placeholder="YYYY-MM-DD HH:MM"
                />
              )}
            </Space>
          </Form.Item>
          <Form.Item label="End Timestamp (optional)" tooltip="Optional timestamp after which monitored warehouses are suspended.">
            <Input
              value={endTimestamp}
              onChange={(e) => setEndTimestamp(e.target.value)}
              placeholder="YYYY-MM-DD HH:MM"
            />
          </Form.Item>
        </div>

        <Form.Item
          label="Notify Users (optional)"
          tooltip="Users notified when triggers fire (must have verified email addresses in Snowflake)."
        >
          <Select
            mode="tags"
            showSearch
            allowClear
            value={notifyUsers}
            onChange={setNotifyUsers}
            options={userOptions}
            placeholder="Select or type usernames…"
          />
        </Form.Item>

        <Form.Item style={{ marginBottom: 12 }}>
          <TriggerListEditor triggers={triggers} onChange={setTriggers} />
        </Form.Item>

        <SqlPreview sql={previewSql} placeholder="-- Enter a resource monitor name" />
      </Form>
    </CreateModalShell>
  );
}

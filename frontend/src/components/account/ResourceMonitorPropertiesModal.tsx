// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useRef } from "react";
import {
  Alert,
  Button,
  Input,
  Modal,
  Radio,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { DashboardOutlined, SaveOutlined } from "@ant-design/icons";
import {
  AlterResourceMonitor,
  ListResourceMonitors,
  ListUsers,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as resourcemonitor from "../../../bindings/thaw/internal/resourcemonitor/models";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import { FREQUENCY_OPTIONS, TriggerListEditor } from "./CreateResourceMonitorModal";
import {
  buildNotifyUsersAlterPayload,
  buildScheduleAlterPayload,
  buildTriggersAlterPayload,
  emptyResourceMonitorAlter,
  parseNotifyUsersCell,
  type StartTimestampMode,
} from "./accountObjectUtils";

const { Text } = Typography;

interface Props {
  initialRow: resourcemonitor.ResourceMonitorRow;
  onClose: (changed: boolean) => void;
}

export default function ResourceMonitorPropertiesModal({ initialRow, onClose }: Props) {
  const [row, setRow] = useState<resourcemonitor.ResourceMonitorRow>(initialRow);
  const [userOptions, setUserOptions] = useState<{ value: string; label: string }[]>([]);

  // Schedule editor state: default to KEEP so saving a FREQUENCY change does
  // not re-send SHOW's start_time or reset the cycle unexpectedly.
  const [frequency, setFrequency] = useState(initialRow.frequency || "MONTHLY");
  const [startMode, setStartMode] = useState<StartTimestampMode>("KEEP");
  const [startCustom, setStartCustom] = useState("");
  const [endTimestamp, setEndTimestamp] = useState(initialRow.endTime || "");
  const [savingSchedule, setSavingSchedule] = useState(false);
  const [scheduleErr, setScheduleErr] = useState<string | null>(null);

  // Notify users editor state
  const [notifyUsers, setNotifyUsers] = useState<string[]>(() => parseNotifyUsersCell(initialRow.notifyUsers));
  const [savingUsers, setSavingUsers] = useState(false);
  const [usersErr, setUsersErr] = useState<string | null>(null);

  // Triggers editor state
  const [triggers, setTriggers] = useState<resourcemonitor.Trigger[]>(() => initialRow.triggers ?? []);
  const [savingTriggers, setSavingTriggers] = useState(false);
  const [triggersErr, setTriggersErr] = useState<string | null>(null);

  const changed = useRef(false);

  const syncFromRow = (r: resourcemonitor.ResourceMonitorRow) => {
    setRow(r);
    setFrequency(r.frequency || "MONTHLY");
    setStartMode("KEEP");
    setStartCustom("");
    setEndTimestamp(r.endTime || "");
    setNotifyUsers(parseNotifyUsersCell(r.notifyUsers));
    setTriggers(r.triggers ?? []);
  };

  const reload = useCallback(async () => {
    try {
      const list = await ListResourceMonitors();
      const found = (list ?? []).find((m) => m.name === initialRow.name);
      if (found) syncFromRow(found);
    } catch {
      // Keep current state on refresh failure
    }
  }, [initialRow.name]);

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

  const schedulePayload = buildScheduleAlterPayload(row, {
    frequency,
    startMode,
    startCustom,
    endTimestamp,
  });

  const saveQuota = async (val: string) => {
    await AlterResourceMonitor({ ...emptyResourceMonitorAlter(row.name), creditQuota: val });
    changed.current = true;
    message.success("Credit quota updated");
    await reload();
  };

  const saveSchedule = async () => {
    if (!schedulePayload) return;
    setSavingSchedule(true);
    setScheduleErr(null);
    try {
      await AlterResourceMonitor(schedulePayload);
      changed.current = true;
      message.success("Schedule updated");
      await reload();
    } catch (e) {
      setScheduleErr(friendlyError(e));
    } finally {
      setSavingSchedule(false);
    }
  };

  const saveNotifyUsers = async () => {
    setSavingUsers(true);
    setUsersErr(null);
    try {
      await AlterResourceMonitor(buildNotifyUsersAlterPayload(row.name, notifyUsers));
      changed.current = true;
      message.success("Notify users updated");
      await reload();
    } catch (e) {
      setUsersErr(friendlyError(e));
    } finally {
      setSavingUsers(false);
    }
  };

  const saveTriggers = async () => {
    setSavingTriggers(true);
    setTriggersErr(null);
    try {
      await AlterResourceMonitor(buildTriggersAlterPayload(row.name, triggers));
      changed.current = true;
      message.success("Triggers updated");
      await reload();
    } catch (e) {
      setTriggersErr(friendlyError(e));
    } finally {
      setSavingTriggers(false);
    }
  };

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <DashboardOutlined style={{ color: "var(--link)" }} />
          <span>Resource Monitor: {row.name}</span>
          {row.level && <Tag color={row.level === "ACCOUNT" ? "purple" : "blue"}>{row.level}</Tag>}
        </Space>
      }
      onCancel={() => onClose(changed.current)}
      width={680}
      styles={{ body: { maxHeight: "76vh", overflowY: "auto" } }}
      footer={[
        <Button key="close" onClick={() => onClose(changed.current)}>Close</Button>,
      ]}
    >
      <div style={{ ...SECTION_HEAD, marginTop: 4 }}>Quota & Usage</div>
      <table style={tableStyle}>
        <tbody>
          <EditRow
            label="Credit Quota"
            value={row.creditQuota}
            type="text"
            hint="Non-negative numeric credit limit"
            onSave={saveQuota}
          />
          <InfoRow label="Used Credits" value={row.usedCredits} />
          <InfoRow label="Remaining Credits" value={row.remainingCredits} />
          <InfoRow label="Level" value={row.level || "(unassigned)"} />
        </tbody>
      </table>

      <div style={SECTION_HEAD}>Schedule</div>
      {scheduleErr && <Alert type="error" showIcon message={scheduleErr} style={{ marginBottom: 8 }} />}
      <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 10, marginBottom: 8 }}>
        <div>
          <Text type="secondary" style={{ fontSize: 11, display: "block", marginBottom: 4 }}>Frequency</Text>
          <Select
            size="small"
            value={frequency}
            onChange={setFrequency}
            options={FREQUENCY_OPTIONS.filter((o) => o.value !== "")}
            style={{ width: "100%" }}
          />
        </div>
        <div>
          <Text type="secondary" style={{ fontSize: 11, display: "block", marginBottom: 4 }}>End Timestamp (optional)</Text>
          <Input
            size="small"
            value={endTimestamp}
            onChange={(e) => setEndTimestamp(e.target.value)}
            placeholder="YYYY-MM-DD HH:MM"
          />
          {row.endTime && (
            <Text type="secondary" style={{ fontSize: 10, display: "block", marginTop: 2 }}>
              Snowflake cannot clear an existing END_TIMESTAMP via ALTER; recreate the monitor to remove it.
            </Text>
          )}
        </div>
      </div>
      <div style={{ display: "flex", alignItems: "center", gap: 10, flexWrap: "wrap", marginBottom: 8 }}>
        <Text type="secondary" style={{ fontSize: 11 }}>Start Timestamp:</Text>
        <Radio.Group size="small" value={startMode} onChange={(e) => setStartMode(e.target.value)}>
          <Radio value="KEEP">Keep current</Radio>
          <Radio value="IMMEDIATELY">IMMEDIATELY</Radio>
          <Radio value="CUSTOM">Custom</Radio>
        </Radio.Group>
        {startMode === "CUSTOM" && (
          <Input
            size="small"
            value={startCustom}
            onChange={(e) => setStartCustom(e.target.value)}
            placeholder="YYYY-MM-DD HH:MM"
            style={{ width: 200 }}
          />
        )}
        <Button
          size="small"
          type="primary"
          icon={<SaveOutlined />}
          loading={savingSchedule}
          disabled={!schedulePayload}
          onClick={saveSchedule}
          style={{ marginLeft: "auto" }}
        >
          Save Schedule
        </Button>
      </div>

      <div style={SECTION_HEAD}>Notify Users</div>
      {usersErr && <Alert type="error" showIcon message={usersErr} style={{ marginBottom: 8 }} />}
      <div style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 8 }}>
        <Select
          size="small"
          mode="tags"
          showSearch
          allowClear
          value={notifyUsers}
          onChange={setNotifyUsers}
          options={userOptions}
          placeholder="Select or type usernames…"
          style={{ flex: 1 }}
        />
        <Button
          size="small"
          type="primary"
          icon={<SaveOutlined />}
          loading={savingUsers}
          onClick={saveNotifyUsers}
        >
          Save Users
        </Button>
      </div>

      <div style={SECTION_HEAD}>Triggers</div>
      {triggersErr && <Alert type="error" showIcon message={triggersErr} style={{ marginBottom: 8 }} />}
      <TriggerListEditor triggers={triggers} onChange={setTriggers} />
      <div style={{ display: "flex", justifyContent: "flex-end", marginTop: 8 }}>
        <Button
          size="small"
          type="primary"
          icon={<SaveOutlined />}
          loading={savingTriggers}
          disabled={triggers.length === 0}
          onClick={saveTriggers}
        >
          Save Triggers
        </Button>
      </div>

      <div style={SECTION_HEAD}>Info</div>
      <table style={tableStyle}>
        <tbody>
          <InfoRow label="start_time" value={row.startTime} />
          <InfoRow label="end_time" value={row.endTime} />
          <InfoRow label="notify_at" value={row.notifyAt} />
          <InfoRow label="suspend_at" value={row.suspendAt} />
          <InfoRow label="suspend_immediate_at" value={row.suspendImmediateAt} />
          <InfoRow label="owner" value={row.owner} />
          <InfoRow label="created_on" value={row.createdOn} />
          {row.comment && <InfoRow label="comment" value={row.comment} />}
        </tbody>
      </table>
    </Modal>
  );
}

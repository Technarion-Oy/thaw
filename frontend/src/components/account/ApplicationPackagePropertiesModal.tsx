// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useRef } from "react";
import { Alert, App as AntApp, Button, Input, Modal, Space, Spin, Tag } from "antd";
import { CopyOutlined, InboxOutlined, SearchOutlined, TagsOutlined } from "@ant-design/icons";
import {
  AlterApplicationPackage,
  AlterApplicationPackageProperty,
  DescribeApplicationPackage,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as nativeapp from "../../../bindings/thaw/internal/nativeapp/models";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import TagsRow from "../shared/TagsRow";
import { useObjectTags } from "../shared/useObjectTags";

interface Props {
  initialRow: nativeapp.ApplicationPackageRow;
  onClose: (changed: boolean) => void;
}

export default function ApplicationPackagePropertiesModal({ initialRow, onClose }: Props) {
  const { modal, message } = AntApp.useApp();
  const name = initialRow.name;
  const [rows, setRows] = useState<snowflake.PropertyPair[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const changed = useRef(false);

  const load = useCallback(async () => {
    setRows(null);
    setLoadError(null);
    try {
      const propRows = await DescribeApplicationPackage(name);
      setRows(propRows ?? []);
    } catch (e) {
      setLoadError(friendlyError(e));
    }
  }, [name]);

  useEffect(() => { load(); }, [load]);

  const objTags = useObjectTags({
    kind: "APPLICATION PACKAGE",
    db: "",
    schema: "",
    name,
    alter: (clause) => AlterApplicationPackage(name, clause),
  });

  const get = (key: string, fallback = "") => {
    const found = rows?.find((r) => r.key.toLowerCase() === key.toLowerCase());
    return found ? found.value : fallback;
  };

  const saveProp = async (prop: string, val: string) => {
    await AlterApplicationPackageProperty(name, prop, val);
    changed.current = true;
    message.success("Application package updated");
    await load();
  };

  const confirmEnableOneWay = (prop: "multipleInstances" | "enableReleaseChannels", sqlName: string) => {
    modal.confirm({
      title: `Enable ${sqlName} on "${name}"?`,
      content: `Snowflake only allows setting ${sqlName} = TRUE; once enabled, it cannot be disabled.`,
      okText: "Enable (TRUE)",
      onOk: async () => {
        try {
          await saveProp(prop, "TRUE");
        } catch (e) {
          message.error(friendlyError(e));
        }
      },
    });
  };

  const copyAll = () => {
    if (!rows) return;
    const text = rows.map((r) => `${r.key}: ${r.value}`).join("\n");
    ClipboardSetText(text).then(() => message.success("Copied to clipboard"));
  };

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };
  const editableKeys = new Set([
    "comment",
    "distribution",
    "data_retention_time_in_days",
    "max_data_extension_time_in_days",
    "default_ddl_collation",
    "multiple_instances",
    "enable_release_channels",
    "listing_auto_refresh",
    "automatic_application_maintenance",
  ]);
  const infoRows = (rows ?? []).filter((r) => !editableKeys.has(r.key.toLowerCase()));

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <InboxOutlined style={{ color: "var(--link)" }} />
          <span>Application Package: {name}</span>
          {(get("distribution") || initialRow.distribution) && (
            <Tag style={{ margin: 0 }}>{get("distribution") || initialRow.distribution}</Tag>
          )}
        </Space>
      }
      onCancel={() => onClose(changed.current)}
      width={660}
      styles={{ body: { maxHeight: "76vh", overflowY: "auto" } }}
      footer={[
        <Button key="copy" icon={<CopyOutlined />} disabled={!rows} onClick={copyAll}>Copy</Button>,
        <Button key="close" onClick={() => onClose(changed.current)}>Close</Button>,
      ]}
    >
      {!rows && !loadError && (
        <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>
      )}
      {loadError && (
        <Alert type="error" showIcon message={loadError} style={{ marginBottom: 12 }} />
      )}

      {rows && (
        <>
          <Input
            prefix={<SearchOutlined style={{ color: "var(--text-faint)" }} />}
            placeholder="Search properties…"
            allowClear
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            style={{ marginBottom: 12 }}
          />

          <div style={SECTION_HEAD}>Settings</div>
          <table style={tableStyle}>
            <tbody>
              <EditRow
                search={search}
                label="Comment"
                value={get("comment", initialRow.comment)}
                type="text"
                hint="Clear to unset"
                onSave={(v) => saveProp("comment", v)}
              />
              <EditRow
                search={search}
                label="DISTRIBUTION"
                value={get("distribution", initialRow.distribution)}
                type="select"
                options={[
                  { value: "INTERNAL", label: "INTERNAL" },
                  { value: "EXTERNAL", label: "EXTERNAL" },
                ]}
                onSave={(v) => saveProp("distribution", v)}
              />
              <EditRow
                search={search}
                label="DATA_RETENTION_TIME_IN_DAYS"
                value={get("data_retention_time_in_days", initialRow.retentionTime)}
                type="number"
                hint="Clear to unset"
                onSave={(v) => saveProp("dataRetentionTimeInDays", v)}
              />
              <EditRow
                search={search}
                label="MAX_DATA_EXTENSION_TIME_IN_DAYS"
                value={get("max_data_extension_time_in_days")}
                type="number"
                hint="Clear to unset"
                onSave={(v) => saveProp("maxDataExtensionTimeDays", v)}
              />
              <EditRow
                search={search}
                label="DEFAULT_DDL_COLLATION"
                value={get("default_ddl_collation")}
                type="text"
                hint="Clear to unset"
                onSave={(v) => saveProp("defaultDdlCollation", v)}
              />
              <InfoRow
                search={search}
                label="MULTIPLE_INSTANCES"
                value={get("multiple_instances") || "FALSE"}
                extra={
                  get("multiple_instances").toUpperCase() !== "TRUE" ? (
                    <Button size="small" onClick={() => confirmEnableOneWay("multipleInstances", "MULTIPLE_INSTANCES")}>
                      Enable (one-way)…
                    </Button>
                  ) : undefined
                }
              />
              <InfoRow
                search={search}
                label="ENABLE_RELEASE_CHANNELS"
                value={get("enable_release_channels") || "FALSE"}
                extra={
                  get("enable_release_channels").toUpperCase() !== "TRUE" ? (
                    <Button size="small" onClick={() => confirmEnableOneWay("enableReleaseChannels", "ENABLE_RELEASE_CHANNELS")}>
                      Enable (one-way)…
                    </Button>
                  ) : undefined
                }
              />
              <EditRow
                search={search}
                label="LISTING_AUTO_REFRESH"
                value={get("listing_auto_refresh") || "FALSE"}
                type="boolean"
                onSave={(v) => saveProp("listingAutoRefresh", v)}
              />
              <EditRow
                search={search}
                label="AUTOMATIC_APPLICATION_MAINTENANCE"
                value={get("automatic_application_maintenance") || "FALSE"}
                type="boolean"
                onSave={(v) => saveProp("automaticApplicationMaintenance", v)}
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

          <div style={SECTION_HEAD}>DESCRIBE APPLICATION PACKAGE</div>
          <table style={tableStyle}>
            <tbody>
              {infoRows.map((r) => (
                <InfoRow key={r.key} label={r.key} value={r.value} search={search} />
              ))}
            </tbody>
          </table>
        </>
      )}
    </Modal>
  );
}

// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useMemo } from "react";
import { App as AntApp, Form, Input, Segmented, Select } from "antd";
import { DatabaseOutlined } from "@ant-design/icons";
import {
  BuildCreatePostgresInstanceSQL,
  CreatePostgresInstance,
  ListIntegrations,
  ListNetworkPolicies,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as postgresinstance from "../../../bindings/thaw/internal/postgresinstance/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import CreateModalShell from "../shared/CreateModalShell";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";

interface Props {
  existingInstances: string[];
  onClose: () => void;
  onSuccess: () => void;
}

const COMPUTE_FAMILIES = [
  "BURST_XS", "BURST_S", "BURST_M",
  "STANDARD_M", "STANDARD_L", "STANDARD_XL", "STANDARD_2XL", "STANDARD_4XL",
  "HIGHMEM_L", "HIGHMEM_XL", "HIGHMEM_2XL", "HIGHMEM_4XL",
];

export default function CreatePostgresInstanceModal({ existingInstances, onClose, onSuccess }: Props) {
  const { modal, message } = AntApp.useApp();
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [mode, setMode] = useState<"new" | "fork">("new");
  const [name, setName] = useState("");
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [forkSource, setForkSource] = useState("");
  const [forkTimeMode, setForkTimeMode] = useState("");
  const [forkTimeValue, setForkTimeValue] = useState("");
  const [computeFamily, setComputeFamily] = useState("STANDARD_M");
  const [storageSizeGb, setStorageSizeGb] = useState("100");
  const [authAuthority, setAuthAuthority] = useState("POSTGRES_OR_SNOWFLAKE");
  const [pgVersion, setPgVersion] = useState("17");
  const [networkPolicy, setNetworkPolicy] = useState("");
  const [highAvailability, setHighAvailability] = useState("FALSE");
  const [storageIntegration, setStorageIntegration] = useState("");
  const [pgSettings, setPgSettings] = useState("");
  const [comment, setComment] = useState("");

  const [npOptions, setNpOptions] = useState<{ value: string; label: string }[]>([]);
  const [siOptions, setSiOptions] = useState<{ value: string; label: string }[]>([]);

  useMcpFormSync("create-postgres-instance", form, { kind: "POSTGRES INSTANCE" });

  useEffect(() => {
    let active = true;
    ListNetworkPolicies()
      .then((rows) => { if (active) setNpOptions((rows ?? []).map((r) => ({ value: r.name, label: r.name }))); })
      .catch(() => {});
    ListIntegrations("STORAGE")
      .then((rows) => { if (active) setSiOptions((rows ?? []).map((r) => ({ value: r.name, label: r.name }))); })
      .catch(() => {});
    return () => { active = false; };
  }, []);

  const params: postgresinstance.CreateParams = useMemo(() => ({
    name: name.trim(),
    caseSensitive,
    forkSource: mode === "fork" ? forkSource.trim() : "",
    forkTimeMode: mode === "fork" ? forkTimeMode : "",
    forkTimeValue: mode === "fork" ? forkTimeValue.trim() : "",
    computeFamily: computeFamily.trim(),
    storageSizeGb: storageSizeGb.trim(),
    authenticationAuthority: mode === "new" ? authAuthority : "",
    postgresVersion: mode === "new" ? pgVersion : "",
    networkPolicy: mode === "new" ? networkPolicy.trim() : "",
    highAvailability,
    storageIntegration: mode === "new" ? storageIntegration.trim() : "",
    postgresSettings: pgSettings.trim(),
    comment: comment.trim(),
  }), [
    name, caseSensitive, mode, forkSource, forkTimeMode, forkTimeValue,
    computeFamily, storageSizeGb, authAuthority, pgVersion, networkPolicy,
    highAvailability, storageIntegration, pgSettings, comment,
  ]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreatePostgresInstanceSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    const statusMsg = await CreatePostgresInstance(params);
    message.success(`Postgres instance "${params.name}" created.`);
    onSuccess();
    onClose();
    if (statusMsg && statusMsg.trim()) {
      modal.info({
        title: `Postgres Instance "${params.name}" Created`,
        width: 560,
        content: (
          <div>
            <div style={{ marginBottom: 8, fontSize: 12 }}>
              Snowflake returned the following initialization output (save any initial credentials now):
            </div>
            <pre
              style={{
                background: "var(--bg)",
                padding: 10,
                borderRadius: 6,
                fontSize: 11,
                fontFamily: "monospace",
                whiteSpace: "pre-wrap",
                wordBreak: "break-all",
                userSelect: "text",
                WebkitUserSelect: "text",
              } as React.CSSProperties}
            >
              {statusMsg}
            </pre>
          </div>
        ),
        okText: "Copy & Close",
        onOk: () => ClipboardSetText(statusMsg).then(() => message.success("Copied output to clipboard")),
      });
    }
  });

  return (
    <CreateModalShell
      icon={<DatabaseOutlined />}
      title="Create Postgres Instance"
      error={error}
      errorTitle="Postgres instance creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(previewSql)}
      width={660}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <Form.Item label="Creation Mode">
          <Segmented
            value={mode}
            onChange={(v) => {
              const next = v as "new" | "fork";
              setMode(next);
              if (next === "fork") {
                setComputeFamily("");
                setStorageSizeGb("");
                setHighAvailability("");
              } else {
                if (!computeFamily) setComputeFamily("STANDARD_M");
                if (!storageSizeGb) setStorageSizeGb("100");
                if (!highAvailability) setHighAvailability("FALSE");
              }
            }}
            options={[
              { label: "New Instance", value: "new" },
              { label: "Fork Existing Instance", value: "fork" },
            ]}
          />
        </Form.Item>

        <Form.Item label="Instance Name" required style={{ marginBottom: 4 }}>
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="pg_prod" />
        </Form.Item>
        <Form.Item style={{ marginBottom: 12 }}>
          <ObjectNameCaseControl
            name={name}
            caseSensitive={caseSensitive}
            onCaseSensitiveChange={setCaseSensitive}
            quotedIdentifiersIgnoreCase={quotedIgnoreCase}
          />
        </Form.Item>

        {mode === "fork" && (
          <>
            <Form.Item label="Source Instance (FORK)" required>
              <Select
                showSearch
                allowClear
                value={forkSource || undefined}
                onChange={(v) => setForkSource(v ?? "")}
                options={existingInstances.map((n) => ({ value: n, label: n }))}
                placeholder="Select source Postgres instance…"
              />
            </Form.Item>
            <div style={{ display: "grid", gridTemplateColumns: "220px 1fr", gap: 12 }}>
              <Form.Item label="Point-in-time (optional)">
                <Select
                  allowClear
                  value={forkTimeMode || undefined}
                  onChange={(v) => setForkTimeMode(v ?? "")}
                  placeholder="Latest state"
                  options={[
                    { value: "AT_TIMESTAMP", label: "AT (TIMESTAMP => …)" },
                    { value: "BEFORE_TIMESTAMP", label: "BEFORE (TIMESTAMP => …)" },
                    { value: "AT_OFFSET", label: "AT (OFFSET => seconds)" },
                    { value: "BEFORE_OFFSET", label: "BEFORE (OFFSET => seconds)" },
                  ]}
                />
              </Form.Item>
              {forkTimeMode && (
                <Form.Item label={forkTimeMode.includes("OFFSET") ? "Offset (negative seconds)" : "Timestamp"} required>
                  <Input
                    value={forkTimeValue}
                    onChange={(e) => setForkTimeValue(e.target.value)}
                    placeholder={forkTimeMode.includes("OFFSET") ? "-300" : "2026-06-01 00:00:00 +0000"}
                    style={{ fontFamily: "monospace" }}
                  />
                </Form.Item>
              )}
            </div>
          </>
        )}

        <div style={{ display: "grid", gridTemplateColumns: "1fr 140px 140px", gap: 12 }}>
          <Form.Item label="COMPUTE_FAMILY" required={mode === "new"}>
            <Select
              showSearch
              allowClear={mode === "fork"}
              value={computeFamily || undefined}
              onChange={(v) => setComputeFamily(v ?? "")}
              placeholder={mode === "fork" ? "Inherit from source" : "STANDARD_M"}
              options={COMPUTE_FAMILIES.map((f) => ({ value: f, label: f }))}
            />
          </Form.Item>
          <Form.Item label="STORAGE_SIZE_GB" required={mode === "new"}>
            <Input
              value={storageSizeGb}
              onChange={(e) => setStorageSizeGb(e.target.value)}
              placeholder={mode === "fork" ? "Inherit" : "100"}
            />
          </Form.Item>
          <Form.Item label="HIGH_AVAILABILITY">
            <Select
              allowClear={mode === "fork"}
              value={highAvailability || undefined}
              onChange={(v) => setHighAvailability(v ?? "")}
              placeholder={mode === "fork" ? "Inherit" : "FALSE"}
              options={[
                { value: "FALSE", label: "FALSE" },
                { value: "TRUE", label: "TRUE" },
              ]}
            />
          </Form.Item>
        </div>

        {mode === "new" && (
          <>
            <div style={{ display: "grid", gridTemplateColumns: "1fr 140px", gap: 12 }}>
              <Form.Item label="AUTHENTICATION_AUTHORITY" required>
                <Select
                  value={authAuthority}
                  onChange={setAuthAuthority}
                  options={[
                    { value: "POSTGRES_OR_SNOWFLAKE", label: "POSTGRES_OR_SNOWFLAKE" },
                    { value: "POSTGRES", label: "POSTGRES" },
                  ]}
                />
              </Form.Item>
              <Form.Item label="POSTGRES_VERSION">
                <Select
                  allowClear
                  value={pgVersion || undefined}
                  onChange={(v) => setPgVersion(v ?? "")}
                  options={[
                    { value: "18", label: "18" },
                    { value: "17", label: "17" },
                    { value: "16", label: "16" },
                  ]}
                />
              </Form.Item>
            </div>

            <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12 }}>
              <Form.Item label="NETWORK_POLICY (optional)">
                <Select
                  showSearch
                  allowClear
                  value={networkPolicy || undefined}
                  onChange={(v) => setNetworkPolicy(v ?? "")}
                  options={npOptions}
                  placeholder="None"
                />
              </Form.Item>
              <Form.Item label="STORAGE_INTEGRATION (optional)">
                <Select
                  showSearch
                  allowClear
                  value={storageIntegration || undefined}
                  onChange={(v) => setStorageIntegration(v ?? "")}
                  options={siOptions}
                  placeholder="None"
                />
              </Form.Item>
            </div>
          </>
        )}

        <Form.Item label="POSTGRES_SETTINGS JSON (optional)">
          <Input
            value={pgSettings}
            onChange={(e) => setPgSettings(e.target.value)}
            placeholder='{"max_connections": 200}'
            style={{ fontFamily: "monospace" }}
          />
        </Form.Item>

        <Form.Item label="Comment (optional)">
          <Input value={comment} onChange={(e) => setComment(e.target.value)} placeholder="Optional description…" />
        </Form.Item>

        <SqlPreview sql={previewSql} placeholder="-- Enter instance name and configuration" />
      </Form>
    </CreateModalShell>
  );
}

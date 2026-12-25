// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useMemo } from "react";
import { Checkbox, Form, Input, Segmented, Select, message } from "antd";
import { CopyOutlined } from "@ant-design/icons";
import {
  BuildCreateReplicationGroupSQL,
  CreateReplicationGroup,
  ListExternalVolumes,
  ListNotificationIntegrations,
  ListShares,
} from "../../../bindings/thaw/internal/app/accountservice";
import { ListDatabases } from "../../../bindings/thaw/internal/app/objectsservice";
import type * as replicationgroup from "../../../bindings/thaw/internal/replicationgroup/models";
import CreateModalShell from "../shared/CreateModalShell";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";
import {
  REPLICATION_INTEGRATION_TYPES,
  REPLICATION_OBJECT_TYPES,
} from "./accountObjectUtils";

interface Props {
  onClose: () => void;
  onSuccess: () => void;
}

export default function CreateReplicationGroupModal({ onClose, onSuccess }: Props) {
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [mode, setMode] = useState<"primary" | "replica">("primary");
  const [name, setName] = useState("");
  const [ifNotExists, setIfNotExists] = useState(false);
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [replicaOf, setReplicaOf] = useState("");

  const [objectTypes, setObjectTypes] = useState<string[]>(["DATABASES"]);
  const [allowedDatabases, setAllowedDatabases] = useState<string[]>([]);
  const [allowedExternalVolumes, setAllowedExternalVolumes] = useState<string[]>([]);
  const [allowedShares, setAllowedShares] = useState<string[]>([]);
  const [allowedIntegrationTypes, setAllowedIntegrationTypes] = useState<string[]>([]);
  const [allowedAccounts, setAllowedAccounts] = useState<string[]>([]);
  const [ignoreEditionCheck, setIgnoreEditionCheck] = useState(false);
  const [replicationSchedule, setReplicationSchedule] = useState("");
  const [errorIntegration, setErrorIntegration] = useState("");

  const [dbOptions, setDbOptions] = useState<string[]>([]);
  const [volOptions, setVolOptions] = useState<string[]>([]);
  const [shareOptions, setShareOptions] = useState<string[]>([]);
  const [notifOptions, setNotifOptions] = useState<string[]>([]);

  useEffect(() => {
    ListDatabases().then((v) => setDbOptions(v ?? [])).catch(() => {});
    ListExternalVolumes().then((v) => setVolOptions(v ?? [])).catch(() => {});
    ListShares().then((v) => setShareOptions(v ?? [])).catch(() => {});
    ListNotificationIntegrations().then((v) => setNotifOptions(v ?? [])).catch(() => {});
  }, []);

  useMcpFormSync("create-replication-group", form, { kind: "REPLICATION GROUP" });

  const hasDatabases = objectTypes.includes("DATABASES");
  const hasExternalVolumes = objectTypes.includes("EXTERNAL VOLUMES");
  const hasShares = objectTypes.includes("SHARES");
  const hasIntegrations = objectTypes.includes("INTEGRATIONS");

  const params: replicationgroup.CreateParams = useMemo(() => ({
    name: name.trim(),
    ifNotExists,
    caseSensitive,
    asReplica: mode === "replica",
    replicaOf: replicaOf.trim(),
    objectTypes,
    allowedDatabases: hasDatabases ? allowedDatabases : [],
    allowedExternalVolumes: hasExternalVolumes ? allowedExternalVolumes : [],
    allowedShares: hasShares ? allowedShares : [],
    allowedIntegrationTypes: hasIntegrations ? allowedIntegrationTypes : [],
    allowedAccounts,
    ignoreEditionCheck,
    replicationSchedule: replicationSchedule.trim(),
    errorIntegration: errorIntegration.trim(),
  }), [
    name, ifNotExists, caseSensitive, mode, replicaOf,
    objectTypes, hasDatabases, allowedDatabases,
    hasExternalVolumes, allowedExternalVolumes,
    hasShares, allowedShares,
    hasIntegrations, allowedIntegrationTypes,
    allowedAccounts, ignoreEditionCheck,
    replicationSchedule, errorIntegration,
  ]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreateReplicationGroupSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    await CreateReplicationGroup(params);
    message.success(`Replication group "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  return (
    <CreateModalShell
      icon={<CopyOutlined />}
      title="Create Replication Group"
      error={error}
      errorTitle="Replication group creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(previewSql)}
      width={680}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <Form.Item label="Role">
          <Segmented
            value={mode}
            onChange={(v) => setMode(v as "primary" | "replica")}
            options={[
              { label: "Primary Replication Group", value: "primary" },
              { label: "Secondary (AS REPLICA OF)", value: "replica" },
            ]}
          />
        </Form.Item>

        <div style={{ display: "grid", gridTemplateColumns: "1fr auto", gap: "0 16px", alignItems: "end" }}>
          <Form.Item label="Replication Group Name" required style={{ marginBottom: 4 }}>
            <Input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="analytics_replication_group"
            />
          </Form.Item>
          <Form.Item style={{ marginBottom: 4 }}>
            <Checkbox checked={ifNotExists} onChange={(e) => setIfNotExists(e.target.checked)}>
              IF NOT EXISTS
            </Checkbox>
          </Form.Item>
        </div>

        <Form.Item style={{ marginBottom: 12 }}>
          <ObjectNameCaseControl
            name={name}
            caseSensitive={caseSensitive}
            onCaseSensitiveChange={setCaseSensitive}
            quotedIdentifiersIgnoreCase={quotedIgnoreCase}
          />
        </Form.Item>

        {mode === "replica" ? (
          <Form.Item
            label="Source Primary Group (AS REPLICA OF)"
            required
            tooltip="Three-part reference: <org_name>.<source_account_name>.<replication_group_name>"
          >
            <Input
              value={replicaOf}
              onChange={(e) => setReplicaOf(e.target.value)}
              placeholder="MYORG.PROD_ACCOUNT.ANALYTICS_REPLICATION_GROUP"
              style={{ fontFamily: "monospace" }}
            />
          </Form.Item>
        ) : (
          <>
            <Form.Item label="Object Types (OBJECT_TYPES)" required>
              <Select
                mode="multiple"
                allowClear
                value={objectTypes}
                onChange={setObjectTypes}
                options={REPLICATION_OBJECT_TYPES.map((t) => ({ value: t, label: t }))}
                placeholder="Select object types to replicate…"
              />
            </Form.Item>

            {hasDatabases && (
              <Form.Item label="Allowed Databases (ALLOWED_DATABASES)">
                <Select
                  mode="tags"
                  showSearch
                  allowClear
                  value={allowedDatabases}
                  onChange={setAllowedDatabases}
                  options={dbOptions.map((d) => ({ value: d, label: d }))}
                  placeholder="Select or type databases…"
                />
              </Form.Item>
            )}

            {hasExternalVolumes && (
              <Form.Item
                label="Allowed External Volumes (ALLOWED_EXTERNAL_VOLUMES)"
                tooltip="Select specific external volumes or enter ALL."
              >
                <Select
                  mode="tags"
                  showSearch
                  allowClear
                  value={allowedExternalVolumes}
                  onChange={setAllowedExternalVolumes}
                  options={[
                    { value: "ALL", label: "ALL" },
                    ...volOptions.map((v) => ({ value: v, label: v })),
                  ]}
                  placeholder="Select external volumes or ALL…"
                />
              </Form.Item>
            )}

            {hasShares && (
              <Form.Item label="Allowed Shares (ALLOWED_SHARES)">
                <Select
                  mode="tags"
                  showSearch
                  allowClear
                  value={allowedShares}
                  onChange={setAllowedShares}
                  options={shareOptions.map((s) => ({ value: s, label: s }))}
                  placeholder="Select or type outbound shares…"
                />
              </Form.Item>
            )}

            {hasIntegrations && (
              <Form.Item label="Allowed Integration Types (ALLOWED_INTEGRATION_TYPES)">
                <Select
                  mode="multiple"
                  allowClear
                  value={allowedIntegrationTypes}
                  onChange={setAllowedIntegrationTypes}
                  options={REPLICATION_INTEGRATION_TYPES.map((t) => ({ value: t, label: t }))}
                  placeholder="Select integration categories…"
                />
              </Form.Item>
            )}

            <Form.Item
              label="Allowed Target Accounts (ALLOWED_ACCOUNTS)"
              required
              tooltip="Target accounts in <org_name>.<account_name> format. Press Enter or comma to add."
            >
              <Select
                mode="tags"
                allowClear
                tokenSeparators={[",", "\n", " "]}
                value={allowedAccounts}
                onChange={setAllowedAccounts}
                placeholder="e.g. MYORG.READ_ACCOUNT"
              />
            </Form.Item>

            <Form.Item style={{ marginBottom: 12 }}>
              <Checkbox
                checked={ignoreEditionCheck}
                onChange={(e) => setIgnoreEditionCheck(e.target.checked)}
              >
                IGNORE EDITION CHECK (allow replicating to lower-edition accounts)
              </Checkbox>
            </Form.Item>

            <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12 }}>
              <Form.Item
                label="Replication Schedule (optional)"
                tooltip="Examples: '30 MINUTE' or 'USING CRON 0 2 * * * UTC'"
              >
                <Input
                  value={replicationSchedule}
                  onChange={(e) => setReplicationSchedule(e.target.value)}
                  placeholder="30 MINUTE or USING CRON 0 2 * * * UTC"
                />
              </Form.Item>
              <Form.Item label="Error Integration (optional)">
                <Select
                  showSearch
                  allowClear
                  value={errorIntegration || undefined}
                  onChange={(v) => setErrorIntegration(v ?? "")}
                  options={notifOptions.map((n) => ({ value: n, label: n }))}
                  placeholder="Select notification integration…"
                />
              </Form.Item>
            </div>
          </>
        )}

        <SqlPreview
          sql={previewSql}
          placeholder={
            mode === "replica"
              ? "-- Enter name and <org>.<account>.<group> source"
              : "-- Enter name, object types, and allowed accounts"
          }
        />
      </Form>
    </CreateModalShell>
  );
}

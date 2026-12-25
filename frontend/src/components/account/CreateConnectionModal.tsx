// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useMemo } from "react";
import { Checkbox, Form, Input, Segmented, message } from "antd";
import { GlobalOutlined } from "@ant-design/icons";
import {
  BuildCreateSnowflakeConnectionSQL,
  CreateSnowflakeConnection,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as sfconnection from "../../../bindings/thaw/internal/sfconnection/models";
import CreateModalShell from "../shared/CreateModalShell";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";

interface Props {
  onClose: () => void;
  onSuccess: () => void;
}

export default function CreateConnectionModal({ onClose, onSuccess }: Props) {
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [mode, setMode] = useState<"primary" | "replica">("primary");
  const [name, setName] = useState("");
  const [ifNotExists, setIfNotExists] = useState(false);
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [replicaOf, setReplicaOf] = useState("");
  const [comment, setComment] = useState("");

  useMcpFormSync("create-connection", form, { kind: "CONNECTION" });

  const params: sfconnection.CreateParams = useMemo(() => ({
    name: name.trim(),
    ifNotExists,
    caseSensitive,
    asReplica: mode === "replica",
    replicaOf: replicaOf.trim(),
    comment: comment.trim(),
  }), [name, ifNotExists, caseSensitive, mode, replicaOf, comment]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreateSnowflakeConnectionSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    await CreateSnowflakeConnection(params);
    message.success(`Connection "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  return (
    <CreateModalShell
      icon={<GlobalOutlined />}
      title="Create Connection"
      error={error}
      errorTitle="Connection creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(previewSql)}
      width={600}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <Form.Item label="Role">
          <Segmented
            value={mode}
            onChange={(v) => setMode(v as "primary" | "replica")}
            options={[
              { label: "Primary Connection", value: "primary" },
              { label: "Secondary (AS REPLICA OF)", value: "replica" },
            ]}
          />
        </Form.Item>

        <div style={{ display: "grid", gridTemplateColumns: "1fr auto", gap: "0 16px", alignItems: "end" }}>
          <Form.Item label="Connection Name" required style={{ marginBottom: 4 }}>
            <Input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="prod_client_redirect"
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

        {mode === "replica" && (
          <Form.Item
            label="Primary Connection (AS REPLICA OF)"
            required
            tooltip="Three-part reference: <org_name>.<source_account_name>.<connection_name>"
          >
            <Input
              value={replicaOf}
              onChange={(e) => setReplicaOf(e.target.value)}
              placeholder="MYORG.PROD_ACCOUNT.PROD_CLIENT_REDIRECT"
              style={{ fontFamily: "monospace" }}
            />
          </Form.Item>
        )}

        <Form.Item label="Comment (optional)">
          <Input
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder="Optional description…"
          />
        </Form.Item>

        <SqlPreview
          sql={previewSql}
          placeholder={
            mode === "replica"
              ? "-- Enter name and <org>.<account>.<connection> source"
              : "-- Enter a connection name"
          }
        />
      </Form>
    </CreateModalShell>
  );
}

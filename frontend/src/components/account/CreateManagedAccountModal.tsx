// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useMemo } from "react";
import { Alert, Form, Input, Tag, message } from "antd";
import { UsergroupAddOutlined } from "@ant-design/icons";
import {
  BuildCreateManagedAccountSQL,
  CreateManagedAccount,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as managedaccount from "../../../bindings/thaw/internal/managedaccount/models";
import CreateModalShell from "../shared/CreateModalShell";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";
import { maskManagedAccountPreviewParams } from "./accountObjectUtils";

interface Props {
  onClose: () => void;
  onSuccess: () => void;
}

export default function CreateManagedAccountModal({ onClose, onSuccess }: Props) {
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [name, setName] = useState("");
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [adminName, setAdminName] = useState("");
  const [adminPassword, setAdminPassword] = useState("");
  const [comment, setComment] = useState("");

  useMcpFormSync("create-managed-account", form, { kind: "MANAGED ACCOUNT" });

  const params: managedaccount.CreateParams = useMemo(() => ({
    name: name.trim(),
    caseSensitive,
    adminName: adminName.trim(),
    adminPassword,
    comment: comment.trim(),
  }), [name, caseSensitive, adminName, adminPassword, comment]);

  const previewParams = useMemo(() => maskManagedAccountPreviewParams(params), [params]);

  const previewSql = useSqlPreview(
    () => (previewParams.name && previewParams.adminName && previewParams.adminPassword
      ? BuildCreateManagedAccountSQL(previewParams)
      : ""),
    [previewParams],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    await CreateManagedAccount(params);
    message.success(`Managed reader account "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  return (
    <CreateModalShell
      icon={<UsergroupAddOutlined />}
      title="Create Reader Account"
      error={error}
      errorTitle="Managed account creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(params.adminName) && Boolean(params.adminPassword) && Boolean(previewSql)}
      width={580}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Alert
        type="info"
        showIcon
        message="Managed accounts are created in the same cloud and region as the provider account with TYPE = READER."
        style={{ marginBottom: 14 }}
      />

      <Form form={form} layout="vertical" size="small">
        <Form.Item label="Account Name" required style={{ marginBottom: 4 }}>
          <Input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="partner_reader_account"
          />
        </Form.Item>
        <Form.Item style={{ marginBottom: 12 }}>
          <ObjectNameCaseControl
            name={name}
            caseSensitive={caseSensitive}
            onCaseSensitiveChange={setCaseSensitive}
            quotedIdentifiersIgnoreCase={quotedIgnoreCase}
          />
        </Form.Item>

        <Form.Item label="Account Type">
          <Tag>READER</Tag>
        </Form.Item>

        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12 }}>
          <Form.Item
            label="Admin Username (ADMIN_NAME)"
            required
            tooltip="Initial ACCOUNTADMIN user created inside the reader account."
          >
            <Input
              value={adminName}
              onChange={(e) => setAdminName(e.target.value)}
              placeholder="reader_admin"
              autoComplete="off"
            />
          </Form.Item>
          <Form.Item
            label="Admin Password (ADMIN_PASSWORD)"
            required
            tooltip="Initial password for the reader account administrator (masked in SQL preview)."
          >
            <Input.Password
              value={adminPassword}
              onChange={(e) => setAdminPassword(e.target.value)}
              placeholder="Strong password…"
              autoComplete="new-password"
            />
          </Form.Item>
        </div>

        <Form.Item label="Comment (optional)">
          <Input
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder="Optional description…"
          />
        </Form.Item>

        <SqlPreview
          sql={previewSql}
          placeholder="-- Enter account name, admin username, and admin password"
        />
      </Form>
    </CreateModalShell>
  );
}

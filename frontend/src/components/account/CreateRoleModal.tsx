// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useMemo } from "react";
import { Form, Input, message } from "antd";
import { TeamOutlined } from "@ant-design/icons";
import {
  BuildCreateRoleSQL,
  CreateRole,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as role from "../../../bindings/thaw/internal/role/models";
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

export default function CreateRoleModal({ onClose, onSuccess }: Props) {
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [name, setName] = useState("");
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [orReplace, setOrReplace] = useState(false);
  const [ifNotExists, setIfNotExists] = useState(false);
  const [comment, setComment] = useState("");

  useMcpFormSync("create-role", form, { kind: "ROLE" });

  const params: role.CreateParams = useMemo(() => ({
    name: name.trim(),
    orReplace,
    ifNotExists,
    caseSensitive,
    comment: comment.trim(),
  }), [name, orReplace, ifNotExists, caseSensitive, comment]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreateRoleSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    await CreateRole(params);
    message.success(`Role "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  return (
    <CreateModalShell
      icon={<TeamOutlined />}
      title="Create Role"
      error={error}
      errorTitle="Role creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(previewSql)}
      width={540}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <NameWithReplaceOptions
          label="Role Name"
          placeholder="analyst_role"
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

        <Form.Item label="Comment (optional)">
          <Input.TextArea
            rows={2}
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder="Optional description…"
          />
        </Form.Item>

        <SqlPreview sql={previewSql} placeholder="-- Enter a role name" />
      </Form>
    </CreateModalShell>
  );
}

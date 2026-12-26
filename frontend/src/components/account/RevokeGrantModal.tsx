// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useMemo } from "react";
import { Alert, App as AntApp, Button, Checkbox, Form, Modal, Segmented, Space, Typography } from "antd";
import { DeleteOutlined } from "@ant-design/icons";
import {
  BuildRevokePrivilegeSQL,
  BuildRevokeRoleSQL,
  RevokePrivilege,
  RevokeRole,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as grants from "../../../bindings/thaw/internal/grants/models";
import SqlPreview from "../shared/SqlPreview";
import { useSqlPreview } from "../shared/createModalHooks";
import { isDatabaseRoleUsageParams } from "./grantUtils";

const { Text } = Typography;

export type RevokeRequest =
  | {
      kind: "role";
      params: grants.RoleGrantParams;
      summary: string;
    }
  | {
      kind: "privilege";
      params: grants.PrivilegeGrantParams;
      hasGrantOption: boolean;
      summary: string;
    };

interface Props {
  request: RevokeRequest;
  onClose: () => void;
  onSuccess: () => void;
}

/**
 * Confirmation modal for any REVOKE ROLE or REVOKE <privilege> action.
 * Always displays the exact backend-generated SQL preview before execution,
 * allows revoking only GRANT OPTION or selecting RESTRICT/CASCADE where
 * applicable, and surfaces Snowflake errors verbatim.
 */
export default function RevokeGrantModal({ request, onClose, onSuccess }: Props) {
  const { message } = AntApp.useApp();
  const [grantOptionOnly, setGrantOptionOnly] = useState(false);
  const [cascadeMode, setCascadeMode] = useState<string>("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const isDbRoleMembership = request.kind === "privilege" && isDatabaseRoleUsageParams(request.params);

  const effectivePrivParams: grants.PrivilegeGrantParams | null = useMemo(() => {
    if (request.kind !== "privilege") return null;
    if (isDbRoleMembership) {
      return {
        ...request.params,
        grantOptionOnly: false,
        cascadeMode: "",
      };
    }
    return {
      ...request.params,
      grantOptionOnly,
      cascadeMode: request.params.isFuture ? "" : cascadeMode,
    };
  }, [request, isDbRoleMembership, grantOptionOnly, cascadeMode]);

  const previewSql = useSqlPreview(
    () => {
      if (request.kind === "role") {
        return BuildRevokeRoleSQL(request.params);
      }
      return effectivePrivParams ? BuildRevokePrivilegeSQL(effectivePrivParams) : "";
    },
    [request, effectivePrivParams],
    { blankOnError: true },
  );

  const handleRevoke = async () => {
    setBusy(true);
    setError(null);
    try {
      if (request.kind === "role") {
        await RevokeRole(request.params);
        message.success(
          `Revoked role ${request.params.role} from ${request.params.granteeKind.toLowerCase()} ${request.params.granteeName}`,
        );
      } else if (effectivePrivParams) {
        await RevokePrivilege(effectivePrivParams);
        message.success(grantOptionOnly ? "Revoked grant option" : "Revoked privilege");
      }
      onSuccess();
      onClose();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <DeleteOutlined style={{ color: "#f85149" }} />
          <span>{request.kind === "role" ? "Revoke Role" : "Revoke Privilege"}</span>
        </Space>
      }
      onCancel={() => { if (!busy) onClose(); }}
      width={560}
      footer={
        <Space style={{ justifyContent: "flex-end", display: "flex" }}>
          <Button onClick={onClose} disabled={busy}>Cancel</Button>
          <Button
            type="primary"
            danger
            icon={<DeleteOutlined />}
            loading={busy}
            disabled={!previewSql}
            onClick={handleRevoke}
          >
            Revoke
          </Button>
        </Space>
      }
    >
      {error && (
        <Alert
          type="error"
          showIcon
          closable
          onClose={() => setError(null)}
          message="Failed to revoke"
          description={error}
          style={{ marginBottom: 12 }}
        />
      )}

      <Text style={{ display: "block", fontSize: 13, marginBottom: 12 }}>
        {request.summary}
      </Text>

      {request.kind === "privilege" && !isDbRoleMembership && (
        <Form layout="vertical" size="small" style={{ marginBottom: 8 }}>
          {request.hasGrantOption && (
            <Form.Item style={{ marginBottom: 8 }}>
              <Checkbox
                checked={grantOptionOnly}
                onChange={(e) => setGrantOptionOnly(e.target.checked)}
              >
                Revoke <code>GRANT OPTION</code> only (keep the privilege itself)
              </Checkbox>
            </Form.Item>
          )}
          {!request.params.isFuture && (
            <Form.Item
              label="Dependent grants"
              style={{ marginBottom: 8 }}
              help={
                <span style={{ fontSize: 11 }}>
                  RESTRICT fails if dependent re-grants exist; CASCADE also revokes them.
                </span>
              }
            >
              <Segmented
                size="small"
                value={cascadeMode}
                onChange={(v) => setCascadeMode(String(v))}
                options={[
                  { value: "", label: "Default" },
                  { value: "RESTRICT", label: "RESTRICT" },
                  { value: "CASCADE", label: "CASCADE" },
                ]}
              />
            </Form.Item>
          )}
        </Form>
      )}

      <SqlPreview sql={previewSql} label="SQL Preview" />
    </Modal>
  );
}

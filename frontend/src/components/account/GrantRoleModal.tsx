// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useMemo } from "react";
import { App as AntApp, Form, Input, Segmented, Select } from "antd";
import { SafetyOutlined } from "@ant-design/icons";
import {
  BuildGrantRoleSQL,
  GrantRole,
  ListUsers,
} from "../../../bindings/thaw/internal/app/accountservice";
import { ListRoles } from "../../../bindings/thaw/internal/app/connectionservice";
import type * as grants from "../../../bindings/thaw/internal/grants/models";
import CreateModalShell from "../shared/CreateModalShell";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useSqlPreview } from "../shared/createModalHooks";

export interface GrantRoleModalProps {
  /** Pre-selected role name. */
  initialRole?: string;
  /** Lock the role picker (e.g. when opened from a specific role's Grants tab). */
  lockRole?: boolean;
  /** Initial grantee kind ("USER" or "ROLE"). Defaults to "USER". */
  initialGranteeKind?: "USER" | "ROLE";
  /** Lock the grantee kind toggle. */
  lockGranteeKind?: boolean;
  /** Pre-selected grantee (user or role name). */
  initialGranteeName?: string;
  /** Lock the grantee picker (e.g. when opened from a specific user's Properties modal). */
  lockGrantee?: boolean;
  /** Optional custom title override. */
  title?: string;
  onClose: () => void;
  onSuccess: () => void;
}

/**
 * Explicit dialog for `GRANT ROLE "<role>" TO { USER | ROLE } "<grantee>"` with
 * live backend-generated SQL preview and verbatim Snowflake error reporting.
 */
export default function GrantRoleModal({
  initialRole = "",
  lockRole = false,
  initialGranteeKind = "USER",
  lockGranteeKind = false,
  initialGranteeName = "",
  lockGrantee = false,
  title,
  onClose,
  onSuccess,
}: GrantRoleModalProps) {
  const { message } = AntApp.useApp();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [role, setRole] = useState(initialRole);
  const [granteeKind, setGranteeKind] = useState<"USER" | "ROLE">(initialGranteeKind);
  const [granteeName, setGranteeName] = useState(initialGranteeName);
  const [manualGrantee, setManualGrantee] = useState(false);

  const [roles, setRoles] = useState<string[]>([]);
  const [users, setUsers] = useState<string[]>([]);
  const [loadingRoles, setLoadingRoles] = useState(false);
  const [loadingUsers, setLoadingUsers] = useState(false);

  useEffect(() => {
    let active = true;
    setLoadingRoles(true);
    ListRoles()
      .then((r) => { if (active) setRoles((r ?? []).slice().sort((a, b) => a.localeCompare(b))); })
      .catch(() => {})
      .finally(() => { if (active) setLoadingRoles(false); });
    return () => { active = false; };
  }, []);

  useEffect(() => {
    if (granteeKind !== "USER" || lockGrantee) return;
    let active = true;
    setLoadingUsers(true);
    ListUsers()
      .then((u) => {
        if (!active) return;
        setUsers((u ?? []).map((x) => x.name).sort((a, b) => a.localeCompare(b)));
      })
      .catch(() => {
        // Roles without SHOW USERS privilege can still enter a user name manually.
        if (active) setManualGrantee(true);
      })
      .finally(() => { if (active) setLoadingUsers(false); });
    return () => { active = false; };
  }, [granteeKind, lockGrantee]);

  const params: grants.RoleGrantParams = useMemo(() => ({
    role: role.trim(),
    granteeKind,
    granteeName: granteeName.trim(),
  }), [role, granteeKind, granteeName]);

  const previewSql = useSqlPreview(
    () => (params.role && params.granteeName ? BuildGrantRoleSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 60 },
  );

  const handleSubmit = () => submit(async () => {
    await GrantRole(params);
    message.success(`Granted role ${params.role} to ${params.granteeKind.toLowerCase()} ${params.granteeName}`);
    onSuccess();
    onClose();
  });

  const roleOptions = useMemo(() => {
    const list = roles.slice();
    if (role && !list.includes(role)) list.unshift(role);
    return list.map((r) => ({ value: r, label: r }));
  }, [roles, role]);

  const granteeOptions = useMemo(() => {
    const base = granteeKind === "USER" ? users : roles.filter((r) => r !== role);
    const list = base.slice();
    if (granteeName && !list.includes(granteeName)) list.unshift(granteeName);
    return list.map((n) => ({ value: n, label: n }));
  }, [granteeKind, users, roles, role, granteeName]);

  const modalTitle = title ?? (
    lockGrantee && granteeKind === "USER"
      ? `Grant Role to User: ${initialGranteeName}`
      : lockGrantee && granteeKind === "ROLE"
        ? `Grant Child Role to: ${initialGranteeName}`
        : lockRole
          ? `Grant Role: ${initialRole}`
          : "Grant Role"
  );

  return (
    <CreateModalShell
      icon={<SafetyOutlined />}
      title={modalTitle}
      okText="Grant Role"
      error={error}
      errorTitle="Failed to grant role"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.role && params.granteeName && previewSql)}
      width={540}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form layout="vertical" size="small">
        <Form.Item label="Role to grant" required>
          {lockRole ? (
            <Input value={role} disabled style={{ fontFamily: "monospace" }} />
          ) : (
            <Select
              showSearch
              allowClear
              loading={loadingRoles}
              value={role || undefined}
              onChange={(v) => setRole(v ?? "")}
              placeholder="Select a role…"
              options={roleOptions}
              style={{ width: "100%" }}
            />
          )}
        </Form.Item>

        {!lockGranteeKind && (
          <Form.Item label="Grant to">
            <Segmented
              value={granteeKind}
              onChange={(v) => {
                const next = v as "USER" | "ROLE";
                setGranteeKind(next);
                if (!lockGrantee) {
                  setGranteeName("");
                  setManualGrantee(false);
                }
              }}
              options={[
                { value: "USER", label: "User" },
                { value: "ROLE", label: "Role" },
              ]}
            />
          </Form.Item>
        )}

        <Form.Item
          label={granteeKind === "USER" ? "Target user" : "Target parent role"}
          required
          extra={
            !lockGrantee && granteeKind === "USER" && manualGrantee ? (
              <span style={{ fontSize: 11 }}>
                Could not list users with your current role — enter the exact user name manually.
              </span>
            ) : undefined
          }
        >
          {lockGrantee ? (
            <Input value={granteeName} disabled style={{ fontFamily: "monospace" }} />
          ) : manualGrantee && granteeKind === "USER" ? (
            <Input
              value={granteeName}
              onChange={(e) => setGranteeName(e.target.value)}
              placeholder="Enter exact user name…"
            />
          ) : (
            <Select
              showSearch
              allowClear
              loading={granteeKind === "USER" ? loadingUsers : loadingRoles}
              value={granteeName || undefined}
              onChange={(v) => setGranteeName(v ?? "")}
              placeholder={granteeKind === "USER" ? "Select a user…" : "Select a parent role…"}
              options={granteeOptions}
              style={{ width: "100%" }}
            />
          )}
        </Form.Item>

        <SqlPreview sql={previewSql} placeholder="-- Select a role and grantee" />
      </Form>
    </CreateModalShell>
  );
}

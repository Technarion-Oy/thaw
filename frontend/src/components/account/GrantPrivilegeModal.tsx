// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useMemo } from "react";
import { App as AntApp, Checkbox, Form, Input, Segmented, Select, Space, Typography } from "antd";
import { SafetyCertificateOutlined } from "@ant-design/icons";
import {
  BuildGrantPrivilegeSQL,
  GetGrantObjectTypeSpecs,
  GrantPrivilege,
} from "../../../bindings/thaw/internal/app/accountservice";
import { ListRoles, ListWarehouses } from "../../../bindings/thaw/internal/app/connectionservice";
import { ListDatabases, ListSchemas } from "../../../bindings/thaw/internal/app/objectsservice";
import type * as grants from "../../../bindings/thaw/internal/grants/models";
import CreateModalShell from "../shared/CreateModalShell";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useSqlPreview } from "../shared/createModalHooks";
import { formatObjectTargetLabel } from "./grantUtils";

const { Text } = Typography;

export interface GrantPrivilegeModalProps {
  /** Pre-populated target object (e.g. when opened from ObjectGrantsModal). */
  initialTarget?: grants.ObjectTarget;
  /** Lock the target object (still allows switching Current vs Future on DATABASE/SCHEMA). */
  lockTarget?: boolean;
  /** Open directly in Future Grants mode (valid when target is DATABASE or SCHEMA, or unlocked). */
  initialIsFuture?: boolean;
  /** Pre-selected grantee role (e.g. when opened from RolePropertiesModal). */
  initialGranteeRole?: string;
  /** Lock the grantee role picker. */
  lockGrantee?: boolean;
  onClose: () => void;
  onSuccess: () => void;
}

type TargetMode = "object" | "future";

/**
 * Explicit dialog for granting Snowflake privileges on an object, account, or
 * future objects in a database/schema, including WITH GRANT OPTION and live
 * backend-generated SQL preview.
 */
export default function GrantPrivilegeModal({
  initialTarget,
  lockTarget = false,
  initialIsFuture = false,
  initialGranteeRole = "",
  lockGrantee = false,
  onClose,
  onSuccess,
}: GrantPrivilegeModalProps) {
  const { message } = AntApp.useApp();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [specs, setSpecs] = useState<grants.ObjectTypeSpec[]>([]);
  const [roles, setRoles] = useState<string[]>([]);
  const [databases, setDatabases] = useState<string[]>([]);
  const [schemas, setSchemas] = useState<string[]>([]);
  const [warehouses, setWarehouses] = useState<string[]>([]);

  const lockedKind = (initialTarget?.objectType ?? "").toUpperCase();
  const lockedSupportsFuture = lockTarget && (lockedKind === "DATABASE" || lockedKind === "SCHEMA");

  const [mode, setMode] = useState<TargetMode>(initialIsFuture ? "future" : "object");
  const [objectType, setObjectType] = useState<string>(lockedKind || "TABLE");
  const [database, setDatabase] = useState<string>(initialTarget?.database ?? "");
  const [schema, setSchema] = useState<string>(initialTarget?.schema ?? "");
  const [objectName, setObjectName] = useState<string>(initialTarget?.name ?? "");
  const [objectArgs, setObjectArgs] = useState<string>(initialTarget?.args ?? "");

  const [futureScope, setFutureScope] = useState<"DATABASE" | "SCHEMA">(
    lockedKind === "SCHEMA" ? "SCHEMA" : "DATABASE",
  );
  const [futureObjectType, setFutureObjectType] = useState<string>("TABLE");

  const [privileges, setPrivileges] = useState<string[]>([]);
  const [granteeKind, setGranteeKind] = useState<string>("ROLE");
  const [granteeName, setGranteeName] = useState<string>(initialGranteeRole);
  const [withGrantOption, setWithGrantOption] = useState<boolean>(false);

  // Load static catalog & pickers once.
  useEffect(() => {
    let active = true;
    GetGrantObjectTypeSpecs()
      .then((s) => { if (active) setSpecs(s ?? []); })
      .catch(() => {});
    if (!lockGrantee) {
      ListRoles()
        .then((r) => { if (active) setRoles((r ?? []).slice().sort((a, b) => a.localeCompare(b))); })
        .catch(() => {});
    }
    if (!lockTarget) {
      ListDatabases()
        .then((d) => { if (active) setDatabases((d ?? []).slice().sort((a, b) => a.localeCompare(b))); })
        .catch(() => {});
      ListWarehouses()
        .then((w) => { if (active) setWarehouses((w ?? []).slice().sort((a, b) => a.localeCompare(b))); })
        .catch(() => {});
    }
    return () => { active = false; };
  }, [lockGrantee, lockTarget]);

  // Load schemas whenever database changes in unlocked mode.
  useEffect(() => {
    if (lockTarget || !database.trim()) {
      setSchemas([]);
      return;
    }
    let active = true;
    ListSchemas(database.trim())
      .then((s) => { if (active) setSchemas((s ?? []).slice().sort((a, b) => a.localeCompare(b))); })
      .catch(() => { if (active) setSchemas([]); });
    return () => { active = false; };
  }, [lockTarget, database]);

  const activeObjectType = mode === "future" ? futureObjectType : objectType;

  const activeSpec = useMemo(
    () => specs.find((s) => s.objectType === activeObjectType),
    [specs, activeObjectType],
  );

  const futureTypeOptions = useMemo(() => {
    return specs
      .filter((s) => (futureScope === "DATABASE" ? s.futureInDb : s.futureInSchema))
      .map((s) => ({ value: s.objectType, label: `${s.plural} (${s.objectType})` }));
  }, [specs, futureScope]);

  // If switching futureScope invalidates the selected futureObjectType (e.g. SCHEMAS in SCHEMA), reset to TABLE.
  useEffect(() => {
    if (mode !== "future" || futureTypeOptions.length === 0) return;
    if (!futureTypeOptions.some((o) => o.value === futureObjectType)) {
      setFutureObjectType("TABLE");
      setPrivileges([]);
    }
  }, [mode, futureScope, futureObjectType, futureTypeOptions]);

  const isDatabaseRoleTarget = mode === "object" && activeSpec?.scope === "DATABASE_ROLE";

  const privilegeOptions = useMemo(() => {
    const list = activeSpec?.privileges ?? [];
    if (isDatabaseRoleTarget) {
      return list.map((p) => ({ value: p, label: p }));
    }
    const opts = [{ value: "ALL PRIVILEGES", label: "ALL PRIVILEGES" }];
    for (const p of list) {
      opts.push({ value: p, label: p });
    }
    return opts;
  }, [activeSpec, isDatabaseRoleTarget]);

  const params: grants.PrivilegeGrantParams = useMemo(() => {
    const target: grants.ObjectTarget = lockTarget && initialTarget
      ? { ...initialTarget }
      : {
          objectType,
          database: database.trim(),
          schema: schema.trim(),
          name: objectName.trim(),
          args: objectArgs.trim(),
          rawName: "",
        };

    return {
      privileges,
      target,
      granteeKind,
      granteeName: granteeName.trim(),
      withGrantOption: isDatabaseRoleTarget ? false : withGrantOption,
      grantOptionOnly: false,
      cascadeMode: "",
      isFuture: mode === "future",
      futureScope: mode === "future" ? futureScope : "",
      futureObjectType: mode === "future" ? futureObjectType : "",
    };
  }, [
    privileges, lockTarget, initialTarget, objectType, database, schema,
    objectName, objectArgs, granteeKind, granteeName, withGrantOption,
    isDatabaseRoleTarget, mode, futureScope, futureObjectType,
  ]);

  const previewSql = useSqlPreview(
    () => {
      if (params.privileges?.length && params.granteeName) {
        return BuildGrantPrivilegeSQL(params);
      }
      return "";
    },
    [params],
    { blankOnError: true, debounceMs: 80 },
  );

  const handleSubmit = () => submit(async () => {
    await GrantPrivilege(params);
    message.success("Privilege granted");
    onSuccess();
    onClose();
  });

  const roleOptions = useMemo(() => {
    const list = roles.slice();
    if (granteeName && !list.includes(granteeName)) list.unshift(granteeName);
    return list.map((r) => ({ value: r, label: r }));
  }, [roles, granteeName]);

  const subtitle = lockTarget && initialTarget
    ? `${initialTarget.objectType}: ${formatObjectTargetLabel(initialTarget)}`
    : lockGrantee
      ? `to ROLE ${initialGranteeRole}`
      : undefined;

  const scope = activeSpec?.scope ?? "";

  return (
    <CreateModalShell
      icon={<SafetyCertificateOutlined />}
      title="Grant Privileges"
      subtitle={subtitle}
      okText="Grant"
      error={error}
      errorTitle="Failed to grant privilege"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean((params.privileges?.length ?? 0) > 0 && params.granteeName && previewSql)}
      width={620}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form layout="vertical" size="small">
        {/* Grant mode: Current object vs Future objects */}
        {(!lockTarget || lockedSupportsFuture) && (
          <Form.Item label="Grant scope">
            <Segmented
              value={mode}
              onChange={(v) => {
                setMode(v as TargetMode);
                setPrivileges([]);
              }}
              options={[
                {
                  value: "object",
                  label: lockTarget ? `This ${lockedKind.toLowerCase()}` : "Existing object / Account",
                },
                {
                  value: "future",
                  label: lockTarget
                    ? `Future objects in this ${lockedKind.toLowerCase()}`
                    : "Future objects",
                },
              ]}
            />
          </Form.Item>
        )}

        {/* Target selectors when unlocked */}
        {!lockTarget && mode === "object" && (
          <>
            <Form.Item label="Object type" required>
              <Select
                showSearch
                value={objectType}
                onChange={(v) => {
                  setObjectType(v);
                  setPrivileges(v === "DATABASE ROLE" ? ["USAGE"] : []);
                  setObjectName("");
                  setObjectArgs("");
                }}
                options={specs.map((s) => ({ value: s.objectType, label: s.objectType }))}
                style={{ width: "100%" }}
              />
            </Form.Item>

            {(scope === "DATABASE" || scope === "SCHEMA" || scope === "SCHEMA_OBJECT" || scope === "DATABASE_ROLE") && (
              <div style={{ display: "grid", gridTemplateColumns: scope === "DATABASE" ? "1fr" : "1fr 1fr", gap: "0 12px" }}>
                <Form.Item label="Database" required>
                  <Select
                    showSearch
                    allowClear
                    value={database || undefined}
                    onChange={(v) => { setDatabase(v ?? ""); setSchema(""); }}
                    placeholder="Select database…"
                    options={databases.map((d) => ({ value: d, label: d }))}
                    style={{ width: "100%" }}
                  />
                </Form.Item>
                {(scope === "SCHEMA" || scope === "SCHEMA_OBJECT") && (
                  <Form.Item label="Schema" required>
                    <Select
                      showSearch
                      allowClear
                      disabled={!database}
                      value={schema || undefined}
                      onChange={(v) => setSchema(v ?? "")}
                      placeholder={database ? "Select schema…" : "Select database first"}
                      options={schemas.map((s) => ({ value: s, label: s }))}
                      style={{ width: "100%" }}
                    />
                  </Form.Item>
                )}
                {scope === "DATABASE_ROLE" && (
                  <Form.Item label="Database role name" required>
                    <Input
                      value={objectName}
                      onChange={(e) => setObjectName(e.target.value)}
                      placeholder="Enter database role name…"
                    />
                  </Form.Item>
                )}
              </div>
            )}

            {scope === "ACCOUNT_OBJECT" && (
              <Form.Item label={`${objectType} name`} required>
                {objectType === "WAREHOUSE" && warehouses.length > 0 ? (
                  <Select
                    showSearch
                    allowClear
                    value={objectName || undefined}
                    onChange={(v) => setObjectName(v ?? "")}
                    placeholder="Select warehouse…"
                    options={warehouses.map((w) => ({ value: w, label: w }))}
                    style={{ width: "100%" }}
                  />
                ) : (
                  <Input
                    value={objectName}
                    onChange={(e) => setObjectName(e.target.value)}
                    placeholder={`Enter ${objectType.toLowerCase()} name…`}
                  />
                )}
              </Form.Item>
            )}

            {scope === "SCHEMA_OBJECT" && (
              <div style={{ display: "grid", gridTemplateColumns: activeSpec?.hasArgs ? "1fr 1fr" : "1fr", gap: "0 12px" }}>
                <Form.Item label={`${objectType} name`} required>
                  <Input
                    value={objectName}
                    onChange={(e) => setObjectName(e.target.value)}
                    placeholder={`Enter ${objectType.toLowerCase()} name…`}
                  />
                </Form.Item>
                {activeSpec?.hasArgs && (
                  <Form.Item
                    label="Argument types"
                    help={<span style={{ fontSize: 11 }}>Comma-separated types (e.g. NUMBER, VARCHAR), or empty for ()</span>}
                  >
                    <Input
                      value={objectArgs}
                      onChange={(e) => setObjectArgs(e.target.value)}
                      placeholder="e.g. NUMBER, VARCHAR"
                    />
                  </Form.Item>
                )}
              </div>
            )}
          </>
        )}

        {/* Future grant selectors */}
        {mode === "future" && (
          <>
            {!lockTarget && (
              <>
                <Form.Item label="Container level">
                  <Segmented
                    value={futureScope}
                    onChange={(v) => setFutureScope(v as "DATABASE" | "SCHEMA")}
                    options={[
                      { value: "DATABASE", label: "In Database" },
                      { value: "SCHEMA", label: "In Schema" },
                    ]}
                  />
                </Form.Item>
                <div style={{ display: "grid", gridTemplateColumns: futureScope === "DATABASE" ? "1fr" : "1fr 1fr", gap: "0 12px" }}>
                  <Form.Item label="Database" required>
                    <Select
                      showSearch
                      allowClear
                      value={database || undefined}
                      onChange={(v) => { setDatabase(v ?? ""); setSchema(""); }}
                      placeholder="Select database…"
                      options={databases.map((d) => ({ value: d, label: d }))}
                      style={{ width: "100%" }}
                    />
                  </Form.Item>
                  {futureScope === "SCHEMA" && (
                    <Form.Item label="Schema" required>
                      <Select
                        showSearch
                        allowClear
                        disabled={!database}
                        value={schema || undefined}
                        onChange={(v) => setSchema(v ?? "")}
                        placeholder={database ? "Select schema…" : "Select database first"}
                        options={schemas.map((s) => ({ value: s, label: s }))}
                        style={{ width: "100%" }}
                      />
                    </Form.Item>
                  )}
                </div>
              </>
            )}

            <Form.Item label="Future object type" required>
              <Select
                showSearch
                value={futureObjectType}
                onChange={(v) => {
                  setFutureObjectType(v);
                  setPrivileges([]);
                }}
                options={futureTypeOptions}
                style={{ width: "100%" }}
              />
            </Form.Item>
          </>
        )}

        {/* Privileges picker (supports custom tags too for unlisted/new privileges) */}
        <Form.Item
          label="Privileges"
          required
          help={
            <span style={{ fontSize: 11 }}>
              Pick one or more documented privileges for {activeObjectType || "this object"}, or type a privilege name.
            </span>
          }
        >
          <Select
            mode="tags"
            showSearch
            allowClear
            value={privileges}
            onChange={(vals) => setPrivileges(vals)}
            placeholder="Select privileges (e.g. SELECT, USAGE)…"
            options={privilegeOptions}
            style={{ width: "100%" }}
          />
        </Form.Item>

        {/* Grantee */}
        {!lockGrantee && (
          <div style={{ display: "grid", gridTemplateColumns: "150px 1fr", gap: "0 12px" }}>
            <Form.Item label="Grantee kind">
              <Select
                value={granteeKind}
                onChange={(v) => { setGranteeKind(v); setGranteeName(""); }}
                options={[
                  { value: "ROLE", label: "Role" },
                  { value: "DATABASE ROLE", label: "Database Role" },
                ]}
                style={{ width: "100%" }}
              />
            </Form.Item>
            <Form.Item label={granteeKind === "ROLE" ? "Target role" : "Target database role (DB.ROLE)"} required>
              {granteeKind === "ROLE" ? (
                <Select
                  showSearch
                  allowClear
                  value={granteeName || undefined}
                  onChange={(v) => setGranteeName(v ?? "")}
                  placeholder="Select a role…"
                  options={roleOptions}
                  style={{ width: "100%" }}
                />
              ) : (
                <Input
                  value={granteeName}
                  onChange={(e) => setGranteeName(e.target.value)}
                  placeholder="MY_DB.MY_DB_ROLE"
                />
              )}
            </Form.Item>
          </div>
        )}

        {!isDatabaseRoleTarget && (
          <Form.Item style={{ marginBottom: 10 }}>
            <Space direction="vertical" size={2}>
              <Checkbox
                checked={withGrantOption}
                onChange={(e) => setWithGrantOption(e.target.checked)}
              >
                <code>WITH GRANT OPTION</code>
              </Checkbox>
              <Text type="secondary" style={{ fontSize: 11, paddingLeft: 24 }}>
                Allows the grantee role to grant these privileges to other roles.
              </Text>
            </Space>
          </Form.Item>
        )}

        <SqlPreview sql={previewSql} placeholder="-- Select privileges and target details" />
      </Form>
    </CreateModalShell>
  );
}

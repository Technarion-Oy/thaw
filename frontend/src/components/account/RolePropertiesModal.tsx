// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useMemo } from "react";
import { Alert, Button, Empty, Input, Modal, Space, Spin, Table, Tabs, Tag, Tooltip, Typography, message } from "antd";
import {
  ApartmentOutlined,
  CheckOutlined,
  CloseOutlined,
  CopyOutlined,
  DeleteOutlined,
  FontSizeOutlined,
  PlusOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
  TagsOutlined,
  TeamOutlined,
} from "@ant-design/icons";
import { GetObjectProperties } from "../../../bindings/thaw/internal/app/objectsservice";
import {
  AlterRole,
  AlterRoleComment,
  ListFutureGrantsToRole,
  ListGrantsOfRole,
  ListGrantsToRole,
  RenameRole,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import type * as grants from "../../../bindings/thaw/internal/grants/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import TagsRow from "../shared/TagsRow";
import { useQuotedIdentifiers } from "../shared/createModalHooks";
import { useObjectTags } from "../shared/useObjectTags";
import { resolvedIdentName } from "./accountObjectUtils";
import GrantRoleModal from "./GrantRoleModal";
import GrantPrivilegeModal from "./GrantPrivilegeModal";
import RevokeGrantModal, { type RevokeRequest } from "./RevokeGrantModal";
import {
  buildRevokeParamsFromGrant,
  formatFutureContainer,
  formatGrantTime,
  isRevocablePrivilege,
  partitionRoleGrantsToRole,
} from "./grantUtils";

const { Text } = Typography;

export type RoleModalTab = "overview" | "hierarchy" | "privileges";

interface Props {
  name: string;
  initialTab?: RoleModalTab;
  onClose: () => void;
  onRename: (newName: string) => void;
}

export default function RolePropertiesModal({
  name: initialName,
  initialTab = "overview",
  onClose,
  onRename,
}: Props) {
  const quotedIgnoreCase = useQuotedIdentifiers();

  const [name, setName] = useState(initialName);
  const [activeTab, setActiveTab] = useState<RoleModalTab>(initialTab);
  const [rows, setRows] = useState<snowflake.PropertyPair[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [privSearch, setPrivSearch] = useState("");

  // Rename state
  const [renaming, setRenaming] = useState(false);
  const [renameVal, setRenameVal] = useState("");
  const [renameCS, setRenameCS] = useState(false);
  const [renameSaving, setRenameSaving] = useState(false);
  const [renameErr, setRenameErr] = useState<string | null>(null);

  // Grants & hierarchy state (loaded lazily on tab open)
  const [grantsLoaded, setGrantsLoaded] = useState(false);
  const [grantsOfRole, setGrantsOfRole] = useState<grants.RoleGrant[] | null>(null);
  const [grantsOfRoleErr, setGrantsOfRoleErr] = useState<string | null>(null);
  const [grantsToRole, setGrantsToRole] = useState<grants.PrivilegeGrant[] | null>(null);
  const [grantsToRoleErr, setGrantsToRoleErr] = useState<string | null>(null);
  const [futureGrants, setFutureGrants] = useState<grants.PrivilegeGrant[] | null>(null);
  const [futureGrantsErr, setFutureGrantsErr] = useState<string | null>(null);

  // Action dialogs
  const [grantRoleDialog, setGrantRoleDialog] = useState<"of-role" | "child-role" | null>(null);
  const [grantPrivOpen, setGrantPrivOpen] = useState(false);
  const [revokeReq, setRevokeReq] = useState<RevokeRequest | null>(null);

  const load = useCallback(async (roleName: string) => {
    setRows(null);
    setLoadError(null);
    try {
      const propRows = await GetObjectProperties("", "", "ROLE", roleName);
      setRows(propRows ?? []);
    } catch (e) {
      setLoadError(friendlyError(e));
    }
  }, []);

  const loadGrants = useCallback(async (roleName: string) => {
    setGrantsOfRole(null);
    setGrantsOfRoleErr(null);
    setGrantsToRole(null);
    setGrantsToRoleErr(null);
    setFutureGrants(null);
    setFutureGrantsErr(null);
    setGrantsLoaded(true);

    await Promise.all([
      ListGrantsOfRole(roleName)
        .then((r) => setGrantsOfRole(r ?? []))
        .catch((e) => setGrantsOfRoleErr(String(e))),
      ListGrantsToRole(roleName)
        .then((r) => setGrantsToRole(r ?? []))
        .catch((e) => setGrantsToRoleErr(String(e))),
      ListFutureGrantsToRole(roleName)
        .then((r) => setFutureGrants(r ?? []))
        .catch((e) => setFutureGrantsErr(String(e))),
    ]);
  }, []);

  useEffect(() => {
    load(name);
    setGrantsLoaded(false);
  }, [name, load]);

  useEffect(() => {
    if ((activeTab === "hierarchy" || activeTab === "privileges") && !grantsLoaded) {
      void loadGrants(name);
    }
  }, [activeTab, grantsLoaded, name, loadGrants]);

  const objTags = useObjectTags({
    kind: "ROLE",
    db: "",
    schema: "",
    name,
    alter: (clause) => AlterRole(name, clause),
  });

  const get = (key: string) =>
    rows?.find((r) => r.key.toLowerCase() === key.toLowerCase())?.value ?? "";

  const saveComment = async (val: string) => {
    await AlterRoleComment(name, val);
    message.success(val ? "Comment updated" : "Comment unset");
    await load(name);
  };

  const saveRename = async () => {
    const trimmed = renameVal.trim();
    if (!trimmed || trimmed === name) {
      setRenaming(false);
      return;
    }
    setRenameSaving(true);
    setRenameErr(null);
    try {
      await RenameRole(name, trimmed, renameCS);
      const nextName = resolvedIdentName(trimmed, renameCS);
      message.success(`Renamed role to ${nextName}`);
      setName(nextName);
      onRename(nextName);
      setRenaming(false);
    } catch (e) {
      setRenameErr(friendlyError(e));
    } finally {
      setRenameSaving(false);
    }
  };

  const copyAll = () => {
    if (!rows) return;
    const text = rows.map((r) => `${r.key}: ${r.value}`).join("\n");
    ClipboardSetText(text).then(() => message.success("Copied to clipboard"));
  };

  const { childRoles, privileges } = useMemo(
    () => partitionRoleGrantsToRole(grantsToRole ?? []),
    [grantsToRole],
  );

  const filteredPrivileges = useMemo(() => {
    const q = privSearch.trim().toLowerCase();
    if (!q) return privileges;
    return privileges.filter(
      (g) =>
        g.privilege.toLowerCase().includes(q) ||
        g.grantedOn.toLowerCase().includes(q) ||
        g.objectName.toLowerCase().includes(q) ||
        g.grantedBy.toLowerCase().includes(q),
    );
  }, [privileges, privSearch]);

  const filteredFuture = useMemo(() => {
    const q = privSearch.trim().toLowerCase();
    if (!q) return futureGrants ?? [];
    return (futureGrants ?? []).filter(
      (g) =>
        g.privilege.toLowerCase().includes(q) ||
        g.grantedOn.toLowerCase().includes(q) ||
        g.objectName.toLowerCase().includes(q),
    );
  }, [futureGrants, privSearch]);

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };
  const infoKeys = (rows ?? []).filter((r) => r.key.toLowerCase() !== "comment");

  const overviewTab = (
    <>
      {!rows && !loadError && (
        <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>
      )}
      {loadError && (
        <div style={{ color: "#f85149", fontFamily: "monospace", fontSize: 12, padding: 8 }}>{loadError}</div>
      )}

      {rows && (
        <>
          <div style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 12 }}>
            <Input
              prefix={<SearchOutlined style={{ color: "var(--text-faint)" }} />}
              placeholder="Search properties…"
              allowClear
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              style={{ flex: 1 }}
            />
            <Button
              size="small"
              icon={<FontSizeOutlined />}
              onClick={() => { setRenaming((v) => !v); setRenameVal(name); setRenameCS(false); setRenameErr(null); }}
            >
              Rename
            </Button>
          </div>

          {renaming && (
            <div style={{ marginBottom: 12, padding: 10, border: "1px solid var(--border)", borderRadius: 6 }}>
              <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
                <Input
                  size="small"
                  value={renameVal}
                  onChange={(e) => { setRenameVal(e.target.value); setRenameErr(null); }}
                  onPressEnter={saveRename}
                  autoFocus
                  addonBefore="New name:"
                  style={{ maxWidth: 300, fontFamily: "monospace", fontSize: 12 }}
                  status={renameErr ? "error" : undefined}
                />
                <Button size="small" type="primary" icon={<CheckOutlined />} loading={renameSaving} onClick={saveRename} />
                <Button size="small" icon={<CloseOutlined />} disabled={renameSaving} onClick={() => setRenaming(false)} />
              </div>
              <ObjectNameCaseControl
                name={renameVal}
                caseSensitive={renameCS}
                onCaseSensitiveChange={setRenameCS}
                quotedIdentifiersIgnoreCase={quotedIgnoreCase}
              />
              {renameErr && (
                <div style={{ color: "#f85149", fontSize: 11, fontFamily: "monospace", marginTop: 4 }}>{renameErr}</div>
              )}
            </div>
          )}

          <div style={SECTION_HEAD}>General</div>
          <table style={tableStyle}>
            <tbody>
              <EditRow
                search={search}
                label="Comment"
                value={get("comment")}
                type="text"
                hint="Clear to unset"
                onSave={saveComment}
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

          <div style={SECTION_HEAD}>Info</div>
          <table style={tableStyle}>
            <tbody>
              {infoKeys.map((r) => (
                <InfoRow key={r.key} label={r.key} value={r.value} search={search} />
              ))}
            </tbody>
          </table>
        </>
      )}
    </>
  );

  const hierarchyTab = (
    <>
      <div style={{ display: "flex", justifyContent: "flex-end", marginBottom: 8 }}>
        <Button size="small" icon={<ReloadOutlined />} onClick={() => void loadGrants(name)}>
          Refresh
        </Button>
      </div>

      {/* Section 1: Granted to (SHOW GRANTS OF ROLE) */}
      <div style={{ ...SECTION_HEAD, display: "flex", alignItems: "center", justifyContent: "space-between", marginTop: 0 }}>
        <span>Granted to — Users &amp; Parent Roles ({grantsOfRole ? grantsOfRole.length : "…"})</span>
        <Button
          size="small"
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setGrantRoleDialog("of-role")}
        >
          Grant to User / Role…
        </Button>
      </div>
      {grantsOfRoleErr ? (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 12 }}
          message="Could not load SHOW GRANTS OF ROLE"
          description={grantsOfRoleErr}
        />
      ) : grantsOfRole === null ? (
        <div style={{ textAlign: "center", padding: "16px 0" }}><Spin size="small" /></div>
      ) : grantsOfRole.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={`Role ${name} is not granted to any user or parent role`}
          style={{ margin: "8px 0 16px" }}
        />
      ) : (
        <Table<grants.RoleGrant>
          size="small"
          rowKey={(r, i) => `${r.grantedTo}:${r.granteeName}:${i}`}
          dataSource={grantsOfRole}
          pagination={grantsOfRole.length > 10 ? { pageSize: 10, size: "small" } : false}
          style={{ marginBottom: 16 }}
          columns={[
            {
              title: "Grantee",
              dataIndex: "granteeName",
              key: "granteeName",
              render: (v: string, r) => (
                <Space size={4}>
                  <Tag color={r.grantedTo === "USER" ? "geekblue" : "purple"} style={{ fontSize: 10, margin: 0 }}>
                    {r.grantedTo || "ROLE"}
                  </Tag>
                  <span style={{ fontFamily: "monospace", fontSize: 12 }}>{v}</span>
                </Space>
              ),
            },
            {
              title: "Granted By",
              dataIndex: "grantedBy",
              key: "grantedBy",
              width: 150,
              render: (v: string) => <span style={{ fontFamily: "monospace", fontSize: 11, color: "var(--text-muted)" }}>{v}</span>,
            },
            {
              title: "Created",
              dataIndex: "createdOn",
              key: "createdOn",
              width: 125,
              render: (v: string) => <span style={{ fontSize: 11, color: "var(--text-muted)" }}>{formatGrantTime(v)}</span>,
            },
            {
              title: "",
              key: "actions",
              width: 82,
              align: "right",
              render: (_v, g) => {
                const kind = g.grantedTo === "USER" ? "USER" : g.grantedTo === "ROLE" ? "ROLE" : "";
                return (
                  <Button
                    size="small"
                    type="text"
                    danger
                    disabled={!kind}
                    icon={<DeleteOutlined />}
                    onClick={() =>
                      setRevokeReq({
                        kind: "role",
                        params: { role: name, granteeKind: kind, granteeName: g.granteeName },
                        summary: `Revoke role ${name} from ${kind.toLowerCase()} ${g.granteeName}?`,
                      })
                    }
                  >
                    Revoke
                  </Button>
                );
              },
            },
          ]}
        />
      )}

      {/* Section 2: Child Roles granted to this role */}
      <div style={{ ...SECTION_HEAD, display: "flex", alignItems: "center", justifyContent: "space-between" }}>
        <span>Child Roles Granted to {name} ({grantsToRole ? childRoles.length : "…"})</span>
        <Button
          size="small"
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setGrantRoleDialog("child-role")}
        >
          Grant Child Role…
        </Button>
      </div>
      {grantsToRoleErr ? (
        <Alert
          type="error"
          showIcon
          message="Could not load SHOW GRANTS TO ROLE"
          description={grantsToRoleErr}
        />
      ) : grantsToRole === null ? (
        <div style={{ textAlign: "center", padding: "16px 0" }}><Spin size="small" /></div>
      ) : childRoles.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={`No child roles granted to ${name}`}
          style={{ margin: "8px 0" }}
        />
      ) : (
        <Table<grants.PrivilegeGrant>
          size="small"
          rowKey={(r, i) => `child:${r.objectName}:${i}`}
          dataSource={childRoles}
          pagination={childRoles.length > 10 ? { pageSize: 10, size: "small" } : false}
          columns={[
            {
              title: "Child Role",
              dataIndex: "objectName",
              key: "objectName",
              render: (v: string) => <span style={{ fontFamily: "monospace", fontSize: 12 }}>{v}</span>,
            },
            {
              title: "Granted By",
              dataIndex: "grantedBy",
              key: "grantedBy",
              width: 150,
              render: (v: string) => <span style={{ fontFamily: "monospace", fontSize: 11, color: "var(--text-muted)" }}>{v}</span>,
            },
            {
              title: "Created",
              dataIndex: "createdOn",
              key: "createdOn",
              width: 125,
              render: (v: string) => <span style={{ fontSize: 11, color: "var(--text-muted)" }}>{formatGrantTime(v)}</span>,
            },
            {
              title: "",
              key: "actions",
              width: 82,
              align: "right",
              render: (_v, g) => (
                <Button
                  size="small"
                  type="text"
                  danger
                  icon={<DeleteOutlined />}
                  onClick={() =>
                    setRevokeReq({
                      kind: "role",
                      params: { role: g.objectName, granteeKind: "ROLE", granteeName: name },
                      summary: `Revoke child role ${g.objectName} from role ${name}?`,
                    })
                  }
                >
                  Revoke
                </Button>
              ),
            },
          ]}
        />
      )}
    </>
  );

  const privilegesTab = (
    <>
      <div style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 12 }}>
        <Input
          size="small"
          prefix={<SearchOutlined style={{ color: "var(--text-faint)" }} />}
          placeholder="Filter privileges by privilege, object type, name…"
          allowClear
          value={privSearch}
          onChange={(e) => setPrivSearch(e.target.value)}
          style={{ flex: 1 }}
        />
        <Button size="small" icon={<ReloadOutlined />} onClick={() => void loadGrants(name)}>
          Refresh
        </Button>
        <Button size="small" type="primary" icon={<PlusOutlined />} onClick={() => setGrantPrivOpen(true)}>
          Grant Privilege…
        </Button>
      </div>

      {/* Current privileges (SHOW GRANTS TO ROLE) */}
      <div style={{ ...SECTION_HEAD, marginTop: 0 }}>
        Object &amp; Account Privileges ({grantsToRole ? privileges.length : "…"})
      </div>
      {grantsToRoleErr ? (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 12 }}
          message="Could not load SHOW GRANTS TO ROLE"
          description={grantsToRoleErr}
        />
      ) : grantsToRole === null ? (
        <div style={{ textAlign: "center", padding: "16px 0" }}><Spin size="small" /></div>
      ) : filteredPrivileges.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={privSearch ? "No matching privileges" : "No object or account privileges granted"}
          style={{ margin: "8px 0 16px" }}
        />
      ) : (
        <Table<grants.PrivilegeGrant>
          size="small"
          rowKey={(r, i) => `priv:${r.grantedOn}:${r.objectName}:${r.privilege}:${i}`}
          dataSource={filteredPrivileges}
          pagination={filteredPrivileges.length > 10 ? { pageSize: 10, size: "small" } : false}
          style={{ marginBottom: 16 }}
          columns={[
            {
              title: "Privilege",
              dataIndex: "privilege",
              key: "privilege",
              width: 190,
              render: (v: string, r) => (
                <Space size={4} wrap>
                  <Text code style={{ fontSize: 11 }}>{v}</Text>
                  {r.grantOption && <Tag color="blue" style={{ fontSize: 10, margin: 0 }}>GRANT OPTION</Tag>}
                </Space>
              ),
            },
            {
              title: "On",
              dataIndex: "grantedOn",
              key: "grantedOn",
              width: 130,
              render: (v: string) => <Tag style={{ fontSize: 10, margin: 0 }}>{v}</Tag>,
            },
            {
              title: "Object",
              dataIndex: "objectName",
              key: "objectName",
              ellipsis: true,
              render: (v: string, r) => (
                <span style={{ fontFamily: "monospace", fontSize: 11 }}>
                  {r.grantedOn === "ACCOUNT" ? "ACCOUNT" : v}
                </span>
              ),
            },
            {
              title: "",
              key: "actions",
              width: 82,
              align: "right",
              render: (_v, g) => {
                const revocable = isRevocablePrivilege(g);
                return (
                  <Tooltip title={revocable ? "Revoke privilege…" : "Ownership cannot be revoked — transfer it with GRANT OWNERSHIP"}>
                    <Button
                      size="small"
                      type="text"
                      danger={revocable}
                      disabled={!revocable}
                      icon={<DeleteOutlined />}
                      onClick={() =>
                        setRevokeReq({
                          kind: "privilege",
                          params: buildRevokeParamsFromGrant(g, {
                            granteeFallbackKind: "ROLE",
                            granteeFallbackName: name,
                          }),
                          hasGrantOption: g.grantOption,
                          summary: `Revoke ${g.privilege} on ${g.grantedOn} ${g.grantedOn === "ACCOUNT" ? "" : g.objectName} from role ${name}?`,
                        })
                      }
                    >
                      Revoke
                    </Button>
                  </Tooltip>
                );
              },
            },
          ]}
        />
      )}

      {/* Future grants (SHOW FUTURE GRANTS TO ROLE) */}
      <div style={SECTION_HEAD}>
        Future Grants ({futureGrants ? futureGrants.length : "…"})
      </div>
      {futureGrantsErr ? (
        <Alert
          type="warning"
          showIcon
          message="Could not load SHOW FUTURE GRANTS TO ROLE"
          description={futureGrantsErr}
        />
      ) : futureGrants === null ? (
        <div style={{ textAlign: "center", padding: "16px 0" }}><Spin size="small" /></div>
      ) : filteredFuture.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={privSearch ? "No matching future grants" : "No future grants assigned to this role"}
          style={{ margin: "8px 0" }}
        />
      ) : (
        <Table<grants.PrivilegeGrant>
          size="small"
          rowKey={(r, i) => `fg:${r.grantedOn}:${r.objectName}:${r.privilege}:${i}`}
          dataSource={filteredFuture}
          pagination={filteredFuture.length > 10 ? { pageSize: 10, size: "small" } : false}
          columns={[
            {
              title: "Privilege",
              dataIndex: "privilege",
              key: "privilege",
              width: 190,
              render: (v: string, r) => (
                <Space size={4} wrap>
                  <Text code style={{ fontSize: 11 }}>{v}</Text>
                  {r.grantOption && <Tag color="blue" style={{ fontSize: 10, margin: 0 }}>GRANT OPTION</Tag>}
                </Space>
              ),
            },
            {
              title: "Future Type",
              dataIndex: "grantedOn",
              key: "grantedOn",
              width: 130,
              render: (v: string) => <Tag style={{ fontSize: 10, margin: 0 }}>{v}</Tag>,
            },
            {
              title: "Container",
              key: "container",
              ellipsis: true,
              render: (_v, r) => (
                <Space size={4}>
                  {r.futureScope && <Tag style={{ fontSize: 10, margin: 0 }}>{r.futureScope}</Tag>}
                  <span style={{ fontFamily: "monospace", fontSize: 11 }}>{formatFutureContainer(r)}</span>
                </Space>
              ),
            },
            {
              title: "",
              key: "actions",
              width: 82,
              align: "right",
              render: (_v, g) => (
                <Button
                  size="small"
                  type="text"
                  danger
                  icon={<DeleteOutlined />}
                  onClick={() =>
                    setRevokeReq({
                      kind: "privilege",
                      params: buildRevokeParamsFromGrant(g, {
                        granteeFallbackKind: "ROLE",
                        granteeFallbackName: name,
                      }),
                      hasGrantOption: g.grantOption,
                      summary: `Revoke ${g.privilege} on future ${g.grantedOn} objects in ${formatFutureContainer(g)} from role ${name}?`,
                    })
                  }
                >
                  Revoke
                </Button>
              ),
            },
          ]}
        />
      )}
    </>
  );

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <TeamOutlined style={{ color: "var(--link)" }} />
          <span>Role: {name}</span>
        </Space>
      }
      onCancel={onClose}
      width={760}
      styles={{ body: { maxHeight: "75vh", overflowY: "auto" } }}
      footer={[
        <Button key="copy" icon={<CopyOutlined />} disabled={!rows} onClick={copyAll}>Copy</Button>,
        <Button key="close" onClick={onClose}>Close</Button>,
      ]}
    >
      <Tabs
        size="small"
        activeKey={activeTab}
        onChange={(k) => setActiveTab(k as RoleModalTab)}
        items={[
          { key: "overview", label: "Overview", children: overviewTab },
          {
            key: "hierarchy",
            label: (
              <Space size={4}>
                <ApartmentOutlined />
                <span>Hierarchy</span>
              </Space>
            ),
            children: hierarchyTab,
          },
          {
            key: "privileges",
            label: (
              <Space size={4}>
                <SafetyCertificateOutlined />
                <span>Privileges</span>
              </Space>
            ),
            children: privilegesTab,
          },
        ]}
      />

      {grantRoleDialog === "of-role" && (
        <GrantRoleModal
          initialRole={name}
          lockRole
          initialGranteeKind="USER"
          onClose={() => setGrantRoleDialog(null)}
          onSuccess={() => void loadGrants(name)}
        />
      )}

      {grantRoleDialog === "child-role" && (
        <GrantRoleModal
          initialGranteeKind="ROLE"
          lockGranteeKind
          initialGranteeName={name}
          lockGrantee
          onClose={() => setGrantRoleDialog(null)}
          onSuccess={() => void loadGrants(name)}
        />
      )}

      {grantPrivOpen && (
        <GrantPrivilegeModal
          initialGranteeRole={name}
          lockGrantee
          onClose={() => setGrantPrivOpen(false)}
          onSuccess={() => void loadGrants(name)}
        />
      )}

      {revokeReq && (
        <RevokeGrantModal
          request={revokeReq}
          onClose={() => setRevokeReq(null)}
          onSuccess={() => void loadGrants(name)}
        />
      )}
    </Modal>
  );
}

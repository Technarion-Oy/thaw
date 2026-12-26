// SPDX-License-Identifier: GPL-3.0-or-later

import { useState, useEffect, useRef, useCallback } from "react";
import { Alert, App as AntApp, Input, Spin, Button, Modal, Typography, message, Tag, Space } from "antd";
import {
  UserOutlined,
  UserAddOutlined,
  ReloadOutlined,
  FileOutlined,
  DeleteOutlined,
  StopOutlined,
  CheckCircleOutlined,
  SearchOutlined,
  KeyOutlined,
  EditOutlined,
  CloseCircleOutlined,
  SafetyOutlined,
} from "@ant-design/icons";
import {
  ListUsers,
  AlterUserProperty,
  ResetUserPassword,
  RenameUser,
  AbortAllUserQueries,
} from "../../../bindings/thaw/internal/app/accountservice";
import { ExecuteQuery } from "../../../bindings/thaw/internal/app/queryservice";
import { useSessionStore } from "../../store/sessionStore";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import UserPropertiesModal from "./UserPropertiesModal";
import { friendlyError } from "../common/PropertyRows";
import CreateUserModal, { type CreatedUserInfo } from "./CreateUserModal";
import GrantRoleModal from "./GrantRoleModal";

const { Text } = Typography;

interface CtxMenu {
  x: number;
  y: number;
  user: snowflake.SnowflakeUser;
}

export default function UserManagementPanel() {
  // Hook-based modal instance — static Modal.* renders outside <ConfigProvider>
  // and would ignore the dark theme. See frontend/src/components/README.md.
  const { modal } = AntApp.useApp();
  const role = useSessionStore((s) => s.role);
  const [users,          setUsers]          = useState<snowflake.SnowflakeUser[]>([]);
  const [accessible,     setAccessible]     = useState<boolean | null>(null); // null = loading
  const [loading,        setLoading]        = useState(false);
  const [search,         setSearch]         = useState("");
  const [ctxMenu,        setCtxMenu]        = useState<CtxMenu | null>(null);
  const [editUser,       setEditUser]       = useState<snowflake.SnowflakeUser | null>(null);
  const [showCreate,     setShowCreate]     = useState(false);
  const [renameUser,     setRenameUser]     = useState<snowflake.SnowflakeUser | null>(null);
  const [renameValue,    setRenameValue]    = useState("");
  const [renaming,       setRenaming]       = useState(false);
  const [grantModal,     setGrantModal]     = useState<{ role?: string; user?: string; lockGrantee?: boolean } | null>(null);
  const [pendingGrantHint, setPendingGrantHint] = useState<CreatedUserInfo | null>(null);
  const ctxRef = useRef<HTMLDivElement>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const result = await ListUsers();
      setUsers((result ?? []).sort((a, b) => a.name.localeCompare(b.name)));
      setAccessible(true);
    } catch {
      setAccessible(false);
    } finally {
      setLoading(false);
    }
  }, []);

  // Re-run whenever the active role changes so the list refreshes.
  useEffect(() => { load(); }, [load, role]);

  // Close context menu on outside click.
  useEffect(() => {
    if (!ctxMenu) return;
    const close = (e: MouseEvent) => {
      if (ctxRef.current && !ctxRef.current.contains(e.target as Node)) {
        setCtxMenu(null);
      }
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [ctxMenu]);

  if (accessible === false) return null;
  if (accessible === null)  return <Spin size="small" style={{ display: "block", margin: "8px auto" }} />;

  const filtered = search.trim()
    ? users.filter((u) => {
        const q = search.toLowerCase();
        return (
          u.name.toLowerCase().includes(q) ||
          u.loginName.toLowerCase().includes(q) ||
          u.email.toLowerCase().includes(q) ||
          u.displayName.toLowerCase().includes(q)
        );
      })
    : users;

  const esc = (s: string) => s.replace(/"/g, '""');

  const handleToggleDisable = async (user: snowflake.SnowflakeUser) => {
    setCtxMenu(null);
    const action = user.disabled ? "FALSE" : "TRUE";
    const verb   = user.disabled ? "Enabled" : "Disabled";
    try {
      // Same builder as the Properties modal's Disabled switch — one source
      // of truth for the ALTER USER SET DISABLED statement.
      await AlterUserProperty(user.name, "disabled", action);
      message.success(`${verb} user ${user.name}`);
      load();
    } catch (e) {
      message.error(friendlyError(e));
    }
  };

  const handleDrop = (user: snowflake.SnowflakeUser) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Drop user ${user.name}?`,
      content: "This cannot be undone.",
      okText: "Drop",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await ExecuteQuery(`DROP USER "${esc(user.name)}";`);
          message.success(`Dropped user ${user.name}`);
          load();
        } catch (e) {
          message.error(friendlyError(e));
        }
      },
    });
  };

  const handleResetPassword = (user: snowflake.SnowflakeUser) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Reset password for ${user.name}?`,
      content: "Generates a single-use password reset URL and invalidates the current password.",
      okText: "Reset",
      onOk: async () => {
        try {
          // RESET PASSWORD returns a status row containing the generated
          // single-use reset URL — surface it copyably rather than dropping it,
          // since re-running the statement issues a fresh link and invalidates
          // this one.
          const msg = await ResetUserPassword(user.name);
          if (msg && msg.trim()) {
            modal.info({
              title: `Password reset for ${user.name}`,
              width: 560,
              content: (
                <div>
                  <Text type="secondary" style={{ fontSize: 12, display: "block", marginBottom: 8 }}>
                    Give this single-use link to the user. It isn't shown again, and resetting the password again invalidates it.
                  </Text>
                  <Typography.Paragraph
                    copyable={{ text: msg }}
                    style={{ fontFamily: "monospace", fontSize: 12, whiteSpace: "pre-wrap", wordBreak: "break-all", margin: 0 }}
                  >
                    {msg}
                  </Typography.Paragraph>
                </div>
              ),
            });
          } else {
            message.success(`Password reset for ${user.name}`);
          }
        } catch (e) {
          message.error(friendlyError(e));
        }
      },
    });
  };

  const handleAbortQueries = (user: snowflake.SnowflakeUser) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Abort all queries for ${user.name}?`,
      content: "Cancels every running and queued query the user has across all sessions.",
      okText: "Abort",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await AbortAllUserQueries(user.name);
          message.success(`Aborted all queries for ${user.name}`);
        } catch (e) {
          message.error(friendlyError(e));
        }
      },
    });
  };

  const openRename = (user: snowflake.SnowflakeUser) => {
    setCtxMenu(null);
    setRenameValue(user.name);
    setRenameUser(user);
  };

  const doRename = async () => {
    if (!renameUser) return;
    setRenaming(true);
    try {
      await RenameUser(renameUser.name, renameValue.trim());
      message.success(`Renamed ${renameUser.name} → ${renameValue.trim()}`);
      setRenameUser(null);
      load();
    } catch (e) {
      message.error(friendlyError(e));
    } finally {
      setRenaming(false);
    }
  };

  const menuItem = (
    label: string,
    icon: React.ReactNode,
    onClick: () => void,
    color?: string,
  ) => (
    <div
      key={label}
      onClick={onClick}
      style={{
        padding: "5px 12px",
        cursor: "pointer",
        fontSize: 12,
        color: color ?? "var(--text)",
        display: "flex",
        alignItems: "center",
        gap: 7,
        borderRadius: 4,
      }}
      onMouseEnter={(e) => (e.currentTarget.style.background = "var(--bg-hover)")}
      onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
    >
      {icon}
      {label}
    </div>
  );

  return (
    <div style={{ borderTop: "1px solid var(--border)", padding: "4px 4px 4px" }}>
      {/* Header */}
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", padding: "0 4px 4px 8px" }}>
        <div style={{ display: "flex", alignItems: "center", gap: 5 }}>
          <UserOutlined style={{ fontSize: 12, color: "var(--text-muted)" }} />
          <Text style={{ fontSize: 11, color: "var(--text-muted)", textTransform: "uppercase", letterSpacing: "0.08em" }}>
            Users ({users.length})
          </Text>
        </div>
        <Space size={2}>
          <Button
            size="small"
            type="text"
            icon={<UserAddOutlined style={{ fontSize: 11 }} />}
            title="Create user"
            onClick={() => setShowCreate(true)}
            style={{ height: 18, padding: "0 4px", minWidth: 0 }}
          />
          <Button
            size="small"
            type="text"
            icon={<ReloadOutlined style={{ fontSize: 11 }} />}
            loading={loading}
            onClick={load}
            style={{ height: 18, padding: "0 4px", minWidth: 0 }}
          />
        </Space>
      </div>

      {/* Post-create non-blocking hint to explicitly grant DEFAULT_ROLE */}
      {pendingGrantHint && (
        <div style={{ padding: "0 4px 6px" }}>
          <Alert
            type="info"
            showIcon
            closable
            onClose={() => setPendingGrantHint(null)}
            message={
              <div style={{ fontSize: 11, lineHeight: 1.4 }}>
                <code>{pendingGrantHint.defaultRole}</code> was set as default role for{" "}
                <code>{pendingGrantHint.name}</code> (not granted).{" "}
                <Button
                  type="link"
                  size="small"
                  style={{ padding: 0, height: "auto", fontSize: 11 }}
                  onClick={() => {
                    const hint = pendingGrantHint;
                    setPendingGrantHint(null);
                    setGrantModal({ role: hint.defaultRole, user: hint.name, lockGrantee: true });
                  }}
                >
                  Grant role now…
                </Button>
              </div>
            }
          />
        </div>
      )}

      {/* Search */}
      <div style={{ padding: "0 4px 6px" }}>
        <Input
          size="small"
          placeholder="Search users…"
          prefix={<SearchOutlined style={{ fontSize: 11, color: "var(--text-muted)" }} />}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          allowClear
        />
      </div>

      {/* List */}
      <div style={{ maxHeight: 220, overflowY: "auto" }}>
        {filtered.length === 0 && !loading && (
          <Text style={{ fontSize: 11, color: "var(--text-muted)", display: "block", padding: "4px 8px" }}>
            {search ? "No matches" : "No users"}
          </Text>
        )}
        {filtered.map((u) => (
          <div
            key={u.name}
            draggable
            onDragStart={(e) => {
              e.dataTransfer.setData("thaw/user", JSON.stringify({ name: u.name }));
              e.dataTransfer.effectAllowed = "copy";
            }}
            onContextMenu={(e) => {
              e.preventDefault();
              e.stopPropagation();
              // Clamp inside viewport (Properties / Enable–Disable / Reset /
              // Rename / Abort / Drop)
              const menuW = 200, menuH = 210;
              const x = Math.min(e.clientX, window.innerWidth  - menuW - 8);
              const y = Math.min(e.clientY, window.innerHeight - menuH - 8);
              setCtxMenu({ x, y, user: u });
            }}
            style={{
              display: "flex",
              alignItems: "center",
              gap: 6,
              padding: "3px 8px",
              borderRadius: 4,
              cursor: "grab",
              userSelect: "none",
            }}
            onMouseEnter={(e) => (e.currentTarget.style.background = "var(--bg-hover)")}
            onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
          >
            <UserOutlined style={{ fontSize: 11, color: u.disabled ? "var(--text-muted)" : "var(--text-secondary)", flexShrink: 0 }} />
            <Text style={{ fontSize: 12, color: u.disabled ? "var(--text-muted)" : "var(--text)", flex: 1, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
              {u.name}
            </Text>
            {u.disabled && (
              <Tag color="default" style={{ fontSize: 10, padding: "0 4px", margin: 0, lineHeight: "16px" }}>
                disabled
              </Tag>
            )}
          </div>
        ))}
      </div>

      {/* Context menu */}
      {ctxMenu && (
        <div
          ref={ctxRef}
          style={{
            position: "fixed",
            top: ctxMenu.y,
            left: ctxMenu.x,
            zIndex: 9999,
            background: "var(--bg-overlay)",
            border: "1px solid var(--border)",
            borderRadius: 6,
            boxShadow: "0 4px 16px rgba(0,0,0,0.5)",
            minWidth: 170,
            padding: "4px 0",
          }}
          onClick={(e) => e.stopPropagation()}
        >
          {menuItem("Properties", <FileOutlined style={{ fontSize: 12 }} />, () => {
            const u = ctxMenu.user;
            setCtxMenu(null);
            setEditUser(u);
          })}
          {menuItem("Grant Role…", <SafetyOutlined style={{ fontSize: 12 }} />, () => {
            const u = ctxMenu.user;
            setCtxMenu(null);
            setGrantModal({ user: u.name, lockGrantee: true });
          })}
          {menuItem(
            ctxMenu.user.disabled ? "Enable" : "Disable",
            ctxMenu.user.disabled
              ? <CheckCircleOutlined style={{ fontSize: 12 }} />
              : <StopOutlined style={{ fontSize: 12 }} />,
            () => handleToggleDisable(ctxMenu.user),
          )}
          <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />
          {menuItem("Reset password…", <KeyOutlined style={{ fontSize: 12 }} />, () => handleResetPassword(ctxMenu.user))}
          {menuItem("Rename…", <EditOutlined style={{ fontSize: 12 }} />, () => openRename(ctxMenu.user))}
          {menuItem("Abort all queries…", <CloseCircleOutlined style={{ fontSize: 12 }} />, () => handleAbortQueries(ctxMenu.user))}
          <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />
          {menuItem("Drop…", <DeleteOutlined style={{ fontSize: 12, color: "#f85149" }} />, () => handleDrop(ctxMenu.user), "#f85149")}
        </div>
      )}

      {/* Properties modal — edits save per-property; refresh the list on close */}
      {editUser && (
        <UserPropertiesModal
          name={editUser.name}
          onClose={() => { setEditUser(null); load(); }}
        />
      )}

      {/* Rename modal */}
      {renameUser && (
        <Modal
          open
          title={`Rename user ${renameUser.name}`}
          okText="Rename"
          confirmLoading={renaming}
          okButtonProps={{ disabled: !renameValue.trim() || renameValue.trim() === renameUser.name }}
          onOk={doRename}
          onCancel={() => setRenameUser(null)}
        >
          <Text style={{ fontSize: 12, color: "var(--text-muted)", display: "block", marginBottom: 8 }}>
            A bare name folds to uppercase; quote it (e.g. <code>"NewName"</code>) to keep exact case.
          </Text>
          <Input
            autoFocus
            value={renameValue}
            onChange={(e) => setRenameValue(e.target.value)}
            onPressEnter={() => renameValue.trim() && renameValue.trim() !== renameUser.name && doRename()}
            placeholder="new user name"
          />
        </Modal>
      )}

      {/* Create modal */}
      {showCreate && (
        <CreateUserModal
          onClose={() => setShowCreate(false)}
          onSuccess={(created) => {
            setShowCreate(false);
            load();
            if (created?.defaultRole) {
              setPendingGrantHint(created);
            }
          }}
          onOpenGrantRole={(defaultRole) => {
            setShowCreate(false);
            setGrantModal({ role: defaultRole, lockGrantee: false });
          }}
        />
      )}

      {/* Explicit Grant Role modal */}
      {grantModal && (
        <GrantRoleModal
          initialRole={grantModal.role}
          initialGranteeKind="USER"
          lockGranteeKind={Boolean(grantModal.lockGrantee)}
          initialGranteeName={grantModal.user}
          lockGrantee={Boolean(grantModal.lockGrantee)}
          onClose={() => setGrantModal(null)}
          onSuccess={load}
        />
      )}
    </div>
  );
}

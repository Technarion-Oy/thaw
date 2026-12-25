// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useRef } from "react";
import {
  Alert,
  App as AntApp,
  Button,
  Input,
  Modal,
  Segmented,
  Space,
  Spin,
  Tag,
} from "antd";
import {
  CheckCircleOutlined,
  CheckOutlined,
  CloseOutlined,
  CopyOutlined,
  FontSizeOutlined,
  SaveOutlined,
  SearchOutlined,
  SendOutlined,
  ShopOutlined,
  StopOutlined,
} from "@ant-design/icons";
import {
  AlterListingAction,
  AlterListingComment,
  AlterListingManifest,
  DescribeAvailableListing,
  DescribeListing,
  RenameListing,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as listing from "../../../bindings/thaw/internal/listing/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import { useQuotedIdentifiers } from "../shared/createModalHooks";
import { resolvedIdentName } from "./accountObjectUtils";

interface Props {
  target:
    | { kind: "mine"; row: listing.ListingRow }
    | { kind: "available"; row: listing.AvailableListingRow };
  onClose: (changed: boolean) => void;
}

export default function ListingPropertiesModal({ target, onClose }: Props) {
  const { modal, message } = AntApp.useApp();
  const isMine = target.kind === "mine";
  const quotedIgnoreCase = useQuotedIdentifiers();

  const [name, setName] = useState(isMine ? target.row.name : target.row.globalName);
  const [commentVal, setCommentVal] = useState(isMine ? target.row.comment : "");
  const [revision, setRevision] = useState<"DRAFT" | "PUBLISHED">("DRAFT");
  const [detail, setDetail] = useState<listing.ListingDetail | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [actionErr, setActionErr] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const changed = useRef(false);
  const loadReqIdRef = useRef(0);

  // Manifest editor
  const [manifestDraft, setManifestDraft] = useState("");
  const [savingManifest, setSavingManifest] = useState(false);

  // Rename
  const [renaming, setRenaming] = useState(false);
  const [renameVal, setRenameVal] = useState("");
  const [renameCS, setRenameCS] = useState(false);
  const [renameSaving, setRenameSaving] = useState(false);
  const [renameErr, setRenameErr] = useState<string | null>(null);

  const [busyAction, setBusyAction] = useState<string | null>(null);

  const load = useCallback(async (targetName: string, rev: "DRAFT" | "PUBLISHED", preserveDraft = false) => {
    const reqId = ++loadReqIdRef.current;
    if (!preserveDraft) {
      setDetail(null);
    }
    setLoadError(null);
    try {
      const d = isMine
        ? await DescribeListing(targetName, rev)
        : await DescribeAvailableListing(targetName);
      if (reqId !== loadReqIdRef.current) return;
      setDetail(d);
      if (!preserveDraft) {
        setManifestDraft(d.manifestYaml ?? "");
      }
      if (isMine) {
        const descComment = (d.properties ?? []).find((p) => p.key.toLowerCase() === "comment");
        if (descComment) {
          setCommentVal(descComment.value);
        }
      }
    } catch (e) {
      if (reqId !== loadReqIdRef.current) return;
      setLoadError(friendlyError(e));
    }
  }, [isMine]);

  useEffect(() => { load(name, revision, false); }, [name, revision, load]);

  const handleLifecycle = (action: "PUBLISH" | "UNPUBLISH" | "REVIEW") => {
    const run = async () => {
      setBusyAction(action);
      setActionErr(null);
      try {
        await AlterListingAction(name, action);
        changed.current = true;
        message.success(`Listing "${name}": ${action} submitted`);
        await load(name, revision, true);
      } catch (e) {
        setActionErr(friendlyError(e));
      } finally {
        setBusyAction(null);
      }
    };
    if (action === "PUBLISH" || action === "UNPUBLISH") {
      modal.confirm({
        title: `${action === "PUBLISH" ? "Publish" : "Unpublish"} listing "${name}"?`,
        content: action === "PUBLISH"
          ? "Publishing makes the listing live for target consumers."
          : "Unpublishing hides the listing from new consumers.",
        okText: action === "PUBLISH" ? "Publish" : "Unpublish",
        okButtonProps: action === "UNPUBLISH" ? { danger: true } : undefined,
        onOk: run,
      });
      return;
    }
    run();
  };

  const handleSaveManifest = async () => {
    setSavingManifest(true);
    setActionErr(null);
    try {
      await AlterListingManifest({
        name,
        manifestYaml: manifestDraft,
        publish: "",
        review: "",
        comment: "",
      });
      changed.current = true;
      message.success("Listing manifest updated");
      await load(name, revision, false);
    } catch (e) {
      setActionErr(friendlyError(e));
    } finally {
      setSavingManifest(false);
    }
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
      await RenameListing(name, trimmed, renameCS);
      const nextName = resolvedIdentName(trimmed, renameCS);
      changed.current = true;
      setName(nextName);
      setRenaming(false);
      message.success(`Renamed listing to ${nextName}`);
    } catch (e) {
      setRenameErr(friendlyError(e));
    } finally {
      setRenameSaving(false);
    }
  };

  const copyAll = () => {
    if (!detail) return;
    const text = (detail.properties ?? []).map((r) => `${r.key}: ${r.value}`).join("\n");
    ClipboardSetText(text).then(() => message.success("Copied to clipboard"));
  };

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };
  const props = (detail?.properties ?? []).filter((p) => p.key.toLowerCase() !== "manifest_yaml");

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <ShopOutlined style={{ color: "var(--link)" }} />
          <span>{isMine ? `Listing: ${name}` : `Available Listing: ${target.row.title || name}`}</span>
          {isMine && target.row.state && <Tag style={{ margin: 0 }}>{target.row.state}</Tag>}
          {!isMine && <Tag style={{ margin: 0 }}>READ-ONLY</Tag>}
        </Space>
      }
      onCancel={() => onClose(changed.current)}
      width={720}
      styles={{ body: { maxHeight: "78vh", overflowY: "auto" } }}
      footer={[
        <Button key="copy" icon={<CopyOutlined />} disabled={!detail} onClick={copyAll}>Copy</Button>,
        <Button key="close" onClick={() => onClose(changed.current)}>Close</Button>,
      ]}
    >
      {isMine && (
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, marginBottom: 10, flexWrap: "wrap" }}>
          <Space size={6}>
            <Button size="small" type="primary" icon={<CheckCircleOutlined />} loading={busyAction === "PUBLISH"} onClick={() => handleLifecycle("PUBLISH")}>
              Publish
            </Button>
            <Button size="small" icon={<StopOutlined />} loading={busyAction === "UNPUBLISH"} onClick={() => handleLifecycle("UNPUBLISH")}>
              Unpublish
            </Button>
            <Button size="small" icon={<SendOutlined />} loading={busyAction === "REVIEW"} onClick={() => handleLifecycle("REVIEW")}>
              Submit for Review
            </Button>
            <Button
              size="small"
              icon={<FontSizeOutlined />}
              onClick={() => { setRenaming((v) => !v); setRenameVal(name); setRenameCS(false); setRenameErr(null); }}
            >
              Rename
            </Button>
          </Space>
          <Segmented
            size="small"
            value={revision}
            onChange={(v) => setRevision(v as "DRAFT" | "PUBLISHED")}
            options={[
              { label: "DRAFT", value: "DRAFT" },
              { label: "PUBLISHED", value: "PUBLISHED" },
            ]}
          />
        </div>
      )}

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
              style={{ maxWidth: 320, fontFamily: "monospace", fontSize: 12 }}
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

      {actionErr && (
        <Alert type="error" showIcon closable onClose={() => setActionErr(null)} message={actionErr} style={{ marginBottom: 10 }} />
      )}
      {loadError && (
        <Alert type="error" showIcon message={loadError} style={{ marginBottom: 10 }} />
      )}
      {!detail && !loadError && (
        <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>
      )}

      {detail && (
        <>
          {isMine && (
            <>
              <div style={SECTION_HEAD}>Manifest YAML</div>
              <div style={{ marginBottom: 12 }}>
                <Input.TextArea
                  rows={7}
                  value={manifestDraft}
                  onChange={(e) => setManifestDraft(e.target.value)}
                  style={{ fontFamily: "monospace", fontSize: 12, marginBottom: 6 }}
                />
                <Space>
                  <Button
                    size="small"
                    type="primary"
                    icon={<SaveOutlined />}
                    loading={savingManifest}
                    disabled={!manifestDraft.trim() || manifestDraft === (detail.manifestYaml ?? "")}
                    onClick={handleSaveManifest}
                  >
                    Update Manifest
                  </Button>
                  {detail.manifestYaml && (
                    <Button
                      size="small"
                      icon={<CopyOutlined />}
                      onClick={() => ClipboardSetText(detail.manifestYaml).then(() => message.success("Manifest copied"))}
                    >
                      Copy YAML
                    </Button>
                  )}
                </Space>
              </div>
            </>
          )}

          <Input
            prefix={<SearchOutlined style={{ color: "var(--text-faint)" }} />}
            placeholder="Search metadata…"
            allowClear
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            style={{ marginBottom: 10 }}
          />

          <div style={SECTION_HEAD}>Metadata</div>
          <table style={tableStyle}>
            <tbody>
              {isMine && (
                <EditRow
                  search={search}
                  label="Comment"
                  value={commentVal}
                  type="text"
                  onSave={async (v) => {
                    await AlterListingComment(name, v);
                    setCommentVal(v);
                    changed.current = true;
                    message.success("Listing comment updated");
                    await load(name, revision, true);
                  }}
                />
              )}
              {props.map((p) => (
                <InfoRow key={p.key} label={p.key} value={p.value} search={search} />
              ))}
            </tbody>
          </table>
        </>
      )}
    </Modal>
  );
}

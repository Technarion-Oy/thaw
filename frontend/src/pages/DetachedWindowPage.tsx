// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Core IPC & App Lifecycle

import { useEffect, useState } from "react";
import { Alert, Spin, message } from "antd";
import { ApartmentOutlined } from "@ant-design/icons";
import {
  OpenSQLInWorkspaceWindow,
  ReattachWindow,
} from "../../bindings/thaw/internal/app/app";
import { GetERDiagramData } from "../../bindings/thaw/internal/app/erdesignerservice";
import type { DetachedHandoff } from "../../bindings/thaw/internal/app/models";
import { getDetachedHandoffId, getWindowId } from "../utils/windowContext";
import {
  clearTabTransferring,
  fetchDetachedHandoff,
  type DetachedERDiagramPayload,
  type DetachedResultPayload,
  type DetachedTabPayload,
} from "../utils/detachedHandoff";
import DetachedWindowBar from "../components/layout/DetachedWindowBar";
import DetachedTabView from "../components/editor/DetachedTabView";
import DetachedResultView from "../components/results/DetachedResultView";
import ERDiagramContent from "../components/er/ERDiagramContent";

export default function DetachedWindowPage() {
  const [handoff, setHandoff] = useState<DetachedHandoff | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [reattaching, setReattaching] = useState(false);

  // ER diagram live state (updated if user edits tables via ERDesigner or toggles schemas)
  const [erState, setErState] = useState<DetachedERDiagramPayload | null>(null);

  useEffect(() => {
    const handoffId = getDetachedHandoffId();
    if (!handoffId) {
      setLoadError("Missing detached window handoff identifier.");
      return;
    }
    let active = true;
    fetchDetachedHandoff(handoffId)
      .then((h) => {
        if (!active) return;
        setHandoff(h);
        if (h.kind === "er-diagram") {
          try {
            setErState(JSON.parse(h.payload) as DetachedERDiagramPayload);
          } catch (e) {
            setLoadError(`Invalid ER diagram handoff payload: ${String(e)}`);
          }
        }
      })
      .catch((e) => {
        if (active) setLoadError(String(e));
      });
    return () => { active = false; };
  }, []);

  if (loadError) {
    return (
      <div style={{ padding: 24, height: "100vh", background: "var(--bg)" }}>
        <Alert
          type="error"
          showIcon
          message="Could not open detached window"
          description={loadError}
        />
      </div>
    );
  }

  if (!handoff) {
    return (
      <div
        style={{
          height: "100vh",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          background: "var(--bg)",
        }}
      >
        <Spin />
      </div>
    );
  }

  const doReattach = async (kind: string, title: string, tabId: string, payloadObj: unknown) => {
    setReattaching(true);
    try {
      await ReattachWindow({
        windowId: getWindowId(),
        targetWindowId: handoff.sourceWindowId,
        kind,
        title,
        tabId,
        payload: JSON.stringify(payloadObj),
      });
    } catch (e) {
      if (tabId) clearTabTransferring(tabId);
      setReattaching(false);
      message.error(`Could not re-attach: ${String(e)}`);
    }
  };

  if (handoff.kind === "tab" || handoff.kind === "notebook") {
    let parsed: DetachedTabPayload;
    try {
      parsed = JSON.parse(handoff.payload) as DetachedTabPayload;
    } catch (e) {
      return (
        <div style={{ padding: 24, height: "100vh", background: "var(--bg)" }}>
          <Alert type="error" showIcon message="Invalid tab payload" description={String(e)} />
        </div>
      );
    }
    return (
      <DetachedTabView
        sourceWindowId={handoff.sourceWindowId}
        initialPayload={parsed}
        reattaching={reattaching}
        onReattach={(latest) => {
          void doReattach(
            latest.tab.kind === "notebook" ? "notebook" : "tab",
            latest.tab.title,
            latest.tab.id,
            latest,
          );
        }}
      />
    );
  }

  if (handoff.kind === "result") {
    let parsed: DetachedResultPayload;
    try {
      parsed = JSON.parse(handoff.payload) as DetachedResultPayload;
    } catch (e) {
      return (
        <div style={{ padding: 24, height: "100vh", background: "var(--bg)" }}>
          <Alert type="error" showIcon message="Invalid result payload" description={String(e)} />
        </div>
      );
    }
    return (
      <DetachedResultView
        title={handoff.title}
        sourceWindowId={handoff.sourceWindowId}
        payload={parsed}
        reattaching={reattaching}
        onReattach={() => {
          void doReattach("result", handoff.title || parsed.title, parsed.sourceTabId ?? "", parsed);
        }}
      />
    );
  }

  if (handoff.kind === "er-diagram" && erState) {
    const refreshER = async () => {
      try {
        const fresh = await GetERDiagramData(erState.database);
        if (fresh) {
          setErState((prev) => (prev ? { ...prev, data: fresh } : prev));
        }
      } catch (e) {
        message.error(`Failed to refresh ER diagram: ${String(e)}`);
      }
    };

    return (
      <div style={{ display: "flex", flexDirection: "column", height: "100vh", background: "var(--bg)" }}>
        <DetachedWindowBar
          icon={<ApartmentOutlined style={{ fontSize: 13 }} />}
          title={`ER Diagram — ${erState.database}`}
          reattaching={reattaching}
          onReattach={() => {
            void doReattach("er-diagram", `ER Diagram — ${erState.database}`, "", erState);
          }}
        />
        <ERDiagramContent
          database={erState.database}
          data={erState.data}
          initialVisibleSchemas={erState.visibleSchemas}
          detached
          onVisibleSchemasChange={(schemas) => {
            setErState((prev) => (prev ? { ...prev, visibleSchemas: schemas } : prev));
          }}
          onOpenInEditor={(sql) => {
            OpenSQLInWorkspaceWindow(handoff.sourceWindowId, sql)
              .then(() => message.success("Opened query in workspace editor"))
              .catch((e) => message.error(String(e)));
          }}
          onDesignerSuccess={() => { void refreshER(); }}
        />
      </div>
    );
  }

  return (
    <div style={{ padding: 24, height: "100vh", background: "var(--bg)" }}>
      <Alert type="error" showIcon message={`Unsupported detached window kind: ${handoff.kind}`} />
    </div>
  );
}

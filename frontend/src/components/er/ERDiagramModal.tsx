// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: ER Designer

import { Modal, message } from "antd";
import { DetachWindow } from "../../../bindings/thaw/internal/app/app";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import { useQueryStore } from "../../store/queryStore";
import { getWindowId } from "../../utils/windowContext";
import type { DetachedERDiagramPayload } from "../../utils/detachedHandoff";
import ERDiagramContent from "./ERDiagramContent";

interface Props {
  database: string;
  data: snowflake.ERDiagramData;
  initialVisibleSchemas?: string[];
  onClose: () => void;
  onDesignerSuccess?: () => void;
}

export default function ERDiagramModal({
  database,
  data,
  initialVisibleSchemas,
  onClose,
  onDesignerSuccess,
}: Props) {
  const loadInNewTab = useQueryStore((s) => s.loadInNewTab);

  const handleDetach = async (visibleSchemas: string[]) => {
    const payload: DetachedERDiagramPayload = {
      database,
      data,
      visibleSchemas,
    };
    try {
      await DetachWindow({
        kind: "er-diagram",
        title: `ER Diagram — ${database}`,
        sourceWindowId: getWindowId(),
        tabId: "",
        dirty: false,
        payload: JSON.stringify(payload),
      });
      onClose();
    } catch (e) {
      message.error(`Failed to detach ER Diagram: ${String(e)}`);
    }
  };

  return (
    <Modal
      open
      title={`ER Diagram — ${database}`}
      onCancel={onClose}
      footer={null}
      width="90vw"
      styles={{ body: { padding: 0 } }}
    >
      <ERDiagramContent
        database={database}
        data={data}
        initialVisibleSchemas={initialVisibleSchemas}
        onDetach={handleDetach}
        onOpenInEditor={(sql) => {
          loadInNewTab(sql);
          onClose();
        }}
        onDesignerSuccess={onDesignerSuccess}
      />
    </Modal>
  );
}

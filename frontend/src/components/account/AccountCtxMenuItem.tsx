// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import type { ReactNode } from "react";

interface Props {
  icon: ReactNode;
  label: string;
  danger?: boolean;
  onClick: () => void;
}

/** Shared hover-highlighted context-menu row used across account admin panels. */
export default function AccountCtxMenuItem({ icon, label, danger = false, onClick }: Props) {
  return (
    <div
      style={{
        display: "flex",
        alignItems: "center",
        gap: 8,
        padding: "6px 14px",
        fontSize: 13,
        cursor: "pointer",
        color: danger ? "#f85149" : "var(--text)",
      }}
      onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
      onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
      onClick={onClick}
    >
      {icon}
      {label}
    </div>
  );
}

// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: SQL Editor & Diagnostics

import { message } from "antd";
import { PickSaveExportFile, SaveBinaryFile, SaveFile } from "../../bindings/thaw/internal/app/filesystemservice";
import type { QueryResult } from "../store/queryStore";
import { deriveSheetName } from "./excelSheetName";

export interface ExcelSheetInput {
  sql: string;
  index: number;
  result: QueryResult;
}

/** Format a QueryResult as RFC-4180 CSV and save it via the native dialog. */
export async function exportResultToCsv(result: QueryResult): Promise<void> {
  const escape = (v: unknown) => {
    const s = v === null || v === undefined ? "" : String(v);
    return s.includes(",") || s.includes('"') || s.includes("\n")
      ? `"${s.replace(/"/g, '""')}"`
      : s;
  };
  const csv =
    result.columns.map(escape).join(",") +
    "\n" +
    result.rows.map((r) => r.map(escape).join(",")).join("\n");
  const path = await PickSaveExportFile("results.csv", "csv");
  if (!path) return;
  try {
    await SaveFile(path, csv);
    message.success("Exported to CSV");
  } catch (e) {
    message.error(String(e));
  }
}

/**
 * Build a single `.xlsx` workbook with one sheet per resultset (lazy-loading
 * the ~17 MB `xlsx` library on demand) and save it via the native dialog.
 */
export async function writeExcelWorkbook(sheets: ExcelSheetInput[]): Promise<void> {
  if (sheets.length === 0) return;
  const XLSX = await import("xlsx");
  const wb = XLSX.utils.book_new();
  const used = new Set<string>();
  for (const s of sheets) {
    const ws = XLSX.utils.aoa_to_sheet([s.result.columns, ...s.result.rows]);
    XLSX.utils.book_append_sheet(wb, ws, deriveSheetName(s.sql, s.index, used));
  }
  const b64 = XLSX.write(wb, { type: "base64", bookType: "xlsx" });
  const path = await PickSaveExportFile("results.xlsx", "excel");
  if (!path) return;
  try {
    await SaveBinaryFile(path, b64);
    message.success(sheets.length > 1 ? `Exported ${sheets.length} resultsets to Excel` : "Exported to Excel");
  } catch (e) {
    message.error(String(e));
  }
}

// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: SQL Editor & Diagnostics

import { ReadFile } from "../../bindings/thaw/internal/app/filesystemservice";
import { ReadNotebook } from "../../bindings/thaw/internal/app/snowparkservice";
import { useFeatureFlagsStore } from "../store/featureFlagsStore";
import { useQueryStore } from "../store/queryStore";

/**
 * Read a file from disk and open it in a new editor tab. Centralises the
 * `ReadFile → openFile` two-step shared by the File menu, the file-tree, and
 * search-result clicks. Returns `null` on success, or the error string on
 * failure — the caller surfaces it via its own `message` instance (the static
 * import in QueryPage vs. the `App.useApp()` hook in FileBrowser).
 *
 * `preview` (default false) opens the file in the reusable VS Code–style preview
 * tab instead of a permanent one; callers gate this on the user's
 * `editorTabPrefsStore.previewTabsEnabled` preference.
 */
export async function openFileInTab(path: string, preview = false): Promise<string | null> {
  try {
    const content = await ReadFile(path);
    useQueryStore.getState().openFile(path, content, preview);
    return null;
  } catch (e) {
    return String(e);
  }
}

/**
 * Open a file delivered via an OS file association (double-click in Finder /
 * Explorer / file manager) or a single-instance CLI handoff.
 *
 * - `.ipynb` files open as Notebook tabs when the `snowparkNotebooks` feature
 *   flag is enabled (refreshing effective flags first so IT-admin locks are
 *   always respected even on cold startup); otherwise they fall back to a plain
 *   text tab.
 * - `.sql` and other text files open in a permanent editor tab via
 *   `openFileInTab(path, false)`.
 *
 * Files opened this way are NEVER auto-executed.
 */
export async function openExternalFileInTab(path: string): Promise<string | null> {
  if (path.toLowerCase().endsWith(".ipynb")) {
    let flagsLoaded = false;
    try {
      await useFeatureFlagsStore.getState().load();
      flagsLoaded = true;
    } catch {
      // Fail closed: if effective feature flags (including IT-admin locks)
      // cannot be confirmed, fall back to a plain text tab instead of opening
      // a notebook tab.
    }
    if (flagsLoaded && useFeatureFlagsStore.getState().flags.snowparkNotebooks) {
      try {
        const content = await ReadNotebook(path);
        useQueryStore.getState().openNotebook(path, content);
        return null;
      } catch (e) {
        return String(e);
      }
    }
  }
  return openFileInTab(path, false);
}

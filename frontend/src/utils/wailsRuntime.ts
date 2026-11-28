// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Core IPC & App Lifecycle

/**
 * Single frontend boundary for Wails v3 runtime calls (events, native
 * clipboard, system browser). Every component and utility imports runtime
 * helpers from here rather than `@wailsio/runtime` directly — isolating v3's
 * `WailsEvent.data` payload wrapper and `Promise<void>` clipboard API to this
 * one module.
 */

import {
  Browser,
  Call,
  Clipboard,
  Events,
} from "@wailsio/runtime";
// Pull in Wails v3's generated CustomEvents module augmentation so
// Events.CustomEvents maps every registered Go event name to its payload type.
import type {} from "../../bindings/github.com/wailsapp/wails/v3/internal/eventdata";

// Wails v2 rejected failed IPC calls with the plain Go error string; v3 rejects
// with a RuntimeError (extends Error, name = "RuntimeError"), so `String(e)` /
// `${e}` across ~500 UI call sites would otherwise show a "RuntimeError: "
// prefix. Override `toString` once here to return the clean Go error message.
if (Call?.RuntimeError?.prototype) {
  Call.RuntimeError.prototype.toString = function toString(): string {
    return this.message;
  };
}

/** Union of all custom event names registered in Go (`internal/app/events.go`). */
export type ThawEventName = keyof Events.CustomEvents;

/** Generated payload type associated with a registered custom event name. */
export type ThawEventData<E extends ThawEventName> = Events.CustomEvents[E];

/** Subscribe to a typed backend Wails event. Returns an unsubscribe callback. */
export function EventsOn<E extends ThawEventName>(
  eventName: E,
  callback: ThawEventData<E> extends void
    ? () => void
    : (data: ThawEventData<E>) => void,
): () => void {
  return Events.On(eventName, (event) => {
    if (event.data === null || event.data === undefined) {
      (callback as () => void)();
    } else {
      (callback as (data: ThawEventData<E>) => void)(event.data as ThawEventData<E>);
    }
  });
}

/** Emit a typed event to backend Wails listeners. */
export function EventsEmit<E extends ThawEventName>(
  ...args: ThawEventData<E> extends void
    ? [eventName: E]
    : [eventName: E, data: ThawEventData<E>]
): void {
  const [eventName, data] = args;
  const promise =
    args.length === 1
      ? Events.Emit(eventName as never)
      : Events.Emit(eventName, data as never);
  void Promise.resolve(promise).catch(() => {});
}

/** Read plain text from the OS clipboard via the native Wails runtime. */
export function ClipboardGetText(): Promise<string> {
  return Clipboard.Text();
}

/** Write plain text to the OS clipboard via the native Wails runtime. */
export async function ClipboardSetText(text: string): Promise<boolean> {
  try {
    await Clipboard.SetText(text);
    return true;
  } catch {
    return false;
  }
}

/** Open a URL in the user's default system browser. */
export function BrowserOpenURL(url: string): void {
  void Promise.resolve(Browser.OpenURL(url)).catch(() => {});
}

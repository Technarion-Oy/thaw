// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect, vi } from "vitest";

vi.mock("../../../bindings/thaw/internal/app/settingsservice", () => ({
  GetSystemTrayConfig: () => Promise.resolve({ enabled: false }),
  GetSystemTrayStatus: () =>
    Promise.resolve({ available: true, active: false, unavailableReason: "" }),
  SaveSystemTrayConfig: () => Promise.resolve(),
}));

import { deriveSystemTrayModalState } from "./SystemTrayModal";

describe("deriveSystemTrayModalState", () => {
  it("shows unavailable banner and disables toggle when host cannot show tray", () => {
    const out = deriveSystemTrayModalState(
      { enabled: false },
      {
        available: false,
        active: false,
        unavailableReason: "System tray requires a running desktop D-Bus session bus.",
      },
    );
    expect(out.showUnavailableBanner).toBe(true);
    expect(out.toggleDisabled).toBe(true);
    expect(out.statusTag).toBe("unavailable");
  });

  it("reports active tag when tray is available and active", () => {
    const out = deriveSystemTrayModalState(
      { enabled: true },
      { available: true, active: true, unavailableReason: "" },
    );
    expect(out.showUnavailableBanner).toBe(false);
    expect(out.toggleDisabled).toBe(false);
    expect(out.statusTag).toBe("active");
  });

  it("reports off tag when available but not yet active", () => {
    const out = deriveSystemTrayModalState(
      { enabled: false },
      { available: true, active: false, unavailableReason: "" },
    );
    expect(out.showUnavailableBanner).toBe(false);
    expect(out.toggleDisabled).toBe(false);
    expect(out.statusTag).toBe("off");
  });

  it("handles null status before initial IPC load settles", () => {
    const out = deriveSystemTrayModalState({ enabled: false }, null);
    expect(out.showUnavailableBanner).toBe(false);
    expect(out.toggleDisabled).toBe(false);
    expect(out.statusTag).toBe("off");
  });
});

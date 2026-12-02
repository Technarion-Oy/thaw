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
  it("shows unavailable banner and disables toggle/save when host cannot show tray and setting is off", () => {
    const out = deriveSystemTrayModalState(
      { enabled: false },
      {
        available: false,
        active: false,
        unavailableReason: "System tray requires a running desktop D-Bus session bus.",
      },
      false,
    );
    expect(out.showUnavailableBanner).toBe(true);
    expect(out.toggleDisabled).toBe(true);
    expect(out.saveDisabled).toBe(true);
    expect(out.statusTag).toBe("unavailable");
  });

  it("allows turning off and saving enabled=false when tray became unavailable after being persisted enabled", () => {
    const unavailable = {
      available: false,
      active: false,
      unavailableReason: "System tray requires a running desktop D-Bus session bus.",
    };
    // Initially persisted enabled=true: switch must stay interactive so user can turn it off;
    // Save stays disabled until flipped to false.
    const beforeFlip = deriveSystemTrayModalState({ enabled: true }, unavailable, true);
    expect(beforeFlip.showUnavailableBanner).toBe(true);
    expect(beforeFlip.toggleDisabled).toBe(false);
    expect(beforeFlip.saveDisabled).toBe(true);
    expect(beforeFlip.statusTag).toBe("unavailable");

    // After flipping switch to false: Save is enabled so user can persist enabled=false.
    const afterFlip = deriveSystemTrayModalState({ enabled: false }, unavailable, true);
    expect(afterFlip.toggleDisabled).toBe(false);
    expect(afterFlip.saveDisabled).toBe(false);
    expect(afterFlip.statusTag).toBe("unavailable");
  });

  it("reports active tag when tray is available and active", () => {
    const out = deriveSystemTrayModalState(
      { enabled: true },
      { available: true, active: true, unavailableReason: "" },
      true,
    );
    expect(out.showUnavailableBanner).toBe(false);
    expect(out.toggleDisabled).toBe(false);
    expect(out.saveDisabled).toBe(false);
    expect(out.statusTag).toBe("active");
  });

  it("reports off tag when available but not yet active", () => {
    const out = deriveSystemTrayModalState(
      { enabled: false },
      { available: true, active: false, unavailableReason: "" },
      false,
    );
    expect(out.showUnavailableBanner).toBe(false);
    expect(out.toggleDisabled).toBe(false);
    expect(out.saveDisabled).toBe(false);
    expect(out.statusTag).toBe("off");
  });

  it("handles null status before initial IPC load settles", () => {
    const out = deriveSystemTrayModalState({ enabled: false }, null, false);
    expect(out.showUnavailableBanner).toBe(false);
    expect(out.toggleDisabled).toBe(false);
    expect(out.saveDisabled).toBe(false);
    expect(out.statusTag).toBe("off");
  });
});

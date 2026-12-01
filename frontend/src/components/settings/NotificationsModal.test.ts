// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect, vi } from "vitest";

vi.mock("../../../bindings/thaw/internal/app/settingsservice", () => ({
  GetDefaultNotificationConfig: () => Promise.resolve({}),
  GetNotificationConfig: () => Promise.resolve({}),
  GetNotificationStatus: () => Promise.resolve({}),
  RequestNotificationPermission: () => Promise.resolve({}),
  SaveNotificationConfig: () => Promise.resolve(),
  SendTestNotification: () => Promise.resolve(),
}));

import { deriveNotificationModalControls } from "./NotificationsModal";

describe("deriveNotificationModalControls", () => {
  const defaultCfg = {
    initialized: true,
    enabled: true,
    thresholdSeconds: 10,
    dockBadgeEnabled: true,
  };

  it("shows unavailable banner and disables test button when OS notifications are unavailable", () => {
    const out = deriveNotificationModalControls(defaultCfg, {
      available: false,
      permission: "unavailable",
      unavailableReason: "requires bundled macOS .app",
      dockBadgeSupported: true,
    });
    expect(out.banner).toBe("unavailable");
    expect(out.testDisabled).toBe(true);
    expect(out.showDockBadgeToggle).toBe(true);
    expect(out.thresholdDisabled).toBe(false);
  });

  it("shows denied banner and disables test button when permission is denied", () => {
    const out = deriveNotificationModalControls(defaultCfg, {
      available: true,
      permission: "denied",
      unavailableReason: "",
      dockBadgeSupported: true,
    });
    expect(out.banner).toBe("denied");
    expect(out.testDisabled).toBe(true);
  });

  it("shows not_determined banner with test enabled so user can prompt", () => {
    const out = deriveNotificationModalControls(defaultCfg, {
      available: true,
      permission: "not_determined",
      unavailableReason: "",
      dockBadgeSupported: true,
    });
    expect(out.banner).toBe("not_determined");
    expect(out.testDisabled).toBe(false);
  });

  it("hides banners when permission is granted and hides dock badge toggle on non-macOS", () => {
    const out = deriveNotificationModalControls(defaultCfg, {
      available: true,
      permission: "granted",
      unavailableReason: "",
      dockBadgeSupported: false,
    });
    expect(out.banner).toBe("none");
    expect(out.testDisabled).toBe(false);
    expect(out.showDockBadgeToggle).toBe(false);
  });

  it("disables duration threshold only when both notifications and dock badge are off", () => {
    // Notifications off, macOS dock badge on -> threshold still enabled (controls unseen badge).
    expect(
      deriveNotificationModalControls(
        { ...defaultCfg, enabled: false, dockBadgeEnabled: true },
        { available: true, permission: "granted", unavailableReason: "", dockBadgeSupported: true },
      ).thresholdDisabled,
    ).toBe(false);

    // Notifications off, non-macOS (dock badge unsupported) -> threshold disabled.
    expect(
      deriveNotificationModalControls(
        { ...defaultCfg, enabled: false, dockBadgeEnabled: true },
        { available: true, permission: "granted", unavailableReason: "", dockBadgeSupported: false },
      ).thresholdDisabled,
    ).toBe(true);

    // Both off on macOS -> threshold disabled.
    expect(
      deriveNotificationModalControls(
        { ...defaultCfg, enabled: false, dockBadgeEnabled: false },
        { available: true, permission: "granted", unavailableReason: "", dockBadgeSupported: true },
      ).thresholdDisabled,
    ).toBe(true);
  });
});

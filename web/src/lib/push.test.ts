import { afterEach, describe, expect, it, vi } from "vitest";

import { deviceName, rebindPush } from "./push";

describe("deviceName", () => {
  it.each([
    ["Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1", "Safari on iOS"],
    ["Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 CriOS/131.0 Mobile/15E148 Safari/604.1", "Chrome on iOS"],
    ["Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36", "Chrome on Android"],
    ["Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0 Safari/537.36 Edg/131.0", "Edge on Windows"],
    ["Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0", "Firefox on Linux"],
    ["curl/8", "Browser"],
  ])("%s", (ua, want) => expect(deviceName(ua)).toBe(want));
});

describe("rebindPush", () => {
  afterEach(() => vi.unstubAllGlobals());

  /** A browser that may push (permission), with a subscription or none; returns the requests it makes. */
  function browser(permission: string, sub: object | null) {
    const calls: { url: string; body: unknown }[] = [];
    vi.stubGlobal("window", { isSecureContext: true, PushManager: {}, Notification: {} });
    vi.stubGlobal("Notification", { permission });
    vi.stubGlobal("navigator", {
      userAgent: "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0",
      serviceWorker: { getRegistration: async () => ({ pushManager: { getSubscription: async () => sub } }) },
    });
    vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
      calls.push({ url, body: JSON.parse(String(init.body)) });
      return new Response(null, { status: 204 });
    });
    return calls;
  }
  const sub = { endpoint: "https://fcm.googleapis.com/x", toJSON: () => ({ endpoint: "https://fcm.googleapis.com/x", keys: { p256dh: "k", auth: "a" } }) };

  it("subscribes this browser again, under the session signed in now", async () => {
    const calls = browser("granted", sub);
    await rebindPush();
    expect(calls).toEqual([
      { url: "/api/push/subscription", body: { name: "Firefox on Linux", endpoint: "https://fcm.googleapis.com/x", keys: { p256dh: "k", auth: "a" } } },
    ]);
  });

  it("asks nothing and sends nothing without the permission or a subscription", async () => {
    for (const [permission, s] of [["default", sub], ["denied", sub], ["granted", null]] as const) {
      const calls = browser(permission, s);
      await rebindPush();
      expect(calls, permission).toEqual([]);
    }
  });
});

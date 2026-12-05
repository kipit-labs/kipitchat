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

  const key = (bytes: number[]) => new Uint8Array(bytes).buffer;
  /** A browser that may push (permission), subscribed with applicationServerKey (or not at all); the server's key is
   * [1, 2, 3]. Returns the requests it makes and what happened to its subscriptions. */
  function browser(permission: string, applicationServerKey: ArrayBuffer | null) {
    const calls: string[] = [];
    let sub =
      applicationServerKey &&
      ({
        endpoint: "https://fcm.googleapis.com/old",
        options: { applicationServerKey },
        unsubscribe: async () => calls.push("unsubscribe"),
        toJSON: () => ({ endpoint: "https://fcm.googleapis.com/old" }),
      } as object | null);
    const pushManager = {
      getSubscription: async () => sub,
      subscribe: async () => {
        calls.push("subscribe");
        return (sub = { toJSON: () => ({ endpoint: "https://fcm.googleapis.com/new" }) });
      },
    };
    vi.stubGlobal("window", { isSecureContext: true, PushManager: {}, Notification: {} });
    vi.stubGlobal("Notification", { permission });
    vi.stubGlobal("navigator", {
      userAgent: "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0",
      serviceWorker: { getRegistration: async () => ({ pushManager }), register: async () => {}, ready: Promise.resolve({ pushManager }) },
    });
    vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
      calls.push(`${init.method ?? "GET"} ${url} ${init.body ?? ""}`);
      return url === "/api/push" ? Response.json({ public_key: "AQID", devices: [] }) : new Response(null, { status: 204 });
    });
    return calls;
  }

  it("subscribes this browser again, under the session signed in now", async () => {
    const calls = browser("granted", key([1, 2, 3]));
    await rebindPush();
    expect(calls).toEqual(["GET /api/push ", 'PUT /api/push/subscription {"name":"Firefox on Linux","endpoint":"https://fcm.googleapis.com/old"}']);
  });

  it("makes anew a subscription of a key the server no longer has", async () => {
    const calls = browser("granted", key([9, 9, 9]));
    await rebindPush();
    expect(calls.slice(1)).toEqual(["unsubscribe", "subscribe", 'PUT /api/push/subscription {"name":"Firefox on Linux","endpoint":"https://fcm.googleapis.com/new"}']);
  });

  it("asks nothing and sends nothing without the permission or a subscription", async () => {
    for (const [permission, k] of [["default", key([1, 2, 3])], ["denied", key([1, 2, 3])], ["granted", null]] as const) {
      const calls = browser(permission, k);
      await rebindPush();
      expect(calls, permission).toEqual([]);
    }
  });
});

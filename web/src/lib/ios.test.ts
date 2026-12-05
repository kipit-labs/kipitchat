import { afterEach, describe, expect, it, vi } from "vitest";

import { isIOS } from "./ios";

describe("isIOS", () => {
  afterEach(() => vi.unstubAllGlobals());
  const on = (userAgent: string, maxTouchPoints: number) => {
    vi.stubGlobal("navigator", { userAgent, maxTouchPoints });
    return isIOS();
  };
  it("knows iPhones and iPads, iPadOS's Mac-looking Safari too, from Macs", () => {
    expect(on("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)", 5)).toBe(true);
    expect(on("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Safari/605.1.15", 5)).toBe(true);
    expect(on("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Safari/605.1.15", 0)).toBe(false);
    expect(on("Mozilla/5.0 (Linux; Android 15) Chrome/140", 5)).toBe(false);
  });
});

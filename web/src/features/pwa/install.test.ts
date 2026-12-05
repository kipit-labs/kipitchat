import { describe, expect, it } from "vitest";

import { installState } from "./install";

describe("installState", () => {
  const s = { installed: false, prompt: false, ios: false, dismissed: false };
  it("offers the prompt, else the iPhone's steps, else nothing", () => {
    expect(installState({ ...s, prompt: true })).toBe("prompt");
    expect(installState({ ...s, ios: true })).toBe("ios");
    expect(installState(s)).toBe("none");
  });
  it("hides once installed or dismissed", () => {
    expect(installState({ ...s, prompt: true, installed: true })).toBe("none");
    expect(installState({ ...s, ios: true, dismissed: true })).toBe("none");
  });
});

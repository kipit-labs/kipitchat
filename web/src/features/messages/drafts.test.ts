import { beforeEach, describe, expect, it } from "vitest";

import { clearDrafts, draftOf, failed, MAX_DRAFTS, sending, sent, write } from "./drafts";

const attached = { kind: "picture", blob: new Blob(["a"]) } as const;

beforeEach(clearDrafts);

describe("a draft", () => {
  it("is kept by channel, and gone once cleared", () => {
    write("a", { text: "to Ana" });
    write("b", { attached });
    expect(draftOf("a").text).toBe("to Ana");
    expect(draftOf("b").attached).toBe(attached);
    clearDrafts();
    expect([draftOf("a").text, draftOf("b").attached]).toEqual(["", null]);
  });

  it("leaves room for what is typed while it goes", () => {
    write("a", { text: "one", attached });
    const m = sending("a");
    expect(m).toMatchObject({ text: "one", attached });
    expect(draftOf("a")).toMatchObject({ text: "", attached: null, sending: m });
    write("a", { text: "two" });
    sent("a", m.nonce);
    expect(draftOf("a")).toMatchObject({ text: "two", sending: null });
  });

  it("comes back when it fails, and is sent again as the same message until it changes", () => {
    write("a", { text: "one", attached });
    const m = sending("a");
    failed("a", m.nonce);
    expect(draftOf("a")).toMatchObject({ text: "one", attached, sending: null });
    const again = sending("a");
    expect(again.nonce).toBe(m.nonce);
    failed("a", again.nonce);
    write("a", { text: "one!" });
    expect(sending("a").nonce).not.toBe(m.nonce);
  });

  it("comes back over what was typed meanwhile, as another message", () => {
    write("a", { text: "one" });
    const m = sending("a");
    write("a", { text: "two" });
    failed("a", m.nonce);
    expect(draftOf("a").text).toBe("one\ntwo");
    expect(sending("a").nonce).not.toBe(m.nonce);
  });

  it("doesn't come back once cleared, as at sign-out", () => {
    write("a", { text: "one" });
    const m = sending("a");
    clearDrafts();
    failed("a", m.nonce);
    expect(draftOf("a").text).toBe("");
  });

  it("goes when too many are newer, unless it is being sent", () => {
    write("going", { text: "x" });
    sending("going");
    for (let i = 0; i <= MAX_DRAFTS; i++) write(`c${i}`, { text: "x" });
    expect(draftOf("going").sending).not.toBeNull();
    expect([draftOf("c0").text, draftOf("c1").text, draftOf("c2").text]).toEqual(["", "", "x"]);
  });
});

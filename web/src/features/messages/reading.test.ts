import { describe, expect, it } from "vitest";

import { nextSince } from "./reading";

const unread = { last_read_id: "5", unread: true };
const read = { last_read_id: "5", unread: false };
const watching = { visible: true, atEnd: true };
const above = { visible: true, atEnd: false };
const away = { visible: false, atEnd: true };

describe("the line of new messages", () => {
  it("comes after the last message read as the channel opens, if any came since", () => {
    expect(nextSince(undefined, unread, "", above)).toBe("5");
    expect(nextSince(undefined, read, "", above)).toBe("");
    expect(nextSince(undefined, { last_read_id: "", unread: true }, "", above)).toBe(""); // never read: no line
  });

  it("isn't for what is watched as it comes, only for what is missed", () => {
    expect(nextSince("", unread, "", watching)).toBe("");
    expect(nextSince("", unread, "", above)).toBe("5");
    expect(nextSince("", unread, "", away)).toBe("5");
  });

  it("stays once read, and doesn't move in sight: only with the tab hidden", () => {
    expect(nextSince("2", read, "", watching)).toBe("2");
    expect(nextSince("2", unread, "", above)).toBe("2");
    expect(nextSince("2", unread, "", away)).toBe("5");
  });

  it("goes when you write, until something else is missed", () => {
    expect(nextSince("2", unread, "8", above)).toBe(""); // the unreads don't know of it yet
    expect(nextSince("", unread, "8", above)).toBe("");
    expect(nextSince("", { last_read_id: "8", unread: true }, "8", above)).toBe("8");
  });
});

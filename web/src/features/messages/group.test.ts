import { describe, expect, it } from "vitest";

import type { Message } from "./api";
import { opens } from "./group";

const msg = (author: string, at: string, reply = false): Message => ({
  id: at,
  channel_id: "c",
  community_id: "k",
  author_id: author,
  author_name: author,
  body: "hi",
  gif: null,
  picture: null,
  file: null,
  preview: null,
  reply_to: reply ? { id: "r", author_id: "b", author_name: "B", body: "x", deleted: false, gif: false, picture: false, file: "" } : null,
  created_at: at,
  edited_at: null,
});

describe("opens", () => {
  const first = msg("a", "2026-12-05T10:00:00");
  it.each([
    ["the first message", first, undefined, { newDay: true, head: true }],
    ["the same author soon after", msg("a", "2026-12-05T10:04:59"), first, { newDay: false, head: false }],
    ["the same author 5 minutes later", msg("a", "2026-12-05T10:05:01"), first, { newDay: false, head: true }],
    ["another author", msg("b", "2026-12-05T10:01:00"), first, { newDay: false, head: true }],
    ["a reply", msg("a", "2026-12-05T10:01:00", true), first, { newDay: false, head: true }],
    ["the next day", msg("a", "2026-12-06T10:00:00"), msg("a", "2026-12-05T23:59:00"), { newDay: true, head: true }],
    ["a deleted account after another", msg("", "2026-12-05T10:01:00"), msg("", "2026-12-05T10:00:00"), { newDay: false, head: true }],
  ])("%s", (_, m, prev, want) => expect(opens(m, prev)).toEqual(want));
  it("starts a group under the New messages line", () =>
    expect(opens(msg("a", "2026-12-05T10:01:00"), first, true)).toEqual({ newDay: false, head: true }));
});

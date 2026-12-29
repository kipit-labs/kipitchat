import { describe, expect, it } from "vitest";

import { react, removeAuthor, updateMessage, type Message, type Pages, type Reaction } from "./api";
import { tally } from "./tally";

const r = (user_id: string, emoji = "👍"): Reaction => ({ emoji, user_id, name: user_id });
const msg = (reactions?: Reaction[]) => ({ id: "1", author_id: "ana", community_id: "k", body: "hi", reply_to: null, reactions }) as Message;
const pages = (m: Message): Pages => ({ pages: [{ messages: [m], older: false, newer: false }], pageParams: [{}] });
const of = (d: Pages | undefined) => d?.pages[0].messages[0].reactions?.map((x) => x.user_id + x.emoji);

describe("tally", () => {
  it("counts by emoji, in a fixed order, and says which are mine", () => {
    const got = tally(msg([r("bo", "🎉"), r("me"), r("bo")]), "me", new Set());
    expect(got.map((x) => [x.emoji, x.people.length, x.mine])).toEqual([["👍", 2, true], ["🎉", 1, false]]);
    expect(tally(msg(), "me", new Set())).toEqual([]);
  });
  it("leaves out the people you blocked, but in a private conversation", () => {
    const m = msg([r("bo"), r("cy")]);
    expect(tally(m, "me", new Set(["bo"]))[0].people).toEqual([r("cy")]);
    expect(tally({ ...m, community_id: "" }, "me", new Set(["bo"]))[0].people).toHaveLength(2);
  });
});

describe("a message's reactions", () => {
  it("come and go once each, however often they are told", () => {
    let d = react(pages(msg()), "1", r("bo"), true);
    d = react(d, "1", r("bo"), true);
    d = react(d, "1", r("bo", "🎉"), true);
    expect(of(d)).toEqual(["bo👍", "bo🎉"]);
    d = react(react(d, "1", r("bo"), false), "1", r("cy"), false);
    expect(of(d)).toEqual(["bo🎉"]);
    expect(of(react(d, "other", r("cy"), true))).toEqual(["bo🎉"]);
  });
  it("stay through an edit, and go with their account", () => {
    const d = pages(msg([r("bo"), r("cy")]));
    expect(of(updateMessage(d, msg()))).toEqual(["bo👍", "cy👍"]);
    expect(of(removeAuthor(d, "bo"))).toEqual(["cy👍"]);
  });
});

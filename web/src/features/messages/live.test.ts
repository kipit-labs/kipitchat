import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";

import { keys } from "@/features/communities/api";

import { flatten, messagesKey, type Message, type Pages } from "./api";
import { apply } from "./live";

const msg = (id: string, body = "hi"): Message => ({
  id,
  channel_id: "c",
  community_id: "k",
  author_id: "a",
  author_name: "Ana",
  body,
  reply_to: null,
  created_at: "",
  edited_at: null,
});

const client = () => {
  const qc = new QueryClient();
  qc.setQueryData<Pages>(messagesKey("c"), { pages: [{ messages: [msg("1")], older: false, newer: false }], pageParams: [{}] });
  return qc;
};
const bodies = (qc: QueryClient) => flatten(qc.getQueryData<Pages>(messagesKey("c"))).map((m) => m.body);

describe("apply", () => {
  it("keeps a channel's messages live", () => {
    const qc = client();
    apply(qc, "me", { t: "message.new", d: msg("2", "yo") });
    expect(bodies(qc)).toEqual(["hi", "yo"]);
    apply(qc, "me", { t: "message.edit", d: msg("2", "yo!") });
    expect(bodies(qc)).toEqual(["hi", "yo!"]);
    apply(qc, "me", { t: "message.delete", d: { id: "1", channel_id: "c", community_id: "k" } });
    expect(bodies(qc)).toEqual(["yo!"]);
  });

  it("puts me out of a community I'm removed from, and refreshes its members for others", () => {
    const qc = client();
    for (const k of [keys.community("k"), keys.communities, keys.members("k")]) qc.setQueryData(k, []);
    apply(qc, "me", { t: "member.remove", d: { community_id: "k", user_id: "bo" } });
    expect(qc.getQueryState(keys.members("k"))?.isInvalidated).toBe(true);
    expect(qc.getQueryState(keys.community("k"))?.isInvalidated).toBe(false);
    apply(qc, "me", { t: "member.remove", d: { community_id: "k", user_id: "me" } });
    expect(qc.getQueryState(keys.community("k"))?.isInvalidated).toBe(true);
    expect(qc.getQueryState(keys.communities)?.isInvalidated).toBe(true);
  });

  it("drops the messages of an account that went", () => {
    const qc = client();
    apply(qc, "me", { t: "message.new", d: { ...msg("2", "re"), author_id: "b", reply_to: { id: "1", author_id: "a", author_name: "Ana", body: "hi", deleted: false } } });
    apply(qc, "me", { t: "member.remove", d: { community_id: "k", user_id: "a" } });
    expect(bodies(qc)).toEqual(["hi", "re"]); // kicked: what she said stays
    apply(qc, "me", { t: "member.remove", d: { community_id: "k", user_id: "a", erased: true } });
    const left = flatten(qc.getQueryData<Pages>(messagesKey("c")));
    expect(left.map((m) => m.body)).toEqual(["re"]);
    expect(left[0].reply_to).toMatchObject({ deleted: true, body: "" });
  });
});

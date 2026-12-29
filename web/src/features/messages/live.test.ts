import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";

import { keys } from "@/features/communities/api";
import { directsKey } from "@/features/directs/api";

import { flatten, messagesKey, messagesQuery, type Message, type Page, type Pages } from "./api";
import { apply, live } from "./live";

const msg = (id: string, body = "hi"): Message => ({
  id,
  channel_id: "c",
  community_id: "k",
  author_id: "a",
  author_name: "Ana",
  body,
  gif: null, picture: null, file: null, preview: null,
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
    apply(qc, "me", { t: "message.react", d: { id: "2", channel_id: "c", community_id: "k", on: true, emoji: "👍", user_id: "bo", name: "Bo" } });
    expect(flatten(qc.getQueryData<Pages>(messagesKey("c")))[1].reactions).toEqual([{ emoji: "👍", user_id: "bo", name: "Bo" }]);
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

  it("shows a link's preview, keeps it through an answer read before it came, and takes it away", () => {
    const qc = client();
    const preview = { url: "https://a.example", site: "a.example", title: "A", text: "", picture: null, picture_id: "" };
    const shown = () => flatten(qc.getQueryData<Pages>(messagesKey("c")))[0].preview;
    apply(qc, "me", { t: "message.preview", d: { id: "1", channel_id: "c", preview } });
    expect(shown()).toEqual(preview);
    apply(qc, "me", { t: "message.edit", d: msg("1") });
    expect(shown()).toEqual(preview);
    apply(qc, "me", { t: "message.edit", d: msg("1", "no link") });
    expect(shown()).toBeNull();
    apply(qc, "me", { t: "message.preview", d: { id: "1", channel_id: "c", preview } });
    apply(qc, "me", { t: "message.preview", d: { id: "1", channel_id: "c", preview: null } });
    expect(shown()).toBeNull();
  });

  it("refreshes the communities when my channels change, and forgets the messages of those not open", () => {
    const qc = client();
    for (const k of [keys.community("k"), keys.channelMembers("k", "c")]) qc.setQueryData(k, []);
    apply(qc, "me", { t: "channels", d: {} });
    expect(qc.getQueryState(keys.community("k"))?.isInvalidated).toBe(true);
    expect(qc.getQueryState(keys.channelMembers("k", "c"))?.isInvalidated).toBe(true);
    expect(qc.getQueryData(messagesKey("c"))).toBeUndefined();
  });

  it("refreshes the conversations on a private message, a friend made or lost, and an account gone", () => {
    const qc = client();
    const stale = (f: Parameters<typeof apply>[2]) => {
      qc.setQueryData(directsKey, []);
      apply(qc, "me", f);
      return qc.getQueryState(directsKey)?.isInvalidated;
    };
    expect(stale({ t: "message.new", d: { ...msg("2"), community_id: "" } })).toBe(true);
    expect(stale({ t: "friends", d: null })).toBe(true);
    expect(stale({ t: "member.remove", d: { community_id: "", user_id: "a", erased: true } })).toBe(true);
    expect(stale({ t: "message.new", d: msg("3") })).toBe(false); // a community's
    expect(stale({ t: "member.remove", d: { community_id: "k", user_id: "a" } })).toBe(false);
  });

  it("drops the messages of an account that went", () => {
    const qc = client();
    apply(qc, "me", { t: "message.new", d: { ...msg("2", "re"), author_id: "b", reply_to: { id: "1", author_id: "a", author_name: "Ana", body: "hi", deleted: false, gif: false } } });
    apply(qc, "me", { t: "member.remove", d: { community_id: "k", user_id: "a" } });
    expect(bodies(qc)).toEqual(["hi", "re"]); // kicked: what she said stays
    apply(qc, "me", { t: "member.remove", d: { community_id: "k", user_id: "a", erased: true } });
    const left = flatten(qc.getQueryData<Pages>(messagesKey("c")));
    expect(left.map((m) => m.body)).toEqual(["re"]);
    expect(left[0].reply_to).toMatchObject({ deleted: true, body: "" });
  });
});

describe("live", () => {
  it("keeps what comes while a channel is fetched", async () => {
    const qc = new QueryClient();
    const cache = live(qc, "me");
    let answer!: () => void;
    const fetching = qc.fetchInfiniteQuery({
      ...messagesQuery("c"),
      queryFn: () => new Promise<Page>((resolve) => (answer = () => resolve({ messages: [msg("1")], older: false, newer: false }))),
    });
    cache.receive({ t: "message.new", d: msg("2", "meanwhile") });
    cache.receive({ t: "message.new", d: msg("1") }); // in the result too: once
    answer();
    await fetching;
    expect(bodies(qc)).toEqual(["hi", "meanwhile"]);
    cache.receive({ t: "message.new", d: msg("3", "after") });
    expect(bodies(qc)).toEqual(["hi", "meanwhile", "after"]);
    cache.stop();
  });
});

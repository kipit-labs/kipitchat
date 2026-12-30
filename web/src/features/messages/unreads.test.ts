import { QueryClient } from "@tanstack/react-query";
import i18n from "i18next";
import { beforeAll, describe, expect, it } from "vitest";
import { socialKeys } from "@kipit-labs/social";

import en from "@/locales/en.json";
import fr from "@/locales/fr.json";

import type { Message } from "./api";
import { applyUnread, badge, onMention, onMessage, setUnread, unreadStatus, unreadsKey, type Unread } from "./unreads";

const u = (channel: string, last: string, rest: Partial<Unread> = {}): Unread => ({
  community_id: "k",
  channel_id: channel,
  last_read_id: last,
  unread: false,
  mentions: 0,
  notify: "",
  ...rest,
});

const msg = (id: string, author: string): Message => ({
  id,
  channel_id: "c",
  community_id: "k",
  author_id: author,
  author_name: "",
  body: "hi",
  gif: null,
  picture: null,
  file: null,
  preview: null,
  reply_to: null,
  created_at: "",
  edited_at: null,
});

describe("unreads", () => {
  it("counts a mention after the last read, takes it back, and ignores one already read", () => {
    let list = [u("c", "5"), u("d", "")];
    list = onMention(list, { community_id: "k", channel_id: "c", message_id: "6", on: true })!;
    expect(list[0]).toMatchObject({ unread: true, mentions: 1 });
    list = onMention(list, { community_id: "k", channel_id: "c", message_id: "4", on: true })!;
    expect(list[0].mentions).toBe(1);
    list = onMention(list, { community_id: "k", channel_id: "c", message_id: "6", on: false })!;
    list = onMention(list, { community_id: "k", channel_id: "c", message_id: "7", on: false })!;
    expect(list[0].mentions).toBe(0);
    expect(list[1]).toEqual(u("d", ""));
  });

  it("makes a channel unread on another's message and read on mine", () => {
    let list = onMessage([u("c", "5", { mentions: 2 })], msg("6", "bo"), "me")!;
    expect(list[0]).toMatchObject({ unread: true, mentions: 2, last_read_id: "5" });
    list = onMessage(list, msg("7", "me"), "me")!;
    expect(list[0]).toMatchObject({ unread: false, mentions: 0, last_read_id: "7" });
    expect(onMessage(list, msg("3", "bo"), "me")![0].unread).toBe(false); // older than the last read
  });

  it("marks nothing unread in a community from someone you blocked", () => {
    const qc = new QueryClient();
    qc.setQueryData(socialKeys.blocks(), [{ id: "bo", name: "Bo" }]);
    qc.setQueryData(unreadsKey, [u("c", "5")]);
    applyUnread(qc, "me", { t: "message.new", d: msg("6", "bo") });
    expect(qc.getQueryData<Unread[]>(unreadsKey)![0].unread).toBe(false);
    applyUnread(qc, "me", { t: "message.new", d: msg("7", "cy") });
    expect(qc.getQueryData<Unread[]>(unreadsKey)![0].unread).toBe(true);
  });

  it("counts a missed call for the one called, and reads nothing for its caller", () => {
    const call = { ...msg("6", "bo"), community_id: "", body: "", missed_call: true };
    const list = onMessage([u("c", "5", { community_id: "" })], call, "me")!;
    expect(list[0]).toMatchObject({ unread: true, mentions: 1 });
    expect(onMessage(list, { ...call, id: "7", author_id: "me" }, "me")![0]).toMatchObject({ last_read_id: "5", unread: true, mentions: 1 });
  });

  it("counts each message of a private conversation, but yours and those read", () => {
    const direct = { ...msg("6", "bo"), community_id: "" };
    let list = onMessage([u("c", "5", { community_id: "" })], direct, "me")!;
    list = onMessage(list, { ...direct, id: "7" }, "me")!;
    list = onMessage(list, { ...direct, id: "4" }, "me")!;
    expect(list[0]).toMatchObject({ unread: true, mentions: 2 });
    expect(onMessage(list, { ...direct, id: "8", author_id: "me" }, "me")![0]).toMatchObject({ unread: false, mentions: 0 });
  });

  it("takes a read from another tab, but never back", () => {
    const list = [u("c", "5")];
    expect(setUnread(list, u("c", "7"))![0].last_read_id).toBe("7");
    expect(setUnread(list, u("c", "3"))![0].last_read_id).toBe("5");
  });

  it("adds up a community's badge, or everyone's", () => {
    const list = [u("c", "", { mentions: 2, unread: true }), u("d", "", { unread: true, community_id: "other" }), u("e", "", { mentions: 1 })];
    expect(badge(list, "k")).toEqual({ mentions: 3, unread: true });
    expect(badge(list, "none")).toEqual({ mentions: 0, unread: false });
    expect(badge(list)).toEqual({ mentions: 3, unread: true });
    expect(badge([...list, u("f", "", { mentions: 5, community_id: "" })], "")).toEqual({ mentions: 5, unread: false }); // the conversations'
    expect(badge(undefined)).toEqual({ mentions: 0, unread: false });
  });

  it("applies the socket's frames, and refetches for a channel it doesn't know, an unread message's delete or one's removal", async () => {
    const qc = new QueryClient();
    applyUnread(qc, "me", { t: "read", d: u("c", "9") }); // nothing fetched yet: nothing to change
    expect(qc.getQueryData(unreadsKey)).toBeUndefined();
    qc.setQueryData(unreadsKey, [u("c", "5")]);
    applyUnread(qc, "me", { t: "mention", d: { community_id: "k", channel_id: "c", message_id: "6", on: true } });
    applyUnread(qc, "me", { t: "message.new", d: msg("6", "bo") });
    expect(qc.getQueryData<Unread[]>(unreadsKey)![0]).toMatchObject({ unread: true, mentions: 1 });
    applyUnread(qc, "me", { t: "read", d: u("c", "6") });
    expect(qc.getQueryData<Unread[]>(unreadsKey)![0]).toMatchObject({ unread: false, mentions: 0 });
    const stale = () => qc.getQueryState(unreadsKey)!.isInvalidated;
    for (const f of [
      { t: "member.remove", d: { community_id: "k", user_id: "bo" } },
      { t: "message.delete", d: { id: "6", channel_id: "c" } }, // read already
      { t: "message.delete", d: { id: "8", channel_id: "d" } }, // in a channel with nothing unread
      { t: "message.delete", d: { id: "8", channel_id: "x" } },
    ]) {
      qc.setQueryData(unreadsKey, [u("c", "6", { unread: true }), u("d", "6")]);
      applyUnread(qc, "me", f);
      expect(stale(), f.t).toBe(false);
    }
    for (const f of [
      { t: "message.new", d: { ...msg("8", "bo"), channel_id: "new" } },
      { t: "message.delete", d: { id: "7", channel_id: "c" } },
      { t: "member.remove", d: { community_id: "k", user_id: "me" } },
    ]) {
      qc.setQueryData(unreadsKey, [u("c", "6", { unread: true })]);
      applyUnread(qc, "me", f);
      expect(stale(), f.t).toBe(true);
    }
  });
});

describe("unreadStatus", () => {
  beforeAll(() => i18n.init({ lng: "fr", resources: { en: { translation: en }, fr: { translation: fr } } }));
  it("says the mentions, in French plurals, or that it's unread", () => {
    const t = i18n.t.bind(i18n);
    expect(unreadStatus(t, { mentions: 0, unread: false })).toBe("");
    expect(unreadStatus(t, { mentions: 0, unread: true })).toBe("non lu");
    expect(unreadStatus(t, { mentions: 1, unread: true })).toBe("1 mention");
    expect(unreadStatus(t, { mentions: 1_000_000, unread: true })).toBe("1000000 de mentions");
    expect(unreadStatus(t, { mentions: 2, unread: true }, true)).toBe("2 messages non lus");
  });
});

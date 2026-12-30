import { useQuery, type QueryClient } from "@tanstack/react-query";
import type { TFunction } from "i18next";
import { useEffect } from "react";
import { setPageTitle } from "@kipit-labs/kipitidy/page-title";
import { socialKeys, type Person } from "@kipit-labs/social";

import { request } from "@/lib/api";
import type { Frame } from "@/lib/socket";

import type { Message } from "./api";

/** What pushes to you: every message, what mentions you, or nothing. A channel's "" follows its community. */
export type NotifyLevel = "all" | "mentions" | "none";

/** Where you are in a text channel: the last message read, whether one came after it, how many of those mention you
 * (each of them, in a private conversation, whose community_id is ""). */
export type Unread = {
  community_id: string;
  channel_id: string;
  /** "" for a channel never read. */
  last_read_id: string;
  unread: boolean;
  mentions: number;
  notify: NotifyLevel | "";
};

/** A mention frame: message_id mentions you (on), or no longer does (an edit, a delete). */
export type Mention = { community_id: string; channel_id: string; message_id: string; on: boolean };

const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) });
const ch = (id: string) => `/channels/${encodeURIComponent(id)}`;

export const unreadsApi = {
  list: () => request<Unread[]>("/unreads"),
  read: (channel: string, last_read_id: string) => request<Unread>(`${ch(channel)}/read`, json("PUT", { last_read_id })),
  notify: (channel: string, level: NotifyLevel | "") => request<void>(`${ch(channel)}/notify`, json("PUT", { level })),
};

export const unreadsKey = ["unreads"] as const;

/** Your unreads in every text channel of your communities and your conversations; the socket keeps them current, a reconnect refetches them. */
export const useUnreads = () => useQuery({ queryKey: unreadsKey, queryFn: unreadsApi.list, staleTime: Infinity });

/** list with channel's unread changed by f; unchanged when the channel isn't in it. */
function change(list: Unread[] | undefined, channel: string, f: (u: Unread) => Unread): Unread[] | undefined {
  return list?.map((u) => (u.channel_id === channel ? f(u) : u));
}

/** list with u in place of its channel's: the server's word, after a read on any of your tabs. Never moves back. */
export const setUnread = (list: Unread[] | undefined, u: Unread) =>
  change(list, u.channel_id, (o) => (o.last_read_id > u.last_read_id ? o : u));

/** list after a message: yours reads the channel up to it (as the server does), but for a call of yours missed; another's
 * makes it unread, and counts in a private conversation. */
export const onMessage = (list: Unread[] | undefined, m: Message, me: string) =>
  change(list, m.channel_id, (u) =>
    m.author_id === me ? (m.missed_call ? u : { ...u, last_read_id: m.id, unread: false, mentions: 0 }) : m.id > u.last_read_id ? { ...u, unread: true, mentions: u.mentions + (m.community_id ? 0 : 1) } : u,
  );

/** list after a mention, or its taking back, of a message after the last read: the count follows. */
export const onMention = (list: Unread[] | undefined, e: Mention) =>
  change(list, e.channel_id, (u) =>
    e.message_id <= u.last_read_id ? u : e.on ? { ...u, unread: true, mentions: u.mentions + 1 } : { ...u, mentions: Math.max(0, u.mentions - 1) },
  );

/** The badge of what list holds, for one community (the conversations for "") or all of them: mentions, and whether anything is unread. */
export function badge(list: Unread[] | undefined, community?: string) {
  let mentions = 0;
  let unread = false;
  for (const u of list ?? []) {
    if (community !== undefined && u.community_id !== community) continue;
    mentions += u.mentions;
    unread ||= u.unread;
  }
  return { mentions, unread };
}

/** What a badge says to screen readers: "2 mentions" ("2 unread messages" of a conversation), "unread", or "" for
 * nothing new. */
export function unreadStatus(t: TFunction, b: { mentions: number; unread: boolean }, direct = false) {
  return b.mentions ? t(direct ? "unreads.messages" : "unreads.mentions", { count: b.mentions }) : b.unread ? t("unreads.unread") : "";
}

/** Shows your mentions, or that something is unread, in the tab's title; or first, what can't wait. */
export function useTitleBadge(first?: string) {
  const { mentions, unread } = badge(useUnreads().data);
  useEffect(() => {
    setPageTitle({ badge: first ? `${first} · ` : mentions ? `(${mentions}) ` : unread ? "• " : "" });
    return () => setPageTitle({ badge: "" });
  }, [first, mentions, unread]);
}

/** Applies a socket frame to the unreads. A message in a channel they don't know (just made) refetches them, and so do
 * a delete of an unread message, which may have been the last one, being put out of a community, and channels come or gone. */
export function applyUnread(qc: QueryClient, me: string, f: Frame) {
  const list = qc.getQueryData<Unread[]>(unreadsKey);
  if (!list) return;
  switch (f.t) {
    case "read":
      qc.setQueryData<Unread[]>(unreadsKey, (l) => setUnread(l, f.d as Unread));
      break;
    case "mention":
      qc.setQueryData<Unread[]>(unreadsKey, (l) => onMention(l, f.d as Mention));
      break;
    case "message.new": {
      const m = f.d as Message;
      // Nothing is unread in a community from someone you blocked, as the server has it.
      if (m.community_id && qc.getQueryData<Person[]>(socialKeys.blocks())?.some((p) => p.id === m.author_id)) break;
      if (list.some((u) => u.channel_id === m.channel_id)) qc.setQueryData<Unread[]>(unreadsKey, (l) => onMessage(l, m, me));
      else void qc.invalidateQueries({ queryKey: unreadsKey });
      break;
    }
    case "message.delete": {
      // Its mentions are taken back by their own frames; only whether the channel is still unread needs the server.
      const m = f.d as { id: string; channel_id: string };
      const u = list.find((x) => x.channel_id === m.channel_id);
      if (u?.unread && m.id > u.last_read_id) void qc.invalidateQueries({ queryKey: unreadsKey });
      break;
    }
    case "channels":
      void qc.invalidateQueries({ queryKey: unreadsKey });
      break;
    case "member.remove":
      if ((f.d as { user_id: string }).user_id === me) void qc.invalidateQueries({ queryKey: unreadsKey });
      break;
  }
}

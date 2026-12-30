import { infiniteQueryOptions, type InfiniteData } from "@tanstack/react-query";

import { request } from "@/lib/api";

import type { Gif } from "./gifs";
import type { Attached, Picture } from "./pictures";

/** What a reply shows of the message it replies to; gif says it is a GIF, picture that it has one, file the name of its file, missed_call that it is one. */
export type Reply = { id: string; author_id: string; author_name: string; author_picture?: string; author_avatar_id?: string; body: string; deleted: boolean; gif: boolean; picture: boolean; file: string; missed_call?: boolean };
/** A message's file other than a picture; its name is cleaned by the server. */
export type FileData = { name: string; size: number };
/** A person's emoji on a message. */
export type Reaction = { emoji: string; user_id: string; name: string };
/** What the page of a message's link says of itself; picture_id names its picture's file. */
export type Preview = { url: string; site: string; title: string; text: string; picture: Picture | null; picture_id: string };
export type Message = {
  id: string;
  channel_id: string;
  community_id: string;
  /** "" once the author's account is deleted. */
  author_id: string;
  author_name: string;
  /** The version of their picture (lib/picture), as every picture field. */
  author_picture?: string;
  /** Their id at kipitid, which their avatar is drawn from, as every avatar_id. */
  author_avatar_id?: string;
  /** "" for a GIF message and a missed call, maybe for one with a picture or a file. */
  body: string;
  gif: Gif | null;
  picture: Picture | null;
  file: FileData | null;
  /** No message written: a call of its author's you missed, or the other person of the conversation did. */
  missed_call?: boolean;
  preview: Preview | null;
  reply_to: Reply | null;
  /** Oldest first; none is left out. */
  reactions?: Reaction[];
  created_at: string;
  edited_at: string | null;
};

/** A page of history, oldest first; older and newer say whether there is more before and after it. */
export type Page = { messages: Message[]; older: boolean; newer: boolean };
export type Param = { before?: string; after?: string };
export type Pages = InfiniteData<Page, Param>;

/** The server's page size, and the most messages a channel keeps in memory (docs/design.md, Memory budgets). */
export const PAGE = 50;
export const CAP = 200;
export const MAX_BODY = 4000;
/** How much of the message replied to a reply shows, as the server sends it. */
const PREVIEW = 200;

const path = (channel: string) => `/channels/${encodeURIComponent(channel)}/messages`;
const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) });

export const messagesApi = {
  page: async (channel: string, p: Param): Promise<Page> => {
    const q = p.before ? `?before=${p.before}` : p.after ? `?after=${p.after}` : "";
    const messages = await request<Message[]>(path(channel) + q);
    const full = messages.length === PAGE;
    return { messages, older: p.after ? true : full, newer: p.after ? full : !!p.before };
  },
  /** A page with message id in its middle, or where it was once deleted. */
  around: async (channel: string, id: string): Promise<Page> => {
    // Ids are 26 characters: one more comes right after this message, and before any other.
    const [to, from] = await Promise.all([messagesApi.page(channel, { before: `${id}0` }), messagesApi.page(channel, { after: id })]);
    const half = PAGE / 2;
    return { messages: [...to.messages.slice(-half), ...from.messages.slice(0, half)], older: to.messages.length > half, newer: from.messages.length > half };
  },
  send: (channel: string, m: { nonce: string; body: string; gif?: string; reply_to?: string }) => request<Message>(path(channel), json("POST", m)),
  /** Sends m with a picture or a file: in this order, the server reads m before it takes the file. */
  sendWith: (channel: string, m: { nonce: string; body: string; reply_to?: string }, a: Attached) => {
    const body = new FormData();
    body.append("message", JSON.stringify(m));
    body.append(a.kind, a.blob);
    return request<Message>(`/channels/${encodeURIComponent(channel)}/${a.kind}s`, { method: "POST", body });
  },
  edit: (channel: string, id: string, body: string) => request<Message>(`${path(channel)}/${id}`, json("PATCH", { body })),
  react: (channel: string, id: string, emoji: string, on: boolean) =>
    request<void>(`${path(channel)}/${id}/reactions/${encodeURIComponent(emoji)}`, { method: on ? "PUT" : "DELETE" }),
  removePreview: (channel: string, id: string) => request<void>(`${path(channel)}/${id}/preview`, { method: "DELETE" }),
  remove: (channel: string, id: string) => request<void>(`${path(channel)}/${id}`, { method: "DELETE" }),
};

export const messagesKey = (channel: string) => ["messages", channel] as const;

/** The message each channel is to open at rather than at its newest, until it shows: one named, or the last one read. */
export const openAt = new Map<string, string>();

/**
 * A channel's messages as a window of at most CAP: pages of PAGE going up (before) and down (after); past CAP the page
 * at the other end goes, and comes back from the server when scrolled to again. It starts at the newest, or at the
 * message openAt has for the channel.
 */
export const messagesQuery = (channel: string) =>
  infiniteQueryOptions({
    queryKey: messagesKey(channel),
    queryFn: ({ pageParam }) => {
      const at = !pageParam.before && !pageParam.after && openAt.get(channel);
      return at ? messagesApi.around(channel, at) : messagesApi.page(channel, pageParam);
    },
    initialPageParam: {} as Param,
    getPreviousPageParam: (first: Page): Param | undefined =>
      first.older && first.messages.length ? { before: first.messages[0].id } : undefined,
    getNextPageParam: (last: Page): Param | undefined =>
      last.newer && last.messages.length ? { after: last.messages[last.messages.length - 1].id } : undefined,
    maxPages: CAP / PAGE,
    // The socket keeps it fresh; a reconnect starts it over (live.tsx).
    staleTime: Infinity,
  });

/** A nonce for a message to send: sending again with it gives the same message. Works over plain HTTP too. */
export const nonce = () => [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, "0")).join("");

const has = (data: Pages, id: string) => data.pages.some((p) => p.messages.some((m) => m.id === id));

/**
 * data with m added at the end, if the window reaches the newest messages (else it comes when scrolled down to), and
 * not there already. Pages hold PAGE at most, a new one starting past it, and there are CAP / PAGE at most (as
 * maxPages keeps them when scrolling): the oldest page goes, so the window never holds more than CAP. A message with
 * no body, GIF, picture nor file, and no missed call, is a deleted one (a resend's answer): it isn't added.
 */
export function addMessage(data: Pages | undefined, m: Message): Pages | undefined {
  if (!data?.pages.length || (!m.body && !m.gif && !m.picture && !m.file && !m.missed_call) || has(data, m.id) || data.pages[data.pages.length - 1].newer) return data;
  const pages = [...data.pages];
  const pageParams = [...data.pageParams];
  const last = pages[pages.length - 1];
  if (last.messages.length < PAGE) pages[pages.length - 1] = { ...last, messages: [...last.messages, m] };
  else {
    pages[pages.length - 1] = { ...last, newer: true };
    pages.push({ messages: [m], older: true, newer: false });
    pageParams.push({ after: last.messages[last.messages.length - 1].id });
  }
  while (pages.length > CAP / PAGE) {
    pages.shift();
    pageParams.shift();
    pages[0] = { ...pages[0], older: true };
  }
  return { pages, pageParams };
}

/** data with each message changed by f; replies to them follow. */
function mapMessages(data: Pages | undefined, f: (m: Message) => Message | null): Pages | undefined {
  if (!data) return data;
  return {
    ...data,
    pages: data.pages.map((p) => ({ ...p, messages: p.messages.map(f).filter((m): m is Message => m !== null) })),
  };
}

/** data with m in place of its old self, and the replies to it showing its new start. Its reactions stay: their own frames change them.
 * So does its preview when m, read before it came, has the same text. */
export const updateMessage = (data: Pages | undefined, m: Message) =>
  mapMessages(data, (o) =>
    o.id === m.id ? { ...m, reactions: o.reactions, preview: m.preview ?? (o.body === m.body ? o.preview : null) } : o.reply_to?.id === m.id ? { ...o, reply_to: { ...o.reply_to, body: [...m.body].slice(0, PREVIEW).join("") } } : o,
  );

/** data with the preview of message id, or without for null. */
export const setPreview = (data: Pages | undefined, id: string, preview: Preview | null) => mapMessages(data, (o) => (o.id === id ? { ...o, preview } : o));

/** data with r on message id, or off it: what it was already changes nothing. */
export const react = (data: Pages | undefined, id: string, r: Reaction, on: boolean) =>
  mapMessages(data, (o) => {
    if (o.id !== id) return o;
    const same = (x: Reaction) => x.user_id === r.user_id && x.emoji === r.emoji;
    const had = o.reactions ?? [];
    return on === had.some(same) ? o : { ...o, reactions: on ? [...had, r] : had.filter((x) => !same(x)) };
  });

/** data without message id, the replies to it saying it is gone. */
export const removeMessage = (data: Pages | undefined, id: string) =>
  mapMessages(data, (o) => (o.id === id ? null : o.reply_to?.id === id ? { ...o, reply_to: { ...o.reply_to, body: "", deleted: true } } : o));

/** data without the messages and reactions of an account that went, the replies to them saying they are gone. */
export const removeAuthor = (data: Pages | undefined, userId: string) =>
  mapMessages(data, (o) => {
    if (o.author_id === userId) return null;
    const reactions = o.reactions?.filter((r) => r.user_id !== userId);
    return { ...o, reactions, reply_to: o.reply_to?.author_id === userId ? { ...o.reply_to, body: "", deleted: true } : o.reply_to };
  });

/** The messages of data, oldest first. */
export const flatten = (data: InfiniteData<Page, unknown> | undefined): Message[] => data?.pages.flatMap((p) => p.messages) ?? [];

import { infiniteQueryOptions } from "@tanstack/react-query";

import { request } from "@/lib/api";

import type { Message } from "./api";

/** The server's page size. */
const PAGE = 25;
/** The longest search. */
export const MAX_SEARCH = 100;

/** The messages of room, a community or a private conversation, with the words of q, newest first. */
export const searchQuery = (room: string, q: string) =>
  infiniteQueryOptions({
    queryKey: ["search", room, q],
    queryFn: ({ pageParam, signal }) => request<Message[]>(`/search?${new URLSearchParams({ in: room, q, before: pageParam })}`, { signal }),
    initialPageParam: "",
    getNextPageParam: (last: Message[]) => (last.length === PAGE ? last[PAGE - 1].id : undefined),
    enabled: !!q,
    gcTime: 0, // what people wrote isn't kept once the search closes
  });

/** Text as it is compared: accents and case aside. */
export const fold = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
const word = /[\p{L}\p{N}\p{M}]+/gu;
/** How much of a message shows around the first word found, in characters. */
const BEFORE = 40;
const LENGTH = 200;

/** The part of text around the words of q, those marked as hits; compared as the server does, the last one maybe only begun. */
export function excerpt(text: string, q: string): { text: string; hit: boolean }[] {
  const words: string[] = fold(q).match(word) ?? [];
  const last = words.at(-1);
  const hits = [...text.matchAll(word)].filter(([w]) => words.includes(fold(w)) || (last && fold(w).startsWith(last)));
  const first = hits[0]?.index ?? 0;
  const from = first > BEFORE ? Math.min(first, text.indexOf(" ", first - BEFORE) + 1 || first) : 0; // at a word
  const to = from + LENGTH;
  const out = from ? [{ text: "…", hit: false }] : [];
  let at = from;
  for (const h of hits) {
    if (h.index >= to) break;
    if (h.index > at) out.push({ text: text.slice(at, h.index), hit: false });
    out.push({ text: h[0], hit: true });
    at = h.index + h[0].length;
  }
  if (at < text.length && at < to) out.push({ text: text.slice(at, to), hit: false });
  if (Math.max(at, to) < text.length) out.push({ text: "…", hit: false });
  return out;
}

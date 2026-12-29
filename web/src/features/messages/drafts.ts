import { useSyncExternalStore } from "react";

import { nonce } from "./api";
import type { Attached } from "./pictures";

type Sending = { text: string; attached: Attached | null; nonce: string };
/** What is written in a channel's composer and not sent, and the message on its way from it. */
export type Draft = Sending & { sending: Sending | null };

/** How many channels keep a draft: past them, the one written to least lately loses its own. */
export const MAX_DRAFTS = 20;
const none: Draft = { text: "", attached: null, nonce: "", sending: null };

/** By channel, the last written last. In memory only: the next person on the device never sees them. */
const drafts = new Map<string, Draft>();
const listeners = new Set<() => void>();
const changed = () => listeners.forEach((f) => f());

export const draftOf = (channel: string): Draft => drafts.get(channel) ?? none;

function set(channel: string, d: Draft) {
  drafts.delete(channel);
  if (d.text || d.attached || d.sending) drafts.set(channel, d);
  for (const [c, x] of drafts) if (drafts.size > MAX_DRAFTS && !x.sending) drafts.delete(c);
  changed();
}

/** Changes the channel's draft: another message, with a nonce of its own. */
export const write = (channel: string, change: Partial<Pick<Draft, "text" | "attached">>) => set(channel, { ...draftOf(channel), ...change, nonce: "" });

/**
 * The channel's draft, on its way: the composer is free for the next one. Sent again as it was, after a failure the
 * server may not have seen, it has the same nonce, so it can't be posted twice.
 */
export function sending(channel: string): Sending {
  const { text, attached, nonce: before } = draftOf(channel);
  const m = { text, attached, nonce: before || nonce() };
  set(channel, { ...none, sending: m });
  return m;
}

/** The message of this nonce has arrived. */
export function sent(channel: string, nonce: string) {
  const d = draftOf(channel);
  if (d.sending?.nonce === nonce) set(channel, { ...d, sending: null });
}

/** The message of this nonce didn't go: it is the draft again, before what was written since. */
export function failed(channel: string, nonce: string) {
  const { sending: m, text, attached } = draftOf(channel);
  if (m?.nonce !== nonce) return;
  if (!text && !attached) set(channel, { ...m, sending: null });
  else set(channel, { text: [m.text, text].filter(Boolean).join("\n"), attached: m.attached ?? attached, nonce: "", sending: null });
}

/** Forgets them all: whoever wrote them signed out. */
export function clearDrafts() {
  drafts.clear();
  changed();
}

const subscribe = (f: () => void) => {
  listeners.add(f);
  return () => void listeners.delete(f);
};

export const useDraft = (channel: string) => useSyncExternalStore(subscribe, () => draftOf(channel));

import type { QueryClient } from "@tanstack/react-query";
import { createContext, use } from "react";
import { socialKeys } from "@kipit-labs/social";

import type { Frame, Socket } from "@/lib/socket";
import { keys } from "@/features/communities/api";
import { directsKey } from "@/features/directs/api";
import { applyVoice } from "@/features/voice/api";

import { addMessage, messagesKey, react, removeAuthor, removeMessage, setPreview, updateMessage, type Message, type Pages, type Preview, type Reaction } from "./api";
import { applyUnread } from "./unreads";

export const SocketContext = createContext<Socket | null>(null);

/** The tab's socket, which the signed-in app holds open. */
export function useSocket(): Socket | null {
  return use(SocketContext);
}

/** erased: the account went, and its messages with it. community_id is "" for someone you have a conversation with. */
type Removed = { community_id: string; user_id: string; erased?: boolean };

/**
 * Applies the socket's frames to the cache as they come, except a channel's message events while its messages are being
 * fetched: the fetch's result would replace them, so they wait for it and apply on it (once there, a message isn't
 * added twice). Returns how to stop.
 */
export function live(qc: QueryClient, me: string) {
  const waiting = new Map<string, Frame[]>();
  const off = qc.getQueryCache().subscribe((e) => {
    const [kind, channel] = e.query.queryKey as [string, string];
    const frames = kind === "messages" ? waiting.get(channel) : undefined;
    if (!frames || e.query.state.fetchStatus === "fetching") return;
    waiting.delete(channel);
    if (e.query.state.status === "success") for (const f of frames) apply(qc, me, f);
  });
  return {
    receive(f: Frame) {
      applyUnread(qc, me, f); // the badges don't wait for a fetch of messages
      applyVoice(qc, f);
      const channel = f.t.startsWith("message.") ? (f.d as { channel_id: string }).channel_id : undefined;
      if (channel && qc.getQueryState(messagesKey(channel))?.fetchStatus === "fetching") waiting.set(channel, [...(waiting.get(channel) ?? []), f]);
      else apply(qc, me, f);
    },
    stop: off,
  };
}

/** Applies a frame of the server's to the cache. */
export function apply(qc: QueryClient, me: string, f: Frame) {
  switch (f.t) {
    case "message.new": {
      const m = f.d as Message;
      qc.setQueryData<Pages>(messagesKey(m.channel_id), (d) => addMessage(d, m));
      if (!m.community_id) void qc.invalidateQueries({ queryKey: directsKey });
      break;
    }
    case "message.edit": {
      const m = f.d as Message;
      qc.setQueryData<Pages>(messagesKey(m.channel_id), (d) => updateMessage(d, m));
      break;
    }
    case "message.react": {
      const { id, channel_id, on, ...r } = f.d as { id: string; channel_id: string; on: boolean } & Reaction;
      qc.setQueryData<Pages>(messagesKey(channel_id), (d) => react(d, id, { emoji: r.emoji, user_id: r.user_id, name: r.name }, on));
      break;
    }
    case "message.preview": {
      const { id, channel_id, preview } = f.d as { id: string; channel_id: string; preview: Preview | null };
      qc.setQueryData<Pages>(messagesKey(channel_id), (d) => setPreview(d, id, preview));
      break;
    }
    case "message.delete": {
      const m = f.d as { id: string; channel_id: string };
      qc.setQueryData<Pages>(messagesKey(m.channel_id), (d) => removeMessage(d, m.id));
      break;
    }
    case "channels":
      void qc.invalidateQueries({ queryKey: ["community"] });
      // A channel lost, then found again, would show without what was said meanwhile.
      qc.removeQueries({ queryKey: ["messages"], type: "inactive" });
      break;
    case "friends":
      void qc.invalidateQueries({ queryKey: socialKeys.all });
      void qc.invalidateQueries({ queryKey: directsKey });
      break;
    case "member.remove": {
      const r = f.d as Removed;
      if (r.erased) qc.setQueriesData<Pages>({ queryKey: ["messages"] }, (d) => removeAuthor(d, r.user_id));
      if (!r.community_id) void qc.invalidateQueries({ queryKey: directsKey });
      else if (r.user_id === me) {
        // Out of it: its page finds it gone and the rail drops it.
        void qc.invalidateQueries({ queryKey: keys.community(r.community_id) });
        void qc.invalidateQueries({ queryKey: keys.communities });
      } else void qc.invalidateQueries({ queryKey: keys.members(r.community_id) });
      break;
    }
  }
}

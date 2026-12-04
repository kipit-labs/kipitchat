import type { QueryClient } from "@tanstack/react-query";
import { createContext, use } from "react";

import type { Frame, Socket } from "@/lib/socket";
import { keys } from "@/features/communities/api";

import { addMessage, messagesKey, removeAuthor, removeMessage, updateMessage, type Message, type Pages } from "./api";

export const SocketContext = createContext<Socket | null>(null);

/** The tab's socket, which the signed-in app holds open. */
export function useSocket(): Socket | null {
  return use(SocketContext);
}

/** erased: the account went, and its messages with it. */
type Removed = { community_id: string; user_id: string; erased?: boolean };

/** Applies a frame of the server's to the cache. */
export function apply(qc: QueryClient, me: string, f: Frame) {
  switch (f.t) {
    case "message.new": {
      const m = f.d as Message;
      qc.setQueryData<Pages>(messagesKey(m.channel_id), (d) => addMessage(d, m));
      break;
    }
    case "message.edit": {
      const m = f.d as Message;
      qc.setQueryData<Pages>(messagesKey(m.channel_id), (d) => updateMessage(d, m));
      break;
    }
    case "message.delete": {
      const m = f.d as { id: string; channel_id: string };
      qc.setQueryData<Pages>(messagesKey(m.channel_id), (d) => removeMessage(d, m.id));
      break;
    }
    case "member.remove": {
      const r = f.d as Removed;
      if (r.erased) qc.setQueriesData<Pages>({ queryKey: ["messages"] }, (d) => removeAuthor(d, r.user_id));
      if (r.user_id === me) {
        // Out of it: its page finds it gone and the rail drops it.
        void qc.invalidateQueries({ queryKey: keys.community(r.community_id) });
        void qc.invalidateQueries({ queryKey: keys.communities });
      } else void qc.invalidateQueries({ queryKey: keys.members(r.community_id) });
      break;
    }
  }
}

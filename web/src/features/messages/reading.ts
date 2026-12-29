import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, useSyncExternalStore } from "react";

import { showing } from "./chime";
import { useSocket } from "./live";
import { setUnread, unreadsApi, unreadsKey, useUnreads, type Unread } from "./unreads";

/** Whether the tab is shown, not in the background or minimized. */
export function useVisible() {
  return useSyncExternalStore(
    (onChange) => {
      document.addEventListener("visibilitychange", onChange);
      return () => document.removeEventListener("visibilitychange", onChange);
    },
    () => document.visibilityState === "visible",
  );
}

/**
 * Reading a channel: while the tab shows it, the server knows (no push of it then, the focus frame, sent again after a
 * reconnect), no tab sounds its messages, and it is read up to newest, the newest message it shows, which syncs your other tabs.
 */
export function useReading(channel: string, newest: string | undefined) {
  const qc = useQueryClient();
  const socket = useSocket();
  const visible = useVisible();
  const last = useUnreads().data?.find((u) => u.channel_id === channel)?.last_read_id ?? "";
  const sent = useRef("");

  useEffect(() => {
    if (!socket) return;
    const focus = () => socket.send("focus", { channel_id: visible ? channel : "" });
    focus();
    const off = socket.on((f) => f.t === "hello" && focus());
    return () => {
      off();
      socket.send("focus", { channel_id: "" });
    };
  }, [socket, channel, visible]);

  useEffect(() => (visible ? showing(channel) : undefined), [channel, visible]);

  useEffect(() => {
    if (!visible || !newest || newest <= last || newest <= sent.current) return;
    sent.current = newest;
    unreadsApi
      .read(channel, newest)
      .then((u) => qc.setQueryData<Unread[]>(unreadsKey, (l) => setUnread(l, u)))
      // A channel gone meanwhile: nothing to mark; the next message tries again.
      .catch(() => (sent.current = ""));
  }, [qc, channel, visible, newest, last]);
}

/**
 * What the line of new messages comes after: the last message read when some were missed, "" for no line. It is drawn for
 * those there when the channel opens (since undefined), and those that come while the end isn't on screen; it then stays,
 * read or not, until you write (own, your last message) or miss more with the tab hidden: it never moves in sight.
 */
export function nextSince(since: string | undefined, u: { last_read_id: string; unread: boolean }, own: string, seen: { visible: boolean; atEnd: boolean }) {
  if (since === undefined) return u.unread ? u.last_read_id : "";
  const kept = own > since ? "" : since;
  const missed = u.unread && own <= u.last_read_id && !(seen.visible && seen.atEnd);
  return missed && (!kept || (!seen.visible && u.last_read_id > kept)) ? u.last_read_id : kept;
}

/** Where you are in the channel, and what the line of new messages comes after (nextSince), once the unreads are known. */
export function useNewSince(channel: string, own: string, atEnd: boolean) {
  const { data, isPending } = useUnreads();
  const visible = useVisible();
  const [since, setSince] = useState<string>();
  const { last_read_id = "", unread = false } = data?.find((u) => u.channel_id === channel) ?? {};
  const next = isPending ? undefined : nextSince(since, { last_read_id, unread }, own, { visible, atEnd });
  if (next !== since) setSince(next);
  return { since: next ?? "", last: last_read_id, unread };
}

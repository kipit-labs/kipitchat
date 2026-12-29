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

/** Where the channel's new messages started when it opened: its last read message then, "" when none is known. */
export function useNewSince(channel: string) {
  const last = useUnreads().data?.find((u) => u.channel_id === channel)?.last_read_id;
  const [since, setSince] = useState(last);
  if (since === undefined && last !== undefined) setSince(last); // the unreads came after the channel opened
  return since ?? "";
}

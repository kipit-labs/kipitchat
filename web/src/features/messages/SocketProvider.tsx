import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type ReactNode } from "react";
import { socialKeys } from "@kipit-labs/social";

import { useMe } from "@/lib/auth";
import { Socket } from "@/lib/socket";
import { directsKey } from "@/features/directs/api";

import { chime } from "./chime";
import { live, SocketContext } from "./live";
import { unreadsKey } from "./unreads";

/**
 * Holds the socket open while signed in and keeps the cache live from it: messages in, out and changed, unreads, who
 * is in voice, and a community one is put out of leaving at once. Sounds private messages and mentions. Back after a drop, the open channels start over from
 * their newest messages and the unreads, conversations, friends and voice channels are fetched again, which catches up on what was
 * missed (the socket doesn't replay). A close checks the session.
 */
export function SocketProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const me = useMe().id;
  const [socket] = useState(
    () =>
      new Socket({
        onHello: (again) => {
          if (!again) return;
          void qc.resetQueries({ queryKey: ["messages"] });
          void qc.invalidateQueries({ queryKey: unreadsKey });
          void qc.invalidateQueries({ queryKey: socialKeys.all });
          void qc.invalidateQueries({ queryKey: directsKey });
          void qc.invalidateQueries({ predicate: (q) => q.queryKey[2] === "voice" });
        },
        onClose: () => void qc.invalidateQueries({ queryKey: ["auth"] }),
      }),
  );
  useEffect(() => {
    const cache = live(qc, me);
    const off = socket.on(cache.receive);
    const quiet = socket.on((f) => void chime(qc, me, f).catch(() => {})); // the page is going
    socket.start();
    return () => {
      off();
      quiet();
      cache.stop();
      socket.stop();
    };
  }, [socket, qc, me]);
  return <SocketContext value={socket}>{children}</SocketContext>;
}

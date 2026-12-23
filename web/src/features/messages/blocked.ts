import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useRef } from "react";
import { useBlocks } from "@kipit-labs/social";

import { unreadsKey } from "./unreads";

/** The ids of the people you blocked. */
export function useBlocked(): Set<string> {
  const { data } = useBlocks();
  return useMemo(() => new Set(data?.map((p) => p.id)), [data]);
}

/** Keeps who you blocked at hand while signed in, the unreads fetched again whenever it changes: what they wrote
 * isn't unread while blocked, and is again after. */
export function KeepBlocked() {
  const qc = useQueryClient();
  const ids = [...useBlocked()].sort().join();
  const was = useRef(ids);
  useEffect(() => {
    if (was.current === ids) return;
    was.current = ids;
    void qc.invalidateQueries({ queryKey: unreadsKey });
  }, [qc, ids]);
  return null;
}

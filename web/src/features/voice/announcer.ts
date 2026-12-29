import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";

import type { Participant } from "./api";

/**
 * Says politely who joins and leaves the channel, who starts sharing their screen, and who talks, at most every 10 s a person so it doesn't
 * talk over the call. Nothing for who was there already.
 */
export function useAnnouncer(people: Participant[] | undefined, me: string) {
  const { t } = useTranslation();
  const region = useRef<HTMLDivElement>(null);
  const before = useRef<Map<string, Participant>>(undefined);
  const said = useRef(new Map<string, number>());
  useEffect(() => {
    if (!people) return;
    const now = new Map(people.map((p) => [p.user_id, p]));
    const was = before.current;
    before.current = now;
    if (!was || !region.current) return;
    const lines: string[] = [];
    for (const p of people) {
      const b = was.get(p.user_id);
      if (!b) lines.push(t("voice.joined", { name: p.name }));
      else if (p.talking && !b.talking && p.user_id !== me && Date.now() - (said.current.get(p.user_id) ?? 0) > 10_000) {
        said.current.set(p.user_id, Date.now());
        lines.push(t("voice.isTalking", { name: p.name }));
      }
      if (b && p.sharing && !b.sharing && p.user_id !== me) lines.push(t("voice.isSharing", { name: p.name }));
    }
    for (const [id, b] of was) if (!now.has(id)) lines.push(t("voice.left", { name: b.name }));
    if (lines.length) region.current.textContent = lines.join(". ");
  }, [people, me, t]);
  return region;
}

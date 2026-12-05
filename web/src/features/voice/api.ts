import type { QueryClient } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";

import { request } from "@/lib/api";
import type { Frame } from "@/lib/socket";

/** Someone in a voice channel, as GET /communities/{id}/voice and the voice.state frame give them. */
export type Participant = {
  community_id: string;
  channel_id: string;
  user_id: string;
  name: string;
  muted: boolean;
  deafened: boolean;
  talking: boolean;
};

/** Under the community's key, so leaving it or a drop refetches it with the rest. */
export const voiceKey = (community: string) => ["community", community, "voice"] as const;

/** Who is in the community's voice channels, live from the socket. */
export const useVoice = (community: string) =>
  useQuery({ queryKey: voiceKey(community), queryFn: () => request<Participant[]>(`/communities/${encodeURIComponent(community)}/voice`) });

/** Applies a voice frame to the cache: one call a person, so a state replaces theirs, wherever it was. */
export function applyVoice(qc: QueryClient, f: Frame) {
  if (f.t !== "voice.state" && f.t !== "voice.left") return;
  const p = f.d as Participant;
  qc.setQueryData<Participant[]>(voiceKey(p.community_id), (list) => {
    if (!list) return list;
    // A left from the channel they moved out of doesn't take them out of the one they're in now.
    if (f.t === "voice.left") return list.filter((x) => x.user_id !== p.user_id || x.channel_id !== p.channel_id);
    return list.some((x) => x.user_id === p.user_id) ? list.map((x) => (x.user_id === p.user_id ? p : x)) : [...list, p];
  });
}

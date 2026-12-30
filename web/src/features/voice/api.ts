import type { QueryClient } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";

import { request } from "@/lib/api";
import { useMe } from "@/lib/auth";
import type { Frame } from "@/lib/socket";

/** Someone in a voice channel, or in a private conversation's call (community_id ""), as GET /communities/{id}/voice,
 * GET /directs/voice and the voice.state frame give them. */
export type Participant = {
  community_id: string;
  channel_id: string;
  user_id: string;
  name: string;
  picture?: string;
  avatar_id?: string;
  muted: boolean;
  deafened: boolean;
  talking: boolean;
  /** Calling the other person of the conversation, who hasn't answered yet. */
  ringing: boolean;
  /** Sharing their screen, which the others of the call may watch. */
  sharing: boolean;
};

/** Under the community's key, so leaving it or a drop refetches it with the rest. */
export const voiceKey = (community: string) => ["community", community, "voice"] as const;

/** The frames that came since each list being fetched was asked for. */
const fetching = new Set<Frame[]>();

/** The list, which the server may have read before the frames that came meanwhile: they are applied over it, or an
 * answered call would ring again. */
export async function fetchVoice(community: string) {
  const since: Frame[] = [];
  fetching.add(since);
  try {
    const list = await request<Participant[]>(community ? `/communities/${encodeURIComponent(community)}/voice` : "/directs/voice");
    return since.filter((f) => (f.d as Participant).community_id === community).reduce(change, list);
  } finally {
    fetching.delete(since);
  }
}

/** Who is in the community's voice channels, or for "" in the calls of your conversations, live from the socket. */
export const useVoice = (community: string) => useQuery({ queryKey: voiceKey(community), queryFn: () => fetchVoice(community) });

/** Whether you are calling the friend of the conversation channel, who hasn't answered yet. */
export function useCalling(channel?: string) {
  const me = useMe().id;
  return !!useVoice("").data?.some((p) => p.ringing && p.user_id === me && p.channel_id === channel);
}

/** Applies a voice frame to the cache, and to the lists being fetched. */
export function applyVoice(qc: QueryClient, f: Frame) {
  if (f.t !== "voice.state" && f.t !== "voice.left") return;
  for (const since of fetching) since.push(f);
  qc.setQueryData<Participant[]>(voiceKey((f.d as Participant).community_id), (list) => list && change(list, f));
}

/** The list after a voice frame: one call a person, so a state replaces theirs, wherever it was. */
function change(list: Participant[], f: Frame): Participant[] {
  const p = f.d as Participant;
  // A left from the channel they moved out of doesn't take them out of the one they're in now.
  if (f.t === "voice.left") return list.filter((x) => x.user_id !== p.user_id || x.channel_id !== p.channel_id);
  return list.some((x) => x.user_id === p.user_id) ? list.map((x) => (x.user_id === p.user_id ? p : x)) : [...list, p];
}

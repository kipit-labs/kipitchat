import { useEffect, useRef } from "react";

import { useMe } from "@/lib/auth";
import { play, ring } from "@/lib/sounds";

import { useVoice, type Participant } from "./api";
import type { Call, CallState } from "./call";

type Played = Parameters<typeof play>[0];

/** What each change of your call sounds like, from was on. Nothing for one that never connected, whose page says why,
 * nor for its coming back. */
export function cues(was: CallState): (s: CallState) => Played | undefined {
  /** The channel you were heard joining. */
  let joined: string | undefined;
  return (s) => {
    const before = was;
    was = s;
    if (joined && !s.channel) {
      joined = undefined;
      return s.error ? "ended" : "leave";
    }
    if (s.status === "connected" && s.channel !== joined) {
      joined = s.channel;
      return "join";
    }
    if (before.status === "connected" && s.status === "reconnecting") return "lost";
    if (s.muted !== before.muted) return s.muted ? "mute" : "unmute";
    if (s.deafened !== before.deafened) return s.deafened ? "deafen" : "undeafen";
  };
}

/** The others in the channel, by id. */
export const others = (people: Participant[], channel: string, me: string) =>
  new Set(people.filter((p) => p.channel_id === channel && p.user_id !== me).map((p) => p.user_id));

/** What the others' comings and goings sound like: one sound, however many. */
export function company(was: Set<string>, now: Set<string>): Played | undefined {
  for (const id of now) if (!was.has(id)) return "othersJoin";
  for (const id of was) if (!now.has(id)) return "othersLeave";
}

/** Sounds what happens to your call. */
export function useCues(call: Call) {
  useEffect(() => {
    const next = cues(call.get());
    const off = call.subscribe(() => {
      const sound = next(call.get());
      if (sound) void play(sound);
    });
    return () => void off();
  }, [call]);
}

/** Sounds the others joining and leaving the call you are in, unless you are deafened, and rings while you call someone.
 * Rendered by channel, while in one. */
export function Company({ s, channel }: { s: CallState; channel: string }) {
  const me = useMe().id;
  const { data, isFetching } = useVoice(s.community ?? "");
  const was = useRef<Set<string>>(undefined);
  // Back from a drop, the list is fetched again: who came and went meanwhile was there already.
  const settled = s.status === "connected" && !isFetching;
  useEffect(() => {
    const now = settled && data ? others(data, channel, me) : undefined;
    const sound = was.current && now && company(was.current, now);
    was.current = now;
    if (sound && !s.deafened) void play(sound);
  }, [data, settled, channel, me, s.deafened]);
  const calling = s.status === "connected" && !!data?.some((p) => p.user_id === me && p.channel_id === channel && p.ringing);
  useEffect(() => (calling ? ring("ringback") : undefined), [calling]);
  return null;
}

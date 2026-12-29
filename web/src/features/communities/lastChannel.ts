import type { CommunityWithChannels } from "./api";

/** The router state of an address whose channel the app chose, not the person. */
export type Opened = { opened?: boolean };

/** The channel last open in each community, on this device: only ids, and only one person's. */
const KEY = "kipitchat.last-channels";
type Kept = { user: string; channels: Record<string, string> };

function kept(): Kept | null {
  try {
    const k = JSON.parse(localStorage.getItem(KEY) ?? "null") as Kept | null;
    return k?.channels ? k : null;
  } catch {
    return null; // storage blocked, or not ours
  }
}

const of = (user: string) => {
  const k = kept();
  return k?.user === user ? k.channels : {};
};

/** Keeps channel as the one user last had open in community; what someone else had open goes. */
export function keepChannel(user: string, community: string, channel: string) {
  try {
    localStorage.setItem(KEY, JSON.stringify({ user, channels: { ...of(user), [community]: channel } }));
  } catch {
    // Storage blocked: communities open on their first channel.
  }
}

/** Forgets what anyone but user had open: all of it once signed out. */
export function forgetOthers(user?: string) {
  if (kept()?.user === user) return;
  try {
    localStorage.removeItem(KEY);
  } catch {
    // Storage blocked: nothing was kept.
  }
}

/** The channel the community opens on: the one user last had open, else its first text one. */
export const channelToOpen = (user: string, community: string, channels: CommunityWithChannels["channels"]) =>
  channels.find((ch) => ch.id === of(user)[community]) ?? channels.find((ch) => ch.kind === "text");

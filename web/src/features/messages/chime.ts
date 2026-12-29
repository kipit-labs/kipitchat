import type { QueryClient } from "@tanstack/react-query";

import { currentPushSubscription } from "@/lib/push";
import type { Frame } from "@/lib/socket";
import { audible, play, soundsOn } from "@/lib/sounds";
import { keys, type Community } from "@/features/communities/api";

import type { Message } from "./api";
import { unreadsKey, type Mention, type Unread } from "./unreads";

/** How long after it was sent a message sounds at most, in ms: a tab that wakes up gets all it missed at once.
 * shortcut: by the device's clock, so one ahead by more hears no message; measure its drift if that shows up. */
const LATE = 30_000;
/** How long after a message's sound the next one waits, in ms. */
const APART = 2000;

/** The lock each tab holds while it shows the channel. */
const shown = (channel: string) => `kipitchat.shown.${channel}`;

/** Says, to every tab of this browser, that this one shows the channel, until the function returned is called. */
export function showing(channel: string): () => void {
  let done = () => {};
  const until = new Promise<void>((resolve) => (done = resolve));
  navigator.locks?.request(shown(channel), { mode: "shared" }, () => until).catch(() => {}); // the page is going
  return done;
}

/** When a message was sent, in ms: its id, a ULID, starts with it. */
const sentAt = (id: string) => [...id.slice(0, 10)].reduce((n, c) => n * 32 + "0123456789ABCDEFGHJKMNPQRSTVWXYZ".indexOf(c), 0);

/** Whether this browser gets the pushes, which sound by themselves. */
const pushed = async () => "Notification" in globalThis && Notification.permission === "granted" && !!(await currentPushSubscription());

/** The frame's message, if it is one to hear: a private one, or one that mentions you. The server mentions you in
 * nothing of yours nor of someone you blocked, who can't write to you either. */
function heard(f: Frame, me: string) {
  if (f.t === "mention" && (f.d as Mention).on) return { ...(f.d as Mention), sound: "mention" as const };
  const m = f.d as Message;
  if (f.t === "message.new" && !m.community_id && m.author_id !== me) return { ...m, message_id: m.id, sound: "message" as const };
}

/**
 * Sounds a private message or a mention as it comes, where a push would be sent of it: unless its channel, or its
 * community, notifies of nothing, or a tab shows it. One tab does, and not on a browser that gets the push too. Without
 * https there are no locks to tell the tabs apart by, so no sound, as there is no voice nor push.
 */
export async function chime(qc: QueryClient, me: string, f: Frame) {
  const m = heard(f, me);
  if (!m || !navigator.locks || !soundsOn() || Date.now() - sentAt(m.message_id) > LATE) return;
  const own = qc.getQueryData<Unread[]>(unreadsKey)?.find((u) => u.channel_id === m.channel_id)?.notify;
  const level = own || qc.getQueryData<Community[]>(keys.communities)?.find((c) => c.id === m.community_id)?.notify;
  if (level === "none" || (await pushed().catch(() => false))) return;
  const { held } = await navigator.locks.query();
  // Only a tab that may play asks for the turn, held until the next sound may come.
  if (held?.some((l) => l.name === shown(m.channel_id)) || !(await audible())) return;
  await navigator.locks.request("kipitchat.chime", { ifAvailable: true }, async (turn) => {
    if (!turn) return;
    await play(m.sound);
    await new Promise((r) => setTimeout(r, APART));
  });
}

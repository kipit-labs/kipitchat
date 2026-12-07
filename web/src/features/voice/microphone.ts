export type Microphone = { id: string; name: string };

/** The microphone picked on this device, in localStorage: with its name, which the browser keeps to itself on a new
 * visit until it is allowed a microphone again. undefined for the browser's default. */
const KEY = "kipitchat.microphone";

export function pickedMicrophone(): Microphone | undefined {
  try {
    const m = JSON.parse(localStorage.getItem(KEY) ?? "null") as Microphone | null;
    return m?.id ? m : undefined;
  } catch {
    return undefined; // storage blocked, or not ours
  }
}

export function pickMicrophone(m: Microphone | undefined) {
  try {
    localStorage.setItem(KEY, JSON.stringify(m ?? null));
  } catch {
    // Storage blocked: the browser's default stays.
  }
}

/** The one picked among those listed: by its name where its id changed, as at each visit in a private window. */
export const amongst = (list: Microphone[], picked: Microphone | undefined) =>
  list.find((m) => m.id === picked?.id) ?? list.find((m) => m.name === picked?.name);

/**
 * The microphone picked, with the browser's echo cancelling: a call with speakers needs it. One unplugged since gives
 * the default (the id is a wish, not exact).
 */
export async function microphone(): Promise<MediaStream> {
  if (!navigator.mediaDevices?.getUserMedia || typeof RTCPeerConnection === "undefined")
    throw new TypeError("no WebRTC");
  const picked = pickedMicrophone();
  const id = picked && (amongst(await microphones().catch(() => []), picked) ?? picked).id;
  return navigator.mediaDevices.getUserMedia({
    audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true, ...(id && { deviceId: id }) },
  });
}

/** The microphones the browser names: none until it was allowed one. Its own "default" entries are left out. */
export async function microphones(): Promise<Microphone[]> {
  const all = (await navigator.mediaDevices?.enumerateDevices?.()) ?? [];
  return all
    .filter((d) => d.kind === "audioinput" && d.label && !["", "default", "communications"].includes(d.deviceId))
    .map((d) => ({ id: d.deviceId, name: d.label }));
}

export function stop(s: MediaStream | undefined) {
  for (const track of s?.getTracks() ?? []) track.stop();
}

/** The quietest sound the meter shows, in dBFS. */
const FLOOR = -60;
/** Where the meter is for a sound the server takes as talking (-50 dBov, docs/design.md). */
export const TALKING = (-50 - FLOOR) / -FLOOR;

/** How loud samples (-1 to 1) are, from 0 (FLOOR or less) to 1, in decibels as the ear hears it. */
export function loudness(samples: ArrayLike<number>): number {
  let sum = 0;
  for (let i = 0; i < samples.length; i++) sum += samples[i] ** 2;
  const db = 10 * Math.log10(sum / samples.length);
  return Math.min(1, Math.max(0, (db - FLOOR) / -FLOOR));
}

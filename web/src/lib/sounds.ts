import { useSyncExternalStore } from "react";

/** A note: when it starts in its tune, its pitch in Hz, how long it takes to fade, all times in seconds. */
type Note = readonly [after: number, hz: number, length: number];

/** level: a note's loudest, from 0 to 1. apart: how long the tune isn't played again after it was, so several at once
 * sound as one. */
type Tune = { level: number; apart?: number; notes: readonly Note[] };

const C5 = 523.25;
const G5 = 783.99;

/** Every sound of the app. A rising pair comes in, a falling one goes out; one note is the microphone, two are the
 * headphones, high for on. */
export const tunes = {
  join: { level: 0.1, notes: [[0, C5, 0.18], [0.1, G5, 0.24]] },
  leave: { level: 0.1, notes: [[0, G5, 0.18], [0.1, C5, 0.24]] },
  othersJoin: { level: 0.07, apart: 1, notes: [[0, C5, 0.18], [0.1, G5, 0.24]] },
  othersLeave: { level: 0.07, apart: 1, notes: [[0, G5, 0.18], [0.1, C5, 0.24]] },
  mute: { level: 0.1, notes: [[0, 440, 0.12]] },
  unmute: { level: 0.08, notes: [[0, 660, 0.12]] },
  deafen: { level: 0.1, notes: [[0, 440, 0.1], [0.11, 440, 0.12]] },
  undeafen: { level: 0.08, notes: [[0, 660, 0.1], [0.11, 660, 0.12]] },
  lost: { level: 0.1, notes: [[0, 659.25, 0.18], [0.14, 554.37, 0.18], [0.28, 440, 0.3]] },
  ended: { level: 0.1, notes: [[0, 440, 0.22], [0.2, 349.23, 0.35]] },
  message: { level: 0.08, notes: [[0, 880, 0.25]] },
  mention: { level: 0.08, notes: [[0, 880, 0.15], [0.11, 1174.66, 0.28]] },
  /** While you call someone: after the join's, softer and slower than the ring. */
  ringback: { level: 0.07, notes: [[0.5, 440, 0.45], [0.95, 554.37, 0.6]] },
  /** While someone calls you. */
  ring: { level: 0.15, notes: [[0, 660, 0.3], [0.35, 880, 0.3]] },
} satisfies Record<string, Tune>;

export type Sound = keyof typeof tunes;

/** How often a call rings, in ms. */
const EVERY = { ring: 2500, ringback: 4000 };
/** How long the browser has to let a sound play, in ms: past it, it would come late. */
const LATE = 250;

const KEY = "kipitchat.sounds";

/** Whether this device plays sounds; an incoming call rings either way. */
export function soundsOn() {
  try {
    return localStorage.getItem(KEY) !== "off";
  } catch {
    return true; // storage blocked
  }
}

export function setSoundsOn(on: boolean) {
  try {
    localStorage.setItem(KEY, on ? "on" : "off");
  } catch {
    // Storage blocked: they stay on.
  }
  dispatchEvent(new Event("storage")); // which only the other tabs get by themselves
}

const subscribe = (changed: () => void) => {
  addEventListener("storage", changed);
  return () => removeEventListener("storage", changed);
};

export const useSoundsOn = () => useSyncExternalStore(subscribe, soundsOn);

/** The one context every sound shares. */
let ctx: AudioContext | undefined;

/** The context, once it runs: undefined where the browser plays nothing now (the page not touched yet, an iPhone's
 * phone call), so a sound that can't play is dropped. */
export async function audible(): Promise<AudioContext | undefined> {
  try {
    ctx ??= new AudioContext();
    if (ctx.state !== "running") await Promise.race([ctx.resume(), new Promise((r) => setTimeout(r, LATE))]);
    return ctx.state === "running" ? ctx : undefined;
  } catch {
    return undefined; // no audio here
  }
}

/** Browsers let a page play once it is touched, and iPhones take that back at times: each gesture asks again. Returns
 * how to stop. */
export function unlockSounds() {
  const touched = () => void audible();
  const gestures = ["touchend", "click", "keydown"];
  for (const g of gestures) addEventListener(g, touched, { capture: true });
  return () => {
    for (const g of gestures) removeEventListener(g, touched, { capture: true });
  };
}

/** Plays the tune's notes on c from now, each fading out; returns the node they go through. */
export function schedule(c: BaseAudioContext, { level, notes }: Tune): AudioNode {
  const out = c.createGain();
  out.connect(c.destination);
  for (const [after, hz, length] of notes) {
    const at = c.currentTime + after;
    const note = c.createOscillator();
    const volume = c.createGain();
    note.frequency.value = hz;
    volume.gain.setValueAtTime(0, at);
    volume.gain.linearRampToValueAtTime(level, at + 0.008); // from full it would click
    volume.gain.exponentialRampToValueAtTime(0.001, at + length);
    note.connect(volume).connect(out);
    note.start(at);
    note.stop(at + length);
  }
  return out;
}

const last = new Map<Sound, number>();

/** Plays the sound now or not at all: sounds are off, the browser refuses, or it just played. */
export async function play(name: Exclude<Sound, keyof typeof EVERY>) {
  const c = soundsOn() ? await audible() : undefined;
  if (!c) return;
  const tune: Tune = tunes[name];
  if (c.currentTime - (last.get(name) ?? -Infinity) < (tune.apart ?? 0)) return;
  last.set(name, c.currentTime);
  schedule(c, tune);
}

/** Rings until the function returned is called: for a call coming in, or going out ("ringback", which the switch turns
 * off as the other sounds). */
export function ring(name: keyof typeof EVERY = "ring"): () => void {
  let out: AudioNode | undefined;
  let over = false;
  const notes = async () => {
    const c = name === "ring" || soundsOn() ? await audible() : undefined;
    if (c && !over) out = schedule(c, tunes[name]);
  };
  void notes();
  const timer = setInterval(notes, EVERY[name]);
  return () => {
    over = true;
    clearInterval(timer);
    out?.disconnect();
  };
}

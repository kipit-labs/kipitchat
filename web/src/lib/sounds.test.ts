import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

/** The notes started, by pitch, on every context made. */
let started: number[] = [];
let contexts: FakeContext[] = [];
/** What the browser does when asked to play: "running", or nothing before the page is touched. */
let allows = true;

class FakeNode {
  gain = { setValueAtTime: vi.fn(), linearRampToValueAtTime: vi.fn(), exponentialRampToValueAtTime: vi.fn() };
  frequency = { value: 0 };
  connected = true;
  connect<T>(to: T) {
    return to;
  }
  disconnect() {
    this.connected = false;
  }
  start() {
    started.push(Math.round(this.frequency.value));
  }
  stop() {}
}
class FakeContext {
  state = "suspended";
  currentTime = 0;
  destination = {};
  nodes: FakeNode[] = [];
  private asked: (() => void)[] = [];
  constructor() {
    contexts.push(this);
  }
  createOscillator = () => new FakeNode();
  createGain = () => {
    const n = new FakeNode();
    this.nodes.push(n);
    return n;
  };
  resume() {
    return new Promise<void>((resolve) => {
      this.asked.push(() => {
        this.state = "running";
        resolve();
      });
      if (allows) this.allow();
    });
  }
  /** The page is touched: every resume asked for so far goes through. */
  allow() {
    for (const f of this.asked.splice(0)) f();
  }
}

let page: EventTarget;
let store: Map<string, string>;
let sounds: typeof import("./sounds");

beforeEach(async () => {
  vi.useFakeTimers();
  vi.resetModules(); // each test its own context
  started = [];
  contexts = [];
  allows = true;
  page = new EventTarget();
  store = new Map();
  vi.stubGlobal("AudioContext", FakeContext);
  vi.stubGlobal("localStorage", { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => store.set(k, v) });
  for (const f of ["addEventListener", "removeEventListener", "dispatchEvent"] as const) vi.stubGlobal(f, page[f].bind(page));
  sounds = await import("./sounds");
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const heard = () => started.splice(0);

describe("play", () => {
  it("plays each sound's notes, all on one context", async () => {
    const { ring: _, ringback: __, ...once } = sounds.tunes;
    for (const [name, tune] of Object.entries(once)) {
      await sounds.play(name as keyof typeof once);
      expect(heard(), name).toEqual(tune.notes.map(([, hz]) => Math.round(hz)));
    }
    expect(contexts).toHaveLength(1);
  });

  it("drops a sound the browser won't play now, and never plays it late", async () => {
    allows = false;
    const joined = sounds.play("join");
    await vi.advanceTimersByTimeAsync(1000);
    await joined;
    contexts[0].allow(); // touched, long after
    await vi.advanceTimersByTimeAsync(1000);
    expect(heard()).toEqual([]);
    await sounds.play("leave");
    expect(heard()).toEqual([784, 523]);
    contexts[0].state = "interrupted"; // an iPhone's phone call
    allows = true;
    await sounds.play("leave");
    expect(heard(), "asked again before each sound").toEqual([784, 523]);
  });

  it("is silent where there is no audio", async () => {
    vi.stubGlobal("AudioContext", undefined);
    await expect(sounds.play("join")).resolves.toBeUndefined();
  });

  it("plays several people coming at once as one, but each of your own", async () => {
    for (let i = 0; i < 3; i++) await sounds.play("othersJoin");
    expect(heard()).toHaveLength(2);
    contexts[0].currentTime = 1.1;
    await sounds.play("othersJoin");
    expect(heard()).toHaveLength(2);
    await sounds.play("mute");
    await sounds.play("mute");
    expect(heard()).toHaveLength(2);
  });

  it("asks to play at each gesture", async () => {
    allows = false;
    const stop = sounds.unlockSounds();
    expect(contexts).toHaveLength(0);
    allows = true;
    page.dispatchEvent(new Event("click"));
    await vi.advanceTimersByTimeAsync(0);
    expect(contexts[0].state).toBe("running");
    contexts[0].state = "suspended";
    page.dispatchEvent(new Event("touchend"));
    await vi.advanceTimersByTimeAsync(0);
    expect(contexts[0].state).toBe("running");
    stop();
    contexts[0].state = "suspended";
    page.dispatchEvent(new Event("keydown"));
    await vi.advanceTimersByTimeAsync(0);
    expect(contexts[0].state).toBe("suspended");
    expect(heard()).toEqual([]);
  });
});

describe("the switch", () => {
  it("turns every sound off but an incoming call's, on this device, telling the pages that show it", async () => {
    const changed = vi.fn();
    page.addEventListener("storage", changed);
    expect(sounds.soundsOn()).toBe(true);
    sounds.setSoundsOn(false);
    expect(changed).toHaveBeenCalledTimes(1);
    expect([...store]).toEqual([["kipitchat.sounds", "off"]]);
    for (const name of ["join", "othersLeave", "mute", "lost", "message", "mention"] as const) await sounds.play(name);
    const back = sounds.ring("ringback");
    await vi.advanceTimersByTimeAsync(9000);
    back();
    expect(heard()).toEqual([]);
    const stop = sounds.ring();
    await vi.advanceTimersByTimeAsync(0);
    stop();
    expect(heard()).toEqual([660, 880]);
    sounds.setSoundsOn(true);
    await sounds.play("mute");
    expect(heard()).toEqual([440]);
  });

  it("stays on where storage is blocked", () => {
    vi.stubGlobal("localStorage", undefined);
    sounds.setSoundsOn(false);
    expect(sounds.soundsOn()).toBe(true);
  });
});

describe("ring", () => {
  it("rings until stopped, at once and mid-note", async () => {
    const stop = sounds.ring();
    await vi.advanceTimersByTimeAsync(5000);
    expect(heard()).toEqual([660, 880, 660, 880, 660, 880]);
    stop();
    expect(contexts[0].nodes.filter((n) => !n.connected)).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(5000);
    expect(heard()).toEqual([]);
    const back = sounds.ring("ringback");
    await vi.advanceTimersByTimeAsync(3999);
    expect(heard()).toHaveLength(2);
    back();
  });

  it("doesn't start once answered, nor late", async () => {
    allows = false;
    const stop = sounds.ring();
    stop();
    contexts[0].allow();
    await vi.advanceTimersByTimeAsync(5000);
    expect(heard()).toEqual([]);
  });
});

// Two notes of a tune overlap little: rendered in a browser, none is over 6 % louder than its level.
it("keeps every sound quiet and short", () => {
  for (const [name, tune] of Object.entries(sounds.tunes)) {
    expect(tune.level, name).toBeLessThanOrEqual(name === "ring" ? 0.15 : 0.1);
    const length = Math.max(...tune.notes.map(([at, , l]) => at + l)) - tune.notes[0][0];
    expect(length, name).toBeLessThanOrEqual(name === "ringback" ? 1.1 : 0.66);
  }
});

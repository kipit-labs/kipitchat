import type { Frame } from "@/lib/socket";

import { stop } from "./microphone";

/** Why a call couldn't start or ended: an error code of the server's (errors.<code>), or one of the app's own. */
export type CallError = "permission" | "no_device" | "device_lost" | "unsupported" | string;

/** What the server says with an error: the values its message is built from, e.g. how long to wait. */
export type Params = Record<string, string | number>;

export type CallState = {
  /** The voice channel joined, its name and its community; undefined out of any call. For a private conversation, its
   * channel, the other person's name and "". */
  channel?: string;
  name?: string;
  community?: string;
  /** asking while the browser asks for the microphone; joining until the audio flows; reconnecting while the connection
   * or the socket is down. */
  status: "idle" | "asking" | "joining" | "connected" | "reconnecting";
  muted: boolean;
  deafened: boolean;
  /** Push-to-talk: the microphone sends only while held. */
  ptt: boolean;
  held: boolean;
  error?: CallError;
  params?: Params;
  /** The channel the call that failed was in. */
  at?: string;
  /** The others' audio, by user id. */
  remotes: ReadonlyMap<string, MediaStream>;
};

/** What a call needs of the browser and the socket, so tests can stand in for them. */
export type CallDeps = {
  send: (t: string, d: unknown) => void;
  microphone: () => Promise<MediaStream>;
  peer: () => RTCPeerConnection;
};

/** How many times a call that lost its connection joins again on its own before it gives up. */
const RETRIES = 3;

/** An error of getUserMedia's, as the app tells it. */
export function mediaError(e: unknown): CallError {
  const name = e instanceof Error ? e.name : "";
  if (name === "NotAllowedError" || name === "SecurityError") return "permission";
  if (name === "NotFoundError" || name === "OverconstrainedError" || name === "NotReadableError") return "no_device";
  return "unsupported";
}

/** A key event, as pttKey reads it. */
type Key = Pick<KeyboardEvent, "type" | "code" | "repeat" | "ctrlKey" | "metaKey" | "altKey"> & {
  target: EventTarget | null;
};

/**
 * What a key does to push-to-talk: true holds, false lets go, undefined nothing. V held talks, unless typed in a text
 * field, repeated or with a modifier; V going up always lets go, wherever the focus went meanwhile.
 */
export function pttKey(e: Key): boolean | undefined {
  if (e.code !== "KeyV") return undefined;
  if (e.type === "keyup") return false;
  const t = e.target as { isContentEditable?: boolean; tagName?: string } | null;
  const typing = !!t && (!!t.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName ?? ""));
  return e.repeat || e.ctrlKey || e.metaKey || e.altKey || typing ? undefined : true;
}

const idle: CallState = {
  channel: undefined,
  name: undefined,
  community: undefined,
  error: undefined,
  params: undefined,
  at: undefined,
  status: "idle",
  muted: false,
  deafened: false,
  ptt: false,
  held: false,
  remotes: new Map(),
};

/**
 * The tab's voice call: the microphone, one peer connection to the server's SFU, and the signalling over the socket.
 * The server always offers; the call answers. It joins again by itself when the socket comes back (the server ended
 * the call with the socket) or the connection fails, a few times.
 */
export class Call {
  private state: CallState = idle;
  private readonly listeners = new Set<() => void>();
  private pc?: RTCPeerConnection;
  private mic?: MediaStream;
  private retries = 0;
  /** The socket is down, and the call on the server with it. */
  private cut = false;
  /** Counts the microphones picked during the call: the last one wins. */
  private picks = 0;

  constructor(private readonly deps: CallDeps) {}

  /** The state, for useSyncExternalStore. */
  get = () => this.state;

  subscribe = (l: () => void) => {
    this.listeners.add(l);
    return () => this.listeners.delete(l);
  };

  private set(s: Partial<CallState>) {
    this.state = { ...this.state, ...s };
    for (const l of this.listeners) l();
  }

  /** What goes on from a call to the next: who muted themselves isn't heard before they say so. */
  private kept() {
    const { ptt, muted, deafened } = this.state;
    return { ptt, muted, deafened };
  }

  /** Joins the voice channel, or the call of a private conversation (community ""). Called from a tap or a click: it asks for the microphone, which needs one. */
  async join(community: string, channel: string, name: string) {
    this.set({ ...idle, ...this.kept(), community, channel, name, status: this.mic ? "joining" : "asking" });
    if (!this.mic) {
      let mic: MediaStream;
      try {
        mic = await this.deps.microphone();
      } catch (e) {
        if (this.state.channel === channel) this.end(mediaError(e));
        return;
      }
      if (this.state.channel !== channel) {
        stop(mic); // left meanwhile
        return;
      }
      this.take(mic);
      this.set({ status: "joining" });
    }
    this.retries = 0;
    this.connect();
  }

  /** Makes mic the call's; unplugged, the call ends. */
  private take(mic: MediaStream) {
    this.mic = mic;
    for (const track of mic.getAudioTracks()) track.onended = () => this.end("device_lost");
  }

  /** Takes the microphone picked since the call started, without leaving it; fails as getUserMedia does, the call
   * keeping the one it has. */
  async changeMicrophone() {
    if (!this.mic) return;
    const pick = ++this.picks;
    const mic = await this.deps.microphone();
    const old = this.mic;
    if (!old || pick !== this.picks) {
      stop(mic); // left, or another picked, meanwhile
      return;
    }
    this.take(mic);
    this.apply();
    const sender = this.pc?.getSenders().find((s) => s.track);
    await sender?.replaceTrack(mic.getAudioTracks()[0]);
    stop(old);
  }

  /** Opens a peer connection and asks the server to join; its offer comes on the socket. */
  private connect() {
    this.pc?.close();
    const pc = this.deps.peer();
    this.pc = pc;
    for (const track of this.mic!.getAudioTracks()) pc.addTrack(track, this.mic!);
    this.apply();
    pc.onicecandidate = (e) => e.candidate && this.deps.send("voice.candidate", e.candidate.toJSON());
    pc.ontrack = (e) => {
      const stream = e.streams[0];
      if (!stream) return;
      this.set({ remotes: new Map(this.state.remotes).set(stream.id, stream) });
      // Its sender left: the server took the track away on the next offer.
      stream.onremovetrack = () => stream.getTracks().length || this.forget(stream.id);
    };
    pc.onconnectionstatechange = () => {
      if (this.pc !== pc) return;
      if (pc.connectionState === "connected" && !this.cut) {
        this.retries = 0;
        this.set({ status: "connected" });
      } else if (pc.connectionState === "disconnected") this.lost(); // it may come back by itself
      else if (pc.connectionState === "failed") this.again();
    };
    this.deps.send("voice.join", { channel_id: this.state.channel });
    // The server starts each call unmuted: tell it, before the answer that lets any audio flow.
    if (this.state.muted || this.state.deafened) this.tell();
  }

  /** The connection dropped: says so at once. */
  private lost() {
    if (this.state.status === "connected") this.set({ status: "reconnecting" });
  }

  /** The socket went down: its next hello joins again. */
  down = () => {
    this.cut = true;
    this.lost();
  };

  /** The browser lost the network, which the connection finds out later. */
  offline = () => this.lost();

  /** Joins again after the connection dropped, unless it already tried RETRIES times. */
  private again() {
    if (!this.state.channel || this.cut) return;
    if (this.retries++ >= RETRIES) {
      this.end("voice_ice_failed");
      return;
    }
    this.set({ status: "reconnecting", remotes: new Map() });
    this.connect();
  }

  /** Takes the socket's frames: the server's offers, the end of the call, and its return after a drop. */
  receive = (f: Frame) => {
    if (f.t === "hello") this.cut = false;
    if (!this.state.channel) return;
    if (f.t === "voice.offer") void this.answer((f.d as { sdp: string }).sdp);
    else if (f.t === "voice.end") {
      const { code, params } = f.d as { code: string; params?: Params };
      // The server gave up on the connection (the network changed, say): join again, a few times.
      if (code === "voice_ice_failed") this.again();
      else this.end(code, params);
    } else if (f.t === "voice.left") this.forget((f.d as { user_id: string }).user_id);
    else if (f.t === "hello" && this.pc) this.again(); // the socket came back: the server ended the call with it
  };

  private async answer(sdp: string) {
    const pc = this.pc;
    if (!pc) return;
    try {
      await pc.setRemoteDescription({ type: "offer", sdp });
      await pc.setLocalDescription(await pc.createAnswer());
      if (this.pc === pc) this.deps.send("voice.answer", { sdp: pc.localDescription!.sdp });
    } catch {
      if (this.pc === pc) this.again();
    }
  }

  /** Lets go of user's audio: they left. */
  private forget(user: string) {
    if (!this.state.remotes.has(user)) return;
    const remotes = new Map(this.state.remotes);
    remotes.delete(user);
    this.set({ remotes });
  }

  /** The network came back (or changed): a call whose connection didn't hold joins again. */
  online = () => {
    if (!this.pc || this.state.status === "connected" || this.cut) return;
    if (this.pc.connectionState === "connected") this.set({ status: "connected" });
    else this.again();
  };

  /** Leaves the call. */
  leave() {
    if (this.state.channel) this.deps.send("voice.leave", {});
    this.end();
  }

  /** Ends the call here, saying why if it wasn't asked for, and lets the microphone go. */
  private end(error?: CallError, params?: Params) {
    this.pc?.close();
    this.pc = undefined;
    stop(this.mic);
    this.mic = undefined;
    this.set({ ...idle, ...this.kept(), error, params, at: error && this.state.channel });
  }

  /** Forgets the last error. */
  dismiss() {
    this.set({ error: undefined, params: undefined });
  }

  /** Unmuted, you hear again too: deafened, no one would hear you. */
  mute(muted: boolean) {
    this.set({ muted, deafened: muted && this.state.deafened });
    this.tell();
  }

  /** Deafened, you hear no one and no one hears you. */
  deafen(deafened: boolean) {
    this.set({ deafened });
    this.tell();
  }

  /** Push-to-talk on or off; on, the microphone sends only while held. */
  setPtt(ptt: boolean) {
    this.set({ ptt, held: false });
    this.apply();
  }

  /** Holds (or lets go of) push-to-talk. */
  hold(held: boolean) {
    if (held === this.state.held) return;
    this.set({ held });
    this.apply();
  }

  /** Whether the microphone sends now. */
  private live() {
    const s = this.state;
    return !s.muted && !s.deafened && (!s.ptt || s.held);
  }

  /** Turns the microphone's track on or off, as live says. */
  private apply() {
    for (const track of this.mic?.getAudioTracks() ?? []) track.enabled = this.live();
  }

  /** Tells the server, and so the others, your mute and deafen. */
  private tell() {
    this.apply();
    if (this.state.channel) this.deps.send("voice.mute", { muted: this.state.muted, deafened: this.state.deafened });
  }
}

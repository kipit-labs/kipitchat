import type { Frame } from "@/lib/socket";

import type { Params } from "./call";
import { stop } from "./microphone";

export type ScreensState = {
  /** Whether your screen is shared. */
  sharing: boolean;
  /** Whose screen you watch, by user id, and its picture once it comes. */
  watching?: string;
  video?: MediaStream;
};

/** What screens need of the browser and the socket, so tests can stand in for them. */
export type ScreensDeps = {
  send: (t: string, d: unknown) => void;
  /** Asks which screen or window to share. */
  display: () => Promise<MediaStream>;
  peer: () => RTCPeerConnection;
  /** Tells why one failed or ended: an error code of the server's, or no_screen when the browser or the system refused. */
  failed: (code: string, params?: Params) => void;
};

/** One shared or watched: n is its number, which its frames carry, either way. */
type Screen = { n: number; pc?: RTCPeerConnection; stream?: MediaStream };

/** Whether this browser can share a screen: phones' can't. */
export const canShare = () => !!navigator.mediaDevices?.getDisplayMedia;

/** Sharp text matters more than smooth moves: 15 frames a second at most, and no more pixels than a full HD screen. */
export async function display(): Promise<MediaStream> {
  const stream = await navigator.mediaDevices.getDisplayMedia({ video: { frameRate: { max: 15 }, width: { max: 1920 }, height: { max: 1080 } }, audio: false });
  for (const track of stream.getVideoTracks()) track.contentHint = "detail";
  return stream;
}

/**
 * The screen the tab shares in its call and the one it watches, each on a peer connection of its own beside the
 * voices'. The server offers once for each; close ends both, with the call.
 */
export class Screens {
  private state: ScreensState = { sharing: false };
  private readonly listeners = new Set<() => void>();
  private count = 0;
  private mine?: Screen;
  private theirs?: Screen;
  private asking = false;

  constructor(private readonly deps: ScreensDeps) {}

  /** The state, for useSyncExternalStore. */
  get = () => this.state;

  subscribe = (l: () => void) => {
    this.listeners.add(l);
    return () => this.listeners.delete(l);
  };

  private set(s: Partial<ScreensState>) {
    this.state = { ...this.state, ...s };
    for (const l of this.listeners) l();
  }

  /** Shares the screen or window picked. Called from a click, which the browser needs to ask; one changed their mind
   * says nothing. inCall is asked once picked: the call may have ended meanwhile. */
  async share(inCall: () => boolean) {
    if (this.asking || this.mine) return;
    this.asking = true;
    let stream: MediaStream;
    try {
      stream = await this.deps.display();
    } catch (e) {
      // Chromium says "by system" when it is macOS that refuses, not the person.
      if (!(e instanceof Error && e.name === "NotAllowedError" && !e.message.includes("system"))) this.deps.failed("no_screen");
      return;
    } finally {
      this.asking = false;
    }
    if (!inCall()) {
      stop(stream);
      return;
    }
    // The browser's own "stop sharing", or the window closed.
    for (const track of stream.getVideoTracks()) track.onended = () => this.unshare();
    this.mine = { n: ++this.count, stream };
    this.set({ sharing: true });
    this.deps.send("screen.share", { n: this.mine.n });
  }

  /** Stops sharing. */
  unshare() {
    if (this.mine) this.deps.send("screen.stop", { n: this.mine.n });
    this.end(this.mine);
  }

  /** Watches user's screen, in place of another. */
  watch(user: string) {
    this.end(this.theirs);
    this.theirs = { n: ++this.count };
    this.set({ watching: user });
    this.deps.send("screen.watch", { n: this.theirs.n, user_id: user });
  }

  /** Stops watching. */
  unwatch() {
    if (this.theirs) this.deps.send("screen.stop", { n: this.theirs.n });
    this.end(this.theirs);
  }

  /** Ends both: the call did, on the server too. */
  close() {
    this.end(this.mine);
    this.end(this.theirs);
  }

  private end(s: Screen | undefined, error?: string, params?: Params) {
    if (!s) return;
    s.pc?.close();
    if (s === this.mine) {
      stop(s.stream);
      this.mine = undefined;
      this.set({ sharing: false });
    } else {
      this.theirs = undefined;
      this.set({ watching: undefined, video: undefined });
    }
    if (error) this.deps.failed(error, params);
  }

  /** Takes the socket's frames: a screen's offer, and its end. One about a screen since replaced is ignored. */
  receive = (f: Frame) => {
    if (f.t !== "screen.offer" && f.t !== "screen.end") return;
    const d = f.d as { n: number; sdp: string; code?: string; params?: Params };
    const s = [this.mine, this.theirs].find((x) => x?.n === d.n);
    if (!s) return;
    if (f.t === "screen.end") this.end(s, d.code, d.params);
    else void this.answer(s, d.sdp);
  };

  private async answer(s: Screen, sdp: string) {
    const pc = this.deps.peer();
    s.pc = pc;
    pc.onicecandidate = (e) => e.candidate && this.deps.send("screen.candidate", { n: s.n, ...e.candidate.toJSON() });
    pc.ontrack = (e) => s === this.theirs && this.set({ video: e.streams[0] });
    try {
      await pc.setRemoteDescription({ type: "offer", sdp });
      for (const track of s.stream?.getVideoTracks() ?? []) pc.addTrack(track, s.stream!);
      await pc.setLocalDescription(await pc.createAnswer());
      this.deps.send("screen.answer", { n: s.n, sdp: pc.localDescription!.sdp });
    } catch {
      if (s !== this.mine && s !== this.theirs) return; // stopped meanwhile
      this.deps.send("screen.stop", { n: s.n });
      this.end(s, "screen_failed");
    }
  }
}

/** A frame of the socket, either way: its type and data. */
export type Frame = { t: string; d: unknown };

/** Closed by the server because the session ended: sign in again rather than reconnect. */
export const SIGNED_OUT = 4001;

/** How long to wait before the try-th reconnect (from 0): doubling from 1 s up to 30 s, the half of it at random so
 * tabs don't all come back at once. */
export function backoff(tries: number, random = Math.random): number {
  return Math.min(30_000, 1000 * 2 ** tries) * (0.5 + random() / 2);
}

type Hooks = {
  /** After each connect, once the server said hello: refetch what was missed while down. again is false the first time. */
  onHello: (again: boolean) => void;
  /** The socket closed, code saying why: the app checks it is still signed in. */
  onClose: (code: number) => void;
};

/**
 * The app's WebSocket at /api/ws (the session cookie signs it in): one per tab, reconnecting with backoff until
 * stopped, handing each frame to its listeners.
 */
export class Socket {
  private ws?: WebSocket;
  private tries = 0;
  private connected = false;
  private timer?: ReturnType<typeof setTimeout>;
  private stopped = false;
  private readonly listeners = new Set<(f: Frame) => void>();
  private readonly downs = new Set<() => void>();
  private readonly hooks: Hooks;
  private readonly url: string;

  constructor(hooks: Hooks, url = `${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/api/ws`) {
    this.hooks = hooks;
    this.url = url;
  }

  start() {
    this.stopped = false;
    globalThis.addEventListener?.("online", this.online);
    this.connect();
  }

  stop() {
    this.stopped = true;
    globalThis.removeEventListener?.("online", this.online);
    clearTimeout(this.timer);
    this.timer = undefined;
    this.ws?.close();
  }

  /** The connection is back: waiting out the backoff would leave the app stale for up to 30 s. */
  private readonly online = () => {
    if (this.timer === undefined) return; // connected, or trying already
    clearTimeout(this.timer);
    this.timer = undefined;
    this.tries = 0;
    this.connect();
  };

  /** Listens to every frame; returns how to stop. */
  on(listener: (f: Frame) => void): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  /** Tells when the socket goes down, until its next hello; returns how to stop. */
  onDown(listener: () => void): () => void {
    this.downs.add(listener);
    return () => this.downs.delete(listener);
  }

  /** Sends a frame if connected; dropped otherwise (typing means nothing later). */
  send(t: string, d: unknown) {
    if (this.ws?.readyState === WebSocket.OPEN) this.ws.send(JSON.stringify({ t, d }));
  }

  private connect() {
    const ws = new WebSocket(this.url);
    this.ws = ws;
    ws.onmessage = (e) => {
      let f: Frame;
      try {
        f = JSON.parse(String(e.data));
      } catch {
        return;
      }
      if (f.t === "hello") {
        this.tries = 0;
        this.hooks.onHello(this.connected);
        this.connected = true;
      }
      for (const l of this.listeners) l(f);
    };
    ws.onclose = (e) => {
      if (this.stopped || this.ws !== ws) return;
      this.hooks.onClose(e.code);
      for (const l of this.downs) l();
      if (e.code === SIGNED_OUT) return; // the app finds itself signed out and shows sign-in
      this.timer = setTimeout(() => {
        this.timer = undefined;
        this.connect();
      }, backoff(this.tries++));
    };
  }
}

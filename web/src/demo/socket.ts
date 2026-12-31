type Sent = { type: "open" } | { type: "message"; data: string } | { type: "close"; code: number; reason: string };

/**
 * One end of a WebSocket whose other end is another of these, over a MessagePort: the page's takes the place of
 * WebSocket for the app, the worker's for the server (internal/delivery/ws/accept_js.go), which keeps its own hub. A
 * service worker carries none.
 */
export class PortSocket extends EventTarget {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;
  readyState = PortSocket.CONNECTING;
  readonly protocol = "";
  binaryType = "";
  onopen?: (e: Event) => void;
  onmessage?: (e: MessageEvent) => void;
  onclose?: (e: CloseEvent) => void;
  private readonly port: MessagePort;

  constructor(port: MessagePort) {
    super();
    this.port = port;
    this.addEventListener("open", (e) => this.onopen?.(e));
    this.addEventListener("message", (e) => this.onmessage?.(e as MessageEvent));
    this.addEventListener("close", (e) => this.onclose?.(e as CloseEvent));
    port.onmessage = ({ data }: MessageEvent<Sent>) => {
      if (this.readyState === PortSocket.CLOSED) return;
      if (data.type === "open") {
        this.readyState = PortSocket.OPEN;
        this.dispatchEvent(new Event("open"));
      } else if (data.type === "message") this.dispatchEvent(new MessageEvent("message", { data: data.data }));
      else this.end(data.code, data.reason);
    };
  }

  /** The server's end takes the connection: both are open. */
  accept() {
    this.post({ type: "open" });
    queueMicrotask(() => {
      this.readyState = PortSocket.OPEN;
      this.dispatchEvent(new Event("open"));
    });
  }

  send(data: string) {
    if (this.readyState === PortSocket.OPEN) this.post({ type: "message", data });
  }

  close(code = 1005, reason = "") {
    if (this.readyState >= PortSocket.CLOSING) return;
    this.readyState = PortSocket.CLOSING;
    this.post({ type: "close", code, reason });
    setTimeout(() => this.end(code, reason)); // not within the call, as a browser's
  }

  private post(m: Sent) {
    this.port.postMessage(m);
  }

  private end(code: number, reason: string) {
    if (this.readyState === PortSocket.CLOSED) return;
    this.readyState = PortSocket.CLOSED;
    this.port.close();
    // Not a CloseEvent, which workers don't all have.
    this.dispatchEvent(Object.assign(new Event("close"), { code, reason, wasClean: code !== 1006 }));
  }
}

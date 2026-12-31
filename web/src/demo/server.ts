// The demo's server: kipitchat's own, built for WebAssembly (make demo), in a worker so the page stays smooth.
import { memoryFiles } from "./files";
import wasm from "./gen/server.bin?url";
import runtime from "./gen/wasm_exec.js?url";
import { AS, type Answer, type Ask, type Clock, type Dial } from "./protocol";
import { PortSocket } from "./socket";

type Handle = (method: string, url: string, headers: [string, string][], body: Uint8Array) => Promise<Answer>;
type Go = { env: Record<string, string>; importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };

const scope = self as unknown as { fs: unknown; Go: new () => Go; kipitReady: (h: Handle) => void };

// The server's clock, all of it from these two (wasm_exec.js). It starts a month back and only goes forward: seeding has
// it live through the weeks before the visit.
let skew = -31 * 86_400_000;
const elapsed = performance.now.bind(performance);
performance.now = () => elapsed() + skew;
const RealDate = Date;
self.Date = class extends RealDate {
  constructor(...at: []) {
    super(...((at.length ? at : [RealDate.now() + skew]) as []));
  }
} as DateConstructor;

// The sockets the server hasn't taken yet, by the number it dials.
const waiting = new Map<string, MessagePort>();
self.WebSocket = class extends PortSocket {
  constructor(id: string) {
    super(waiting.get(id)!);
    waiting.delete(id);
    this.accept();
  }
} as unknown as typeof WebSocket;
let sockets = 0;

/** Has the server serve the page's socket until it closes; one it refuses closes at once. */
async function dial({ dial: url, as }: Dial, port: MessagePort) {
  const id = String(++sockets);
  waiting.set(id, port);
  await (await started)("GET", `${url}?socket=${id}`, [[AS, as]], new Uint8Array());
  if (waiting.delete(id)) port.postMessage({ type: "close", code: 1006, reason: "" });
}

async function start(): Promise<Handle> {
  scope.fs = memoryFiles(); // before the runtime, which has one that only fails
  await import(/* @vite-ignore */ new URL(runtime, location.origin).href);
  const go = new scope.Go();
  go.env = {
    KIPITCHAT_APP_URL: location.origin,
    KIPITCHAT_DATA_DIR: "/data",
    KIPITCHAT_SETUP_TOKEN: "demo",
    KIPITCHAT_REGISTRATION_ENABLED: "true", // for the made-up members to join
    KIPITCHAT_MAX_SCREENS: "0",
    KIPITCHAT_ADMIN_MFA: "false", // the admin pages without a second factor to set up
  };
  // Gzipped by the build: GitHub Pages wouldn't.
  const res = await fetch(wasm);
  if (!res.ok || !res.body) throw new Error(`server.bin: ${res.status}`);
  const size = Number(res.headers.get("Content-Length"));
  let read = 0;
  const counted = new TransformStream<Uint8Array<ArrayBuffer>, Uint8Array<ArrayBuffer>>({
    transform(part, to) {
      read += part.length;
      if (size) self.postMessage(Math.min(read / size, 1));
      to.enqueue(part);
    },
  });
  const code = new Response(res.body.pipeThrough(counted).pipeThrough(new DecompressionStream("gzip")), { headers: { "Content-Type": "application/wasm" } });
  const { instance } = await WebAssembly.instantiateStreaming(code, go.importObject);
  return new Promise((resolve, reject) => {
    scope.kipitReady = resolve;
    go.run(instance).then(() => reject(new Error("the server stopped")), reject);
  });
}

const started = start();
started.then(
  () => self.postMessage("ready"),
  (err: unknown) => self.postMessage(String(err)),
);

self.onmessage = async ({ data, ports: [port] }: MessageEvent<Ask | Dial | Clock>) => {
  if ("clock" in data) {
    skew = data.clock === null ? 0 : data.clock - RealDate.now();
    return;
  }
  if ("dial" in data) return dial(data, port);
  try {
    const handle = await started;
    const answer = await handle(data.method, data.url, data.headers, new Uint8Array(data.body));
    port.postMessage(answer, [answer.body.buffer]);
  } catch (err) {
    console.error(err);
    port.postMessage(null);
  }
};

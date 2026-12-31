// The demo's server: kipitchat's own, built for WebAssembly (make demo), in a worker so the page stays smooth.
import { memoryFiles } from "@kipit-labs/kipitidy/demo-files";
import { answerPage, compile, startServer } from "@kipit-labs/kipitidy/demo-worker";

import program from "./gen/server.bin?url";
import runtime from "./gen/wasm_exec.js?url";
import { AS, type Clock, type Dial } from "./protocol";
import { PortSocket } from "./socket";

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

const env = {
  KIPITCHAT_APP_URL: location.origin,
  KIPITCHAT_DATA_DIR: "/data",
  KIPITCHAT_SETUP_TOKEN: "demo",
  KIPITCHAT_REGISTRATION_ENABLED: "true", // for the made-up members to join
  KIPITCHAT_MAX_SCREENS: "0",
  KIPITCHAT_ADMIN_MFA: "false", // the admin pages without a second factor to set up
};
const started = startServer({ program: compile(program), runtime, env, files: memoryFiles() }).then(([handle]) => handle);
answerPage(started, (data: Dial | Clock, port) => {
  if ("dial" in data) return dial(data, port); // kept until the socket closed: the port is its own meanwhile
  skew = data.clock === null ? 0 : data.clock - RealDate.now();
});

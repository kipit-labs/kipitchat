// The website's demo: the app and its server, both in this tab. Reloading starts it over.
import { accountsNamespace } from "@kipit-labs/accounts";

import i18n, { isLanguage, languages, setLanguage } from "@/i18n";

import type { Ask, Clock, Dial } from "./protocol";
import { live } from "./script";
import { seed } from "./seed";
import { PortSocket } from "./socket";

const base = import.meta.env.BASE_URL;

/** Waits for the service worker to take this page's requests. */
async function control() {
  await navigator.serviceWorker.register(`${base}demo-sw.js`, { scope: base });
  if (navigator.serviceWorker.controller) return;
  const taken = new Promise((resolve) => navigator.serviceWorker.addEventListener("controllerchange", resolve, { once: true }));
  await navigator.serviceWorker.ready;
  // A page reloaded past its cache is never taken: reloaded once more, it is.
  await Promise.race([taken, new Promise((resolve) => setTimeout(resolve, 1000))]);
  if (!navigator.serviceWorker.controller) {
    location.reload();
    await new Promise(() => {});
  }
}

/** A download link's request goes past the service worker: the page asks for the file, then gives it. */
async function download(e: MouseEvent) {
  const link = (e.target as Element).closest?.<HTMLAnchorElement>('a[download][href^="/api/"]');
  if (!link) return;
  e.preventDefault();
  const res = await fetch(link.href);
  if (!res.ok) return;
  const file = document.createElement("a");
  file.href = URL.createObjectURL(await res.blob());
  file.download = link.download || res.headers.get("Content-Disposition")?.match(/filename="?([^";]+)/)?.[1] || link.href.split("/").pop()!;
  file.click();
  setTimeout(() => URL.revokeObjectURL(file.href), 60_000);
}

async function start() {
  if (!("serviceWorker" in navigator)) throw new Error(i18n.t("demo.unsupported"));
  const server = new Worker(new URL("./server.ts", import.meta.url), { type: "module" });
  const ready = new Promise<void>((resolve, reject) => {
    server.onmessage = ({ data }: MessageEvent<number | string>) => {
      if (typeof data === "number") bar.value = data * 0.7; // the rest is for starting it and its data
      else if (data === "ready") resolve();
      else reject(new Error(data));
    };
    server.onerror = (e) => reject(new Error(e.message));
  });
  await ready;
  // Only now: a page left while it registers its service worker can leave WebKit installing it until the browser is quit.
  await Promise.race([control(), new Promise((_, reject) => setTimeout(() => reject(new Error(i18n.t("demo.stuck"))), 10_000))]);
  navigator.serviceWorker.addEventListener("message", (e: MessageEvent<Ask>) => server.postMessage(e.data, [e.ports[0], e.data.body]));
  navigator.serviceWorker.startMessages();
  // No passkeys: one would stay on the visitor's device once its account is gone.
  Reflect.deleteProperty(window, "PublicKeyCredential");
  for (const l of languages) i18n.addResourceBundle(l, accountsNamespace, { passkeys: { unavailable: i18n.getResource(l, "translation", "demo.noPasskey") } }, true, true);
  document.addEventListener("click", (e) => void download(e), true);
  localStorage.setItem("kipitidy.install-dismissed", "1"); // the demo isn't to install
  /** The app's WebSocket, to the server in the worker; as a made-up member's, or the visitor's. */
  class ServerSocket extends PortSocket {
    constructor(url: string, as = "") {
      const { port1, port2 } = new MessageChannel();
      super(port1);
      server.postMessage({ dial: url.replace(/^ws/, "http"), as } satisfies Dial, [port2]);
    }
  }
  window.WebSocket = ServerSocket as unknown as typeof WebSocket;
  const club = await seed(
    (clock) => server.postMessage({ clock } satisfies Clock),
    (done) => (bar.value = 0.75 + done * 0.25),
  );
  // An address of another visit's community or conversation leads nowhere: it opens the club's.
  if (!/^(friends\/?$|settings|admin)/.test(location.pathname.slice(base.length))) history.replaceState(null, "", `${base}c/${club.id}/${club.rooms.tuesday}`);
  live(club, ServerSocket);
}

// The website's page says its language.
const lang = new URLSearchParams(location.search).get("lang");
if (isLanguage(lang)) {
  setLanguage(lang);
  history.replaceState(null, "", location.pathname);
}

// start.html's, which the app takes the place of.
const status = document.querySelector<HTMLElement>(".start p")!;
const bar = document.querySelector<HTMLProgressElement>(".start progress")!;
status.textContent = i18n.t("demo.starting");
bar.setAttribute("aria-label", i18n.t("demo.starting"));
try {
  await start();
  await import("../main");
} catch (err) {
  console.error(err);
  bar.remove();
  status.textContent = i18n.t("demo.failed", { error: err instanceof Error ? err.message : String(err) });
}

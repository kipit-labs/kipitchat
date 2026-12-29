// kipitchat's service worker, as kipitfit's: the app opens with no signal, and says so.
// - Pages: the network first, else the last index.html (the app shell, nothing of an account in it), also when the
//   network answers a server error or takes over WAIT_MS. The home page, which / is to the signed out, is never kept.
// - /assets (hashed names): from the cache, else the network, kept; a new release's index.html drops what it doesn't name.
// - /api is never cached: an old message list would look live. Offline, the app shows it is (src/lib/online.ts).
// - Push: shows what the server sends, one notification per channel (its tag), the newest replacing the last.
// - A tap focuses an open tab and has it open the channel, without a page load; else opens one.
// public/ is copied as is, so sw.js changes only when it is edited: a new release's page and assets come through the
// rules above, not a new worker. An edited sw.js installs on the next load and takes over the open tabs at once.

const SHELL = "app-shell";
const ASSETS = "app-assets";
// The workers before the home page kept whatever / answered, and dropped the assets it doesn't name: theirs are left to
// them until this one takes over, so a write of theirs still under way can't touch these.
const OLD = ["shell", "assets"];
const WAIT_MS = 4000;
const REPLY_MS = 1000;

const assetsOf = (html) => [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((m) => m[1]);

self.addEventListener("install", (e) => {
  e.waitUntil(
    fetch("/login", { cache: "no-cache" }) // always the app, signed in or out, as / isn't
      .then(keep)
      .catch(() => {}) // no shell kept yet: the next page load keeps it
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (e) =>
  e.waitUntil(Promise.all([self.clients.claim(), ...OLD.map((name) => caches.delete(name))])),
);

self.addEventListener("fetch", (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin || req.method !== "GET" || url.pathname.startsWith("/api/")) return;
  if (req.mode === "navigate") e.respondWith(page(e));
  else if (url.pathname.startsWith("/assets/")) e.respondWith(asset(e));
});

// The network's answer goes to the page as it came; keeping it happens beside, so a failed write (a full disk) never
// fails a page or a script, nor serves the last release's page online. During a deploy the proxy answers 502 or
// nothing for a while: the kept page then, rather than the error or a long wait.
async function page(e) {
  const network = fetch(e.request);
  e.waitUntil(network.then((res) => keep(res.clone())).catch(() => {})); // cloned before the page reads it
  const cached = await caches.match("/", { cacheName: SHELL });
  if (!cached) return network;
  const late = new Promise((resolve) => setTimeout(resolve, WAIT_MS, cached));
  return Promise.race([network.then((res) => (res.status >= 500 ? cached : res), () => cached), late]);
}

async function keep(res) {
  if (!res.ok || res.redirected || !res.headers.get("Content-Type")?.startsWith("text/html")) return;
  const html = await res.clone().text();
  if (!html.includes('id="root"')) return; // the home page: the app's index.html alone has it
  const list = assetsOf(html);
  const shell = await caches.open(SHELL);
  const old = await shell.match("/");
  if (!old || assetsOf(await old.text()).join() !== list.join()) {
    // A release: its scripts and styles are kept before its page is (a failure leaves the last release whole), and
    // everything else goes, the last one's fonts and images too; this one's are kept again as they are used.
    const cache = await caches.open(ASSETS);
    await cache.addAll(list);
    for (const req of await cache.keys()) if (!list.includes(new URL(req.url).pathname)) await cache.delete(req);
  }
  // The response itself, so the page opened offline keeps its security headers (CSP and all).
  await shell.put("/", res);
}

async function asset(e) {
  const cache = await caches.open(ASSETS);
  const cached = await cache.match(e.request);
  if (cached) return cached;
  const res = await fetch(e.request);
  // An HTML answer under an asset's name is a proxy's error page, not the asset.
  if (res.ok && !res.headers.get("Content-Type")?.startsWith("text/html")) {
    e.waitUntil(cache.put(e.request, res.clone()).catch(() => {}));
  }
  return res;
}

self.addEventListener("push", (e) => {
  let m = {};
  try {
    m = e.data?.json() ?? {};
  } catch {}
  e.waitUntil(
    self.registration.showNotification(m.title || "kipitchat", {
      body: m.body,
      icon: "/icon-192.png",
      badge: "/icon-192.png",
      tag: m.tag,
      renotify: !!m.tag, // a second message in the channel replaces the first, and still rings
      data: { url: m.url || "/" },
    }),
  );
});

// Asks the app in win to open url (src/main.tsx). False when nothing there answers: a version from before it listened, or
// the home page.
function opens(win, url) {
  return new Promise((resolve) => {
    const { port1, port2 } = new MessageChannel();
    port1.onmessage = () => resolve(true);
    setTimeout(resolve, REPLY_MS, false);
    win.postMessage({ open: url.pathname + url.search + url.hash }, [port2]);
  });
}

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const url = new URL(e.notification.data?.url || "/", self.location.origin);
  if (url.origin !== self.location.origin) return;
  e.waitUntil(
    (async () => {
      const wins = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
      const win = wins.find((w) => new URL(w.url).origin === url.origin);
      if (!win) return self.clients.openWindow(url.href);
      await win.focus();
      if (!(await opens(win, url))) await win.navigate(url.href).catch(() => {});
    })(),
  );
});

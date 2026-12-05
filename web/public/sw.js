// kipitchat's service worker, as kipitfit's: the app opens with no signal, and says so.
// - Pages: the network first, else the last index.html (the app shell, nothing of an account in it).
// - /assets (hashed names): from the cache, else the network, kept; a new release's index.html drops the last one's.
// - /api is never cached: an old message list would look live. Offline, the app shows it is (src/lib/online.ts).
// - Push: shows what the server sends, one notification per channel (its tag), the newest replacing the last.
// - A tap focuses an open tab on the channel, else opens one.
// A new release's sw.js differs byte for byte: the browser installs it, and it takes over the open tabs at once.

const SHELL = "shell";
const ASSETS = "assets";

const assetsOf = (html) => [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((m) => m[1]);

self.addEventListener("install", (e) => {
  e.waitUntil(
    (async () => {
      const res = await fetch("/", { cache: "no-cache" });
      if (!res.ok) return;
      const html = await res.clone().text();
      await (await caches.open(SHELL)).put("/", res);
      await (await caches.open(ASSETS)).addAll(assetsOf(html));
    })()
      .catch(() => {}) // no shell kept yet: the next page load keeps it
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

self.addEventListener("fetch", (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin || req.method !== "GET" || url.pathname.startsWith("/api/")) return;
  if (req.mode === "navigate") e.respondWith(page(e));
  else if (url.pathname.startsWith("/assets/")) e.respondWith(asset(e));
});

// The network's answer goes to the page as it came; keeping it happens beside, so a failed write (a full disk) never
// fails a page or a script, nor serves the last release's page online.
async function page(e) {
  let res;
  try {
    res = await fetch(e.request);
  } catch (err) {
    const cached = await caches.match("/", { cacheName: SHELL });
    if (cached) return cached;
    throw err;
  }
  e.waitUntil(keep(res.clone()).catch(() => {}));
  return res;
}

async function keep(res) {
  if (!res.ok || res.redirected || !res.headers.get("Content-Type")?.startsWith("text/html")) return;
  const html = await res.clone().text();
  // The response itself, so the page opened offline keeps its security headers (CSP and all).
  await (await caches.open(SHELL)).put("/", res);
  await prune(assetsOf(html));
}

// A new release's index.html no longer names the last one's scripts and styles: they go (fonts stay).
async function prune(keep) {
  const cache = await caches.open(ASSETS);
  for (const req of await cache.keys()) {
    const path = new URL(req.url).pathname;
    if (/\.(js|css)$/.test(path) && !keep.includes(path)) await cache.delete(req);
  }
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
      await win.navigate(url.href).catch(() => {});
    })(),
  );
});

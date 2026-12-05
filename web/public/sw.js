// kipitchat's service worker, registered when someone turns notifications on (src/lib/push.ts). It only shows pushes:
// no fetch handler, so pages, assets and the API always come from the network and nothing of an account is cached.
// - Push: shows what the server sends, one notification per channel (its tag), the newest replacing the last.
// - A tap focuses an open tab on the channel, else opens one.

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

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

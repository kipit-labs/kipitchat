// The demo's service worker: hands each page's requests to /api to the server that page runs (src/demo/main.ts), images
// and downloads included, and finds under the demo's folder the files the app asks for at the root.

const base = new URL("./", self.location.href).pathname;

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (url.origin !== self.location.origin) return;
  if (e.request.mode === "navigate") {
    // GitHub Pages has no page at the app's addresses: a reload gets the app.
    if (url.pathname.startsWith(base)) e.respondWith(fetch(base));
  } else if (url.pathname.startsWith("/api/")) e.respondWith(ask(e));
  else if (!url.pathname.startsWith(base)) e.respondWith(fetch(base + url.pathname.slice(1)));
});

async function ask({ request, clientId }) {
  const client = await self.clients.get(clientId);
  if (!client) return Response.error();
  const body = await request.arrayBuffer();
  const { port1, port2 } = new MessageChannel();
  const answered = new Promise((resolve) => (port1.onmessage = (m) => resolve(m.data)));
  client.postMessage({ method: request.method, url: request.url, headers: [...request.headers], body }, [port2, body]);
  const answer = await answered;
  if (!answer) return Response.error();
  const empty = [204, 304].includes(answer.status);
  return new Response(empty ? null : answer.body, { status: answer.status, headers: answer.headers });
}

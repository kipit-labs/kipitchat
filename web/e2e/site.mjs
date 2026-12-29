// A site people link to, for the link previews: a page about roses with a picture, one that says nothing of itself, and
// one that is gone. kipitchat's server is the only one that may ask for them: the tests check browsers never do.
// Usage: node e2e/site.mjs <port>
import { readFileSync } from "node:fs";
import { createServer } from "node:http";

const pages = {
  "/roses": `<title>Tab title</title><meta property="og:title" content="Pruning roses &amp; other thorny jobs">
    <meta property="og:description" content="When to cut, how much, and which gloves."><meta property="og:image" content="/roses.png">`,
  "/untitled": "<p>Nothing to say</p>",
};

createServer((req, res) => {
  const { pathname } = new URL(req.url, "http://site");
  if (pathname === "/roses.png") return res.writeHead(200, { "Content-Type": "image/png" }).end(readFileSync("public/icon-192.png"));
  if (!pages[pathname]) return res.writeHead(404).end();
  res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" }).end(pages[pathname]);
}).listen(Number(process.argv[2]), "127.0.0.1");

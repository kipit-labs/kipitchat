// A mail server just enough for kipitchat on this machine (no TLS, no sign-in): keeps the last email to each address
// as a file of that name (email.e2e.ts reads its link there).
// Usage: node e2e/mail.mjs <port> <directory>
import { mkdirSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { createInterface } from "node:readline";

const [port, dir] = process.argv.slice(2);
rmSync(dir, { recursive: true, force: true });
mkdirSync(dir, { recursive: true });

createServer((socket) => {
  let to = "";
  let data; // the message's lines while one comes in
  const say = (line) => socket.write(`${line}\r\n`);
  socket.on("error", () => {});
  say("220 e2e");
  createInterface({ input: socket }).on("line", (line) => {
    if (data) {
      if (line !== ".") return data.push(line.replace(/^\./, ""));
      writeFileSync(`${dir}/${to}`, data.join("\n"));
      data = undefined;
      return say("250 ok");
    }
    const verb = line.slice(0, 4).toUpperCase();
    if (verb === "RCPT") to = /<([^>/]+)>/.exec(line)[1];
    if (verb === "DATA") {
      data = [];
      return say("354 go on");
    }
    if (verb === "QUIT") return socket.end("221 bye\r\n");
    say("250 ok");
  });
}).listen(Number(port), "127.0.0.1");

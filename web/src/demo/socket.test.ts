import { expect, test } from "vitest";

import { PortSocket } from "./socket";

/** Both ends of a socket, and the events each got. */
function pair() {
  const { port1, port2 } = new MessageChannel();
  const log: string[] = [];
  const end = (name: string, port: MessagePort) => {
    const s = new PortSocket(port);
    s.onopen = () => log.push(`${name} open`);
    s.onmessage = (e) => log.push(`${name} got ${e.data}`);
    s.addEventListener("close", (e) => log.push(`${name} closed ${(e as CloseEvent).code}`));
    return s;
  };
  return { page: end("page", port1), server: end("server", port2), log };
}

test("carries frames both ways once taken, and tells both ends why it closed", async () => {
  const { page, server, log } = pair();
  page.send("too early");
  server.accept();
  await expect.poll(() => log).toEqual(expect.arrayContaining(["page open", "server open"]));
  page.send("hi");
  await expect.poll(() => log).toContain("server got hi");
  server.send("hello");
  await expect.poll(() => log).toContain("page got hello");
  server.close(4001, "signed out");
  await expect.poll(() => log.slice(4).sort()).toEqual(["page closed 4001", "server closed 4001"]);
  page.send("too late");
  expect(page.readyState).toBe(PortSocket.CLOSED);
  expect(log).toHaveLength(6);
});

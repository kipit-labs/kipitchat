import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { backoff, SIGNED_OUT, Socket, type Frame } from "./socket";

class FakeSocket {
  static OPEN = 1;
  static all: FakeSocket[] = [];
  readyState = 0;
  sent: string[] = [];
  onmessage?: (e: { data: string }) => void;
  onclose?: (e: { code: number }) => void;
  constructor(readonly url: string) {
    FakeSocket.all.push(this);
  }
  send(s: string) {
    this.sent.push(s);
  }
  close() {
    this.onclose?.({ code: 1000 });
  }
  receive(f: Frame | string) {
    this.onmessage?.({ data: typeof f === "string" ? f : JSON.stringify(f) });
  }
}

describe("backoff", () => {
  it("doubles from 1 s to 30 s, halved at random", () => {
    expect([0, 1, 2, 5, 10].map((n) => backoff(n, () => 1))).toEqual([1000, 2000, 4000, 30_000, 30_000]);
    expect(backoff(0, () => 0)).toBe(500);
  });
});

describe("Socket", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal("WebSocket", FakeSocket);
    FakeSocket.all = [];
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("hands frames to its listeners, says hello again after a reconnect, and backs off", () => {
    const hello = vi.fn();
    const closed = vi.fn();
    const s = new Socket({ onHello: hello, onClose: closed }, "ws://x/api/ws");
    const got: Frame[] = [];
    const off = s.on((f) => got.push(f));
    s.start();
    const first = FakeSocket.all[0];
    first.receive({ t: "hello", d: {} });
    first.receive("not json");
    first.receive({ t: "message.new", d: { id: "1" } });
    expect(got.map((f) => f.t)).toEqual(["hello", "message.new"]);
    expect(hello).toHaveBeenLastCalledWith(false);

    first.readyState = FakeSocket.OPEN;
    s.send("typing", { channel_id: "c" });
    expect(first.sent).toEqual(['{"t":"typing","d":{"channel_id":"c"}}']);

    first.onclose?.({ code: 1006 });
    expect(closed).toHaveBeenCalledWith(1006);
    vi.advanceTimersByTime(499);
    expect(FakeSocket.all).toHaveLength(1);
    vi.advanceTimersByTime(1000);
    expect(FakeSocket.all).toHaveLength(2);
    FakeSocket.all[1].onclose?.({ code: 1006 }); // the second try fails too: 2 s at most
    vi.advanceTimersByTime(2000);
    expect(FakeSocket.all).toHaveLength(3);
    FakeSocket.all[2].receive({ t: "hello", d: {} });
    expect(hello).toHaveBeenLastCalledWith(true);

    off();
    s.stop();
    FakeSocket.all[2].receive({ t: "message.new", d: {} });
    vi.advanceTimersByTime(60_000);
    expect(got).toHaveLength(3);
    expect(FakeSocket.all).toHaveLength(3);
  });

  it("doesn't come back once the server signed it out", () => {
    const closed = vi.fn();
    new Socket({ onHello: () => {}, onClose: closed }, "ws://x/api/ws").start();
    FakeSocket.all[0].onclose?.({ code: SIGNED_OUT });
    expect(closed).toHaveBeenCalledWith(SIGNED_OUT); // which refetches the auth state
    vi.advanceTimersByTime(60_000);
    expect(FakeSocket.all).toHaveLength(1);
  });

  it("tells when it goes down, not when it is stopped", () => {
    const s = new Socket({ onHello: () => {}, onClose: () => {} }, "ws://x/api/ws");
    const down = vi.fn();
    const off = s.onDown(down);
    s.start();
    FakeSocket.all[0].onclose?.({ code: 1006 });
    expect(down).toHaveBeenCalledTimes(1);
    vi.advanceTimersByTime(1000);
    off();
    FakeSocket.all[1].onclose?.({ code: 1006 });
    vi.advanceTimersByTime(2000);
    s.onDown(down);
    s.stop();
    expect(down).toHaveBeenCalledTimes(1);
  });

  it("reconnects at once when the connection comes back", () => {
    const window = new EventTarget();
    vi.stubGlobal("addEventListener", window.addEventListener.bind(window));
    vi.stubGlobal("removeEventListener", window.removeEventListener.bind(window));
    const s = new Socket({ onHello: () => {}, onClose: () => {} }, "ws://x/api/ws");
    s.start();
    window.dispatchEvent(new Event("online")); // still connecting: nothing to hurry
    expect(FakeSocket.all).toHaveLength(1);
    for (let i = 0; i < 5; i++) {
      FakeSocket.all.at(-1)!.onclose?.({ code: 1006 });
      vi.advanceTimersByTime(30_000);
    }
    FakeSocket.all.at(-1)!.onclose?.({ code: 1006 }); // the next try is up to 30 s away
    window.dispatchEvent(new Event("online"));
    expect(FakeSocket.all).toHaveLength(7);
    vi.advanceTimersByTime(60_000);
    expect(FakeSocket.all).toHaveLength(7);
    s.stop();
    window.dispatchEvent(new Event("online"));
    expect(FakeSocket.all).toHaveLength(7);
  });

  it("stopped while waiting to reconnect, then started again, keeps one socket", () => {
    const window = new EventTarget();
    vi.stubGlobal("addEventListener", window.addEventListener.bind(window));
    vi.stubGlobal("removeEventListener", window.removeEventListener.bind(window));
    const s = new Socket({ onHello: () => {}, onClose: () => {} }, "ws://x/api/ws");
    s.start();
    FakeSocket.all[0].onclose?.({ code: 1006 }); // a reconnect is waiting
    s.stop();
    s.start();
    window.dispatchEvent(new Event("online")); // the new socket is connecting: nothing to hurry
    expect(FakeSocket.all).toHaveLength(2);
  });
});

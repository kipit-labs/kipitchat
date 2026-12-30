import { describe, expect, it, vi } from "vitest";

import { Screens } from "./screens";

class FakePeer {
  closed = false;
  tracks: unknown[] = [];
  localDescription?: { sdp: string };
  onicecandidate?: (e: { candidate: { toJSON: () => unknown } | null }) => void;
  ontrack?: (e: { streams: unknown[] }) => void;
  addTrack(t: unknown) {
    this.tracks.push(t);
  }
  async setRemoteDescription(d: { sdp: string }) {
    if (d.sdp === "bad") throw new Error("bad offer");
  }
  async createAnswer() {
    return { type: "answer", sdp: "answer" };
  }
  async setLocalDescription(d: { sdp: string }) {
    this.localDescription = d;
  }
  close() {
    this.closed = true;
  }
}

function setup(display?: () => Promise<MediaStream>) {
  const track = { stop: vi.fn(), onended: undefined as undefined | (() => void) };
  const stream = { getTracks: () => [track], getVideoTracks: () => [track] } as unknown as MediaStream;
  const peers: FakePeer[] = [];
  const sent: [string, unknown][] = [];
  const failed: unknown[] = [];
  const screens = new Screens({
    send: (t, d) => sent.push([t, d]),
    display: display ?? (async () => stream),
    peer: () => {
      peers.push(new FakePeer());
      return peers.at(-1) as unknown as RTCPeerConnection;
    },
    failed: (code, params) => failed.push(params ? { code, params } : code),
  });
  return { screens, track, peers, sent, failed };
}

const yes = () => true;

describe("Screens", () => {
  it("shares the screen picked, until the browser or the person stops it", async () => {
    const { screens, track, peers, sent } = setup();
    await screens.share(yes);
    await screens.share(yes); // already
    expect(screens.get().sharing).toBe(true);
    expect(sent).toEqual([["screen.share", { n: 1 }]]);
    screens.receive({ t: "screen.offer", d: { n: 1, sdp: "offer" } });
    await vi.waitFor(() => expect(sent).toContainEqual(["screen.answer", { n: 1, sdp: "answer" }]));
    expect(peers[0].tracks).toEqual([track]);
    peers[0].onicecandidate?.({ candidate: { toJSON: () => ({ candidate: "c" }) } });
    peers[0].onicecandidate?.({ candidate: null });
    expect(sent.at(-1)).toEqual(["screen.candidate", { n: 1, candidate: "c" }]);
    track.onended?.();
    expect(sent.at(-1)).toEqual(["screen.stop", { n: 1 }]);
    expect(screens.get().sharing).toBe(false);
    expect(track.stop).toHaveBeenCalled();
    expect(peers[0].closed).toBe(true);
    screens.unshare();
    expect(sent).toHaveLength(4);
  });

  it("watches one screen at a time, ignoring what comes late of the one before", async () => {
    const { screens, peers, sent, failed } = setup();
    screens.watch("ana");
    screens.watch("bo");
    expect(sent).toEqual([
      ["screen.watch", { n: 1, user_id: "ana" }],
      ["screen.watch", { n: 2, user_id: "bo" }],
    ]);
    screens.receive({ t: "screen.offer", d: { n: 1, sdp: "offer" } });
    screens.receive({ t: "screen.end", d: { n: 1, code: "not_found" } });
    screens.receive({ t: "message.new", d: { n: 2 } });
    expect(peers).toHaveLength(0);
    expect(screens.get().watching).toBe("bo");
    screens.receive({ t: "screen.offer", d: { n: 2, sdp: "offer" } });
    const video = {};
    peers[0].ontrack?.({ streams: [video] });
    expect(screens.get().video).toBe(video);
    await vi.waitFor(() => expect(sent).toContainEqual(["screen.answer", { n: 2, sdp: "answer" }]));
    screens.receive({ t: "screen.end", d: { n: 2, code: "screen_slow" } });
    expect(failed).toEqual(["screen_slow"]);
    expect(screens.get()).toEqual({ sharing: false, watching: undefined, video: undefined });
    screens.watch("bo");
    screens.receive({ t: "screen.end", d: { n: 3 } }); // Bo stopped sharing: no fault
    screens.watch("bo");
    screens.unwatch();
    expect(sent.at(-1)).toEqual(["screen.stop", { n: 4 }]);
    expect(failed).toHaveLength(1);
    screens.watch("bo");
    screens.receive({ t: "screen.end", d: { n: 5, code: "rate_limited", params: { retry_after: 7 } } });
    expect(failed.at(-1)).toEqual({ code: "rate_limited", params: { retry_after: 7 } });
  });

  it("says why the screen can't be shared, but not to who changed their mind", async () => {
    const error = (name: string, message = "") => Object.assign(new Error(message), { name });
    for (const [e, said] of [
      [error("NotAllowedError", "Permission denied"), []],
      [error("NotAllowedError", "Permission denied by system"), ["no_screen"]],
      [error("NotFoundError"), ["no_screen"]],
    ] as const) {
      const { screens, failed, sent } = setup(() => Promise.reject(e));
      await screens.share(yes);
      expect(failed, e.message || e.name).toEqual(said);
      expect(sent).toHaveLength(0);
    }
  });

  it("lets the screen go when the call ended meanwhile, or ends", async () => {
    const { screens, track, sent } = setup();
    await screens.share(() => false);
    expect(track.stop).toHaveBeenCalledTimes(1);
    expect(sent).toHaveLength(0);
    await screens.share(yes);
    screens.watch("bo");
    screens.close();
    expect(track.stop).toHaveBeenCalledTimes(2);
    expect(screens.get()).toMatchObject({ sharing: false, watching: undefined });
    expect(sent).toHaveLength(2); // the server ended them with the call
  });

  it("gives up on an offer the browser can't answer", async () => {
    const { screens, sent, failed } = setup();
    screens.watch("bo");
    screens.receive({ t: "screen.offer", d: { n: 1, sdp: "bad" } });
    await vi.waitFor(() => expect(failed).toEqual(["screen_failed"]));
    expect(sent.at(-1)).toEqual(["screen.stop", { n: 1 }]);
    expect(screens.get().watching).toBeUndefined();
  });
});

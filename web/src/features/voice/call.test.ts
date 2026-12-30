import { describe, expect, it, vi } from "vitest";

import { Call, mediaError, pttKey } from "./call";

class FakeTrack {
  enabled = true;
  stopped = false;
  onended?: () => void;
  stop() {
    this.stopped = true;
  }
}

class FakeStream {
  tracks = [1];
  onremovetrack?: () => void;
  constructor(readonly id: string) {}
  getTracks() {
    return this.tracks;
  }
  removeTrack() {
    this.tracks = [];
    this.onremovetrack?.();
  }
}

class FakePeer {
  connectionState = "new";
  closed = false;
  tracks: unknown[] = [];
  remote?: string;
  localDescription?: { sdp: string };
  onicecandidate?: (e: { candidate: { toJSON: () => unknown } | null }) => void;
  ontrack?: (e: { streams: FakeStream[] }) => void;
  onconnectionstatechange?: () => void;
  addTrack(t: unknown) {
    this.tracks.push(t);
  }
  getSenders() {
    return this.tracks.map((track, i) => ({ track, replaceTrack: async (t: unknown) => void (this.tracks[i] = t) }));
  }
  async setRemoteDescription(d: { sdp: string }) {
    if (d.sdp === "bad") throw new Error("bad offer");
    this.remote = d.sdp;
  }
  async createAnswer() {
    return { type: "answer", sdp: `answer to ${this.remote}` };
  }
  async setLocalDescription(d: { sdp: string }) {
    this.localDescription = d;
  }
  close() {
    this.closed = true;
  }
  state(s: string) {
    this.connectionState = s;
    this.onconnectionstatechange?.();
  }
}

function setup(microphone?: () => Promise<MediaStream>) {
  const track = new FakeTrack();
  const peers: FakePeer[] = [];
  const sent: [string, unknown][] = [];
  const mic = { getAudioTracks: () => [track], getTracks: () => [track] } as unknown as MediaStream;
  const call = new Call({
    send: (t, d) => sent.push([t, d]),
    microphone: microphone ?? vi.fn(async () => mic),
    peer: () => {
      const p = new FakePeer();
      peers.push(p);
      return p as unknown as RTCPeerConnection;
    },
  });
  const types = () => sent.map(([t]) => t);
  return { call, track, peers, sent, types, last: () => peers[peers.length - 1] };
}

const error = (name: string) => Object.assign(new Error(name), { name });

describe("Call", () => {
  it("joins, answers the server's offers and sends its candidates", async () => {
    const { call, sent, last, types } = setup();
    await call.join("k", "v", "lounge");
    expect(call.get()).toMatchObject({ community: "k", channel: "v", name: "lounge", status: "joining" });
    expect(sent[0]).toEqual(["voice.join", { channel_id: "v" }]);
    expect(last().tracks).toHaveLength(1); // the microphone, before the offer
    call.receive({ t: "voice.offer", d: { sdp: "offer" } });
    await vi.waitFor(() => expect(sent).toContainEqual(["voice.answer", { sdp: "answer to offer" }]));
    last().onicecandidate?.({ candidate: { toJSON: () => ({ candidate: "c" }) } });
    last().onicecandidate?.({ candidate: null });
    expect(types().filter((t) => t === "voice.candidate")).toHaveLength(1);
    const bo = new FakeStream("bo");
    last().ontrack?.({ streams: [bo] });
    last().ontrack?.({ streams: [new FakeStream("cy")] });
    last().ontrack?.({ streams: [] });
    expect([...call.get().remotes.keys()]).toEqual(["bo", "cy"]);
    // The others' audio goes with them: their track taken away, or their leaving.
    bo.removeTrack();
    call.receive({ t: "voice.left", d: { user_id: "cy", channel_id: "v", community_id: "k" } });
    call.receive({ t: "voice.left", d: { user_id: "dan", channel_id: "v", community_id: "k" } });
    expect(call.get().remotes.size).toBe(0);
    last().state("connected");
    expect(call.get().status).toBe("connected");
  });

  it("says it waits for the microphone until it has it", async () => {
    const { call } = setup();
    const joining = call.join("k", "v", "lounge");
    expect(call.get().status).toBe("asking");
    await joining;
    expect(call.get().status).toBe("joining");
    void call.join("k", "w", "studio");
    expect(call.get().status, "it has it already").toBe("joining");
  });

  it("hears again once unmuted, but not once muted", async () => {
    const { call, track, sent } = setup();
    await call.join("k", "v", "lounge");
    call.deafen(true);
    call.mute(true);
    expect(call.get()).toMatchObject({ muted: true, deafened: true });
    call.mute(false);
    expect(call.get()).toMatchObject({ muted: false, deafened: false });
    expect(sent.at(-1)).toEqual(["voice.mute", { muted: false, deafened: false }]);
    expect(track.enabled).toBe(true);
  });

  it("mutes, deafens and talks while push-to-talk is held", async () => {
    const { call, track, sent } = setup();
    await call.join("k", "v", "lounge");
    call.mute(true);
    expect(track.enabled).toBe(false);
    expect(sent.at(-1)).toEqual(["voice.mute", { muted: true, deafened: false }]);
    call.mute(false);
    call.deafen(true);
    expect(track.enabled).toBe(false);
    expect(sent.at(-1)).toEqual(["voice.mute", { muted: false, deafened: true }]);
    call.deafen(false);
    expect(track.enabled).toBe(true);
    call.setPtt(true);
    expect(track.enabled).toBe(false);
    call.hold(true);
    expect(track.enabled).toBe(true);
    call.hold(false);
    expect(track.enabled).toBe(false);
  });

  // The server handles a socket's frames in order: told between the join and the answer, it forwards no audio before.
  it("stays muted and deafened in the next call, telling the server before any audio flows", async () => {
    const { call, track, sent } = setup();
    await call.join("k", "v", "lounge");
    call.mute(true);
    call.deafen(true);
    sent.length = 0;
    const joins = async (channel: string) => {
      await call.join("k", channel, channel);
      expect(track.enabled).toBe(false);
      call.receive({ t: "voice.offer", d: { sdp: "offer" } });
      await vi.waitFor(() => expect(sent.at(-1)?.[0]).toBe("voice.answer"));
      expect(sent.splice(0)).toEqual([
        ["voice.join", { channel_id: channel }],
        ["voice.mute", { muted: true, deafened: true }],
        ["voice.answer", { sdp: "answer to offer" }],
      ]);
      expect(call.get()).toMatchObject({ channel, muted: true, deafened: true });
    };
    await joins("w"); // from one call to another
    call.leave();
    track.enabled = true; // as a microphone opened anew
    sent.length = 0;
    await joins("v"); // and after leaving
    call.receive({ t: "voice.end", d: { code: "voice_moved" } });
    expect(call.get()).toMatchObject({ status: "idle", muted: true, deafened: true });
  });

  it("leaves, letting the microphone go", async () => {
    const { call, track, last, sent } = setup();
    await call.join("k", "v", "lounge");
    call.leave();
    expect(sent.at(-1)).toEqual(["voice.leave", {}]);
    expect(track.stopped).toBe(true);
    expect(last().closed).toBe(true);
    expect(call.get()).toMatchObject({ status: "idle", channel: undefined });
    call.receive({ t: "voice.offer", d: { sdp: "late" } }); // out of the call: ignored
    expect(last().remote).toBeUndefined();
  });

  it("tells why the microphone failed", async () => {
    for (const [name, want] of [
      ["NotAllowedError", "permission"],
      ["NotFoundError", "no_device"],
      ["NotReadableError", "no_device"],
      ["TypeError", "unsupported"],
    ]) {
      const { call, sent } = setup(() => Promise.reject(error(name)));
      await call.join("k", "v", "lounge");
      expect(call.get()).toMatchObject({ status: "idle", error: want });
      expect(sent).toEqual([]);
      call.dismiss();
      expect(call.get().error).toBeUndefined();
    }
    expect(mediaError("nope")).toBe("unsupported");
  });

  it("ends when the server ends it or the microphone goes", async () => {
    const { call, track } = setup();
    await call.join("k", "v", "lounge");
    call.receive({ t: "voice.end", d: { code: "not_found" } });
    expect(call.get()).toMatchObject({ status: "idle", error: "not_found", at: "v" });
    expect(track.stopped).toBe(true);
    await call.join("k", "v", "lounge");
    call.receive({ t: "voice.end", d: { code: "rate_limited", params: { retry_after: 7 } } });
    expect(call.get()).toMatchObject({ error: "rate_limited", params: { retry_after: 7 } });

    const s = setup();
    await s.call.join("k", "v", "lounge");
    s.track.onended?.();
    expect(s.call.get().error).toBe("device_lost");
  });

  it("joins again when the connection fails, the socket comes back or the network does, a few times", async () => {
    const { call, peers, last, types, sent } = setup();
    await call.join("k", "v", "lounge");
    call.mute(true);
    last().state("failed");
    expect(sent.slice(-2)).toEqual([
      ["voice.join", { channel_id: "v" }],
      ["voice.mute", { muted: true, deafened: false }],
    ]);
    expect(call.get().status).toBe("reconnecting");
    expect(peers[0].closed).toBe(true);
    call.receive({ t: "hello", d: {} });
    call.receive({ t: "voice.end", d: { code: "voice_ice_failed" } });
    expect(peers).toHaveLength(4);
    expect(types().filter((t) => t === "voice.join")).toHaveLength(4);
    call.online();
    expect(call.get()).toMatchObject({ status: "idle", error: "voice_ice_failed" });

    // Connected, the count starts over; a connected call ignores the network coming back.
    const s = setup();
    await s.call.join("k", "v", "lounge");
    s.last().state("failed");
    s.last().state("connected");
    s.call.online();
    expect(s.peers).toHaveLength(2);
    s.call.receive({ t: "voice.offer", d: { sdp: "bad" } });
    await vi.waitFor(() => expect(s.peers).toHaveLength(3));
  });

  it("says it reconnects as soon as the connection, the socket or the network is down, until it is back", async () => {
    const { call, peers, last, sent } = setup();
    await call.join("k", "v", "lounge");
    call.down();
    expect(call.get().status, "not connected yet").toBe("joining");
    call.receive({ t: "hello", d: {} });
    last().state("connected");
    last().ontrack?.({ streams: [new FakeStream("bo")] });
    const status = () => call.get().status;
    const joins = sent.length;

    last().state("disconnected");
    expect(status()).toBe("reconnecting");
    expect(call.get().remotes.size, "it may come back by itself").toBe(1);
    last().state("connected");
    expect(status()).toBe("connected");

    call.offline();
    expect(status()).toBe("reconnecting");
    call.online();
    expect(status(), "the connection held").toBe("connected");
    expect(sent, "no new join").toHaveLength(joins);

    // The server ends the call with the socket, whose return alone can join again.
    call.down();
    expect(status()).toBe("reconnecting");
    last().state("connected");
    last().state("failed");
    call.online();
    expect(status()).toBe("reconnecting");
    expect(sent, "no one to ask").toHaveLength(joins);
    const before = peers.length;
    call.receive({ t: "hello", d: {} });
    expect(peers).toHaveLength(before + 1);
    last().state("connected");
    expect(status()).toBe("connected");

    // Out of any call, the next one starts as ever.
    call.leave();
    call.down();
    call.offline();
    expect(status()).toBe("idle");
    call.receive({ t: "hello", d: {} });
    await call.join("k", "v", "lounge");
    last().state("connected");
    expect(status()).toBe("connected");
  });

  it("forgets a microphone that came after the call was left", async () => {
    let grant: (m: MediaStream) => void = () => {};
    const track = new FakeTrack();
    const { call, sent } = setup(() => new Promise((r) => (grant = r)));
    const joining = call.join("k", "v", "lounge");
    call.leave();
    grant({ getAudioTracks: () => [track], getTracks: () => [track] } as unknown as MediaStream);
    await joining;
    expect(sent).toEqual([["voice.leave", {}]]);
    expect(track.stopped).toBe(true);
    expect(call.get().status).toBe("idle");
  });

  it("changes the microphone without leaving, the last one picked winning", async () => {
    const tracks = [new FakeTrack(), new FakeTrack(), new FakeTrack()];
    const grants: (() => void)[] = [];
    const { call, last, sent } = setup(
      () =>
        new Promise((r) => {
          const track = tracks[grants.length];
          grants.push(() => r({ getAudioTracks: () => [track], getTracks: () => [track] } as unknown as MediaStream));
        }),
    );
    await call.changeMicrophone(); // in no call: nothing to change
    expect(grants).toHaveLength(0);
    const joining = call.join("k", "v", "lounge");
    grants[0]();
    await joining;
    call.mute(true);
    const before = sent.length;
    const first = call.changeMicrophone();
    const second = call.changeMicrophone();
    grants[2]();
    await second;
    grants[1]();
    await first;
    expect(last().tracks).toEqual([tracks[2]]);
    expect(tracks.map((t) => t.stopped)).toEqual([true, true, false]);
    expect(tracks[2].enabled, "still muted").toBe(false);
    expect(sent, "no new join").toHaveLength(before);
    tracks[2].onended?.();
    expect(call.get().error).toBe("device_lost");
  });

  it("tells its listeners", async () => {
    const { call } = setup();
    const l = vi.fn();
    const off = call.subscribe(l);
    call.mute(true);
    off();
    call.mute(false);
    expect(l).toHaveBeenCalledTimes(1);
  });
});

describe("pttKey", () => {
  type More = Partial<Omit<KeyboardEvent, "target">> & { target?: { tagName: string; isContentEditable?: boolean } };
  const key = (type: string, more: More = {}) =>
    pttKey({ type, code: "KeyV", repeat: false, ctrlKey: false, metaKey: false, altKey: false, target: null, ...more } as never);

  it("holds on V, outside text fields and without modifiers", () => {
    expect(key("keydown")).toBe(true);
    expect(key("keydown", { code: "KeyB" })).toBeUndefined();
    expect(key("keydown", { repeat: true })).toBeUndefined();
    expect(key("keydown", { ctrlKey: true })).toBeUndefined();
    expect(key("keydown", { target: { tagName: "TEXTAREA" } })).toBeUndefined();
    expect(key("keydown", { target: { tagName: "DIV", isContentEditable: true } })).toBeUndefined();
    expect(key("keydown", { target: { tagName: "BUTTON" } })).toBe(true);
  });

  it("always lets go when V goes up: in the composer, or with Ctrl held", () => {
    expect(key("keyup", { target: { tagName: "TEXTAREA" } })).toBe(false);
    expect(key("keyup", { ctrlKey: true })).toBe(false);
    expect(key("keyup", { code: "KeyB" })).toBeUndefined();
  });
});

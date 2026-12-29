import { QueryClient } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";

import { applyVoice, fetchVoice, voiceKey, type Participant } from "./api";

const p = (user: string, channel = "v", talking = false): Participant => ({
  community_id: "k",
  channel_id: channel,
  user_id: user,
  name: user,
  muted: false,
  deafened: false,
  ringing: false, sharing: false,
  talking,
});

describe("applyVoice", () => {
  it("keeps who is in voice live, one call a person", () => {
    const qc = new QueryClient();
    applyVoice(qc, { t: "voice.state", d: p("ana") }); // not fetched: nothing to keep
    expect(qc.getQueryData(voiceKey("k"))).toBeUndefined();
    qc.setQueryData(voiceKey("k"), [p("ana")]);
    const list = () => qc.getQueryData<Participant[]>(voiceKey("k"))?.map((x) => `${x.user_id}@${x.channel_id}${x.talking ? "!" : ""}`);
    applyVoice(qc, { t: "voice.state", d: p("bo") });
    applyVoice(qc, { t: "voice.state", d: p("ana", "v", true) });
    expect(list()).toEqual(["ana@v!", "bo@v"]);
    // Bo moves: in the other channel, whichever comes first.
    applyVoice(qc, { t: "voice.state", d: p("bo", "w") });
    applyVoice(qc, { t: "voice.left", d: p("bo", "v") });
    expect(list()).toEqual(["ana@v!", "bo@w"]);
    applyVoice(qc, { t: "voice.left", d: p("ana") });
    applyVoice(qc, { t: "message.new", d: p("bo") });
    expect(list()).toEqual(["bo@w"]);
  });
});

describe("fetchVoice", () => {
  afterEach(() => vi.unstubAllGlobals());

  // Answering a call opens its conversation, which fetches the list: read just before the answer, it comes after its frame.
  it.each([
    { fetch: "refetched", before: [{ ...p("ana", "d"), community_id: "", ringing: true }] },
    { fetch: "fetched for the first time", before: undefined },
  ])("keeps what the socket said while the list was $fetch", async ({ before }) => {
    let reply!: (r: Response) => void;
    vi.stubGlobal("fetch", () => new Promise<Response>((resolve) => (reply = resolve)));
    const qc = new QueryClient();
    const ana = { ...p("ana", "d"), community_id: "" };
    const bo = { ...p("bo", "d"), community_id: "" };
    if (before) qc.setQueryData(voiceKey(""), before);
    const fetched = qc.fetchQuery({ queryKey: voiceKey(""), queryFn: () => fetchVoice("") });
    await Promise.resolve();
    applyVoice(qc, { t: "voice.state", d: ana });
    applyVoice(qc, { t: "voice.state", d: bo });
    applyVoice(qc, { t: "voice.state", d: p("cy") }); // in a community: not this list's
    reply(Response.json([{ ...ana, ringing: true }]));
    await fetched;
    expect(qc.getQueryData(voiceKey(""))).toEqual([ana, bo]);
  });
});

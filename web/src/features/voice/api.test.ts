import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";

import { applyVoice, voiceKey, type Participant } from "./api";

const p = (user: string, channel = "v", talking = false): Participant => ({
  community_id: "k",
  channel_id: channel,
  user_id: user,
  name: user,
  muted: false,
  deafened: false,
  ringing: false,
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

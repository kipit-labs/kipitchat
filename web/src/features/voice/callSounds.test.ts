import { describe, expect, it } from "vitest";

import type { Participant } from "./api";
import type { CallState } from "./call";
import { company, cues, others } from "./callSounds";

const idle: CallState = { channel: undefined, error: undefined, status: "idle", muted: false, deafened: false, ptt: false, held: false, remotes: new Map() };
const connected = { channel: "v", status: "connected" } as const;

/** The sounds of a call going through each change in turn. */
function hear(...changes: Partial<CallState>[]) {
  const next = cues(idle);
  let s = idle;
  return changes.map((c) => next((s = { ...s, ...c }))).filter(Boolean);
}

describe("cues", () => {
  it("sounds your joining once connected, and your leaving", () => {
    expect(hear({ channel: "v", status: "joining" }, connected, { remotes: new Map() }, idle)).toEqual(["join", "leave"]);
  });

  it("sounds a connection lost once, not its coming back, then the end of the call", () => {
    expect(hear(connected, { status: "reconnecting" }, { status: "reconnecting", remotes: new Map() }, { status: "connected" })).toEqual(["join", "lost"]);
    expect(hear(connected, { status: "reconnecting" }, { ...idle, error: "voice_ice_failed", at: "v" }, { error: undefined })).toEqual(["join", "lost", "ended"]);
    expect(hear(connected, { ...idle, error: "voice_declined", at: "v" })).toEqual(["join", "ended"]);
  });

  it("sounds nothing for a call that never was", () => {
    expect(hear({ channel: "v", status: "joining" }, { ...idle, error: "permission", at: "v" })).toEqual([]);
    expect(hear({ channel: "v", status: "joining" }, idle)).toEqual([]);
    expect(hear({ channel: "v", status: "joining" }, { status: "reconnecting" }, { status: "connected" }), "joined at the second try").toEqual(["join"]);
  });

  it("sounds joining the next channel, not leaving the last", () => {
    expect(hear(connected, { channel: "w", status: "joining" }, { status: "connected" }, idle)).toEqual(["join", "join", "leave"]);
  });

  it("sounds muting and deafening, both ways, and not push-to-talk", () => {
    expect(hear(connected, { muted: true }, { deafened: true }, { deafened: false }, { muted: false }, { ptt: true }, { held: true }, { held: false })).toEqual([
      "join",
      "mute",
      "deafen",
      "undeafen",
      "unmute",
    ]);
  });
});

describe("company", () => {
  const p = (user_id: string, channel_id = "v") => ({ user_id, channel_id }) as Participant;
  const of = (...people: Participant[]) => others(people, "v", "me");

  it("sounds someone else joining or leaving your channel, once for several", () => {
    expect(company(of(), of(p("bo")))).toBe("othersJoin");
    expect(company(of(p("me")), of(p("me"), p("bo"), p("cy")))).toBe("othersJoin");
    expect(company(of(p("bo"), p("cy")), of())).toBe("othersLeave");
    expect(company(of(p("bo")), of(p("bo", "w"))), "moved to another channel").toBe("othersLeave");
  });

  it("says nothing of you, of other channels, nor of who talks", () => {
    expect(company(of(), of(p("me"), p("bo", "w")))).toBeUndefined();
    expect(company(of(p("bo")), of({ ...p("bo"), talking: true }))).toBeUndefined();
  });
});

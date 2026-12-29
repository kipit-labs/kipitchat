import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Channel, ChannelKind } from "./api";
import { channelToOpen, forgetOthers, keepChannel } from "./lastChannel";

const channel = (id: string, kind: ChannelKind = "text"): Channel => ({ id, community_id: "club", kind, name: id, position: 0, private: false });
const channels = [channel("lounge", "voice"), channel("general"), channel("plums")];
const opens = (user: string, list = channels) => channelToOpen(user, "club", list)?.id;

describe("the channel a community opens on", () => {
  let store: Map<string, string>;
  beforeEach(() => {
    store = new Map();
    vi.stubGlobal("localStorage", {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => store.set(k, v),
      removeItem: (k: string) => store.delete(k),
    });
  });
  afterEach(() => vi.unstubAllGlobals());

  it("is the first text one, until one was open there", () => {
    expect(opens("ana")).toBe("general");
    keepChannel("ana", "elsewhere", "plums");
    expect(opens("ana")).toBe("general");
    keepChannel("ana", "club", "plums");
    expect(opens("ana")).toBe("plums");
    keepChannel("ana", "club", "lounge");
    expect(opens("ana")).toBe("lounge");
  });

  it("is the first text one again when the last is gone, or private to others", () => {
    keepChannel("ana", "club", "plums");
    expect(opens("ana", channels.slice(0, 2))).toBe("general");
    expect(opens("ana", channels.slice(0, 1))).toBeUndefined();
  });

  it("is nobody else's", () => {
    keepChannel("ana", "club", "plums");
    expect(opens("bo")).toBe("general");
    keepChannel("bo", "other", "x");
    expect(opens("ana"), "Bo's replaced hers").toBe("general");

    forgetOthers("bo");
    expect(store.size).toBe(1);
    forgetOthers(undefined); // signed out
    expect(store.size).toBe(0);
  });

  it("does without storage, or with what isn't ours in it", () => {
    for (const bad of ["{", "null", "3", '{"user":"ana"}']) {
      store.set("kipitchat.last-channels", bad);
      expect(opens("ana")).toBe("general");
    }
    const blocked = () => {
      throw new Error("blocked");
    };
    vi.stubGlobal("localStorage", { getItem: blocked, setItem: blocked, removeItem: blocked });
    keepChannel("ana", "club", "plums");
    forgetOthers("bo");
    expect(opens("ana")).toBe("general");
  });
});

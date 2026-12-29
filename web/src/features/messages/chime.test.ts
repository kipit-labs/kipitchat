import { QueryClient } from "@tanstack/react-query";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { currentPushSubscription } from "@/lib/push";
import { audible, play, soundsOn } from "@/lib/sounds";
import { keys } from "@/features/communities/api";

import { chime, showing } from "./chime";
import { unreadsKey } from "./unreads";

vi.mock("@/lib/sounds", () => ({ audible: vi.fn(), play: vi.fn(), soundsOn: vi.fn() }));
vi.mock("@/lib/push", () => ({ currentPushSubscription: vi.fn() }));

/** The browser's Web Locks, as its tabs share them: what chime asks of them. */
function fakeLocks() {
  const held: { name: string; mode: string }[] = [];
  return {
    query: async () => ({ held: [...held] }),
    async request(name: string, options: LockOptions, f: (lock: object | null) => Promise<void>) {
      const { mode = "exclusive", ifAvailable } = options;
      if (ifAvailable && held.some((l) => l.name === name)) return f(null);
      const lock = { name, mode };
      held.push(lock);
      await f(lock);
      held.splice(held.indexOf(lock), 1);
    },
  };
}

const NOW = Date.parse("2026-12-29T12:00:00Z");
/** An id as the server makes them, of a message sent ms before now. */
function ulid(ms = 0) {
  let [n, id] = [NOW - ms, ""];
  for (let i = 0; i < 10; i++) [n, id] = [Math.floor(n / 32), "0123456789ABCDEFGHJKMNPQRSTVWXYZ"[n % 32] + id];
  return id + "0000000000000000";
}

const direct = (more = {}) => ({ t: "message.new", d: { id: ulid(), channel_id: "d", community_id: "", author_id: "bo", ...more } });
const mention = (more = {}) => ({ t: "mention", d: { message_id: ulid(), channel_id: "c", community_id: "k", on: true, ...more } });
const none = [
  { channel_id: "d", community_id: "", notify: "none" },
  { channel_id: "c", community_id: "k", notify: "none" },
];

let qc: QueryClient;
const hears = async (f: { t: string; d: unknown }) => {
  vi.mocked(play).mockClear();
  void chime(qc, "me", f);
  await vi.advanceTimersByTimeAsync(0);
  return vi.mocked(play).mock.calls.map(([name]) => name);
};
const later = () => vi.advanceTimersByTimeAsync(2000);

beforeEach(() => {
  vi.useFakeTimers({ now: NOW });
  vi.stubGlobal("navigator", { locks: fakeLocks() });
  vi.mocked(soundsOn).mockReturnValue(true);
  vi.mocked(audible).mockResolvedValue({} as AudioContext);
  vi.mocked(currentPushSubscription).mockResolvedValue(null);
  qc = new QueryClient();
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("chime", () => {
  it("sounds a private message and a mention, once in 2 s", async () => {
    expect(await hears(direct())).toEqual(["message"]);
    expect(await hears(mention())).toEqual([]); // nor in another tab, which shares the locks
    await later();
    expect(await hears(mention())).toEqual(["mention"]);
  });

  it("sounds nothing else", async () => {
    expect(await hears(direct({ author_id: "me" }))).toEqual([]);
    expect(await hears(direct({ community_id: "k" }))).toEqual([]);
    expect(await hears(mention({ on: false }))).toEqual([]);
    expect(await hears({ ...direct(), t: "message.edit" })).toEqual([]);
    expect(await hears({ t: "typing", d: { channel_id: "d" } })).toEqual([]);
  });

  it("sounds nothing of a channel a tab shows", async () => {
    const hidden = showing("d");
    expect(await hears(direct())).toEqual([]);
    expect(await hears(mention())).toEqual(["mention"]);
    await later();
    hidden();
    await vi.advanceTimersByTimeAsync(0);
    expect(await hears(direct())).toEqual(["message"]);
  });

  it("follows the channel's level, or its community's", async () => {
    qc.setQueryData(unreadsKey, none);
    expect(await hears(direct())).toEqual([]);
    expect(await hears(mention())).toEqual([]);
    qc.setQueryData(unreadsKey, none.map((u) => ({ ...u, notify: "" })));
    qc.setQueryData(keys.communities, [{ id: "k", notify: "none" }]);
    expect(await hears(mention())).toEqual([]);
    expect(await hears(direct())).toEqual(["message"]);
    await later();
    qc.setQueryData(unreadsKey, none.map((u) => ({ ...u, notify: "mentions" })));
    expect(await hears(mention())).toEqual(["mention"]);
  });

  it("leaves it to the push where this browser gets them", async () => {
    vi.stubGlobal("Notification", { permission: "granted" });
    vi.mocked(currentPushSubscription).mockResolvedValue({} as PushSubscription);
    expect(await hears(direct())).toEqual([]);
    vi.stubGlobal("Notification", { permission: "denied" });
    expect(await hears(direct())).toEqual(["message"]);
    await later();
    vi.stubGlobal("Notification", { permission: "granted" });
    vi.mocked(currentPushSubscription).mockRejectedValue(new Error("no worker"));
    expect(await hears(direct())).toEqual(["message"]);
  });

  it("sounds nothing late, as when a tab wakes up", async () => {
    expect(await hears(direct({ id: ulid(31_000) }))).toEqual([]);
    expect(await hears(mention({ message_id: ulid(31_000) }))).toEqual([]);
    expect(await hears(direct({ id: ulid(5000) }))).toEqual(["message"]);
  });

  it("leaves the turn to another tab when it can't play, or is off", async () => {
    vi.mocked(audible).mockResolvedValue(undefined);
    expect(await hears(direct())).toEqual([]);
    vi.mocked(audible).mockResolvedValue({} as AudioContext);
    vi.mocked(soundsOn).mockReturnValue(false);
    expect(await hears(direct())).toEqual([]);
    vi.mocked(soundsOn).mockReturnValue(true);
    expect(await hears(direct())).toEqual(["message"]);
  });

  it("is silent without https, which has no locks", async () => {
    vi.stubGlobal("navigator", {});
    showing("d")();
    expect(await hears(direct())).toEqual([]);
  });
});

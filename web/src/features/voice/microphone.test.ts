import { afterEach, describe, expect, it, vi } from "vitest";

import { loudness, microphone, microphones, pickedMicrophone, pickMicrophone, TALKING } from "./microphone";

afterEach(() => vi.unstubAllGlobals());

const tone = (volume: number) => Array.from({ length: 1000 }, (_, i) => volume * Math.sin(i / 5));

describe("loudness", () => {
  it("goes from 0 for silence to near 1 for the loudest", () => {
    expect(loudness(tone(0))).toBe(0);
    expect(loudness(tone(0.0001))).toBe(0);
    expect(loudness(tone(1))).toBeGreaterThan(0.9);
    expect(loudness([1, -1])).toBe(1);
  });

  it("crosses TALKING where the server does, at -50 dB", () => {
    expect(loudness([10 ** (-49 / 20)])).toBeGreaterThan(TALKING);
    expect(loudness([10 ** (-51 / 20)])).toBeLessThan(TALKING);
  });
});

describe("the microphone picked", () => {
  const stub = () => {
    const store = new Map<string, string>();
    vi.stubGlobal("localStorage", { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => store.set(k, v) });
    const getUserMedia = vi.fn<(c: { audio: MediaTrackConstraints }) => Promise<object>>(async () => ({}));
    const device = (kind: string, deviceId: string, label: string) => ({ kind, deviceId, label });
    const enumerateDevices = async () => [
      device("audioinput", "default", "Default - USB"),
      device("audioinput", "usb", "USB"),
      device("audioinput", "", ""),
      device("audiooutput", "speaker", "Speaker"),
    ];
    vi.stubGlobal("navigator", { mediaDevices: { getUserMedia, enumerateDevices } });
    vi.stubGlobal("RTCPeerConnection", class {});
    return getUserMedia;
  };

  it("is asked for, the browser's default until then", async () => {
    const asked = stub();
    await microphone();
    expect(asked.mock.lastCall![0].audio).not.toHaveProperty("deviceId");
    pickMicrophone({ id: "usb", name: "USB" });
    expect(pickedMicrophone()).toEqual({ id: "usb", name: "USB" });
    await microphone();
    expect(asked.mock.lastCall![0].audio).toMatchObject({ deviceId: "usb", echoCancellation: true });
    expect(await microphones()).toEqual([{ id: "usb", name: "USB" }]);
    pickMicrophone(undefined);
    expect(pickedMicrophone()).toBeUndefined();
  });

  it("is known by its name once the browser changed its id, as at each visit in a private window", async () => {
    const asked = stub();
    pickMicrophone({ id: "before", name: "USB" });
    await microphone();
    expect(asked.mock.lastCall![0].audio).toMatchObject({ deviceId: "usb" });
    pickMicrophone({ id: "before", name: "Unplugged" });
    await microphone();
    expect(asked.mock.lastCall![0].audio).toMatchObject({ deviceId: "before" });
  });

  it("is the default where storage is blocked, and refused without WebRTC", async () => {
    const blocked = () => {
      throw new Error("blocked");
    };
    vi.stubGlobal("localStorage", { getItem: blocked, setItem: blocked });
    pickMicrophone({ id: "usb", name: "USB" });
    expect(pickedMicrophone()).toBeUndefined();
    vi.stubGlobal("navigator", {});
    await expect(microphone()).rejects.toThrow(TypeError);
    expect(await microphones()).toEqual([]);
  });
});

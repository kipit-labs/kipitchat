import { describe, expect, it } from "vitest";

import { friendPath, idIn } from "./link";

describe("idIn", () => {
  const id = "01JDZ0000000000000000000ZZ";
  it("finds the id in a link, alone, and in lower case", () => {
    expect(idIn(`https://chat.example${friendPath(id)}`)).toBe(id);
    expect(idIn(` ${id}\n`)).toBe(id);
    expect(idIn(id.toLowerCase())).toBe(id);
  });
  it("finds none in anything else", () => {
    expect(idIn("Ana")).toBeUndefined();
    expect(idIn("https://chat.example/friends/")).toBeUndefined();
  });
});

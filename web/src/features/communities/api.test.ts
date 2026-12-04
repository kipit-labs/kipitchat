import { describe, expect, it } from "vitest";

import { grantable, initials, manages, move, outranks } from "./api";

describe("communities rules", () => {
  it("lets only admins and the owner manage", () => {
    expect([manages("owner"), manages("admin"), manages("member"), manages(undefined)]).toEqual([true, true, false, false]);
  });

  it("acts only on roles below your own", () => {
    expect(outranks("owner", "admin")).toBe(true);
    expect(outranks("admin", "member")).toBe(true);
    expect(outranks("admin", "admin")).toBe(false);
    expect(outranks("admin", "owner")).toBe(false);
    expect(outranks("member", "member")).toBe(false);
  });

  it("never grants above your own role", () => {
    expect(grantable("owner")).toEqual(["admin", "member", "owner"]);
    expect(grantable("admin")).toEqual(["admin", "member"]);
    expect(grantable("member")).toEqual(["member"]);
  });

  it("makes initials", () => {
    expect(initials("book club")).toBe("BC");
    expect(initials("  Échecs ")).toBe("ÉC");
    expect(initials("x")).toBe("X");
    expect(initials("🎲 Board games")).toBe("🎲B");
  });

  it("moves an item", () => {
    expect(move(["a", "b", "c"], 2, 0)).toEqual(["c", "a", "b"]);
    expect(move(["a", "b", "c"], 0, 1)).toEqual(["b", "a", "c"]);
  });
});

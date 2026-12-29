import { describe, expect, it } from "vitest";

import { grantable, initials, linkToShare, manages, outranks, sortMembers, type Invite, type Member, type Role } from "./api";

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


  it("sorts members by role, then by name with accents and case aside", () => {
    const m = (name: string, role: Role): Member => ({ user_id: name, name, role, joined_at: "" });
    const sorted = sortMembers([m("eve", "member"), m("Émile", "member"), m("Zoé", "admin"), m("adam", "member"), m("Ana", "owner")], "fr");
    expect(sorted.map((x) => x.name)).toEqual(["Ana", "Zoé", "adam", "Émile", "eve"]);
  });

  it("shares a link of one's own again, for anyone and with a day left at least", () => {
    const now = Date.parse("2026-01-10T12:00:00Z");
    const link = (code: string, more: Partial<Invite>): Invite => ({ code, created_by: "me", max_uses: 0, uses: 3, expires_at: null, created_at: "", ...more });
    const others = [link("theirs", { created_by: "bo" }), link("once", { max_uses: 1 }), link("ending", { expires_at: "2026-01-11T11:00:00Z" })];
    expect(linkToShare(others, "me", now)).toBeUndefined();
    expect(linkToShare([...others, link("week", { expires_at: "2026-01-12T12:00:00Z" })], "me", now)?.code).toBe("week");
    expect(linkToShare([...others, link("ever", {})], "me", now)?.code).toBe("ever");
  });
});

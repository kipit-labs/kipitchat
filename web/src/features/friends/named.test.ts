import { expect, it } from "vitest";

import { named } from "./named";

it("finds who a mention names, as the server does, unless several have the name", () => {
  const people = ["Bo", "Ana K.", "Zoé", "Cy", "cy"].map((name, i) => ({ id: String(i), name }));
  const id = (mention: string) => named(people, mention)?.id;
  expect(id("bo")).toBe("0");
  expect(id("AnaK")).toBe("1");
  expect(id("zoé")).toBe("2");
  expect(id("Cy")).toBeUndefined();
  expect(id("nobody")).toBeUndefined();
  expect(named([{ id: "x", name: "🎲" }, { id: "y", name: "everyone" }], "everyone")).toBeUndefined();
});

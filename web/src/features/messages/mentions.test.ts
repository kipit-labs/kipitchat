import { describe, expect, it } from "vitest";

import { handle, handles, suggest, typedName } from "./mentions";

describe("handle", () => {
  // The server's cases (TestHandle, internal/usecase/messages/mentions_test.go).
  it.each([["Ana K.", "AnaK"], ["Zoë", "Zoë"], ["O'Brien-2", "OBrien-2"], ["j.doe", "j.doe"], ["🙂", ""], ["राम", "राम"], ["Zoe\u0308", "Zoe\u0308"]])("%s is @%s", (name, want) =>
    expect(handle(name)).toBe(want),
  );
});

describe("typedName", () => {
  it.each([
    ["@", { start: 0, query: "" }],
    ["hi @bo", { start: 3, query: "bo" }],
    ["hi\n@bo", { start: 3, query: "bo" }],
    ["(@bo", { start: 1, query: "bo" }],
    ["**@bo", { start: 2, query: "bo" }],
    ["@ana k", { start: 0, query: "ana k" }], // names have spaces
    ["@bo @an", { start: 4, query: "an" }],
    ["@bo ", undefined], // over
    ["@ bo", undefined],
    ["a@bo", undefined], // an address
    ["@bo\nhi", undefined],
    ["hi", undefined],
  ])("%j", (text, want) => expect(typedName(text, text.length)).toEqual(want));

  it("reads up to the caret", () => expect(typedName("hi @bo and", 5)).toEqual({ start: 3, query: "b" }));
});

describe("suggest", () => {
  const people = ["Cy Bolt", "Bo", "Zoé de la Cruz", "Ana K.", "Bo Smith", "🙂", "everyone"].map((name) => ({ user_id: name, name }));
  const names = (query: string) => suggest(people, query).map((p) => p.name);
  it.each([
    ["", ["Cy Bolt", "Bo", "Zoé de la Cruz", "Ana K.", "Bo Smith"]], // not who can't be mentioned
    ["bo", ["Bo", "Bo Smith", "Cy Bolt"]], // names that start so first
    ["bo s", ["Bo Smith"]],
    ["BOSM", ["Bo Smith"]],
    ["zoe", ["Zoé de la Cruz"]],
    ["Zoé", ["Zoé de la Cruz"]],
    ["cruz", ["Zoé de la Cruz"]],
    ["anak", []], // written whole: nothing left to pick
    ["bosmith", []],
    ["nobody", []],
  ])("%j", (query, want) => expect(names(query)).toEqual(want));

  it("stops at eight", () => expect(suggest(Array.from({ length: 30 }, (_, i) => ({ user_id: `${i}`, name: `Ana ${i}` })), "ana")).toHaveLength(8));
});

it("knows the names mentions are read by, in any case", () => {
  expect(handles([{ user_id: "1", name: "Ana K." }, { user_id: "2", name: "🙂" }, { user_id: "3", name: "Everyone" }])).toEqual(new Set(["anak"]));
});

import { expect, test } from "vitest";

import { excerpt } from "./searching";

const marked = (text: string, q: string) =>
  excerpt(text, q)
    .map((p) => (p.hit ? `[${p.text}]` : p.text))
    .join("");

test("the words found are marked, whatever their case and accents, the last one maybe only begun", () => {
  expect(marked("Les Tomates sont mûres", "mures toma")).toBe("Les [Tomates] sont [mûres]");
  expect(marked("Les tomates sont mûres", "toma mures")).toBe("Les tomates sont [mûres]");
  expect(marked("foo-bar, foobar", '"foo-bar"')).toBe("[foo]-[bar], foobar");
  expect(marked("nothing here", "else")).toBe("nothing here");
});

test("a long message shows around the first word found", () => {
  const long = `${"before ".repeat(40)}ripe ${"after ".repeat(60)}`;
  const out = marked(long, "ripe");
  expect(out).toMatch(/^…(before )+\[ripe\] (after )+.*…$/);
  expect(out.length).toBeLessThan(215);
  expect(marked("x".repeat(500), "x")).toHaveLength(502); // one word, found whole
});

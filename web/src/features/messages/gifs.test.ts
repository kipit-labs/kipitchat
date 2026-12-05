import { describe, expect, it } from "vitest";

import { fit, gifURL, step } from "./gifs";

describe("fit", () => {
  it.each([
    [{ width: 498, height: 280 }, 300, { width: 300, height: 169 }],
    [{ width: 280, height: 498 }, 300, { width: 169, height: 300 }],
    [{ width: 200, height: 100 }, 300, { width: 200, height: 100 }],
    [{ width: 600, height: 600 }, 300, { width: 300, height: 300 }],
  ])("%o in %i", (g, max, want) => expect(fit(g, max)).toEqual(want));
});

describe("step", () => {
  // 7 items, 3 a row: 0 1 2 / 3 4 5 / 6
  it.each([
    [0, "ArrowRight", 1],
    [6, "ArrowRight", 6],
    [0, "ArrowLeft", 0],
    [1, "ArrowDown", 4],
    [5, "ArrowDown", 6],
    [4, "ArrowUp", 1],
    [1, "ArrowUp", null],
    [4, "Home", 0],
    [2, "End", 6],
    [2, "a", null],
  ])("from %i on %s", (i, key, want) => expect(step(i, key, 7, 3)).toBe(want));
});

it("names a GIF's file on the server, never the provider", () => {
  expect(gifURL("cat-dance", "md.webp")).toBe("/api/gifs/cat-dance/md.webp");
  expect(gifURL("a/../b", "sm.jpg")).toBe("/api/gifs/a%2F..%2Fb/sm.jpg");
});

import type { TFunction } from "i18next";
import { expect, test } from "vitest";

import { inWords, pictureIn, shrink } from "./pictures";

const t = ((key: string, v?: { text: string }) => (v ? `${key} ${v.text}` : key)) as TFunction;

test("a message says it has a picture, before its text", () => {
  expect(inWords(t, false, "hi")).toBe("hi");
  expect(inWords(t, true, "hi")).toBe("pictures.withText hi");
  expect(inWords(t, true, "")).toBe("pictures.picture");
});

test("a paste gives its picture, unless it is text too", () => {
  const png = new File(["x"], "a.png", { type: "image/png" });
  const data = (types: string[], ...files: File[]) => ({ types, files }) as unknown as DataTransfer;
  expect(pictureIn(data(["Files"], new File(["x"], "a.txt", { type: "text/plain" }), png))).toBe(png);
  expect(pictureIn(data(["text/plain", "Files"], png))).toBeUndefined();
  expect(pictureIn(data([]))).toBeUndefined();
});

test("only photos are made smaller", async () => {
  const gif = new File(["x"], "a.gif", { type: "image/gif" });
  expect(await shrink(gif)).toBe(gif);
});

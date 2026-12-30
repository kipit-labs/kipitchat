import type { TFunction } from "i18next";
import { expect, test } from "vitest";

import { fileIn, inWords, says, shrink } from "./pictures";

const t = ((key: string, v?: Record<string, string>) => [key, ...Object.values(v ?? {})].join(" ")) as TFunction;

test("a message says it has a picture or a file, before its text", () => {
  expect(inWords(t, false, "", "hi")).toBe("hi");
  expect(inWords(t, true, "", "hi")).toBe("pictures.withText hi");
  expect(inWords(t, true, undefined, "")).toBe("pictures.picture");
  expect(inWords(t, false, "a.pdf", "hi")).toBe("files.withText a.pdf hi");
  expect(inWords(t, false, "a.pdf", "")).toBe("files.file a.pdf");
});

test("a missed call says so", () => {
  expect(says(t, { missed_call: true }, "")).toBe("calls.missed");
});

test("a paste gives its picture, else its file, unless it is text too", () => {
  const png = new File(["x"], "a.png", { type: "image/png" });
  const data = (types: string[], ...files: File[]) => ({ types, files }) as unknown as DataTransfer;
  const txt = new File(["x"], "a.txt", { type: "text/plain" });
  expect(fileIn(data(["Files"], txt, png))).toBe(png);
  expect(fileIn(data(["Files"], txt))).toBe(txt);
  expect(fileIn(data(["text/plain", "Files"], png))).toBeUndefined();
  expect(fileIn(data([]))).toBeUndefined();
});

test("only photos are made smaller", async () => {
  const gif = new File(["x"], "a.gif", { type: "image/gif" });
  expect(await shrink(gif)).toBe(gif);
});

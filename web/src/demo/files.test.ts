import { expect, test } from "vitest";

import { memoryFiles } from "./files";

type Call = (...args: unknown[]) => void;

/** Calls fs as Go does: the answer, or the error's code. */
function client() {
  const fs = memoryFiles() as unknown as Record<string, Call> & { constants: Record<string, number> };
  const call = (name: string, ...args: unknown[]) => {
    let out: unknown;
    fs[name](...args, (err: { code: string } | null, value: unknown) => (out = err ? err.code : value));
    return out;
  };
  return { call, constants: fs.constants };
}

test("a file reads back what was written, by position and at the end", () => {
  const { call, constants: c } = client();
  call("mkdir", "/data", 0o700);
  const fd = call("open", "/data/a", c.O_CREAT | c.O_RDWR, 0o600);
  const hello = new TextEncoder().encode("hello");
  expect(call("write", fd, hello, 0, 5, null)).toBe(5);
  expect(call("write", fd, hello, 0, 5, 3)).toBe(5);
  const buf = new Uint8Array(20);
  expect(call("read", fd, buf, 0, 20, 0)).toBe(8);
  expect(new TextDecoder().decode(buf.subarray(0, 8))).toBe("helhello");
  expect(call("stat", "/data/a")).toMatchObject({ size: 8 });
});

test("what is missing, there already or not empty is refused as Node does", () => {
  const { call, constants: c } = client();
  expect(call("stat", "/no")).toBe("ENOENT");
  expect(call("open", "/no/a", c.O_CREAT, 0o600)).toBe("ENOENT");
  call("mkdir", "/d", 0o700);
  expect(call("mkdir", "/d", 0o700)).toBe("EEXIST");
  call("open", "/d/a", c.O_CREAT, 0o600);
  expect(call("open", "/d/a", c.O_CREAT | c.O_EXCL, 0o600)).toBe("EEXIST");
  expect(call("rmdir", "/d")).toBe("ENOTEMPTY");
  call("rename", "/d", "/e");
  expect(call("readdir", "/e")).toEqual(["a"]);
  call("unlink", "/e/a");
  expect(call("readdir", "/e")).toEqual([]);
});

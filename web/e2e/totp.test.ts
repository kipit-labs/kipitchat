import { expect, test } from "vitest";

import { totp } from "./totp";

// RFC 6238's SHA-1 vectors, secret "12345678901234567890", cut to 6 digits.
test.each([
  [59, "287082"],
  [1111111109, "081804"],
  [20000000000, "353130"],
])("totp at %ss", (seconds, code) => {
  expect(totp("GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", seconds * 1000)).toBe(code);
});

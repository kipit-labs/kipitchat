import { expect, test, vi } from "vitest";

import { ApiError } from "./api";
import { errorMessage } from "./errors";

// The real one reads the page's cookie.
vi.mock("@/i18n", () => ({ default: { t: (key: string) => key, exists: () => false } }));

test("a proxy's error reads as the server being down, not as its status text", () => {
  expect(errorMessage(new ApiError(503, "Service Unavailable"))).toBe("errors.network");
  expect(errorMessage(new ApiError(503, "no GIFs now", "some_new_code"))).toBe("no GIFs now");
  expect(errorMessage(new ApiError(400, "bad"))).toBe("bad");
});

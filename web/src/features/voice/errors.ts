import type { TFunction } from "i18next";

import { ApiError } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

import type { CallError, Params } from "./call";

/** The app's own reasons a call couldn't start; the rest are the server's error codes. */
const ownErrors = ["permission", "no_device", "device_lost", "unsupported"];

/** What to tell of a call, or a microphone, that failed. */
export function callError(t: TFunction, e: CallError, params?: Params) {
  if (import.meta.env.MODE === "demo" && e === "unsupported") return t("demo.noVoice");
  return ownErrors.includes(e) ? t(`voice.errors.${e}`) : errorMessage(new ApiError(0, t("errors.generic"), e, params));
}

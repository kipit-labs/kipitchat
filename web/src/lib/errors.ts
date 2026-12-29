import { accountsNamespace } from "@kipit-labs/accounts";

import i18n from "@/i18n";

import { ApiError } from "./api";

/**
 * What to tell the user about a failed request: kipitchat's translation of the API's error code, else the accounts
 * package's (the module's codes), else the API's own message. A 502 to 504 without a code is a proxy's: the server is down.
 */
export function errorMessage(err: unknown): string {
  if (!(err instanceof ApiError)) return i18n.t("errors.network");
  for (const ns of ["translation", accountsNamespace])
    if (err.code && i18n.exists(`errors.${err.code}`, { ns })) return i18n.t(`errors.${err.code}`, { ...err.params, ns });
  return err.status >= 502 && !err.code ? i18n.t("errors.network") : err.message;
}

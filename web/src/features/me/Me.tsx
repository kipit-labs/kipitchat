import { AccountPage } from "@kipit-labs/accounts";

import { Page } from "@/features/layout/Layout";

/** The account: profile and language, password, passkeys and second factors, sessions, sign-out, deletion. */
export function Me() {
  return (
    <Page>
      <AccountPage />
    </Page>
  );
}

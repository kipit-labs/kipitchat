import { AccountPage } from "@kipit-labs/accounts";
import { useTranslation } from "react-i18next";

import { Page } from "@/features/layout/Layout";

import { Notifications } from "./Notifications";

/** The account: profile and language, password, passkeys and second factors, notifications on this device, sessions,
 * sign-out, deletion, and what becomes of the communities one owns. */
export function Me() {
  const { t } = useTranslation();
  return (
    <Page>
      <AccountPage aside={<Notifications />}>
        <p className="text-sm text-muted-foreground">{t("me.owned")}</p>
      </AccountPage>
    </Page>
  );
}

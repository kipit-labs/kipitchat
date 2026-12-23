import { AccountPage } from "@kipit-labs/accounts";
import { useTranslation } from "react-i18next";
import { Section } from "@kipit-labs/kipitidy/section";
import { BlockedList } from "@kipit-labs/social";

import { useFriendsOn } from "@/lib/auth";
import { Page } from "@/features/layout/Layout";
import { MicrophonePanel } from "@/features/voice/MicrophonePanel";

import { Notifications } from "./Notifications";

/** The account: profile and language, password, passkeys and second factors, notifications and microphone on this device, sessions,
 * sign-out, deletion, and what becomes of the communities one owns. */
export function Me() {
  const { t } = useTranslation();
  const friends = useFriendsOn();
  return (
    <Page>
      <AccountPage
        aside={
          <>
            <Notifications />
            <Section title={t("microphone.title")} description={t("microphone.description")}>
              <MicrophonePanel />
            </Section>
          </>
        }
      >
        <p className="text-sm text-muted-foreground">{t("me.owned")}</p>
      </AccountPage>
      {/* With friends on, it is on their page. */}
      {!friends && <BlockedList />}
    </Page>
  );
}

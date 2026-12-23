import { AccountPage } from "@kipit-labs/accounts";
import { useTranslation } from "react-i18next";
import { Section } from "@kipit-labs/kipitidy/section";

import { Page } from "@/features/layout/Layout";
import { MicrophonePanel } from "@/features/voice/MicrophonePanel";

import { Notifications } from "./Notifications";

/** The account: profile and language, password, passkeys and second factors, notifications and microphone on this device, sessions,
 * sign-out, deletion, and what becomes of the communities one owns. */
export function Me() {
  const { t } = useTranslation();
  return (
    <Page>
      {/* shortcut: a long email wraps and a long name is cut rather than widen the page, until `@kipit-labs/accounts` does it. */}
      <div className="**:data-[slot=card-description]:wrap-anywhere [&_.grid>*]:min-w-0">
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
      </div>
    </Page>
  );
}

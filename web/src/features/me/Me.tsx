import { AccountPage } from "@kipit-labs/accounts";
import { useTranslation } from "react-i18next";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";
import { ThemeSelect } from "@kipit-labs/kipitidy/theme-select";
import { BlockedList } from "@kipit-labs/social";

import { useFriendsOn } from "@/lib/auth";
import { Page } from "@/features/layout/Layout";
import { MicrophonePanel } from "@/features/voice/MicrophonePanel";

import { Notifications } from "./Notifications";

/** The account: profile, language and theme, password, passkeys and second factors, notifications and microphone on this device, sessions,
 * sign-out, deletion, and what becomes of the communities one owns. */
export function Me() {
  const { t } = useTranslation();
  const friends = useFriendsOn();
  return (
    <Page>
      <AccountPage
        // As the accounts' Setting, which would be a second group of the same name around the choice's own.
        profile={
          <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
            <p className="text-muted-foreground">{t("theme.title")}</p>
            <ThemeSelect
              className="max-[359px]:[&_svg]:hidden" // its icons don't fit the narrowest phones
              labels={{ theme: t("theme.title"), light: t("theme.light"), dark: t("theme.dark"), system: t("theme.system") }}
            />
          </div>
        }
        aside={
          <>
            <Notifications />
            <SettingsGroup title={t("microphone.title")} description={t("microphone.description")}>
              <MicrophonePanel />
            </SettingsGroup>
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

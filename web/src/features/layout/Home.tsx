import { Hash, MessagesSquare, Users } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Tip } from "@kipit-labs/kipitidy/tooltip";

/**
 * A community's columns: its channels, the open channel, and who is in it (toggled). From lg side by side; on phones
 * the channels alone, a channel opening full screen. Empty until communities and channels come (phases 2 and 3).
 */
export function Home() {
  const { t } = useTranslation();
  const [members, setMembers] = useState(true);
  return (
    <div className="flex min-h-0 flex-1">
      <section aria-labelledby="channels-title" className="flex w-full shrink-0 flex-col lg:w-60 lg:border-r">
        <header className="flex h-12 shrink-0 items-center border-b px-4">
          <h1 id="channels-title" className="truncate font-heading font-semibold">
            {t("home.communities")}
          </h1>
        </header>
        <div className="flex-1 overflow-y-auto p-3">
          <EmptyState icon={Users} title={t("home.noCommunity")} description={t("home.noCommunityDescription")} />
        </div>
      </section>
      <section aria-labelledby="channel-title" className="hidden min-w-0 flex-1 flex-col lg:flex">
        <header className="flex h-12 shrink-0 items-center gap-2 border-b px-4">
          <Hash className="size-4 text-muted-foreground" aria-hidden />
          <h2 id="channel-title" className="flex-1 truncate font-semibold">
            {t("home.noChannel")}
          </h2>
          <Tip content={t("home.members")}>
            <Button
              size="icon-sm"
              variant="ghost"
              aria-label={t("home.members")}
              aria-controls="members"
              aria-expanded={members}
              onClick={() => setMembers(!members)}
            >
              <Users />
            </Button>
          </Tip>
        </header>
        <div className="flex flex-1 items-center justify-center p-6">
          <EmptyState icon={MessagesSquare} title={t("home.noChannel")} description={t("home.noChannelDescription")} />
        </div>
      </section>
      <aside
        id="members"
        aria-labelledby="members-title"
        className={`${members ? "lg:flex" : ""} hidden w-60 shrink-0 flex-col border-l`}
      >
        <header className="flex h-12 shrink-0 items-center border-b px-4">
          <h2 id="members-title" className="font-semibold">
            {t("home.members")}
          </h2>
        </header>
        <p className="p-4 text-sm text-muted-foreground">{t("home.noMembers")}</p>
      </aside>
    </div>
  );
}

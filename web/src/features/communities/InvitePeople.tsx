import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { Loading } from "@kipit-labs/kipitidy/loading";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";

import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";

import { communitiesApi, inviteLink, keys, linkToShare, weekInvite, type CommunityWithChannels } from "./api";

/** A link to the community ready to copy, for those who may invite: one of yours that lasts, else a new one for a week. */
export function InvitePeople({ community: c, children }: { community: CommunityWithChannels; children: ReactNode }) {
  const { t, i18n } = useTranslation();
  const me = useMe().id;
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const link = useMutation({
    meta: { error: false },
    mutationFn: async () => linkToShare(await communitiesApi.invites(c.id), me, Date.now()) ?? (await communitiesApi.createInvite(c.id, weekInvite)),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.invites(c.id) }),
  });
  const until = link.data?.expires_at && new Intl.DateTimeFormat(i18n.language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(link.data.expires_at));
  return (
    <ResponsiveSheet
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) link.mutate();
      }}
    >
      <ResponsiveSheetTrigger asChild>{children}</ResponsiveSheetTrigger>
      <ResponsiveSheetContent closeLabel={t("common.close")}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("invites.people")}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>{t("invites.peopleDescription", { name: c.name })}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        <div className="space-y-3 px-4 pb-4">
          {link.isError ? (
            <>
              <p role="alert" className="text-sm text-destructive">
                {errorMessage(link.error)}
              </p>
              <Button variant="outline" onClick={() => link.mutate()}>
                {t("common.retry")}
              </Button>
            </>
          ) : link.data ? (
            <>
              <CopyField value={inviteLink(link.data.code)} label={t("invites.copy")} onCopy={() => toast.success(t("invites.copied"))} />
              <p className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 text-xs text-muted-foreground">
                {until ? t("invites.until", { date: until }) : t("invites.forEver")}
                <Link to={`/c/${c.id}/settings?tab=invites`} onClick={() => setOpen(false)} className="rounded-sm underline underline-offset-4 outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring">
                  {t("invites.others")}
                </Link>
              </p>
            </>
          ) : (
            <Loading className="py-4" />
          )}
        </div>
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

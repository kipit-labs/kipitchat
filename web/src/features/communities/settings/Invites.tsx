import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";

import { errorMessage } from "@/lib/errors";

import { communitiesApi, inviteLink, keys, type CommunityWithChannels, type Invite } from "../api";

// How long a new invite lasts, in seconds (0: for ever), and how many people it lets in (0: no limit).
const ages = [0, 1800, 3600, 86400, 604800];
const uses = [0, 1, 5, 10, 25, 100];

/** The community's invite links, each to copy or revoke. */
export function InviteSettings({ community: c }: { community: CommunityWithChannels }) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const invites = useQuery({ queryKey: keys.invites(c.id), queryFn: () => communitiesApi.invites(c.id) });
  const refresh = () => qc.invalidateQueries({ queryKey: keys.invites(c.id) });
  const revoke = useMutation({ mutationFn: (code: string) => communitiesApi.revokeInvite(c.id, code), onSettled: refresh });
  const date = new Intl.DateTimeFormat(i18n.language, { dateStyle: "medium", timeStyle: "short" });
  const limits = (i: Invite) =>
    [
      i.max_uses ? t("invites.usesOf", { count: i.uses, max: i.max_uses }) : t("invites.uses", { count: i.uses }),
      i.expires_at ? t("invites.expires", { date: date.format(new Date(i.expires_at)) }) : t("invites.never"),
    ].join(", ");
  return (
    <SettingsGroup title={t("invites.title")} description={t("invites.description")} actions={<NewLink community={c} onMade={refresh} />}>
      {invites.data?.length ? (
        <ul aria-label={t("invites.title")} className="divide-y">
          {invites.data.map((i) => (
            <li key={i.code} className="flex flex-col gap-2 py-3 first:pt-0 last:pb-0 sm:flex-row sm:items-center">
              <div className="min-w-0 flex-1 space-y-1">
                <CopyField value={inviteLink(i.code)} label={t("invites.copy")} onCopy={() => toast.success(t("invites.copied"))} />
                <p className="text-xs text-muted-foreground">{limits(i)}</p>
              </div>
              <ConfirmDialog
                trigger={
                  <Button size="sm" variant="destructive" aria-label={t("invites.revokeOf", { link: inviteLink(i.code) })}>
                    {t("invites.revoke")}
                  </Button>
                }
                title={t("invites.revokeTitle")}
                description={t("invites.revokeDescription")}
                confirmLabel={t("invites.revoke")}
                cancelLabel={t("common.cancel")}
                onConfirm={() => revoke.mutate(i.code)}
              />
            </li>
          ))}
        </ul>
      ) : (
        invites.data && <p className="text-muted-foreground">{t("invites.none")}</p>
      )}
    </SettingsGroup>
  );
}

/** Makes an invite link with its limits. */
function NewLink({ community: c, onMade }: { community: CommunityWithChannels; onMade: () => Promise<unknown> }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [age, setAge] = useState("604800");
  const [max, setMax] = useState("0");
  const create = useMutation({
    meta: { error: false },
    mutationFn: () => communitiesApi.createInvite(c.id, { max_uses: Number(max), expires_in: Number(age) }),
    onSuccess: async () => {
      await onMade();
      setOpen(false);
    },
  });
  return (
    <ResponsiveSheet
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) create.reset();
      }}
    >
      <ResponsiveSheetTrigger asChild>
        <Button size="sm" variant="outline">
          <Plus data-icon="inline-start" />
          {t("invites.new")}
        </Button>
      </ResponsiveSheetTrigger>
      <ResponsiveSheetContent closeLabel={t("common.close")}>
        <form
          className="contents"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate();
          }}
        >
          <ResponsiveSheetHeader>
            <ResponsiveSheetTitle>{t("invites.newTitle")}</ResponsiveSheetTitle>
            <ResponsiveSheetDescription>{t("invites.newDescription")}</ResponsiveSheetDescription>
          </ResponsiveSheetHeader>
          <div className="space-y-4 px-4">
            <FloatingSelect
              label={t("invites.expiresAfter")}
              value={age}
              onValueChange={setAge}
              options={ages.map((a) => ({ value: String(a), label: t(`invites.age.${a}`) }))}
            />
            <FloatingSelect
              label={t("invites.maxUses")}
              value={max}
              onValueChange={setMax}
              options={uses.map((u) => ({ value: String(u), label: u ? String(u) : t("invites.noLimit") }))}
            />
            {create.isError && (
              <p role="alert" className="text-sm text-destructive">
                {errorMessage(create.error)}
              </p>
            )}
          </div>
          <ResponsiveSheetFooter>
            <Button type="submit" loading={create.isPending}>
              {t("invites.create")}
            </Button>
          </ResponsiveSheetFooter>
        </form>
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

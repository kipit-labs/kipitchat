import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { MoreHorizontal } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kipit-labs/kipitidy/alert-dialog";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kipit-labs/kipitidy/dropdown-menu";
import { PersonRow } from "@kipit-labs/kipitidy/person-row";
import { Section } from "@kipit-labs/kipitidy/section";

import { useMe } from "@/lib/auth";
import { pictureSrc } from "@/lib/picture";

import { communitiesApi, grantable, keys, outranks, useMembers, type CommunityWithChannels, type Member, type Role } from "../api";

/** What an admin asks to confirm before doing to a member. */
type Confirm = { action: "owner" | "kick" | "ban"; member: Member };

/**
 * The members with their roles, and what the viewer may do to each: only to those below their own role, and never give
 * a role above it. Handing the community on, kicking and banning ask first.
 */
export function MemberSettings({ community: c }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const me = useMe();
  const qc = useQueryClient();
  const [confirm, setConfirm] = useState<Confirm | null>(null);
  const members = useMembers(c.id);
  // Where the focus goes as the confirmation closes: the row's menu button when cancelled, the list when done (the row
  // or its menu goes).
  const list = useRef<HTMLUListElement>(null);
  const back = useRef<HTMLElement | null>(null);
  const ask = (next: Confirm) => {
    back.current = list.current?.querySelector<HTMLElement>(`[data-actions="${next.member.user_id}"]`) ?? null;
    setConfirm(next);
  };
  // Roles, membership and bans all show elsewhere in the community: refresh all of it.
  const refresh = () => qc.invalidateQueries({ queryKey: keys.community(c.id) });
  const act = useMutation({
    mutationFn: ({ action, member, role }: { action: "role" | "kick" | "ban"; member: Member; role?: Role }) =>
      action === "role"
        ? communitiesApi.setRole(c.id, member.user_id, role!)
        : action === "kick"
          ? communitiesApi.removeMember(c.id, member.user_id)
          : communitiesApi.ban(c.id, member.user_id),
    onSuccess: (_, { action, member, role }) => toast.success(t(`members.done.${action === "role" ? role! : action}`, { name: member.name })),
    onSettled: refresh,
  });
  const run = ({ action, member }: Confirm) =>
    act.mutate(action === "owner" ? { action: "role", member, role: "owner" } : { action, member });
  return (
    <Section title={t("home.members")}>
      <ul ref={list} tabIndex={-1} aria-label={t("home.members")} className="divide-y outline-none">
        {members.data?.map((m) => (
          <li key={m.user_id} className="py-2 first:pt-0 last:pb-0">
            <PersonRow
              person={{ id: m.user_id, name: m.name, avatarId: m.avatar_id }}
              src={pictureSrc(m.user_id, m.picture)}
              meta={m.user_id === me.id ? t("members.you") : undefined}
              action={
                <div className="flex items-center gap-2">
                  {m.role !== "member" && <Badge variant="secondary">{t(`roles.${m.role}`)}</Badge>}
                  {m.user_id !== me.id && outranks(c.role, m.role) && (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button size="icon-sm" variant="ghost" data-actions={m.user_id} aria-label={t("members.actions", { name: m.name })}>
                          <MoreHorizontal />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        {grantable(c.role)
                          .filter((r) => r !== m.role && r !== "owner")
                          .map((r) => (
                            <DropdownMenuItem key={r} onSelect={() => act.mutate({ action: "role", member: m, role: r })}>
                              {t(`members.make.${r}`)}
                            </DropdownMenuItem>
                          ))}
                        {c.role === "owner" && (
                          <DropdownMenuItem onSelect={() => ask({ action: "owner", member: m })}>
                            {t("members.make.owner")}
                          </DropdownMenuItem>
                        )}
                        <DropdownMenuSeparator />
                        <DropdownMenuItem variant="destructive" onSelect={() => ask({ action: "kick", member: m })}>
                          {t("members.kick")}
                        </DropdownMenuItem>
                        <DropdownMenuItem variant="destructive" onSelect={() => ask({ action: "ban", member: m })}>
                          {t("members.ban")}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </div>
              }
            />
          </li>
        ))}
      </ul>
      <AlertDialog open={!!confirm} onOpenChange={(open) => !open && setConfirm(null)}>
        <AlertDialogContent
          onCloseAutoFocus={(e) => {
            e.preventDefault();
            back.current?.focus();
          }}
        >
          <AlertDialogHeader>
            <AlertDialogTitle>{confirm && t(`members.confirm.${confirm.action}.title`, { name: confirm.member.name })}</AlertDialogTitle>
            <AlertDialogDescription>
              {confirm && t(`members.confirm.${confirm.action}.description`, { name: confirm.member.name })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
            <Button
              variant={confirm?.action === "owner" ? "default" : "destructive"}
              onClick={() => {
                if (confirm) run(confirm);
                back.current = list.current;
                setConfirm(null);
              }}
            >
              {confirm && t(`members.confirm.${confirm.action}.submit`)}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Section>
  );
}

/** Who is banned, and lifting a ban. */
export function BanSettings({ community: c }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const bans = useQuery({ queryKey: keys.bans(c.id), queryFn: () => communitiesApi.bans(c.id) });
  const unban = useMutation({
    mutationFn: (user: string) => communitiesApi.unban(c.id, user),
    onSettled: () => qc.invalidateQueries({ queryKey: keys.bans(c.id) }),
  });
  return (
    <Section title={t("bans.title")} description={t("bans.description")}>
      {bans.data?.length ? (
        <ul aria-label={t("bans.title")} className="divide-y">
          {bans.data.map((b) => (
            <li key={b.user_id} className="py-2 first:pt-0 last:pb-0">
              <PersonRow
                person={{ id: b.user_id, name: b.name, avatarId: b.avatar_id }}
                src={pictureSrc(b.user_id, b.picture)}
                meta={b.reason || undefined}
                action={
                  <Button size="sm" variant="outline" aria-label={t("bans.liftOf", { name: b.name })} onClick={() => unban.mutate(b.user_id)}>
                    {t("bans.lift")}
                  </Button>
                }
              />
            </li>
          ))}
        </ul>
      ) : (
        bans.data && <p className="text-sm text-muted-foreground">{t("bans.none")}</p>
      )}
    </Section>
  );
}

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Ellipsis } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kipit-labs/kipitidy/dropdown-menu";
import { PersonRow } from "@kipit-labs/kipitidy/person-row";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";

import { useMe } from "@/lib/auth";
import { pictureSrc } from "@/lib/picture";

import { communitiesApi, grantable, keys, outranks, useMembers, type CommunityWithChannels, type Member, type Role } from "../api";
import { AskFirst } from "./AskFirst";

/** What an admin asks to confirm before doing to a member. */
type Confirm = { action: "owner" | "kick" | "ban"; member: Member };

/**
 * The admins, then the members, and what the viewer may do to each: only to those below their own role, and never give a
 * role above it. Handing the community on, kicking and banning ask first.
 */
export function MemberSettings({ community: c }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const me = useMe();
  const qc = useQueryClient();
  const [confirm, setConfirm] = useState<Confirm | null>(null);
  const members = useMembers(c.id);
  const lists = useRef<HTMLDivElement>(null);
  // A new role moves the row to the other list, a new one there: its menu button gets back the focus it had.
  const moved = useRef<string>(undefined);
  useEffect(() => {
    if (moved.current && document.activeElement === document.body)
      lists.current?.querySelector<HTMLElement>(`[data-actions="${moved.current}"]`)?.focus();
    moved.current = undefined;
  }, [members.data]);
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
  const groups = [
    { title: t("members.admins"), people: members.data?.filter((m) => m.role !== "member") },
    { title: t("home.members"), people: members.data?.filter((m) => m.role === "member") },
  ];
  return (
    <div ref={lists} tabIndex={-1} role="group" aria-label={t("members.all")} className="space-y-8 outline-none">
      {groups.map(
        ({ title, people }) =>
          people && (
            <SettingsGroup key={title} title={title}>
              {people.length ? (
                <ul aria-label={title} className="divide-y">
                  {people.map((m) => (
                    <li key={m.user_id} className="py-2.5 first:pt-0 last:pb-0">
                      <PersonRow
                        person={{ id: m.user_id, name: m.user_id === me.id ? t("members.nameYou", { name: m.name }) : m.name, avatarId: m.avatar_id }}
                        src={pictureSrc(m.user_id, m.picture)}
                        meta={m.role !== "member" && t(`roles.${m.role}`)}
                        action={
                          m.user_id !== me.id &&
                          outranks(c.role, m.role) && (
                            <DropdownMenu>
                              <DropdownMenuTrigger asChild>
                                <Button size="icon-sm" variant="ghost" data-actions={m.user_id} aria-label={t("members.actions", { name: m.name })}>
                                  <Ellipsis />
                                </Button>
                              </DropdownMenuTrigger>
                              <DropdownMenuContent align="end">
                                {grantable(c.role)
                                  .filter((r) => r !== m.role && r !== "owner")
                                  .map((r) => (
                                    <DropdownMenuItem
                                      key={r}
                                      onSelect={() => {
                                        moved.current = m.user_id;
                                        act.mutate({ action: "role", member: m, role: r });
                                      }}
                                    >
                                      {t(`members.make.${r}`)}
                                    </DropdownMenuItem>
                                  ))}
                                {c.role === "owner" && (
                                  <DropdownMenuItem onSelect={() => setConfirm({ action: "owner", member: m })}>
                                    {t("members.make.owner")}
                                  </DropdownMenuItem>
                                )}
                                <DropdownMenuSeparator />
                                <DropdownMenuItem variant="destructive" onSelect={() => setConfirm({ action: "kick", member: m })}>
                                  {t("members.kick")}
                                </DropdownMenuItem>
                                <DropdownMenuItem variant="destructive" onSelect={() => setConfirm({ action: "ban", member: m })}>
                                  {t("members.ban")}
                                </DropdownMenuItem>
                              </DropdownMenuContent>
                            </DropdownMenu>
                          )
                        }
                      />
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="text-muted-foreground">{t("members.none")}</p>
              )}
            </SettingsGroup>
          ),
      )}
      <AskFirst
        open={!!confirm}
        onClose={() => setConfirm(null)}
        title={confirm ? t(`members.confirm.${confirm.action}.title`, { name: confirm.member.name }) : ""}
        description={confirm ? t(`members.confirm.${confirm.action}.description`, { name: confirm.member.name }) : ""}
        submit={confirm ? t(`members.confirm.${confirm.action}.submit`) : ""}
        destructive={confirm?.action !== "owner"}
        onConfirm={() => confirm && run(confirm)}
        lists={lists}
      />
    </div>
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
    <SettingsGroup title={t("bans.title")} description={t("bans.description")}>
      {bans.data?.length ? (
        <ul aria-label={t("bans.title")} className="divide-y">
          {bans.data.map((b) => (
            <li key={b.user_id} className="py-2.5 first:pt-0 last:pb-0">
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
        bans.data && <p className="text-muted-foreground">{t("bans.none")}</p>
      )}
    </SettingsGroup>
  );
}

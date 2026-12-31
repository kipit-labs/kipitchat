import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Ellipsis, Hash, Plus, Volume2 } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kipit-labs/kipitidy/dropdown-menu";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
} from "@kipit-labs/kipitidy/responsive-sheet";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";
import { SortableList } from "@kipit-labs/kipitidy/sortable-list";

import { useFocusBack } from "@/lib/focusBack";

import { communitiesApi, keys, useMembers, type Channel, type ChannelKind, type CommunityWithChannels } from "../api";
import { Private } from "../Community";
import { NameDialog } from "../NameDialog";
import { AskFirst } from "./AskFirst";

/** What a channel's menu opened; it keeps its channel while it closes. */
type Doing = { what: "rename" | "people" | "delete"; channel: Channel; open: boolean };

/** The community's channels, those of each kind in their order: add, rename, move and delete them, and say who is in the
 * private ones. */
export function ChannelSettings({ community: c }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [doing, setDoing] = useState<Doing>();
  const groups = useRef<HTMLDivElement>(null);
  const refresh = () => qc.invalidateQueries({ queryKey: keys.community(c.id) });
  const order = useMutation({
    mutationFn: (ids: string[]) => communitiesApi.orderChannels(c.id, ids),
    // Shown in the new order at once; the server's list replaces it once saved, or puts it back on an error.
    onMutate: (ids) =>
      qc.setQueryData<CommunityWithChannels>(keys.community(c.id), (old) =>
        old && { ...old, channels: ids.flatMap((id) => old.channels.filter((ch) => ch.id === id)) },
      ),
    onSettled: refresh,
  });
  const lists = [
    { kind: "text" as const, title: t("community.textChannels"), add: t("channels.addText"), icon: Hash },
    { kind: "voice" as const, title: t("community.voiceChannels"), add: t("channels.addVoice"), icon: Volume2 },
  ].map((l) => ({ ...l, channels: c.channels.filter((ch) => ch.kind === l.kind) }));
  const remove = useMutation({ mutationFn: communitiesApi.deleteChannel, onSettled: refresh });
  const close = () => setDoing((d) => d && { ...d, open: false });
  const opened = (what: Doing["what"]) => !!doing?.open && doing.what === what;
  const ch = doing?.channel;
  const name = ch?.name ?? "";
  return (
    <div ref={groups} tabIndex={-1} role="group" aria-label={t("community.channels")} className="space-y-8 outline-none">
      {lists.map(({ kind, title, add, icon: Icon, channels }) => (
        <SettingsGroup key={kind} title={title} actions={<AddChannel community={c} kind={kind} title={add} onAdded={refresh} />}>
          {channels.length ? (
            // A box of its own: the list brings what screen readers hear beside it, which the card would space as rows.
            <div>
              <SortableList
                items={channels}
                getId={(ch) => ch.id}
                itemLabel={(ch) => ch.name}
                onReorder={(ids) => order.mutate(lists.flatMap((l) => (l.kind === kind ? ids : l.channels.map((ch) => ch.id))))}
                label={title}
                handleLabel={(name) => t("channels.move", { name })}
                messages={{
                  instructions: t("sortable.instructions"),
                  picked: (name, position, total) => t("sortable.picked", { name, position, total }),
                  moved: (name, position, total) => t("sortable.moved", { name, position, total }),
                  dropped: (name, position, total) => t("sortable.dropped", { name, position, total }),
                  cancelled: (name) => t("sortable.cancelled", { name }),
                }}
                className="divide-y"
                itemClassName="py-2 first:pt-0 last:pb-0"
                renderItem={(ch, handle) => (
                  <div className="flex items-center gap-2">
                    {handle}
                    <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
                    <span className="min-w-0 flex-1 truncate font-medium">{ch.name}</span>
                    {ch.private && <Private />}
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button size="icon-sm" variant="ghost" aria-label={t("members.actions", { name: ch.name })}>
                          <Ellipsis />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => setDoing({ what: "rename", channel: ch, open: true })}>{t("channels.rename")}</DropdownMenuItem>
                        {ch.private && (
                          <DropdownMenuItem onSelect={() => setDoing({ what: "people", channel: ch, open: true })}>{t("channels.whoIsIn")}</DropdownMenuItem>
                        )}
                        <DropdownMenuSeparator />
                        <DropdownMenuItem variant="destructive" onSelect={() => setDoing({ what: "delete", channel: ch, open: true })}>
                          {t("common.delete")}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </div>
                )}
              />
            </div>
          ) : (
            <p className="text-muted-foreground">{t("channels.none")}</p>
          )}
        </SettingsGroup>
      ))}
      <NameDialog
        open={opened("rename")}
        onOpenChange={close}
        title={t("channels.renameTitle", { name })}
        label={t("channels.name")}
        initial={name}
        submit={t("common.save")}
        onSubmit={async (next) => {
          await communitiesApi.renameChannel(ch!.id, next);
          await refresh();
        }}
      />
      <ChannelPeople community={c} channel={ch} open={opened("people")} onClose={close} />
      <AskFirst
        open={opened("delete")}
        onClose={close}
        title={t("channels.deleteTitle", { name })}
        description={t("channels.deleteDescription")}
        submit={t("common.delete")}
        onConfirm={() => remove.mutate(ch!.id)}
        lists={groups}
      />
    </div>
  );
}

function AddChannel({ community: c, kind, title, onAdded }: { community: CommunityWithChannels; kind: ChannelKind; title: string; onAdded: () => Promise<unknown> }) {
  const { t } = useTranslation();
  const [hidden, setHidden] = useState(false);
  return (
    <NameDialog
      trigger={
        <Button size="sm" variant="outline" aria-label={title}>
          <Plus data-icon="inline-start" />
          {t("channels.add")}
        </Button>
      }
      title={title}
      label={t("channels.name")}
      submit={t("channels.add")}
      onSubmit={async (name) => {
        await communitiesApi.createChannel(c.id, kind, name, hidden);
        setHidden(false);
        await onAdded();
      }}
    >
      <CheckboxField label={t("channels.makePrivate")} description={t("channels.privateHint")} checked={hidden} onCheckedChange={setHidden} />
    </NameDialog>
  );
}

/** Who is in a private channel: the members, checked once added. Its owner and admins always are: only those added too are
 * listed, as they stay in without their role. */
function ChannelPeople({ community: c, channel, open, onClose }: { community: CommunityWithChannels; channel?: Channel; open: boolean; onClose: () => void }) {
  const { t } = useTranslation();
  const focusBack = useFocusBack(open);
  return (
    <ResponsiveSheet open={open} onOpenChange={onClose}>
      <ResponsiveSheetContent closeLabel={t("common.close")} onCloseAutoFocus={focusBack}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("channels.people", { name: channel?.name })}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>{t("channels.peopleHint")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {channel && <People community={c} channel={channel} />}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

function People({ community: c, channel }: { community: CommunityWithChannels; channel: Channel }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const everyone = useMembers(c.id).data;
  const inside = useMembers(c.id, channel).data;
  const set = useMutation({
    mutationFn: ({ user, on }: { user: string; on: boolean }) => communitiesApi.setChannelMember(channel.id, user, on),
    onSettled: () => qc.invalidateQueries({ queryKey: keys.members(c.id) }),
  });
  if (!everyone || !inside) return <Loading />;
  const added = new Set(inside.filter((m) => m.added).map((m) => m.user_id));
  const members = everyone.filter((m) => m.role === "member" || added.has(m.user_id));
  if (!members.length) return <p className="px-4 pb-4 text-sm text-muted-foreground">{t("channels.noPeople")}</p>;
  return (
    <ul className="max-h-[60dvh] space-y-3 overflow-y-auto px-4 pb-4">
      {members.map((m) => {
        // Shown as asked at once; the server's list replaces it once saved, or puts it back on an error.
        const asked = set.isPending && set.variables.user === m.user_id ? set.variables.on : undefined;
        return (
          <li key={m.user_id}>
            <CheckboxField
              label={<span className="leading-5 wrap-anywhere">{m.name}</span>}
              description={m.role !== "member" && t("channels.adminAdded")}
              checked={asked ?? added.has(m.user_id)}
              onCheckedChange={(on) => set.mutate({ user: m.user_id, on })}
            />
          </li>
        );
      })}
    </ul>
  );
}

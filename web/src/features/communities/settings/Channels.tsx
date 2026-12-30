import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Hash, Pencil, Plus, Trash2, Users, Volume2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Section } from "@kipit-labs/kipitidy/section";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";
import { SortableList } from "@kipit-labs/kipitidy/sortable-list";

import { communitiesApi, keys, useMembers, type Channel, type ChannelKind, type CommunityWithChannels } from "../api";
import { Private } from "../Community";
import { NameDialog } from "../NameDialog";

/** The community's channels, in order: add, rename, move and delete them, and say who is in the private ones. */
export function ChannelSettings({ community: c }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [kind, setKind] = useState<ChannelKind>("text");
  const [hidden, setHidden] = useState(false);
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
  // As the community lists them: a channel moves among those of its kind.
  const lists = [
    { of: "text", title: t("community.textChannels") },
    { of: "voice", title: t("community.voiceChannels") },
  ].map((l) => ({ ...l, channels: c.channels.filter((ch) => ch.kind === l.of) }));
  const remove = useMutation({ mutationFn: communitiesApi.deleteChannel, onSettled: refresh });
  return (
    <Section
      title={t("channels.title")}
      actions={
        <NameDialog
          trigger={
            <Button size="sm" variant="outline">
              <Plus data-icon="inline-start" />
              {t("channels.add")}
            </Button>
          }
          title={t("channels.addTitle")}
          label={t("channels.name")}
          submit={t("channels.add")}
          onSubmit={async (name) => {
            await communitiesApi.createChannel(c.id, kind, name, hidden);
            setHidden(false);
            await refresh();
          }}
        >
          <Segmented aria-label={t("channels.kind")} value={kind} onValueChange={(v) => v && setKind(v as ChannelKind)}>
            <SegmentedItem value="text">{t("channels.text")}</SegmentedItem>
            <SegmentedItem value="voice">{t("channels.voice")}</SegmentedItem>
          </Segmented>
          <CheckboxField label={t("channels.makePrivate")} description={t("channels.privateHint")} checked={hidden} onCheckedChange={setHidden} />
        </NameDialog>
      }
    >
      {c.channels.length ? (
        <div className="space-y-6">
          {lists.map(
            ({ of, title, channels }) =>
              channels.length > 0 && (
                <div key={of}>
                  <h2 className="text-xs font-medium text-muted-foreground uppercase">{title}</h2>
                  <SortableList
                    items={channels}
                    getId={(ch) => ch.id}
                    itemLabel={(ch) => ch.name}
                    onReorder={(ids) => order.mutate(lists.flatMap((l) => (l.of === of ? ids : l.channels.map((ch) => ch.id))))}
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
                    renderItem={(ch, handle) => {
                      const Icon = ch.kind === "voice" ? Volume2 : Hash;
                      return (
                        <div className="flex items-center gap-2 py-2">
                          {handle}
                          <Icon className="size-4 shrink-0 text-muted-foreground" aria-label={t(`channels.${ch.kind}`)} />
                          <span className="min-w-0 flex-1 truncate text-sm font-medium">{ch.name}</span>
                          {ch.private && (
                            <>
                              <Private />
                              <ChannelPeople community={c} channel={ch} />
                            </>
                          )}
                          <NameDialog
                            trigger={
                              <Button size="icon-sm" variant="ghost" aria-label={t("channels.rename", { name: ch.name })}>
                                <Pencil />
                              </Button>
                            }
                            title={t("channels.renameTitle", { name: ch.name })}
                            label={t("channels.name")}
                            initial={ch.name}
                            submit={t("common.save")}
                            onSubmit={async (name) => {
                              await communitiesApi.renameChannel(ch.id, name);
                              await refresh();
                            }}
                          />
                          <ConfirmDialog
                            trigger={
                              <Button size="icon-sm" variant="ghost" aria-label={t("channels.delete", { name: ch.name })}>
                                <Trash2 />
                              </Button>
                            }
                            title={t("channels.deleteTitle", { name: ch.name })}
                            description={t("channels.deleteDescription")}
                            confirmLabel={t("common.delete")}
                            cancelLabel={t("common.cancel")}
                            onConfirm={() => remove.mutate(ch.id)}
                          />
                        </div>
                      );
                    }}
                  />
                </div>
              ),
          )}
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">{t("channels.none")}</p>
      )}
    </Section>
  );
}

/** Who is in a private channel: the members, checked once added. Its owner and admins always are: only those added too are
 * listed, as they stay in without their role. */
function ChannelPeople({ community: c, channel }: { community: CommunityWithChannels; channel: Channel }) {
  const { t } = useTranslation();
  const label = t("channels.people", { name: channel.name });
  return (
    <ResponsiveSheet>
      <ResponsiveSheetTrigger asChild>
        <Button size="icon-sm" variant="ghost" aria-label={label}>
          <Users />
        </Button>
      </ResponsiveSheetTrigger>
      <ResponsiveSheetContent closeLabel={t("common.close")}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{label}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>{t("channels.peopleHint")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        <People community={c} channel={channel} />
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

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Hash, Pencil, Plus, Trash2, Volume2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { Section } from "@kipit-labs/kipitidy/section";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";
import { SortableList } from "@kipit-labs/kipitidy/sortable-list";

import { communitiesApi, keys, type ChannelKind, type CommunityWithChannels } from "../api";
import { NameDialog } from "../NameDialog";

/** The community's channels, in order: add, rename, move and delete them. */
export function ChannelSettings({ community: c }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [kind, setKind] = useState<ChannelKind>("text");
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
            await communitiesApi.createChannel(c.id, kind, name);
            await refresh();
          }}
        >
          <Segmented aria-label={t("channels.kind")} value={kind} onValueChange={(v) => v && setKind(v as ChannelKind)}>
            <SegmentedItem value="text">{t("channels.text")}</SegmentedItem>
            <SegmentedItem value="voice">{t("channels.voice")}</SegmentedItem>
          </Segmented>
        </NameDialog>
      }
    >
      {c.channels.length ? (
        <SortableList
          items={c.channels}
          getId={(ch) => ch.id}
          itemLabel={(ch) => ch.name}
          onReorder={(ids) => order.mutate(ids)}
          label={t("channels.title")}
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
      ) : (
        <p className="text-sm text-muted-foreground">{t("channels.none")}</p>
      )}
    </Section>
  );
}

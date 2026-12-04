import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, Hash, Pencil, Plus, Trash2, Volume2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { Section } from "@kipit-labs/kipitidy/section";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";

import { communitiesApi, keys, move, type ChannelKind, type CommunityWithChannels } from "../api";
import { NameDialog } from "../NameDialog";

/** The community's channels, in order: add, rename, move and delete them. */
export function ChannelSettings({ community: c }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [kind, setKind] = useState<ChannelKind>("text");
  const refresh = () => qc.invalidateQueries({ queryKey: keys.community(c.id) });
  const order = useMutation({ mutationFn: (ids: string[]) => communitiesApi.orderChannels(c.id, ids), onSettled: refresh });
  const remove = useMutation({ mutationFn: communitiesApi.deleteChannel, onSettled: refresh });
  const ids = c.channels.map((ch) => ch.id);
  // The channel last moved, and which way: its buttons disable while it moves, then the focus goes back to the same
  // button, or to the other one at an end of the list.
  const list = useRef<HTMLUListElement>(null);
  const moved = useRef<{ id: string; up: boolean } | null>(null);
  useEffect(() => {
    const m = moved.current;
    if (!m || order.isPending) return;
    moved.current = null;
    const [up, down] = list.current?.querySelectorAll<HTMLButtonElement>(`[data-move="${m.id}"]`) ?? [];
    const [same, other] = m.up ? [up, down] : [down, up];
    (same && !same.disabled ? same : other)?.focus();
  }, [order.isPending, c.channels]);
  const moveTo = (i: number, up: boolean) => {
    moved.current = { id: ids[i], up };
    order.mutate(move(ids, i, up ? i - 1 : i + 1));
  };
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
        <ul ref={list} aria-label={t("channels.title")} className="divide-y">
          {c.channels.map((ch, i) => {
            const Icon = ch.kind === "voice" ? Volume2 : Hash;
            return (
              <li key={ch.id} className="flex items-center gap-2 py-2 first:pt-0 last:pb-0">
                <Icon className="size-4 shrink-0 text-muted-foreground" aria-label={t(`channels.${ch.kind}`)} />
                <span className="min-w-0 flex-1 truncate text-sm font-medium">{ch.name}</span>
                <Button
                  size="icon-sm"
                  variant="ghost"
                  aria-label={t("channels.moveUp", { name: ch.name })}
                  data-move={ch.id}
                  disabled={i === 0 || order.isPending}
                  onClick={() => moveTo(i, true)}
                >
                  <ArrowUp />
                </Button>
                <Button
                  size="icon-sm"
                  variant="ghost"
                  aria-label={t("channels.moveDown", { name: ch.name })}
                  data-move={ch.id}
                  disabled={i === ids.length - 1 || order.isPending}
                  onClick={() => moveTo(i, false)}
                >
                  <ArrowDown />
                </Button>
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
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="text-sm text-muted-foreground">{t("channels.none")}</p>
      )}
    </Section>
  );
}

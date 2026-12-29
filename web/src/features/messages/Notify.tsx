import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Bell, BellOff, BellRing } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@kipit-labs/kipitidy/dropdown-menu";
import { Tip } from "@kipit-labs/kipitidy/tooltip";

import { communitiesApi, keys, type Channel, type Community, type CommunityWithChannels } from "@/features/communities/api";

import { unreadsApi, unreadsKey, useUnreads, type NotifyLevel, type Unread } from "./unreads";

const icons = { all: BellRing, mentions: Bell, none: BellOff };

/** A bell opening the levels to choose from, value checked; its icon shows the level in effect. */
function NotifyMenu({
  label,
  value,
  effective,
  options,
  onChange,
}: {
  label: string;
  value: string;
  effective: NotifyLevel;
  options: { value: string; label: string }[];
  onChange: (v: string) => void;
}) {
  const { t } = useTranslation();
  const Icon = icons[effective];
  return (
    <DropdownMenu>
      <Tip content={label}>
        <DropdownMenuTrigger asChild>
          <Button size="icon-sm" variant="ghost" aria-label={label}>
            <Icon />
          </Button>
        </DropdownMenuTrigger>
      </Tip>
      <DropdownMenuContent align="end" className="min-w-60">
        <DropdownMenuLabel>{t("notify.title")}</DropdownMenuLabel>
        <DropdownMenuRadioGroup value={value} onValueChange={onChange}>
          {options.map((o) => (
            <DropdownMenuRadioItem key={o.value} value={o.value}>
              {o.label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

const levels: NotifyLevel[] = ["all", "mentions", "none"];

/** What pushes to you from the community: its channels follow it unless they have their own level. */
export function CommunityNotify({ community }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const level = community.notify ?? "mentions";
  const set = useMutation({
    meta: { error: t("notify.failed") },
    mutationFn: (l: NotifyLevel) => communitiesApi.notify(community.id, l),
    onSuccess: (_, l) => {
      qc.setQueryData<CommunityWithChannels>(keys.community(community.id), (c) => c && { ...c, notify: l });
      // The list too, which the sounds go by.
      qc.setQueryData<Community[]>(keys.communities, (list) => list?.map((c) => (c.id === community.id ? { ...c, notify: l } : c)));
    },
  });
  return (
    <NotifyMenu
      label={t("notify.community", { name: community.name })}
      value={level}
      effective={level}
      options={levels.map((l) => ({ value: l, label: t(`notify.${l}`) }))}
      onChange={(v) => set.mutate(v as NotifyLevel)}
    />
  );
}

/** Your own level for a channel, "" for none, and how to set it. */
function useChannelLevel(channel: string) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const own = useUnreads().data?.find((u) => u.channel_id === channel)?.notify ?? "";
  const set = useMutation({
    meta: { error: t("notify.failed") },
    mutationFn: (l: NotifyLevel | "") => unreadsApi.notify(channel, l),
    onSuccess: (_, l) => qc.setQueryData<Unread[]>(unreadsKey, (list) => list?.map((u) => (u.channel_id === channel ? { ...u, notify: l } : u))),
  });
  return [own, set.mutate] as const;
}

/** What pushes to you from a private conversation with name: every message, unless you chose nothing. */
export function DirectNotify({ channel, name }: { channel: string; name: string }) {
  const { t } = useTranslation();
  const [own, set] = useChannelLevel(channel);
  const level = own === "none" ? "none" : "all";
  return (
    <NotifyMenu
      label={t("notify.community", { name })}
      value={level}
      effective={level}
      options={(["all", "none"] as const).map((l) => ({ value: l, label: t(`notify.${l}`) }))}
      onChange={(v) => set(v as NotifyLevel)}
    />
  );
}

/** What pushes to you from a text channel: its own level, or the community's. */
export function ChannelNotify({ community, channel }: { community: CommunityWithChannels; channel: Channel }) {
  const { t } = useTranslation();
  const [own, set] = useChannelLevel(channel.id);
  const inherited = community.notify ?? "mentions";
  return (
    <NotifyMenu
      label={t("notify.channel", { name: channel.name })}
      value={own}
      effective={own || inherited}
      options={[
        { value: "", label: t("notify.default", { level: t(`notify.${inherited}`) }) },
        ...levels.map((l) => ({ value: l, label: t(`notify.${l}`) })),
      ]}
      onChange={(v) => set(v as NotifyLevel | "")}
    />
  );
}

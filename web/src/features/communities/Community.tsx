import { useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Hash, Lock, MessagesSquare, SearchX, ServerCrash, Settings, UserPlus, Users, Volume2 } from "lucide-react";
import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type ComponentProps, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, NavLink, useLocation, useParams } from "react-router";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { PersonRow } from "@kipit-labs/kipitidy/person-row";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
} from "@kipit-labs/kipitidy/responsive-sheet";
import { Tip } from "@kipit-labs/kipitidy/tooltip";

import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { pictureSrc } from "@/lib/picture";
import { PersonCards } from "@/features/friends/PersonCard";
import { usePersonCard } from "@/features/friends/usePersonCard";
import { TextChannel } from "@/features/messages/Channel";
import { SearchMessages } from "@/features/messages/Search";
import { ChannelNotify, CommunityNotify } from "@/features/messages/Notify";
import { unreadStatus, useUnreads } from "@/features/messages/unreads";
import { VoiceBar, VoiceChannel, VoiceChannelButton, VoicePeople } from "@/features/voice/Voice";

import { isGone, keys, manages, useCommunity, useMembers, type Channel, type CommunityWithChannels, type Member } from "./api";
import { CommunityLoading } from "./CommunityLoading";
import { InvitePeople } from "./InvitePeople";
import { channelToOpen, keepChannel, type Opened } from "./lastChannel";

const channelLink =
  "flex h-8 items-center gap-2 rounded-md px-2 text-sm hover:bg-accent hover:text-foreground aria-[current=page]:bg-accent aria-[current=page]:font-medium aria-[current=page]:text-foreground";

/** Whether the screen is as wide as pixels, or wider. */
function useFrom(pixels: number) {
  const query = `(min-width: ${pixels}px)`;
  return useSyncExternalStore(
    (onChange) => {
      const m = matchMedia(query);
      m.addEventListener("change", onChange);
      return () => m.removeEventListener("change", onChange);
    },
    () => matchMedia(query).matches,
  );
}

/** What shows in place of a community that has nothing loaded, or is gone; name is its own when it was open. */
export function CommunityFailed({ error, name, retry }: { error: Error; name?: string; retry: () => void }) {
  const { t } = useTranslation();
  if (isGone(error)) return <CommunityGone name={name} />;
  return (
    <div className="flex flex-1 flex-col items-center justify-center p-6">
      <h1 className="sr-only">{t("community.failed")}</h1>
      <EmptyState
        icon={ServerCrash}
        title={t("community.failed")}
        description={errorMessage(error)}
        action={
          <Button variant="outline" onClick={retry}>
            {t("common.retry")}
          </Button>
        }
      />
    </div>
  );
}

/**
 * What a community the user can't see shows: not found, whatever the reason (never in it, kicked, banned, deleted), or,
 * open until then (name), that they aren't in it any more. Their list of communities is refreshed, so the rail drops it.
 */
function CommunityGone({ name }: { name?: string }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  useEffect(() => {
    void qc.invalidateQueries({ queryKey: keys.communities });
  }, [qc]);
  const title = name ? t("community.removed", { name }) : t("community.notFound");
  return (
    <div className="flex flex-1 flex-col items-center justify-center p-6">
      <h1 className="sr-only">{title}</h1>
      <EmptyState
        icon={SearchX}
        title={title}
        description={t(name ? "community.removedDescription" : "community.notFoundDescription")}
        action={
          <Button asChild variant="outline">
            <Link to="/">{t("nav.home")}</Link>
          </Button>
        }
      />
    </div>
  );
}

/**
 * A community's columns: its channels and the open channel, side by side from md, and its members (toggled), beside them
 * from lg and in a sheet before. On phones the channels alone, a channel opening full screen with its way back, the members in a sheet.
 */
export function Community() {
  const { t } = useTranslation();
  const { community: id = "", channel: asked } = useParams();
  const me = useMe().id;
  const q = useCommunity(id);
  const [members, setMembers] = useState(true);
  const [sheet, setSheet] = useState(false);
  const wide = useFrom(1024); // the members a column rather than a sheet
  const split = useFrom(768); // a channel always open
  const toggle = useRef<HTMLButtonElement>(null);
  // From md, opened without a channel, it opens one. That one gone since (the list was an old one), it opens another; an
  // address someone followed stays, and shows no channel.
  const opened = (useLocation().state as Opened | null)?.opened;
  const found = q.data?.channels.find((c) => c.id === asked);
  const other = split && q.data && (!asked || (opened && !found)) ? channelToOpen(me, id, q.data.channels) : undefined;
  const channel = other ?? found;
  const channelId = channel?.id ?? asked;
  const last = channel?.id;
  useEffect(() => {
    if (last) keepChannel(me, id, last);
  }, [me, id, last]);
  const name = q.data?.name;
  usePageTitle(name && `${channel ? `${channel.name} · ` : ""}${name}`);

  if (q.isPending) return <CommunityLoading channel={!!asked} />;
  if (q.isLoadingError || isGone(q.error)) return <CommunityFailed error={q.error!} name={name} retry={() => void q.refetch()} />;
  const c = q.data;
  return (
    <CommunityCards id={c.id}>
      <div className="flex min-h-0 flex-1">
        {/* Replaced: Back leaves the community rather than coming through here again. */}
        {other && <Navigate to={`/c/${c.id}/${other.id}`} state={{ opened: true }} replace />}
        <section
          aria-labelledby="community-title"
          className={`${channelId ? "hidden md:flex" : "flex"} w-full shrink-0 flex-col md:w-60 md:border-r`}
        >
          <header className="flex h-12 shrink-0 items-center gap-1 border-b pr-2 pl-4">
            <h1 id="community-title" className="flex-1 truncate font-heading font-semibold">
              {c.name}
            </h1>
            {manages(c.role) && (
              <InvitePeople community={c}>
                <InviteButton />
              </InvitePeople>
            )}
            <CommunityNotify community={c} />
            <Tip content={t("community.settings")}>
              <Button asChild size="icon-sm" variant="ghost">
                <Link to={`/c/${c.id}/settings`} aria-label={t("community.settings")}>
                  <Settings />
                </Link>
              </Button>
            </Tip>
          </header>
          <nav aria-label={t("community.channels")} className="flex-1 space-y-4 overflow-y-auto p-2">
            <Channels title={t("community.textChannels")} community={c} kind="text" />
            <Channels title={t("community.voiceChannels")} community={c} kind="voice" />
          </nav>
          <VoiceBar />
        </section>
        <section aria-labelledby="channel-title" className={`${channelId ? "flex" : "hidden md:flex"} min-w-0 flex-1 flex-col`}>
          <VoiceBar strip />
          <header className="flex h-12 shrink-0 items-center gap-2 border-b px-2 md:px-4">
            <Button asChild size="icon-sm" variant="ghost" className="md:hidden">
              <Link to={`/c/${c.id}`} aria-label={t("community.backToChannels")}>
                <ArrowLeft />
              </Link>
            </Button>
            {channel && <ChannelIcon channel={channel} />}
            <h2 id="channel-title" className="flex-1 truncate font-semibold">
              {channel?.name ?? t(asked ? "channels.notFound" : "home.noChannel")}
            </h2>
            {channel?.private && <Private />}
            <SearchMessages key={c.id} room={c.id} name={c.name} path={(ch) => `/c/${c.id}/${ch}`} channel={(id) => c.channels.find((ch) => ch.id === id)?.name} />
            {channel?.kind === "text" && <ChannelNotify community={c} channel={channel} />}
            <Tip content={t("home.members")}>
              <Button
                ref={toggle}
                size="icon-sm"
                variant="ghost"
                aria-label={t("home.members")}
                aria-controls={wide ? "members" : sheet ? "members-sheet" : undefined}
                aria-expanded={wide ? members : sheet}
                aria-haspopup={wide ? undefined : "dialog"}
                onClick={() => (wide ? setMembers(!members) : setSheet(true))}
              >
                <Users />
              </Button>
            </Tip>
          </header>
          {channel?.kind === "text" ? (
            <CommunityText key={channel.id} community={c} channel={channel} />
          ) : channel ? (
            <VoiceChannel key={channel.id} community={c} channel={channel} />
          ) : (
            <div className="flex flex-1 items-center justify-center p-6">
              {asked ? (
                <EmptyState
                  icon={SearchX}
                  title={t("channels.notFound")}
                  description={t("channels.notFoundDescription")}
                  action={
                    <Button asChild variant="outline" className="max-w-full">
                      <Link to={`/c/${c.id}`}>
                        <span className="truncate">{t("community.open", { name: c.name })}</span>
                      </Link>
                    </Button>
                  }
                />
              ) : (
                <EmptyState icon={MessagesSquare} title={t("home.noChannel")} description={t("home.noChannelDescription")} />
              )}
            </div>
          )}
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
          <div className="flex-1 overflow-y-auto p-3">
            <MemberList id={c.id} channel={channel} />
          </div>
        </aside>
        <ResponsiveSheet open={sheet} onOpenChange={setSheet}>
          <ResponsiveSheetContent
            id="members-sheet"
            onCloseAutoFocus={(e) => {
              // Back to the button, which a tap doesn't focus (Safari).
              e.preventDefault();
              toggle.current?.focus();
            }}
          >
            <ResponsiveSheetHeader>
              <ResponsiveSheetTitle>{t("home.members")}</ResponsiveSheetTitle>
            </ResponsiveSheetHeader>
            <div className="px-4 pb-4">
              <MemberList id={c.id} channel={channel} />
            </div>
          </ResponsiveSheetContent>
        </ResponsiveSheet>
      </div>
    </CommunityCards>
  );
}

/** The cards of the community's members, with their roles. */
function CommunityCards({ id, children }: { id: string; children: ReactNode }) {
  const members = useMembers(id).data;
  const people = useMemo(() => members?.map((m) => ({ id: m.user_id, name: m.name, picture: m.picture, role: m.role })), [members]);
  return <PersonCards people={people}>{children}</PersonCards>;
}

function InviteButton(props: ComponentProps<"button">) {
  const { t } = useTranslation();
  return (
    <Tip content={t("invites.people")}>
      <Button size="icon-sm" variant="ghost" aria-label={t("invites.people")} {...props}>
        <UserPlus />
      </Button>
    </Tip>
  );
}

/** A text channel of the community's, where admins delete anyone's messages and mention everyone. */
function CommunityText({ community, channel }: { community: CommunityWithChannels; channel: Channel }) {
  const { t } = useTranslation();
  const members = useMembers(community.id).data;
  const people = useMembers(community.id, channel).data; // fewer in a private channel
  return (
    <TextChannel
      id={channel.id}
      labels={{
        list: t("messages.list", { channel: channel.name }),
        empty: t("messages.emptyDescription", { channel: channel.name }),
        composer: t("messages.composer", { channel: channel.name }),
      }}
      whenEmpty={
        manages(community.role) &&
        members?.length === 1 && (
          <InvitePeople community={community}>
            <Button>{t("invites.people")}</Button>
          </InvitePeople>
        )
      }
      mayDelete={manages(community.role)}
      everyone={(author) => manages(members?.find((m) => m.user_id === author)?.role)}
      people={people}
    />
  );
}

function ChannelIcon({ channel }: { channel: Channel }) {
  const Icon = channel.kind === "voice" ? Volume2 : Hash;
  return <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />;
}

/** Says a channel is private. */
export function Private() {
  const { t } = useTranslation();
  return <Lock role="img" className="size-3.5 shrink-0 text-muted-foreground" aria-label={t("channels.private")} />;
}

/** The community's channels of one kind, under their heading, the unread ones bold with their mentions; nothing when
 * there are none. */
function Channels({ title, community, kind }: { title: string; community: CommunityWithChannels; kind: Channel["kind"] }) {
  const { t } = useTranslation();
  const unreads = useUnreads().data;
  const channels = community.channels.filter((c) => c.kind === kind);
  if (!channels.length) return null;
  const headingId = `channels-${kind}`;
  return (
    <div>
      <h2 id={headingId} className="px-2 pb-1 text-xs font-medium text-muted-foreground uppercase">
        {title}
      </h2>
      <ul aria-labelledby={headingId}>
        {channels.map((ch) => {
          const u = unreads?.find((x) => x.channel_id === ch.id);
          const status = u ? unreadStatus(t, u) : "";
          if (kind === "voice")
            return (
              <li key={ch.id}>
                <VoiceChannelButton community={community.id} channel={ch} className={`${channelLink} text-muted-foreground`}>
                  <ChannelIcon channel={ch} />
                  <span className="flex-1 truncate">{ch.name}</span>
                  {ch.private && <Private />}
                </VoiceChannelButton>
                <VoicePeople community={community.id} channel={ch} />
              </li>
            );
          return (
            <li key={ch.id}>
              <NavLink
                to={`/c/${community.id}/${ch.id}`}
                aria-label={status ? [ch.name, ch.private && t("channels.private"), status].filter(Boolean).join(", ") : undefined}
                className={`${channelLink} ${u?.unread ? "font-semibold text-foreground" : "text-muted-foreground"}`}
              >
                <ChannelIcon channel={ch} />
                <span className="flex-1 truncate">{ch.name}</span>
                {ch.private && <Private />}
                {!!u?.mentions && (
                  <Badge aria-hidden className="h-5 min-w-5 px-1 tabular-nums">
                    {u.mentions > 99 ? "99+" : u.mentions}
                  </Badge>
                )}
              </NavLink>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/** Opens the member's card; not yours. */
function MemberButton({ member: m, children }: { member: Member; children: ReactNode }) {
  const card = usePersonCard().of({ id: m.user_id, name: m.name, picture: m.picture });
  if (!card) return children;
  return (
    <button
      type="button"
      aria-haspopup="dialog"
      onClick={(e) => card(e.currentTarget)}
      className="block w-full rounded-md text-left outline-none hover:bg-accent focus-visible:ring-3 focus-visible:ring-ring/50"
    >
      {children}
    </button>
  );
}

/** Who is in the community, or in the private channel open, the owner and admins first, with their role. */
function MemberList({ id, channel }: { id: string; channel?: Channel }) {
  const { t } = useTranslation();
  const q = useMembers(id, channel);
  if (q.isLoadingError) return <p className="text-sm text-muted-foreground">{errorMessage(q.error)}</p>;
  if (!q.data) return <Loading />;
  return (
    <ul aria-label={t("home.members")} className="space-y-3">
      {q.data.map((m) => (
        <li key={m.user_id}>
          <MemberButton member={m}>
            <PersonRow
              person={{ id: m.user_id, name: m.name }}
              src={pictureSrc(m.user_id, m.picture)}
              action={m.role !== "member" && <Badge variant="secondary">{t(`roles.${m.role}`)}</Badge>}
            />
          </MemberButton>
        </li>
      ))}
    </ul>
  );
}

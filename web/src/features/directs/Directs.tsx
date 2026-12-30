import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, MessagesSquare, SearchX, Sprout, UserPlus } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, NavLink, useParams } from "react-router";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { InstallCard } from "@kipit-labs/kipitidy/install-card";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { BlockButton, useNotJoined } from "@kipit-labs/social";

import { useFriendsOn } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { pictureSrc } from "@/lib/picture";
import { useCommunities } from "@/features/communities/api";
import { CreateCommunity } from "@/features/communities/Rail";
import { FriendsLink } from "@/features/friends/Friends";
import { friendPath } from "@/features/friends/link";
import { PersonCards } from "@/features/friends/PersonCard";
import { TextChannel } from "@/features/messages/Channel";
import { useBlocked } from "@/features/messages/blocked";
import { SearchMessages } from "@/features/messages/Search";
import { DirectNotify } from "@/features/messages/Notify";
import { unreadStatus, unreadsKey, useUnreads } from "@/features/messages/unreads";
import { CallButton, DirectCall } from "@/features/voice/DirectCall";
import { VoiceBar } from "@/features/voice/Voice";

import { directsApi, directsKey, directWith, useDirects, type Direct } from "./api";

/**
 * Home: your private conversations and friends, the open conversation beside them from md. On phones the list alone, a
 * conversation opening full screen with its way back.
 */
export function Directs() {
  const { t } = useTranslation();
  const { channel, person } = useParams();
  const q = useDirects();
  const open = q.data?.find((d) => d.channel_id === channel && channel);
  const name = open && (open.name || t("messages.deletedUser"));
  usePageTitle(name ?? "");
  // Neither a friend nor a community yet: how to start, over the list on phones, beside it from md.
  const fresh = useCommunities().data?.length === 0 && q.data?.length === 0;

  const aside = !!(channel || person);
  return (
    <div className="flex min-h-0 flex-1">
      <section aria-labelledby="directs-title" className={`${aside ? "hidden md:flex" : "flex"} w-full shrink-0 flex-col md:w-60 md:border-r`}>
        <header className="flex h-12 shrink-0 items-center border-b px-4">
          <h1 id="directs-title" className="truncate font-heading font-semibold">
            {t("directs.title")}
          </h1>
        </header>
        <div className="flex flex-1 flex-col gap-2 overflow-y-auto p-3">
          <InstallCard
            title={t("install.title")}
            description={t("install.description")}
            iosDescription={t("install.ios")}
            installLabel={t("install.install")}
            failedLabel={t("errors.generic")}
            dismissLabel={t("install.dismiss")}
            className="mb-3 p-3"
          />
          <FriendsLink />
          {q.isPending ? (
            <Loading />
          ) : q.isLoadingError ? (
            <p className="text-sm text-muted-foreground">{errorMessage(q.error)}</p>
          ) : q.data.length ? (
            <List directs={q.data} />
          ) : fresh ? (
            <Start className="md:hidden" />
          ) : (
            <NoFriend />
          )}
        </div>
        <VoiceBar />
      </section>
      <section aria-labelledby="channel-title" className={`${aside ? "flex" : "hidden md:flex"} min-w-0 flex-1 flex-col`}>
        <VoiceBar strip />
        {person ? (
          <Open key={person} person={person} />
        ) : open ? (
          <Conversation key={open.channel_id} direct={open} name={name!} />
        ) : (
          <Nothing gone={!!channel} loading={!!channel && q.isPending} fresh={fresh} />
        )}
      </section>
    </div>
  );
}

/** The conversations and friends, the unread ones bold with how many messages wait. */
function List({ directs }: { directs: Direct[] }) {
  const { t } = useTranslation();
  const unreads = useUnreads().data;
  const notJoined = useNotJoined();
  return (
    <ul aria-labelledby="directs-title" className="space-y-1">
      {directs.map((d) => {
        const u = unreads?.find((x) => d.channel_id && x.channel_id === d.channel_id);
        const status = u ? unreadStatus(t, u, true) : "";
        const name = d.name || t("messages.deletedUser");
        const away = d.user_id && notJoined({ id: d.user_id, name, joined: d.joined });
        return (
          <li key={d.channel_id || d.user_id}>
            <NavLink
              to={d.channel_id ? `/d/${d.channel_id}` : directWith(d.user_id)}
              aria-label={[name, away, status].filter(Boolean).join(", ")}
              className={`flex min-h-10 items-center gap-3 rounded-md px-2 py-1 text-sm hover:bg-accent/50 aria-[current=page]:bg-accent ${u?.unread ? "font-semibold" : "font-medium"}`}
            >
              <PersonAvatar person={{ id: d.user_id || "deleted", name, avatarId: d.avatar_id }} src={pictureSrc(d.user_id, d.picture)} aria-hidden className="size-8" />
              <span className="min-w-0 flex-1">
                <span className="block truncate">{name}</span>
                {away && <span className="block truncate text-xs font-normal text-muted-foreground in-aria-[current=page]:text-foreground">{away}</span>}
              </span>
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
  );
}

/** How to start, with no friend and no community: an invite link, a community of one's own, a friend. */
function Start({ className }: { className?: string }) {
  const { t } = useTranslation();
  const friends = useFriendsOn();
  return (
    <EmptyState
      className={className}
      icon={Sprout}
      title={t("start.title")}
      description={t(friends ? "start.description" : "start.descriptionNoFriends")}
      action={
        <div className="flex flex-wrap justify-center gap-2">
          <CreateCommunity trigger={<Button>{t("communities.create")}</Button>} />
          {friends && (
            <Button asChild variant="outline">
              <Link to="/friends">{t("friends.addTitle")}</Link>
            </Button>
          )}
        </div>
      }
    />
  );
}

/** No one to write to: the way to a friend, or, without kipitid, to a community. */
function NoFriend() {
  const { t } = useTranslation();
  return useFriendsOn() ? (
    <EmptyState
      icon={UserPlus}
      title={t("directs.none")}
      description={t("directs.noneDescription")}
      action={
        <Button asChild>
          <Link to="/friends">{t("friends.addTitle")}</Link>
        </Button>
      }
    />
  ) : (
    <EmptyState
      icon={MessagesSquare}
      title={t("directs.off")}
      description={t("directs.offDescription")}
      action={<CreateCommunity trigger={<Button>{t("communities.create")}</Button>} />}
    />
  );
}

/** Opens the conversation with person, then shows it; someone who isn't a friend shows on the friends page instead. */
function Open({ person }: { person: string }) {
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["direct", person],
    queryFn: async () => {
      const d = await directsApi.open(person);
      // A list on its way may be from before the conversation.
      await qc.cancelQueries({ queryKey: directsKey });
      await Promise.all([qc.invalidateQueries({ queryKey: directsKey }), qc.invalidateQueries({ queryKey: unreadsKey })]);
      return d;
    },
    gcTime: 0,
  });
  if (q.isError) return <Navigate to={friendPath(person)} replace />;
  if (q.data) return <Navigate to={`/d/${q.data.channel_id}`} replace />;
  return <Loading className="flex-1 items-center" />;
}

function Back() {
  const { t } = useTranslation();
  return (
    <Button asChild size="icon-sm" variant="ghost" className="md:hidden">
      <Link to="/" aria-label={t("directs.back")}>
        <ArrowLeft />
      </Link>
    </Button>
  );
}

/** A conversation: its call when there is one, its messages, and where to write while you are friends, or why not, with
 * Unblock when you blocked them. */
function Conversation({ direct, name }: { direct: Direct; name: string }) {
  const { t } = useTranslation();
  const blocked = useBlocked().has(direct.user_id);
  let closed: ReactNode;
  if (blocked)
    closed = (
      <span className="flex flex-wrap items-center justify-center gap-x-3 gap-y-2">
        <span className="min-w-0 [overflow-wrap:anywhere]">{t("directs.blocked", { name })}</span>
        <span className="text-foreground">
          <BlockButton person={{ id: direct.user_id, name }} relation="blocked" />
        </span>
      </span>
    );
  else if (!direct.friends) closed = t(direct.user_id ? "directs.notFriends" : "directs.deleted", { name });
  return (
    <>
      <header className="flex h-12 shrink-0 items-center gap-2 border-b px-2 md:px-4">
        <Back />
        <PersonAvatar person={{ id: direct.user_id || "deleted", name, avatarId: direct.avatar_id }} src={pictureSrc(direct.user_id, direct.picture)} aria-hidden className="size-6" />
        <h2 id="channel-title" className="flex-1 truncate font-semibold">
          {name}
        </h2>
        {direct.friends && direct.joined && <CallButton channel={direct.channel_id} name={name} />}
        <SearchMessages room={direct.channel_id} name={name} path={(ch) => `/d/${ch}`} />
        {direct.friends && <DirectNotify channel={direct.channel_id} name={name} />}
      </header>
      <DirectCall channel={direct.channel_id} name={name} user={direct.user_id || "deleted"} picture={direct.picture} avatarId={direct.avatar_id} />
      <PersonCards>
        <TextChannel
          id={direct.channel_id}
          labels={{
            list: t("directs.list", { name }),
            empty: t("directs.emptyDescription", { name }),
            composer: t("directs.composer", { name }),
          }}
          closed={closed}
        />
      </PersonCards>
    </>
  );
}

/** No conversation open, or one that isn't yours or is gone; how to start for who has nothing yet (fresh). */
function Nothing({ gone, loading, fresh }: { gone: boolean; loading: boolean; fresh: boolean }) {
  const { t } = useTranslation();
  const title = t(gone ? "directs.notFound" : fresh ? "start.title" : "directs.noneOpen");
  return (
    <>
      <header className="flex h-12 shrink-0 items-center gap-2 border-b px-2 md:px-4">
        <Back />
        <h2 id="channel-title" className="flex-1 truncate font-semibold">
          {!loading && title}
        </h2>
      </header>
      {loading ? (
        <Loading className="flex-1 items-center" />
      ) : (
        <div className="flex flex-1 items-center justify-center p-6">
          {fresh && !gone ? (
            <Start />
          ) : (
            <EmptyState
              icon={gone ? SearchX : MessagesSquare}
              title={title}
              description={t(gone ? "directs.notFoundDescription" : "directs.noneOpenDescription")}
            />
          )}
        </div>
      )}
    </>
  );
}

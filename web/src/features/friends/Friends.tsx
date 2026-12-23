import { Users } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, NavLink, useParams } from "react-router";
import { toast } from "sonner";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { PersonRow } from "@kipit-labs/kipitidy/person-row";
import { Section } from "@kipit-labs/kipitidy/section";
import { BlockButton, ConnectionsList, FriendButton, useConnections, useProfile } from "@kipit-labs/social";

import { ApiError } from "@/lib/api";
import { useFriendsOn, useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { pictureSrc } from "@/lib/picture";
import { directWith } from "@/features/directs/api";
import { Page } from "@/features/layout/Layout";

import { friendPath, idIn } from "./link";

/** Your friends and requests, your link to share and a friend's to paste; opened by a link, its person first. With
 * friends off, only a member, to block or unblock. */
export function Friends() {
  const { t } = useTranslation();
  const on = useFriendsOn();
  const { person = "" } = useParams();
  if (!on && !person) return <Navigate to="/" replace />;
  if (!on)
    return (
      <Page>
        <PageHeader title={t("friends.member")} className="mb-6" />
        <Section>
          <Found id={idIn(person)} />
        </Section>
      </Page>
    );
  return (
    <Page>
      <PageHeader title={t("friends.title")} className="mb-6" />
      <div className="space-y-4">
        <AddFriend key={person} link={person} />
        <ConnectionsList />
        <MyLink />
      </div>
    </Page>
  );
}

function MyLink() {
  const { t } = useTranslation();
  const me = useMe();
  return (
    <Section title={t("friends.linkTitle")} description={t("friends.linkDescription")}>
      <CopyField value={location.origin + friendPath(me.id)} label={t("friends.copy")} onCopy={() => toast.success(t("friends.copied"))} />
    </Section>
  );
}

/** Finds a person by the link they sent. */
function AddFriend({ link }: { link: string }) {
  const { t } = useTranslation();
  const [input, setInput] = useState(link && location.origin + friendPath(link));
  return (
    <Section title={t("friends.addTitle")} description={t("friends.addDescription")}>
      <FloatingInput label={t("friends.linkLabel")} value={input} onChange={(e) => setInput(e.target.value)} spellCheck={false} autoComplete="off" />
      {input.trim() && <Found id={idIn(input)} />}
    </Section>
  );
}

function Found({ id }: { id?: string }) {
  const { t } = useTranslation();
  const on = useFriendsOn();
  const own = useMe().id === id;
  const q = useProfile(own ? undefined : id);
  const note = !id
    ? t("friends.notALink")
    : own
      ? t("friends.you")
      : q.isError && (q.error instanceof ApiError && q.error.status === 404 ? t("friends.notFound") : errorMessage(q.error));
  if (note)
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {note}
      </p>
    );
  if (!q.data) return <Loading />;
  const { user, relation } = q.data;
  return (
    <div className="flex flex-wrap items-center justify-end gap-x-3 gap-y-2">
      <PersonRow person={user} src={pictureSrc(user.id, user.picture)} className="min-w-0 flex-[1_1_12rem]" />
      <div className="flex flex-wrap justify-end gap-2">
        {relation === "friends" && (
          <Button asChild size="sm">
            <Link to={directWith(user.id)}>{t("directs.write")}</Link>
          </Button>
        )}
        {on && <FriendButton person={user} relation={relation} />}
        <BlockButton person={user} relation={relation} />
      </div>
    </div>
  );
}

/** The way to the friends page, with how many requests wait for you; nothing when friends are off. */
export function FriendsLink() {
  return useFriendsOn() && <FriendsNavLink />;
}

function FriendsNavLink() {
  const { t } = useTranslation();
  const requests = useConnections().data?.incoming.length ?? 0;
  return (
    <NavLink
      to="/friends"
      aria-label={requests ? `${t("friends.title")}, ${t("friends.requests", { count: requests })}` : undefined}
      className="flex h-10 items-center gap-3 rounded-md px-2 text-sm font-medium hover:bg-accent aria-[current=page]:bg-accent"
    >
      <span aria-hidden className="flex size-8 items-center justify-center">
        <Users className="size-5" />
      </span>
      <span className="flex-1 truncate">{t("friends.title")}</span>
      {requests > 0 && (
        <Badge aria-hidden className="h-5 min-w-5 px-1 tabular-nums">
          {requests}
        </Badge>
      )}
    </NavLink>
  );
}

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { MessagesSquare, Plus } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, NavLink, useLocation, useNavigate } from "react-router";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { Tip } from "@kipit-labs/kipitidy/tooltip";

import { badge, unreadStatus, useUnreads } from "@/features/messages/unreads";

import { communitiesApi, initials, keys } from "./api";
import { NameDialog } from "./NameDialog";

/** What a rail link shows of a community, or of the messages: in the app's colour when it is the open one. */
const tile =
  "flex size-10 shrink-0 items-center justify-center rounded-xl bg-muted text-sm font-semibold group-aria-[current=page]/button:bg-primary group-aria-[current=page]/button:text-primary-foreground";

/** The communities on the rail, in the order joined, each with its unread badge, and the button making one. */
export function CommunityRail() {
  const { t } = useTranslation();
  const list = useQuery({ queryKey: keys.communities, queryFn: communitiesApi.list });
  const unreads = useUnreads().data;
  // The community whose channel is open: its link opens the same one again, so Back would stay there.
  const open = /^\/c\/([^/]+)\/(?!settings$)/.exec(useLocation().pathname)?.[1];
  return (
    // As wide as the rail, and a little taller than its links: it cuts what they draw around them (counts, focus rings).
    <ul aria-label={t("communities.title")} className="-my-1 flex min-h-0 w-full flex-1 flex-col items-center gap-2 overflow-y-auto py-1 [scrollbar-width:none]">
      {list.data?.map((c) => {
        const b = badge(unreads, c.id);
        return (
          <li key={c.id} className="w-full">
            <RailLink to={`/c/${c.id}`} label={c.name} status={unreadStatus(t, b)} unread={b.unread} replace={open === c.id}>
              <span aria-hidden className={tile}>
                {initials(c.name)}
              </span>
              <Count n={b.mentions} />
            </RailLink>
          </li>
        );
      })}
      <li>
        <CreateCommunity trigger={<RailButton label={t("communities.create")} />} />
      </li>
    </ul>
  );
}

/** How many messages wait, on the corner of a rail link, apart from its tile; nothing for none. */
function Count({ n }: { n: number }) {
  return (
    n > 0 && (
      <Badge aria-hidden className="absolute -right-1 -bottom-1 h-5 min-w-5 px-1 tabular-nums ring-2 ring-sidebar">
        {n > 99 ? "99+" : n}
      </Badge>
    )
  );
}

/** The way home, to your private conversations and friends, with how many messages wait in them. */
export function HomeLink() {
  const { t } = useTranslation();
  const b = badge(useUnreads().data, "");
  const here = /^\/($|d\/|friends)/.test(useLocation().pathname);
  return (
    <RailLink to="/" label={t("nav.home")} status={unreadStatus(t, b, true)} unread={b.unread} here={here}>
      <span aria-hidden className={tile}>
        <MessagesSquare className="size-5" />
      </span>
      <Count n={b.mentions} />
    </RailLink>
  );
}

/** An icon link of the rail, named by label, which its tooltip shows; status follows the name for screen readers. The
 * mark at the rail's edge is long beside the page shown, short beside what is unread. here says it leads to the page
 * shown, when its address alone doesn't tell. */
export function RailLink({
  to,
  label,
  status,
  unread,
  here,
  replace,
  children,
}: {
  to: string;
  label: string;
  status?: string;
  unread?: boolean;
  here?: boolean;
  replace?: boolean;
  children: ReactNode;
}) {
  const name = status ? `${label}, ${status}` : label;
  return (
    <div className="relative flex w-full justify-center">
      <Tip content={label} side="right">
        <Button asChild size="icon-lg" variant="ghost" className="peer relative aria-[current=page]:bg-sidebar-accent aria-[current=page]:text-sidebar-accent-foreground">
          {here === undefined ? (
            <NavLink to={to} replace={replace} aria-label={name}>
              {children}
            </NavLink>
          ) : (
            <Link to={to} aria-label={name} aria-current={here ? "page" : undefined}>
              {children}
            </Link>
          )}
        </Button>
      </Tip>
      <span aria-hidden className={`absolute top-1/2 left-0 w-1 -translate-y-1/2 rounded-r-full bg-foreground peer-aria-[current=page]:h-8 ${unread ? "h-2" : ""}`} />
    </div>
  );
}

/** The rail's create button, a tooltip naming it. */
function RailButton({ label, ...props }: ComponentProps<"button"> & { label: string }) {
  return (
    <Tip content={label} side="right">
      <Button size="icon-lg" variant="ghost" aria-label={label} {...props}>
        <Plus />
      </Button>
    </Tip>
  );
}

/** Makes a community, then opens it. */
export function CreateCommunity({ trigger }: { trigger: ReactNode }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const navigate = useNavigate();
  return (
    <NameDialog
      trigger={trigger}
      title={t("communities.createTitle")}
      description={t("communities.createDescription")}
      submit={t("communities.createSubmit")}
      onSubmit={async (name) => {
        const c = await communitiesApi.create(name);
        await qc.invalidateQueries({ queryKey: keys.communities });
        void navigate(`/c/${c.id}`);
      }}
    />
  );
}

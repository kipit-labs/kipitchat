import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, NavLink, useLocation, useNavigate } from "react-router";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { Tip } from "@kipit-labs/kipitidy/tooltip";

import { badge, unreadStatus, useUnreads } from "@/features/messages/unreads";

import { communitiesApi, initials, keys } from "./api";
import { NameDialog } from "./NameDialog";

const railLink = "aria-[current=page]:bg-sidebar-accent aria-[current=page]:text-sidebar-accent-foreground";

/** The communities on the rail, in the order joined, each with its unread badge, and the button making one. */
export function CommunityRail() {
  const { t } = useTranslation();
  const list = useQuery({ queryKey: keys.communities, queryFn: communitiesApi.list });
  const unreads = useUnreads().data;
  return (
    <ul aria-label={t("communities.title")} className="flex min-h-0 flex-1 flex-col items-center gap-2 overflow-y-auto">
      {list.data?.map((c) => {
        const b = badge(unreads, c.id);
        return (
          <li key={c.id} className="relative flex w-full justify-center">
            {b.unread && <span aria-hidden className="absolute top-1/2 left-0 h-2 w-1 -translate-y-1/2 rounded-r-full bg-foreground" />}
            <RailLink to={`/c/${c.id}`} label={c.name} status={unreadStatus(t, b)}>
              <span aria-hidden className="flex size-10 items-center justify-center rounded-xl bg-muted text-sm font-semibold">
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

/** How many messages wait, on the corner of a rail link; nothing for none. */
function Count({ n }: { n: number }) {
  return (
    n > 0 && (
      <Badge aria-hidden className="absolute -right-1 -bottom-1 h-5 min-w-5 px-1 tabular-nums">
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
    <RailLink to="/" label={t("nav.home")} status={unreadStatus(t, b, true)} here={here}>
      <img src="/icon.svg" alt="" className="size-10" />
      <Count n={b.mentions} />
    </RailLink>
  );
}

/** An icon link of the rail, named by label, which its tooltip shows; status follows the name for screen readers. here
 * says it leads to the page shown, when its address alone doesn't tell. */
export function RailLink({ to, label, status, here, children }: { to: string; label: string; status?: string; here?: boolean; children: ReactNode }) {
  const name = status ? `${label}, ${status}` : label;
  return (
    <Tip content={label} side="right">
      <Button asChild size="icon-lg" variant="ghost" className={`relative ${railLink}`}>
        {here === undefined ? (
          <NavLink to={to} aria-label={name}>
            {children}
          </NavLink>
        ) : (
          <Link to={to} aria-label={name} aria-current={here ? "page" : undefined}>
            {children}
          </Link>
        )}
      </Button>
    </Tip>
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

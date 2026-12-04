import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { NavLink, useNavigate } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { Tip } from "@kipit-labs/kipitidy/tooltip";

import { communitiesApi, initials, keys } from "./api";
import { NameDialog } from "./NameDialog";

const railLink = "aria-[current=page]:bg-sidebar-accent aria-[current=page]:text-sidebar-accent-foreground";

/** The communities on the rail, in the order joined, and the button making one. */
export function CommunityRail() {
  const { t } = useTranslation();
  const list = useQuery({ queryKey: keys.communities, queryFn: communitiesApi.list });
  return (
    <ul aria-label={t("communities.title")} className="flex min-h-0 flex-1 flex-col items-center gap-2 overflow-y-auto">
      {list.data?.map((c) => (
        <li key={c.id}>
          <RailLink to={`/c/${c.id}`} label={c.name}>
            <span aria-hidden className="flex size-10 items-center justify-center rounded-xl bg-muted text-sm font-semibold">
              {initials(c.name)}
            </span>
          </RailLink>
        </li>
      ))}
      <li>
        <CreateCommunity trigger={<RailButton label={t("communities.create")} />} />
      </li>
    </ul>
  );
}

/** An icon link of the rail, named by label, which its tooltip shows. */
export function RailLink({ to, label, children }: { to: string; label: string; children: ReactNode }) {
  return (
    <Tip content={label} side="right">
      <Button asChild size="icon-lg" variant="ghost" className={railLink}>
        <NavLink to={to} end={to === "/"} aria-label={label}>
          {children}
        </NavLink>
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

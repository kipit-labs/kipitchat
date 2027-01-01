import { useQuery } from "@tanstack/react-query";
import { Lock } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { Skeleton } from "@kipit-labs/kipitidy/skeleton";

import { ApiError } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { pictureSrc } from "@/lib/picture";

import { daysUntil, draw, hikeQuery, tripQuery, type Hike, type Trip, type TripLink } from "./trips";
import { useDates } from "./useDates";

/** How many of a trip's people show by their avatar. */
const FACES = 6;

/**
 * A trip or a hike of kipitogether under the message linking to it, as it is there now. Each reader's is asked for them:
 * someone who isn't in the trip sees that it is private, and nothing of it.
 */
export function TripCard({ link }: { link: TripLink }) {
  return link.hike ? <HikeCard link={link} hike={link.hike} /> : <WholeTrip link={link} />;
}

function WholeTrip({ link }: { link: TripLink }) {
  const { data, error } = useQuery(tripQuery(link.trip));
  return data ? <Shown trip={data} href={link.href} /> : <Without error={error} tall="h-28" />;
}

function HikeCard({ link, hike }: { link: TripLink; hike: string }) {
  const { data, error } = useQuery(hikeQuery(link.trip, hike));
  return data ? <Route hike={data} href={link.href} /> : <Without error={error} tall="h-40" />;
}

function Shown({ trip, href }: { trip: Trip; href: string }) {
  const { t, i18n } = useTranslation();
  const dates = useDates();
  const ahead = trip.starts ? daysUntil(trip.starts) : -1;
  return (
    <Card label={t("trips.trip", { name: trip.name })}>
      <div>
        <p className="font-medium">{trip.name}</p>
        {trip.starts && (
          <p className="text-muted-foreground">
            {dates.range(trip.starts, trip.ends)}
            {ahead >= 0 && ahead < 100 && `, ${new Intl.RelativeTimeFormat(i18n.language, { numeric: "auto" }).format(ahead, "day")}`}
          </p>
        )}
      </div>
      <div className="flex items-center gap-2">
        <span aria-hidden className="flex gap-1">
          {trip.members.slice(0, FACES).map((m, i) => (
            <PersonAvatar key={i} person={{ id: m.id || m.avatar_id || m.name, name: m.name, avatarId: m.avatar_id }} src={pictureSrc(m.id, m.picture)} className="size-6" />
          ))}
        </span>
        <span className="text-xs text-muted-foreground" title={trip.members.map((m) => m.name).join(", ")}>
          {t("trips.people", { count: trip.members.length })}
        </span>
        {!trip.next && <Open href={href} name={trip.name} />}
      </div>
      {trip.next && (
        <div className="flex items-center gap-3 border-t pt-2">
          <p className="min-w-0 flex-1">
            <span className="block text-xs text-muted-foreground">{t("trips.next", { when: dates.at(trip.next.date, trip.next.starts) })}</span>
            <span className="line-clamp-2">{trip.next.title}</span>
          </p>
          <Open href={href} name={trip.name} />
        </div>
      )}
    </Card>
  );
}

function Route({ hike, href }: { hike: Hike; href: string }) {
  const { t, i18n } = useTranslation();
  const dates = useDates();
  const route = draw(hike.outline);
  const n = (v: number, digits = 0) => v.toLocaleString(i18n.language, { maximumFractionDigits: digits });
  return (
    <Card label={t("trips.hike", { name: hike.name })}>
      {route && (
        <svg viewBox={`-6 -6 ${route.w + 12} ${route.h + 12}`} role="img" aria-label={t("trips.route", { name: hike.name })} className="h-24 w-full rounded-md bg-muted p-2 text-primary">
          <path d={route.d} fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
          <circle cx={route.from[0]} cy={route.from[1]} r="4" className="fill-foreground" />
          <circle cx={route.to[0]} cy={route.to[1]} r="4" fill="currentColor" />
        </svg>
      )}
      <div className="flex items-center gap-3">
        <div className="min-w-0 flex-1">
          <p className="font-medium">{hike.name}</p>
          <p>{t("trips.facts", { km: n(hike.distance_m / 1000, 1), up: n(hike.gain_m) })}</p>
          <p className="text-xs text-muted-foreground">{[hike.date && dates.day(hike.date), hike.trip.name].filter(Boolean).join(", ")}</p>
        </div>
        <Open href={href} name={hike.name} />
      </div>
    </Card>
  );
}

/** The card while it is asked for, as tall as it will be or so, or why there is none. */
function Without({ error, tall }: { error: Error | null; tall: string }) {
  const { t } = useTranslation();
  const hidden = error instanceof ApiError && error.status === 404;
  return (
    <Card label={t("trips.card")} busy={!error}>
      {!error ? (
        <Skeleton className={tall} />
      ) : hidden ? (
        <div className="flex gap-3">
          <Lock aria-hidden className="mt-0.5 size-4 shrink-0" />
          <div>
            <p className="font-medium">{t("trips.private")}</p>
            <p className="text-muted-foreground">{t("trips.privateHint")}</p>
          </div>
        </div>
      ) : (
        <p className="text-muted-foreground">{errorMessage(error)}</p>
      )}
    </Card>
  );
}

const Card = ({ label, busy, children }: { label: string; busy?: boolean; children: ReactNode }) => (
  <div role="group" aria-label={label} aria-busy={busy} className="mt-1 mb-0.5 w-100 max-w-full space-y-2 rounded-md border bg-card p-3 whitespace-normal">
    <p className="text-xs text-muted-foreground">kipitogether</p>
    {children}
  </div>
);

const Open = ({ href, name }: { href: string; name: string }) => {
  const { t } = useTranslation();
  return (
    <Button asChild size="sm" variant="outline" className="ml-auto pointer-coarse:h-11">
      <a href={href} target="_blank" rel="noopener" aria-label={t("trips.openOf", { name })}>
        {t("trips.open")}
      </a>
    </Button>
  );
};

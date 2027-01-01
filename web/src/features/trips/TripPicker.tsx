import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, CalendarDays, Mountain, Vote } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { Spinner } from "@kipit-labs/kipitidy/spinner";

import { errorMessage } from "@/lib/errors";

import { linkTo, tripQuery, useTrips, type Part, type TripName } from "./trips";
import { useDates } from "./useDates";

/** Which of the reader's trips to show in the chat, then the whole of it, one of its hikes or a poll still open: onPick has the message. */
export function TripPicker({ onPick }: { onPick: (body: string) => void }) {
  const { t } = useTranslation();
  const dates = useDates();
  const { data, error } = useTrips();
  const [trip, setTrip] = useState<TripName>();
  const list = useRef<HTMLDivElement>(null);
  // The button pressed goes with its step: the focus goes to the next one's first.
  useEffect(() => list.current?.querySelector<HTMLElement>("[data-first]")?.focus(), [trip]);
  const pick = (label: string, part?: Part) => onPick(`[${label}](${linkTo(data!.url, trip!.id, part)})`);
  return (
    <div ref={list}>
      <div className="flex min-h-8 items-center gap-1 px-1 pb-1">
        {trip && (
          <Button type="button" size="icon-sm" variant="ghost" aria-label={t("trips.back")} onClick={() => setTrip(undefined)}>
            <ArrowLeft />
          </Button>
        )}
        <p className="px-1 font-medium">{t(trip ? "trips.what" : "trips.yours")}</p>
      </div>
      <div className="max-h-72 overflow-y-auto overscroll-contain">
        {trip ? (
          <>
            <Choice first icon={<CalendarDays />} title={t("trips.whole")} about={trip.name} onClick={() => pick(t("trips.aTrip"))} />
            <Parts trip={trip.id} onPick={(part) => pick(t(part.poll ? "trips.aPoll" : "trips.aHike"), part)} />
          </>
        ) : error ? (
          <p className="p-2 text-muted-foreground">{errorMessage(error)}</p>
        ) : !data ? (
          <Spinner className="mx-auto my-4" />
        ) : !data.trips.length ? (
          <p className="p-2 text-muted-foreground">{t("trips.none")}</p>
        ) : (
          data.trips.map((it, i) => (
            <Choice key={it.id} first={!i} icon={<CalendarDays />} title={it.name} about={it.starts && dates.range(it.starts, it.ends)} onClick={() => setTrip(it)} />
          ))
        )}
      </div>
    </div>
  );
}

function Parts({ trip, onPick }: { trip: string; onPick: (part: Part) => void }) {
  const { t } = useTranslation();
  const dates = useDates();
  const { data, error } = useQuery(tripQuery(trip));
  if (error) return <p className="p-2 text-muted-foreground">{errorMessage(error)}</p>;
  if (!data) return <Spinner className="mx-auto my-4" />;
  return (
    <>
      {data.polls.map((p) => (
        <Choice key={p.id} icon={<Vote />} title={p.question} about={t("trips.openPoll")} onClick={() => onPick({ poll: p.id })} />
      ))}
      {data.hikes.map((h) => (
        <Choice key={h.id} icon={<Mountain />} title={h.name} about={h.date && dates.day(h.date)} onClick={() => onPick({ hike: h.id })} />
      ))}
    </>
  );
}

const Choice = ({ icon, title, about, first, onClick }: { icon: ReactNode; title: string; about: string; first?: boolean; onClick: () => void }) => (
  <Button type="button" variant="ghost" data-first={first || undefined} className="h-auto min-h-11 w-full justify-start gap-3 px-2 py-1.5 text-left whitespace-normal" onClick={onClick}>
    {icon}
    <span className="min-w-0">
      <span className="line-clamp-2">{title}</span>
      {about && <span className="block text-xs font-normal text-muted-foreground">{about}</span>}
    </span>
  </Button>
);

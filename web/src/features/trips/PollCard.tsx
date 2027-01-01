import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";

import { Card, Open, Without } from "./Card";
import { pollQuery, useAnswer, type Answer, type Poll, type PollOption, type TripLink } from "./trips";
import { useDates } from "./useDates";

/** A poll of a trip, answered here as in kipitogether: asking, closing and who said what stay there. */
export function PollCard({ link, poll }: { link: TripLink; poll: string }) {
  const { t } = useTranslation();
  const { data, error } = useQuery(pollQuery(link.trip, poll));
  const answer = useAnswer(link.trip, poll, t("trips.answerFailed"));
  if (!data) return <Without error={error} tall="h-28" />;
  return (
    <Card label={t("trips.poll", { question: data.question })}>
      <div>
        <p className="font-medium">{data.question}</p>
        <p className="text-xs text-muted-foreground">{data.trip.name}</p>
      </div>
      <ul className="space-y-3">
        {data.options.map((o) => (
          <Option key={o.id} poll={data} option={o} onAnswer={(a) => answer.mutate({ option: o.id, answer: a })} />
        ))}
      </ul>
      <div className="flex items-center gap-3 border-t pt-2">
        <State poll={data} />
        <Open href={link.href} name={data.question} />
      </div>
    </Card>
  );
}

function Option({ poll, option: o, onAnswer }: { poll: Poll; option: PollOption; onAnswer: (a: Answer) => void }) {
  const { t } = useTranslation();
  const dates = useDates();
  const name = poll.dates ? dates.range(o.starts, o.ends) : poll.question;
  const answers: Answer[] = poll.dates ? ["yes", "maybe", "no"] : ["yes", "no"];
  const said = answers.filter((a) => a === "yes" || o[a]).map((a) => t(`trips.${a}Count`, { n: o[a] }));
  return (
    <li aria-label={name} className="space-y-1">
      {poll.dates && (
        <p className="flex flex-wrap items-center gap-x-2">
          {name}
          {poll.chosen === o.id && <Badge>{t("trips.chosen")}</Badge>}
        </p>
      )}
      <p className="text-xs text-muted-foreground">{said.join(", ")}</p>
      {poll.closed || !poll.can_answer ? (
        o.mine && <p className="text-xs text-muted-foreground">{t("trips.mine", { answer: t(`trips.${o.mine}`) })}</p>
      ) : (
        <Segmented value={o.mine} onValueChange={(v) => onAnswer(v as Answer)} aria-label={t("trips.yourAnswer", { name })} className="w-full pointer-coarse:h-11">
          {answers.map((a) => (
            <SegmentedItem key={a} value={a} className="flex-1">
              {t(`trips.${a}`)}
            </SegmentedItem>
          ))}
        </Segmented>
      )}
    </li>
  );
}

/** Whose turn it is: the reader's first. */
function State({ poll }: { poll: Poll }) {
  const { t, i18n } = useTranslation();
  const mine = poll.options.some((o) => !o.mine);
  return (
    <p className="min-w-0 flex-1 text-xs text-muted-foreground">
      {poll.closed
        ? t("trips.closed")
        : mine
          ? t(poll.can_answer ? "trips.waitingYou" : "trips.answerThere")
          : poll.waiting.length
            ? t("trips.waiting", { names: new Intl.ListFormat(i18n.language).format(poll.waiting) })
            : t("trips.allAnswered")}
    </p>
  );
}

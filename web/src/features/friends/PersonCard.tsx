import { useMemo, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { ResponsiveSheet, ResponsiveSheetContent, ResponsiveSheetTitle } from "@kipit-labs/kipitidy/responsive-sheet";
import { BlockButton, FriendButton, useProfile, type Profile } from "@kipit-labs/social";

import { useFriendsOn, useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { pictureSrc } from "@/lib/picture";
import { directWith } from "@/features/directs/api";

import { named } from "./named";
import { CardsContext, type CardPerson, type Cards } from "./usePersonCard";

/** The people of a page, whose cards open over it (usePersonCard): in a sheet on phones, a dialog on desktops. */
export function PersonCards({ people, children }: { people?: CardPerson[]; children: ReactNode }) {
  const { t } = useTranslation();
  const me = useMe().id;
  const [person, setPerson] = useState<CardPerson | null>(null);
  const [open, setOpen] = useState(false); // apart: the card keeps its person while it closes
  const from = useRef<HTMLElement>(null);
  const cards = useMemo<Cards>(() => {
    const of: Cards["of"] = (p) =>
      !p.id || p.id === me
        ? undefined
        : (pressed) => {
            from.current = pressed;
            setPerson({ ...p, role: people?.find((x) => x.id === p.id)?.role });
            setOpen(true);
          };
    return {
      of,
      named: (mention) => {
        const p = named(people ?? [], mention);
        return p && of(p);
      },
    };
  }, [people, me]);
  return (
    <CardsContext value={cards}>
      {children}
      <ResponsiveSheet open={open} onOpenChange={setOpen}>
        <ResponsiveSheetContent
          closeLabel={t("common.close")}
          className="md:data-[desktop=dialog]:max-w-sm"
          onCloseAutoFocus={(e) => {
            e.preventDefault();
            from.current?.focus();
          }}
        >
          {person && <Card person={person} />}
        </ResponsiveSheetContent>
      </ResponsiveSheet>
    </CardsContext>
  );
}

function Card({ person }: { person: CardPerson }) {
  const { t } = useTranslation();
  const q = useProfile(person.id);
  return (
    <div className="space-y-4 p-4">
      <div className="flex items-center gap-4 pr-8">
        <PersonAvatar person={person} src={pictureSrc(person.id, person.picture)} aria-hidden className="size-16" />
        <div className="min-w-0">
          <ResponsiveSheetTitle className="text-lg">{person.name}</ResponsiveSheetTitle>
          {person.role && <p className="text-muted-foreground">{t(`roles.${person.role}`)}</p>}
        </div>
      </div>
      {q.data ? <PersonActions profile={q.data} /> : q.isError ? <p role="alert">{errorMessage(q.error)}</p> : <Loading className="py-1" />}
    </div>
  );
}

/** What to do with a person: write to a friend, ask or stop being friends when those are on, block. */
export function PersonActions({ profile: { user, relation } }: { profile: Profile }) {
  const { t } = useTranslation();
  const on = useFriendsOn();
  return (
    <div className="flex flex-wrap gap-2">
      {relation === "friends" && (
        <Button asChild size="sm">
          <Link to={directWith(user.id)}>{t("directs.write")}</Link>
        </Button>
      )}
      {on && <FriendButton person={user} relation={relation} />}
      <BlockButton person={user} relation={relation} />
    </div>
  );
}

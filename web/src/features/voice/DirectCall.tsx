import { Phone, PhoneOff } from "lucide-react";
import { useEffect } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";

import { useMe } from "@/lib/auth";
import { pictureSrc } from "@/lib/picture";
import { ring } from "@/lib/sounds";
import { useSocket } from "@/features/messages/live";
import { useTitleBadge } from "@/features/messages/unreads";

import { useAnnouncer } from "./announcer";
import { useCalling, useVoice } from "./api";
import { overDialogs } from "./overDialogs";
import { Stage } from "./Screen";
import { useCall } from "./useCall";
import { CallFailed, InCall, People } from "./Voice";

/** Who is in the conversation's call. */
const usePeople = (channel: string) => useVoice("").data?.filter((p) => p.channel_id === channel);

/** Calls the other person of the conversation; nothing while a call is on in it. */
export function CallButton({ channel, name }: { channel: string; name: string }) {
  const { t } = useTranslation();
  const [s, call] = useCall();
  if (usePeople(channel)?.length || s.channel === channel) return null;
  const label = t("calls.call", { name });
  return (
    <Button size="icon-sm" variant="ghost" aria-label={label} onClick={() => void call.join("", channel, name)}>
      <Phone />
    </Button>
  );
}

/** The conversation's call, over its messages: who is in it, or who you call until they answer, and its controls, or Join
 * for one under way without you. One ringing you is IncomingCall's. */
export function DirectCall({ channel, name, user, picture, avatarId }: { channel: string; name: string; user: string; picture?: string; avatarId?: string }) {
  const { t } = useTranslation();
  const me = useMe().id;
  const people = usePeople(channel);
  const region = useAnnouncer(people, me);
  const [s, call] = useCall();
  const here = s.channel === channel;
  const calling = useCalling(channel);
  return (
    <>
      <div ref={region} role="status" aria-live="polite" className="sr-only" />
      {s.error && s.at === channel && <CallFailed className="m-2 shrink-0" />}
      {(here || (!!people?.length && !people.some((p) => p.ringing))) && (
        <section aria-label={t("calls.title", { name })} className="shrink-0 space-y-2 border-b bg-muted/40 p-3">
          {here && people && <Stage people={people} />}
          {here && (calling || !people?.length) ? (
            <PersonAvatar person={{ id: user, name, avatarId }} src={pictureSrc(user, picture)} className="mx-auto size-16" />
          ) : (
            <People people={people ?? []} label={t("calls.people")} className="mx-auto grid max-w-sm auto-cols-fr grid-flow-col gap-4" />
          )}
          <div role="group" aria-label={t("voice.controls")} className="flex flex-wrap items-center justify-center gap-2">
            {here ? <InCall /> : <Button onClick={() => void call.join("", channel, name)}>{t("calls.join")}</Button>}
          </div>
        </section>
      )}
    </>
  );
}

/** A friend calling you, over whatever page or dialog is open and in the tab's title, ringing until you answer or decline, or they give up. */
export function IncomingCall() {
  const { t } = useTranslation();
  const me = useMe().id;
  const navigate = useNavigate();
  const socket = useSocket();
  const [, call] = useCall();
  const p = useVoice("").data?.find((x) => x.ringing && x.user_id !== me);
  const from = p?.channel_id;
  useTitleBadge(p && t("calls.from", { name: p.name }));
  useEffect(() => (from ? ring() : undefined), [from]);
  if (!p) return null;
  return createPortal(
    <section
      ref={overDialogs}
      aria-label={t("calls.incoming")}
      // A dialog hides the rest of the page from screen readers, but for what has aria-live; the alert inside speaks.
      aria-live="off"
      className="pointer-events-auto fixed inset-x-4 top-[calc(env(safe-area-inset-top)+1rem)] z-60 mx-auto flex max-w-sm items-center gap-3 rounded-xl border bg-popover p-3 text-popover-foreground shadow-lg"
    >
      <PersonAvatar person={{ id: p.user_id, name: p.name, avatarId: p.avatar_id }} src={pictureSrc(p.user_id, p.picture)} aria-hidden className="size-10" />
      <p role="alert" className="min-w-0 flex-1 text-sm font-medium [overflow-wrap:anywhere]">
        {t("calls.from", { name: p.name })}
      </p>
      <Button size="icon" variant="destructive" aria-label={t("calls.decline")} onClick={() => socket?.send("voice.decline", { channel_id: p.channel_id })}>
        <PhoneOff />
      </Button>
      <Button
        size="icon"
        aria-label={t("calls.answer")}
        onClick={() => {
          void call.join("", p.channel_id, p.name); // asks for the microphone, which needs the click
          void navigate(`/d/${p.channel_id}`);
        }}
      >
        <Phone />
      </Button>
    </section>,
    document.body,
  );
}

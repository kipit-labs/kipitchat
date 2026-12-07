import { HeadphoneOff, Headphones, Mic, MicOff, PhoneOff, Volume2 } from "lucide-react";
import { useEffect, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useParams } from "react-router";
import type { TFunction } from "i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { Toggle } from "@kipit-labs/kipitidy/toggle";

import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import type { Channel, CommunityWithChannels } from "@/features/communities/api";

import { useVoice, type Participant } from "./api";
import { callError } from "./errors";
import { MicrophoneButton } from "./MicrophonePanel";
import { useCall } from "./useCall";

/** A person in voice as a screen reader says it: their name, then whether they talk, are muted or deafened. */
function describe(t: TFunction, p: Participant) {
  const state = [p.talking && t("voice.talking"), p.deafened ? t("voice.deafened") : p.muted && t("voice.muted")];
  return [p.name, ...state.filter(Boolean)].join(", ");
}

/** A person's avatar, in a green halo while they talk; the server says so, reading the audio levels. */
function Avatar({ p, className, glow }: { p: Participant; className: string; glow: string }) {
  return (
    <span
      className={`shrink-0 rounded-full ring-offset-2 ring-offset-background transition-shadow duration-150 ${p.talking ? `ring-2 ring-success ${glow}` : ""}`}
    >
      <PersonAvatar person={{ id: p.user_id, name: p.name }} className={className} />
    </span>
  );
}

function StateIcon({ p, className }: { p: Participant; className: string }) {
  if (p.deafened) return <HeadphoneOff className={className} aria-hidden />;
  if (p.muted) return <MicOff className={className} aria-hidden />;
  return null;
}

/** A voice channel in the channel list: joins it at once, whatever page is open; once in it, opens its page. The
 * microphone is asked for on the click. */
export function VoiceChannelButton({ community, channel, className, children }: { community: string; channel: Channel; className: string; children: ReactNode }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { channel: open } = useParams();
  const [s, call] = useCall();
  const here = s.channel === channel.id;
  return (
    <button
      type="button"
      aria-label={t(here ? "voice.openChannel" : "voice.joinChannel", { name: channel.name })}
      aria-current={open === channel.id ? "page" : undefined}
      className={`${className} w-full text-left`}
      onClick={() => void (here ? navigate(`/c/${community}/${channel.id}`) : call.join(community, channel.id, channel.name))}
    >
      {children}
    </button>
  );
}

/** Who is in a voice channel, under it in the channel list. */
export function VoicePeople({ community, channel }: { community: string; channel: Channel }) {
  const { t } = useTranslation();
  const people = useVoice(community).data?.filter((p) => p.channel_id === channel.id);
  if (!people?.length) return null;
  return (
    <ul aria-label={t("voice.peopleIn", { name: channel.name })} className="space-y-3 py-2 pl-8">
      {people.map((p) => (
        <li key={p.user_id} aria-label={describe(t, p)} className={`flex items-center gap-2.5 text-sm ${p.talking ? "text-foreground" : "text-muted-foreground"}`}>
          <Avatar p={p} className="size-5" glow="shadow-[0_0_6px_2px_var(--success)]" />
          <span className="flex-1 truncate">{p.name}</span>
          <StateIcon p={p} className="size-3.5" />
        </li>
      ))}
    </ul>
  );
}

/**
 * Says politely who joins and leaves the channel, and who starts talking, at most every 10 s a person so it doesn't
 * talk over the call. Nothing for who was there already.
 */
function useAnnouncer(people: Participant[] | undefined, me: string) {
  const { t } = useTranslation();
  const region = useRef<HTMLDivElement>(null);
  const before = useRef<Map<string, Participant>>(undefined);
  const said = useRef(new Map<string, number>());
  useEffect(() => {
    if (!people) return;
    const now = new Map(people.map((p) => [p.user_id, p]));
    const was = before.current;
    before.current = now;
    if (!was || !region.current) return;
    const lines: string[] = [];
    for (const p of people) {
      const b = was.get(p.user_id);
      if (!b) lines.push(t("voice.joined", { name: p.name }));
      else if (p.talking && !b.talking && p.user_id !== me && Date.now() - (said.current.get(p.user_id) ?? 0) > 10_000) {
        said.current.set(p.user_id, Date.now());
        lines.push(t("voice.isTalking", { name: p.name }));
      }
    }
    for (const [id, b] of was) if (!now.has(id)) lines.push(t("voice.left", { name: b.name }));
    if (lines.length) region.current.textContent = lines.join(". ");
  }, [people, me, t]);
  return region;
}

/** A voice channel's page: who is in it, talking or not, and the call's controls, or Join for who came by its link. */
export function VoiceChannel({ community, channel }: { community: CommunityWithChannels; channel: Channel }) {
  const { t } = useTranslation();
  const me = useMe().id;
  const q = useVoice(community.id);
  const [s, call] = useCall();
  const people = q.data?.filter((p) => p.channel_id === channel.id);
  const region = useAnnouncer(people, me);
  const here = s.channel === channel.id;
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div ref={region} role="status" aria-live="polite" className="sr-only" />
      <div className="flex-1 overflow-y-auto p-4">
        {q.isError ? (
          <p className="text-sm text-muted-foreground">{errorMessage(q.error)}</p>
        ) : !people ? (
          <Loading />
        ) : people.length ? (
          <>
            <p className="mb-4 text-sm text-muted-foreground">{t("voice.inChannel", { count: people.length })}</p>
            <ul aria-label={t("voice.people")} className="grid grid-cols-[repeat(auto-fill,minmax(7rem,1fr))] gap-4">
              {people.map((p) => (
                <li key={p.user_id} aria-label={describe(t, p)} className="flex flex-col items-center gap-2 rounded-lg p-3">
                  <Avatar p={p} className="size-16" glow="shadow-[0_0_14px_5px_var(--success)]" />
                  <span className="flex max-w-full items-center gap-1 text-sm">
                    <span className="truncate">{p.name}</span>
                    <StateIcon p={p} className="size-4 shrink-0 text-muted-foreground" />
                  </span>
                </li>
              ))}
            </ul>
          </>
        ) : (
          <div className="flex h-full items-center justify-center">
            <EmptyState icon={Volume2} title={t("voice.empty")} description={t("voice.emptyDescription")} />
          </div>
        )}
      </div>
      {s.error && s.at === channel.id && <CallFailed className="mx-4 mb-2" />}
      <div role="group" aria-label={t("voice.controls")} className="flex flex-wrap items-center justify-center gap-2 border-t p-3">
        {here ? (
          <>
            {s.status !== "connected" && (
              <p className="w-full text-center text-sm text-muted-foreground">{t(`voice.${s.status}`)}</p>
            )}
            <Controls />
            <Toggle variant="outline" pressed={s.ptt} onPressedChange={(v) => call.setPtt(v)}>
              {t("voice.ptt")}
            </Toggle>
            {s.ptt && <HoldToTalk />}
          </>
        ) : (
          <>
            <Button onClick={() => void call.join(community.id, channel.id, channel.name)}>{t("voice.join")}</Button>
            <MicrophoneButton />
          </>
        )}
      </div>
    </div>
  );
}

/** Mute, deafen, the microphone's panel and leave: in the channel's page and in the bar. */
function Controls({ size }: { size?: "sm" }) {
  const { t } = useTranslation();
  const [s, call] = useCall();
  return (
    <>
      <Toggle variant="outline" size={size} aria-label={t("voice.mute")} pressed={s.muted} onPressedChange={(v) => call.mute(v)}>
        {s.muted ? <MicOff /> : <Mic />}
      </Toggle>
      <Toggle variant="outline" size={size} aria-label={t("voice.deafen")} pressed={s.deafened} onPressedChange={(v) => call.deafen(v)}>
        {s.deafened ? <HeadphoneOff /> : <Headphones />}
      </Toggle>
      <MicrophoneButton size={size} />
      <Button variant="destructive" size={size === "sm" ? "icon-sm" : "icon"} aria-label={t("voice.leave")} onClick={() => call.leave()}>
        <PhoneOff />
      </Button>
    </>
  );
}

/** Talks while held, by touch, mouse or keyboard (Space or Enter). On a desktop, V does it too (CallProvider). */
function HoldToTalk() {
  const { t } = useTranslation();
  const [s, call] = useCall();
  const key = (e: React.KeyboardEvent) => e.key === " " || e.key === "Enter";
  return (
    <div className="flex w-full flex-col items-center gap-1">
      <Button
        size="lg"
        aria-pressed={s.held}
        className="h-14 w-full touch-none select-none sm:w-64"
        onPointerDown={(e) => {
          e.currentTarget.setPointerCapture(e.pointerId);
          call.hold(true);
        }}
        onPointerUp={() => call.hold(false)}
        onPointerCancel={() => call.hold(false)}
        onKeyDown={(e) => {
          if (!key(e)) return;
          e.preventDefault();
          if (!e.repeat) call.hold(true);
        }}
        onKeyUp={(e) => key(e) && call.hold(false)}
        onBlur={() => call.hold(false)}
        onContextMenu={(e) => e.preventDefault()}
      >
        {t("voice.hold")}
      </Button>
      <p className="hidden text-xs text-muted-foreground lg:block">{t("voice.holdHint")}</p>
    </div>
  );
}

/** Why the call failed, until dismissed. */
function CallFailed({ className }: { className: string }) {
  const { t } = useTranslation();
  const [s, call] = useCall();
  return (
    <div role="alert" className={`flex items-center gap-2 rounded-md border border-destructive/50 p-3 text-sm ${className}`}>
      <p className="flex-1">{s.error && callError(t, s.error)}</p>
      <Button size="sm" variant="ghost" onClick={() => call.dismiss()}>
        {t("voice.dismiss")}
      </Button>
    </div>
  );
}

/** The call, docked at the foot of the channel list or the page: where it is, and its controls; or why it failed. */
export function VoiceBar() {
  const { t } = useTranslation();
  const { channel: open } = useParams();
  const [s] = useCall();
  if (s.error && s.at !== open) return <CallFailed className="m-2" />;
  if (!s.channel) return null;
  return (
    <section aria-label={t("voice.bar")} className="shrink-0 space-y-2 border-t p-2">
      <Link to={`/c/${s.community}/${s.channel}`} className="block px-1 text-sm hover:underline">
        <span className="block truncate font-medium">{s.name}</span>
        <span className={`block text-xs ${s.status === "connected" ? "text-success" : "text-muted-foreground"}`}>{t(`voice.${s.status}`)}</span>
      </Link>
      <div className="flex items-center gap-1">
        <Controls size="sm" />
      </div>
    </section>
  );
}

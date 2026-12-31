import { HeadphoneOff, Headphones, Mic, MicOff, PhoneOff, ScreenShare, Volume2, X } from "lucide-react";
import type { ReactNode } from "react";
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
import { pictureSrc } from "@/lib/picture";
import type { Channel, CommunityWithChannels } from "@/features/communities/api";

import { useAnnouncer } from "./announcer";
import { useCalling, useVoice, type Participant } from "./api";
import { callError } from "./errors";
import { MicrophoneButton } from "./MicrophonePanel";
import { ShareToggle, Stage, WatchButton } from "./Screen";
import { useCall } from "./useCall";

/** A person in voice as a screen reader says it: their name, then whether they talk, share their screen, are muted or deafened. */
function describe(t: TFunction, p: Participant) {
  const state = [p.talking && t("voice.talking"), p.sharing && t("screen.sharing"), p.deafened ? t("voice.deafened") : p.muted && t("voice.muted")];
  return [p.name, ...state.filter(Boolean)].join(", ");
}

/** A person's avatar, in a green halo while they talk; the server says so, reading the audio levels. */
function Avatar({ p, className, glow }: { p: Participant; className: string; glow: string }) {
  return (
    <span
      className={`shrink-0 rounded-[27%] ring-offset-2 ring-offset-background transition-shadow duration-150 ${p.talking ? `ring-2 ring-success ${glow}` : ""}`}
    >
      <PersonAvatar person={{ id: p.user_id, name: p.name, avatarId: p.avatar_id }} src={pictureSrc(p.user_id, p.picture)} className={className} />
    </span>
  );
}

function StateIcon({ p, className }: { p: Participant; className: string }) {
  if (p.deafened) return <HeadphoneOff className={className} aria-hidden />;
  if (p.muted) return <MicOff className={className} aria-hidden />;
  return null;
}

/** A voice channel in the channel list: joins it at once, whatever page is open; once in it, stands out and opens its
 * page. The microphone is asked for on the click. */
export function VoiceChannelButton({ community, channel, className, children }: { community: string; channel: Channel; className: string; children: ReactNode }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { channel: open } = useParams();
  const [s, call] = useCall();
  const here = s.channel === channel.id;
  return (
    <button
      type="button"
      aria-label={t(here ? "voice.openChannel" : "voice.joinChannel", { name: channel.name }) + (channel.private ? `, ${t("channels.private")}` : "")}
      aria-current={open === channel.id ? "page" : undefined}
      className={`${className} w-full text-left ${here ? "font-medium text-foreground [&>svg:first-child]:text-success!" : "text-muted-foreground"}`}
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
    <ul aria-label={t("voice.peopleIn", { name: channel.name })} className="space-y-3 py-2 pr-2 pl-8">
      {people.map((p) => (
        <li key={p.user_id} aria-label={describe(t, p)} className={`flex items-center gap-2.5 text-sm ${p.talking ? "text-foreground" : "text-muted-foreground"}`}>
          <Avatar p={p} className="size-5" glow="shadow-[0_0_6px_2px_var(--success)]" />
          <span className="flex-1 truncate">{p.name}</span>
          {p.sharing && <ScreenShare className="size-3.5 text-success" aria-hidden />}
          <StateIcon p={p} className="size-3.5" />
        </li>
      ))}
    </ul>
  );
}

/** The people of a call, in a green halo while they talk; larger on the voice channel's page when there are few. */
export function People({ people, label, className, large }: { people: Participant[]; label: string; className: string; large?: boolean }) {
  const { t } = useTranslation();
  return (
    <ul aria-label={label} className={className}>
      {people.map((p) => (
        <li key={p.user_id} aria-label={describe(t, p)} className="flex min-w-0 flex-col items-center gap-2 rounded-lg p-3">
          <Avatar p={p} className={large ? "size-24 md:size-32" : "size-16"} glow="shadow-[0_0_14px_5px_var(--success)]" />
          <span className="flex max-w-full items-center gap-1 text-sm">
            <span className="truncate">{p.name}</span>
            <StateIcon p={p} className="size-4 shrink-0 text-muted-foreground" />
          </span>
          <WatchButton p={p} />
        </li>
      ))}
    </ul>
  );
}

/** How the call goes: ringing who you call, or its connection; in the bar, push-to-talk too, and when it lets you be
 * heard, for the controls that show it are on the call's page. */
function Status({ bar }: { bar?: boolean }) {
  const { t } = useTranslation();
  const [s] = useCall();
  const calling = useCalling(s.channel) && s.status !== "reconnecting";
  const connected = s.status === "connected" && !calling;
  const waits = bar && connected && s.ptt && (!s.held || s.muted || s.deafened);
  let text = t(`voice.${s.status}`);
  if (calling) text = bar ? t("calls.ringing") : t("calls.calling", { name: s.name });
  else if (waits) text += ` (${t("voice.ptt")})`;
  else if (bar && connected && s.ptt) text = t("voice.youTalk");
  return (
    <span className={`block ${bar ? "truncate text-xs" : "w-full text-center text-sm [overflow-wrap:anywhere]"} ${connected && !waits ? "text-success" : "text-muted-foreground"}`}>
      {text}
    </span>
  );
}

/** What you do in the call you're in, push-to-talk included, and how it goes. */
export function InCall() {
  const { t } = useTranslation();
  const [s, call] = useCall();
  return (
    <>
      <Status />
      <Controls />
      <Toggle variant="outline" pressed={s.ptt} onPressedChange={(v) => call.setPtt(v)}>
        {t("voice.ptt")}
      </Toggle>
      {s.ptt && <HoldToTalk />}
    </>
  );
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
  const few = !!people && people.length <= 4;
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div ref={region} role="status" aria-live="polite" className="sr-only" />
      <div className="flex-1 overflow-y-auto p-4">
        {q.isLoadingError ? (
          <p className="text-sm text-muted-foreground">{errorMessage(q.error)}</p>
        ) : !people ? (
          <Loading />
        ) : people.length ? (
          <div className="flex min-h-full flex-col justify-center">
            {here && <Stage people={people} />}
            <p className="mb-4 text-center text-sm text-muted-foreground">{t("voice.inChannel", { count: people.length })}</p>
            <People people={people} label={t("voice.people")} large={few} className={`flex flex-wrap justify-center gap-4 ${few ? "*:w-32 md:*:w-44" : "*:w-28"}`} />
          </div>
        ) : (
          <div className="flex h-full items-center justify-center">
            <EmptyState icon={Volume2} title={t("voice.empty")} description={t("voice.emptyDescription")} />
          </div>
        )}
      </div>
      {s.error && s.at === channel.id && <CallFailed className="mx-4 mb-2" />}
      <div role="group" aria-label={t("voice.controls")} className="grid border-t p-3 *:col-start-1 *:row-start-1">
        {/* The call's controls keep their room before Join, over them: joining moves nothing. */}
        <div className={`flex flex-wrap items-center justify-center gap-2 ${here ? "" : "invisible"}`}>
          <InCall />
        </div>
        {!here && (
          <div className="flex items-center justify-center gap-2">
            <Button onClick={() => void call.join(community.id, channel.id, channel.name)}>{t("voice.join")}</Button>
            <MicrophoneButton />
          </div>
        )}
      </div>
    </div>
  );
}

/** Mute, deafen, share a screen, the microphone's panel and leave: in the channel's page and in the bar. Deafened, you
 * are muted too. */
function Controls() {
  const { t } = useTranslation();
  const [s, call] = useCall();
  const muted = s.muted || s.deafened;
  return (
    <>
      <Toggle variant="outline" size="icon" aria-label={t("voice.mute")} pressed={muted} onPressedChange={(v) => call.mute(v)}>
        {muted ? <MicOff /> : <Mic />}
      </Toggle>
      <Toggle variant="outline" size="icon" aria-label={t("voice.deafen")} pressed={s.deafened} onPressedChange={(v) => call.deafen(v)}>
        {s.deafened ? <HeadphoneOff /> : <Headphones />}
      </Toggle>
      <ShareToggle />
      <MicrophoneButton />
      <Button variant="destructive" size="icon" aria-label={t("voice.leave")} onClick={() => call.leave()}>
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

/** How a call you made ends when the other doesn't answer: nothing failed. */
const unanswered = ["voice_declined", "voice_no_answer"];

/** Why the call failed or ended, until dismissed. */
export function CallFailed({ className }: { className: string }) {
  const { t } = useTranslation();
  const [s, call] = useCall();
  return (
    <div role="alert" className={`flex items-start gap-2 rounded-md border p-3 text-sm ${unanswered.includes(s.error ?? "") ? "" : "border-destructive/50"} ${className}`}>
      <p className="min-w-0 flex-1">{s.error && callError(t, s.error, s.params)}</p>
      <Button size="icon-xs" variant="ghost" aria-label={t("voice.dismiss")} className="-m-1" onClick={() => call.dismiss()}>
        <X />
      </Button>
    </div>
  );
}

/** The call, docked at the foot of the channel list or the page: where it is, and its controls; or why it failed. As a
 * strip, on phones, over an open channel, which hides that list. Nothing on the call's own page, which has them. */
export function VoiceBar({ strip }: { strip?: boolean }) {
  const { t } = useTranslation();
  const { channel: open } = useParams();
  const [s] = useCall();
  if (s.error && s.at !== open) return <CallFailed className={`m-2 ${strip ? "shrink-0 md:hidden" : ""}`} />;
  if (!s.channel || s.channel === open) return null;
  return (
    <section aria-label={t("voice.bar")} className={`shrink-0 p-2 ${strip ? "flex items-center gap-2 border-b md:hidden" : "space-y-2 border-t"}`}>
      <Link to={s.community ? `/c/${s.community}/${s.channel}` : `/d/${s.channel}`} className="block min-w-0 flex-1 px-1 text-sm hover:underline">
        <span className="block truncate font-medium">{s.name}</span>
        <Status bar />
      </Link>
      <div className="flex shrink-0 items-center gap-2">
        <Controls />
      </div>
    </section>
  );
}

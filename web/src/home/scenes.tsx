import { Bell, BellOff, BellRing, CornerUpLeft, Hash, Headphones, Link2, Mic, MicOff, PhoneOff, Volume2 } from "lucide-react";
import type { CSSProperties, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";

import { Markdown } from "@/lib/Markdown";

// The page's pictures: one made-up community seen by Karim, drawn as the app draws it. Its six members cast the 4 + 2
// votes of the hero, and five of them came by the owner's invite link. Each picture is one image to screen readers.

const people = ["Inès", "Karim", "Jo", "Mei", "Nadia", "Théo"] as const;
type Name = (typeof people)[number];
/** Ids whose avatars tell the six apart. */
const ids: Record<Name, string> = { Inès: "Inès-11653", Karim: "Karim-7623", Jo: "Jo-11394", Mei: "Mei-3632", Nadia: "Nadia-21648", Théo: "Théo-6476" };

function Avatar({ name, className }: { name: Name; className: string }) {
  return <PersonAvatar person={{ id: ids[name], name }} className={`bg-background ${className}`} />;
}

function Picture({ alt, className = "", children }: { alt: string; className?: string; children: ReactNode }) {
  return (
    <div role="img" aria-label={alt} className={className}>
      {children}
    </div>
  );
}

const card = "rounded-3xl border bg-background text-foreground";

/** When something comes into the hero's channel, in seconds. */
const at = (seconds: number) => ({ "--at": `${seconds}s` }) as CSSProperties;

type Line = { by: Name; minute: number; text: string; at: number; replyTo?: { by: Name; text: string } };

/** Who comes into the voice channel, between the messages. */
const joins: { name: Name; at: number }[] = [
  { name: "Inès", at: 1.3 },
  { name: "Théo", at: 2.7 },
  { name: "Karim", at: 4.1 },
];

/** The hero: a text channel filling up while people join the voice channel. */
export function LiveChannel() {
  const { t } = useTranslation();
  const lines: Line[] = [
    { by: "Inès", minute: 2, text: t("landing.club.vote"), at: 0.5 },
    { by: "Théo", minute: 3, text: t("landing.club.doors"), at: 1.9 },
    { by: "Mei", minute: 4, text: t("landing.club.cable"), at: 3.3, replyTo: { by: "Théo", text: t("landing.club.doors").replaceAll("`", "") } },
    { by: "Karim", minute: 5, text: t("landing.club.bag"), at: 4.7 },
  ];
  return (
    <Picture alt={t("landing.hero.alt")} className={`${card} flex overflow-hidden shadow-[0_24px_60px_-20px_rgb(46_33_20/0.55)]`}>
      <div className="hidden w-60 shrink-0 flex-col border-r bg-muted sm:flex">
        <div className="flex h-14 items-center border-b px-4 font-semibold">{t("landing.club.name")}</div>
        <div className="space-y-5 px-2 py-4 text-sm">
          <Channels title={t("community.textChannels")}>
            <ChannelRow name={t("landing.club.general")} />
            <ChannelRow name={t("landing.club.tuesday")} open />
            <ChannelRow name={t("landing.club.snacks")} unread />
          </Channels>
          <Channels title={t("community.voiceChannels")}>
            <ChannelRow voice name={t("landing.club.foyer")} />
            <div className="space-y-2.5 pt-1 pb-2 pl-9">
              {joins.map((p) => (
                <div key={p.name} style={at(p.at)} className="arrive flex items-center gap-2.5">
                  <Halo on={p.name === "Inès"}>
                    <Avatar name={p.name} className="size-6" />
                  </Halo>
                  {p.name}
                </div>
              ))}
            </div>
            <ChannelRow voice name={t("landing.club.booth")} />
          </Channels>
        </div>
      </div>
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-14 shrink-0 items-center gap-2 border-b px-4 font-semibold">
          <Hash className="size-4 text-muted-foreground" />
          {t("landing.club.tuesday")}
        </div>
        {/* On a phone, where the channel list has no room. */}
        <div className="flex h-12 items-center gap-2 border-b bg-muted px-4 text-sm sm:hidden">
          <Volume2 className="size-4 text-muted-foreground" />
          <span className="flex-1">{t("landing.club.foyer")}</span>
          {joins.map((p) => (
            <span key={p.name} style={at(p.at)} className="arrive">
              <Halo on={p.name === "Inès"}>
                <Avatar name={p.name} className="size-7" />
              </Halo>
            </span>
          ))}
        </div>
        <div className="flex flex-1 flex-col justify-end gap-4 px-4 pt-5 pb-3">
          {lines.map((l) => (
            <MessageLine key={l.minute} {...l} />
          ))}
          <div style={at(5.6)} className="arrive h-5 text-xs text-muted-foreground">
            {t("messages.typing", { count: 1, names: "Nadia" })}
          </div>
        </div>
        <div className="px-4 pb-4">
          <div className="truncate rounded-xl border px-4 py-2.5 text-sm text-muted-foreground">
            {t("messages.composer", { channel: t("landing.club.tuesday") })}
          </div>
        </div>
      </div>
    </Picture>
  );
}

function Channels({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div>
      <div className="px-2 pb-1.5 text-xs font-medium text-muted-foreground">{title}</div>
      {children}
    </div>
  );
}

function ChannelRow({ name, voice, open, unread }: { name: string; voice?: boolean; open?: boolean; unread?: boolean }) {
  const Icon = voice ? Volume2 : Hash;
  const tone = open ? "bg-foreground/10 font-medium" : unread ? "font-semibold" : "text-muted-foreground";
  return (
    <div className={`flex items-center gap-2 rounded-lg px-2 py-1.5 ${tone}`}>
      <Icon className="size-4 shrink-0 text-muted-foreground" />
      <span className="truncate">{name}</span>
    </div>
  );
}

function MessageLine({ by, minute, text, at: when, replyTo }: Line) {
  const { i18n } = useTranslation();
  const time = new Date(2026, 0, 4, 19, minute).toLocaleTimeString(i18n.language, { hour: "numeric", minute: "2-digit" });
  return (
    <div style={at(when)} className="arrive">
      {replyTo && (
        <div className="mb-1 flex items-center gap-1.5 pl-5 text-xs text-muted-foreground">
          <CornerUpLeft className="size-3.5 shrink-0 -scale-y-100" />
          <Avatar name={replyTo.by} className="size-4" />
          <span className="font-semibold">{replyTo.by}</span>
          <span className="truncate">{replyTo.text}</span>
        </div>
      )}
      <div className="flex gap-3">
        <Avatar name={by} className="size-9" />
        <div className="min-w-0 text-sm leading-5">
          <span className="font-semibold">{by}</span> <span className="ml-1 text-xs text-muted-foreground">{time}</span>
          <div>
            <Markdown text={text} />
          </div>
        </div>
      </div>
    </div>
  );
}

function Halo({ on, children }: { on: boolean; children: ReactNode }) {
  return (
    <span className={`block rounded-[27%] ring-offset-2 ring-offset-background ${on ? "shadow-[0_0_12px_4px_var(--success)] ring-2 ring-success" : ""}`}>
      {children}
    </span>
  );
}

/** The voice channel's page, with the three who joined in the hero. */
export function VoiceRoom() {
  const { t } = useTranslation();
  const control = "grid size-11 place-items-center rounded-xl border";
  return (
    <Picture alt={t("landing.voice.alt")} className={`${card} overflow-hidden`}>
      <div className="flex h-14 items-center gap-2 border-b px-5 font-semibold">
        <Volume2 className="size-4 text-muted-foreground" />
        {t("landing.club.foyer")}
        <span className="ml-auto text-sm font-normal text-muted-foreground">{t("voice.inChannel", { count: joins.length })}</span>
      </div>
      <div className="grid grid-cols-3 gap-2 px-4 py-12 sm:py-16">
        {joins.map(({ name }) => (
          <div key={name} className="flex flex-col items-center gap-4">
            <Halo on={name === "Inès"}>
              <Avatar name={name} className="size-20 sm:size-24" />
            </Halo>
            <span className="flex items-center gap-1.5">
              {name}
              {name === "Théo" && <MicOff className="size-4 text-muted-foreground" />}
            </span>
          </div>
        ))}
      </div>
      <div className="flex flex-wrap items-center justify-center gap-2 border-t bg-muted p-4 text-sm font-medium">
        <span className={control}>
          <Mic className="size-4" />
        </span>
        <span className={control}>
          <Headphones className="size-4" />
        </span>
        <span className={`${control} text-destructive`}>
          <PhoneOff className="size-4" />
        </span>
        <span className="grid h-11 place-items-center rounded-xl border px-4">{t("voice.ptt")}</span>
      </div>
    </Picture>
  );
}

/** A push, and the bells it comes from. */
export function Bells() {
  const { t } = useTranslation();
  const levels = [
    { name: t("landing.club.tuesday"), icon: BellRing, level: t("notify.all") },
    { name: t("landing.club.general"), icon: Bell, level: t("notify.mentions") },
    { name: t("landing.club.snacks"), icon: BellOff, level: t("notify.none") },
  ];
  return (
    <Picture alt={t("landing.notify.alt")} className="flex flex-col">
      <div className="relative z-10 mr-6 flex items-start gap-3 rounded-2xl bg-[#ff9f1c] p-4 text-[#2e2114] shadow-[0_16px_40px_-16px_rgb(46_33_20/0.6)] sm:mr-16">
        <img src="/icon.svg" alt="" className="size-10 shrink-0 rounded-lg" />
        <div className="min-w-0 text-sm leading-snug">
          <div className="font-semibold">{t("landing.notify.push")}</div>
          <div className="mt-1">{t("landing.club.cable")}</div>
        </div>
      </div>
      <div className={`${card} -mt-5 ml-6 px-5 pt-9 pb-3 sm:ml-16`}>
        {levels.map(({ name, icon: Icon, level }) => (
          <div key={name} className="flex items-center gap-3 border-b py-4 last:border-0">
            <Hash className="size-4 shrink-0 text-muted-foreground" />
            <span className="flex-1 font-medium">{name}</span>
            <span className="text-sm text-muted-foreground">{level}</span>
            <Icon className="size-4 shrink-0" />
          </div>
        ))}
      </div>
    </Picture>
  );
}

/** The owner's invite link, and who came by it. */
export function InviteAndMembers() {
  const { t, i18n } = useTranslation();
  const expires = new Date(2026, 0, 11).toLocaleDateString(i18n.language, { day: "numeric", month: "long" });
  const roles: Partial<Record<Name, string>> = { Inès: t("roles.owner"), Karim: t("roles.admin") };
  return (
    <Picture alt={t("landing.invite.alt")} className={`${card} overflow-hidden`}>
      <div className="border-b bg-muted p-5">
        <div className="flex items-center gap-3 rounded-xl border bg-background px-4 py-3">
          <Link2 className="size-4 shrink-0 text-primary" />
          <span className="truncate font-mono text-sm">chat.example/i/K7QM2XVDR4TNBWPL3YHSEJ5ZCF</span>
          <span className="ml-auto shrink-0 text-sm font-medium text-primary">{t("invites.copy")}</span>
        </div>
        <div className="mt-3 text-sm text-muted-foreground">
          {t("invites.usesOf", { count: people.length - 1, max: 10 })} · {t("invites.expires", { date: expires })}
        </div>
      </div>
      <div className="p-5">
        <div className="text-sm font-medium text-muted-foreground">{t("invite.members", { count: people.length })}</div>
        <div className="mt-2 grid gap-x-8 sm:grid-cols-2">
          {people.map((name) => (
            <div key={name} className="flex items-center gap-3 py-2">
              <Avatar name={name} className="size-9" />
              <span className="font-medium">{name}</span>
              {roles[name] && <span className="ml-auto rounded-full bg-muted px-2.5 py-1 text-xs font-medium">{roles[name]}</span>}
            </div>
          ))}
        </div>
      </div>
    </Picture>
  );
}

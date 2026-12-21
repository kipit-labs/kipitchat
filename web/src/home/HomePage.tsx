import { useMemo, type ReactNode } from "react";
import { I18nextProvider, useTranslation } from "react-i18next";

import { FlagFR, FlagGB } from "./flags";
import { translations, type Language } from "./i18n";
import { Bells, InviteAndMembers, LiveChannel, VoiceRoom } from "./scenes";

/** Each language is named in itself, so it can be found whatever is shown. */
const languages = [
  { value: "en", label: "English", flag: FlagGB },
  { value: "fr", label: "Français", flag: FlagFR },
] as const;

/** The home page in lang, prerendered. open: anyone may create an account, so the page offers it. */
export function HomePage({ lang, open }: { lang: Language; open: boolean }) {
  const i18n = useMemo(() => translations(lang), [lang]);
  return (
    <I18nextProvider i18n={i18n}>
      <Page open={open} />
    </I18nextProvider>
  );
}

function Page({ open }: { open: boolean }) {
  const { t } = useTranslation();
  return (
    <div className="overflow-x-clip bg-background font-sans text-foreground antialiased">
      <Header open={open} />
      <main>
        <Hero open={open} />
        <Section title={t("landing.voice.title")} picture={<VoiceRoom />}>
          <p>{t("landing.voice.join")}</p>
          <p>{t("landing.voice.controls")}</p>
        </Section>
        <Section title={t("landing.notify.title")} picture={<Bells />} flip>
          <p>{t("landing.notify.levels")}</p>
          <p>{t("landing.notify.unreads")}</p>
        </Section>
        <Section title={t("landing.invite.title")} picture={<InviteAndMembers />}>
          <p>{t("landing.invite.link")}</p>
          <p>{t("landing.invite.roles")}</p>
        </Section>
        <Details />
        <Closing open={open} />
      </main>
      <Footer />
    </div>
  );
}

const edge = "mx-auto max-w-7xl px-5 sm:px-10";
const button = "inline-block rounded-full px-6 py-3 font-semibold hover:opacity-90";
const heading = "font-display text-[clamp(2rem,4vw,3.25rem)] leading-[1.02] font-bold tracking-[-0.03em] text-balance";

function Header({ open }: { open: boolean }) {
  const { t, i18n } = useTranslation();
  return (
    <header className="relative z-10 mx-2 mt-2 text-on-bubble sm:mx-4 sm:mt-4">
      <div className={`${edge} flex h-20 items-center justify-between gap-3`}>
        <a href="/" className="flex items-center gap-2.5 rounded-md font-display text-xl font-bold tracking-tight">
          <img src="/icon.svg" alt="" className="size-8 rounded-lg dark:ring-1 dark:ring-white/20" />
          <span className="max-[25rem]:sr-only">kipitchat</span>
        </a>
        <nav className="flex items-center gap-1 text-sm font-semibold" aria-label={t("landing.account")}>
          {/* Plain links: the server remembers the choice and serves the page in that language. */}
          {languages.map(({ value, label, flag: Flag }) => (
            <a
              key={value}
              href={`/?lang=${value}`}
              hrefLang={value}
              lang={value}
              aria-label={label}
              title={label}
              aria-current={i18n.language === value ? "true" : undefined}
              className="grid h-9 w-10 place-items-center rounded-full hover:bg-on-bubble/10 aria-[current]:bg-on-bubble/15"
            >
              <Flag className="h-3 w-4.5 rounded-[2px]" />
            </a>
          ))}
          <a href="/login" className="rounded-full px-3 py-2 whitespace-nowrap hover:bg-on-bubble/10 sm:px-4">
            {t("landing.signIn")}
          </a>
          {open && (
            <a href="/register" className="hidden rounded-full bg-(--bubble-button) px-4 py-2 whitespace-nowrap text-(--bubble-button-text) hover:opacity-90 sm:block">
              {t("landing.createAccount")}
            </a>
          )}
        </nav>
      </div>
    </header>
  );
}

/** The corner a speech bubble points with, as on the icon. */
function Tail({ className }: { className: string }) {
  return (
    <svg viewBox="0 0 64 56" className={`absolute h-14 w-16 ${className}`} fill="currentColor" aria-hidden>
      <path d="M0 0h64L10 54Q0 62 0 48Z" />
    </svg>
  );
}

function Hero({ open }: { open: boolean }) {
  const { t } = useTranslation();
  return (
    <section className="relative mx-2 -mt-20 mb-20 rounded-[2rem] bg-bubble text-on-bubble sm:mx-4 lg:mb-32 lg:rounded-[2.75rem]">
      <div className={`${edge} grid grid-cols-1 gap-10 pt-28 pb-5 sm:pb-10 lg:grid-cols-[5fr_7fr] lg:gap-14 lg:pt-32 lg:pb-0`}>
        <div className="lg:pt-6 lg:pb-28">
          <h1 className="font-display text-[clamp(3rem,6vw,5.5rem)] leading-[0.94] font-extrabold tracking-[-0.04em] text-balance">
            {t("landing.hero.title")}
          </h1>
          <p className="mt-6 max-w-[32rem] text-lg leading-relaxed text-pretty">{t("landing.hero.text")}</p>
          <div className="mt-8 flex flex-wrap items-center gap-2">
            {open && (
              <a href="/register" className={`${button} bg-(--bubble-button) text-(--bubble-button-text)`}>
                {t("landing.createAccount")}
              </a>
            )}
            <a href="/login" className={open ? "rounded-full px-5 py-3 font-semibold hover:bg-on-bubble/10" : `${button} bg-(--bubble-button) text-(--bubble-button-text)`}>
              {t("landing.signIn")}
            </a>
          </div>
        </div>
        <div>
          <LiveChannel />
        </div>
      </div>
      <Tail className="top-[calc(100%-1px)] left-10 text-bubble sm:left-20" />
    </section>
  );
}

function Section({ title, children, picture, flip }: { title: string; children: ReactNode; picture: ReactNode; flip?: boolean }) {
  return (
    <section className={`${edge} grid grid-cols-1 items-center gap-10 py-14 lg:grid-cols-12 lg:gap-12 lg:py-20`}>
      <div className={flip ? "lg:order-2 lg:col-span-5 lg:col-start-8" : "lg:col-span-5"}>
        <h2 className={heading}>{title}</h2>
        <div className="mt-5 space-y-4 text-lg leading-relaxed text-pretty text-muted-foreground">{children}</div>
      </div>
      <div className={flip ? "lg:order-1 lg:col-span-6" : "lg:col-span-6 lg:col-start-7"}>{picture}</div>
    </section>
  );
}

// Translated under landing.details.<key>.
const details = ["messages", "install", "friends", "server"] as const;

function Details() {
  const { t } = useTranslation();
  return (
    <section className={`${edge} py-14 lg:py-20`}>
      <h2 className={heading}>{t("landing.details.title")}</h2>
      <dl className="mt-10 grid gap-x-10 gap-y-8 sm:grid-cols-2 lg:grid-cols-4">
        {details.map((d) => (
          <div key={d} className="border-t pt-5">
            <dt className="font-display text-xl font-semibold tracking-tight">{t(`landing.details.${d}.term`)}</dt>
            <dd className="mt-2 leading-relaxed text-muted-foreground">{t(`landing.details.${d}.text`)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

function Closing({ open }: { open: boolean }) {
  const { t } = useTranslation();
  return (
    <section className="relative mx-2 mt-10 mb-24 rounded-[2rem] bg-reply text-on-reply sm:mx-4 lg:rounded-[2.75rem]">
      <div className={`${edge} py-20 lg:py-28`}>
        <h2 className="font-display text-[clamp(2.75rem,7vw,6rem)] leading-[0.94] font-extrabold tracking-[-0.04em] text-balance">
          {t("landing.closing.title")}
        </h2>
        <p className="mt-6 max-w-[34rem] text-lg leading-relaxed text-pretty">{t(open ? "landing.closing.open" : "landing.closing.closed")}</p>
        <div className="mt-8 flex flex-wrap items-center gap-2">
          {open && (
            <a href="/register" className={`${button} bg-on-reply text-reply`}>
              {t("landing.createAccount")}
            </a>
          )}
          <a href="/login" className={open ? "rounded-full px-5 py-3 font-semibold hover:bg-on-reply/10" : `${button} bg-on-reply text-reply`}>
            {t("landing.signIn")}
          </a>
        </div>
      </div>
      <Tail className="top-[calc(100%-1px)] right-10 -scale-x-100 text-reply sm:right-20" />
    </section>
  );
}

function Footer() {
  const { t } = useTranslation();
  return (
    <footer className={`${edge} flex flex-wrap items-center justify-between gap-4 py-8 text-sm text-muted-foreground`}>
      <span className="flex items-center gap-2">
        <img src="/icon.svg" alt="" className="size-5 rounded dark:ring-1 dark:ring-white/20" />
        kipitchat
      </span>
      <a href="https://github.com/kipit-labs/kipitchat" className="rounded underline-offset-4 hover:text-foreground hover:underline">
        {t("landing.source")}
      </a>
    </footer>
  );
}

import { useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, ShieldCheck } from "lucide-react";
import { useEffect, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { usePageFocus } from "@kipit-labs/kipitidy/page-focus";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { Separator } from "@kipit-labs/kipitidy/separator";

import { isAdmin } from "@/lib/api";
import { useFriendsOn, useMe } from "@/lib/auth";
import { useOnline } from "@/lib/online";
import { pictureSrc } from "@/lib/picture";
import { rebindPush } from "@/lib/push";
import { usePageScroll } from "@/lib/scroll";
import { DemoBanner } from "@/demo/DemoBanner";
import { CommunityRail, HomeLink, RailLink } from "@/features/communities/Rail";
import { SocialProvider } from "@/features/friends/SocialProvider";
import { KeepBlocked } from "@/features/messages/blocked";
import { SocketProvider } from "@/features/messages/SocketProvider";
import { CallProvider } from "@/features/voice/CallProvider";
import { IncomingCall } from "@/features/voice/DirectCall";
import { VoiceBar } from "@/features/voice/Voice";

/**
 * The signed-in app. From md (768px) the community rail stays on the left of every page, the community's columns
 * beside it, or your conversations (Directs). On phones one column at a time: the rail and the channels first, any other page full screen with
 * its way back.
 */
export function Layout() {
  const { t } = useTranslation();
  const me = useMe();
  const friends = useFriendsOn();
  const online = useOnline();
  const { pathname } = useLocation();
  const qc = useQueryClient();
  useEffect(() => {
    // Best effort: the switch on the account page shows whether it took.
    rebindPush()
      .then(() => qc.invalidateQueries({ queryKey: ["push"] }))
      .catch(() => {});
  }, [qc]);
  // On phones the rail shows with a community's channels (or none chosen), every other page full screen.
  const home = pathname === "/" || /^\/c\/[^/]+$/.test(pathname);
  // A community's pages, invites and conversations name it themselves.
  const title =
    pathname.startsWith("/admin")
      ? t("nav.admin")
      : pathname.startsWith("/friends")
        ? t(friends ? "friends.title" : "friends.member")
        : pathname === "/settings"
          ? t("nav.settings")
          : undefined;
  usePageTitle(title);
  // The admin's pages are one, with a menu: going through it leaves the focus there.
  usePageFocus(pathname.startsWith("/admin") ? "/admin" : pathname);
  return (
    <div className="flex h-svh overflow-hidden pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)]">
      <nav
        aria-label={t("nav.main")}
        className={`${home ? "flex" : "hidden md:flex"} w-18 shrink-0 flex-col items-center gap-2 border-r bg-sidebar py-3`}
      >
        <HomeLink />
        <Separator className="w-8!" />
        <CommunityRail />
        {isAdmin(me) && (
          <RailLink to="/admin" label={t("nav.admin")}>
            <ShieldCheck />
          </RailLink>
        )}
        <RailLink to="/settings" label={t("nav.settings")}>
          <PersonAvatar person={me} src={pictureSrc(me.id, me.picture)} className="size-8" />
        </RailLink>
        <span className="text-[10px] text-muted-foreground tabular-nums">v{__APP_VERSION__}</span>
      </nav>
      <main className="flex min-w-0 flex-1 flex-col">
        {import.meta.env.MODE === "demo" && <DemoBanner />}
        {/* Kept on screen so the change is read out; what the app showed stays, said to be maybe out of date. */}
        <p role="status" className="shrink-0 bg-muted text-center text-sm">
          {!online && <span className="block px-4 py-1.5">{t("errors.offlineStale")}</span>}
        </p>
        <SocketProvider>
          <CallProvider>
            <SocialProvider>
              <KeepBlocked />
              <IncomingCall />
              <Outlet />
            </SocialProvider>
          </CallProvider>
        </SocketProvider>
      </main>
    </div>
  );
}

/** A page beside the rail, scrolling on its own, the call docked under it; on phones, where it is full screen, under
 * the way back, one level up. bar: a top bar of the page's own, at every width, in the place of the way back. */
export function Page({ children, back = "/", bar }: { children: ReactNode; back?: string; bar?: ReactNode }) {
  const { t } = useTranslation();
  const scroller = usePageScroll();
  return (
    <>
      {bar ?? (
        <header className="flex h-12 shrink-0 items-center border-b px-2 md:hidden">
          <Button asChild variant="ghost" size="sm">
            <Link to={back}>
              <ArrowLeft data-icon="inline-start" />
              {t("nav.back")}
            </Link>
          </Button>
        </header>
      )}
      <div ref={scroller} className="flex-1 overflow-y-auto">
        <div className="mx-auto w-full max-w-5xl px-4 pt-6 pb-8 lg:px-8">
          {children}
        </div>
      </div>
      <VoiceBar />
    </>
  );
}

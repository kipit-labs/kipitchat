import { useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, ShieldCheck } from "lucide-react";
import { useEffect, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { Separator } from "@kipit-labs/kipitidy/separator";

import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { focusHeading } from "@/lib/focus";
import { useOnline } from "@/lib/online";
import { rebindPush } from "@/lib/push";
import { setTitle } from "@/lib/title";
import { CommunityRail, HomeLink, RailLink } from "@/features/communities/Rail";
import { SocialProvider } from "@/features/friends/SocialProvider";
import { SocketProvider } from "@/features/messages/SocketProvider";
import { useTitleBadge } from "@/features/messages/unreads";
import { CallProvider } from "@/features/voice/CallProvider";
import { IncomingCall } from "@/features/voice/DirectCall";
import { VoiceBar } from "@/features/voice/Voice";

/**
 * The signed-in app. From lg (1024px) the community rail stays on the left of every page, the community's columns
 * beside it, or your conversations (Directs). On phones one column at a time: the rail and the channels first, any other page full screen with
 * its way back.
 */
export function Layout() {
  const { t } = useTranslation();
  const me = useMe();
  const online = useOnline();
  const { pathname } = useLocation();
  useTitleBadge();
  const qc = useQueryClient();
  useEffect(() => {
    // Best effort: the switch on the account page shows whether it took.
    rebindPush()
      .then(() => qc.invalidateQueries({ queryKey: ["push"] }))
      .catch(() => {});
  }, [qc]);
  // On phones the rail shows with a community's channels (or none chosen), every other page full screen.
  const home = pathname === "/" || /^\/c\/[^/]+$/.test(pathname);
  const main = useRef<HTMLElement>(null);
  const first = useRef(true);
  // The page names the tab; a page swapped in takes the focus to its heading, as a page load would leave it at the
  // top, so screen readers say where they are and the keyboard starts there.
  // A community's pages, invites and conversations name it themselves.
  const title =
    pathname.startsWith("/admin")
      ? t("nav.admin")
      : pathname.startsWith("/friends")
        ? t("friends.title")
        : pathname === "/settings"
          ? t("nav.settings")
          : null;
  useEffect(() => {
    if (title !== null) setTitle(title);
  }, [title]);

  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    focusHeading(main.current);
  }, [pathname]);
  return (
    <div className="flex h-svh overflow-hidden pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)]">
      <nav
        aria-label={t("nav.main")}
        className={`${home ? "flex" : "hidden lg:flex"} w-18 shrink-0 flex-col items-center gap-2 border-r bg-sidebar py-3`}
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
          <PersonAvatar person={me} className="size-8" />
        </RailLink>
        <span className="text-[10px] text-muted-foreground tabular-nums">v{__APP_VERSION__}</span>
      </nav>
      <main ref={main} className="flex min-w-0 flex-1 flex-col outline-none [&_h1]:outline-none">
        {/* Kept on screen so the change is read out; what the app showed stays, said to be maybe out of date. */}
        <p role="status" className="shrink-0 bg-muted text-center text-sm">
          {!online && <span className="block px-4 py-1.5">{t("errors.offlineStale")}</span>}
        </p>
        <SocketProvider>
          <CallProvider>
            <SocialProvider>
              <IncomingCall />
              <Outlet />
            </SocialProvider>
          </CallProvider>
        </SocketProvider>
      </main>
    </div>
  );
}

/** A page beside the rail, scrolling on its own, the call docked under it; on phones, where it is full screen, with
 * the way back first. */
export function Page({ children, back = "/" }: { children: ReactNode; back?: string }) {
  const { t } = useTranslation();
  return (
    <>
      <div className="flex-1 overflow-y-auto">
        <div className="mx-auto w-full max-w-5xl px-4 pt-6 pb-8 lg:px-8">
          <Button asChild variant="ghost" size="sm" className="mb-4 -ml-2 lg:hidden">
            <Link to={back}>
              <ArrowLeft data-icon="inline-start" />
              {t("nav.back")}
            </Link>
          </Button>
          {children}
        </div>
      </div>
      <VoiceBar />
    </>
  );
}

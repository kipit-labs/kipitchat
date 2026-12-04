import { ArrowLeft, ShieldCheck } from "lucide-react";
import { useEffect, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { Separator } from "@kipit-labs/kipitidy/separator";

import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { CommunityRail, RailLink } from "@/features/communities/Rail";

/**
 * The signed-in app. From lg (1024px) the community rail stays on the left of every page, the community's columns
 * beside it (Home). On phones one column at a time: the rail and the channels first, any other page full screen with
 * its way back.
 */
export function Layout() {
  const { t } = useTranslation();
  const me = useMe();
  const { pathname } = useLocation();
  // On phones the rail shows with a community's channels (or none chosen), every other page full screen.
  const home = pathname === "/" || /^\/c\/[^/]+$/.test(pathname);
  const main = useRef<HTMLElement>(null);
  const first = useRef(true);
  // The page names the tab; a page swapped in takes the focus to its heading, as a page load would leave it at the
  // top, so screen readers say where they are and the keyboard starts there.
  // A community's pages and invites name it themselves.
  const title =
    pathname === "/" ? "" : pathname.startsWith("/admin") ? t("nav.admin") : pathname === "/settings" ? t("nav.settings") : null;
  useEffect(() => {
    if (title !== null) document.title = title ? `${title} · kipitchat` : "kipitchat";
  }, [title]);

  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    // The first heading shown: on phones a channel's, its community's column being hidden.
    const headings = [...(main.current?.querySelectorAll<HTMLElement>("h1, h2") ?? [])];
    const heading = headings.find((h) => h.getClientRects().length > 0) ?? main.current;
    heading?.setAttribute("tabindex", "-1");
    heading?.focus({ preventScroll: true });
  }, [pathname]);
  return (
    <div className="flex h-svh overflow-hidden pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)]">
      <nav
        aria-label={t("nav.main")}
        className={`${home ? "flex" : "hidden lg:flex"} w-18 shrink-0 flex-col items-center gap-2 border-r bg-sidebar py-3`}
      >
        <RailLink to="/" label={t("nav.home")}>
          <img src="/icon.svg" alt="" className="size-10" />
        </RailLink>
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
      </nav>
      <main ref={main} className="flex min-w-0 flex-1 flex-col outline-none [&_h1]:outline-none">
        <Outlet />
      </main>
    </div>
  );
}

/** A page beside the rail, scrolling on its own; on phones, where it is full screen, with the way back first. */
export function Page({ children, back = "/" }: { children: ReactNode; back?: string }) {
  const { t } = useTranslation();
  return (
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
  );
}

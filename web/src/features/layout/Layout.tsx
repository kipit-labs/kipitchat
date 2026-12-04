import { ArrowLeft, ShieldCheck } from "lucide-react";
import { useEffect, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, NavLink, Outlet, useLocation } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { Separator } from "@kipit-labs/kipitidy/separator";
import { Tip } from "@kipit-labs/kipitidy/tooltip";

import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";

const railLink = "aria-[current=page]:bg-sidebar-accent aria-[current=page]:text-sidebar-accent-foreground";

/**
 * The signed-in app. From lg (1024px) the community rail stays on the left of every page, the community's columns
 * beside it (Home). On phones one column at a time: the rail and the channels first, any other page full screen with
 * its way back.
 */
export function Layout() {
  const { t } = useTranslation();
  const me = useMe();
  const { pathname } = useLocation();
  const home = pathname === "/";
  const main = useRef<HTMLElement>(null);
  const first = useRef(true);
  // The page names the tab; a page swapped in takes the focus to its heading, as a page load would leave it at the
  // top, so screen readers say where they are and the keyboard starts there.
  const title = home ? "" : t(pathname.startsWith("/admin") ? "nav.admin" : "nav.settings");
  useEffect(() => {
    document.title = title ? `${title} · kipitchat` : "kipitchat";
  }, [title]);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    const heading = main.current?.querySelector("h1") ?? main.current;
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
        {/* The communities go here (phase 2). */}
        <div className="flex-1" />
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

/** An icon link of the rail, named by label, which its tooltip shows. */
function RailLink({ to, label, children }: { to: string; label: string; children: ReactNode }) {
  return (
    <Tip content={label} side="right">
      <Button asChild size="icon-lg" variant="ghost" className={railLink}>
        <NavLink to={to} end={to === "/"} aria-label={label}>
          {children}
        </NavLink>
      </Button>
    </Tip>
  );
}

/** A page beside the rail, scrolling on its own; on phones, where it is full screen, with the way back first. */
export function Page({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <div className="flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-5xl px-4 pt-6 pb-8 lg:px-8">
        <Button asChild variant="ghost" size="sm" className="mb-4 -ml-2 lg:hidden">
          <Link to="/">
            <ArrowLeft data-icon="inline-start" />
            {t("nav.back")}
          </Link>
        </Button>
        {children}
      </div>
    </div>
  );
}

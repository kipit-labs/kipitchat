import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { matchPath, Navigate, useLocation, useNavigate } from "react-router";
import {
  AcceptInvite,
  AccountsProvider,
  ConfirmEmail,
  ForgotPassword,
  LinkAccount,
  NewRecoveryCodes,
  Register,
  ResetPassword,
  SecondStep,
  Setup,
  SignIn,
  VerifyEmail,
} from "@kipit-labs/accounts";
import { Button } from "@kipit-labs/kipitidy/button";
import { Loading } from "@kipit-labs/kipitidy/loading";

import { isLanguage, setLanguage } from "@/i18n";
import { fetcher } from "@/lib/api";
import { authQuery, signedOutPaths, signInPath } from "@/lib/auth";
import { useOnline } from "@/lib/online";
import { pictureSrc } from "@/lib/picture";

import { SignedOutInvite } from "./features/communities/SignedOutInvite";
import { Layout } from "./features/layout/Layout";
import { forgetOthers } from "./features/communities/lastChannel";
import { clearDrafts } from "./features/messages/drafts";

const onLanguage = (lng: string) => isLanguage(lng) && setLanguage(lng);

/** The accounts package's pages on kipitchat's router and requests; with a provider, it is the home one. */
export function App() {
  const navigate = useNavigate();
  const auth = useQuery(authQuery).data;
  const home = auth?.oidc
    ? { name: new URL(auth.oidc).host, start: "/api/auth/oidc/start", account: auth.account }
    : undefined;
  return (
    <AccountsProvider
      appName="kipitchat"
      logo={
        <span className="flex items-center justify-center gap-2 font-heading text-lg font-semibold">
          <img src="/icon.svg" alt="" className="size-7" />
          kipitchat
        </span>
      }
      navigate={(href, options) => void navigate(href, options)}
      fetcher={fetcher}
      home={home}
      paths={{ signIn: signInPath, audit: (email) => `/admin/audit?${new URLSearchParams(email ? { email } : {})}` }}
      providers={false}
      usernames={false}
      onLanguage={onLanguage}
      picture={(u) => pictureSrc(u.id, u.picture)}
    >
      <Screen />
      <NewRecoveryCodes />
    </AccountsProvider>
  );
}

/** Shows the sign-in screen the auth state calls for, else the app. */
function Screen() {
  const { t } = useTranslation();
  const auth = useQuery(authQuery);
  const { pathname } = useLocation();
  const online = useOnline();
  const language = auth.data?.user?.language;
  // The account's language follows the user across devices.
  useEffect(() => {
    if (isLanguage(language)) setLanguage(language);
  }, [language]);
  // Signed out, or someone else signed in: nobody else sees what was being written.
  useEffect(() => clearDrafts, [auth.data?.user?.id]);
  // Nor which channels they had open.
  const known = !!auth.data;
  const me = auth.data?.user?.id;
  useEffect(() => {
    if (known) forgetOthers(me);
  }, [known, me]);
  // Opened offline (the shell kept by sw.js), the app starts once the connection is back.
  const { isError, refetch } = auth;
  useEffect(() => {
    if (online && isError) void refetch();
  }, [online, isError, refetch]);

  const offline = !online && !auth.data;
  if (auth.isPending && !offline) return <Loading className="min-h-svh items-center" />;
  // A check that fails later (the server restarting) leaves the app, a call and a draft in it as they are.
  if (!auth.data)
    return (
      <div className="flex min-h-svh flex-col items-center justify-center gap-4 p-4 text-center">
        <p role={offline ? "status" : undefined}>{t(offline ? "errors.offline" : "errors.network")}</p>
        <Button variant="outline" onClick={() => auth.refetch()}>
          {t("common.retry")}
        </Button>
      </div>
    );
  const { setupRequired, registrationOpen, mfa, user } = auth.data;
  // An emailed link works signed in too: it may be another account's, or the person's on a shared device.
  if (pathname === "/reset-password") return <ResetPassword />;
  if (pathname === "/verify-email") return <VerifyEmail />;
  if (pathname === "/confirm-email" && !setupRequired) return <ConfirmEmail />;
  if (pathname === "/invite") return <AcceptInvite />;
  if (!user) {
    if (setupRequired) return <Setup />;
    if (mfa?.length) return <SecondStep methods={mfa} />;
    if (pathname === "/link-account") return <LinkAccount />;
    if (pathname === "/forgot-password") return <ForgotPassword />;
    if (pathname === "/register" && registrationOpen) return <Register />;
    const invite = matchPath("/i/:code", pathname)?.params.code;
    if (invite) return <SignedOutInvite code={invite} />;
    return <SignIn />;
  }
  if (signedOutPaths.includes(pathname)) return <Navigate to="/" replace />;
  return <Layout />;
}

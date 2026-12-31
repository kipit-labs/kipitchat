import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "next-themes";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, Navigate, RouterProvider } from "react-router";
import { toast } from "sonner";
import { noteStepUp } from "@kipit-labs/accounts";
import { setPageTitle } from "@kipit-labs/kipitidy/page-title";
import { Toaster } from "@kipit-labs/kipitidy/sonner";
import { TooltipProvider } from "@kipit-labs/kipitidy/tooltip";
import { listenForInstall } from "@kipit-labs/kipitidy/use-install";

import "./index.css";
import i18n from "./i18n";
import { App } from "./App";
import { ApiError } from "./lib/api";
import { errorMessage } from "./lib/errors";
import { AdminAudit, AdminLayout, AdminMembers } from "./features/admin/Admin";
import { Community } from "./features/communities/Community";
import { Invite } from "./features/communities/Invite";
import { CommunitySettings } from "./features/communities/settings/Settings";
import { Directs } from "./features/directs/Directs";
import { Friends } from "./features/friends/Friends";
import { Theme } from "./features/layout/Theme";
import { Me } from "./features/me/Me";

// A 401 anywhere means the session (or the sign-in waiting for its second step) is gone: re-check auth to show the
// sign-in. An admin action asking for a fresh second factor turns the admin pages to asking for one.
const onError = (err: Error) => {
  if (err instanceof ApiError && err.status === 401) void queryClient.invalidateQueries({ queryKey: ["auth"] });
  noteStepUp(queryClient, err);
};
declare module "@tanstack/react-query" {
  interface Register {
    // error: the toast title when the mutation fails. false when the caller shows the error itself.
    mutationMeta: { error?: string | false };
  }
}

const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({
    onError: (err, _vars, _ctx, mutation) => {
      onError(err);
      const title = mutation.meta?.error;
      if (title !== false) toast.error(title ?? i18n.t("errors.generic"), { description: errorMessage(err) });
    },
  }),
  defaultOptions: {
    queries: { retry: (n, err) => !(err instanceof ApiError && err.status < 500) && n < 2 },
  },
});

const router = createBrowserRouter([
  {
    path: "/",
    element: <App />,
    children: [
      { index: true, element: <Directs /> },
      { path: "d/:channel", element: <Directs /> },
      { path: "d/with/:person", element: <Directs /> },
      { path: "friends/:person?", element: <Friends /> },
      { path: "settings", element: <Me /> },
      { path: "c/:community", element: <Community /> },
      { path: "c/:community/settings", element: <CommunitySettings /> },
      { path: "c/:community/:channel", element: <Community /> },
      { path: "i/:code", element: <Invite /> },
      {
        path: "admin",
        element: <AdminLayout />,
        children: [
          { index: true, element: <AdminMembers /> },
          { path: "invites", element: <Navigate to="/admin" replace /> }, // a page of its own once
          { path: "audit", element: <AdminAudit /> },
        ],
      },
      { path: "*", element: <Navigate to="/" replace /> },
    ],
  },
], { basename: import.meta.env.BASE_URL.replace(/\/$/, "") || undefined }); // the demo's is a folder

// The card was kipitchat's own once, hidden under this key: who hid it doesn't see it again.
try {
  if (localStorage.getItem("kipitchat.install-dismissed")) localStorage.setItem("kipitidy.install-dismissed", "1");
} catch {
  // Storage blocked: nothing was kept.
}
setPageTitle({ app: "kipitchat" });
listenForInstall(); // the browser's install prompt can come before the card mounts

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <QueryClientProvider client={queryClient}>
        <Theme />
        <TooltipProvider>
          <RouterProvider router={router} />
          <Toaster position="top-center" />
        </TooltipProvider>
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>,
);

// A tap on a notification: its page opens here, without a page load, which would end the call. Said back, or the worker
// loads the page itself (public/sw.js).
navigator.serviceWorker?.addEventListener("message", (e: MessageEvent<{ open?: string }>) => {
  if (!e.data?.open) return;
  e.ports[0]?.postMessage(true);
  void router.navigate(e.data.open);
});

// Keeps the app shell for opening with no signal, and shows pushes (public/sw.js); the demo has its own.
if (import.meta.env.PROD && import.meta.env.MODE !== "demo" && "serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});

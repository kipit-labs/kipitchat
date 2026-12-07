import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { useNavigate } from "react-router";
import { SocialProvider as Provider } from "@kipit-labs/social";

import { fetcher } from "@/lib/api";
import { authQuery } from "@/lib/auth";

import { friendPath } from "./link";

/** The shared friends UI on kipitchat's routes and session. */
export function SocialProvider({ children }: { children: ReactNode }) {
  const navigate = useNavigate();
  const me = useQuery(authQuery).data?.user?.id;
  return (
    <Provider
      apiBase="/api/social"
      appName="kipitchat"
      href={(person) => friendPath(person.id)}
      viewerId={me}
      navigate={(href) => void navigate(href)}
      fetcher={fetcher}
    >
      {children}
    </Provider>
  );
}

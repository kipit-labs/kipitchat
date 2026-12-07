import { useQuery } from "@tanstack/react-query";

import { api, type User } from "./api";

/** The sign-in state with kipitchat's own fields; the accounts package reads the same query. */
export const authQuery = { queryKey: ["auth"], queryFn: api.authState, staleTime: Infinity } as const;

/** Pages only for the signed out: App shows them instead of the router's. */
export const signedOutPaths = ["/register", "/forgot-password", "/link-account"];

/** The signed-in user: only the signed-in app calls it. */
export function useMe(): User {
  return useQuery(authQuery).data!.user!;
}

/** Whether friends are on: they are kipitid's, so only connected to it. */
export const useFriendsOn = () => !!useQuery(authQuery).data?.friends;

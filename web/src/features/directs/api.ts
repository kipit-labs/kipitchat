import { useQuery } from "@tanstack/react-query";

import { request } from "@/lib/api";

/** A private conversation, or a friend without one yet. */
export type Direct = {
  /** "" for a friend never written to. */
  channel_id: string;
  /** The other person: "" once their account is deleted. */
  user_id: string;
  name: string;
  picture?: string;
  avatar_id?: string;
  /** Whether they are a friend still: only friends write to each other. */
  friends: boolean;
  /** Whether they are on kipitchat, not only at kipitid. */
  joined: boolean;
  /** "" when nothing was written. */
  last_message_id: string;
};

export const directsApi = {
  list: () => request<Direct[]>("/directs"),
  /** The conversation with a friend, made when there is none. */
  open: (person: string) => request<Direct>(`/directs/${encodeURIComponent(person)}`, { method: "PUT" }),
};

export const directsKey = ["directs"] as const;

/** Your conversations, the latest first, then your friends without one; the socket keeps them current. */
export const useDirects = () => useQuery({ queryKey: directsKey, queryFn: directsApi.list });

/** The conversation with a person, opened when there is none. */
export const directWith = (person: string) => `/d/with/${person}`;

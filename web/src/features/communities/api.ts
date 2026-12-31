import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";

import { ApiError, request } from "@/lib/api";
import type { NotifyLevel } from "@/features/messages/unreads";

export type Role = "owner" | "admin" | "member";

/** notify is your level for the community, as GET /communities/{id} gives it. */
export type Community = { id: string; name: string; owner_id: string; role: Role; notify?: NotifyLevel };
export type ChannelKind = "text" | "voice";
export type Channel = { id: string; community_id: string; kind: ChannelKind; name: string; position: number; private: boolean };
export type CommunityWithChannels = Community & { channels: Channel[] };
/** added, on the members of a private channel, is whether they were added to it: an admin who was stays in without their role. */
export type Member = { user_id: string; name: string; picture?: string; avatar_id?: string; role: Role; joined_at: string; added?: boolean };
export type Ban = { user_id: string; name: string; picture?: string; avatar_id?: string; reason: string; created_at: string };
export type Invite = { code: string; created_by: string; max_uses: number; uses: number; expires_at: string | null; created_at: string };
/** community_id is told to its members only. */
export type Preview = { name: string; members: number; community_id?: string };

const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) });
const c = (id: string) => `/communities/${encodeURIComponent(id)}`;

export const communitiesApi = {
  list: () => request<Community[]>("/communities"),
  create: (name: string) => request<Community>("/communities", json("POST", { name })),
  get: (id: string) => request<CommunityWithChannels>(c(id)),
  rename: (id: string, name: string) => request<Community>(c(id), json("PATCH", { name })),
  remove: (id: string) => request<void>(c(id), { method: "DELETE" }),
  members: (id: string) => request<Member[]>(`${c(id)}/members`),
  setRole: (id: string, user: string, role: Role) => request<void>(`${c(id)}/members/${user}`, json("PATCH", { role })),
  /** Kicks user out, or leaves when user is you. */
  removeMember: (id: string, user: string) => request<void>(`${c(id)}/members/${user}`, { method: "DELETE" }),
  bans: (id: string) => request<Ban[]>(`${c(id)}/bans`),
  ban: (id: string, user: string) => request<void>(`${c(id)}/bans/${user}`, json("PUT", {})),
  unban: (id: string, user: string) => request<void>(`${c(id)}/bans/${user}`, { method: "DELETE" }),
  invites: (id: string) => request<Invite[]>(`${c(id)}/invites`),
  createInvite: (id: string, limits: { max_uses: number; expires_in: number }) => request<Invite>(`${c(id)}/invites`, json("POST", limits)),
  revokeInvite: (id: string, code: string) => request<void>(`${c(id)}/invites/${code}`, { method: "DELETE" }),
  preview: (code: string) => request<Preview>(`/invites/${encodeURIComponent(code)}`),
  join: (code: string) => request<Community>(`/invites/${encodeURIComponent(code)}`, { method: "POST" }),
  createChannel: (community_id: string, kind: ChannelKind, name: string, hidden: boolean) =>
    request<Channel>("/channels", json("POST", { community_id, kind, name, private: hidden })),
  renameChannel: (id: string, name: string) => request<Channel>(`/channels/${id}`, json("PATCH", { name })),
  deleteChannel: (id: string) => request<void>(`/channels/${id}`, { method: "DELETE" }),
  channelMembers: (id: string) => request<Member[]>(`/channels/${id}/members`),
  /** Lets user in a private channel, or takes them out. */
  setChannelMember: (id: string, user: string, on: boolean) => request<void>(`/channels/${id}/members/${user}`, { method: on ? "PUT" : "DELETE" }),
  notify: (id: string, level: NotifyLevel) => request<void>(`${c(id)}/notify`, json("PUT", { level })),
  orderChannels: (id: string, ids: string[]) => request<Channel[]>(`${c(id)}/channels/order`, json("PUT", { ids })),
};

/** Query keys: a community's own data sits under ["community", id], so one invalidation refreshes all of it. */
export const keys = {
  communities: ["communities"] as const,
  community: (id: string) => ["community", id] as const,
  members: (id: string) => ["community", id, "members"] as const,
  channelMembers: (id: string, channel: string) => ["community", id, "members", channel] as const,
  bans: (id: string) => ["community", id, "bans"] as const,
  invites: (id: string) => ["community", id, "invites"] as const,
};

/** The communities you are in, in the order joined. */
export const useCommunities = () => useQuery({ queryKey: keys.communities, queryFn: communitiesApi.list });

/** What an invite leads to; me is who asks, as it tells its members more. */
export const invitePreview = (code: string, me = "") => ({ queryKey: ["invite", code, me], queryFn: () => communitiesApi.preview(code) });

/** The community with its channels and your role, shared by its pages. */
export const useCommunity = (id: string) => useQuery({ queryKey: keys.community(id), queryFn: () => communitiesApi.get(id) });

/** Whether the server says there is no such community for the user: any other error passes, and what is loaded stays. */
export const isGone = (error: Error | null) => error instanceof ApiError && error.status === 404;

/** Whether role may manage the community (channels, invites, members). */
export const manages = (role?: Role) => role === "owner" || role === "admin";

const rank: Record<Role, number> = { owner: 3, admin: 2, member: 1 };

/** Whether actor may act on (kick, ban, set the role of) target: only below their own role, as the server checks. */
export const outranks = (actor: Role, target: Role) => manages(actor) && rank[actor] > rank[target];

/** The roles actor may give: none above their own; "owner" hands the community on. */
export const grantable = (actor: Role): Role[] => (["admin", "member", "owner"] as Role[]).filter((r) => rank[r] <= rank[actor]);

/** Members as the lists show them: the owner, the admins, then the members, each by name in lang, accents and case
 * aside (the server's order knows neither). */
export function sortMembers(members: Member[], lang: string): Member[] {
  const byName = new Intl.Collator(lang, { sensitivity: "base" });
  return [...members].sort((a, b) => rank[b.role] - rank[a.role] || byName.compare(a.name, b.name));
}

/** The community's members, or only those in a private channel of its, sorted in the reader's language. */
export function useMembers(id: string, channel?: Channel) {
  const { i18n } = useTranslation();
  const of = channel?.private ? channel.id : undefined;
  return useQuery({
    queryKey: of ? keys.channelMembers(id, of) : keys.members(id),
    queryFn: () => (of ? communitiesApi.channelMembers(of) : communitiesApi.members(id)),
    select: (members) => sortMembers(members, i18n.language),
  });
}

const day = 24 * 3600 * 1000;

/** The limits of a link made to share at once: a week, for anyone. */
export const weekInvite = { max_uses: 0, expires_in: (7 * day) / 1000 };

/** Of the live invites, one of me's to share again: for anyone, and good for a day at least. */
export const linkToShare = (live: Invite[], me: string, now: number) =>
  live.find((i) => i.created_by === me && !i.max_uses && (!i.expires_at || Date.parse(i.expires_at) - now > day));

/** The link people join through. */
export const inviteLink = (code: string) => `${location.origin}${import.meta.env.BASE_URL}i/${code}`;

/** Two letters standing for a community on the rail. */
export function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  const letters = words.length > 1 ? [words[0], words[1]].map((w) => [...w][0]) : [...(words[0] ?? "")].slice(0, 2);
  return letters.join("").toUpperCase();
}


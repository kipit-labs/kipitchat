import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { request } from "@/lib/api";
import { authQuery } from "@/lib/auth";
import { parse, type Node } from "@/lib/markdown";

/** A trip of kipitogether in a list; starts and ends are its first and last day, both "" without dates. */
export type TripName = { id: string; name: string; starts: string; ends: string };
/** One of the reader's trips; album is whether they may put photos in its album from here. */
export type ListedTrip = TripName & { album: boolean };
/** The reader's trips; url is kipitogether's address, which the links to one start with. */
export type Trips = { url: string; trips: ListedTrip[] };
/** A hike of a trip's plan; date is "" for an idea. */
export type HikeName = { id: string; name: string; date: string; distance_m: number; gain_m: number };
export type Trip = TripName & {
  /** id is "" for someone with no account here. */
  members: { id: string; name: string; picture: string; avatar_id: string }[];
  /** What comes next in the plan; starts is the clock on the wall there, "" for none. */
  next: { title: string; date: string; starts: string } | null;
  hikes: HikeName[];
  /** Those still open. */
  polls: { id: string; question: string }[];
};
export type Hike = HikeName & { trip: TripName; outline: [number, number][][] };

export type Answer = "yes" | "maybe" | "no";
/** One of a poll's options: days for a poll of dates, else the question itself; mine is the reader's answer, "" for none yet. */
export type PollOption = { id: string; starts: string; ends: string; yes: number; maybe: number; no: number; mine: Answer | "" };
/** A poll of a trip: chosen is the option picked when it was closed, waiting the names of the others who haven't answered it all. */
export type Poll = { id: string; question: string; trip: TripName; dates: boolean; options: PollOption[]; closed: boolean; chosen: string; waiting: string[]; can_answer: boolean };

const trip = (id: string) => `/trips/${encodeURIComponent(id)}`;

/** A trip's card, as the plan is now: looked at again, it is asked again. */
export const tripQuery = (id: string) => queryOptions({ queryKey: ["trips", id], queryFn: ({ signal }) => request<Trip>(trip(id), { signal }), staleTime: 60_000 });
export const hikeQuery = (id: string, hike: string) =>
  queryOptions({ queryKey: ["trips", id, hike], queryFn: ({ signal }) => request<Hike>(`${trip(id)}/hikes/${encodeURIComponent(hike)}`, { signal }), staleTime: 60_000 });

const poll = (id: string, poll: string) => `${trip(id)}/polls/${encodeURIComponent(poll)}`;
/** A poll's card: while it is open and looked at, the others' answers come by themselves. */
export const pollQuery = (id: string, of: string) =>
  queryOptions({
    queryKey: ["trips", id, "polls", of],
    queryFn: ({ signal }) => request<Poll>(poll(id, of), { signal }),
    staleTime: 60_000,
    refetchInterval: (q) => q.state.status === "success" && !q.state.data?.closed && 30_000,
  });

/** Gives the reader's answer to one option. It shows at once; the counts come with the poll, asked again after the last one. */
export function useAnswer(id: string, of: string, failed: string) {
  const qc = useQueryClient();
  const { queryKey } = pollQuery(id, of);
  return useMutation({
    mutationKey: queryKey,
    mutationFn: ({ option, answer }: { option: string; answer: Answer }) => request<void>(`${poll(id, of)}/answers`, { method: "PUT", body: JSON.stringify({ [option]: answer }) }),
    meta: { error: failed },
    onMutate: async ({ option, answer }) => {
      await qc.cancelQueries({ queryKey });
      qc.setQueryData(queryKey, (p) => p && { ...p, options: p.options.map((o) => (o.id === option ? { ...o, mine: answer } : o)) });
    },
    onSettled: () => (qc.isMutating({ mutationKey: queryKey }) === 1 ? qc.invalidateQueries({ queryKey }) : undefined),
  });
}

/** The reader's trips, null without a kipitogether they may use. Only asked connected to kipitid. */
export function useTrips() {
  const on = !!useQuery(authQuery).data?.account;
  return useQuery({ queryKey: ["trips"], queryFn: ({ signal }) => request<Trips | null>("/trips", { signal }), staleTime: 5 * 60_000, enabled: on });
}

/** What to show of a trip: one of its hikes or polls, or the whole of it with neither. */
export type Part = { hike?: string; poll?: string };

/** Where a trip's page is in kipitogether, or its part's. */
export const linkTo = (url: string, trip: string, { hike, poll }: Part = {}) => `${url}/trips/${trip}${hike ? `/plan?hike=${hike}` : poll ? `/polls/${poll}` : ""}`;

/** A link to a trip in a message: its page's address, and whether the message is nothing else. */
export type TripLink = Part & { href: string; trip: string; alone: boolean };

/** The first link of body to a trip of the kipitogether at url. */
export function tripLink(body: string, url: string | undefined): TripLink | undefined {
  const start = `${url}/trips/`;
  if (!url || !body.includes(start)) return undefined; // nearly every message
  const nodes = parse(body);
  const link = first(nodes, start);
  if (!link) return undefined;
  const at = new URL(link.href);
  const [id, page, of] = link.href.slice(start.length).split(/[?#]/)[0].split("/");
  if (!id) return undefined;
  const said = nodes.filter((n) => n.t !== "text" || n.v.trim());
  return {
    href: link.href,
    trip: decodeURIComponent(id),
    hike: (page === "plan" && at.searchParams.get("hike")) || undefined,
    poll: (page === "polls" && of && decodeURIComponent(of)) || undefined,
    alone: said.length === 1 && said[0] === link,
  };
}

function first(nodes: Node[], start: string): Extract<Node, { t: "link" }> | undefined {
  for (const n of nodes) {
    if (n.t === "link" && n.href.startsWith(start)) return n;
    const within = "c" in n && first(n.c, start);
    if (within) return within;
  }
}

/** Days from now until day, in the reader's calendar: 0 for today, less for past. */
export function daysUntil(day: string, now = new Date()) {
  const [y, m, d] = day.split("-").map(Number);
  return Math.round((Date.UTC(y, m - 1, d) - Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())) / 86_400_000);
}

/** The trip a photo sent now is most likely of: the one going on, else the closest to today; one without dates comes last. */
export function closest<T extends TripName>(trips: T[], now = new Date()): T | undefined {
  const away = (t: T) => (t.starts ? Math.max(daysUntil(t.starts, now), -daysUntil(t.ends || t.starts, now), 0) : Infinity);
  return trips.reduce<T | undefined>((best, t) => (!best || away(t) < away(best) ? t : best), undefined);
}

/** A route as an SVG path in a box of w × h, north up: east and west as close as they are at its latitude. */
export function draw(outline: [number, number][][]) {
  const points = outline.flat();
  if (points.length < 2) return undefined;
  const lats = points.map((p) => p[1]);
  const squeeze = Math.cos((((Math.min(...lats) + Math.max(...lats)) / 2) * Math.PI) / 180);
  const xs = points.map(([lon]) => lon * squeeze);
  const [x, y] = [Math.min(...xs), -Math.max(...lats)];
  const [w, h] = [Math.max(...xs) - x, -Math.min(...lats) - y];
  const scale = 100 / (Math.max(w, h) || 1);
  const at = ([lon, lat]: [number, number]) => [(lon * squeeze - x) * scale, (-lat - y) * scale].map((v) => Number(v.toFixed(2)));
  return {
    d: outline.map((seg) => `M${seg.map((p) => at(p).join(" ")).join("L")}`).join(""),
    from: at(points[0]),
    to: at(points[points.length - 1]),
    w: w * scale,
    h: h * scale,
  };
}

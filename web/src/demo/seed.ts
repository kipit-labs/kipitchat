// The demo's made-up club: its people sign up, join and write through the app's own requests, each with a session of
// their own, and the server checks them as it does anyone.
import i18n from "@/i18n";
import { api, request } from "@/lib/api";
import { communitiesApi } from "@/features/communities/api";
import { directsApi } from "@/features/directs/api";
import { messagesApi, nonce } from "@/features/messages/api";
import { unreadsApi } from "@/features/messages/unreads";

import { as, members, people, type Who } from "./as";
import { story, type Room } from "./story";

const DAY = 86_400_000;
const post = <T>(path: string, body: unknown) => request<T>(path, { method: "POST", body: JSON.stringify(body) });

/** The club as the server made it: its id, its channels' and the conversations', and its people's ids. */
export type Club = { id: string; rooms: Record<Room | "foyer", string>; ids: Record<Who, string> };

/** Fills the server, whose time clock sets; it is back at the real one after. Says how much of it is done, up to 1. */
export async function seed(clock: (at: number | null) => void, progress: (done: number) => void): Promise<Club> {
  const now = Date.now();
  const lines = await story(now);
  const t = i18n.t;
  const fr = i18n.language === "fr";
  clock(lines[0].at - DAY / 4);

  const ids = {} as Club["ids"];
  for (const who of members) {
    // Made up on each visit, for an account that goes with the tab: no one could use it.
    const account = { email: `${who || "karim"}@example.com`, name: people[who], password: crypto.randomUUID() };
    await as(who, () => (who ? post("/auth/register", { ...account, language: i18n.language }) : post("/auth/setup", { ...account, setupToken: "demo" })));
    ids[who] = (await as(who, api.authState)).user!.id;
  }
  await request("/me", { method: "PATCH", body: JSON.stringify({ language: i18n.language }) });

  /** Makes a community of owner's with others in it, and its other channels; gives its first channel's id too. */
  const community = async (owner: Who, name: string, others: Who[]) => {
    const { id } = await as(owner, () => communitiesApi.create(name));
    const { code } = await as(owner, () => communitiesApi.createInvite(id, { max_uses: 0, expires_in: 0 }));
    for (const who of others) await as(who, () => communitiesApi.join(code));
    const first = (await as(owner, () => communitiesApi.get(id))).channels[0].id;
    await as(owner, () => communitiesApi.renameChannel(first, t("landing.club.general")));
    const channel = async (kind: "text" | "voice", called: string, hidden = false) => (await as(owner, () => communitiesApi.createChannel(id, kind, called, hidden))).id;
    return { id, first, channel };
  };
  const club = await community("ines", t("landing.club.name"), ["", "theo", "mei", "nadia", "jo"]);
  await as("ines", () => communitiesApi.setRole(club.id, ids[""], "admin"));
  const flat = await community("", fr ? "Le 4e étage" : "The 4th floor", ["nadia", "jo"]);

  const befriend = (who: Who, other: Who) => as(who, () => request(`/social/friends/${ids[other]}`, { method: "PUT" }));
  for (const who of ["ines", "theo", "mei", "nadia"] as const) {
    await befriend(who, "");
    await befriend("", who);
  }
  await befriend("jo", ""); // left for you to accept
  const direct = async (who: Who) => (await directsApi.open(ids[who])).channel_id;

  const rooms = {
    general: club.first,
    tuesday: await club.channel("text", t("landing.club.tuesday")),
    snacks: await club.channel("text", t("landing.club.snacks")),
    crew: await club.channel("text", fr ? "équipe-projection" : "projection-crew", true),
    foyer: await club.channel("voice", t("landing.club.foyer")),
    home: flat.first,
    chores: await flat.channel("text", fr ? "ménage" : "chores"),
    mei: await direct("mei"),
    theo: await direct("theo"),
    ines: await direct("ines"),
  };
  await club.channel("voice", t("landing.club.booth"));
  await as("ines", () => communitiesApi.setChannelMember(rooms.crew, ids.theo, true));

  const sent = new Map<string, string>();
  const read = new Map<string, string>();
  let seen = lines[0].at;
  for (const [i, l] of lines.entries()) {
    progress(i / lines.length);
    // A session unused for a week ends: nobody goes that long without a look.
    while (l.at - seen > 3 * DAY) {
      clock((seen += 3 * DAY));
      for (const who of members) await as(who, unreadsApi.list);
    }
    clock(l.at);
    const room = rooms[l.room];
    const m = { nonce: nonce(), body: l.text, reply_to: l.re && sent.get(l.re) };
    const file = await l.with?.();
    const { id } = await as(l.by, () => (file ? messagesApi.sendWith(room, m, file) : messagesApi.send(room, m)));
    if (l.id) sent.set(l.id, id);
    for (const [emoji, by] of Object.entries(l.react ?? {})) for (const who of by) await as(who, () => messagesApi.react(room, id, emoji, true));
    if (!l.unread) read.set(room, id);
  }
  clock(null);
  for (const [room, id] of read) await unreadsApi.read(room, id);
  return { id: club.id, rooms, ids };
}

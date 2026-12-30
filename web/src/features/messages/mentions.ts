import { fold } from "./searching";

/** Who a mention may name: a channel's people. */
export type Mentionable = { user_id: string; name: string; picture?: string; avatar_id?: string };

/** How a mention names a person: their name without what a mention can't hold, as the server's Handle does. "Ana K." is @AnaK. */
export const handle = (name: string) => name.replace(/[^\p{L}\p{N}\p{M}_.-]/gu, "").replace(/\.+$/, "");

/** Whether @h names one person: "everyone" never does. */
const names = (h: string) => !!h && h.toLowerCase() !== "everyone";

/** The names people are mentioned by, in lower case: a mention of any other is text. */
export const handles = (people: Mentionable[]) => new Set(people.map((p) => handle(p.name)).filter(names).map((h) => h.toLowerCase()));

/** The name being typed after an @ that starts one, up to the caret: spaces and all, as names have them. */
export function typedName(text: string, caret: number): { start: number; query: string } | undefined {
  const query = /(?:^|[\s(*_~[])@((?:[^\s@](?:[^\n@]*[^\s@])?)?)$/.exec(text.slice(0, caret))?.[1];
  return query === undefined ? undefined : { start: caret - query.length - 1, query };
}

/** The most people suggested at once. */
const most = 8;

/** The people query may name, accents and case aside: those whose name starts so first, then those with a word that does. None once it is a whole mention. */
export function suggest<P extends Mentionable>(people: P[], query: string): P[] {
  const q = fold(query);
  const named = people.filter((p) => names(handle(p.name)));
  const starts = named.filter((p) => fold(p.name).startsWith(q) || fold(handle(p.name)).startsWith(q));
  const found = [...starts, ...named.filter((p) => !starts.includes(p) && fold(p.name).includes(` ${q}`))].slice(0, most);
  return found.every((p) => handle(p.name).toLowerCase() === query.toLowerCase()) ? [] : found;
}

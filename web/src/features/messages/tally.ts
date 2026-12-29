import type { Message, Reaction } from "./api";

/** The emoji to react with: the server's (internal/usecase/messages/reactions.go), which takes no other. */
export const EMOJIS = ["👍", "❤️", "😂", "😮", "😢", "🎉"];

export type Tally = { emoji: string; people: Reaction[]; mine: boolean };

/** m's reactions by emoji, in the order of EMOJIS so none moves as they come. In a community, those of the people you blocked aren't there. */
export function tally(m: Message, me: string, blocked: Set<string>): Tally[] {
  const by = new Map<string, Reaction[]>(EMOJIS.map((e) => [e, []]));
  for (const r of m.reactions ?? []) if (!m.community_id || !blocked.has(r.user_id)) by.set(r.emoji, [...(by.get(r.emoji) ?? []), r]);
  return [...by].filter(([, people]) => people.length).map(([emoji, people]) => ({ emoji, people, mine: people.some((r) => r.user_id === me) }));
}

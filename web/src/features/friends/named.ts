import { handle } from "@/features/messages/mentions";

/** The one of people a mention names: undefined for nobody, for @everyone, and when several have that name. */
export function named<P extends { name: string }>(people: P[], mention: string): P | undefined {
  const name = mention.toLowerCase();
  if (name === "everyone") return undefined;
  const found = people.filter((p) => handle(p.name).toLowerCase() === name);
  return found.length === 1 ? found[0] : undefined;
}

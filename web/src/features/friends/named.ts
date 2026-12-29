/** How a mention names a person: their name without what a mention can't hold, as the server's Handle does. */
const handle = (name: string) =>
  name
    .replace(/[^\p{L}\p{N}\p{M}_.-]/gu, "")
    .replace(/\.+$/, "")
    .toLowerCase();

/** The one of people a mention names: undefined for nobody, for @everyone, and when several have that name. */
export function named<P extends { name: string }>(people: P[], mention: string): P | undefined {
  const name = mention.toLowerCase();
  if (name === "everyone") return undefined;
  const found = people.filter((p) => handle(p.name) === name);
  return found.length === 1 ? found[0] : undefined;
}

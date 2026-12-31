import { useSearchParams } from "react-router";

/** The active tab, kept in the address (?tab=) so reloads and links keep it; the first one has none. */
export function useTab<T extends string>(tabs: readonly T[]): [T, (tab: string) => void] {
  const [params, setParams] = useSearchParams();
  const tab = tabs.find((v) => v === params.get("tab")) ?? tabs[0];
  // Replaced: Back leaves the page rather than going through its tabs.
  return [tab, (next) => setParams(next === tabs[0] ? {} : { tab: next }, { replace: true })];
}

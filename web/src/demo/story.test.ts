import { expect, test, vi } from "vitest";

import { story } from "./story";

vi.mock("@/i18n", () => ({ default: { t: (key: string) => key, language: "en" } }));

// Every hour of eight days, over a month's end: whatever the visit's day, the story is in order, already said, recent
// enough for the server's clock (server.ts), and answers only what was said before.
test("the story holds together whenever the visit is", async () => {
  for (let hour = 0; hour < 8 * 24; hour++) {
    const now = new Date(2026, 1, 26, hour, 10).getTime();
    const lines = await story(now);
    const said = new Set<string>();
    let before = now - 30 * 86_400_000;
    for (const l of lines) {
      expect(l.at).toBeGreaterThanOrEqual(before);
      expect(l.at).toBeLessThan(now);
      if (l.re) expect(said).toContain(l.re);
      if (l.id) said.add(l.id);
      before = l.at;
    }
    const recent = lines.filter((l) => l.at > now - 3_600_000);
    expect(recent.filter((l) => l.room === "tuesday").length).toBeGreaterThan(5);
    for (const room of ["general", "snacks", "crew", "home", "chores", "mei", "theo", "ines"]) expect(lines.some((l) => l.room === room), room).toBe(true);
  }
});

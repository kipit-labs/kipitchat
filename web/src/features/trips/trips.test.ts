import { describe, expect, it } from "vitest";

import { closest, daysUntil, draw, linkTo, tripLink } from "./trips";

const url = "https://trips.example/app";

describe("tripLink", () => {
  it("finds a trip, wherever it is in the message", () => {
    expect(tripLink(`The plan: ${linkTo(url, "t1")}`, url)).toEqual({ href: `${url}/trips/t1`, trip: "t1", hike: undefined, alone: false });
    expect(tripLink(`**see [this](${url}/trips/t1/to-dos)**`, url)).toMatchObject({ trip: "t1", alone: false });
    expect(tripLink(`[A hike](${linkTo(url, "t1", { hike: "e1" })}) `, url)).toMatchObject({ trip: "t1", hike: "e1", alone: true });
    expect(tripLink(`[A poll](${linkTo(url, "t1", { poll: "p1" })})`, url)).toMatchObject({ trip: "t1", hike: undefined, poll: "p1", alone: true });
    expect(tripLink(`${url}/trips/t1/polls`, url)?.poll).toBeUndefined();
  });
  it("leaves the rest alone", () => {
    for (const body of ["Hello", "https://trips.example/trips/t1", `${url}/trips/`, `\`${url}/trips/t1\``, `https://evil.example/?${url}/trips/t1`, `${url}.evil.example/trips/t1`])
      expect(tripLink(body, url), body).toBeUndefined();
    expect(tripLink(`${url}/trips/t1`, undefined)).toBeUndefined();
  });
});

it("counts days by the calendar, not the clock", () => {
  const late = new Date(2027, 4, 30, 23, 59);
  expect(daysUntil("2027-06-11", late)).toBe(12);
  expect(daysUntil("2027-05-30", late)).toBe(0);
  expect(daysUntil("2027-05-29", late)).toBe(-1);
});

it("draws a route north up, in a box its shape", () => {
  const r = draw([[[0, 0], [0, 1]], [[1, 1], [2, 0]]])!;
  expect(r.from).toEqual([0, 50]);
  expect(r.to).toEqual([100, 50]);
  expect(r.d).toBe("M0 50L0 0M50 0L100 50");
  expect(Math.round(r.h)).toBe(50);
  expect(draw([])).toBeUndefined();
});

it("guesses the trip a photo is of", () => {
  const trip = (id: string, starts = "", ends = starts) => ({ id, name: id, starts, ends });
  const now = new Date(2027, 5, 12);
  const trips = [trip("none"), trip("summer", "2027-07-20", "2027-07-30"), trip("now", "2027-06-11", "2027-06-13"), trip("past", "2027-06-01", "2027-06-05")];
  expect(closest(trips, now)?.id).toBe("now");
  expect(closest(trips, new Date(2027, 5, 20))?.id).toBe("now"); // just back
  expect(closest(trips, new Date(2027, 6, 15))?.id).toBe("summer");
  expect(closest([trips[0]], now)?.id).toBe("none");
  expect(closest([], now)).toBeUndefined();
});

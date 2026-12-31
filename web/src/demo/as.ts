import { AS } from "./protocol";

/** The home page's film club, and you, "", as Karim. All made up. */
export const people = { "": "Karim", ines: "Inès", theo: "Théo", mei: "Mei", nadia: "Nadia", jo: "Jo" } as const;
export type Who = keyof typeof people;
export const members = Object.keys(people) as Who[];

let speaker: Who = "";

/** Makes call's request with who's session. The app's own requests meanwhile stay the visitor's: request calls fetch at once. */
export function as<T>(who: Who, call: () => Promise<T>): Promise<T> {
  speaker = who;
  try {
    return call();
  } finally {
    speaker = "";
  }
}

const send = window.fetch;
window.fetch = (input, init) => {
  if (!speaker) return send(input, init);
  const headers = new Headers(init?.headers);
  headers.set(AS, speaker);
  return send(input, { ...init, headers });
};

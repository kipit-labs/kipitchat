import { describe, expect, it } from "vitest";

import { mentions, parse } from "./markdown";
import cases from "./mention-cases.json";

// The server finds mentions with its own port of the parser (internal/usecase/messages/mentions.go), tested on the
// same cases: a mention the app shows is one the server counts.
describe("mentions, as the server finds them", () => {
  it.each(cases)("$body", ({ body, mentions: want }) => expect(mentions(parse(body))).toEqual(want));
});

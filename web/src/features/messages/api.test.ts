import { describe, expect, it } from "vitest";

import { addMessage, CAP, flatten, PAGE, removeMessage, updateMessage, type Message, type Page, type Pages } from "./api";

let n = 0;
const msg = (body = "m", over: Partial<Message> = {}): Message => ({
  id: String(++n).padStart(6, "0"),
  channel_id: "c",
  community_id: "k",
  author_id: "a",
  author_name: "Ana",
  body,
  reply_to: null,
  created_at: "",
  edited_at: null,
  ...over,
});
const page = (count: number, p: Partial<Page> = {}): Page => ({ messages: Array.from({ length: count }, () => msg()), older: true, newer: false, ...p });
const pages = (...ps: Page[]): Pages => ({ pages: ps, pageParams: ps.map(() => ({})) });

describe("addMessage", () => {
  it("appends at the newest end, once", () => {
    const data = pages(page(2));
    const m = msg("hi");
    const got = addMessage(data, m)!;
    expect(flatten(got).at(-1)).toBe(m);
    expect(addMessage(got, m)).toBe(got);
  });

  it("leaves a window that doesn't reach the newest", () => {
    const data = pages(page(PAGE, { newer: true }));
    expect(addMessage(data, msg())).toBe(data);
    expect(addMessage(undefined, msg())).toBeUndefined();
  });

  it("keeps at most CAP, dropping the oldest and their page once empty", () => {
    let data = pages(page(PAGE, { older: false }), page(PAGE), page(PAGE), page(PAGE));
    for (let i = 0; i < PAGE + 1; i++) data = addMessage(data, msg())!;
    expect(flatten(data)).toHaveLength(CAP);
    expect(data.pages).toHaveLength(3);
    expect(data.pageParams).toHaveLength(3);
    expect(data.pages[0].older).toBe(true);
    expect(data.pages[0].messages).toHaveLength(PAGE - 1);
  });
});

describe("updateMessage and removeMessage", () => {
  it("change the message and what replies show of it", () => {
    const first = msg("hello");
    const reply = msg("hi", { reply_to: { id: first.id, author_id: "a", author_name: "Ana", body: "hello", deleted: false } });
    const data = pages({ messages: [first, reply], older: false, newer: false });
    const edited = flatten(updateMessage(data, { ...first, body: "hello all", edited_at: "now" }));
    expect(edited[0].body).toBe("hello all");
    expect(edited[1].reply_to?.body).toBe("hello all");
    const removed = flatten(removeMessage(data, first.id));
    expect(removed).toHaveLength(1);
    expect(removed[0].reply_to).toMatchObject({ deleted: true, body: "" });
  });
});

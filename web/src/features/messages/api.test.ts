import { InfiniteQueryObserver, QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";

import { addMessage, CAP, flatten, messagesKey, messagesQuery, PAGE, removeMessage, updateMessage, type Message, type Page, type Pages, type Param } from "./api";

let n = 0;
const msg = (body = "m", over: Partial<Message> = {}): Message => ({
  id: String(++n).padStart(6, "0"),
  channel_id: "c",
  community_id: "k",
  author_id: "a",
  author_name: "Ana",
  body,
  gif: null,
  picture: null,
  file: null,
  preview: null,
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

  it("keeps pages of PAGE and at most CAP, dropping the oldest page", () => {
    let data = pages(page(PAGE, { older: false }), page(PAGE), page(PAGE), page(PAGE));
    for (let i = 0; i < PAGE + 1; i++) data = addMessage(data, msg())!;
    expect(data.pages.map((p) => p.messages.length)).toEqual([PAGE, PAGE, PAGE, 1]);
    expect(data.pageParams).toHaveLength(4);
    expect(data.pages[0].older).toBe(true);
    expect(data.pages[2].newer).toBe(true);
    expect(data.pageParams.at(-1)).toEqual({ after: data.pages[2].messages.at(-1)!.id });
  });

  it("doesn't add a deleted message, as a resend answers it", () => {
    const data = pages(page(2));
    expect(addMessage(data, msg(""))).toBe(data);
  });
});

// The reviewer's case: 160 messages come live, then the person scrolls up: the window stays at CAP.
describe("the window", () => {
  it("holds CAP at most, live messages and scrolling together", async () => {
    let older = 10_000;
    const fetched = (count: number): Page => ({ messages: Array.from({ length: count }, () => msg("old", { id: String(--older).padStart(6, "0") })), older: true, newer: false });
    const qc = new QueryClient();
    const options = { ...messagesQuery("c"), queryFn: async ({ pageParam }: { pageParam: Param }) => ({ ...fetched(PAGE), newer: !!pageParam.before }) };
    await qc.fetchInfiniteQuery(options);
    for (let i = 0; i < 160; i++) qc.setQueryData<Pages>(messagesKey("c"), (d) => addMessage(d, msg()));
    const observer = new InfiniteQueryObserver(qc, options);
    const off = observer.subscribe(() => {});
    for (let i = 0; i < 4; i++) {
      await observer.fetchPreviousPage();
      expect(flatten(qc.getQueryData<Pages>(messagesKey("c"))).length).toBeLessThanOrEqual(CAP);
    }
    off();
  });
});

describe("updateMessage and removeMessage", () => {
  it("change the message and what replies show of it", () => {
    const first = msg("hello");
    const reply = msg("hi", { reply_to: { id: first.id, author_id: "a", author_name: "Ana", body: "hello", deleted: false, gif: false, picture: false, file: "" } });
    const data = pages({ messages: [first, reply], older: false, newer: false });
    const edited = flatten(updateMessage(data, { ...first, body: "hello all", edited_at: "now" }));
    expect(edited[0].body).toBe("hello all");
    expect(edited[1].reply_to?.body).toBe("hello all");
    const removed = flatten(removeMessage(data, first.id));
    expect(removed).toHaveLength(1);
    expect(removed[0].reply_to).toMatchObject({ deleted: true, body: "" });
  });
});

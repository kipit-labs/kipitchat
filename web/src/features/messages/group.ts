import type { Message } from "./api";

/** Messages of one author within this long show under one header. */
const groupFor = 5 * 60_000;

const sameDay = (a: Date, b: Date) => a.toDateString() === b.toDateString();

/** Whether m opens a day, and whether it starts a group: another author, 5 minutes later, another day, or a reply. */
export function opens(m: Message, prev?: Message): { newDay: boolean; head: boolean } {
  const at = new Date(m.created_at);
  const before = prev && new Date(prev.created_at);
  const newDay = !before || !sameDay(before, at);
  const head = newDay || !!m.reply_to || prev?.author_id !== m.author_id || at.getTime() - before!.getTime() > groupFor;
  return { newDay, head };
}

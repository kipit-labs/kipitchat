import { useTranslation } from "react-i18next";

/** A trip's days and hours in words, in the reader's language: days are YYYY-MM-DD, hours the clock on the wall there. */
export function useDates() {
  const lang = useTranslation().i18n.language;
  const on = (day: string, clock = "00:00") => new Date(`${day}T${clock}:00Z`);
  // With its year when it isn't this one.
  const long = (day: string) =>
    new Intl.DateTimeFormat(lang, { weekday: "long", day: "numeric", month: "long", timeZone: "UTC", ...(!day.startsWith(`${new Date().getFullYear()}-`) && { year: "numeric" }) });
  return {
    day: (day: string) => long(day).format(on(day)),
    range: (from: string, to: string) => long(from).formatRange(on(from), on(to || from)),
    at: (day: string, clock: string) =>
      new Intl.DateTimeFormat(lang, { weekday: "short", day: "numeric", month: "short", timeZone: "UTC", ...(clock && { hour: "numeric", minute: "2-digit" }) }).format(on(day, clock || undefined)),
  };
}

import { useTranslation } from "react-i18next";
import { DropdownMenuGroup, DropdownMenuItem, DropdownMenuSeparator } from "@kipit-labs/kipitidy/dropdown-menu";
import { ResponsiveSheet, ResponsiveSheetContent, ResponsiveSheetHeader, ResponsiveSheetTitle } from "@kipit-labs/kipitidy/responsive-sheet";

import { EMOJIS, type Tally } from "./tally";

/** How many people a button names before counting the rest. */
const named = 10;

/** Under a message, a button per emoji it got: how many people, who in its name, pressed when you are one of them. It adds yours or takes it back. */
export function Reactions({ tallies, me, mayReact, onReact }: { tallies: Tally[]; me: string; mayReact: boolean; onReact: (emoji: string, on: boolean) => void }) {
  const { t, i18n } = useTranslation();
  if (!tallies.length) return null;
  const from = ({ emoji, people }: Tally) => {
    const names = people.slice(0, named).map((r) => (r.user_id === me ? t("reactions.you") : r.name));
    if (people.length > named) names.push(t("reactions.others", { count: people.length - named }));
    return t("reactions.from", { emoji, names: new Intl.ListFormat(i18n.language).format(names) });
  };
  return (
    <div role="group" aria-label={t("reactions.title")} className="mt-1 flex flex-wrap gap-1">
      {tallies.map((x) => (
        <button
          key={x.emoji}
          type="button"
          aria-pressed={x.mine}
          aria-label={from(x)}
          title={from(x)}
          disabled={!mayReact && !x.mine}
          onClick={(e) => {
            // The last one's button goes: the focus stays on the message.
            if (x.mine && x.people.length === 1) e.currentTarget.closest("li")?.focus({ preventScroll: true });
            onReact(x.emoji, !x.mine);
          }}
          className="flex min-h-6 items-center gap-1 rounded-full border bg-muted/50 px-2 text-xs tabular-nums outline-none enabled:hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring aria-pressed:border-primary aria-pressed:bg-primary/15 pointer-coarse:min-h-9 pointer-coarse:px-3"
        >
          <span aria-hidden className="text-sm">
            {x.emoji}
          </span>
          {x.people.length}
        </button>
      ))}
    </div>
  );
}

/** The emoji to react with, a row atop a message's menu: the left and right arrows go along it too. */
export function ReactItems({ tallies, onReact }: { tallies: Tally[]; onReact: (emoji: string, on: boolean) => void }) {
  const { t } = useTranslation();
  return (
    <>
      <DropdownMenuGroup
        aria-label={t("reactions.react")}
        className="flex justify-between"
        onKeyDown={(e) => {
          const to = e.key === "ArrowRight" ? "nextElementSibling" : e.key === "ArrowLeft" ? "previousElementSibling" : null;
          if (to) ((e.target as HTMLElement)[to] as HTMLElement | null)?.focus();
        }}
      >
        {EMOJIS.map((emoji) => {
          const mine = tallies.some((x) => x.emoji === emoji && x.mine);
          return (
            <DropdownMenuItem
              key={emoji}
              aria-label={t(mine ? "reactions.remove" : "reactions.add", { emoji })}
              className={`size-9 justify-center p-0 text-xl pointer-coarse:size-11 ${mine ? "bg-primary/15 ring-1 ring-primary" : ""}`}
              onSelect={() => onReact(emoji, !mine)}
            >
              {emoji}
            </DropdownMenuItem>
          );
        })}
      </DropdownMenuGroup>
      <DropdownMenuSeparator />
    </>
  );
}

/** Everyone who reacted to a message, by emoji; closed without any. */
export function WhoReacted({ tallies, onClose, onClosed }: { tallies: Tally[]; onClose: () => void; onClosed: () => void }) {
  const { t } = useTranslation();
  return (
    <ResponsiveSheet open={!!tallies.length} onOpenChange={(open) => !open && onClose()}>
      <ResponsiveSheetContent
        closeLabel={t("common.close")}
        aria-describedby={undefined}
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          onClosed();
        }}
      >
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("reactions.title")}</ResponsiveSheetTitle>
        </ResponsiveSheetHeader>
        <div className="flex max-h-[60dvh] flex-col gap-4 overflow-y-auto px-4 pb-4">
          {tallies.map(({ emoji, people }) => (
            <div key={emoji} className="flex gap-3 text-sm">
              <span aria-hidden className="text-xl leading-6">
                {emoji}
              </span>
              <ul aria-label={emoji} className="min-w-0 flex-1 leading-6">
                {people.map((r) => (
                  <li key={r.user_id} className="truncate">
                    {r.name}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

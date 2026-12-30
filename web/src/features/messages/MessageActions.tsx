import { Copy, CornerUpLeft, MoreHorizontal, Pencil, Smile, Trash2 } from "lucide-react";
import { useRef, type ComponentProps } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kipit-labs/kipitidy/dropdown-menu";

import { parse, plain } from "@/lib/markdown";

import type { Message } from "./api";
import type { Actions } from "./MessageItem";
import { says } from "./pictures";
import { ReactItems } from "./Reactions";
import { EMOJIS, type Tally } from "./tally";

/** The start of a body, as plain text: what tells a message's menu from the next one's. */
const excerpt = (body: string) => {
  const text = [...plain(parse(body.slice(0, 200)))]; // a short slice: cheap on every render
  return text.length > 40 ? `${text.slice(0, 40).join("")}…` : text.join("");
};

/** One of the bar's buttons, as tall as a line's row. The arrows lead to it; Tab stops at the menu's only. */
const Quick = (props: ComponentProps<typeof Button>) => (
  <Button
    size="icon-xs"
    variant="ghost"
    tabIndex={-1}
    tooltip={false} // with one per button, scrolling up a long channel took half as long again
    onMouseDown={(e) => e.preventDefault()} // clicked, it leaves the focus where it was
    className="size-6 rounded-sm aria-pressed:bg-primary/20 pointer-coarse:hidden"
    {...props}
  />
);

/**
 * What to do with a message, on its first line while it is pointed at or has the focus: a few reactions, reply, edit
 * when it is yours, and the menu, which has them all. On a touch screen the menu's button is for screen readers only:
 * holding the message opens the menu.
 */
export function MessageActions({
  m,
  tallies,
  name,
  time,
  mine,
  mayWrite,
  mayDelete,
  actions,
  menu,
  onOpenChange,
}: {
  m: Message;
  tallies: Tally[];
  name: string;
  time: string;
  mine: boolean;
  mayWrite: boolean;
  mayDelete: boolean;
  actions: Actions;
  /** held: closed, the focus goes to the message rather than to the button, which isn't shown. */
  menu: { open: boolean; held: boolean };
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  const button = useRef<HTMLButtonElement>(null);
  const mayEdit = mayWrite && mine && !m.gif && !m.missed_call;
  const act = (on: (m: Message) => void) => () => {
    on(m);
    actions.afterMenu();
  };
  const copy = () =>
    navigator.clipboard.writeText(m.body).then(
      () => toast.success(t("messages.copied")),
      () => toast.error(t("messages.copyFailed")),
    );
  return (
    // As tall as the message, so the bar follows its top edge out of view; the row's own padding with it.
    <div className="pointer-events-none absolute -inset-y-0.5 right-0">
      <div
        role="toolbar"
        aria-label={t("messages.toolbar")}
        onKeyDown={(e) => {
          const to = e.key === "ArrowRight" ? "nextElementSibling" : e.key === "ArrowLeft" ? "previousElementSibling" : null;
          if (to) ((e.target as HTMLElement)[to] as HTMLElement | null)?.focus();
        }}
        className="pointer-events-auto sticky top-0 flex rounded-md bg-popover opacity-0 ring-1 ring-border ring-inset group-hover:opacity-100 group-has-focus-visible:opacity-100 has-[[data-state=open]]:opacity-100 pointer-coarse:not-has-focus-visible:sr-only"
      >
        {mayWrite &&
          EMOJIS.slice(0, 3).map((emoji) => {
            const on = tallies.some((x) => x.emoji === emoji && x.mine);
            return (
              <Quick key={emoji} aria-pressed={on} aria-label={t(on ? "reactions.remove" : "reactions.add", { emoji })} onClick={() => actions.onReact(m, emoji, !on)}>
                {emoji}
              </Quick>
            );
          })}
        {mayWrite && (
          <Quick aria-label={t("messages.reply")} onClick={act(actions.onReply)}>
            <CornerUpLeft />
          </Quick>
        )}
        {mayEdit && (
          <Quick aria-label={t("messages.edit")} onClick={act(actions.onEdit)}>
            <Pencil />
          </Quick>
        )}
        <DropdownMenu open={menu.open} onOpenChange={onOpenChange}>
          <DropdownMenuTrigger asChild>
            <Button
              ref={button}
              size="icon-xs"
              variant="ghost"
              tooltip={false}
              className="size-6 rounded-sm [--touch-right:0px]" // its touch area past the list's edge would scroll it sideways
              aria-label={t("messages.actions", { name, time, text: says(t, m, excerpt(m.body)) })}
            >
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="end"
            collisionPadding={8}
            onCloseAutoFocus={(e) => {
              const left = actions.afterMenu();
              if (left || menu.held) e.preventDefault();
              if (!left && menu.held) button.current?.closest("li")?.focus({ preventScroll: true });
            }}
          >
            {mayWrite && <ReactItems tallies={tallies} onReact={(emoji, on) => actions.onReact(m, emoji, on)} />}
            {mayWrite && (
              <DropdownMenuItem onSelect={() => actions.onReply(m)}>
                <CornerUpLeft />
                {t("messages.reply")}
              </DropdownMenuItem>
            )}
            {mayEdit && (
              <DropdownMenuItem onSelect={() => actions.onEdit(m)}>
                <Pencil />
                {t("messages.edit")}
              </DropdownMenuItem>
            )}
            {!!m.body && (
              <DropdownMenuItem onSelect={() => void copy()}>
                <Copy />
                {t("messages.copy")}
              </DropdownMenuItem>
            )}
            {!!tallies.length && (
              <DropdownMenuItem onSelect={() => actions.onReacted(m)}>
                <Smile />
                {t("reactions.who")}
              </DropdownMenuItem>
            )}
            {(mine || mayDelete) && (
              <DropdownMenuItem variant="destructive" onSelect={() => actions.onDelete(m)}>
                <Trash2 />
                {t("common.delete")}
              </DropdownMenuItem>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
  );
}

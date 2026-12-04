import { CornerUpLeft, MoreHorizontal, Pencil, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kipit-labs/kipitidy/dropdown-menu";

import { Markdown } from "@/lib/Markdown";
import { parse, plain } from "@/lib/markdown";

import type { Message, Reply } from "./api";

/** Messages of one author within this long show under one header. */
const groupFor = 5 * 60_000;

export type Actions = {
  onReply: (m: Message) => void;
  onEdit: (m: Message) => void;
  onDelete: (m: Message) => void;
  /** The menu closed: moves the focus where its choice goes (the composer, a dialog); false to leave it on the button. */
  afterMenu: () => boolean;
};

const sameDay = (a: Date, b: Date) => a.toDateString() === b.toDateString();

/** The start of a body, as plain text: what tells a message's menu from the next one's. */
const excerpt = (body: string) => {
  const text = [...plain(parse(body.slice(0, 200)))]; // a short slice: cheap on every render
  return text.length > 40 ? `${text.slice(0, 40).join("")}…` : text.join("");
};

/**
 * A message in the list: its author and time when it starts a group (another author, 5 minutes later, another day, or
 * a reply), what it replies to, its body, and an actions menu (reply, and edit or delete when allowed).
 */
export function MessageItem({
  m,
  prev,
  mine,
  mayDelete,
  everyone,
  actions,
}: {
  m: Message;
  prev?: Message;
  mine: boolean;
  mayDelete: boolean;
  everyone: boolean;
  actions: Actions;
}) {
  const { t, i18n } = useTranslation();
  const at = new Date(m.created_at);
  const before = prev && new Date(prev.created_at);
  const newDay = !before || !sameDay(before, at);
  const head = newDay || !!m.reply_to || prev?.author_id !== m.author_id || at.getTime() - before!.getTime() > groupFor;
  const name = m.author_name || t("messages.deletedUser");
  const time = at.toLocaleTimeString(i18n.language, { hour: "numeric", minute: "2-digit" });
  return (
    <li data-id={m.id} className="group relative rounded-md px-2 py-0.5 hover:bg-accent/40 focus-within:bg-accent/40">
      {newDay && (
        <p className="my-3 flex items-center gap-3 text-xs font-medium text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
          {at.toLocaleDateString(i18n.language, { dateStyle: "full" })}
        </p>
      )}
      {m.reply_to && <Quote r={m.reply_to} />}
      {head ? (
        <p className="flex items-baseline gap-2 pt-1.5 pr-10">
          <span className="truncate text-sm font-semibold">{name}</span>
          <time dateTime={m.created_at} className="shrink-0 text-xs text-muted-foreground">
            {time}
          </time>
        </p>
      ) : (
        <span className="sr-only">{`${name}, ${time}`}</span>
      )}
      <div className="pr-10 text-sm whitespace-pre-wrap [overflow-wrap:anywhere]">
        <Markdown text={m.body} everyone={everyone} />
        {m.edited_at && <span className="ml-1 text-xs text-muted-foreground">{t("messages.edited")}</span>}
      </div>
      <div className="absolute top-0.5 right-1 opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 pointer-coarse:opacity-100 has-[[data-state=open]]:opacity-100">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button size="icon-sm" variant="ghost" aria-label={t("messages.actions", { name, time, text: excerpt(m.body) })}>
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="end"
            onCloseAutoFocus={(e) => {
              if (actions.afterMenu()) e.preventDefault();
            }}
          >
            <DropdownMenuItem onSelect={() => actions.onReply(m)}>
              <CornerUpLeft />
              {t("messages.reply")}
            </DropdownMenuItem>
            {mine && (
              <DropdownMenuItem onSelect={() => actions.onEdit(m)}>
                <Pencil />
                {t("messages.edit")}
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
    </li>
  );
}

/** What a message replies to: its author and start, or that it was deleted. */
function Quote({ r }: { r: Reply }) {
  const { t } = useTranslation();
  return (
    <p className="flex min-w-0 items-center gap-1 pt-1 pl-2 text-xs text-muted-foreground">
      <CornerUpLeft className="size-3 shrink-0" aria-hidden />
      {r.deleted ? (
        <span className="italic">{t("messages.replyToDeleted")}</span>
      ) : (
        <span className="truncate">{t("messages.replyTo", { name: r.author_name || t("messages.deletedUser"), text: plain(parse(r.body)) })}</span>
      )}
    </p>
  );
}

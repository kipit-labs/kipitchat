import { ChevronRight, CornerUpLeft, MoreHorizontal, Pencil, Smile, Trash2 } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kipit-labs/kipitidy/dropdown-menu";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";

import { Markdown } from "@/lib/Markdown";
import { parse, plain } from "@/lib/markdown";
import { pictureSrc } from "@/lib/picture";
import { usePersonCard } from "@/features/friends/usePersonCard";

import type { Message, Reply } from "./api";
import { File } from "./File";
import { Gif } from "./Gif";
import { opens } from "./group";
import { LinkPreview } from "./LinkPreview";
import { Picture } from "./Picture";
import { inWords, says } from "./pictures";
import { ReactItems, Reactions } from "./Reactions";
import { tally, type Tally } from "./tally";

export type Actions = {
  onReply: (m: Message) => void;
  onEdit: (m: Message) => void;
  onDelete: (m: Message) => void;
  onReact: (m: Message, emoji: string, on: boolean) => void;
  /** Shows everyone who reacted. */
  onReacted: (m: Message) => void;
  /** The menu closed: moves the focus where its choice goes (the composer, a dialog); false to leave it on the button. */
  afterMenu: () => boolean;
  /** Shows the message id, loading it when it isn't. */
  jumpTo: (id: string) => void;
};

/** The start of a body, as plain text: what tells a message's menu from the next one's. */
const excerpt = (body: string) => {
  const text = [...plain(parse(body.slice(0, 200)))]; // a short slice: cheap on every render
  return text.length > 40 ? `${text.slice(0, 40).join("")}…` : text.join("");
};

// The avatar column and the gap after it, the same on every row so text lines up under the name.
const row = "grid grid-cols-[2rem_minmax(0,1fr)] gap-x-2 px-2 lg:grid-cols-[2.5rem_minmax(0,1fr)] lg:gap-x-4 lg:px-3";

/**
 * A message in the list, as Discord shows them: the first of a group with its author's avatar in the left column,
 * their name and time; the next ones of the group under it, aligned with its text, their time in the left gutter on
 * hover or focus. A reply has a quote of what it replies to above it, joined to the avatar by a curved line. The
 * actions menu (react, reply, edit and delete, those allowed; no menu without any) sits at the right of the message's first line.
 * A message of someone you blocked is folded under a button that opens it.
 */
export function MessageItem({
  m,
  prev,
  fresh,
  me,
  blocks,
  blocked,
  quoteBlocked,
  mayWrite,
  mayDelete,
  everyone,
  actions,
}: {
  m: Message;
  prev?: Message;
  /** The first new message, under the "New messages" line. */
  fresh?: boolean;
  me: string;
  /** The people you blocked. */
  blocks: Set<string>;
  /** Whether it is folded. */
  blocked: boolean;
  /** You blocked the author of what it replies to. */
  quoteBlocked: boolean;
  /** Whether you may reply, react and edit. */
  mayWrite: boolean;
  mayDelete: boolean;
  everyone: boolean;
  actions: Actions;
}) {
  const { t, i18n } = useTranslation();
  const mine = m.author_id === me;
  const tallies = tally(m, me, blocks);
  const at = new Date(m.created_at);
  const [open, setOpen] = useState(false);
  const { newDay, head: starts } = opens(m, prev, fresh);
  const head = starts || blocked; // opened alone, it names its author
  const name = m.author_name || t("messages.deletedUser");
  const time = at.toLocaleTimeString(i18n.language, { hour: "numeric", minute: "2-digit" });
  const cards = usePersonCard();
  const card = cards.of({ id: m.author_id, name, picture: m.author_picture });
  const author = useRef<HTMLButtonElement>(null);
  const avatar = <PersonAvatar person={{ id: m.author_id || "deleted", name }} src={pictureSrc(m.author_id, m.author_picture)} aria-hidden className="mt-0.5 size-8 lg:size-10" />;
  return (
    // focusable by script, when a reply's quote leads here
    <li data-id={m.id} tabIndex={-1} className={`rounded-md outline-none ${starts ? "mt-3 first:mt-0" : ""}`}>
      {newDay && (
        <p className="mb-3 flex items-center gap-3 px-3 text-xs font-medium text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
          {at.toLocaleDateString(i18n.language, { dateStyle: "full" })}
        </p>
      )}
      {blocked && (
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="flex min-h-6 w-full items-center gap-2 rounded-md px-2 text-left text-xs text-muted-foreground outline-none hover:bg-accent/40 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring lg:px-3 pointer-coarse:min-h-10"
        >
          <span aria-hidden className="flex w-8 shrink-0 justify-center lg:w-10">
            <ChevronRight className={`size-4 ${open ? "rotate-90" : ""}`} />
          </span>
          <span className="lg:ml-2">{t("messages.blocked")}</span>
          <time dateTime={m.created_at} className="shrink-0">
            {time}
          </time>
        </button>
      )}
      {(!blocked || open) && (
        <div className={`group ${row} rounded-md py-0.5 hover:bg-accent/40 focus-within:bg-accent/40 in-[li:focus]:bg-accent/60`}>
          {m.reply_to && <Quote r={m.reply_to} blocked={quoteBlocked} jump={() => actions.jumpTo(m.reply_to!.id)} />}
          {head && card ? (
            // The name's twin, for a pointer: the name has the focus and is read.
            <button type="button" tabIndex={-1} aria-hidden onClick={() => card(author.current!)} className="self-start">
              {avatar}
            </button>
          ) : head ? (
            avatar
          ) : (
            <time
              dateTime={m.created_at}
              aria-hidden
              className="justify-self-center pt-0.5 text-[0.625rem] leading-5 whitespace-nowrap text-muted-foreground opacity-0 group-hover:opacity-100 group-focus-within:opacity-100"
            >
              {time}
            </time>
          )}
          <div className="relative min-w-0">
            {head ? (
              <p className="flex items-baseline gap-2 pr-9">
                {card ? (
                  <button
                    ref={author}
                    type="button"
                    aria-haspopup="dialog"
                    onClick={(e) => card(e.currentTarget)}
                    className="truncate rounded-sm text-sm font-semibold outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    {name}
                  </button>
                ) : (
                  <span className="truncate text-sm font-semibold">{name}</span>
                )}
                <time dateTime={m.created_at} className="shrink-0 text-xs text-muted-foreground">
                  {time}
                </time>
              </p>
            ) : (
              <span className="sr-only">{`${name}, ${time}`}</span>
            )}
            <div className="pr-9 text-sm leading-5 whitespace-pre-wrap [overflow-wrap:anywhere]">
              {m.picture && <Picture m={m} picture={m.picture} name={name} />}
              {m.file && <File m={m} file={m.file} />}
              {m.gif ? <Gif gif={m.gif} /> : <Markdown text={m.body} everyone={everyone} person={cards.named} />}
              {m.edited_at && <span className="ml-1 text-xs text-muted-foreground">{t("messages.edited")}</span>}
              {m.preview && <LinkPreview m={m} preview={m.preview} mine={mine} />}
            </div>
            <Reactions tallies={tallies} me={me} mayReact={mayWrite} onReact={(emoji, on) => actions.onReact(m, emoji, on)} />
            {/* As tall as the first line, the name's or the text's, so the button centres on it. */}
            {(mayWrite || mine || mayDelete || !!tallies.length) && (
              <div className="absolute top-0 right-0 flex h-5 items-center opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 pointer-coarse:opacity-100 has-[[data-state=open]]:opacity-100">
                <Menu m={m} tallies={tallies} name={name} time={time} mine={mine} mayWrite={mayWrite} mayDelete={mayDelete} actions={actions} />
              </div>
            )}
          </div>
        </div>
      )}
    </li>
  );
}

function Menu({
  m,
  tallies,
  name,
  time,
  mine,
  mayWrite,
  mayDelete,
  actions,
}: {
  m: Message;
  tallies: Tally[];
  name: string;
  time: string;
  mine: boolean;
  mayWrite: boolean;
  mayDelete: boolean;
  actions: Actions;
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button size="icon-xs" variant="ghost" className="bg-background shadow-xs ring-1 ring-border pointer-coarse:bg-transparent pointer-coarse:shadow-none pointer-coarse:ring-0" aria-label={t("messages.actions", { name, time, text: says(t, m, excerpt(m.body)) })}>
          <MoreHorizontal />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        onCloseAutoFocus={(e) => {
          if (actions.afterMenu()) e.preventDefault();
        }}
      >
        {mayWrite && <ReactItems tallies={tallies} onReact={(emoji, on) => actions.onReact(m, emoji, on)} />}
        {mayWrite && (
          <DropdownMenuItem onSelect={() => actions.onReply(m)}>
            <CornerUpLeft />
            {t("messages.reply")}
          </DropdownMenuItem>
        )}
        {mayWrite && mine && !m.gif && (
          <DropdownMenuItem onSelect={() => actions.onEdit(m)}>
            <Pencil />
            {t("messages.edit")}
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
  );
}

/**
 * What a message replies to, above it: a curved line from the avatar column, the author's small avatar, name and the
 * start of their message on one line, or that it was deleted or is from someone you blocked. A button that shows the message.
 */
function Quote({ r, blocked, jump }: { r: Reply; blocked: boolean; jump: () => void }) {
  const { t } = useTranslation();
  const name = r.author_name || t("messages.deletedUser");
  const text = r.gif ? t("gifs.gif") : inWords(t, r.picture, r.file, plain(parse(r.body)));
  // Read out as one line, "In reply to Ana: Tomatoes are ripe"; the parts shown are for the eyes.
  const hidden = r.deleted ? t("messages.replyToDeleted") : blocked && t("messages.blocked");
  const said = hidden || t("messages.quote", { name, text });
  const content = (
    <>
      <span className="sr-only">{said}</span>
      {hidden ? (
        <span aria-hidden className="truncate italic">
          {hidden}
        </span>
      ) : (
        <>
          <PersonAvatar person={{ id: r.author_id || "deleted", name }} src={pictureSrc(r.author_id, r.author_picture)} aria-hidden className="size-4" />
          <span aria-hidden className="shrink-0 font-semibold text-foreground/80">
            {name}
          </span>
          <span aria-hidden className="truncate">
            {text}
          </span>
        </>
      )}
    </>
  );
  const line = "col-start-2 flex min-w-0 items-center gap-1.5 pr-9 text-left text-xs leading-5 text-muted-foreground";
  return (
    <>
      <span aria-hidden className="relative">
        <span className="absolute top-1/2 right-0 bottom-0 left-[calc(50%-1px)] -mr-1 rounded-tl-md border-t-2 border-l-2 border-border lg:-mr-3" />
      </span>
      {!r.deleted ? (
        <button type="button" onClick={jump} className={`${line} rounded-sm outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring`}>
          {content}
        </button>
      ) : (
        <p className={line}>
          {content}
        </p>
      )}
    </>
  );
}

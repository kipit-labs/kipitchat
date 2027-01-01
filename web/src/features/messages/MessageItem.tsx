import { ChevronRight, PhoneMissed } from "lucide-react";
import { useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";

import { Markdown } from "@/lib/Markdown";
import { mentions, parse, plain } from "@/lib/markdown";
import { pictureSrc } from "@/lib/picture";
import { usePersonCard } from "@/features/friends/usePersonCard";
import { TripCard } from "@/features/trips/TripCard";
import { tripLink } from "@/features/trips/trips";

import type { Message, Reply } from "./api";
import { File } from "./File";
import { Gif } from "./Gif";
import { opens } from "./group";
import { LinkPreview } from "./LinkPreview";
import { MessageActions } from "./MessageActions";
import { Picture } from "./Picture";
import { inWords } from "./pictures";
import { Reactions } from "./Reactions";
import { tally } from "./tally";
import { usePress } from "./usePress";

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

// A message that mentions you: its greys darker, to read on the tint.
const marked =
  "bg-primary/7 shadow-[inset_2px_0_var(--primary)] hover:bg-primary/10 focus-within:bg-primary/10 has-[[data-state=open]]:bg-primary/10 [--muted-foreground:color-mix(in_oklab,var(--foreground)_70%,transparent)]";

// The avatar column and the gap after it, the same on every row so text lines up under the name.
const row = "grid grid-cols-[2rem_minmax(0,1fr)] gap-x-2 px-2 lg:grid-cols-[2.5rem_minmax(0,1fr)] lg:gap-x-4 lg:px-3";

/**
 * A message in the list, as Discord shows them: the first of a group with its author's avatar in the left column,
 * their name and time; the next ones of the group under it, aligned with its text, their time in the left gutter on
 * hover or focus. A reply has a quote of what it replies to above it, joined to the avatar by a curved line. What to do
 * with it (MessageActions; nothing without anything allowed) sits at the right of the message's first line, on hover or
 * focus, and in the menu holding it opens on a touch screen.
 * One that mentions you is marked by a tint and a bar at its left.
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
  names,
  myName,
  trips,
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
  /** The names mentions are read by, and yours, in lower case: none in a private conversation. */
  names: Set<string>;
  myName: string;
  /** Kipitogether's address, when the reader has one: a link to a trip there shows its card. */
  trips?: string;
  actions: Actions;
}) {
  const { t, i18n } = useTranslation();
  const mine = m.author_id === me;
  const named = useMemo(() => mentions(parse(m.body)).map((n) => n.toLowerCase()), [m.body]);
  // As the server counts it: by name, with everyone, or by a reply.
  const you = !!m.community_id && !mine && !blocked && (named.some((n) => (n === "everyone" ? everyone : n === myName)) || m.reply_to?.author_id === me);
  const trip = useMemo(() => tripLink(m.body, trips), [m.body, trips]);
  const tallies = tally(m, me, blocks);
  const at = new Date(m.created_at);
  const [open, setOpen] = useState(false);
  // held: a finger opened it, not its button.
  const [menu, setMenu] = useState({ open: false, held: false });
  const acts = mayWrite || mine || mayDelete || !!tallies.length;
  const press = usePress(() => setMenu({ open: true, held: true }));
  const { newDay, head: starts } = opens(m, prev, fresh);
  const head = starts || blocked; // opened alone, it names its author
  const name = m.author_name || t("messages.deletedUser");
  const time = at.toLocaleTimeString(i18n.language, { hour: "numeric", minute: "2-digit" });
  const cards = usePersonCard();
  const card = cards.of({ id: m.author_id, name, picture: m.author_picture, avatarId: m.author_avatar_id });
  const author = useRef<HTMLButtonElement>(null);
  const avatar = <PersonAvatar person={{ id: m.author_id || "deleted", name, avatarId: m.author_avatar_id }} src={pictureSrc(m.author_id, m.author_picture)} aria-hidden className="mt-0.5 size-8 lg:size-10" />;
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
        <div
          {...(acts && press)}
          data-mentioned={you || undefined}
          className={`group ${row} rounded-md py-0.5 in-[li:focus]:bg-accent/60 ${acts ? "pointer-coarse:select-none pointer-coarse:[-webkit-touch-callout:none]" : ""} ${you ? marked : "hover:bg-accent/40 focus-within:bg-accent/40 has-[[data-state=open]]:bg-accent/40"}`}
        >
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
              <p className="flex items-baseline gap-2 not-pointer-coarse:pr-36">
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
            {/* Under no name, the first line leaves the bar its room. */}
            <div
              className={`text-sm leading-5 whitespace-pre-wrap [overflow-wrap:anywhere] ${head || !acts || m.picture || m.file || m.gif ? "" : "not-pointer-coarse:before:float-right not-pointer-coarse:before:h-5 not-pointer-coarse:before:w-36"}`}
            >
              {m.picture && <Picture m={m} picture={m.picture} name={name} />}
              {m.file && <File m={m} file={m.file} />}
              {m.missed_call && (
                <span className="flex items-center gap-1.5 text-muted-foreground">
                  <PhoneMissed aria-hidden className="size-4" />
                  {t("calls.missed")}
                </span>
              )}
              {m.gif ? <Gif gif={m.gif} /> : !trip?.alone && <Markdown text={m.body} everyone={everyone} names={names} person={cards.named} />}
              {m.edited_at && <span className="ml-1 text-xs text-muted-foreground">{t("messages.edited")}</span>}
              {trip && <TripCard link={trip} />}
              {m.preview && m.preview.url !== trip?.href && <LinkPreview m={m} preview={m.preview} mine={mine} />}
            </div>
            <Reactions tallies={tallies} me={me} mayReact={mayWrite} onReact={(emoji, on) => actions.onReact(m, emoji, on)} />
            {acts && (
              <MessageActions
                m={m}
                tallies={tallies}
                name={name}
                time={time}
                mine={mine}
                mayWrite={mayWrite}
                mayDelete={mayDelete}
                actions={actions}
                menu={menu}
                onOpenChange={(open) => setMenu((was) => (open ? { open, held: false } : { ...was, open }))}
              />
            )}
          </div>
        </div>
      )}
    </li>
  );
}

/**
 * What a message replies to, above it: a curved line from the avatar column, the author's small avatar, name and the
 * start of their message on one line, or that it was deleted or is from someone you blocked. A button that shows the message.
 */
function Quote({ r, blocked, jump }: { r: Reply; blocked: boolean; jump: () => void }) {
  const { t } = useTranslation();
  const name = r.author_name || t("messages.deletedUser");
  const text = r.missed_call ? t("calls.missed") : r.gif ? t("gifs.gif") : inWords(t, r.picture, r.file, plain(parse(r.body)));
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
          <PersonAvatar person={{ id: r.author_id || "deleted", name, avatarId: r.author_avatar_id }} src={pictureSrc(r.author_id, r.author_picture)} aria-hidden className="size-4" />
          <span aria-hidden className="max-w-1/2 shrink-0 truncate font-semibold text-foreground/80">
            {name}
          </span>
          <span aria-hidden className="truncate">
            {text}
          </span>
        </>
      )}
    </>
  );
  const line = "col-start-2 flex min-w-0 items-center gap-1.5 text-left text-xs leading-5 text-muted-foreground";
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

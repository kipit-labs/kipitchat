import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, MessagesSquare } from "lucide-react";
import { Fragment, use, useCallback, useEffect, useEffectEvent, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useLocation, useNavigate } from "react-router";
import { toast } from "sonner";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kipit-labs/kipitidy/alert-dialog";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { focusHeading } from "@kipit-labs/kipitidy/page-focus";
import { Spinner } from "@kipit-labs/kipitidy/spinner";

import { useTrips } from "@/features/trips/trips";
import { CallContext } from "@/features/voice/useCall";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { parse, plain } from "@/lib/markdown";

import { flatten, messagesApi, messagesKey, messagesQuery, openAt, react, removeMessage, type Message, type Pages } from "./api";
import { useBlocked } from "./blocked";
import { Composer } from "./Composer";
import { useSocket } from "./live";
import { handle, handles, type Mentionable } from "./mentions";
import { MessageItem, type Actions } from "./MessageItem";
import { says } from "./pictures";
import { WhoReacted } from "./Reactions";
import { tally } from "./tally";
import { useNewSince, useReading } from "./reading";
import { useUnreads } from "./unreads";

/** How near an end of the list, in pixels, the next page loads. */
const near = 600;
/** How long someone shows as typing after their last word of it. */
const typingFor = 6000;

const nobody = () => false;
const noOne: Mentionable[] = [];

/**
 * A text channel, a community's or a private conversation: its messages, newest at the bottom and loading more either way as it scrolls (at most CAP held), what
 * is said in it read out politely, who is typing, and the composer, or why there is none (closed). It opens at the first
 * message not read, or at the one ?m= in the address names, however old, with a way back to the newest.
 */
export function TextChannel({
  id: channel,
  labels,
  whenEmpty,
  mayDelete = false,
  everyone = nobody,
  people = noOne,
  closed,
}: {
  id: string;
  /** What names the list and the composer, and what an empty channel says. */
  labels: { list: string; empty: string; composer: string };
  /** What to do first, while it is empty. */
  whenEmpty?: ReactNode;
  /** Whether you delete others' messages. */
  mayDelete?: boolean;
  /** Whether the author's @everyone mentions everyone. */
  everyone?: (author: string) => boolean;
  /** Who sees the channel, you too: those a mention names. No one in a private conversation. */
  people?: Mentionable[];
  closed?: ReactNode;
}) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const { id: me, name: myName } = useMe();
  const navigate = useNavigate();
  const { key: visit, pathname, search } = useLocation();
  // The message to open at, until it shows: each visit to the address asks again, the same one too.
  const named = new URLSearchParams(search).get("m");
  const target = useRef({ visit: "", fetched: false, unread: false });
  // Whether the end shows: only then is what came read.
  const [atEnd, setAtEnd] = useState(false);
  // Where you left it is known first: the messages are fetched around it.
  const known = !useUnreads().isPending;
  const q = useInfiniteQuery({ ...messagesQuery(channel), enabled: known });
  const messages = useMemo(() => flatten(q.data), [q.data]);
  const [reply, setReply] = useState<Message | null>(null);
  const [editing, setEditing] = useState<Message | null>(null);
  const [deleting, setDeleting] = useState<Message | null>(null);
  // The message whose reactions show.
  const [reacted, setReacted] = useState("");
  const lastReacted = useRef("");
  const blockedIds = useBlocked();
  const names = useMemo(() => handles(people), [people]);
  const others = useMemo(() => people.filter((p) => p.user_id !== me), [people, me]);
  const trips = useTrips().data?.url;
  const mine = handle(people.find((p) => p.user_id === me)?.name ?? "").toLowerCase();
  // Folded in a community; a private conversation stays as it was.
  const blocked = (m: Message) => !!m.community_id && blockedIds.has(m.author_id);
  const input = useRef<HTMLTextAreaElement>(null);
  // Where the focus goes once the actions menu has closed.
  const leaves = useRef<"composer" | "dialog" | null>(null);

  const box = useRef<HTMLOListElement>(null);
  const stick = useRef(true);
  const anchor = useRef<{ id: string; top: number } | null>(null);
  const { isSuccess, isFetching, hasPreviousPage, hasNextPage, isFetchingPreviousPage, isFetchingNextPage, fetchPreviousPage, fetchNextPage } = q;
  useReading(channel, atEnd ? messages.at(-1)?.id : undefined);
  const { since, last, unread } = useNewSince(channel, messages.filter((m) => m.author_id === me && !m.missed_call).at(-1)?.id ?? "", atEnd);
  const missed = (after: string) => messages.filter((m) => m.id > after && m.author_id !== me && !blocked(m));
  /** Whether some of what came after message id is above what is loaded. */
  const cutAbove = (id: string) => hasPreviousPage && !!messages[0] && messages[0].id > id;
  // The line over the first message that came, from someone else, since the channel was last read.
  const firstNew = since && !cutAbove(since) ? missed(since)[0]?.id : undefined;
  const count = unread && last ? missed(last).length : 0;
  const newestLabel = !unread || !last || (!count && !hasNextPage) ? t("search.newest") : !count ? t("unreads.newest") : hasNextPage || cutAbove(last) ? t("unreads.newestMore", { n: count }) : t("unreads.newestCount", { count });
  // Loads the next page at an end it is near; notes where it is, to stay there when pages come and go.
  const onScroll = useCallback(() => {
    const el = box.current;
    if (!el) return;
    const below = el.scrollHeight - el.scrollTop - el.clientHeight;
    stick.current = below < 40 && !hasNextPage;
    setAtEnd(stick.current);
    const top = el.getBoundingClientRect().top;
    const first = [...el.querySelectorAll<HTMLElement>("li[data-id]")].find((li) => li.getBoundingClientRect().bottom > top);
    anchor.current = first ? { id: first.dataset.id!, top: first.getBoundingClientRect().top - top } : null;
    if (isFetchingPreviousPage || isFetchingNextPage) return; // one at a time: a fetch stops the other
    if (el.scrollTop < near && hasPreviousPage) void fetchPreviousPage();
    else if (below < near && hasNextPage) void fetchNextPage();
  }, [hasPreviousPage, hasNextPage, isFetchingPreviousPage, isFetchingNextPage, fetchPreviousPage, fetchNextPage]);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    if (stick.current) el.scrollTop = el.scrollHeight;
    else if (anchor.current) {
      const li = el.querySelector(`li[data-id="${CSS.escape(anchor.current.id)}"]`);
      if (li) el.scrollTop += li.getBoundingClientRect().top - el.getBoundingClientRect().top - anchor.current.top;
    }
    onScroll(); // a short list doesn't scroll: it may need more at once
  }, [messages, firstNew, onScroll]);
  // The end stays in view when the list gets shorter, as under a composer that grows.
  const listed = messages.length > 0 && !q.isPending;
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const sized = new ResizeObserver(() => {
      if (stick.current) el.scrollTop = el.scrollHeight;
    });
    sized.observe(el);
    return () => sized.disconnect();
  }, [listed]);
  // Scrolls to a message, takes the focus there (screen readers read it) and flashes it; false when it isn't loaded.
  const jump = (id: string, atOnce = false) => {
    const li = box.current?.querySelector<HTMLElement>(`li[data-id="${CSS.escape(id)}"]`);
    if (!li) return false;
    stick.current = false;
    li.scrollIntoView({ block: "center", behavior: atOnce || matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
    li.focus({ preventScroll: true });
    li.animate?.([{ backgroundColor: "color-mix(in oklch, var(--primary) 25%, transparent)" }, { backgroundColor: "transparent" }], {
      duration: 1600,
      easing: "ease-out",
    });
    return true;
  };
  // Shows where the messages after id start, with a few before; false when they aren't loaded.
  const leftAt = useEffectEvent((id: string) => {
    if (cutAbove(id) || (hasNextPage && messages.at(-1)!.id <= id)) return false;
    const line = box.current?.querySelector<HTMLElement>("[data-new]");
    if (line) {
      stick.current = false;
      box.current!.scrollTop = line.offsetTop - box.current!.clientHeight / 4;
    }
    return true;
  });
  // Shows the message the address names, or where you left the channel as it opens, once it is loaded, fetching around it
  // when it isn't.
  useLayoutEffect(() => {
    if (!known) return;
    if (target.current.visit !== visit) {
      // Still opening when a community's address becomes its channel's.
      const opening = !target.current.visit || (target.current.unread && openAt.has(channel));
      const at = named || (opening && since);
      target.current = { visit, fetched: false, unread: !named };
      if (at) openAt.set(channel, at);
      else openAt.delete(channel);
    }
    const to = openAt.get(channel);
    if (!to || !isSuccess) return;
    if (target.current.unread ? leftAt(to) : jump(to, true)) {
      openAt.delete(channel);
      onScroll(); // before what the end holds counts as read
    } else if (isFetching) return;
    else if (!target.current.fetched) {
      target.current.fetched = true;
      setAtEnd(false);
      void qc.resetQueries({ queryKey: messagesKey(channel) });
    } else {
      openAt.delete(channel);
      toast.error(t("search.gone"));
    }
  }, [visit, named, known, since, messages, isSuccess, isFetching, qc, channel, t, onScroll]);
  // On a desktop, what you type goes in the channel you open, not in the one a community opens on: its heading has the
  // focus. On a touch screen it would open the keyboard.
  const call = use(CallContext);
  const start = useEffectEvent(() => {
    const busy = document.activeElement?.closest("input, textarea, [role=dialog], [role=menu]") || call?.get().ptt; // V talks
    if (pathname.endsWith(`/${channel}`) && !named && !busy && !matchMedia("(pointer: coarse)").matches) input.current?.focus({ preventScroll: true });
  });
  useEffect(() => start(), []);

  const remove = useMutation({
    mutationFn: (m: Message) => messagesApi.remove(channel, m.id),
    meta: { error: t("messages.deleteFailed") },
    onSuccess: (_, m) => qc.setQueryData<Pages>(messagesKey(channel), (d) => removeMessage(d, m.id)),
  });
  const reacting = useMutation({
    mutationFn: ({ id, emoji, on }: { id: string; emoji: string; on: boolean }) => messagesApi.react(channel, id, emoji, on),
    meta: { error: t("reactions.failed") },
    onSuccess: (_, { id, emoji, on }) => qc.setQueryData<Pages>(messagesKey(channel), (d) => react(d, id, { emoji, user_id: me, name: myName }, on)),
  });
  const reactedTo = messages.find((m) => m.id === reacted);
  const actions: Actions = {
    jumpTo: (id) => {
      if (!jump(id)) void navigate(`${pathname}?m=${id}`, { replace: true });
    },
    onReply: (m) => {
      leaves.current = "composer";
      setEditing(null);
      setReply(m);
    },
    onEdit: (m) => {
      leaves.current = "composer";
      setReply(null);
      setEditing(m);
    },
    onDelete: (m) => {
      leaves.current = "dialog";
      setDeleting(m);
    },
    onReact: (m, emoji, on) => reacting.mutate({ id: m.id, emoji, on }),
    onReacted: (m) => {
      leaves.current = "dialog";
      lastReacted.current = m.id;
      setReacted(m.id);
    },
    afterMenu: () => {
      const to = leaves.current;
      leaves.current = null;
      if (to === "composer") input.current?.focus();
      return to !== null;
    },
  };
  const editLast = () => {
    const m = messages.filter((m) => m.author_id === me && !m.gif && !m.missed_call).at(-1);
    if (m) {
      setReply(null);
      setEditing(m);
    }
  };
  const newest = () => {
    stick.current = true;
    if (!hasNextPage) return box.current?.scrollTo({ top: box.current.scrollHeight });
    openAt.delete(channel);
    void navigate(pathname, { replace: true }); // the address no longer names a message
    void qc.resetQueries({ queryKey: messagesKey(channel) });
  };

  let list;
  if (q.isPending) list = <Loading className="flex-1 items-center" />;
  else if (q.isLoadingError) list = <p className="flex-1 p-6 text-sm text-muted-foreground">{errorMessage(q.error)}</p>;
  else if (!messages.length)
    list = (
      <div className="flex flex-1 items-center justify-center p-6">
        <EmptyState icon={MessagesSquare} title={t("messages.empty")} description={labels.empty} action={whenEmpty} />
      </div>
    );
  else
    list = (
      <div className="relative flex min-h-0 flex-1 flex-col">
        {isFetchingPreviousPage && <Spinner className="mx-auto my-2" />}
        <ol
          // relative: the messages' hidden text scrolls with them, rather than making the page around taller
          ref={box}
          onScroll={onScroll}
          aria-label={labels.list}
          className="relative flex-1 overflow-y-auto overscroll-contain py-2 lg:px-2"
        >
          {messages.map((m, i) => (
            <Fragment key={m.id}>
              {m.id === firstNew && <NewLine />}
              <MessageItem
                m={m}
                prev={messages[i - 1]}
                fresh={m.id === firstNew}
                me={me}
                blocks={blockedIds}
                blocked={blocked(m)}
                quoteBlocked={!!m.community_id && !!m.reply_to && blockedIds.has(m.reply_to.author_id)}
                mayWrite={!closed}
                mayDelete={mayDelete}
                everyone={everyone(m.author_id)}
                names={names}
                myName={mine}
                trips={trips}
                actions={actions}
              />
            </Fragment>
          ))}
        </ol>
        {isFetchingNextPage && <Spinner className="mx-auto my-2" />}
        {!atEnd && (
          <Button
            size="sm"
            variant="secondary"
            className="absolute bottom-2 left-1/2 -translate-x-1/2 shadow-md"
            onClick={() => {
              newest();
              focusHeading(); // the button goes
            }}
          >
            <ArrowDown data-icon="inline-start" />
            {newestLabel}
          </Button>
        )}
      </div>
    );

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {list}
      <Live channel={channel} me={me} blocked={blockedIds} />
      {closed ? (
        <div className="shrink-0 border-t p-4 text-center text-sm text-muted-foreground">{closed}</div>
      ) : (
        <Composer
          channel={channel}
          label={labels.composer}
          reply={reply}
          replyBlocked={!!reply && blocked(reply)}
          editing={editing}
          people={others}
          input={input}
          onEditLast={editLast}
          onSent={newest} // written from far up: the newest have it
          onDone={() => {
            setReply(null);
            setEditing(null);
          }}
        />
      )}
      <WhoReacted
        tallies={reactedTo ? tally(reactedTo, me, blockedIds) : []}
        onClose={() => setReacted("")}
        onClosed={() => {
          const li = box.current?.querySelector<HTMLElement>(`li[data-id="${CSS.escape(lastReacted.current)}"]`);
          if (li) li.focus({ preventScroll: true });
          else focusHeading();
        }}
      />
      <AlertDialog open={!!deleting} onOpenChange={(open) => !open && setDeleting(null)}>
        <AlertDialogContent
          size="sm"
          onCloseAutoFocus={(e) => {
            e.preventDefault();
            if (input.current) input.current.focus();
            else focusHeading();
          }}
        >
          <AlertDialogHeader>
            <AlertDialogTitle>{t("messages.deleteTitle")}</AlertDialogTitle>
            <AlertDialogDescription>{t("messages.deleteDescription")}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction variant="destructive" onClick={() => deleting && remove.mutate(deleting)}>
              {t("common.delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}

/** Where the new messages start. */
function NewLine() {
  const { t } = useTranslation();
  return (
    // an item of the list like the messages around it (a list holds only items), read out as its text
    <li data-new className="flex items-center gap-2 px-4 py-1 text-xs font-medium text-primary">
      <span aria-hidden className="h-px flex-1 bg-primary" />
      <span>{t("unreads.new")}</span>
    </li>
  );
}

type Typist = { name: string; until: number };

/**
 * Who is typing in the channel, and a polite live region reading out what the others say in it as it comes, but for
 * those you blocked. Neither holds more than the last message and the few typing.
 */
function Live({ channel, me, blocked }: { channel: string; me: string; blocked: Set<string> }) {
  const { t, i18n } = useTranslation();
  const socket = useSocket();
  // What was said last; n alternates a trailing space, so the same words said twice are read out twice.
  const [said, setSaid] = useState({ text: "", n: 0 });
  const [typists, setTypists] = useState<Map<string, Typist>>(new Map());
  useEffect(() => {
    if (!socket) return;
    return socket.on((f) => {
      const d = f.d as { channel_id?: string; user_id?: string; name?: string } & Partial<Message>;
      if (d.channel_id !== channel || blocked.has(d.author_id ?? d.user_id ?? "")) return;
      if (f.t === "typing" && d.user_id) {
        const { user_id: id, name = "" } = d;
        setTypists((m) => new Map(m).set(id, { name, until: Date.now() + typingFor }));
      } else if (f.t === "message.new" && d.author_id !== me) {
        const text = t("messages.announce", { name: d.author_name || t("messages.deletedUser"), text: says(t, d, plain(parse(d.body ?? "")).slice(0, 300)) });
        setSaid((s) => ({ text, n: s.n + 1 }));
        setTypists((m) => {
          if (!m.has(d.author_id!)) return m;
          const n = new Map(m);
          n.delete(d.author_id!);
          return n;
        });
      }
    });
  }, [socket, channel, me, blocked, t]);
  useEffect(() => {
    if (!typists.size) return;
    const next = Math.min(...[...typists.values()].map((x) => x.until));
    const timer = setTimeout(() => setTypists((m) => new Map([...m].filter(([, x]) => x.until > Date.now()))), next - Date.now());
    return () => clearTimeout(timer);
  }, [typists]);
  const names = [...typists].filter(([id]) => !blocked.has(id)).map(([, x]) => x.name);
  return (
    <>
      <p role="status" className="sr-only">
        {said.text + (said.n % 2 ? "\u00a0" : "")}
      </p>
      <p className="h-5 shrink-0 truncate px-4 text-xs text-muted-foreground">
        {names.length > 3
          ? t("messages.typingMany")
          : names.length > 0 && t("messages.typing", { count: names.length, names: new Intl.ListFormat(i18n.language).format(names) })}
      </p>
    </>
  );
}

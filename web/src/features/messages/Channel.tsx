import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { MessagesSquare } from "lucide-react";
import { Fragment, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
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
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Spinner } from "@kipit-labs/kipitidy/spinner";

import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { parse, plain } from "@/lib/markdown";
import { manages, useMembers, type Channel, type CommunityWithChannels } from "@/features/communities/api";

import { flatten, messagesApi, messagesKey, messagesQuery, removeMessage, type Message, type Pages } from "./api";
import { Composer } from "./Composer";
import { useSocket } from "./live";
import { MessageItem, type Actions } from "./MessageItem";
import { useNewSince, useReading } from "./reading";

/** How near an end of the list, in pixels, the next page loads. */
const near = 600;
/** How long someone shows as typing after their last word of it. */
const typingFor = 6000;

/**
 * A text channel: its messages, newest at the bottom and loading more either way as it scrolls (at most CAP held), what
 * is said in it read out politely, who is typing, and the composer.
 */
export function TextChannel({ community, channel }: { community: CommunityWithChannels; channel: Channel }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const me = useMe().id;
  const q = useInfiniteQuery(messagesQuery(channel.id));
  const roles = useMembers(community.id).data;
  const messages = useMemo(() => flatten(q.data), [q.data]);
  const [reply, setReply] = useState<Message | null>(null);
  const [editing, setEditing] = useState<Message | null>(null);
  const [deleting, setDeleting] = useState<Message | null>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  // Where the focus goes once the actions menu has closed.
  const leaves = useRef<"composer" | "dialog" | null>(null);

  const box = useRef<HTMLOListElement>(null);
  const stick = useRef(true);
  const anchor = useRef<{ id: string; top: number } | null>(null);
  const { hasPreviousPage, hasNextPage, isFetchingPreviousPage, isFetchingNextPage, fetchPreviousPage, fetchNextPage } = q;
  useReading(channel.id, hasNextPage ? undefined : messages.at(-1)?.id);
  // The line over the first message that came, from someone else, since the channel was last read.
  const since = useNewSince(channel.id);
  const firstNew = since ? messages.find((m) => m.id > since && m.author_id !== me)?.id : undefined;
  // Loads the next page at an end it is near; notes where it is, to stay there when pages come and go.
  const onScroll = useCallback(() => {
    const el = box.current;
    if (!el) return;
    const below = el.scrollHeight - el.scrollTop - el.clientHeight;
    stick.current = below < 40 && !hasNextPage;
    const top = el.getBoundingClientRect().top;
    const first = [...el.querySelectorAll<HTMLElement>("li[data-id]")].find((li) => li.getBoundingClientRect().bottom > top);
    anchor.current = first ? { id: first.dataset.id!, top: first.getBoundingClientRect().top - top } : null;
    if (el.scrollTop < near && hasPreviousPage && !isFetchingPreviousPage) void fetchPreviousPage();
    else if (below < near && hasNextPage && !isFetchingNextPage) void fetchNextPage();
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
  }, [messages, onScroll]);

  const remove = useMutation({
    mutationFn: (m: Message) => messagesApi.remove(channel.id, m.id),
    meta: { error: t("messages.deleteFailed") },
    onSuccess: (_, m) => qc.setQueryData<Pages>(messagesKey(channel.id), (d) => removeMessage(d, m.id)),
  });
  const loaded = useMemo(() => new Set(messages.map((m) => m.id)), [messages]);
  // Scrolls to a message, takes the focus there (screen readers read it) and flashes it.
  const jump = (id: string) => {
    const li = box.current?.querySelector<HTMLElement>(`li[data-id="${CSS.escape(id)}"]`);
    if (!li) return;
    stick.current = false;
    li.scrollIntoView({ block: "center", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
    li.focus({ preventScroll: true });
    li.animate?.([{ backgroundColor: "color-mix(in oklch, var(--primary) 25%, transparent)" }, { backgroundColor: "transparent" }], {
      duration: 1600,
      easing: "ease-out",
    });
  };
  const actions: Actions = {
    jumpTo: (id) => (loaded.has(id) ? () => jump(id) : undefined),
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
    afterMenu: () => {
      const to = leaves.current;
      leaves.current = null;
      if (to === "composer") input.current?.focus();
      return to !== null;
    },
  };
  const editLast = () => {
    const m = messages.filter((m) => m.author_id === me && !m.gif).at(-1);
    if (m) {
      setReply(null);
      setEditing(m);
    }
  };
  const sent = () => {
    stick.current = true;
    // Written from far up: back to the newest, which has it.
    if (hasNextPage) void qc.resetQueries({ queryKey: messagesKey(channel.id) });
  };

  const role = (id: string) => roles?.find((r) => r.user_id === id)?.role;
  let list;
  if (q.isPending) list = <Loading className="flex-1 items-center" />;
  else if (q.isError) list = <p className="flex-1 p-6 text-sm text-muted-foreground">{errorMessage(q.error)}</p>;
  else if (!messages.length)
    list = (
      <div className="flex flex-1 items-center justify-center p-6">
        <EmptyState icon={MessagesSquare} title={t("messages.empty")} description={t("messages.emptyDescription", { channel: channel.name })} />
      </div>
    );
  else
    list = (
      <div className="flex min-h-0 flex-1 flex-col">
        {isFetchingPreviousPage && <Spinner className="mx-auto my-2" />}
        <ol
          ref={box}
          onScroll={onScroll}
          aria-label={t("messages.list", { channel: channel.name })}
          className="flex-1 overflow-y-auto overscroll-contain py-2 lg:px-2"
        >
          {messages.map((m, i) => (
            <Fragment key={m.id}>
              {m.id === firstNew && <NewLine />}
              <MessageItem
                m={m}
                prev={messages[i - 1]}
                fresh={m.id === firstNew}
                mine={m.author_id === me}
                mayDelete={manages(community.role)}
                everyone={manages(role(m.author_id))}
                actions={actions}
              />
            </Fragment>
          ))}
        </ol>
        {isFetchingNextPage && <Spinner className="mx-auto my-2" />}
      </div>
    );

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {list}
      <Live channel={channel.id} me={me} />
      <Composer
        channel={channel.id}
        channelName={channel.name}
        reply={reply}
        editing={editing}
        input={input}
        onEditLast={editLast}
        onSent={sent}
        onDone={() => {
          setReply(null);
          setEditing(null);
        }}
      />
      <AlertDialog open={!!deleting} onOpenChange={(open) => !open && setDeleting(null)}>
        <AlertDialogContent
          size="sm"
          onCloseAutoFocus={(e) => {
            e.preventDefault();
            input.current?.focus();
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
    <li className="flex items-center gap-2 px-4 py-1 text-xs font-medium text-primary">
      <span aria-hidden className="h-px flex-1 bg-primary" />
      <span>{t("unreads.new")}</span>
    </li>
  );
}

type Typist = { name: string; until: number };

/**
 * Who is typing in the channel, and a polite live region reading out what the others say in it as it comes. Neither
 * holds more than the last message and the few typing.
 */
function Live({ channel, me }: { channel: string; me: string }) {
  const { t, i18n } = useTranslation();
  const socket = useSocket();
  // What was said last; n alternates a trailing space, so the same words said twice are read out twice.
  const [said, setSaid] = useState({ text: "", n: 0 });
  const [typists, setTypists] = useState<Map<string, Typist>>(new Map());
  useEffect(() => {
    if (!socket) return;
    return socket.on((f) => {
      const d = f.d as { channel_id?: string; user_id?: string; name?: string } & Partial<Message>;
      if (d.channel_id !== channel) return;
      if (f.t === "typing" && d.user_id) {
        const { user_id: id, name = "" } = d;
        setTypists((m) => new Map(m).set(id, { name, until: Date.now() + typingFor }));
      } else if (f.t === "message.new" && d.author_id !== me) {
        const text = t("messages.announce", { name: d.author_name || t("messages.deletedUser"), text: d.gif ? d.gif.title || t("gifs.gif") : plain(parse(d.body ?? "")).slice(0, 300) });
        setSaid((s) => ({ text, n: s.n + 1 }));
        setTypists((m) => {
          if (!m.has(d.author_id!)) return m;
          const n = new Map(m);
          n.delete(d.author_id!);
          return n;
        });
      }
    });
  }, [socket, channel, me, t]);
  useEffect(() => {
    if (!typists.size) return;
    const next = Math.min(...[...typists.values()].map((x) => x.until));
    const timer = setTimeout(() => setTypists((m) => new Map([...m].filter(([, x]) => x.until > Date.now()))), next - Date.now());
    return () => clearTimeout(timer);
  }, [typists]);
  const names = [...typists.values()].map((x) => x.name);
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

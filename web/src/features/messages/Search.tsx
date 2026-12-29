import { useInfiniteQuery } from "@tanstack/react-query";
import { ChevronRight, Search } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { Input } from "@kipit-labs/kipitidy/input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { ResponsiveSheet, ResponsiveSheetContent, ResponsiveSheetHeader, ResponsiveSheetTitle } from "@kipit-labs/kipitidy/responsive-sheet";
import { Tip } from "@kipit-labs/kipitidy/tooltip";

import { errorMessage } from "@/lib/errors";
import { parse, plain } from "@/lib/markdown";
import { pictureSrc } from "@/lib/picture";

import type { Message } from "./api";
import { useBlocked } from "./blocked";
import { excerpt, MAX_SEARCH, searchQuery } from "./searching";

/**
 * The search of a community's or a private conversation's messages: a button opening a sheet, at the side on desktops.
 * A result closes it and opens its channel at the message; opened again, the results are still there.
 */
export function SearchMessages({
  room,
  name,
  path,
  channel,
}: {
  room: string;
  name: string;
  /** The page of a channel found in. */
  path: (channel: string) => string;
  /** The channel's name, in a community. */
  channel?: (id: string) => string | undefined;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const [q, setQ] = useState("");
  const button = useRef<HTMLButtonElement>(null);
  const picked = useRef<Message | null>(null);
  const found = useInfiniteQuery(searchQuery(room, q));
  const messages = found.data?.pages.flat() ?? [];
  const status = found.isSuccess && (messages.length ? t(found.hasNextPage ? "search.foundMore" : "search.found", { count: messages.length }) : t("search.none"));
  return (
    <>
      <Tip content={t("search.open")}>
        <Button ref={button} size="icon-sm" variant="ghost" aria-label={t("search.open")} aria-haspopup="dialog" onClick={() => setOpen(true)}>
          <Search />
        </Button>
      </Tip>
      <ResponsiveSheet open={open} onOpenChange={setOpen}>
        <ResponsiveSheetContent
          desktop="right"
          aria-describedby={undefined}
          onCloseAutoFocus={(e) => {
            e.preventDefault();
            const m = picked.current;
            picked.current = null;
            // Once closed: the message takes the focus.
            if (m) void navigate(`${path(m.channel_id)}?m=${m.id}`);
            else button.current?.focus();
          }}
        >
          <ResponsiveSheetHeader>
            <ResponsiveSheetTitle>{t("search.title", { name })}</ResponsiveSheetTitle>
          </ResponsiveSheetHeader>
          <form
            role="search"
            className="flex gap-2 px-4"
            onSubmit={(e) => {
              e.preventDefault();
              if (text.trim() === q) void found.refetch();
              else setQ(text.trim());
            }}
          >
            <Input type="search" autoFocus maxLength={MAX_SEARCH} value={text} onChange={(e) => setText(e.target.value)} aria-label={t("search.words")} placeholder={t("search.words")} />
            <Button type="submit" disabled={!text.trim()}>
              {t("search.go")}
            </Button>
          </form>
          <div className="flex flex-col gap-2 px-2 pb-4">
            <p role="status" className="px-2 text-xs text-muted-foreground">
              {status}
            </p>
            {found.isLoading && <Loading />}
            {found.isError && (
              <p role="alert" className="px-2 text-sm text-destructive">
                {errorMessage(found.error)}
              </p>
            )}
            {!!messages.length && (
              <ul aria-label={t("search.results")}>
                {messages.map((m) => (
                  <li key={m.id}>
                    <Result
                      m={m}
                      q={q}
                      channel={channel?.(m.channel_id)}
                      onPick={() => {
                        picked.current = m;
                        setOpen(false);
                      }}
                    />
                  </li>
                ))}
              </ul>
            )}
            {found.hasNextPage && (
              <Button variant="outline" className="mx-2" loading={found.isFetchingNextPage} onClick={() => void found.fetchNextPage()}>
                {t("search.more")}
              </Button>
            )}
          </div>
        </ResponsiveSheetContent>
      </ResponsiveSheet>
    </>
  );
}

/** A message found; in a community, one of someone you blocked says only that, as in its channel. */
function Result({ m, q, channel, onPick }: { m: Message; q: string; channel?: string; onPick: () => void }) {
  const { t, i18n } = useTranslation();
  const blocked = useBlocked().has(m.author_id) && !!m.community_id;
  const name = m.author_name || t("messages.deletedUser");
  return (
    <button
      type="button"
      onClick={onPick}
      className="grid w-full grid-cols-[2rem_minmax(0,1fr)] gap-x-3 rounded-md p-2 text-left text-sm outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
    >
      {blocked ? (
        <ChevronRight aria-hidden className="mx-auto size-4 text-muted-foreground" />
      ) : (
        <PersonAvatar person={{ id: m.author_id || "deleted", name }} src={pictureSrc(m.author_id, m.author_picture)} aria-hidden className="size-8" />
      )}
      <span className="min-w-0">
        <span className="flex flex-wrap items-baseline gap-x-2 text-xs text-muted-foreground">
          {!blocked && <span className="max-w-full truncate text-sm font-semibold text-foreground">{name}</span>}
          {channel && <span className="max-w-full truncate">#{channel}</span>}
          <time dateTime={m.created_at}>{new Date(m.created_at).toLocaleString(i18n.language, { dateStyle: "medium", timeStyle: "short" })}</time>
        </span>
        <span className={`block [overflow-wrap:anywhere] ${blocked ? "text-muted-foreground italic" : ""}`}>
          {blocked
            ? t("messages.blocked")
            : excerpt(plain(parse(m.body)), q).map((p, i) =>
                p.hit ? (
                  <mark key={i} className="rounded-sm bg-primary/25 text-foreground">
                    {p.text}
                  </mark>
                ) : (
                  p.text
                ),
              )}
        </span>
      </span>
    </button>
  );
}

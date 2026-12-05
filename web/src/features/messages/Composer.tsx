import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { SendHorizontal, X } from "lucide-react";
import { useRef, useState, type KeyboardEvent, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { Textarea } from "@kipit-labs/kipitidy/textarea";

import { ApiError } from "@/lib/api";
import { authQuery } from "@/lib/auth";

import { addMessage, MAX_BODY, messagesApi, messagesKey, nonce, updateMessage, type Message, type Pages } from "./api";
import { GifPicker } from "./GifPicker";
import type { Gif } from "./gifs";
import { useSocket } from "./live";

/** How often typing is told to the others, at most. */
const typingEvery = 3000;
/** The characters left that are read out as they are reached; the count shows from the first. */
const thresholds = [200, 100, 50, 20, 10, 0];

/**
 * Where a message is written: Enter sends (a new line with Shift, and always on phones, which have the send button),
 * ↑ in an empty composer edits your last message, Escape stops replying or editing. Replying and editing show above
 * it, with a way to stop. The GIF button, when the server has GIFs, sends one at once, replying if replying.
 */
export function Composer({
  channel,
  channelName,
  reply,
  editing,
  input,
  onEditLast,
  onSent,
  onDone,
}: {
  channel: string;
  channelName: string;
  reply: Message | null;
  editing: Message | null;
  input: RefObject<HTMLTextAreaElement | null>;
  onEditLast: () => void;
  /** A message was sent. */
  onSent: () => void;
  /** Replying or editing is over: sent, saved or cancelled. */
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const socket = useSocket();
  const [text, setText] = useState("");
  const typed = useRef(0);
  // The draft's nonce, until it is sent: sending it again (after a failure the server may not have seen) can't post it
  // twice. A changed draft is another message.
  const draft = useRef<string | null>(null);
  // Editing starts from the message's text, and ends empty.
  const [was, setWas] = useState(editing);
  if (was !== editing) {
    setWas(editing);
    setText(editing?.body ?? "");
  }

  const retry = (n: number, err: Error) => !(err instanceof ApiError) && n < 3; // the network, not the server: same nonce
  const send = useMutation({
    mutationFn: (m: { nonce: string; body: string; reply_to?: string }) => messagesApi.send(channel, m),
    retry,
    meta: { error: t("messages.sendFailed") },
    onSuccess: (m) => {
      qc.setQueryData<Pages>(messagesKey(channel), (d) => addMessage(d, m));
      draft.current = null;
      setText("");
      onSent();
      onDone();
    },
  });
  const edit = useMutation({
    mutationFn: (m: { id: string; body: string }) => messagesApi.edit(channel, m.id, m.body),
    meta: { error: t("messages.editFailed") },
    onSuccess: (m) => {
      qc.setQueryData<Pages>(messagesKey(channel), (d) => updateMessage(d, m));
      setText("");
      onDone();
    },
  });
  // A GIF goes on its own, leaving the draft as it is.
  const gifs = useQuery(authQuery).data?.gifs;
  const sendGif = useMutation({
    mutationFn: (g: Gif) => messagesApi.send(channel, { nonce: nonce(), body: "", gif: g.slug, reply_to: reply?.id }),
    retry,
    meta: { error: t("gifs.sendFailed") },
    onSuccess: (m) => {
      qc.setQueryData<Pages>(messagesKey(channel), (d) => addMessage(d, m));
      onSent();
      onDone();
      input.current?.focus();
    },
  });
  const busy = send.isPending || edit.isPending;
  // Counted in characters (code points), as the server does, not UTF-16 units.
  const left = MAX_BODY - [...text].length;
  const submit = () => {
    // composed (NFC), as names usually are: the server compares mentions with names as they are written
    const body = text.trim().normalize("NFC");
    if (!body || busy || left < 0) return;
    if (editing) edit.mutate({ id: editing.id, body });
    else send.mutate({ nonce: (draft.current ??= nonce()), body, reply_to: reply?.id });
  };
  // Read out once at each threshold, not at every key.
  const step = left < 0 ? thresholds.length : thresholds.filter((n) => left <= n).length - 1;
  const count = left < 0 ? t("messages.over", { count: -left }) : t("messages.left", { count: left });
  const [said, setSaid] = useState({ step, text: "" });
  if (said.step !== step) setSaid({ step, text: step < 0 ? "" : count });
  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing && !matchMedia("(pointer: coarse)").matches) {
      e.preventDefault();
      submit();
    } else if (e.key === "ArrowUp" && !text && !editing) {
      e.preventDefault();
      onEditLast();
    } else if (e.key === "Escape" && (reply || editing)) {
      e.preventDefault();
      onDone();
    }
  };
  return (
    <form
      className="shrink-0 border-t p-2 lg:px-4 lg:py-3"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      {(reply || editing) && (
        <div className="flex items-center gap-2 pb-1 pl-1 text-xs text-muted-foreground">
          <span className="flex-1 truncate">
            {reply ? t("messages.replyingTo", { name: reply.author_name || t("messages.deletedUser") }) : t("messages.editing")}
          </span>
          <Button type="button" size="icon-xs" variant="ghost" aria-label={t(reply ? "messages.cancelReply" : "messages.cancelEdit")} onClick={onDone}>
            <X />
          </Button>
        </div>
      )}
      <div className="flex items-end gap-2">
        <Textarea
          ref={input}
          rows={1}
          value={text}
          aria-invalid={left < 0 || undefined}
          aria-label={t("messages.composer", { channel: channelName })}
          placeholder={t("messages.composer", { channel: channelName })}
          className="max-h-40 min-h-10 resize-none"
          onKeyDown={onKeyDown}
          onChange={(e) => {
            setText(e.target.value);
            draft.current = null;
            if (e.target.value && !editing && Date.now() - typed.current > typingEvery) {
              typed.current = Date.now();
              socket?.send("typing", { channel_id: channel });
            }
          }}
        />
        {gifs && !editing && <GifPicker onPick={(g) => sendGif.mutate(g)} disabled={sendGif.isPending} />}
        <Button type="submit" size="icon" loading={busy} disabled={!text.trim() || left < 0} aria-label={t(editing ? "common.save" : "messages.send")}>
          <SendHorizontal />
        </Button>
      </div>
      {left <= thresholds[0] && (
        <p className={`pt-1 pl-1 text-xs ${left < 0 ? "text-destructive" : "text-muted-foreground"}`} aria-hidden>
          {count}
        </p>
      )}
      <p className="sr-only" aria-live="polite">
        {said.text}
      </p>
    </form>
  );
}

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ImagePlus, SendHorizontal, X } from "lucide-react";
import { useEffect, useEffectEvent, useRef, useState, type ClipboardEvent, type KeyboardEvent, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { Textarea } from "@kipit-labs/kipitidy/textarea";

import { ApiError } from "@/lib/api";
import { authQuery } from "@/lib/auth";

import { addMessage, MAX_BODY, messagesApi, messagesKey, nonce, updateMessage, type Message, type Pages } from "./api";
import { failed, sending, sent, useDraft, write } from "./drafts";
import { GifPicker } from "./GifPicker";
import { useSocket } from "./live";
import { MAX_BYTES, pictureIn, shrink, TYPES } from "./pictures";

/** How often typing is told to the others, at most. */
const typingEvery = 3000;
/** The characters left that are read out as they are reached; the count shows from the first. */
const thresholds = [200, 100, 50, 20, 10, 0];

/**
 * Where a message is written: Enter sends (a new line with Shift, and always on phones, which have the send button),
 * ↑ in an empty composer edits your last message, Escape stops replying or editing. Replying and editing show above
 * it, with a way to stop. The GIF button, when the server has GIFs, sends one at once, replying if replying.
 * A picture, picked, pasted or dropped anywhere on the page, shows above it until sent, with the text or alone.
 * What is written waits in drafts.ts: under an edit, on another page, and for the message before it to go.
 */
export function Composer({
  channel,
  label,
  reply,
  editing,
  input,
  onEditLast,
  onSent,
  onDone,
}: {
  channel: string;
  /** Names the composer. */
  label: string;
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
  const draft = useDraft(channel);
  const { picture } = draft;
  const files = useRef<HTMLInputElement>(null);
  const typed = useRef(0);
  // Editing starts from the message's text, over the draft.
  const [edited, setEdited] = useState(editing?.body ?? "");
  const [was, setWas] = useState(editing);
  if (was !== editing) {
    setWas(editing);
    setEdited(editing?.body ?? "");
  }
  const text = editing ? edited : draft.text;
  // Sent, to who is still here: only what was sent is over, not an edit or another reply begun meanwhile.
  const arrived = (replied?: string) => {
    if (!input.current) return;
    onSent();
    if (!editing && reply?.id === replied) onDone();
  };

  const retry = (n: number, err: Error) => !(err instanceof ApiError) && n < 3; // the network, not the server: same nonce
  const send = useMutation({
    mutationFn: (m: { nonce: string; body: string; reply_to?: string; picture: Blob | null }) =>
      m.picture ? messagesApi.sendPicture(channel, { nonce: m.nonce, body: m.body, reply_to: m.reply_to }, m.picture) : messagesApi.send(channel, { nonce: m.nonce, body: m.body, reply_to: m.reply_to }),
    retry,
    meta: { error: t("messages.sendFailed") },
    onSuccess: (m, { nonce, reply_to }) => {
      qc.setQueryData<Pages>(messagesKey(channel), (d) => addMessage(d, m));
      sent(channel, nonce);
      arrived(reply_to);
    },
    onError: (_, { nonce }) => failed(channel, nonce),
  });
  const edit = useMutation({
    mutationFn: (m: { id: string; body: string; text: string }) => messagesApi.edit(channel, m.id, m.body),
    meta: { error: t("messages.editFailed") },
    onSuccess: (m, saved) => {
      qc.setQueryData<Pages>(messagesKey(channel), (d) => updateMessage(d, m));
      if (input.current?.value === saved.text) onDone(); // else more was typed since
    },
  });
  // A GIF goes on its own, leaving the draft as it is.
  const gifs = useQuery(authQuery).data?.gifs;
  const sendGif = useMutation({
    mutationFn: (g: { slug: string; reply_to?: string }) => messagesApi.send(channel, { nonce: nonce(), body: "", gif: g.slug, reply_to: g.reply_to }),
    retry,
    meta: { error: t("gifs.sendFailed") },
    onSuccess: (m, { reply_to }) => {
      qc.setQueryData<Pages>(messagesKey(channel), (d) => addMessage(d, m));
      arrived(reply_to);
      input.current?.focus();
    },
  });
  const busy = editing ? edit.isPending : !!draft.sending;
  // Counted in characters (code points), as the server does, not UTF-16 units.
  const left = MAX_BODY - [...text].length;
  const empty = !text.trim() && !(editing ? editing.picture : picture);
  const choose = async (file: File | undefined) => {
    if (!file || editing || draft.sending) return;
    const p = await shrink(file);
    const refused = !TYPES.includes(file.type) ? "errors.invalid_picture" : p.size > MAX_BYTES && "errors.picture_too_big";
    if (refused) toast.error(t(refused));
    else write(channel, { picture: p });
    input.current?.focus();
  };
  const onPaste = (e: ClipboardEvent) => {
    const file = pictureIn(e.clipboardData);
    if (!file) return;
    e.preventDefault();
    void choose(file);
  };
  // Taken anywhere on the page: a file dropped beside the composer would open in place of the app.
  const onDrag = useEffectEvent((e: DragEvent) => {
    if (!e.dataTransfer?.types.includes("Files")) return;
    e.preventDefault();
    if (e.type === "drop") void choose(e.dataTransfer.files[0]);
  });
  useEffect(() => {
    const on = (e: DragEvent) => onDrag(e);
    addEventListener("dragover", on);
    addEventListener("drop", on);
    return () => {
      removeEventListener("dragover", on);
      removeEventListener("drop", on);
    };
  }, []);
  const submit = () => {
    // composed (NFC), as names usually are: the server compares mentions with names as they are written
    const body = text.trim().normalize("NFC");
    if (empty || busy || left < 0) return;
    if (editing) edit.mutate({ id: editing.id, body, text });
    else send.mutate({ nonce: sending(channel).nonce, body, reply_to: reply?.id, picture });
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
      {picture && !editing && (
        <Chosen
          picture={picture}
          disabled={busy}
          onRemove={() => {
            write(channel, { picture: null });
            input.current?.focus();
          }}
        />
      )}
      <div className="flex items-end gap-2">
        <Textarea
          ref={input}
          rows={1}
          value={text}
          aria-invalid={left < 0 || undefined}
          aria-label={label}
          placeholder={draft.sending && !editing ? t("messages.sending") : label}
          className="max-h-40 min-h-10 resize-none"
          onKeyDown={onKeyDown}
          onPaste={onPaste}
          onChange={(e) => {
            if (editing) setEdited(e.target.value);
            else write(channel, { text: e.target.value });
            if (e.target.value && !editing && Date.now() - typed.current > typingEvery) {
              typed.current = Date.now();
              socket?.send("typing", { channel_id: channel });
            }
          }}
        />
        {!editing && (
          <>
            {/* Only these types, so an iPhone gives its photos (HEIC) as JPEG. */}
            <input
              ref={files}
              type="file"
              accept={TYPES.join()}
              hidden
              onChange={(e) => {
                void choose(e.target.files?.[0]);
                e.target.value = ""; // the same file again is another choice
              }}
            />
            <Button type="button" size="icon" variant="ghost" aria-label={t("pictures.add")} disabled={busy} onClick={() => files.current?.click()}>
              <ImagePlus />
            </Button>
          </>
        )}
        {gifs && !editing && <GifPicker onPick={(g) => sendGif.mutate({ slug: g.slug, reply_to: reply?.id })} disabled={sendGif.isPending} />}
        <Button type="submit" size="icon" loading={busy} disabled={empty || left < 0} aria-label={t(editing ? "common.save" : "messages.send")}>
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

/** The picture to send, small, with a way to take it back. */
function Chosen({ picture, disabled, onRemove }: { picture: Blob; disabled: boolean; onRemove: () => void }) {
  const { t } = useTranslation();
  const img = useRef<HTMLImageElement>(null);
  useEffect(() => {
    const url = URL.createObjectURL(picture);
    img.current!.src = url;
    return () => URL.revokeObjectURL(url);
  }, [picture]);
  return (
    <div className="flex items-start gap-1 pb-2">
      <img ref={img} alt={t("pictures.chosen")} className="h-24 max-w-48 rounded-md border bg-muted object-contain" />
      <Button type="button" size="icon-xs" variant="ghost" aria-label={t("pictures.remove")} disabled={disabled} onClick={onRemove}>
        <X />
      </Button>
    </div>
  );
}

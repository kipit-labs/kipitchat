import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileText, SendHorizontal, X } from "lucide-react";
import { useEffect, useEffectEvent, useRef, useState, type ClipboardEvent, type KeyboardEvent, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { FileName } from "@kipit-labs/kipitidy/file-name";
import { formatBytes } from "@kipit-labs/kipitidy/file-picker";
import { Textarea } from "@kipit-labs/kipitidy/textarea";

import { AlbumBox } from "@/features/trips/AlbumBox";
import { fitsAlbum, toAlbum, type ForAlbum } from "@/features/trips/album";
import { ApiError } from "@/lib/api";
import { authQuery } from "@/lib/auth";
import { parse, plain } from "@/lib/markdown";
import { useOnline } from "@/lib/online";

import { AddMenu } from "./AddMenu";
import { addMessage, MAX_BODY, messagesApi, messagesKey, nonce, updateMessage, type Message, type Pages } from "./api";
import { failed, sending, sent, useDraft, write } from "./drafts";
import { useSocket } from "./live";
import { MentionList } from "./MentionList";
import type { Mentionable } from "./mentions";
import { fileIn, MAX_BYTES, says, shrink, TYPES, type Attached } from "./pictures";
import { useMentions } from "./useMentions";

/** How often typing is told to the others, at most. */
const typingEvery = 3000;
/** The characters left that are read out as they are reached; the count shows from the first. */
const thresholds = [200, 100, 50, 20, 10, 0];

/**
 * Where a message is written: Enter sends (a new line with Shift, and always on phones, which have the send button),
 * ↑ in an empty composer edits your last message, Escape stops replying or editing. Replying and editing show above
 * it, with the start of the message and a way to stop. The + button (AddMenu) has what goes with a message: a GIF or a
 * trip is sent at once, replying if replying.
 * An @ suggests people (useMentions).
 * A picture or, when the server takes them, a file, picked, pasted or dropped anywhere on the page, shows above it
 * until sent, with the text or alone.
 * What is written waits in drafts.ts: under an edit, on another page, and for the message before it to go.
 */
export function Composer({
  channel,
  label,
  reply,
  replyBlocked,
  editing,
  people,
  input,
  onEditLast,
  onSent,
  onDone,
}: {
  channel: string;
  /** Names the composer. */
  label: string;
  reply: Message | null;
  /** You blocked the author of what you reply to: it isn't shown, as in the quote. */
  replyBlocked: boolean;
  editing: Message | null;
  /** Who may be mentioned. */
  people: Mentionable[];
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
  const { attached } = draft;
  const pictures = useRef<HTMLInputElement>(null);
  const files = useRef<HTMLInputElement>(null);
  const form = useRef<HTMLFormElement>(null);
  // On a phone, where toasts come at the bottom, they come over the composer, however tall (kipitidy's Toaster).
  useEffect(() => {
    const root = document.documentElement.style;
    const sized = new ResizeObserver(() => root.setProperty("--tab-bar-height", `calc(${form.current?.offsetHeight ?? 0}px + env(safe-area-inset-bottom))`));
    sized.observe(form.current!);
    return () => {
      sized.disconnect();
      root.removeProperty("--tab-bar-height");
    };
  }, []);
  const typed = useRef(0);
  // Editing starts from the message's text, over the draft.
  const [edited, setEdited] = useState(editing?.body ?? "");
  const [was, setWas] = useState(editing);
  if (was !== editing) {
    setWas(editing);
    setEdited(editing?.body ?? "");
  }
  const text = editing ? edited : draft.text;
  const setText = (text: string) => (editing ? setEdited(text) : write(channel, { text }));
  const mentions = useMentions({ people, input, text, write: setText });
  // Sent, to who is still here: only what was sent is over, not an edit or another reply begun meanwhile.
  const arrived = (replied?: string) => {
    if (!input.current) return;
    onSent();
    if (!editing && reply?.id === replied) onDone();
  };

  const retry = (n: number, err: Error) => !(err instanceof ApiError) && n < 3; // the network, not the server: same nonce
  const send = useMutation({
    mutationFn: (m: { nonce: string; body: string; reply_to?: string; attached: Attached | null }) =>
      m.attached ? messagesApi.sendWith(channel, { nonce: m.nonce, body: m.body, reply_to: m.reply_to }, m.attached) : messagesApi.send(channel, { nonce: m.nonce, body: m.body, reply_to: m.reply_to }),
    retry,
    meta: { error: t("messages.sendFailed") },
    onSuccess: (m, { nonce, reply_to, attached }) => {
      qc.setQueryData<Pages>(messagesKey(channel), (d) => addMessage(d, m));
      sent(channel, nonce);
      if (attached?.kind === "picture" && attached.whole && attached.album) void toAlbum(attached.whole, attached.album);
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
  // A GIF or a link to a trip goes on its own, leaving the draft as it is.
  const { gifs, max_file: maxFile } = useQuery(authQuery).data ?? {};
  const sendNow = useMutation({
    mutationFn: (m: { body: string; gif?: string; reply_to?: string }) => messagesApi.send(channel, { nonce: nonce(), ...m }),
    retry,
    meta: { error: t("messages.sendFailed") },
    onSuccess: (m, { reply_to }) => {
      qc.setQueryData<Pages>(messagesKey(channel), (d) => addMessage(d, m));
      arrived(reply_to);
      input.current?.focus();
    },
  });
  const busy = editing ? edit.isPending : !!draft.sending;
  const waits = !useOnline() && (busy || sendNow.isPending);
  // Counted in characters (code points), as the server does, not UTF-16 units.
  const left = MAX_BODY - [...text].length;
  const empty = !text.trim() && !(editing ? editing.picture || editing.file : attached);
  const attach = (a: Attached | null) => {
    write(channel, { attached: a });
    input.current?.focus();
  };
  const choose = async (file: File | undefined) => {
    if (!file || editing || draft.sending) return;
    const picture = TYPES.includes(file.type);
    if (!picture && maxFile) return chooseFile(file);
    const blob = await shrink(file);
    const refused = !picture ? "errors.invalid_picture" : blob.size > MAX_BYTES && "errors.picture_too_big";
    if (refused) toast.error(t(refused));
    else attach({ kind: "picture", blob, whole: file });
  };
  // As it is, a picture too: the way to send one whole, its metadata with it.
  const chooseFile = (file: File | undefined) => {
    if (!file || !maxFile) return;
    if (file.size > maxFile) toast.error(t("errors.file_too_big", { max_mb: maxFile >> 20 }));
    else attach({ kind: "file", blob: file });
  };
  const onPaste = (e: ClipboardEvent) => {
    const file = fileIn(e.clipboardData);
    if (!file) return;
    e.preventDefault();
    void choose(file);
  };
  // Taken anywhere on the page: a file dropped beside the composer would open in place of the app.
  const onDrag = useEffectEvent((e: DragEvent) => {
    if (!e.dataTransfer?.types.includes("Files")) return;
    e.preventDefault();
    if (e.type === "drop" && !e.dataTransfer.items[0]?.webkitGetAsEntry()?.isDirectory) void choose(e.dataTransfer.files[0]);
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
    else send.mutate({ nonce: sending(channel).nonce, body, reply_to: reply?.id, attached });
    // from the button, by keyboard: it goes disabled
    if (form.current?.contains(document.activeElement)) input.current?.focus();
  };
  // Read out once at each threshold, not at every key.
  const step = left < 0 ? thresholds.length : thresholds.filter((n) => left <= n).length - 1;
  const count = left < 0 ? t("messages.over", { count: -left }) : t("messages.left", { count: left });
  const [said, setSaid] = useState({ step, text: "" });
  if (said.step !== step) setSaid({ step, text: step < 0 ? "" : count });
  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (mentions.onKey(e)) return;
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
  const about = reply ?? editing;
  return (
    <form
      ref={form}
      className="relative shrink-0 border-t p-2 lg:px-4 lg:py-3"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <MentionList {...mentions} />
      {about && (
        <div className="flex items-center gap-2 pb-1 pl-1 text-xs text-muted-foreground">
          <span className="flex-1 truncate">
            {reply && replyBlocked ? (
              t("messages.replyingToBlocked")
            ) : (
              <>
                <span className="font-medium text-foreground">
                  {reply ? t("messages.replyingTo", { name: reply.author_name || t("messages.deletedUser") }) : t("messages.editing")}
                </span>{" "}
                {says(t, about, plain(parse(about.body.slice(0, 200))))}
              </>
            )}
          </span>
          <Button type="button" size="icon-xs" variant="ghost" aria-label={t(reply ? "messages.cancelReply" : "messages.cancelEdit")} onClick={onDone}>
            <X />
          </Button>
        </div>
      )}
      {attached && !editing && <Chosen attached={attached} disabled={busy} onRemove={() => attach(null)} onAlbum={(album) => write(channel, { attached: { ...attached, album } as Attached })} />}
      <p role="status" className="pl-1 text-xs text-muted-foreground">
        {waits && <span className="block pb-1">{t("messages.waits")}</span>}
      </p>
      <div className="flex items-end gap-1 lg:gap-2">
        {!editing && (
          <>
            {/* Only these types, so an iPhone gives its photos (HEIC) as JPEG. */}
            <input
              ref={pictures}
              type="file"
              accept={TYPES.join()}
              hidden
              onChange={(e) => {
                void choose(e.target.files?.[0]);
                e.target.value = ""; // the same file again is another choice
              }}
            />
            <input
              ref={files}
              type="file"
              hidden
              onChange={(e) => {
                chooseFile(e.target.files?.[0]);
                e.target.value = "";
              }}
            />
            <AddMenu
              disabled={busy || sendNow.isPending}
              onPicture={() => pictures.current?.click()}
              onFile={maxFile ? () => files.current?.click() : undefined}
              onGif={gifs ? (g) => sendNow.mutate({ body: "", gif: g.slug, reply_to: reply?.id }) : undefined}
              onTrip={(body) => sendNow.mutate({ body, reply_to: reply?.id })}
            />
          </>
        )}
        <Textarea
          ref={input}
          rows={1}
          value={text}
          aria-invalid={left < 0 || undefined}
          aria-label={label}
          placeholder={draft.sending && !editing && !waits ? t("messages.sending") : label}
          className="max-h-40 min-h-10 resize-none py-[7px] text-ellipsis placeholder:truncate md:py-[9px]" // one line as tall as the buttons; Chromium takes the ellipsis from the field
          {...mentions.field}
          onKeyDown={onKeyDown}
          onSelect={(e) => mentions.onSelect(e.currentTarget)}
          onBlur={mentions.onBlur}
          onPaste={onPaste}
          onChange={(e) => {
            setText(e.target.value);
            mentions.onType(e.target);
            if (e.target.value && !editing && Date.now() - typed.current > typingEvery) {
              typed.current = Date.now();
              socket?.send("typing", { channel_id: channel });
            }
          }}
        />
        <Button
          type="submit"
          size="icon-lg"
          loading={busy}
          disabled={empty || left < 0}
          onMouseDown={(e) => e.preventDefault()} // the focus, and a phone's keyboard, stay in the composer
          aria-label={t(editing ? "common.save" : "messages.send")}
        >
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

/** The picture to send, small, or the file's name and size, with a way to take it back; a photo may go in a trip's album too. */
function Chosen({ attached, disabled, onRemove, onAlbum }: { attached: Attached; disabled: boolean; onRemove: () => void; onAlbum: (to?: ForAlbum) => void }) {
  const { t, i18n } = useTranslation();
  return (
    <div className="flex items-start gap-1 pb-2">
      {attached.kind === "picture" ? (
        <Thumbnail picture={attached.blob} />
      ) : (
        <p className="flex min-w-0 items-center gap-2 rounded-md border bg-muted px-3 py-2 text-sm">
          <FileText aria-hidden className="size-4 shrink-0 text-muted-foreground" />
          <span className="sr-only">{t("files.chosen")}</span>
          <FileName name={attached.blob.name} />
          <span className="shrink-0 text-xs text-muted-foreground">{formatBytes(attached.blob.size, i18n.language)}</span>
        </p>
      )}
      <Button type="button" size="icon-xs" variant="ghost" aria-label={t(attached.kind === "picture" ? "pictures.remove" : "files.remove")} disabled={disabled} onClick={onRemove}>
        <X />
      </Button>
      {attached.kind === "picture" && attached.whole && fitsAlbum(attached.whole) && <AlbumBox value={attached.album} onChange={onAlbum} />}
    </div>
  );
}

function Thumbnail({ picture }: { picture: Blob }) {
  const { t } = useTranslation();
  const img = useRef<HTMLImageElement>(null);
  useEffect(() => {
    const url = URL.createObjectURL(picture);
    img.current!.src = url;
    return () => URL.revokeObjectURL(url);
  }, [picture]);
  return <img ref={img} alt={t("pictures.chosen")} className="h-24 max-w-48 rounded-md border bg-muted object-contain" />;
}

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { X } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";

import { safeHref } from "@/lib/markdown";

import { messagesApi, messagesKey, setPreview, type Message, type Pages, type Preview } from "./api";

/**
 * What the page a message links to says of itself: its site, title, text and picture, all from the server, so the site
 * never learns who reads. The message's sender may take it away, for everyone.
 */
export function LinkPreview({ m, preview, mine }: { m: Message; preview: Preview; mine: boolean }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const card = useRef<HTMLDivElement>(null);
  const [broken, setBroken] = useState(false);
  const remove = useMutation({
    mutationFn: () => messagesApi.removePreview(m.channel_id, m.id),
    meta: { error: t("previews.removeFailed") },
    onSuccess: () => qc.setQueryData<Pages>(messagesKey(m.channel_id), (d) => setPreview(d, m.id, null)),
  });
  const take = () => {
    card.current?.closest("li")?.focus({ preventScroll: true }); // before asking: the socket may take the button away first
    remove.mutate();
  };
  const href = safeHref(preview.url);
  if (!href) return null;
  return (
    <div ref={card} role="group" aria-label={t("previews.of", { site: preview.site })} className="mt-1 mb-0.5 flex w-100 max-w-full items-start gap-3 rounded-md border bg-card p-3 whitespace-normal">
      <div className="min-w-0 flex-1">
        <p className="truncate text-xs text-muted-foreground">{preview.site}</p>
        <a
          href={href}
          target="_blank"
          rel="noopener noreferrer nofollow"
          className="line-clamp-2 rounded-sm font-medium outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
        >
          {preview.title}
        </a>
        {preview.text && <p className="line-clamp-2 text-xs text-muted-foreground">{preview.text}</p>}
      </div>
      {preview.picture && !broken && (
        <img
          src={`/api/channels/${encodeURIComponent(m.channel_id)}/previews/${m.id}?v=${preview.picture_id}`}
          alt=""
          loading="lazy"
          onError={() => setBroken(true)}
          className="size-16 shrink-0 rounded-md bg-muted object-cover"
        />
      )}
      {mine && (
        <Button size="icon-xs" variant="ghost" className="-mt-1.5 -mr-1.5" aria-label={t("previews.remove")} disabled={remove.isPending} onClick={take}>
          <X />
        </Button>
      )}
    </div>
  );
}

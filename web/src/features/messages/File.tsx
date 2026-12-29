import { FileDown } from "lucide-react";
import { useTranslation } from "react-i18next";
import { FileName } from "@kipit-labs/kipitidy/file-name";
import { formatBytes } from "@kipit-labs/kipitidy/file-picker";

import type { FileData, Message } from "./api";

/** A message's file: its name and size, a tap downloads it. The server never lets it open in the app. */
export function File({ m, file }: { m: Message; file: FileData }) {
  const { t, i18n } = useTranslation();
  const size = formatBytes(file.size, i18n.language);
  return (
    <a
      href={`/api/channels/${encodeURIComponent(m.channel_id)}/files/${m.id}`}
      download={file.name}
      aria-label={t("files.download", { name: file.name, size })}
      className="my-0.5 flex w-80 max-w-full items-center gap-3 rounded-md border bg-card p-3 outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
    >
      <FileDown aria-hidden className="size-5 shrink-0 text-muted-foreground" />
      <span className="min-w-0 flex-1 whitespace-nowrap">
        <FileName name={file.name} className="font-medium" />
        <span className="block text-xs text-muted-foreground">{size}</span>
      </span>
    </a>
  );
}

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Dialog, DialogContent, DialogTitle, DialogTrigger } from "@kipit-labs/kipitidy/dialog";

import type { Message } from "./api";
import { fit } from "./gifs";
import { pictureURL, type Picture as PictureData } from "./pictures";

/** How big a message's picture shows in the list, at most, in CSS pixels. */
const MAX = 400;

/**
 * A message's picture at its aspect ratio, 400 px at most, its place kept while it loads. A tap opens it as large as
 * the screen lets it. One that doesn't come says so in its place.
 */
export function Picture({ m, picture, name }: { m: Message; picture: PictureData; name: string }) {
  const { t } = useTranslation();
  const [broken, setBroken] = useState(false);
  const { width } = fit(picture, MAX);
  const style = { width, aspectRatio: `${picture.width} / ${picture.height}` };
  if (broken)
    return (
      <p style={style} className="my-0.5 flex max-w-full items-center justify-center rounded-md bg-muted p-2 text-center text-xs text-muted-foreground">
        {t("pictures.unavailable")}
      </p>
    );
  const alt = t("pictures.from", { name });
  return (
    <Dialog>
      <DialogTrigger className="my-0.5 block max-w-full cursor-zoom-in rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring">
        <img
          src={pictureURL(m)}
          alt={alt}
          loading="lazy"
          onError={() => setBroken(true)}
          style={style}
          className="block max-w-full rounded-md bg-muted object-contain"
        />
      </DialogTrigger>
      <DialogContent closeLabel={t("common.close")} aria-describedby={undefined} className="w-max max-w-[calc(100%-1rem)] p-2 sm:max-w-[calc(100%-2rem)]">
        <DialogTitle className="truncate pt-1 pr-10 pl-1 leading-6">{alt}</DialogTitle>
        {/* As wide as it is, or as its height leaves it: the dialog, which takes its width, can't give it one. */}
        <img
          src={pictureURL(m)}
          alt={alt}
          width={picture.width}
          height={picture.height}
          style={{ width: `min(${picture.width}px, calc((90svh - 4rem) * ${picture.width / picture.height}))` }}
          className="mx-auto h-auto max-w-full rounded-md"
        />
      </DialogContent>
    </Dialog>
  );
}

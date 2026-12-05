import { useState } from "react";
import { useTranslation } from "react-i18next";

import { fit, gifURL, type Gif as GifData } from "./gifs";

/** How big a message's GIF shows, at most, in CSS pixels. */
const MAX = 300;

const reducedMotion = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

/**
 * A message's GIF at its aspect ratio, 300 px at most. With reduced motion asked for, its first frame, which plays
 * while hovered, or from a tap until the next. A file that doesn't come says so in its place, at its size.
 */
export function Gif({ gif }: { gif: GifData }) {
  const { t } = useTranslation();
  // Plays while hovered, and from a tap (pinned) until the next.
  const [hover, setHover] = useState(false);
  const [pinned, setPinned] = useState(false);
  const { width, height } = fit(gif, MAX);
  const alt = gif.title || t("gifs.gif");
  const [broken, setBroken] = useState(false);
  if (broken)
    return (
      <p
        style={{ width, aspectRatio: `${width} / ${height}` }}
        className="mt-0.5 flex max-w-full items-center justify-center rounded-md bg-muted p-2 text-center text-xs text-muted-foreground"
      >
        {t("gifs.unavailable", { title: alt })}
      </p>
    );
  const img = (still: boolean) => (
    <img
      src={gifURL(gif.slug, still ? "md.jpg" : "md.webp")}
      alt={alt}
      width={width}
      height={height}
      loading="lazy"
      onError={() => setBroken(true)}
      // the stored ratio, whatever the file's
      style={{ aspectRatio: `${width} / ${height}` }}
      className="block h-auto max-w-full rounded-md bg-muted object-cover"
    />
  );
  if (!reducedMotion()) return <div className="pt-0.5">{img(false)}</div>;
  return (
    <button
      type="button"
      aria-pressed={pinned}
      aria-label={t("gifs.play", { title: alt })}
      onClick={() => setPinned((p) => !p)}
      onPointerEnter={(e) => e.pointerType === "mouse" && setHover(true)}
      onPointerLeave={() => setHover(false)}
      className="mt-0.5 block max-w-full rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {img(!hover && !pinned)}
    </button>
  );
}

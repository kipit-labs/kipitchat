import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { Input } from "@kipit-labs/kipitidy/input";
import { Spinner } from "@kipit-labs/kipitidy/spinner";

import { errorMessage } from "@/lib/errors";

import { gifURL, searchGifs, step, type Gif } from "./gifs";

/** How long typing pauses before the search goes out. */
const debounce = 300;
/** GIFs a row in the picker. */
const COLS = 3;

/**
 * The GIF picker, in the composer's popover (AddMenu): the trending GIFs, or those matching what is typed (once typing pauses),
 * from the server. Arrows go through them, Enter or a tap sends one. With reduced motion asked for, they show still
 * until hovered or focused. Says it searches KLIPY, as KLIPY's terms ask.
 */
export function GifPicker({ onPick }: { onPick: (g: Gif) => void }) {
  const { t } = useTranslation();
  const [text, setText] = useState("");
  const [q, setQ] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => setQ(text.trim()), debounce);
    return () => clearTimeout(timer);
  }, [text]);
  const found = useQuery({
    queryKey: ["gifs", q],
    queryFn: ({ signal }) => searchGifs(q, signal),
    staleTime: 5 * 60_000,
    placeholderData: keepPreviousData,
  });
  const grid = useRef<HTMLUListElement>(null);
  const focus = (i: number) => grid.current?.querySelectorAll<HTMLButtonElement>("button")[i]?.focus();
  const gifs = found.data ?? [];
  const [active, setActive] = useState(0);
  // The GIF Tab goes to: the last one focused, or the first once the results changed under it.
  const at = active < gifs.length ? active : 0;
  const onGridKey = (e: KeyboardEvent, i: number) => {
    const to = step(i, e.key, gifs.length, COLS);
    if (to === null && e.key === "ArrowUp") {
      e.preventDefault();
      grid.current?.closest("[role=dialog]")?.querySelector("input")?.focus();
    } else if (to !== null) {
      e.preventDefault();
      setActive(to);
      focus(to);
    }
  };
  const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
  // With reduced motion, the one GIF that plays: hovered or focused.
  const [moving, setMoving] = useState<number | null>(null);

  return (
    <>
      <Input
        type="search"
        autoFocus
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown" && gifs.length) {
            e.preventDefault();
            focus(at);
          }
        }}
        aria-label={t("gifs.search")}
        placeholder={t("gifs.search")}
      />
      <div className="h-72 overflow-y-auto overscroll-contain" aria-busy={found.isFetching}>
        {found.isPending ? (
          <Spinner className="mx-auto my-8" />
        ) : found.isError ? (
          <p className="p-4 text-sm text-muted-foreground">{errorMessage(found.error)}</p>
        ) : !gifs.length ? (
          <p className="p-4 text-center text-sm text-muted-foreground">{t("gifs.none")}</p>
        ) : (
          <ul ref={grid} aria-label={q ? t("gifs.results", { q }) : t("gifs.trending")} className="grid grid-cols-3 gap-1">
            {gifs.map((g, i) => (
              <li key={g.slug}>
                <button
                  type="button"
                  tabIndex={i === at ? 0 : -1}
                  aria-label={g.title || t("gifs.gif")}
                  onKeyDown={(e) => onGridKey(e, i)}
                  onFocus={() => {
                    setActive(i);
                    setMoving(i);
                  }}
                  onBlur={() => setMoving(null)}
                  onPointerEnter={() => setMoving(i)}
                  onPointerLeave={() => setMoving(null)}
                  onClick={() => {
                    onPick(g);
                  }}
                  className="block w-full overflow-hidden rounded-md bg-muted outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <img
                    src={gifURL(g.slug, still && moving !== i ? "sm.jpg" : "sm.webp")}
                    alt=""
                    loading="lazy"
                    className="aspect-square w-full object-cover"
                  />
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
      <p className="text-right text-[0.625rem] font-medium tracking-wide text-muted-foreground">{t("gifs.poweredBy")}</p>
    </>
  );
}

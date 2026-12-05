import { request } from "@/lib/api";

/** A GIF of the provider's, as the server gives it: its slug names it, its size keeps its aspect ratio. */
export type Gif = { slug: string; width: number; height: number; title: string };

/** A GIF's files: small (the picker's) and medium (a message's), animated or their first frame. */
export type GifFile = "sm.webp" | "sm.jpg" | "md.webp" | "md.jpg";

/** Where a GIF's file is: on the server, which fetches it from the provider, so browsers never reach the provider. */
export const gifURL = (slug: string, file: GifFile) => `/api/gifs/${encodeURIComponent(slug)}/${file}`;

/** The GIFs matching q, the trending ones for "". */
export const searchGifs = (q: string, signal?: AbortSignal) => request<Gif[]>(`/gifs?q=${encodeURIComponent(q)}`, { signal });

/** The size a GIF shows at: at most max wide and high, its aspect ratio kept, never grown. */
export function fit(g: { width: number; height: number }, max: number): { width: number; height: number } {
  const scale = Math.min(1, max / g.width, max / g.height);
  return { width: Math.round(g.width * scale), height: Math.round(g.height * scale) };
}

/**
 * Where the focus goes in a grid of n items, cols a row, from item i on key: arrows move by one or a row, Home and
 * End to the ends; null for any other key, or past an edge going up (back to the search box).
 */
export function step(i: number, key: string, n: number, cols: number): number | null {
  switch (key) {
    case "ArrowRight":
      return Math.min(i + 1, n - 1);
    case "ArrowLeft":
      return Math.max(i - 1, 0);
    case "ArrowDown":
      return Math.min(i + cols, n - 1);
    case "ArrowUp":
      return i - cols >= 0 ? i - cols : null;
    case "Home":
      return 0;
    case "End":
      return n - 1;
    default:
      return null;
  }
}

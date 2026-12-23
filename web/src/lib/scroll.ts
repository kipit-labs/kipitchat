import { useLayoutEffect, useRef } from "react";
import { useLocation, useNavigationType } from "react-router";

/** Where each entry of the tab's history was scrolled to. */
const places = new Map<string, number>();

/**
 * Scrolls a page's own scroller (the ref) as the browser does a document: at the top on a new page, where it was on
 * back and forward. A change of the query or the hash alone moves nothing.
 */
export function usePageScroll() {
  const ref = useRef<HTMLDivElement>(null);
  const { key, pathname } = useLocation();
  const type = useNavigationType();
  const path = useRef<string>(undefined);
  useLayoutEffect(() => {
    const el = ref.current!;
    const moved = path.current !== pathname;
    path.current = pathname;
    const save = () => places.set(key, el.scrollTop);
    const place = (type === "POP" && places.get(key)) || 0;
    if (moved) el.scrollTop = place;
    el.addEventListener("scroll", save);
    // What the page loads can come later: until it is tall enough, or the person moves, it is tried again.
    const grown = new ResizeObserver(() => {
      el.scrollTop = place;
      if (el.scrollTop >= place - 1) stop();
    });
    const stop = () => grown.disconnect();
    if (moved && el.scrollTop < place - 1) grown.observe(el.firstElementChild!);
    const moves = ["wheel", "touchstart", "pointerdown", "keydown"];
    for (const m of moves) el.addEventListener(m, stop, { passive: true });
    return () => {
      stop();
      el.removeEventListener("scroll", save);
      for (const m of moves) el.removeEventListener(m, stop);
    };
  }, [key, pathname, type]);
  return ref;
}

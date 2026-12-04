import { useEffect } from "react";

/** Focuses the first heading shown in root (on phones a channel's, its community's column being hidden), else root. */
export function focusHeading(root: HTMLElement | null) {
  const headings = [...(root?.querySelectorAll<HTMLElement>("h1, h2") ?? [])];
  const heading = headings.find((h) => h.getClientRects().length > 0) ?? root;
  heading?.setAttribute("tabindex", "-1");
  heading?.focus({ preventScroll: true });
}

/**
 * Once ready, moves the focus from main to the page's heading: the layout left it on main for a page still loading
 * when the route changed. Focus the person moved elsewhere meanwhile stays.
 */
export function useHeadingFocus(ready: boolean) {
  useEffect(() => {
    const at = document.activeElement;
    if (ready && at instanceof HTMLElement && at.tagName === "MAIN") focusHeading(at);
  }, [ready]);
}

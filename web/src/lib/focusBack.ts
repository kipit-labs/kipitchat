import { useLayoutEffect, useRef } from "react";

// The last button clicked, by mouse, touch or keyboard: Safari doesn't focus a button it clicks, so
// document.activeElement can't tell. For a menu's item, the button that opened the menu, which stays when it closes.
let clicked: HTMLElement | null = null;
document.addEventListener(
  "click",
  (e) => {
    const target = e.target as Element;
    const menu = target.closest("[role=menu]");
    clicked = menu ? document.getElementById(menu.getAttribute("aria-labelledby") ?? "") : target.closest("button");
  },
  true,
);

/** For a sheet that many buttons open, so it can't declare one as its trigger: an onCloseAutoFocus that gives the focus
 * back to the one that did, if it's still there. */
export function useFocusBack(open: boolean) {
  const opener = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    if (open) opener.current = clicked;
  }, [open]);
  return (e: Event) => {
    if (!opener.current?.isConnected) return;
    e.preventDefault();
    opener.current.focus();
  };
}

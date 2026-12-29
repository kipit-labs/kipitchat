/** What keeps the focus while open: Tab goes round in it, or nowhere in a menu. */
const TRAPS = '[role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"]';

/**
 * A ref for card, in the body, that has it work over an open dialog or menu without closing it. Those listen on the
 * document, to take the focus back and to close on a press elsewhere: what goes to card stops just before it, past
 * React's own listeners. Where they turn Tab back, it goes to card, and past card's ends back to where it was.
 */
export function overDialogs(card: HTMLElement) {
  const root = document.documentElement;
  let back: HTMLElement | null = null;
  const inside = (t: EventTarget | null) => t instanceof Node && card.contains(t);
  const own = (e: Event) => (inside(e.target) || inside((e as FocusEvent).relatedTarget)) && e.stopPropagation();
  const tab = (e: KeyboardEvent) => {
    if (e.key !== "Tab" || !(e.target instanceof Element)) return;
    const buttons = [...card.querySelectorAll("button")];
    if (inside(e.target)) {
      if (!back?.isConnected || e.target !== buttons.at(e.shiftKey ? 0 : -1)) return;
      e.preventDefault();
      back.focus();
    } else if (e.defaultPrevented && e.target.closest(TRAPS)) {
      back = document.activeElement as HTMLElement;
      buttons.at(e.shiftKey ? -1 : 0)?.focus();
    }
  };
  const events = ["pointerdown", "focusin", "focusout"];
  for (const e of events) root.addEventListener(e, own);
  root.addEventListener("keydown", tab);
  return () => {
    if (inside(document.activeElement) && back?.isConnected) back.focus();
    for (const e of events) root.removeEventListener(e, own);
    root.removeEventListener("keydown", tab);
  };
}

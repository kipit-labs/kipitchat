import { useEffect, useRef, type MouseEvent, type PointerEvent, type SyntheticEvent } from "react";

/** How long a finger holds, in ms, as a phone's own long press. */
const holds = 500;
/** How far it may slip meanwhile, in pixels. */
const slips = 10;

/** Whether e is of the row itself: React sends it those of its menu and dialogs too, which show elsewhere. */
const within = (e: SyntheticEvent) => e.currentTarget.contains(e.target as Node);

/** What a row takes to call onPress when a finger is held on it: not for a tap, a scroll, or a mouse. */
export function usePress(onPress: () => void) {
  const timer = useRef(0);
  const from = useRef({ x: 0, y: 0, touch: false, held: false });
  const stop = () => clearTimeout(timer.current);
  useEffect(() => stop, []);
  return {
    onPointerDown: (e: PointerEvent) => {
      stop();
      const now = { x: e.clientX, y: e.clientY, touch: e.pointerType === "touch", held: false };
      from.current = now;
      if (!now.touch || !within(e)) return;
      timer.current = window.setTimeout(() => {
        now.held = true;
        onPress();
      }, holds);
    },
    onPointerMove: (e: PointerEvent) => {
      if (Math.hypot(e.clientX - from.current.x, e.clientY - from.current.y) > slips) stop();
    },
    onPointerUp: stop,
    onPointerCancel: stop, // it scrolls
    // Android's own menu, on a link or a picture, would come over ours.
    onContextMenu: (e: MouseEvent) => {
      if (from.current.touch && within(e)) e.preventDefault();
    },
    // Lifted off a name or a link, it presses nothing (detail: a keyboard's click has none).
    onClickCapture: (e: MouseEvent) => {
      if (!from.current.held || !e.detail || !within(e)) return;
      e.preventDefault();
      e.stopPropagation();
    },
  };
}

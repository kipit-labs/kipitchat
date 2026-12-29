import { useId, useState, type KeyboardEvent, type RefObject } from "react";
import { flushSync } from "react-dom";

import { handle, suggest, typedName, type Mentionable } from "./mentions";

/**
 * The people suggested while an @name is typed in input, which holds text: the field is a combobox while there are some
 * (field), the keys go to them first (onKey says whether one did), and picking one writes the mention.
 */
export function useMentions({ people, input, text, write }: { people: Mentionable[]; input: RefObject<HTMLTextAreaElement | null>; text: string; write: (text: string) => void }) {
  const id = useId();
  // Of the text it was typed in: one that changed otherwise (sent, another edited) suggests nothing.
  const [typed, setTyped] = useState<{ start: number; query: string; text: string; closed?: boolean } | null>(null);
  const [at, setAt] = useState(0);
  const found = typed && !typed.closed && typed.text === text ? suggest(people, typed.query) : [];
  const active = Math.min(at, found.length - 1);

  const pick = (p: Mentionable) => {
    if (!typed) return;
    const end = typed.start + 1 + typed.query.length;
    const said = `${text.slice(0, typed.start)}@${handle(p.name)}`;
    const rest = text.slice(end);
    setTyped(null);
    flushSync(() => write(said + (/^\s/.test(rest) ? rest : ` ${rest}`)));
    input.current?.setSelectionRange(said.length + 1, said.length + 1);
  };
  return {
    id,
    found,
    active,
    setActive: setAt,
    pick,
    /** After what was typed. */
    onType: (el: HTMLTextAreaElement) => {
      const now = typedName(el.value, el.selectionStart);
      setTyped((was) => (now ? { ...now, text: el.value, closed: was?.closed && was.start === now.start } : null)); // closed, for this name
      setAt(0);
    },
    /** The caret moved: out of the name, it suggests no more. */
    onSelect: (el: HTMLTextAreaElement) => {
      if (typed && typed.text === el.value && el.selectionEnd !== typed.start + 1 + typed.query.length) setTyped(null);
    },
    onBlur: () => setTyped(null),
    onKey: (e: KeyboardEvent) => {
      if (!found.length || e.nativeEvent.isComposing || e.shiftKey) return false;
      if (e.key === "ArrowDown") setAt((active + 1) % found.length);
      else if (e.key === "ArrowUp") setAt((active || found.length) - 1);
      else if (e.key === "Enter" || e.key === "Tab") pick(found[active]);
      else if (e.key === "Escape") setTyped(typed && { ...typed, closed: true });
      else return false;
      e.preventDefault();
      return true;
    },
    field: found.length
      ? ({ role: "combobox", "aria-expanded": true, "aria-autocomplete": "list", "aria-controls": id, "aria-activedescendant": `${id}-${active}` } as const)
      : {},
  };
}

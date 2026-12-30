import { useTranslation } from "react-i18next";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";

import { pictureSrc } from "@/lib/picture";

import type { useMentions } from "./useMentions";

/** The people to mention, over the composer, and how many read out; the focus stays in the field. */
export function MentionList({ id, found, active, setActive, pick }: Pick<ReturnType<typeof useMentions>, "id" | "found" | "active" | "setActive" | "pick">) {
  const { t } = useTranslation();
  return (
    <>
      <p className="sr-only" aria-live="polite">
        {!!found.length && t("mentions.found", { count: found.length })}
      </p>
      {!!found.length && (
        <ul
          id={id}
          role="listbox"
          aria-label={t("mentions.people")}
          className="absolute inset-x-2 bottom-full z-10 mb-1 max-h-56 overflow-y-auto rounded-lg bg-popover p-1 text-popover-foreground shadow-md ring-1 ring-foreground/10 lg:right-auto lg:left-4 lg:w-72"
        >
          {found.map((p, i) => (
            <li
              key={p.user_id}
              ref={i === active ? (li) => li?.scrollIntoView({ block: "nearest" }) : undefined}
              id={`${id}-${i}`}
              role="option"
              aria-selected={i === active}
              onMouseDown={(e) => e.preventDefault()} // the focus, and a phone's keyboard, stay in the composer
              onMouseMove={() => setActive(i)}
              onClick={() => pick(p)}
              className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm aria-selected:bg-accent aria-selected:text-accent-foreground pointer-coarse:min-h-11"
            >
              <PersonAvatar person={{ id: p.user_id, name: p.name, avatarId: p.avatar_id }} src={pictureSrc(p.user_id, p.picture)} aria-hidden className="size-6" />
              <span className="truncate">{p.name}</span>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

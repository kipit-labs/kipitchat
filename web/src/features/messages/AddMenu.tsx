import { CalendarDays, Film, ImagePlus, Paperclip, Plus } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@kipit-labs/kipitidy/dropdown-menu";
import { Popover, PopoverAnchor, PopoverContent } from "@kipit-labs/kipitidy/popover";

import { TripPicker } from "@/features/trips/TripPicker";
import { useTrips } from "@/features/trips/trips";

import { GifPicker } from "./GifPicker";
import type { Gif } from "./gifs";

type Picker = "gifs" | "trips";

/**
 * The composer's + button: one menu for all that goes in a message but text, so the field keeps its room on a phone. A
 * GIF and a trip are picked from a popover in the menu's place, and go at once; a file is only offered with onFile, a
 * GIF with onGif, and a trip to who may have some.
 */
export function AddMenu({ disabled, onPicture, onFile, onGif, onTrip }: { disabled: boolean; onPicture: () => void; onFile?: () => void; onGif?: (g: Gif) => void; onTrip: (body: string) => void }) {
  const { t } = useTranslation();
  const trips = useTrips();
  const button = useRef<HTMLButtonElement>(null);
  const [picker, setPicker] = useState<Picker>("gifs");
  const [open, setOpen] = useState(false);
  // Opens once the menu is gone: its focus leaving would close it again.
  const next = useRef<Picker>(undefined);
  const close = () => setOpen(false);
  // What was picked may have sent the focus to the field already: it stays there.
  const giveBack = (e: Event) => {
    e.preventDefault();
    if (document.activeElement === document.body) button.current?.focus();
  };
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <DropdownMenu>
        <PopoverAnchor asChild>
          <DropdownMenuTrigger asChild>
            <Button ref={button} type="button" size="icon-lg" variant="ghost" aria-label={t("add.open")} disabled={disabled}>
              <Plus />
            </Button>
          </DropdownMenuTrigger>
        </PopoverAnchor>
        <DropdownMenuContent
          side="top"
          align="start"
          collisionPadding={8}
          className="w-56"
          onCloseAutoFocus={(e) => {
            if (!next.current) return giveBack(e);
            e.preventDefault();
            setPicker(next.current);
            setOpen(true);
            next.current = undefined;
          }}
        >
          <DropdownMenuItem className="min-h-10" onSelect={onPicture}>
            <ImagePlus />
            {t("pictures.add")}
          </DropdownMenuItem>
          {onFile && (
            <DropdownMenuItem className="min-h-10" onSelect={onFile}>
              <Paperclip />
              {t("files.add")}
            </DropdownMenuItem>
          )}
          {onGif && (
            <DropdownMenuItem className="min-h-10" onSelect={() => (next.current = "gifs")}>
              <Film />
              {t("gifs.open")}
            </DropdownMenuItem>
          )}
          {(trips.data || trips.error) && (
            <DropdownMenuItem className="min-h-10" onSelect={() => (next.current = "trips")}>
              <CalendarDays />
              {t("trips.add")}
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      <PopoverContent
        side="top"
        align="start"
        collisionPadding={8}
        aria-label={t(picker === "gifs" ? "gifs.picker" : "trips.picker")}
        className="w-[min(24rem,calc(100vw-1rem))] gap-2 p-2"
        onCloseAutoFocus={giveBack}
      >
        {picker === "gifs" && onGif ? (
          <GifPicker
            onPick={(g) => {
              close();
              onGif(g);
            }}
          />
        ) : (
          <TripPicker
            onPick={(body) => {
              close();
              onTrip(body);
            }}
          />
        )}
      </PopoverContent>
    </Popover>
  );
}

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kipit-labs/kipitidy/select";

import type { ForAlbum } from "./album";
import { closest, useTrips } from "./trips";

/** Whether a photo about to be sent goes in a trip's album too, and which: never unless ticked, for each photo. */
export function AlbumBox({ value, onChange }: { value?: ForAlbum; onChange: (to?: ForAlbum) => void }) {
  const { t } = useTranslation();
  const trips = useTrips().data?.trips.filter((it) => it.album) ?? [];
  const [picked, setPicked] = useState<string>();
  const trip = trips.find((it) => it.id === (value?.trip ?? picked)) ?? closest(trips);
  if (!trip) return null;
  const to = (it: typeof trip) => onChange({ trip: it.id, name: it.name });
  return (
    <div className="min-w-0 flex-1 space-y-2">
      <CheckboxField
        label={trips.length > 1 ? t("trips.album.also") : t("trips.album.alsoOf", { name: trip.name })}
        description={t("trips.album.whole")}
        checked={!!value}
        onCheckedChange={(on) => (on ? to(trip) : onChange())}
      />
      {trips.length > 1 && (
        <Select
          value={trip.id}
          onValueChange={(id) => {
            setPicked(id);
            if (value) to(trips.find((it) => it.id === id)!);
          }}
        >
          <SelectTrigger aria-label={t("trips.album.which")} className="w-full max-w-64 pointer-coarse:h-11">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {trips.map((it) => (
              <SelectItem key={it.id} value={it.id}>
                {it.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </div>
  );
}

import { toast } from "sonner";

import i18n from "@/i18n";
import { ApiError, request } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

/** A photo for a trip's album: as it was taken, not the smaller copy a message has. */
export type ForAlbum = { trip: string; name: string };

/** What an album takes, kipitdocs's limits: a photo past them isn't offered to. */
export const fitsAlbum = (photo: Blob) => ["image/jpeg", "image/png"].includes(photo.type) && photo.size <= 50 << 20;

/** Closing the page would lose a photo on its way: the browser asks first. */
const stay = (e: BeforeUnloadEvent) => e.preventDefault();
let going = 0;

/**
 * Puts a photo in an album, apart from its message, which has gone: it goes on on another page, a toast says how it
 * went, and it can be tried again, as one that is there already isn't added twice.
 */
export async function toAlbum(photo: Blob, { trip, name }: ForAlbum): Promise<void> {
  const id = toast.loading(i18n.t("trips.album.adding", { name }));
  if (!going++) addEventListener("beforeunload", stay);
  try {
    await request<void>(`/trips/${encodeURIComponent(trip)}/photos`, { method: "POST", body: photo });
    toast.success(i18n.t("trips.album.added", { name }), { id });
  } catch (err) {
    const again = !(err instanceof ApiError && err.code === "album_photo_refused") && { label: i18n.t("trips.album.again"), onClick: () => void toAlbum(photo, { trip, name }) };
    toast.error(i18n.t("trips.album.failed", { name }), { id, description: errorMessage(err), duration: Infinity, closeButton: true, action: again || undefined });
  } finally {
    if (!--going) removeEventListener("beforeunload", stay);
  }
}

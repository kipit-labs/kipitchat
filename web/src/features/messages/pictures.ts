import type { TFunction } from "i18next";

import type { ForAlbum } from "@/features/trips/album";

import type { Message } from "./api";

/** A message's picture, as the server read it from its file: its size keeps its aspect ratio. */
export type Picture = { type: string; width: number; height: number };

/**
 * What goes with a message being written: a picture, or a file as it is. whole is the picture as it was picked, to go in
 * the album of a trip too when its box is ticked.
 */
export type Attached = { kind: "picture"; blob: Blob; whole?: File; album?: ForAlbum } | { kind: "file"; blob: File };

/** What the server takes (internal/domain/picture.go), told before a picture is sent for nothing. */
export const TYPES = ["image/jpeg", "image/png", "image/webp", "image/gif"];
export const MAX_BYTES = 10 << 20;
/** How long a photo's longer side stays: a phone's is far larger than any screen shows. */
const MAX_SIDE = 2560;

export const pictureURL = (m: Message) => `/api/channels/${encodeURIComponent(m.channel_id)}/pictures/${m.id}`;

/**
 * What a message with a picture, a file (its name) or neither says in one line, text being its body's: "Picture: look",
 * or "Picture" alone.
 */
export const inWords = (t: TFunction, picture: boolean, file: string | undefined, text: string) => {
  if (file) return text ? t("files.withText", { name: file, text }) : t("files.file", { name: file });
  return !picture ? text : text ? t("pictures.withText", { text }) : t("pictures.picture");
};

/** What m says in one line, text being its body's; a GIF, its title. */
export const says = (t: TFunction, m: Partial<Pick<Message, "gif" | "picture" | "file" | "missed_call">>, text: string) =>
  m.missed_call ? t("calls.missed") : m.gif ? m.gif.title || t("gifs.gif") : inWords(t, !!m.picture, m.file?.name, text);

/** The file of a paste, a picture first; nothing for a paste of text too, as from a spreadsheet, which gives a picture of it beside. */
export function fileIn(data: DataTransfer): File | undefined {
  if (data.types.includes("text/plain")) return undefined;
  const files = [...data.files];
  return files.find((f) => f.type.startsWith("image/")) ?? files[0];
}

/**
 * A photo (JPEG) larger than MAX_SIDE made that size, upright; any other picture, and one that can't be read here, as
 * it is: the server judges it.
 */
export async function shrink(file: File): Promise<Blob> {
  if (file.type !== "image/jpeg") return file;
  const url = URL.createObjectURL(file);
  try {
    const img = new Image();
    img.src = url;
    await img.decode();
    const scale = MAX_SIDE / Math.max(img.naturalWidth, img.naturalHeight);
    if (scale >= 1) return file;
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(img.naturalWidth * scale);
    canvas.height = Math.round(img.naturalHeight * scale);
    canvas.getContext("2d")!.drawImage(img, 0, 0, canvas.width, canvas.height);
    return (await new Promise<Blob | null>((done) => canvas.toBlob(done, "image/jpeg", 0.88))) ?? file;
  } catch {
    return file;
  } finally {
    URL.revokeObjectURL(url);
  }
}

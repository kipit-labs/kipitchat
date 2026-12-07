// A user id is a ULID.
const id = /[0-9A-HJKMNP-TV-Z]{26}/i;

/** The page of a person to befriend, which is also the link they share. */
export const friendPath = (person: string) => `/friends/${person}`;

/** The id in a pasted link, or an id on its own; undefined without one. */
export const idIn = (text: string): string | undefined => text.match(id)?.[0].toUpperCase();

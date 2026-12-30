import { createContext, useContext } from "react";

import type { Role } from "@/features/communities/api";

export type CardPerson = { id: string; name: string; picture?: string; avatarId?: string; role?: Role };

/** Opens a card; from is what was pressed: it gets the focus back. */
export type OpenCard = (from: HTMLElement) => void;

export type Cards = {
  /** Opens a person's card: undefined for you, a deleted account, and outside a PersonCards. */
  of: (person: CardPerson) => OpenCard | undefined;
  /** The same for who a mention names, among the people here. */
  named: (mention: string) => OpenCard | undefined;
};

export const CardsContext = createContext<Cards>({ of: () => undefined, named: () => undefined });

export const usePersonCard = () => useContext(CardsContext);

import { createInstance } from "i18next";
import { initReactI18next } from "react-i18next";

import en from "@/locales/en.json";
import fr from "@/locales/fr.json";

export const languages = ["en", "fr"] as const;
export type Language = (typeof languages)[number];

/** kipitchat's own strings in lang, without @/i18n: that one reads the browser, and there is none when prerendering. */
export function translations(lang: Language) {
  const i18n = createInstance();
  void i18n.use(initReactI18next).init({
    resources: { en: { translation: en }, fr: { translation: fr } },
    lng: lang,
    initAsync: false,
    interpolation: { escapeValue: false },
  });
  return i18n;
}

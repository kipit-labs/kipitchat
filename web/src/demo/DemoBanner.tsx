import { useTranslation } from "react-i18next";

/** Says the app is the website's demo. Free of the demo's server, so other builds drop it. */
export function DemoBanner() {
  const { t } = useTranslation();
  return (
    <p className="shrink-0 bg-primary px-4 py-1.5 text-center text-sm text-primary-foreground">
      {t("demo.banner")}{" "}
      <a href="https://github.com/kipit-labs/kipitchat#quick-start" className="font-medium underline underline-offset-4">
        {t("demo.install")}
      </a>
    </p>
  );
}

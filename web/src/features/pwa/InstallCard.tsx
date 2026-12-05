import { Smartphone, X } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";

import { focusHeading } from "@/lib/focus";

import { dismissInstall, install, useInstall } from "./install";

/** Offers to install the app: the browser's prompt, or the iPhone's Share steps. Gone once installed or dismissed. */
export function InstallCard() {
  const { t } = useTranslation();
  const how = useInstall();
  if (how === "none") return null;
  // The card goes with the button that had the focus: it moves to the page's heading rather than drop to the body.
  const gone = () => focusHeading(document.querySelector("main"));
  return (
    <section aria-labelledby="install-title" className="mb-3 rounded-xl border bg-card p-3">
      <div className="flex items-start gap-2">
        <Smartphone className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden />
        <h2 id="install-title" className="flex-1 text-sm font-medium">
          {t("install.title")}
        </h2>
        <Button
          size="icon-sm"
          variant="ghost"
          aria-label={t("install.dismiss")}
          onClick={() => {
            dismissInstall();
            gone();
          }}
          className="-mt-1 -mr-1"
        >
          <X />
        </Button>
      </div>
      <p className="mt-1 text-sm text-muted-foreground">{t(how === "ios" ? "install.ios" : "install.description")}</p>
      {how === "prompt" && (
        <Button size="sm" className="mt-3 w-full" onClick={() => install().then(gone, () => toast.error(t("errors.generic")))}>
          {t("install.install")}
        </Button>
      )}
    </section>
  );
}

import { Lock } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { Skeleton } from "@kipit-labs/kipitidy/skeleton";

import { ApiError } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

/** The card while it is asked for, as tall as it will be or so, or why there is none. */
export function Without({ error, tall }: { error: Error | null; tall: string }) {
  const { t } = useTranslation();
  const hidden = error instanceof ApiError && error.status === 404;
  return (
    <Card label={t("trips.card")} busy={!error}>
      {!error ? (
        <Skeleton className={tall} />
      ) : hidden ? (
        <div className="flex gap-3">
          <Lock aria-hidden className="mt-0.5 size-4 shrink-0" />
          <div>
            <p className="font-medium">{t("trips.private")}</p>
            <p className="text-muted-foreground">{t("trips.privateHint")}</p>
          </div>
        </div>
      ) : (
        <p className="text-muted-foreground">{errorMessage(error)}</p>
      )}
    </Card>
  );
}

/** A card under a message, from kipitogether. */
export const Card = ({ label, busy, children }: { label: string; busy?: boolean; children: ReactNode }) => (
  <div role="group" aria-label={label} aria-busy={busy} className="mt-1 mb-0.5 w-100 max-w-full space-y-2 rounded-md border bg-card p-3 whitespace-normal">
    <p className="text-xs text-muted-foreground">kipitogether</p>
    {children}
  </div>
);

export const Open = ({ href, name }: { href: string; name: string }) => {
  const { t } = useTranslation();
  return (
    <Button asChild size="sm" variant="outline" className="ml-auto pointer-coarse:h-11">
      <a href={href} target="_blank" rel="noopener" aria-label={t("trips.openOf", { name })}>
        {t("trips.open")}
      </a>
    </Button>
  );
};

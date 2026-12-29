import { useTranslation } from "react-i18next";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Skeleton } from "@kipit-labs/kipitidy/skeleton";

const header = "flex h-12 shrink-0 items-center border-b px-4";

/** A community's columns before it is there, where they will be; channel is whether one opens, alone on phones. */
export function CommunityLoading({ channel }: { channel: boolean }) {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-0 flex-1">
      <Loading label={t("common.loading")} className="sr-only" />
      <div className={`${channel ? "hidden md:flex" : "flex"} w-full shrink-0 flex-col md:w-60 md:border-r`}>
        <div className={header}>
          <Skeleton className="h-5 w-32" />
        </div>
        <nav aria-label={t("community.channels")} className="flex-1 space-y-3 p-4">
          {["w-24", "w-36", "w-28", "w-32"].map((width) => (
            <Skeleton key={width} className={`h-5 ${width}`} />
          ))}
        </nav>
      </div>
      <div className={`${channel ? "block" : "hidden md:block"} min-w-0 flex-1`}>
        <div className={header}>
          <Skeleton className="h-5 w-28" />
        </div>
      </div>
      <aside aria-label={t("home.members")} className="hidden w-60 shrink-0 border-l lg:block">
        <div className={header}>
          <Skeleton className="h-5 w-24" />
        </div>
      </aside>
    </div>
  );
}

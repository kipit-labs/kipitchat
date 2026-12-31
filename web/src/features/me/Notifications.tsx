import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId } from "react";
import { useTranslation } from "react-i18next";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";
import { Switch } from "@kipit-labs/kipitidy/switch";

import { currentPushSubscription, disablePush, enablePush, pushApi, pushBlocked, pushNeedsInstall, pushSupported } from "@/lib/push";

/** Notifications on this device, as kipitfit has them: turning them on asks the browser's permission, so only on a tap.
 * What each community and channel sends is chosen from their bell. */
export function Notifications() {
  const { t } = useTranslation();
  return (
    <SettingsGroup title={t("push.title")} description={t("push.description")}>
      {import.meta.env.MODE === "demo" ? <p className="text-sm text-muted-foreground">{t("demo.noPush")}</p> : <ThisDevice />}
    </SettingsGroup>
  );
}

function ThisDevice() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const id = useId();
  const supported = pushSupported();
  const server = useQuery({ queryKey: ["push"], queryFn: pushApi.devices, enabled: supported });
  const mine = useQuery({ queryKey: ["push", "this"], queryFn: currentPushSubscription, enabled: supported });
  const on = !!mine.data && !!server.data?.devices.some((d) => d.endpoint === mine.data?.endpoint);
  const toggle = useMutation({
    meta: { error: t("push.failed") },
    mutationFn: async (want: boolean) => (want ? enablePush(server.data!.public_key) : disablePush().then(() => true)),
    onSettled: () => qc.invalidateQueries({ queryKey: ["push"] }),
  });
  if (!supported) return <p className="text-sm text-muted-foreground">{t(pushNeedsInstall() ? "push.needsInstall" : "push.unsupported")}</p>;
  if (pushBlocked() || toggle.data === false) return <p className="text-sm text-muted-foreground">{t("push.blocked")}</p>;
  return (
    <div className="flex items-center justify-between gap-4">
      <label htmlFor={id} className="text-sm font-medium">
        {t("push.thisDevice")}
      </label>
      <Switch
        id={id}
        checked={on}
        disabled={!server.data || mine.isPending || toggle.isPending}
        onCheckedChange={(v) => toggle.mutate(v)}
      />
    </div>
  );
}

import { Maximize, ScreenShare, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { Toggle } from "@kipit-labs/kipitidy/toggle";

import { authQuery, useMe } from "@/lib/auth";

import type { Participant } from "./api";
import { canShare } from "./screens";
import { useCall, useScreens } from "./useCall";

/** Shares a screen or a window, or stops. Nothing where the browser can't (a phone's), nor on a server that has none. */
export function ShareToggle({ size }: { size: "icon" | "icon-sm" }) {
  const { t } = useTranslation();
  const on = useQuery(authQuery).data?.screens;
  const [c, call] = useCall();
  const [s, screens] = useScreens();
  if (!on || !canShare()) return null;
  const inCall = () => call.get().status === "connected" && call.get().channel === c.channel;
  return (
    <Toggle
      variant="outline"
      size={size}
      aria-label={t("screen.share")}
      pressed={s.sharing}
      disabled={c.status !== "connected"}
      onPressedChange={(v) => (v ? void screens.share(inCall) : screens.unshare())}
    >
      <ScreenShare />
    </Toggle>
  );
}

/** Watches the screen p shares in your call, or stops. */
export function WatchButton({ p }: { p: Participant }) {
  const { t } = useTranslation();
  const me = useMe().id;
  const [c] = useCall();
  const [s, screens] = useScreens();
  if (!p.sharing || p.user_id === me || c.channel !== p.channel_id) return null;
  return (
    <Toggle
      size="sm"
      variant="outline"
      aria-label={t("screen.watchOf", { name: p.name })}
      pressed={s.watching === p.user_id}
      disabled={c.status !== "connected"}
      onPressedChange={(v) => (v ? screens.watch(p.user_id) : screens.unwatch())}
    >
      <ScreenShare />
      {t("screen.watch")}
    </Toggle>
  );
}

/** Over the people of your call: the screen you watch, and that you share yours. Its page left, you stop watching. */
export function Stage({ people }: { people: Participant[] }) {
  const { t } = useTranslation();
  const [s, screens] = useScreens();
  const stage = useRef<HTMLDivElement>(null);
  useEffect(() => () => screens.unwatch(), [screens]);
  const close = (end: () => void) => () => {
    stage.current?.focus({ preventScroll: true }); // the button goes
    end();
  };
  const watched = people.find((p) => p.user_id === s.watching);
  return (
    <div ref={stage} tabIndex={-1} className="outline-none">
      {s.sharing && (
        <div role="status" className="mb-4 flex items-center gap-3 rounded-md border p-3 text-sm">
          <ScreenShare className="size-4 shrink-0 text-success" aria-hidden />
          <p className="flex-1">{t("screen.yours")}</p>
          <Button size="sm" variant="outline" onClick={close(() => screens.unshare())}>
            {t("screen.stop")}
          </Button>
        </div>
      )}
      {watched && <Watched key={watched.user_id} name={watched.name} video={s.video} close={close(() => screens.unwatch())} />}
    </div>
  );
}

/** Safari's full screen on an iPhone, which has only the video's own. */
type AppleVideo = HTMLVideoElement & { webkitEnterFullscreen?: () => void };

function Watched({ name, video, close }: { name: string; video?: MediaStream; close: () => void }) {
  const { t } = useTranslation();
  const ref = useRef<AppleVideo>(null);
  const [playing, setPlaying] = useState(false);
  useEffect(() => {
    if (ref.current) ref.current.srcObject = video ?? null;
  }, [video]);
  const fullScreen = () => {
    const v = ref.current;
    if (v?.requestFullscreen) void v.requestFullscreen().catch(() => {}); // refused: it stays as it is
    else v?.webkitEnterFullscreen?.();
  };
  return (
    <figure aria-label={t("screen.of", { name })} className="mb-4 overflow-hidden rounded-md border">
      <div className="relative bg-black">
        <video ref={ref} autoPlay muted playsInline aria-label={t("screen.of", { name })} className="aspect-video max-h-[60dvh] w-full object-contain" onPlaying={() => setPlaying(true)} />
        {!playing && <p className="absolute inset-0 flex items-center justify-center text-sm text-white">{t("screen.loading")}</p>}
      </div>
      <figcaption className="flex items-center gap-2 p-2 text-sm">
        <span className="min-w-0 flex-1 truncate">{t("screen.of", { name })}</span>
        <Button size="sm" variant="outline" onClick={fullScreen}>
          <Maximize />
          {t("screen.fullScreen")}
        </Button>
        <Button size="icon-sm" variant="ghost" aria-label={t("screen.close")} onClick={close}>
          <X />
        </Button>
      </figcaption>
    </figure>
  );
}

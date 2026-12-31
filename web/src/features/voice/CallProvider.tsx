import { useEffect, useState, useSyncExternalStore, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { unlockSounds } from "@/lib/sounds";
import { useSocket } from "@/features/messages/live";
import { ApiError } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

import { Call, pttKey } from "./call";
import { Company, useCues } from "./callSounds";
import { microphone } from "./microphone";
import { display, Screens } from "./screens";
import { CallContext, ScreensContext } from "./useCall";

/**
 * Holds the tab's voice call, under the socket that signals it, and plays the others' audio: the call goes on from
 * page to page. With push-to-talk on, holding V talks (outside a text field). Leaves on sign-out.
 */
export function CallProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const socket = useSocket();
  const [screens] = useState(
    () =>
      new Screens({
        send: (type, d) => socket?.send(type, d),
        display,
        peer: () => new RTCPeerConnection(),
        failed: (code, params) => toast.error(code === "no_screen" ? t("screen.noScreen") : errorMessage(new ApiError(0, t("errors.generic"), code, params))),
      }),
  );
  const [call] = useState(
    // No STUN nor TURN server: the SFU's address is a host candidate (docs/design.md, Voice).
    () =>
      new Call({
        send: (t, d) => socket?.send(t, d),
        // The website's demo has no server to call through: it says so (errors.ts) rather than ask for the microphone.
        microphone: import.meta.env.MODE === "demo" ? () => Promise.reject(new Error("demo")) : microphone,
        // The server ends the screens with the call, and one joined again starts without; a drop that comes back keeps them.
        peer: () => {
          screens.close();
          return new RTCPeerConnection();
        },
      }),
  );
  useCues(call);
  useEffect(unlockSounds, []);
  useEffect(() => {
    const off = call.subscribe(() => !call.get().channel && screens.close());
    return () => void off();
  }, [call, screens]);
  useEffect(() => {
    const offs = [socket?.on(call.receive), socket?.on(screens.receive), socket?.onDown(call.down)];
    const online = () => call.online();
    const key = (e: KeyboardEvent) => {
      const held = pttKey(e);
      if (held !== undefined && call.get().ptt) call.hold(held);
    };
    // A tab left lets go: its keyup goes to another window.
    const blur = () => call.hold(false);
    const hidden = () => document.hidden && call.hold(false);
    addEventListener("online", online);
    addEventListener("offline", call.offline);
    addEventListener("keydown", key);
    addEventListener("keyup", key);
    addEventListener("blur", blur);
    document.addEventListener("visibilitychange", hidden);
    return () => {
      for (const off of offs) off?.();
      removeEventListener("online", online);
      removeEventListener("offline", call.offline);
      removeEventListener("keydown", key);
      removeEventListener("keyup", key);
      removeEventListener("blur", blur);
      document.removeEventListener("visibilitychange", hidden);
      call.leave();
    };
  }, [socket, call, screens]);
  return (
    <CallContext value={call}>
      <ScreensContext value={screens}>{children}</ScreensContext>
      <CallAudio call={call} />
    </CallContext>
  );
}

/** The others' audio, silent while deafened, and the sounds of their coming and going. */
function CallAudio({ call }: { call: Call }) {
  const s = useSyncExternalStore(call.subscribe, call.get);
  if (!s.channel) return null;
  return (
    <>
      <Company key={s.channel} s={s} channel={s.channel} />
      {[...s.remotes].map(([user, stream]) => (
        <audio
          key={user}
          autoPlay
          muted={s.deafened}
          ref={(a) => {
            if (a && a.srcObject !== stream) a.srcObject = stream;
          }}
        />
      ))}
    </>
  );
}

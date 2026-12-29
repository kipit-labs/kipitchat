import { useEffect, useState, useSyncExternalStore, type ReactNode } from "react";

import { unlockSounds } from "@/lib/sounds";
import { useSocket } from "@/features/messages/live";

import { Call, pttKey } from "./call";
import { Company, useCues } from "./callSounds";
import { microphone } from "./microphone";
import { CallContext } from "./useCall";

/**
 * Holds the tab's voice call, under the socket that signals it, and plays the others' audio: the call goes on from
 * page to page. With push-to-talk on, holding V talks (outside a text field). Leaves on sign-out.
 */
export function CallProvider({ children }: { children: ReactNode }) {
  const socket = useSocket();
  const [call] = useState(
    // No STUN nor TURN server: the SFU's address is a host candidate (docs/design.md, Voice).
    () => new Call({ send: (t, d) => socket?.send(t, d), microphone, peer: () => new RTCPeerConnection() }),
  );
  useCues(call);
  useEffect(unlockSounds, []);
  useEffect(() => {
    const off = socket?.on(call.receive);
    const offDown = socket?.onDown(call.down);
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
      off?.();
      offDown?.();
      removeEventListener("online", online);
      removeEventListener("offline", call.offline);
      removeEventListener("keydown", key);
      removeEventListener("keyup", key);
      removeEventListener("blur", blur);
      document.removeEventListener("visibilitychange", hidden);
      call.leave();
    };
  }, [socket, call]);
  return (
    <CallContext value={call}>
      {children}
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

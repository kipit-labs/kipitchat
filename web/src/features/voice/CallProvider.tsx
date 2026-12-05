import { useEffect, useState, useSyncExternalStore, type ReactNode } from "react";

import { useSocket } from "@/features/messages/live";

import { Call } from "./call";
import { CallContext } from "./useCall";

/** The microphone, with the browser's echo cancelling: a call with speakers needs it. */
function microphone() {
  if (!navigator.mediaDevices?.getUserMedia || typeof RTCPeerConnection === "undefined")
    return Promise.reject(new TypeError("no WebRTC"));
  return navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true } });
}

/** Whether a key went to something one types in, where V is a letter, not push-to-talk. */
const typing = (t: EventTarget | null) =>
  t instanceof HTMLElement && (t.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName));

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
  useEffect(() => {
    const off = socket?.on(call.receive);
    const online = () => call.online();
    const key = (e: KeyboardEvent) => {
      if (e.code !== "KeyV" || e.repeat || e.ctrlKey || e.metaKey || e.altKey || typing(e.target)) return;
      if (call.get().ptt) call.hold(e.type === "keydown");
    };
    const blur = () => call.hold(false);
    addEventListener("online", online);
    addEventListener("keydown", key);
    addEventListener("keyup", key);
    addEventListener("blur", blur);
    return () => {
      off?.();
      removeEventListener("online", online);
      removeEventListener("keydown", key);
      removeEventListener("keyup", key);
      removeEventListener("blur", blur);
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

/** The others' audio, silent while deafened. */
function CallAudio({ call }: { call: Call }) {
  const s = useSyncExternalStore(call.subscribe, call.get);
  if (!s.channel) return null;
  return [...s.remotes].map(([user, stream]) => (
    <audio
      key={user}
      autoPlay
      muted={s.deafened}
      ref={(a) => {
        if (a && a.srcObject !== stream) a.srcObject = stream;
      }}
    />
  ));
}

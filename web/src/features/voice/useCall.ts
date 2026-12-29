import { createContext, use, useSyncExternalStore } from "react";

import type { Call, CallState } from "./call";
import type { Screens, ScreensState } from "./screens";

export const CallContext = createContext<Call | null>(null);
export const ScreensContext = createContext<Screens | null>(null);

/** The tab's call and its state. */
export function useCall(): [CallState, Call] {
  const call = use(CallContext);
  if (!call) throw new Error("useCall outside CallProvider");
  return [useSyncExternalStore(call.subscribe, call.get), call];
}

/** The screens the tab shares and watches in its call. */
export function useScreens(): [ScreensState, Screens] {
  const screens = use(ScreensContext);
  if (!screens) throw new Error("useScreens outside CallProvider");
  return [useSyncExternalStore(screens.subscribe, screens.get), screens];
}

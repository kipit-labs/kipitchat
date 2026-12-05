import { createContext, use, useSyncExternalStore } from "react";

import type { Call, CallState } from "./call";

export const CallContext = createContext<Call | null>(null);

/** The tab's call and its state. */
export function useCall(): [CallState, Call] {
  const call = use(CallContext);
  if (!call) throw new Error("useCall outside CallProvider");
  return [useSyncExternalStore(call.subscribe, call.get), call];
}

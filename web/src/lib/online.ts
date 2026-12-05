import { useSyncExternalStore } from "react";

const subscribe = (changed: () => void) => {
  addEventListener("online", changed);
  addEventListener("offline", changed);
  return () => {
    removeEventListener("online", changed);
    removeEventListener("offline", changed);
  };
};

/** Whether the browser has a connection: offline, the app says what it shows may be out of date. */
export const useOnline = () => useSyncExternalStore(subscribe, () => navigator.onLine);

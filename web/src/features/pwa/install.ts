import { useSyncExternalStore } from "react";

// How the app installs, as in kipitfit (src/lib/install.ts), with the card's dismissal remembered on this device.

/** Chrome's install prompt event, not in TypeScript's DOM types. */
type InstallPrompt = Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: "accepted" | "dismissed" }> };

/**
 * How the app can be installed here: with the browser's prompt ("prompt": Chrome, Edge, Android), by hand on iPhone
 * and iPad ("ios": Share, then Add to Home Screen), or not at all ("none": installed already, the card dismissed, or a
 * browser that can't).
 */
export type InstallState = "prompt" | "ios" | "none";

export const DISMISSED = "kipitchat.install-dismissed";

/** The state from what the browser says: installed, holding a prompt, an iPhone's; and the card dismissed. */
export function installState(s: { installed: boolean; prompt: boolean; ios: boolean; dismissed: boolean }): InstallState {
  if (s.installed || s.dismissed) return "none";
  return s.prompt ? "prompt" : s.ios ? "ios" : "none";
}

let deferred: InstallPrompt | null = null;
let installed = false;
let dismissed = false;
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((l) => l());

if (typeof window !== "undefined") {
  installed = matchMedia("(display-mode: standalone)").matches || (navigator as { standalone?: boolean }).standalone === true;
  try {
    dismissed = localStorage.getItem(DISMISSED) === "1";
  } catch {
    // Storage blocked: the card shows each visit.
  }
  // The browser fires it once, early: kept from the start for when the user taps Install.
  window.addEventListener("beforeinstallprompt", (e) => {
    e.preventDefault();
    deferred = e as InstallPrompt;
    emit();
  });
  window.addEventListener("appinstalled", () => {
    installed = true;
    deferred = null;
    emit();
  });
}

const snapshot = () =>
  installState({ installed, prompt: !!deferred, ios: /iPad|iPhone|iPod/.test(navigator.userAgent), dismissed });

export function useInstall() {
  return useSyncExternalStore((l) => {
    listeners.add(l);
    return () => listeners.delete(l);
  }, snapshot);
}

/** Opens the browser's install prompt; the card goes once it's accepted. */
export async function install() {
  const e = deferred;
  if (!e) return;
  await e.prompt();
  if ((await e.userChoice).outcome === "accepted") installed = true;
  deferred = null;
  emit();
}

/** Hides the card on this device for good. */
export function dismissInstall() {
  dismissed = true;
  try {
    localStorage.setItem(DISMISSED, "1");
  } catch {
    // Storage blocked: hidden until the page reloads.
  }
  emit();
}

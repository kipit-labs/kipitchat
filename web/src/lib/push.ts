import { isIOS } from "@kipit-labs/kipitidy/use-install";

import { request } from "@/lib/api";

// This browser's side of Web Push, as in kipitfit: the service worker shows what the server sends (public/sw.js).

export type PushDevice = { name: string; endpoint: string; created_at: string };

const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) });

export const pushApi = {
  devices: () => request<{ public_key: string; devices: PushDevice[] }>("/push"),
  subscribe: (name: string, sub: PushSubscriptionJSON) => request<void>("/push/subscription", json("PUT", { name, ...sub })),
  unsubscribe: (endpoint: string) => request<void>("/push/subscription", json("DELETE", { endpoint })),
};

/** Push needs a secure context (HTTPS or localhost) and a browser with the Push API. */
export const pushSupported = () => window.isSecureContext && "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;

/** iPhone and iPad have push only in the app added to the home screen. */
export const pushNeedsInstall = () => isIOS() && !("PushManager" in window);

/** The user blocked notifications for this site: only the browser's settings let them back. */
export const pushBlocked = () => "Notification" in window && Notification.permission === "denied";

/** This browser's push subscription, if it has one. */
export async function currentPushSubscription() {
  if (!pushSupported()) return null;
  const reg = await navigator.serviceWorker.getRegistration("/");
  return (await reg?.pushManager.getSubscription()) ?? null;
}

/** Asks for the permission (so only on a tap), subscribes this browser with the server's key and registers it. False
 * when refused. */
export async function enablePush(publicKey: string) {
  if ((await Notification.requestPermission()) !== "granted") return false;
  await subscribeHere(publicKey);
  return true;
}

/**
 * Binds this browser's subscription, if it has one and may notify, to the session signed in now: a subscription
 * pushes only while the session it was made with lasts, so after signing out and in again it would stay silent. One
 * made with a key the server no longer has is made anew.
 */
export async function rebindPush() {
  if (!pushSupported() || Notification.permission !== "granted" || !(await currentPushSubscription())) return;
  await subscribeHere((await pushApi.devices()).public_key);
}

/** Subscribes this browser with publicKey, the permission granted, and registers it under the session. */
async function subscribeHere(publicKey: string) {
  await navigator.serviceWorker.register("/sw.js");
  const reg = await navigator.serviceWorker.ready;
  const key = fromB64(publicKey);
  let sub = await reg.pushManager.getSubscription();
  const old = sub?.options.applicationServerKey;
  // Made with another key (the server's were lost and made anew): unusable.
  if (sub && (!old || !sameBytes(new Uint8Array(old), key))) {
    await sub.unsubscribe();
    sub = null;
  }
  sub ??= await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
  await pushApi.subscribe(deviceName(navigator.userAgent), sub.toJSON());
}

export async function disablePush() {
  const sub = await currentPushSubscription();
  if (!sub) return;
  await pushApi.unsubscribe(sub.endpoint);
  await sub.unsubscribe();
}

const fromB64 = (s: string) => Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
const sameBytes = (a: Uint8Array, b: Uint8Array) => a.length === b.length && a.every((v, i) => v === b[i]);

/** "Chrome on Android", to tell devices apart. */
export function deviceName(ua: string) {
  const browser = /Edg\//.test(ua) ? "Edge" : /Firefox\/|FxiOS/.test(ua) ? "Firefox" : /Chrome\/|CriOS/.test(ua) ? "Chrome" : /Safari\//.test(ua) ? "Safari" : "Browser";
  const os = /iPhone|iPad|iPod/.test(ua)
    ? "iOS"
    : /Android/.test(ua)
      ? "Android"
      : /Mac OS X/.test(ua)
        ? "macOS"
        : /Windows/.test(ua)
          ? "Windows"
          : /Linux|CrOS/.test(ua)
            ? "Linux"
            : "";
  return os ? `${browser} on ${os}` : browser;
}

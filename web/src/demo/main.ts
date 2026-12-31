// The website's demo: the app and its server, both in this tab (@kipit-labs/kipitidy/demo-page). Reloading starts it over.
import { accountsNamespace } from "@kipit-labs/accounts";
import { giveFiles, startDemo, takeLanguage } from "@kipit-labs/kipitidy/demo-page";

import i18n, { isLanguage, languages, setLanguage } from "@/i18n";

import type { Clock, Dial } from "./protocol";
import { live } from "./script";
import { seed } from "./seed";
import { PortSocket } from "./socket";

const base = import.meta.env.BASE_URL;

const lang = takeLanguage();
if (isLanguage(lang)) setLanguage(lang);

await startDemo({
  worker: () => new Worker(new URL("./server.ts", import.meta.url), { type: "module" }),
  base,
  texts: {
    starting: i18n.t("demo.starting"),
    unsupported: i18n.t("demo.unsupported"),
    stuck: i18n.t("demo.stuck"),
    failed: (error) => i18n.t("demo.failed", { error }),
  },
  downloaded: 0.7,
  prepare: async (server, progress) => {
    for (const l of languages) i18n.addResourceBundle(l, accountsNamespace, { passkeys: { unavailable: i18n.getResource(l, "translation", "demo.noPasskey") } }, true, true);
    giveFiles();
    /** The app's WebSocket, to the server in the worker; as a made-up member's, or the visitor's. */
    class ServerSocket extends PortSocket {
      constructor(url: string, as = "") {
        const { port1, port2 } = new MessageChannel();
        super(port1);
        server.worker.postMessage({ dial: url.replace(/^ws/, "http"), as } satisfies Dial, [port2]);
      }
    }
    window.WebSocket = ServerSocket as unknown as typeof WebSocket;
    const club = await seed((clock) => void server.order({ clock } satisfies Clock), progress);
    // An address of another visit's community or conversation leads nowhere: it opens the club's.
    if (!/^(friends\/?$|settings|admin)/.test(location.pathname.slice(base.length))) history.replaceState(null, "", `${base}c/${club.id}/${club.rooms.tuesday}`);
    live(club, ServerSocket);
  },
  open: () => import("../main"),
});

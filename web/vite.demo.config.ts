import { demo } from "@kipit-labs/kipitidy/demo-vite";
import { mergeConfig } from "vite";

import app from "./vite.config";

export default mergeConfig(app, {
  plugins: [
    demo({
      id: "kipitchat",
      icon: "/icon.svg",
      light: { ink: "#16161a", bar: "#a85500" },
      dark: { when: ".dark", ink: "#fafafa", bar: "#ff9f1c" },
    }),
  ],
});

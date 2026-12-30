import { useQuery } from "@tanstack/react-query";
import { themeCSS } from "@kipit-labs/kipitidy/app-theme";

import { authQuery } from "@/lib/auth";

/** The theme kipitid's admin has kipitchat take, over index.css's own colours; nothing without one. */
export function Theme() {
  const css = themeCSS(useQuery(authQuery).data?.theme ?? {});
  return css ? <style>{css}</style> : null;
}

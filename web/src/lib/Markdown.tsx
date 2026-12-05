import { useMemo, type ReactNode } from "react";

import { parse, type Node } from "./markdown";

/**
 * A message body as React elements: its markdown (lib/markdown) and nothing else, never HTML. @everyone, in any case,
 * stands out only when everyone is true (its author may call everyone); otherwise it is text like any other, as for
 * the server, which never takes it for one person's name.
 */
export function Markdown({ text, everyone = false }: { text: string; everyone?: boolean }) {
  // A list re-renders on every event: each body is parsed once.
  const nodes = useMemo(() => parse(text), [text]);
  return <>{render(nodes, everyone)}</>;
}

const mention = "rounded-sm bg-primary/15 px-0.5 font-medium text-primary";

function render(nodes: Node[], everyone: boolean): ReactNode[] {
  return nodes.map((n, k) => {
    switch (n.t) {
      case "text":
        return n.v;
      case "b":
        return <strong key={k}>{render(n.c, everyone)}</strong>;
      case "i":
        return <em key={k}>{render(n.c, everyone)}</em>;
      case "s":
        return <s key={k}>{render(n.c, everyone)}</s>;
      case "code":
        return (
          <code key={k} className="rounded-sm bg-muted px-1 py-0.5 font-mono text-[0.9em]">
            {n.v}
          </code>
        );
      case "pre":
        return (
          <pre key={k} className="my-1 overflow-x-auto rounded-md bg-muted p-2 font-mono text-[0.9em] whitespace-pre">
            <code>{n.v}</code>
          </pre>
        );
      case "link":
        return (
          <a key={k} href={n.href} target="_blank" rel="noopener noreferrer nofollow" className="text-primary underline underline-offset-2">
            {render(n.c, everyone)}
            {n.host && <span className="text-muted-foreground no-underline"> ({n.host})</span>}
          </a>
        );
      case "mention":
        return n.v.toLowerCase() !== "everyone" || everyone ? (
          <span key={k} className={mention}>
            @{n.v}
          </span>
        ) : (
          `@${n.v}`
        );
    }
  });
}

/**
 * kipitchat's markdown: a small subset, parsed into nodes the app renders as React elements, never as HTML. Bold
 * (**), italic (* or _), strikethrough (~~), inline code (`), code blocks (```), links ([text](url) and bare URLs, only
 * http, https and mailto), mentions (@name, @everyone). A backslash makes the next mark plain text. Anything else is
 * text. Bidi controls are dropped, so a link can't read backwards; a link whose text isn't its URL shows its host.
 * Linear time: each mark looks for its closer once, through a cache that only moves forward, and every other scan
 * only moves forward too (markdown.test.tsx holds hostile inputs to a time bound).
 */
export type Node =
  | { t: "text"; v: string }
  | { t: "b" | "i" | "s"; c: Node[] }
  | { t: "code" | "pre"; v: string }
  /** host: where a link whose text isn't its URL goes, shown beside it. */
  | { t: "link"; href: string; c: Node[]; host?: string }
  | { t: "mention"; v: string };

/** How deep marks nest; deeper ones stay text. */
const maxDepth = 4;

/** A character of a link's path, query or fragment, or of a mailto address: "%" only as an escape, none of \ < > " { } | ^ ` (nor spaces and controls, refused first). */
const hrefChar = String.raw`(?:[^\p{Cc}\\<>"{}|^\x60%]|%[0-9A-Fa-f]{2})`;
/**
 * The URLs links take: http or https with a host (letters, digits, marks, "_", "." and "-", or an IPv6 address in
 * brackets, no user) and maybe a port, or mailto. One rule, the same regexp as the server's (mentions.go), rather than
 * the browser's URL parser here and Go's there, which differ on what they take.
 */
const hrefRule = new RegExp(
  String.raw`^(?:[hH][tT][tT][pP][sS]?:\/\/(?:[\p{L}\p{N}\p{M}_.-]+|\[[0-9A-Fa-f:.]+\])(?::([0-9]{1,5}))?(?:[/?#]${hrefChar}*)?|[mM][aA][iI][lL][tT][oO]:${hrefChar}+)$`,
  "u",
);

/** The URL raw names, if links take it (hrefRule); undefined otherwise. */
export function safeHref(raw: string): string | undefined {
  const s = raw.trim();
  if (!s || /[\s\p{Cc}]/u.test(s)) return undefined;
  const m = hrefRule.exec(s);
  if (!m || Number(m[1] ?? 0) > 65535) return undefined;
  try {
    return new URL(s).href;
  } catch {
    return s; // a host the browser won't take, still http or https: the browser says so when followed
  }
}

/** Where href goes: its host (and port), or a mailto's address. */
const hostOf = (href: string) => /^https?:\/\/([^/?#]*)/i.exec(href)?.[1] ?? href.replace(/^mailto:/i, "");

/** Bidi controls (embeddings, overrides, isolates, marks), which could make a link's text or a URL read backwards. */
const bidi = /[\u200e\u200f\u202a-\u202e\u2066-\u2069]/g;

/** The nodes of src. */
export function parse(src: string): Node[] {
  src = src.replace(bidi, "");
  const out: Node[] = [];
  let at = 0;
  while (at < src.length) {
    const open = src.indexOf("```", at);
    const close = open < 0 ? -1 : src.indexOf("```", open + 3);
    if (close < 0) break;
    push(out, inline(src.slice(at, open), 0, true));
    // A word alone on the fence's line names the language: not code.
    let code = src.slice(open + 3, close);
    const lang = /^[\w+-]*\n/.exec(code);
    if (lang) code = code.slice(lang[0].length);
    out.push({ t: "pre", v: code.replace(/\n$/, "") });
    at = close + 3;
  }
  push(out, inline(src.slice(at), 0, true));
  return out;
}

/** Appends nodes to out, merging neighbouring text. */
function push(out: Node[], nodes: Node[]) {
  for (const n of nodes) {
    const last = out[out.length - 1];
    if (n.t === "text" && last?.t === "text") last.v += n.v;
    else if (n.t !== "text" || n.v) out.push(n);
  }
}

const marks: Record<string, "b" | "i" | "s"> = { "**": "b", "~~": "s", "*": "i", _: "i" };
const escapable = new Set([..."*_~`[]@\\"]);
const space = /\s/;
/** Letters, digits and marks, as राम and Zoë written decomposed need them. */
const word = /[\p{L}\p{N}\p{M}]/u;
const mentionName = /[\p{L}\p{N}\p{M}_.-]+/uy;
/** The character before i in s, and the one at i: whole, astral ones too, as the server reads characters. */
const before = (s: string, i: number) => {
  const c = s.codePointAt(i - 2);
  return c !== undefined && c > 0xffff ? String.fromCodePoint(c) : s.charAt(i - 1);
};
const char = (s: string, i: number) => {
  const c = s.codePointAt(i);
  return c === undefined ? "" : String.fromCodePoint(c);
};

/** The inline nodes of s, at depth; links only where links is true (not inside another link's text). */
function inline(s: string, depth: number, links: boolean): Node[] {
  const out: Node[] = [];
  // find(needle, from) is the first needle at or after from that ok takes; from only goes forward for a needle (the
  // marks are met left to right), so the answer for an earlier from still holds while it lies ahead: each needle's
  // scans don't overlap, and s is read once per needle.
  const cache = new Map<string, { from: number; at: number }>();
  const find = (needle: string, from: number, ok: (at: number) => boolean = () => true) => {
    const c = cache.get(needle);
    if (c && from >= c.from && (c.at < 0 || c.at >= from)) return c.at;
    let at = s.indexOf(needle, from);
    while (at >= 0 && !ok(at)) at = s.indexOf(needle, at + 1);
    cache.set(needle, { from, at });
    return at;
  };
  let text = 0; // where the pending text starts
  const emit = (i: number, node: Node, next: number) => {
    push(out, [{ t: "text", v: s.slice(text, i) }, node]);
    text = next;
    return next;
  };
  const boundary = (i: number) => i === 0 || space.test(s[i - 1]) || s[i - 1] === "(";
  // Where the bare URL that starts before it ends (a space or "<"), and up to where none may start: a failed one isn't
  // tried again from inside itself.
  let stop = -1;
  let noURL = 0;
  // The last [text](url)'s URL checked, by where it ends: the brackets before it share it.
  let checked = { end: -1, href: undefined as string | undefined };
  let i = 0;
  while (i < s.length) {
    const ch = s[i];
    if (ch === "\\" && escapable.has(s[i + 1])) {
      push(out, [{ t: "text", v: s.slice(text, i) }]);
      text = i + 1; // the mark itself stays, as text
      i += 2;
      continue;
    }
    if (ch === "`") {
      const end = find("`", i + 1);
      if (end > i + 1) {
        i = emit(i, { t: "code", v: s.slice(i + 1, end) }, end + 1);
        continue;
      }
    }
    const mark = s.startsWith("**", i) ? "**" : s.startsWith("~~", i) ? "~~" : ch === "*" || ch === "_" ? ch : "";
    // _ only between words: my_var_name stays text.
    const opens = mark !== "_" || i === 0 || !word.test(before(s, i));
    if (mark && opens && depth < maxDepth && s[i + mark.length] && !space.test(s[i + mark.length])) {
      // The closer: the next mark with something before it that isn't a space (and for _, no word after it).
      const end = find(mark, i + mark.length + 1, (e) => !space.test(s[e - 1]) && (mark !== "_" || !word.test(char(s, e + 1))));
      if (end > 0) {
        i = emit(i, { t: marks[mark], c: inline(s.slice(i + mark.length, end), depth + 1, links) }, end + mark.length);
        continue;
      }
    }
    if (mark) {
      i += mark.length;
      continue;
    }
    if (ch === "[" && links && depth < maxDepth) {
      const mid = find("](", i + 1);
      const end = mid < 0 ? -1 : find(")", mid + 2);
      if (end >= 0 && checked.end !== end) checked = { end, href: safeHref(s.slice(mid + 2, end)) };
      const nl = find("\n", i + 1);
      const href = end < 0 ? undefined : checked.href;
      if (href && mid > i + 1 && (nl < 0 || nl > mid)) {
        const c = inline(s.slice(i + 1, mid), depth + 1, false);
        const text = plain(c).trim();
        const url = s.slice(mid + 2, end).trim();
        const host = text === url || text === href ? undefined : hostOf(href);
        i = emit(i, { t: "link", href, c, ...(host && { host }) }, end + 1);
        continue;
      }
    }
    if (links && i >= noURL && (ch === "h" || ch === "H" || ch === "m" || ch === "M") && boundary(i)) {
      const head = s.slice(i, i + 8).toLowerCase();
      if (head.startsWith("http://") || head.startsWith("https://") || head.startsWith("mailto:")) {
        if (stop < i) for (stop = i; stop < s.length && !space.test(s[stop]) && s[stop] !== "<"; ) stop++;
        let end = stop;
        while (end > i && ".,;:!?)]'\"".includes(s[end - 1])) end--;
        const raw = s.slice(i, end);
        const href = safeHref(raw);
        if (href) {
          i = emit(i, { t: "link", href, c: [{ t: "text", v: raw }] }, end);
          continue;
        }
        noURL = stop;
      }
    }
    if (ch === "@" && boundary(i)) {
      mentionName.lastIndex = i + 1;
      const m = mentionName.exec(s);
      let name = m?.[0] ?? "";
      let n = name.length;
      while (n > 0 && name[n - 1] === ".") n--; // a sentence's full stop isn't the name's
      name = name.slice(0, n);
      if (name) {
        i = emit(i, { t: "mention", v: name }, i + 1 + name.length);
        continue;
      }
    }
    i++;
  }
  push(out, [{ t: "text", v: s.slice(text) }]);
  return out;
}

/** The names mentioned in nodes, in order. */
export const mentions = (nodes: Node[]): string[] => nodes.flatMap((n) => (n.t === "mention" ? [n.v] : "c" in n ? mentions(n.c) : []));

/** The plain text of nodes, as a screen reader's announcement or a reply's preview says it. */
export function plain(nodes: Node[]): string {
  return nodes
    .map((n) => (n.t === "mention" ? `@${n.v}` : "v" in n ? n.v : plain(n.c)))
    .join("");
}

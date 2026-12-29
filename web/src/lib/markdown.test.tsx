import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { Markdown } from "./Markdown";
import { parse, plain, safeHref, type Node } from "./markdown";

const html = (text: string, everyone = false) => renderToStaticMarkup(<Markdown text={text} everyone={everyone} />);

describe("parse", () => {
  it.each([
    ["plain", "hello", [{ t: "text", v: "hello" }]],
    ["bold", "**hi**", [{ t: "b", c: [{ t: "text", v: "hi" }] }]],
    ["italic", "*hi* _yo_", [{ t: "i", c: [{ t: "text", v: "hi" }] }, { t: "text", v: " " }, { t: "i", c: [{ t: "text", v: "yo" }] }]],
    ["strike", "~~no~~", [{ t: "s", c: [{ t: "text", v: "no" }] }]],
    ["nested", "**a _b_**", [{ t: "b", c: [{ t: "text", v: "a " }, { t: "i", c: [{ t: "text", v: "b" }] }] }]],
    ["code", "a `**x**` b", [{ t: "text", v: "a " }, { t: "code", v: "**x**" }, { t: "text", v: " b" }]],
    ["block", "a\n```js\nlet x = 1\n```\nb", [{ t: "text", v: "a\n" }, { t: "pre", v: "let x = 1" }, { t: "text", v: "\nb" }]],
    ["unclosed", "**a *b `c", [{ t: "text", v: "**a *b `c" }]],
    ["spaced marks", "2 * 3 * 4", [{ t: "text", v: "2 * 3 * 4" }]],
    ["escaped", "\\*not\\* \\@x", [{ t: "text", v: "*not* @x" }]],
    ["link", "[site](https://example.com/a?b=1)", [{ t: "link", href: "https://example.com/a?b=1", c: [{ t: "text", v: "site" }], host: "example.com" }]],
    ["bare link", "see https://example.com.", [{ t: "text", v: "see " }, { t: "link", href: "https://example.com/", c: [{ t: "text", v: "https://example.com" }] }, { t: "text", v: "." }]],
    ["mention", "hi @Ana.", [{ t: "text", v: "hi " }, { t: "mention", v: "Ana" }, { t: "text", v: "." }]],
    ["not a mention", "a@b.c", [{ t: "text", v: "a@b.c" }]],
    ["snake_case", "my_var_name and _this_", [{ t: "text", v: "my_var_name and " }, { t: "i", c: [{ t: "text", v: "this" }] }]],
    ["bidi controls", "a\u202eb\u2066c\u200fd", [{ t: "text", v: "abcd" }]],
    ["masked link", "[bank](https://evil.example/x)", [{ t: "link", href: "https://evil.example/x", c: [{ t: "text", v: "bank" }], host: "evil.example" }]],
    ["link named by its URL", "[https://a.example/](https://a.example/)", [{ t: "link", href: "https://a.example/", c: [{ t: "text", v: "https://a.example/" }] }]],
  ])("%s", (_, src, want) => expect(parse(src)).toEqual(want));

  it("tells the plain text", () => expect(plain(parse("**a** `b` @c [d](https://e.f)"))).toBe("a b @c d"));
});

describe("safeHref", () => {
  it.each([
    ["https://example.com", "https://example.com/"],
    ["http://example.com/x", "http://example.com/x"],
    ["mailto:ana@example.com", "mailto:ana@example.com"],
    ["javascript:alert(1)", undefined],
    ["JaVaScRiPt:alert(1)", undefined],
    ["java\tscript:alert(1)", undefined],
    [" javascript:alert(1)", undefined],
    ["data:text/html,<script>alert(1)</script>", undefined],
    ["vbscript:msgbox(1)", undefined],
    ["//evil.example", undefined],
    ["/relative", undefined],
    ["file:///etc/passwd", undefined],
    ["", undefined],
    ["HTTPS://Example.com:8080/a", "https://example.com:8080/a"],
    ["https://example.com:65536", undefined],
    ["https://ana@example.com", undefined],
    ["https://example.com/%zz", undefined],
    // the rule takes it, the browser's parser doesn't: kept as written
    ["http://xn--a.test/x", "http://xn--a.test/x"],
  ])("%s", (raw, want) => expect(safeHref(raw)).toBe(want));
  it("shows the host of a link the browser can't parse", () =>
    expect(parse("[a](http://xn--a.test/x)")).toEqual([{ t: "link", href: "http://xn--a.test/x", host: "xn--a.test", c: [{ t: "text", v: "a" }] }]));
});

describe("Markdown", () => {
  it("never renders HTML from the text", () => {
    for (const evil of ["<script>alert(1)</script>", '<img src=x onerror="alert(1)">', "**<b>x</b>**", "`<i>`", "```\n<svg onload=alert(1)>\n```"]) {
      const out = html(evil);
      expect(out).not.toMatch(/<(script|img|svg|b|i)[\s>]/);
      expect(out).toContain("&lt;");
    }
  });

  it("links only to http, https and mailto, opened apart", () => {
    expect(html("[x](javascript:alert(1))")).toBe("[x](javascript:alert(1))");
    expect(html('[x](https://a.example/"onmouseover="alert(1))')).not.toContain('"onmouseover');
    expect(html("javascript:alert(1)")).toBe("javascript:alert(1)");
    expect(html("[x](https://a.example)")).toBe(
      '<a href="https://a.example/" target="_blank" rel="noopener noreferrer nofollow" class="text-primary underline underline-offset-2">x<span class="text-muted-foreground no-underline"> (a.example)</span></a>',
    );
  });

  it("shows where a link really goes", () => {
    // Its text can't pass for another site, nor be turned around by bidi controls.
    expect(html("[https://bank.example](https://evil.example)")).toContain("(evil.example)");
    expect(html("[\u202eelpmaxe.knab](https://evil.example)")).not.toContain("\u202e");
    expect(html("https://evil.example/\u202egpj.exe")).toContain('href="https://evil.example/gpj.exe"');
  });

  it("makes @everyone stand out only for those who may call everyone", () => {
    expect(html("@everyone")).toBe("@everyone");
    expect(html("@Everyone")).toBe("@Everyone"); // in any case, as the server reads it
    expect(html("@EVERYONE", true)).toContain("<span");
    expect(html("@everyone", true)).toContain("<span");
    expect(html("@Ana")).toContain("<span");
  });

  it("makes only the names given stand out, in any case", () => {
    const of = (text: string, names: string[]) => renderToStaticMarkup(<Markdown text={text} names={new Set(names)} />);
    expect(of("@Ana", ["ana"])).toContain("<span");
    expect(of("**@nobody**", ["ana"])).toBe("<strong>@nobody</strong>");
    expect(of("@Ana", [])).toBe("@Ana"); // a private conversation
  });

  it("stays fast and shallow on hostile input", () => {
    const bombs = [
      "*".repeat(100_000),
      "**".repeat(50_000) + "a",
      "*a ".repeat(30_000),
      "_a _".repeat(25_000),
      "[".repeat(50_000) + "](" + ")".repeat(50_000),
      "`".repeat(100_000),
      "~~a ".repeat(25_000),
      "@".repeat(100_000),
      "https://".repeat(10_000),
      "x".repeat(100_000),
      "**a ".repeat(10_000) + "**".repeat(10_000),
      "@" + ".".repeat(100_000) + "a",
      "[".repeat(50_000) + "](" + "a".repeat(50_000) + ")",
      "[".repeat(50_000) + "\n](https://a.example)",
      "(https://".repeat(12_500),
      "(https://a" + ")".repeat(50_000) + " (https://".repeat(5_000),
      "```" + "a".repeat(100_000) + "```",
      "```" + "\n".repeat(100_000) + "x```",
      "_a".repeat(50_000),
      "a_".repeat(50_000),
      "[a](https://" + "a".repeat(100_000) + "\\)",
      "https://a" + "/%41".repeat(25_000) + "%",
      "𠀀_".repeat(50_000),
    ];
    for (const bomb of bombs) html(bomb.slice(0, 1000)); // warm up the JIT, which a cold CI runner pays on the first
    // Linear work takes up to 0.2 s of CPU here; quadratic would take seconds. Not by the clock: a busy runner's waits count there.
    for (const bomb of bombs) {
      const start = process.cpuUsage();
      const out = html(bomb);
      const used = process.cpuUsage(start);
      expect((used.user + used.system) / 1000, bomb.slice(0, 12)).toBeLessThan(1000);
      expect(out.length).toBeGreaterThan(0);
    }
    // Nesting stops at 4 levels: deeper marks stay text.
    const depth = (nodes: Node[]): number => Math.max(0, ...nodes.map((n) => ("c" in n ? 1 + depth(n.c) : 0)));
    expect(depth(parse("**_~~*x*~~_**"))).toBe(4);
    expect(depth(parse("*_".repeat(20) + "x" + "_*".repeat(20)))).toBeLessThanOrEqual(4);
    expect(depth(parse("~~".repeat(20) + "x" + "~~".repeat(20)))).toBeLessThanOrEqual(4);
  });
});

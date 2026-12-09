// SPDX-License-Identifier: BSD-3-Clause
import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  CORE_RUNTIME_STYLES,
  DEFAULT_EVIDENCE_GRAPH_TITLE,
  cspHashSourceFromHex,
  emitEvidenceGraphHtml,
} from "../src/emitter.js";

const bundle = JSON.parse(
  readFileSync(
    resolve(import.meta.dirname, "testdata", "week-bundle.json"),
    "utf8",
  ),
) as unknown;
const iife = "/*IIFE_MARKER*/";

const hex = (value: string): string =>
  createHash("sha256").update(value, "utf8").digest("hex");
const source = (value: string): string =>
  `'sha256-${createHash("sha256").update(value, "utf8").digest("base64")}'`;

function csp(html: string): Map<string, string[]> {
  const match =
    /<meta http-equiv="Content-Security-Policy" content="([^"]*)" \/>/u.exec(
      html,
    );
  if (match?.[1] === undefined) throw new Error("no CSP meta");
  return new Map(
    match[1].split("; ").map((directive) => {
      const [name, ...values] = directive.split(" ");
      return [name!, values];
    }),
  );
}

// An independent extraction of every inline element's text, used to check
// that the emitter hashed exactly the bytes it wrote.
function inline(html: string, tag: "script" | "style"): string[] {
  return [
    ...html.matchAll(new RegExp(`<${tag}>([\\s\\S]*?)</${tag}>`, "gu")),
  ].map((match) => match[1]!);
}

describe("emitter Content-Security-Policy", () => {
  it("carries a CSP meta that denies everything not hashed", () => {
    const policy = csp(emitEvidenceGraphHtml(bundle, iife));
    expect(policy.get("default-src")).toEqual(["'none'"]);
    expect(policy.get("connect-src")).toEqual(["'none'"]);
    expect(policy.get("img-src")).toEqual(["data:"]);
    expect(policy.get("base-uri")).toEqual(["'none'"]);
    expect(policy.get("form-action")).toEqual(["'none'"]);
    for (const value of [
      ...policy.get("script-src")!,
      ...policy.get("style-src")!,
    ])
      expect(value).toMatch(/^'sha256-[A-Za-z0-9+/]{43}='$/u);
  });

  it("lists the hash of every inline script and style actually emitted", () => {
    const html = emitEvidenceGraphHtml(bundle, iife, {
      themeCss: ":root{--aac-accent:#123456}",
      modules: [
        {
          code: "window.moduleRan=true;",
          sha256: hex("window.moduleRan=true;"),
        },
      ],
    });
    const policy = csp(html);
    const scripts = inline(html, "script");
    expect(scripts).toHaveLength(4);
    expect(policy.get("script-src")).toEqual(scripts.map(source));
    expect(policy.get("style-src")).toEqual([
      ...inline(html, "style").map(source),
      ...CORE_RUNTIME_STYLES.map(source),
    ]);
  });

  it("the core runtime hash is the base64 form of its hex .sha256 pin", () => {
    const pin = hex(iife);
    const html = emitEvidenceGraphHtml(bundle, iife, {
      coreRuntimeSha256: pin,
    });
    const listed = cspHashSourceFromHex(pin);
    expect(csp(html).get("script-src")).toContain(listed);
    const base64 = /^'sha256-(.*)'$/u.exec(listed)![1]!;
    expect(Buffer.from(base64, "base64").toString("hex")).toBe(pin);
    expect(() =>
      emitEvidenceGraphHtml(bundle, iife, { coreRuntimeSha256: hex("other") }),
    ).toThrow("browser IIFE does not match its SHA-256 pin");
  });

  it("adds each module stylesheet pin to style-src after the core runtime's", () => {
    const first = ".m{color:red}";
    const second = ".n{color:blue}";
    const module = "window.moduleRan=true;";
    const html = emitEvidenceGraphHtml(bundle, iife, {
      modules: [
        { code: module, sha256: hex(module), styleSha256: [hex(first)] },
        {
          code: "window.other=1;",
          sha256: hex("window.other=1;"),
          styleSha256: [hex(second), hex(first)],
        },
      ],
    });
    expect(csp(html).get("style-src")).toEqual([
      ...inline(html, "style").map(source),
      ...CORE_RUNTIME_STYLES.map(source),
      source(first),
      source(second),
    ]);
    expect(cspHashSourceFromHex(hex(first))).toBe(source(first));
  });

  it("an empty style pin list leaves the page unchanged", () => {
    const module = "window.moduleRan=true;";
    expect(
      emitEvidenceGraphHtml(bundle, iife, {
        modules: [{ code: module, sha256: hex(module), styleSha256: [] }],
      }),
    ).toBe(
      emitEvidenceGraphHtml(bundle, iife, {
        modules: [{ code: module, sha256: hex(module) }],
      }),
    );
  });

  it("refuses a malformed module stylesheet pin", () => {
    const module = "window.moduleRan=true;";
    for (const pin of [
      hex("x").toUpperCase(),
      hex("x").slice(1),
      `${hex("x")}0`,
      "",
      `sha256-${hex("x")}`,
    ])
      expect(() =>
        emitEvidenceGraphHtml(bundle, iife, {
          modules: [
            {
              code: module,
              sha256: hex(module),
              styleSha256: [hex("ok"), pin],
            },
          ],
        }),
      ).toThrow(
        "module 0 style 1: SHA-256 pin must be 64 lowercase hex characters",
      );
  });

  it("go/emitter/runtime-style-hashes.txt matches the core runtime stylesheets", () => {
    const hashesFile = resolve(
      process.cwd(),
      "..",
      "go",
      "emitter",
      "runtime-style-hashes.txt",
    );
    // Regenerate with AAC_WRITE_GOLDEN=1 (scripts/regen-goldens.sh): the file's
    // header stays, each line is recomputed from CORE_RUNTIME_STYLES, named by
    // the constant the array lists at that place in src/emitter.ts, so a
    // stylesheet added, dropped or reordered on either side of a rebase needs
    // no hand edit here.
    if (process.env.AAC_WRITE_GOLDEN === "1") {
      const header = readFileSync(hashesFile, "utf8")
        .split("\n")
        .filter((l) => l.startsWith("#"));
      const list =
        /export const CORE_RUNTIME_STYLES[^=]*=\s*\[([^\]]*)\]/u.exec(
          readFileSync(resolve(process.cwd(), "src", "emitter.ts"), "utf8"),
        );
      const names = (list?.[1] ?? "")
        .split(",")
        .map((n) => n.trim())
        .filter((n) => n !== "");
      if (names.length !== CORE_RUNTIME_STYLES.length)
        throw new Error(
          "CORE_RUNTIME_STYLES in src/emitter.ts is not a plain list of constant names",
        );
      writeFileSync(
        hashesFile,
        [
          ...header,
          ...CORE_RUNTIME_STYLES.map(
            (css, i) => `${source(css).slice(1, -1)} ${names[i]!}`,
          ),
          "",
        ].join("\n"),
      );
    }
    const listed = readFileSync(hashesFile, "utf8")
      .split("\n")
      .filter((line) => line.trim() !== "" && !line.startsWith("#"))
      .map((line) => `'${line.split(" ")[0]!}'`);
    expect(listed).toEqual(CORE_RUNTIME_STYLES.map(source));
  });
});

describe("emitter slots", () => {
  it("keeps the default title when none is supplied", () => {
    expect(emitEvidenceGraphHtml(bundle, iife)).toContain(
      `<title>${DEFAULT_EVIDENCE_GRAPH_TITLE}</title>`,
    );
    expect(emitEvidenceGraphHtml(bundle, iife, { title: "" })).toContain(
      "<title>Evidence Graph</title>",
    );
  });

  it("HTML-escapes a supplied title", () => {
    const html = emitEvidenceGraphHtml(bundle, iife, {
      title: `Receipt <b>"A" & 'B'</b>`,
    });
    expect(html).toContain(
      "<title>Receipt &lt;b&gt;&#34;A&#34; &amp; &#39;B&#39;&lt;/b&gt;</title>",
    );
  });

  it("inlines digest-pinned modules after the core runtime, in order", () => {
    const first = "window.first=1;";
    const second = "window.second=2;";
    const html = emitEvidenceGraphHtml(bundle, iife, {
      modules: [
        { code: first, sha256: hex(first) },
        { code: second, sha256: hex(second) },
      ],
      bootstrap: "window.booted=true;",
    });
    expect(inline(html, "script").slice(1)).toEqual([
      iife,
      first,
      second,
      "window.booted=true;",
    ]);
  });

  it("refuses a module whose bytes do not match its pin", () => {
    expect(() =>
      emitEvidenceGraphHtml(bundle, iife, {
        modules: [{ code: "window.x=1;", sha256: hex("window.x=2;") }],
      }),
    ).toThrow("module 0 does not match its SHA-256 pin");
  });

  it("refuses inline content that would change where its element ends", () => {
    expect(() => emitEvidenceGraphHtml(bundle, "a</SCRIPT>b")).toThrow(
      "browser IIFE must not contain",
    );
    expect(() => emitEvidenceGraphHtml(bundle, "a<!--b")).toThrow(
      "browser IIFE must not contain",
    );
    expect(() =>
      emitEvidenceGraphHtml(bundle, iife, { themeCss: "a</style>" }),
    ).toThrow("theme CSS must not contain");
    expect(() => emitEvidenceGraphHtml(bundle, "a\rb")).toThrow(
      "browser IIFE must not contain CR or NUL",
    );
  });

  it("refuses any input carrying a slot placeholder", () => {
    expect(() =>
      emitEvidenceGraphHtml({ note: "__TITLE_SLOT__" }, iife),
    ).toThrow("bundle JSON must not contain emitter placeholders");
    expect(() =>
      emitEvidenceGraphHtml(bundle, iife, { title: "__CSP_SLOT__" }),
    ).toThrow("title must not contain emitter placeholders");
  });

  it("references nothing outside the page", () => {
    const html = emitEvidenceGraphHtml(bundle, iife);
    const shell = html.replace(/<script>[\s\S]*?<\/script>/gu, "");
    expect(shell).not.toMatch(/\b(?:src|href)=|<link|url\(|https?:/iu);
  });
});

/**
 * Go/TS parity for the plain week page: go/emitter's
 * TestEmitEvidenceGraphHTMLMatchesTypeScript reads the same golden, and so
 * does TestBuildOfflineHTMLDefaultIsTheEmitterPage. Regenerate it with
 * AAC_WRITE_GOLDEN=1 (scripts/regen-goldens.sh); it carries the CSP hash of
 * every core runtime stylesheet, so any stylesheet edit changes it.
 */
describe("emitter default page parity", () => {
  it("emits byte-for-byte the HTML the Go twin is pinned to", () => {
    const golden = resolve(
      process.cwd(),
      "..",
      "go",
      "emitter",
      "testdata",
      "expected.html",
    );
    const html = emitEvidenceGraphHtml(bundle, iife);
    if (process.env.AAC_WRITE_GOLDEN === "1") writeFileSync(golden, html);
    expect(html).toBe(readFileSync(golden, "utf8"));
  });
});

/**
 * Go/TS parity for a page that fills every optional slot, including a
 * module with stylesheet pins. go/emitter's
 * TestEmitWithModuleStylesMatchesTypeScript reads the same golden. To
 * regenerate it after an intentional change, run this file with
 * AAC_WRITE_GOLDEN=1.
 */
describe("emitter options parity", () => {
  const golden = resolve(
    process.cwd(),
    "..",
    "go",
    "emitter",
    "testdata",
    "expected-module-styles.html",
  );
  const module = "window.moduleRan=true;";

  it("emits byte-for-byte the HTML the Go twin is pinned to", () => {
    const html = emitEvidenceGraphHtml(bundle, iife, {
      title: "Module styles",
      themeCss: ":root{--aac-accent:#123456}",
      coreRuntimeSha256: hex(iife),
      modules: [
        {
          code: module,
          sha256: hex(module),
          styleSha256: [hex(".m{color:red}"), hex(".n{color:blue}")],
        },
      ],
      bootstrap: "window.booted=true;",
    });
    if (process.env.AAC_WRITE_GOLDEN === "1") writeFileSync(golden, html);
    expect(html).toBe(readFileSync(golden, "utf8"));
  });
});

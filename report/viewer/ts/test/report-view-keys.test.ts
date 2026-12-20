// SPDX-License-Identifier: Apache-2.0
/**
 * The calendar.* wording keys the report views read, as a list a Go producer
 * can use (capsule-viewer#1499). go/emitter's UnreadReportViewKeys reads
 * go/emitter/testdata/report-view-keys.json; this test derives the same list
 * from the views' source and fails when the two differ, so a key a view adds
 * or drops fails here until the file is regenerated (UPDATE=1 npx vitest run
 * test/report-view-keys.test.ts). `lane.<id>.title` is a pattern, not a list.
 *
 * The tie is textual: a calendar.* literal that is still in a view file counts
 * as read, on whichever path reads it (a key passed through a variable, one
 * in a conditional). A literal left in dead code is not caught.
 */
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

const ROOT = resolve(process.cwd(), "..");
const KEYS_FILE = resolve(ROOT, "go/emitter/testdata/report-view-keys.json");
const VIEW_FILES = [
  "report-view-render.ts",
  "report-view-panels.ts",
  "outcome-report-view.ts",
  "subject-history.ts",
];

const range = (n: number): string[] =>
  Array.from({ length: n }, (_, i) => String(i + 1));

/** Source with comments removed, so a key named in prose is not read. */
function code(text: string): string {
  return text
    .replace(/\/\*[\s\S]*?\*\//gu, "")
    .replace(/(^|[^:])\/\/.*$/gmu, "$1");
}

/** The keys a view source reads, plurals expanded to .one and .other. */
export function readKeys(source: string): string[] {
  const text = code(source);
  const keys = new Set<string>();
  for (const m of text.matchAll(/(w\.p\(\s*)?"(calendar\.[a-z0-9._-]*)"/gu)) {
    if (m[1] === undefined) keys.add(m[2]!);
    else {
      keys.add(`${m[2]!}.one`);
      keys.add(`${m[2]!}.other`);
    }
  }
  // Templates: each domain is read from the source where the source has one;
  // months and weekdays are calendar facts.
  const templates = new Set(
    [...text.matchAll(/`(calendar\.[^`]*)`/gu)].map((m) => m[1]!),
  );
  const domains: [RegExp, () => string[]][] = [
    [
      /^calendar\.month\.\$\{[^}]+\}$/u,
      () => range(12).map((n) => `calendar.month.${n}`),
    ],
    [
      /^calendar\.weekday\.long\.\$\{[^}]+\}$/u,
      () => range(7).map((n) => `calendar.weekday.long.${n}`),
    ],
    [
      /^calendar\.weekday\.\$\{[^}]+\}$/u,
      () => range(7).map((n) => `calendar.weekday.${n}`),
    ],
    [
      /^calendar\.legend\.\$\{scale\}$/u,
      () => {
        const loop = /for \(const scale of \[([^\]]*)\] as const\)/u.exec(text);
        if (loop === null) throw new Error("legend scale loop not found");
        return [...loop[1]!.matchAll(/"([a-z]+)"/gu)].map(
          (s) => `calendar.legend.${s[1]!}`,
        );
      },
    ],
  ];
  for (const t of templates) {
    const domain = domains.find(([re]) => re.test(t));
    if (domain === undefined)
      throw new Error(
        `unknown calendar template ${t}: teach this test its values`,
      );
    for (const k of domain[1]()) keys.add(k);
  }
  return [...keys];
}

function viewKeys(read: (file: string) => string): string[] {
  const keys = new Set<string>();
  for (const f of VIEW_FILES) for (const k of readKeys(read(f))) keys.add(k);
  return [...keys].sort();
}

const readView = (f: string): string =>
  readFileSync(resolve(ROOT, "ts/src", f), "utf8");

describe("report view wording keys", () => {
  it("go/emitter/testdata/report-view-keys.json lists what the views read", () => {
    const keys = viewKeys(readView);
    const text = `${JSON.stringify({ keys }, null, 2)}\n`;
    if (process.env.UPDATE === "1") writeFileSync(KEYS_FILE, text);
    expect(readFileSync(KEYS_FILE, "utf8")).toBe(text);
  });

  it("reads indirect and conditional keys", () => {
    const keys = viewKeys(readView);
    expect(keys).toContain("calendar.day.time");
    expect(keys).toContain("calendar.awaiting");
    expect(keys).toContain("calendar.activity.other");
    expect(keys).toContain("calendar.legend.most");
  });

  it("drops a key the view source no longer carries", () => {
    const base = viewKeys(readView);
    const without = viewKeys((f) =>
      f === "report-view-render.ts"
        ? readView(f).replace(/"calendar\.judged"/u, '"x"')
        : readView(f),
    );
    expect(base).toContain("calendar.judged");
    expect(without).not.toContain("calendar.judged");
  });

  it("takes the legend values from the source", () => {
    const without = viewKeys((f) =>
      f === "report-view-render.ts"
        ? readView(f).replace('"some", "most"', '"some"')
        : readView(f),
    );
    expect(without).not.toContain("calendar.legend.most");
    expect(without).toContain("calendar.legend.some");
  });

  // The whole class: every key go/emitter's wordingKey allows after the
  // "calendar." prefix (digits, ".", "_", "-" anywhere, also first).
  it.each([
    "calendar.day2",
    "calendar.day_label",
    "calendar._label",
    "calendar.-label",
    "calendar..label",
    "calendar.0",
  ])("reads the key %s", (key) => {
    const keys = viewKeys((f) =>
      f === "report-view-render.ts"
        ? `${readView(f)}\nw.t("${key}");`
        : readView(f),
    );
    expect(keys).toContain(key);
  });

  it("refuses a template of a shape it does not know", () => {
    expect(() =>
      viewKeys((f) =>
        f === "report-view-render.ts"
          ? readView(f).replace(
              "`calendar.weekday.${String(d)}`",
              "`calendar.weekday.${String(d)}.short`",
            )
          : readView(f),
      ),
    ).toThrow(/unknown calendar template/u);
  });

  it("still reads lane titles as lane.<id>.title", () => {
    expect(readView("report-view-render.ts")).toContain("`lane.${id}.title`");
  });
});

// SPDX-License-Identifier: BSD-3-Clause
import { createHash } from "node:crypto";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  READINESS_STATUSES,
  STUDIO_VIEW_WORDING,
  StudioViewRefused,
  studioViewDocument,
  studioViewHtml,
} from "../src/studio-view.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

const input = (): Record<string, any> =>
  JSON.parse(
    readFileSync(
      resolve("test", "fixtures", "studio-view", "input.json"),
      "utf8",
    ),
  );

describe("the Studio home", () => {
  it("draws the loop, the desk, the term map and the switch", () => {
    const html = studioViewHtml(input());
    expect(html).toContain('data-view="loop"');
    expect(html).toContain('data-stage="tried" data-state="done"');
    expect(html).toContain('data-stage="switched_on" data-state="not-yet"');
    expect(html).toContain('data-view="readiness"');
    expect(html).toContain("Checkable now".toLowerCase());
    expect(html).toContain('data-status="field"');
    expect(html).toContain("<details");
    expect(html).not.toContain("<details open");
    // the other pack is a link; the active pack is not
    expect(html).toContain('<a href="runs/late-delivery/2/report.html">');
    expect(html).toContain('aria-current="page"');
    // each pack cites its own digest and the shared one, labelled
    expect(html).toContain("1".repeat(64));
    expect(html).toContain("3".repeat(64));
    expect(html).toContain("dataset digest <code>" + "2".repeat(64));
    expect(html).toContain("plan digest <code>" + "7".repeat(64));
    expect(html).toContain("bundle digest <code>" + "5".repeat(64));
    expect(html).toContain("pack digest <code>" + "1".repeat(64));
  });

  it("names an unsealed rehearsal's value as the result's SHA-256, never as a bundle digest (capsule-viewer#852)", () => {
    const v = input();
    const sealed = v["packs"][0].bundle_digest;
    delete v["packs"][0].bundle_digest;
    v["packs"][0].result_sha256 = "9".repeat(64);
    const html = studioViewHtml(v);
    expect(html).toContain("result SHA-256 <code>" + "9".repeat(64));
    expect(html).not.toContain("bundle digest <code>" + "9".repeat(64));
    expect(html).not.toContain(sealed);
    // the other pack, still sealed, keeps its label
    expect(html).toContain(
      "bundle digest <code>" + v["packs"][1].bundle_digest,
    );
  });

  it("draws only the stages the active pack's digest has evidence for", () => {
    expect(studioViewHtml(input())).toContain(
      'data-stage="tried" data-state="done"',
    );
    // an edit makes a new digest; the earlier digest's run says nothing about it
    const edited = input();
    edited["packs"][0].pack_digest = "4".repeat(64);
    const html = studioViewHtml(edited);
    expect(html).toContain('data-stage="tried" data-state="not-yet"');
    // a run counts whether or not it was a dry run, and a candidate-only table is not "terms written"
    const run = input();
    run["history"][0].rehearsal = false;
    expect(studioViewHtml(run)).toContain(
      'data-stage="tried" data-state="done"',
    );
    const ideas = input();
    for (const t of ideas["readiness"].terms) t.in_pack = false;
    expect(studioViewHtml(ideas)).toContain(
      'data-stage="terms" data-state="not-yet"',
    );
  });

  it("never says switched on because a pack was published: only a line that says in_force does", () => {
    const published = input();
    published["history"][0].published = "published/sticker-sale/111111111111";
    // published, install not recorded
    let html = studioViewHtml(published);
    expect(html).toContain('data-stage="published" data-state="done"');
    expect(html).toContain(
      'data-stage="switched_on" data-state="not-recorded"',
    );
    expect(html).toContain("do not check actions until they are installed");
    // `terms publish` answers in_force: false
    published["history"][0].in_force = false;
    html = studioViewHtml(published);
    expect(html).toContain('data-stage="switched_on" data-state="not-yet"');
    expect(html).toContain("do not check actions until they are installed");
    // installed
    published["history"][0].in_force = true;
    html = studioViewHtml(published);
    expect(html).toContain('data-stage="switched_on" data-state="done"');
    expect(html).not.toContain("do not check actions");
    // never published: in_force alone says nothing
    const never = input();
    never["history"][0].in_force = true;
    expect(studioViewHtml(never)).toContain(
      'data-stage="switched_on" data-state="not-yet"',
    );
  });

  it("marks an idea that is not in the pack, in the desk and the term map", () => {
    const html = studioViewHtml(input());
    expect(html.match(/data-in-pack="false"/g)).toHaveLength(4);
    expect(html).toContain("an idea, not in the pack");
  });

  it("keeps a quote in a pack id or term out of attributes", () => {
    const v = input();
    v["packs"][0].pack_id = 'a" onmouseover="x';
    v["active"] = v["packs"][0].pack_id;
    v["readiness"].pack_id = v["packs"][0].pack_id;
    v["readiness"].terms[0].term = '"><script>x</script>';
    const html = studioViewHtml(v);
    expect(html).not.toContain('onmouseover="x');
    expect(html).not.toContain("<script>x");
  });

  it("draws caller text as text", () => {
    const html = studioViewHtml(input());
    expect(html).toContain("&lt;b&gt;Refund&lt;/b&gt;");
    expect(html).not.toContain("<b>Refund");
  });

  it("accepts the html and embedded formats", () => {
    for (const format of ["html", "embedded"]) {
      const v = input();
      v["packs"][1].format = format;
      expect(studioViewHtml(v)).toContain(`data-format="${format}"`);
    }
  });

  it("knows every readiness status the producer writes", () => {
    expect(READINESS_STATUSES).toHaveLength(5);
    for (const status of READINESS_STATUSES) {
      const v = input();
      v["readiness"].terms = v["readiness"].terms.slice(0, 1);
      v["readiness"].terms[0].status = status;
      v["readiness"].counts = Object.fromEntries(
        READINESS_STATUSES.map((s) => [s, s === status ? 1 : 0]),
      );
      expect(() => studioViewHtml(v)).not.toThrow();
    }
  });

  const refusals: [string, (v: Record<string, any>) => void, string][] = [
    [
      "a static report page",
      (v) => (v["packs"][1].format = "static"),
      "packs[1].format",
    ],
    [
      "an unknown format",
      (v) => (v["packs"][1].format = "pdf"),
      "packs[1].format",
    ],
    ["an unknown member", (v) => (v["extra"] = 1), "input.extra"],
    [
      "an unknown member of a pack",
      (v) => (v["packs"][0].extra = 1),
      "input.packs[0].extra: is not a member of studio-view/v0",
    ],
    [
      "an unknown status",
      (v) => (v["readiness"].terms[0].status = "ready"),
      "terms[0].status",
    ],
    [
      "an absolute page path",
      (v) => (v["packs"][1].page = "/etc/x.html"),
      "packs[1].page",
    ],
    [
      "a scheme in a page path",
      (v) => (v["packs"][1].page = "https://x.example/a.html"),
      "packs[1].page",
    ],
    [
      "a parent path",
      (v) => (v["packs"][1].page = "a/../b.html"),
      "packs[1].page",
    ],
    [
      "a quote in a page path",
      (v) => (v["packs"][1].page = 'a".html'),
      "packs[1].page",
    ],
    [
      "a shared member without its plan_ref",
      (v) => delete v["packs"][0].shared.plan_ref,
      "shared.plan_ref",
    ],
    [
      "a pack with neither a bundle digest nor a result SHA-256",
      (v) => delete v["packs"][1].bundle_digest,
      "packs[1].bundle_digest",
    ],
    [
      "a pack with both a bundle digest and a result SHA-256",
      (v) => (v["packs"][1].result_sha256 = "9".repeat(64)),
      "packs[1].bundle_digest",
    ],
    [
      "a result SHA-256 that is not a digest",
      (v) => {
        delete v["packs"][1].bundle_digest;
        v["packs"][1].result_sha256 = "nope";
      },
      "packs[1].result_sha256",
    ],
    [
      "an active pack that is not listed",
      (v) => (v["active"] = "nope"),
      "input.active",
    ],
    [
      "a readiness of another pack",
      (v) => (v["readiness"].pack_id = "late-delivery"),
      "readiness.pack_id",
    ],
  ];
  for (const [name, mutate, where] of refusals)
    it(`refuses ${name}`, () => {
      const v = input();
      mutate(v);
      try {
        studioViewHtml(v);
        throw new Error("not refused");
      } catch (e) {
        expect(e).toBeInstanceOf(StudioViewRefused);
        expect((e as StudioViewRefused).reasons.join(";")).toContain(where);
      }
    });
});

describe("the Studio wording pack", () => {
  it("has no score, rating, rank, reputation or trust word", () => {
    for (const text of Object.values(STUDIO_VIEW_WORDING.entries))
      expect(text).not.toMatch(/\b(score|rating|rank|reputation|trust)\b/iu);
  });
});

describe("the Studio page as a file", () => {
  it("is static, labels its snapshot and states the snapshot's SHA-256", async () => {
    const page = await studioViewDocument(input());
    const scripts = page.match(/<script/g) ?? [];
    expect(scripts).toHaveLength(1);
    expect(page).toContain(
      '<script type="application/json" data-studio-input>',
    );
    expect(page).toContain("Workspace snapshot, not sealed evidence.");
    const json = /data-studio-input>([\s\S]*?)<\/script>/.exec(page)![1]!;
    const digest = /data-snapshot-digest>([0-9a-f]{64})</.exec(page)![1];
    expect(digest).toBe(
      createHash("sha256").update(json, "utf8").digest("hex"),
    );
  });

  it("cannot be mistaken for a pack, bundle, dataset or plan digest: its hash never equals one", async () => {
    const v = input();
    const page = await studioViewDocument(v);
    const digest = /data-snapshot-digest>([0-9a-f]{64})</.exec(page)![1]!;
    for (const p of v["packs"])
      for (const other of [
        p.pack_digest,
        p.bundle_digest,
        p.shared.dataset_ref,
        p.shared.plan_ref,
      ])
        expect(other).not.toBe(digest);
  });

  it("a rehearsal pack's result SHA-256 survives the snapshot: embedded, labelled, byte-identical on rebuild, never equal to the snapshot hash", async () => {
    const v = input();
    delete v["packs"][0].bundle_digest;
    v["packs"][0].result_sha256 = "9".repeat(64);
    const page = await studioViewDocument(v);
    const json = /data-studio-input>([\s\S]*?)<\/script>/.exec(page)![1]!;
    const digest = /data-snapshot-digest>([0-9a-f]{64})</.exec(page)![1]!;
    expect(digest).toBe(
      createHash("sha256").update(json, "utf8").digest("hex"),
    );
    expect(digest).not.toBe("9".repeat(64));
    expect(JSON.parse(json).packs[0].result_sha256).toBe("9".repeat(64));
    expect(JSON.parse(json).packs[0].bundle_digest).toBeUndefined();
    expect(page).toContain("result SHA-256 <code>" + "9".repeat(64));
    expect(await studioViewDocument(JSON.parse(json))).toBe(page);
  });

  it("rebuilt from its embedded JSON is byte-identical", async () => {
    const page = await studioViewDocument(input());
    const json = /data-studio-input>([\s\S]*?)<\/script>/.exec(page)![1]!;
    expect(await studioViewDocument(JSON.parse(json))).toBe(page);
  });

  it("does not depend on key order or on the order the JSON was written", async () => {
    const a = input();
    const b = Object.fromEntries(Object.entries(a).reverse());
    expect(await studioViewDocument(b)).toBe(await studioViewDocument(a));
  });

  it("keeps a closing script tag in caller text from ending the JSON", async () => {
    const v = input();
    v["readiness"].terms[0].statement = "x </script><script>alert(1)</script>";
    const page = await studioViewDocument(v);
    expect(page.match(/<script/g)).toHaveLength(1);
  });
});

// actionstate#4173: the page's wording and layout.
describe("what a reader of the Studio page needs", () => {
  it("has a heading and keeps the digests behind a line that says what they are", () => {
    const html = studioViewHtml(input());
    expect(html).toContain("<h1>Terms Pack Studio</h1>");
    expect(html).toMatch(
      /<details data-digests><summary>Digests: what this report was made from<\/summary>/,
    );
    expect(html.indexOf("Open report")).toBeLessThan(
      html.indexOf("<details data-digests>"),
    );
  });

  it("draws no empty column, no bare reads and no zero count", () => {
    const v = input();
    for (const t of v["readiness"].terms) {
      t.missing_fields = [];
      t.reads = [];
    }
    const html = studioViewHtml(v);
    expect(html).not.toContain("<th>Missing</th>");
    expect(html).not.toContain("<small>reads </small>");
    const counts = /<p data-counts>([^<]*)<\/p>/.exec(html)![1]!;
    expect(counts).not.toMatch(/ 0( |$)/);
  });

  it("says what comes next from what the runs were, and never to publish a rehearsal", () => {
    const next = (rehearsal: boolean | null, run = true): string => {
      const v = input();
      const digest = v["packs"][0].pack_digest;
      v["history"] = run
        ? [
            {
              digest,
              version: "0.1.0",
              first_at: "2026-11-01T00:00:00Z",
              last_at: "2026-11-01T00:00:00Z",
              run: "runs/001",
              rehearsal,
              published: null,
            },
          ]
        : [];
      return (
        /<p data-loop-note>([^<]*)<\/p>/.exec(studioViewHtml(v))?.[1] ?? ""
      );
    };
    expect(next(null, false)).toContain("try these terms on your past records");
    expect(next(true)).toContain("rehearsal, which is not published");
    expect(next(true)).not.toContain("terms publish");
    expect(next(false)).toContain("terms publish");
    expect(next(null)).toBe("");
  });

  it("follows a dark system, lines the footer up and says what the snapshot is", async () => {
    const page = await studioViewDocument(input());
    expect(page).toContain("@media (prefers-color-scheme:dark)");
    expect(page).toContain(
      ".cv-snapshot{font-family:system-ui,sans-serif;max-width:1120px;margin:0 auto}",
    );
    expect(page).toContain("proves nothing to anyone else");
  });
});

// actionstate#4172: on a phone every column of the term table can be read.
const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

describe.skipIf(executablePath === undefined)("the page in a browser", () => {
  let browser: Browser;
  let directory: string;
  beforeAll(async () => {
    directory = mkdtempSync(join(tmpdir(), "cv-studio-phone-"));
    browser = await launchChromium({ executablePath: executablePath! });
  });
  afterAll(async () => {
    await browser?.close();
    if (directory !== undefined)
      rmSync(directory, { recursive: true, force: true });
  });

  it("names every value and keeps it inside the screen at 390 px", async () => {
    const file = join(directory, "phone.html");
    writeFileSync(file, await studioViewDocument(input()));
    const context = await browser.newContext({
      viewport: { width: 390, height: 844 },
    });
    try {
      const page = await context.newPage();
      await page.goto(pathToFileURL(file).href);
      const cells = await page.evaluate(() =>
        [...document.querySelectorAll<HTMLElement>("td[data-col]")]
          .filter((td) => td.textContent !== "")
          .map((td) => {
            const box = td.getBoundingClientRect();
            return {
              col: td.dataset["col"],
              inside: box.width > 0 && box.right <= window.innerWidth,
              label: getComputedStyle(td, "::before").content,
            };
          }),
      );
      expect(cells.some((c) => c.col === "reads")).toBe(true);
      expect(cells.some((c) => c.col === "lacks")).toBe(true);
      expect(cells.filter((c) => !c.inside)).toEqual([]);
      expect(
        cells.filter((c) => c.col !== "term" && c.label === "none"),
      ).toEqual([]);
    } finally {
      await context.close();
    }
  });

  it("is dark under a dark system, with the footer in line with the page", async () => {
    const file = join(directory, "dark.html");
    writeFileSync(file, await studioViewDocument(input()));
    const context = await browser.newContext({
      viewport: { width: 1280, height: 900 },
      colorScheme: "dark",
    });
    try {
      const page = await context.newPage();
      await page.goto(pathToFileURL(file).href);
      const seen = await page.evaluate(() => ({
        background: getComputedStyle(document.body).backgroundColor,
        heading: document.querySelector("h1")!.getBoundingClientRect().left,
        footer: document
          .querySelector("[data-snapshot] p")!
          .getBoundingClientRect().left,
      }));
      expect(seen.background).toBe("rgb(20, 24, 31)");
      expect(Math.abs(seen.footer - seen.heading)).toBeLessThan(1);
    } finally {
      await context.close();
    }
  });
});

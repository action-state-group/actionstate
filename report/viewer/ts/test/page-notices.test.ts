// SPDX-License-Identifier: BSD-3-Clause
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import {
  noticeTitle,
  renderPageNotices,
  checkPageNotices,
  type PageNotices,
} from "../src/page-notices.js";
import {
  availablePackagings,
  buildPresentation,
} from "../src/presentation-builder.js";

// capsule-viewer#846: the notices a host adds around the mount point are drawn
// by the viewer. The Go builder (go/emitter/notices.go) writes the same bytes
// for the same notices: both replay go/emitter/testdata/notices-vectors.json.
// To regenerate after an intentional change, run this file with
// UPDATE_PRESENTATION_GOLDENS=1.

const host = new JSDOM();
globalThis.document = host.window.document;
globalThis.HTMLElement = host.window.HTMLElement;

const vectorsPath = resolve(
  process.cwd(),
  "..",
  "go",
  "emitter",
  "testdata",
  "notices-vectors.json",
);

const cases: { name: string; notices: PageNotices }[] = [
  { name: "diagnostic", notices: { diagnostic: true } },
  {
    name: "coverage one window one deal, unwitnessed",
    notices: {
      coverage: {
        from: "2026-01-01",
        to: "2026-02-01",
        windows: 1,
        limit: "Limit & <scope>.",
        deals: ["one deal \"a\" 'b'"],
      },
    },
  },
  {
    name: "coverage many windows and deals, witnessed",
    notices: {
      coverage: {
        from: "a<",
        to: "b>",
        windows: 3,
        witnessed: true,
        limit: "L.",
        deals: ["d1", "d2", "d3 & more"],
      },
    },
  },
  {
    name: "coverage with no deals",
    notices: { coverage: { from: "a", to: "b", windows: 2, limit: "L." } },
  },
  {
    name: "case set shelf, all text carried, own records",
    notices: {
      caseSet: {
        cases: [{ line: "case <1>" }, { line: "case 2" }],
        limit: "L.",
        sourceBackfillOnly: true,
        own: 3,
      },
    },
  },
  {
    name: "case set shelf, source imported with one own record, some withheld",
    notices: {
      caseSet: {
        cases: [{ line: "c1", textWithheld: true }, { line: "c2" }],
        limit: "L.",
        sourceBackfillOnly: true,
        own: 1,
      },
    },
  },
  {
    name: "case set person with a period, all withheld, backfill only",
    notices: {
      caseSet: {
        selection: "person",
        periodFrom: "2026-01-01",
        periodTo: "2026-01-31",
        cases: [{ line: "c", textWithheld: true }],
        limit: "L.",
        backfillOnly: true,
      },
    },
  },
  {
    name: "case set shelf with a period",
    notices: {
      caseSet: {
        periodFrom: "2026-01-01",
        periodTo: "2026-01-31",
        cases: [{ line: "a" }, { line: "b" }],
        limit: "L.",
      },
    },
  },
  {
    name: "case set on one day, shelf and person",
    notices: {
      caseSet: {
        periodFrom: "2026-01-05",
        periodTo: "2026-01-05",
        cases: [{ line: "a" }],
        limit: "L.",
      },
    },
  },
  {
    name: "case set person on one day",
    notices: {
      caseSet: {
        selection: "person",
        periodFrom: "2026-01-05",
        periodTo: "2026-01-05",
        cases: [{ line: "a" }],
        limit: "L.",
      },
    },
  },
  {
    name: "case set person without a period, two cases, one withheld",
    notices: {
      caseSet: {
        selection: "person",
        cases: [{ line: "a" }, { line: "b", textWithheld: true }],
        limit: "L.",
      },
    },
  },
  {
    name: "case set shelf, all withheld, none own",
    notices: {
      caseSet: {
        cases: [
          { line: "a", textWithheld: true },
          { line: "b", textWithheld: true },
        ],
        limit: "L.",
        sourceBackfillOnly: true,
      },
    },
  },
  {
    name: "caller data that looks like a slot is left as written",
    notices: {
      coverage: { from: "{to}", to: "B", windows: 1, limit: "{n} {from}" },
    },
  },
  {
    name: "notice text that looks like an emitter slot is data",
    notices: {
      coverage: {
        from: "__TITLE_SLOT__",
        to: "__NOTICES_AFTER_SLOT__",
        windows: 1,
        limit: "__BUNDLE_SLOT__",
      },
    },
  },
  {
    name: "coverage with 1,800 windows",
    notices: {
      coverage: {
        from: "a",
        to: "b",
        windows: 1800,
        limit: "L.",
        deals: ["d"],
      },
    },
  },
  {
    name: "case set with 1,800 own records",
    notices: {
      caseSet: {
        cases: [{ line: "c1" }, { line: "c2" }],
        limit: "L.",
        sourceBackfillOnly: true,
        own: 1800,
      },
    },
  },
  {
    name: "case set, some cases not carried, one withheld",
    notices: {
      caseSet: {
        cases: [
          { line: "a", textWithheld: true },
          { line: "b <x>", notCarried: true, textWithheld: true },
          { line: "c", notCarried: true },
        ],
        notCarried: 2,
        limit: "L.",
      },
    },
  },
  {
    name: "case set, one of three not carried, mixed text",
    notices: {
      caseSet: {
        cases: [
          { line: "a", textWithheld: true },
          { line: "b" },
          { line: "c", notCarried: true },
        ],
        notCarried: 1,
        limit: "L.",
      },
    },
  },
  {
    name: "case set, one of three not carried, text carried",
    notices: {
      caseSet: {
        cases: [{ line: "a" }, { line: "b" }, { line: "c", notCarried: true }],
        notCarried: 1,
        limit: "L.",
      },
    },
  },
  {
    name: "case set, rules with no carried example",
    notices: {
      caseSet: {
        cases: [{ line: "a" }, { line: "c", notCarried: true }],
        notCarried: 1,
        noExampleFailed: ["refund <rule>", "tone"],
        noExamplePassed: ["greeting"],
        limit: "L.",
      },
    },
  },
  {
    name: "case set, a fetch endpoint",
    notices: {
      caseSet: {
        cases: [{ line: "a" }, { line: "c", notCarried: true }],
        notCarried: 1,
        fetchEndpoint: "https://cases.example:8443",
        limit: "L.",
      },
    },
  },
  {
    name: "case set, one carried, all text withheld",
    notices: {
      caseSet: {
        cases: [
          { line: "a", textWithheld: true },
          { line: "b", notCarried: true, textWithheld: true },
        ],
        notCarried: 1,
        limit: "L.",
      },
    },
  },
  {
    name: "case set, only the uncarried case has withheld text",
    notices: {
      caseSet: {
        cases: [
          { line: "a" },
          { line: "b", notCarried: true, textWithheld: true },
        ],
        notCarried: 1,
        limit: "L.",
      },
    },
  },
  {
    name: "case set, none carried",
    notices: {
      caseSet: {
        cases: [
          { line: "a", notCarried: true, textWithheld: true },
          { line: "b", notCarried: true, textWithheld: true },
        ],
        notCarried: 2,
        limit: "L.",
      },
    },
  },
  {
    name: "case set, the only case not carried",
    notices: {
      caseSet: {
        cases: [{ line: "a", notCarried: true }],
        notCarried: 1,
        limit: "L.",
      },
    },
  },
  {
    name: "all three",
    notices: {
      diagnostic: true,
      coverage: { from: "a", to: "b", windows: 1, limit: "L." },
      caseSet: { cases: [{ line: "c" }], limit: "L." },
    },
  },
];

interface Vector {
  name: string;
  notices: PageNotices;
  title?: string;
  before: string;
  after: string;
}

it("counts of 1,000 or more carry thousands separators, as the tiles' do", () => {
  const { before, after } = renderPageNotices({
    coverage: {
      from: "a",
      to: "b",
      windows: 1800,
      limit: "L.",
      deals: Array.from({ length: 1234 }, (_, i) => `d${i}`),
    },
    caseSet: {
      cases: Array.from({ length: 1800 }, (_, i) => ({
        line: `c${i}`,
        ...(i < 1200 ? { textWithheld: true } : {}),
      })),
      limit: "L.",
      sourceBackfillOnly: true,
      own: 1800,
    },
  });
  expect(before).toContain("1,800");
  expect(before).toContain("1,234");
  expect(before).not.toContain("1800");
  expect(after).toContain("1,800");
  expect(after).toContain("1,200");
  expect(after).toContain('data-case-set="1800"');
  expect(after.replace(/<li>.*?<\/li>/g, "")).not.toMatch(/1200|1800 /);
});

it("a negative-zero count is written 0, as Go writes it", () => {
  const { after } = renderPageNotices({
    caseSet: {
      cases: [{ line: "c" }],
      limit: "L.",
      sourceBackfillOnly: true,
      own: -0,
    },
  });
  expect(after).not.toContain("-0");
});

it("the notices' bytes match the shared vectors Go replays", () => {
  const computed: Vector[] = cases.map((c) => {
    const { before, after } = renderPageNotices(c.notices);
    const title = noticeTitle(c.notices);
    return {
      name: c.name,
      notices: c.notices,
      ...(title === undefined ? {} : { title }),
      before,
      after,
    };
  });
  if (process.env["UPDATE_PRESENTATION_GOLDENS"] === "1")
    writeFileSync(
      vectorsPath,
      JSON.stringify({ cases: computed }, null, 1) + "\n",
    );
  const stored = JSON.parse(readFileSync(vectorsPath, "utf8")) as {
    cases: Vector[];
  };
  expect(stored.cases).toEqual(JSON.parse(JSON.stringify(computed)));
});

const bundle = JSON.parse(
  readFileSync(
    resolve(
      process.cwd(),
      "test",
      "testdata",
      "result-root-bundle.sealed.json",
    ),
    "utf8",
  ),
) as unknown;
const build = (extra: Record<string, unknown>, format = "html") =>
  buildPresentation(bundle, {
    presentation: "auto",
    format,
    audience: "*",
    runtime: { code: "/*rt*/" },
    ...extra,
  } as never);

describe("the html page's notices", () => {
  it("are placed around the mount point and a diagnostic title wins", async () => {
    const notices: PageNotices = {
      diagnostic: true,
      coverage: { from: "a", to: "b", windows: 1, limit: "L." },
      caseSet: { cases: [{ line: "c" }], limit: "L." },
    };
    const built = await build({ notices, title: "Mine" });
    if (built.format !== "html") throw new Error("html expected");
    const { before, after } = renderPageNotices(notices);
    expect(built.html).toContain(`${before}<div id="app"></div>${after}`);
    expect(built.html).toContain(
      "<title>DIAGNOSTIC PAGE: not a verified report</title>",
    );
    // Notice text that looks like an emitter slot is data, placed last.
    const slotLike: PageNotices = {
      coverage: { from: "__TITLE_SLOT__", to: "b", windows: 1, limit: "L." },
    };
    const looksLike = await build({ notices: slotLike });
    if (looksLike.format !== "html") throw new Error("html expected");
    expect(looksLike.html).toContain(
      "<strong>Covers __TITLE_SLOT__ to b.</strong>",
    );
    // Words that were never reserved still build, with or without notices.
    for (const word of ["__NOTICES_BEFORE_SLOT__", '<div id="app"></div>'])
      for (const notices of [undefined, { diagnostic: true }]) {
        const page = await build({
          title: word,
          themeCss: `/*${word}*/`,
          notices,
        });
        if (page.format !== "html") throw new Error("html expected");
        expect(page.html).toContain(`/*${word}*/`);
      }
    // A literal of the mount point in the theme CSS is not mistaken for it.
    const themed = await build({
      notices: { diagnostic: true },
      themeCss: '/* <div id="app"></div> */',
    });
    if (themed.format !== "html") throw new Error("html expected");
    expect(themed.html).toContain(
      `${renderPageNotices({ diagnostic: true }).before}<div id="app"></div>`,
    );
    const plain = await build({ title: "Mine" });
    if (plain.format !== "html") throw new Error("html expected");
    expect(plain.html).toContain("<title>Mine</title>");
    expect(plain.html).not.toContain('class="aac-banner" data-state="failed"');
  });

  it("are refused when they cannot be drawn, and by every other packaging", async () => {
    const caseSet = { cases: [{ line: "c" }], limit: "L." };
    const refused: [string, PageNotices][] = [
      [
        "no windows",
        { coverage: { from: "a", to: "b", windows: 0, limit: "L." } },
      ],
      ["no limit", { coverage: { from: "a", to: "b", windows: 1, limit: "" } }],
      ["no cases", { caseSet: { cases: [], limit: "L." } }],
      [
        "not-carried count above the marked cases",
        { caseSet: { ...caseSet, notCarried: 1 } },
      ],
      [
        "marked case with a zero count",
        { caseSet: { ...caseSet, cases: [{ line: "c", notCarried: true }] } },
      ],
      ["one period end", { caseSet: { ...caseSet, periodFrom: "2026-01-01" } }],
      [
        "not a day",
        {
          caseSet: {
            ...caseSet,
            periodFrom: "2026-02-30",
            periodTo: "2026-03-01",
          },
        },
      ],
      [
        "rules with no example while every case is carried",
        { caseSet: { ...caseSet, noExampleFailed: ["r"] } },
      ],
      [
        "a rule with no name",
        {
          caseSet: {
            ...caseSet,
            cases: [{ line: "a", notCarried: true }],
            notCarried: 1,
            noExamplePassed: [""],
          },
        },
      ],
      [
        "unknown selection",
        { caseSet: { ...caseSet, selection: "all" as never } },
      ],
    ];
    for (const [name, notices] of refused)
      await expect(build({ notices }), name).rejects.toThrow(
        /no page is written/u,
      );
    // A day that is not a date is a build error, not a RangeError.
    await expect(
      build({
        notices: {
          caseSet: {
            ...caseSet,
            periodFrom: "2026-13-01",
            periodTo: "2026-13-02",
          },
        },
      }),
    ).rejects.toThrow(/no page is written/u);
    for (const format of ["embedded", "static", "fragment"])
      await expect(
        build({ notices: { diagnostic: true } }, format),
        format,
      ).rejects.toMatchObject({
        reason: { code: "host-options-not-carried" },
        message: expect.stringMatching(/notices/u),
      });
    const probed = await availablePackagings(bundle, {
      presentation: "auto",
      audience: "*",
      runtime: { code: "/*rt*/" },
      notices: { diagnostic: true },
    } as never);
    expect(
      Object.fromEntries(probed.map((p) => [p.target, p.available])),
    ).toMatchObject({
      html: true,
      embedded: false,
      fragment: false,
      static: false,
    });
  });
});

it("a fetch endpoint on a set that carries every case writes no page", () => {
  expect(() =>
    checkPageNotices(
      {
        caseSet: {
          cases: [{ line: "a" }],
          fetchEndpoint: "https://cases.example",
          limit: "L.",
        },
      },
      (message) => {
        throw new Error(message);
      },
    ),
  ).toThrow("carries every case");
});

it("a fetch endpoint a shell would split writes no page", () => {
  for (const fetchEndpoint of [
    "https://cases.example/a&b",
    "https://[::1]",
    "http://cases.example",
  ])
    expect(() =>
      checkPageNotices(
        {
          caseSet: {
            cases: [{ line: "a", notCarried: true }],
            notCarried: 1,
            fetchEndpoint,
            limit: "L.",
          },
        },
        (message) => {
          throw new Error(message);
        },
      ),
    ).toThrow("https origin");
});

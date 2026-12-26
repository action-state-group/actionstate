// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { commandForOpenedFile } from "../src/for-checkers.js";
import {
  layoutCheckedOverview,
  layoutLadderOverview,
} from "../src/technical-details.js";

const file = (name: string) => ({
  protocol: "file:",
  pathname: `/home/r/${name}`,
});

describe("the re-check command names the file the reader has open (actionstate#3331)", () => {
  const written = "capsulectl deal verify --bundle p1-receipt.html";

  it("follows a renamed or copied page", () => {
    expect(commandForOpenedFile(written, file("copy.html"))).toBe(
      "capsulectl deal verify --bundle copy.html",
    );
    expect(commandForOpenedFile(written, file("my%20receipt%20(2).html"))).toBe(
      "capsulectl deal verify --bundle 'my receipt (2).html'",
    );
    expect(commandForOpenedFile(written, file("o'brien.html"))).toBe(
      "capsulectl deal verify --bundle 'o'\\''brien.html'",
    );
  });

  it("follows a name whose extension is in capitals or is .htm", () => {
    expect(
      commandForOpenedFile("x --bundle 'a b.HTML'", file("Report.HTM")),
    ).toBe("x --bundle Report.HTM");
  });

  it("replaces a quoted written name and keeps what follows it", () => {
    expect(
      commandForOpenedFile(
        "capsulectl deal verify --bundle 'a b.html' --witness-directory d",
        file("c.html"),
      ),
    ).toBe("capsulectl deal verify --bundle c.html --witness-directory d");
  });

  it("leaves another file's command, a served page and no location as written", () => {
    const proof = "capsulectl deal verify --bundle deal.bundle.json";
    expect(commandForOpenedFile(proof, file("c.html"))).toBe(proof);
    expect(
      commandForOpenedFile(written, {
        protocol: "https:",
        pathname: "/x/c.html",
      }),
    ).toBe(written);
    expect(commandForOpenedFile(written, undefined)).toBe(written);
    expect(commandForOpenedFile(written, file("c%ZZ.html"))).toBe(written);
  });
});

async function render(tamper: boolean): Promise<HTMLElement> {
  const bundle = JSON.parse(
    await readFile(
      resolve(process.cwd(), "test", "testdata", "week-bundle.json"),
      "utf8",
    ),
  ) as { disclosures?: Record<string, Record<string, unknown>> };
  if (tamper) {
    const [digest] = Object.keys(bundle.disclosures ?? {});
    bundle.disclosures![digest!] = { agent_output: "tampered transcript" };
  }
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, undefined, {
    verifierHint: "example-verifier check.json",
  });
  return root;
}

describe("the opened checked section leads with the result (actionstate#3307)", () => {
  it("a failed page: counts match the rows, and no fold hides the failure", async () => {
    const root = await render(true);
    const box = root.querySelector<HTMLElement>("[data-overview]")!;
    const total = (key: string): number =>
      Number(box.querySelector(`[data-total="${key}"] strong`)!.textContent);
    const rows = [...root.querySelectorAll("li[data-check-status]")].filter(
      (li) => li.closest("ol") !== null,
    );
    const status = (value: string): number =>
      rows.filter((li) => li.getAttribute("data-check-status") === value)
        .length;
    expect(total("passed")).toBe(status("pass"));
    expect(total("run")).toBe(total("passed") + total("failed"));
    const summaries = [...root.querySelectorAll("summary .cv-over-count")];
    expect(summaries).toHaveLength(1);
    expect(total("failed")).toBeGreaterThan(0);
    expect(summaries[0]!.textContent).toBe(
      ` · ${total("failed")} failed, shown above`,
    );
    // The section's heading stays first.
    const title = box.parentElement!.querySelector(":scope > h2")!;
    expect(title.compareDocumentPosition(box)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    // The failure is open above the folds.
    const failed = box.querySelector(
      '[data-checks="failed"], [data-failed-checks]',
    )!;
    expect(failed.closest("details.cv-over-group")).toBeNull();
    expect(box.querySelector(".cv-over-command")!.textContent).toBe(
      "example-verifier check.json",
    );
    expect(box.querySelectorAll("button.cv-over-copy").length).toBe(2);
    // The digest is shown once.
    const digest = box.querySelector(".cv-over-digest")!.textContent!;
    expect(digest).toMatch(/^[0-9a-f]{64}$/u);
    expect(root.textContent!.split(digest)).toHaveLength(2);
    expect(root.querySelectorAll("details.cv-over-group[open]")).toHaveLength(
      0,
    );
  });
});

describe("the ladder's overview counts what it lists (actionstate#3307)", () => {
  const rung = (name: string, states: string): string =>
    `<li data-rung-status="${states}" data-rung="${name}"><details><summary><span class="td-t">${name}<small>s</small></span></summary></details></li>`;
  const drawn = (...rows: string[]): HTMLElement => {
    const root = document.createElement("div");
    root.innerHTML = `<h3 class="td-h">How it was checked</h3><ol>${rows.join("")}</ol>`;
    layoutLadderOverview(root);
    return root;
  };
  const total = (root: HTMLElement, key: string): string | undefined =>
    root.querySelector(`[data-total="${key}"] strong`)?.textContent ??
    undefined;
  const listed = (root: HTMLElement, name: string): (string | null)[] =>
    [...root.querySelectorAll(`[data-list="${name}"] li`)].map(
      (li) => li.textContent,
    );

  it("names each failed, unchecked and part-checked rung, with that many counted", () => {
    const root = drawn(
      rung("a", "PASS"),
      rung("b", "FAIL PASS"),
      rung("c", "NOT_CHECKED"),
      rung("d", "INCONCLUSIVE"),
      rung("e", "NOT_CHECKED PASS"),
    );
    expect(listed(root, "failed")).toEqual(["b"]);
    expect(listed(root, "not-checked")).toEqual(["c", "d"]);
    expect(listed(root, "partial")).toEqual(["e"]);
    expect([
      total(root, "run"),
      total(root, "passed"),
      total(root, "partial"),
      total(root, "failed"),
    ]).toEqual(["3", "1", "1", "1"]);
    expect(root.textContent).toContain("Not checked here (2)");
    expect(root.textContent).toContain("Checked in part (1)");
    // The failure is open above the fold, and the block is not the passing color.
    const box = root.querySelector<HTMLElement>("[data-overview]")!;
    expect(box.dataset.failed).toBe("1");
    expect(
      box.querySelector('[data-list="failed"]')!.closest("details"),
    ).toBeNull();
    expect(root.querySelector("details.cv-over-group[open]")).toBeNull();
  });

  it("has no failed or unchecked block when every rung passed", () => {
    const root = drawn(rung("a", "PASS"));
    expect(root.querySelector(".cv-over-scope")).toBeNull();
    expect(total(root, "failed")).toBe("0");
    expect(total(root, "partial")).toBeUndefined();
  });
});

describe("what the overview lifts and counts (actionstate#3307)", () => {
  const dom = (html: string): HTMLElement => {
    const root = document.createElement("div");
    root.innerHTML = html;
    return root;
  };
  const list = (which: string, items: string): string =>
    `<h4>${which}</h4><ul data-checks="${which}">${items}</ul>`;

  it("a numbered fold counts its own list; the verifier's failure stays above it", () => {
    const page = dom(
      "<h4>The two checks</h4><ol><li data-check-status='pass'>a</li><li data-check-status='pass'>b</li></ol>" +
        list("capsulectl", "<li>did not pass</li>"),
    );
    layoutCheckedOverview(page, {
      digest: undefined,
      command: undefined,
      pageFailed: 1,
    });
    expect(page.querySelector(".cv-over-count")!.textContent).toBe(
      " · 1 failed, shown above · the verifier reported a failure",
    );
    const box = page.querySelector<HTMLElement>("[data-overview]")!;
    expect(box.dataset.failed).not.toBe("0");
    expect(box.querySelector('[data-checks="capsulectl"]')).not.toBeNull();
    expect(box.querySelector('[data-total="failed"] strong')!.textContent).toBe(
      "1",
    );
  });

  it("a ladder page: a withheld rung is not passed, the failed list and one command move up", () => {
    const root = dom(
      "<h3 class='td-h'>How</h3><ol><li data-rung='3' data-rung-status='PASS NOT_PRESENT' data-withheld></li></ol>" +
        list("failed", "<li>x</li>") +
        "<div data-recheck><section data-section='for-checkers'><h4>For checkers</h4><p>The tool.</p><pre data-verifier-hint>x check f</pre></section></div>" +
        "<code data-verify-command='download'>x check proof</code>",
    );
    layoutLadderOverview(root);
    const box = root.querySelector<HTMLElement>("[data-overview]")!;
    expect(box.querySelector('[data-total="passed"] strong')!.textContent).toBe(
      "0",
    );
    expect(box.querySelector('[data-checks="failed"]')).not.toBeNull();
    const commands = box.querySelectorAll(".cv-over-command");
    expect([...commands].map((c) => c.textContent)).toEqual(["x check f"]);
    expect(box.textContent).toContain("For checkers");
    expect(box.textContent).toContain("The tool.");
    expect(root.querySelectorAll("[data-verifier-hint]")).toHaveLength(1);
  });

  it("keeps the page's not-checked list and its pointer above the folds", () => {
    const root = dom(
      "<ol><li data-rung='1' data-rung-status='PASS'></li></ol>" +
        list("not-checked", "<li>no key</li>") +
        "<p data-checks='full-verifier'>A full verifier.</p><p>other</p>",
    );
    layoutLadderOverview(root);
    const box = root.querySelector<HTMLElement>("[data-overview]")!;
    expect(box.querySelector('[data-checks="not-checked"]')).not.toBeNull();
    expect(box.querySelector('[data-checks="full-verifier"]')).not.toBeNull();
    expect(box.textContent).not.toContain("other");
  });

  it("moves a summary row's digest once, unquoted, with its hint", () => {
    const digest = "a".repeat(64);
    const page = dom(
      "<ol><li data-check-status='pass'>a</li></ol>" +
        `<dl><dt>bundle digest</dt><dd data-bundle-digest>"${digest}"<br><span data-hint="h">What it is.</span></dd></dl>`,
    );
    layoutCheckedOverview(page, {
      digest,
      command: undefined,
      pageFailed: 0,
    });
    const box = page.querySelector<HTMLElement>("[data-overview]")!;
    expect(box.querySelector(".cv-over-digest")!.textContent).toBe(digest);
    expect(box.querySelector('[data-hint="h"]')).not.toBeNull();
    expect(page.textContent!.split(digest)).toHaveLength(2);
  });

  it("offers no Copy for a digest that could not be computed", () => {
    const page = dom(
      "<ol><li data-check-status='pass'>a</li></ol>" +
        '<dl><dt>bundle digest</dt><dd data-bundle-digest>uncomputable<br><span data-hint="h">What it is.</span></dd></dl>',
    );
    layoutCheckedOverview(page, {
      digest: "uncomputable",
      command: undefined,
      pageFailed: 0,
    });
    expect(page.querySelector(".cv-over-digest")).toBeNull();
    expect(page.querySelector("dd[data-bundle-digest]")).not.toBeNull();
  });

  it("lists as many failures as it counts", () => {
    const page = dom(
      list(
        "failed",
        '<li data-check="contents">contents</li><li data-check="closure">closure</li>',
      ) + "<ol><li data-check-status='fail'>Closure</li></ol>",
    );
    layoutCheckedOverview(page, {
      digest: undefined,
      command: undefined,
      pageFailed: 1,
      covered: new Set(["closure"]),
    });
    const box = page.querySelector<HTMLElement>("[data-overview]")!;
    expect(box.querySelector('[data-total="failed"] strong')!.textContent).toBe(
      "2",
    );
    // One outside the numbered checks and the numbered one: two listed; what
    // the page's list said of the numbered one follows, not dropped.
    expect(
      box.querySelectorAll(".cv-over-result ul:not([data-failed-detail]) li"),
    ).toHaveLength(2);
    expect(box.querySelector("[data-failed-detail]")!.textContent).toBe(
      "closure",
    );
    expect(box.querySelector(".cv-over-detail-title")!.textContent).toBe(
      "What the file's failed checks cover:",
    );

    const ladder = dom(
      "<ol><li data-rung='1' data-rung-status='PASS'></li></ol>" +
        list("failed", "<li>x</li><li>y</li>"),
    );
    layoutLadderOverview(ladder);
    expect(
      ladder.querySelector('[data-total="failed"] strong')!.textContent,
    ).toBe("2");
  });

  it("never takes the checkpoint root for a digest that could not be computed", () => {
    const root = dom(
      "<ol><li data-rung='1' data-rung-status='PASS'></li></ol>" +
        `<dl class="td-foot"><dt>Fingerprint</dt><dd>uncomputable</dd><dt>checkpoint root</dt><dd>${"b".repeat(64)}</dd></dl>`,
    );
    layoutLadderOverview(root);
    expect(root.querySelector(".cv-over-digest")).toBeNull();
    expect(root.querySelectorAll("dl.td-foot > dd")).toHaveLength(2);
  });

  it("never counts none failed over the verifier's failure, and splits file checks from page checks", () => {
    const only = dom(
      "<ol><li data-check-status='pass'>a</li></ol>" +
        list("capsulectl", "<li>did not pass</li>"),
    );
    layoutCheckedOverview(only, {
      digest: undefined,
      command: "x verify --bundle a-b.html",
      pageFailed: 0,
    });
    const total = (page: HTMLElement, key: string): string =>
      page.querySelector(`[data-total="${key}"] strong`)!.textContent!;
    expect([total(only, "run"), total(only, "failed")]).toEqual(["2", "1"]);
    expect(only.querySelector("[data-failed-split]")).toBeNull();
    const command = only.querySelector(".cv-over-command")!;
    expect(command.textContent).toBe("x verify --bundle a-b.html");
    expect(command.querySelectorAll("span")).toHaveLength(4);

    const both = dom(
      "<ol><li data-check-status='fail'>a</li><li data-check-status='pass'>b</li></ol>",
    );
    layoutCheckedOverview(both, {
      digest: undefined,
      command: undefined,
      pageFailed: 2,
    });
    expect(total(both, "failed")).toBe("3");
    expect(both.querySelector("[data-failed-split]")!.textContent).toBe(
      "1 of the file's 2 checks failed, and 2 more that this page ran itself",
    );
  });

  it("says no pass count on a fold when only the verifier found a failure", () => {
    const page = dom(
      "<h4>Checks</h4><ol><li data-check-status='pass'>a</li></ol>" +
        list("capsulectl", "<li>did not pass</li>"),
    );
    layoutCheckedOverview(page, {
      digest: undefined,
      command: undefined,
      pageFailed: 0,
    });
    expect(page.querySelector(".cv-over-count")!.textContent).toBe(
      " · the verifier reported a failure",
    );
  });

  it("offers a deal's page command before the downloaded proof's", () => {
    const root = dom(
      "<ol><li data-rung='1' data-rung-status='PASS'></li></ol>" +
        "<code data-verify-command='download'>x proof</code><code data-verify-command='page'>x page</code>",
    );
    layoutLadderOverview(root);
    expect(root.querySelector(".cv-over-command")!.textContent).toBe("x page");
  });
});

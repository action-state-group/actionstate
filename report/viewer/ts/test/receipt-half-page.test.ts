// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The other side's half opens as a page of its own from the receipt (capsule-viewer#708): a link where the copy carries the
// half (this page ran its check on it), none where it does not, and the page's checks drawn passed only where the page ran
// them and failed where it found the half wrong.
import { describe, expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import {
  ARD_RUN,
  drawPage,
  type Obj,
} from "./helpers/receipt-deal-v1-pages.js";

const HALF = "x-deal-v1-counterparty-half";
const run = (name: string) =>
  ARD_RUN.find((f) => f.name === `ard-run/${name}`)!;

async function edited(name: string, edit: (bundle: Obj) => void) {
  const f = run(name);
  const bundle = f.bundle() as Obj;
  edit(bundle);
  const digest = (await buildVerifiedBundleContext(bundle)).verification
    .bundleDigest;
  return {
    fixture: { ...f, report: () => ({ ...f.report(), bundle_digest: digest }) },
    bundle,
  };
}
const link = (root: HTMLElement) =>
  root.querySelector<HTMLAnchorElement>("a[data-half-link]");
const page = (root: HTMLElement) =>
  root.querySelector<HTMLElement>('[data-surface="half-page"]');
const states = (el: Element): string[] =>
  [...el.querySelectorAll(".cv-rcpt-halfcheck")].map(
    (c) => c.getAttribute("data-check-state") ?? "",
  );

describe("the other side's half as its own page (#708)", () => {
  for (const name of ["kestrel-ruled", "alder-clean"]) {
    it(`${name}: a link to the half's page, which holds its agreement and the two checks passed`, async () => {
      const root = await drawPage(run(name), null);
      const a = link(root)!;
      expect(a).not.toBeNull();
      const target = page(root)!;
      expect(a.getAttribute("href")).toBe(`#${target.id}`);
      expect(target.querySelector('[data-half="other"]')).not.toBeNull();
      expect(target.querySelector(".cv-mono")?.textContent).toMatch(/\S/u);
      expect(states(target)).toEqual(["passed", "passed", "passed"]);
      expect(
        [...target.querySelectorAll("[data-half-check]")].map((c) =>
          c.getAttribute("data-half-check"),
        ),
      ).toEqual(["signature", "keys", "same"]);
      expect(
        target.querySelector(".cv-rcpt-halfback")?.getAttribute("href"),
      ).toBe(`#${a.id}`);
    });
  }

  it("the half's back link returns to whichever link opened it", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    document.body.append(root);
    const first = link(root)!;
    const drawer = root.querySelector<HTMLAnchorElement>(
      'a[id$="-drawer-link"]',
    )!;
    expect(drawer.getAttribute("href")).toBe(first.getAttribute("href"));
    // On its own line: nothing, a separator included, stands between the record id and the link.
    expect(drawer.previousElementSibling?.className).toBe("cv-mono");
    const back = page(root)!.querySelector(".cv-rcpt-halfback")!;
    drawer.click();
    expect(back.getAttribute("href")).toBe(`#${drawer.id}`);
    first.click();
    expect(back.getAttribute("href")).toBe(`#${first.id}`);
    root.remove();
  });

  const halfLines = (root: HTMLElement) => [
    ...root.querySelectorAll('[data-surface="halves"] > li.cv-rcpt-half'),
  ];

  it("the agreement lists the other side's record beside the holder's (#3609)", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const lines = halfLines(root);
    expect(lines.map((l) => l.getAttribute("data-half"))).toEqual([
      "other",
      "holder",
    ]);
    expect(lines[0]!.querySelector(".cv-mono")?.textContent).toMatch(/\S/u);
  });

  it("a copy without the other side's record says so on its line (#3609)", async () => {
    const { fixture, bundle } = await edited("kestrel-ruled", (b) => {
      delete (b["extensions"] as Obj)[HALF];
    });
    const root = await drawPage(fixture, null, bundle);
    expect(halfLines(root)[0]?.textContent).toContain("not in this copy");
  });

  it("a copy that does not carry the half has no link and no page", async () => {
    const { fixture, bundle } = await edited("kestrel-ruled", (b) => {
      delete (b["extensions"] as Obj)[HALF];
    });
    const root = await drawPage(fixture, null, bundle);
    expect(link(root)).toBeNull();
    expect(page(root)).toBeNull();
  });

  it("capsulectl silent: the drawer's halves list draws the page's checks too, the same three as the half's page", async () => {
    const f = run("kestrel-ruled");
    const given = f.report() as Obj;
    for (const e of given["extensions"] as Obj[])
      if (e["kind"] === "x-deal-v1") delete e["counterparty_half"];
    const root = await drawPage({ ...f, report: () => given }, null);
    const drawer = [
      ...root.querySelectorAll('[data-surface="halves"] .cv-rcpt-halfcheck'),
    ].map((c) => c.getAttribute("data-half-check"));
    expect(drawer).toEqual(["signature", "keys", "same"]);
  });

  it("a page that fails a half never shares an id with the intact one", async () => {
    // A half taken from another deal verifies but names other keys and terms: every line ran and failed.
    const swapped = await edited("kestrel-ruled", (b) => {
      const other = ARD_RUN.find(
        (f) => f.name === "ard-run/alder-clean",
      )!.bundle() as Obj;
      (b["extensions"] as Obj)[HALF] = (other["extensions"] as Obj)[HALF];
    });
    const intact = page(await drawPage(run("kestrel-ruled"), null))!;
    const broken = page(await drawPage(swapped.fixture, null, swapped.bundle))!;
    expect(broken.id).toMatch(/-fail-f[a-z]{2}-own$/u);
    expect(broken.id).not.toBe(intact.id);
    expect(states(broken)).toEqual(["failed", "failed", "failed"]);
  });

  it("capsulectl silent, the page ran the check: still linked, drawn from the page's result", async () => {
    const f = run("kestrel-ruled");
    const given = f.report() as Obj;
    for (const e of given["extensions"] as Obj[])
      if (e["kind"] === "x-deal-v1") delete e["counterparty_half"];
    const root = await drawPage({ ...f, report: () => given }, null);
    expect(link(root)).not.toBeNull();
    expect(states(page(root)!)).toEqual(["passed", "passed", "passed"]);
  });

  it("the way back points at the link the reader tapped", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    expect(
      page(root)!.querySelector(".cv-rcpt-halfback")?.getAttribute("href"),
    ).toBe(`#${link(root)!.id}`);
  });

  it("the record time reads in the receipt's own format, never the raw instant", async () => {
    const own = page(await drawPage(run("kestrel-ruled"), null))!;
    expect(own.querySelector(".cv-rcpt-half")?.textContent).toMatch(
      /[A-Z][a-z]{2} \d{1,2}, \d{4}, \d{1,2}:\d{2}/u,
    );
  });

  it("a half whose signature was changed refuses the page: no link and no half page", async () => {
    const { fixture, bundle } = await edited("kestrel-ruled", (b) => {
      const records = (
        (b["extensions"] as Obj)[HALF] as { bundle: { records: Obj[] } }
      ).bundle.records;
      const sig = records[0]!["signature"] as string;
      records[0]!["signature"] = (sig[0] === "0" ? "1" : "0") + sig.slice(1);
    });
    const root = await drawPage(fixture, null, bundle);
    expect(link(root)).toBeNull();
    expect(page(root)).toBeNull();
  });

  it("says the half's record time on the holder's own page only, never on a page or report made to show others", async () => {
    const own = page(await drawPage(run("kestrel-ruled"), null))!;
    expect(own.querySelector(".cv-rcpt-half")?.textContent).toMatch(
      /[A-Z][a-z]{2} \d{1,2}, \d{4}, \d{1,2}:\d{2}/u,
    );
    for (const carrier of ["page", "report"] as const) {
      const shared = page(await drawPage(run("kestrel-ruled"), carrier));
      if (shared !== null)
        expect(shared.textContent, carrier).not.toMatch(
          /[A-Z][a-z]{2} \d{1,2}, \d{4}, \d{1,2}:\d{2}/u,
        );
    }
  });

  it("the holder's own page and a page made to show others never share an id for the same half", async () => {
    const own = page(await drawPage(run("kestrel-ruled"), null))!;
    for (const carrier of ["page", "report"] as const) {
      const shared = page(await drawPage(run("kestrel-ruled"), carrier));
      if (shared !== null) expect(shared.id, carrier).not.toBe(own.id);
    }
    expect(own.id).toMatch(/^cv-half-[A-Za-z0-9_-]+-pass-ppp-own$/u);
  });

  it("two receipts in one document do not share a page id", async () => {
    const a = page(await drawPage(run("kestrel-ruled"), null))!;
    const b = page(await drawPage(run("alder-clean"), null))!;
    expect(a.id).not.toBe(b.id);
  });
});

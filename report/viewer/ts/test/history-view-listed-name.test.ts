// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A received card may be headed with the name its holder's listing gives (capsule-viewer#923, Sherlock2's u705): the
// heading only, said to be the listing's and not checked; the reader's own record's name wins; a card whose signature
// check failed keeps "History card" rather than the listing's name; the holder's own page takes none. And the sample tile says "not counted above"
// only where outcome counts are shown above it (#901, u705).
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  buildHistoryView,
  historyViewDocument,
  historyViewHtml,
  renderHistoryView,
} from "../src/history-view.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;
const vector = (name: string): Json =>
  JSON.parse(JSON.stringify(cases[name])) as Json;
const LISTED = "History · Kestrel Print (name from its listing, not checked)";
const ARD = "History · {name} (name from its ARD listing, not checked)";
const draw = (input: Json, overlay?: Json): HTMLElement => {
  const div = document.createElement("div");
  expect(renderHistoryView(input, div, overlay)).toBe(true);
  return div;
};
/** The page with its one h1 emptied: what must not change when only the heading may. */
const outsideHeading = (html: string): string =>
  html.replace(/<h1 class="cvh-title">.*?<\/h1>/u, "<h1></h1>");
const withHolder = (input: Json, holder: Json | undefined): Json => {
  const out = { ...input };
  if (holder === undefined) delete out["holder"];
  else out["holder"] = holder;
  return out;
};

describe("a listing's name heads a received card, and nothing else (#923)", () => {
  it("heads the card with the name and its source, and keeps the key line and 'As its holder reported.'", () => {
    const page = draw(vector("card-theirs-listed"));
    expect(page.querySelector("h1")?.textContent).toBe(LISTED);
    expect(page.querySelector('[data-history="signer"]')?.textContent).toMatch(
      /^Signed by key /u,
    );
    expect(page.textContent).toContain("As its holder reported.");
    expect(page.textContent).not.toContain("the key you know as");
    expect(page.textContent?.split("Kestrel Print")).toHaveLength(2);
  });

  it("changes nothing outside the heading: every attribute, link and line is the unnamed card's", () => {
    const listed = vector("card-theirs-listed");
    const unnamed = withHolder(listed, undefined);
    const a = historyViewHtml(listed);
    const b = historyViewHtml(unnamed);
    expect(a).not.toBe(b);
    expect(outsideHeading(a)).toBe(outsideHeading(b));
    expect(a.split("Kestrel Print")).toHaveLength(2);
    // The whole document: its <title>, the download link's href and file name stay the unnamed card's.
    expect(outsideHeading(historyViewDocument(listed))).toBe(
      outsideHeading(historyViewDocument(unnamed)),
    );
    expect(b).toMatch(
      /<h1 class="cvh-title"><data [^>]*>History card<\/data><\/h1>/u,
    );
  });

  it("gives way to the reader's own record's name everywhere when both are given", () => {
    const both = vector("card-theirs-listed-and-named");
    const named = withHolder(both, { name: "Alder Print Co." });
    expect(historyViewHtml(both)).toBe(historyViewHtml(named));
    const page = draw(both);
    expect(page.querySelector("h1")?.textContent).toBe(
      "History · Alder Print Co.",
    );
    expect(page.textContent).not.toContain("Kestrel Print");
    expect(page.textContent).not.toContain("not checked)");
  });

  it("with only a listed name, keeps 'History card' on a card whose signature check failed", () => {
    const failed = vector("card-theirs-listed-signature-failed");
    const page = draw(failed);
    expect(page.querySelector("h1")?.textContent).toBe("History card");
    expect(page.textContent).not.toContain("Kestrel Print");
    expect(historyViewHtml(failed)).toBe(
      historyViewHtml(withHolder(failed, undefined)),
    );
  });

  it("with both names and a failed signature check, the reader's own name still heads it, as today", () => {
    const failed = vector("card-theirs-listed-signature-failed");
    failed["holder"] = {
      name: "Alder Print Co.",
      listed_name: "Kestrel Print",
    };
    expect(historyViewHtml(failed)).toBe(
      historyViewHtml(withHolder(failed, { name: "Alder Print Co." })),
    );
    expect(draw(failed).querySelector("h1")?.textContent).toBe(
      "History · Alder Print Co.",
    );
  });

  it("names a card whose signature passed even when another check failed", () => {
    const listed = vector("card-theirs-listed");
    const machine = listed["machine"] as Json;
    const verify = machine["verify"] as Json;
    listed["machine"] = {
      ...machine,
      verify: {
        ...verify,
        verdict: "INVALID",
        checks: { ...(verify["checks"] as Json), checkpoint: "fail" },
      },
    };
    expect(draw(listed).querySelector("h1")?.textContent).toBe(LISTED);
  });

  it("draws the name where the signature check was not reported, as the caller gated it", () => {
    const listed = vector("card-theirs-listed");
    const machine = listed["machine"] as Json;
    const verify = machine["verify"] as Json;
    const checks = { ...(verify["checks"] as Json) };
    delete checks["producer_signatures"];
    listed["machine"] = { ...machine, verify: { ...verify, checks } };
    const page = draw(listed);
    expect(page.querySelector("h1")?.textContent).toBe(LISTED);
    expect(page.querySelector('[data-history="signer"]')?.textContent).toMatch(
      / as its signer$/u,
    );
  });

  it("is refused on the holder's own page, which is always named", () => {
    const own = vector("card-yours");
    own["holder"] = { name: "Maya", listed_name: "Maya's Shop" };
    const built = buildHistoryView(own);
    expect(built.ok).toBe(false);
    expect(built.ok ? [] : built.reasons).toEqual([
      "input.holder.listed_name: is only for a card someone was sent",
    ]);
  });

  it("holds a name of up to 200 characters and refuses a longer one", () => {
    const listed = vector("card-theirs-listed");
    listed["holder"] = { listed_name: "K".repeat(200) };
    expect(buildHistoryView(listed).ok).toBe(true);
    listed["holder"] = { listed_name: "K".repeat(201) };
    const built = buildHistoryView(listed);
    expect(built.ok).toBe(false);
    expect((built.ok ? [] : built.reasons).join(" ")).toContain(
      "input.holder.listed_name",
    );
  });

  it("takes a product caller's words for the heading through its overlay, and only for the heading", () => {
    const listed = { ...vector("card-theirs-listed"), surface: "product" };
    const overlay = {
      id: "test.ard-overlay",
      entries: { "card.title.listed": ARD },
    };
    const page = draw(listed, overlay);
    expect(page.querySelector("h1")?.textContent).toBe(
      "History · Kestrel Print (name from its ARD listing, not checked)",
    );
    expect(outsideHeading(historyViewHtml(listed, overlay))).toBe(
      outsideHeading(historyViewHtml(listed)),
    );
    // A neutral page takes no overlay, so the neutral words never carry a product name.
    expect(buildHistoryView(vector("card-theirs-listed"), overlay).ok).toBe(
      false,
    );
  });
});

describe("the sample line is a label, never a subtraction (#2422 H4, Sherlock's ruling on H5)", () => {
  const line = (input: Json): string =>
    draw(input).querySelector('[data-history="sample"]')?.textContent ?? "";

  it("with only a count, the line says the history may include sample data and draws no number", () => {
    const unsplit = vector("card-theirs-sample-unsplit");
    expect(line(unsplit)).toBe(
      "This history may include sample data. The signed file does not mark which deals.",
    );
    expect(draw(unsplit).querySelector('[data-tile="sample"]')).toBeNull();
    expect(line({ ...unsplit, sample: 1 })).toBe(line(unsplit));
  });

  it("with a split, the line says how many of the file's deals are sample data, and the file does not mark which", () => {
    const split = vector("card-theirs");
    expect(line(split)).toBe(
      "10 of these 11 deals are sample data. The signed file does not mark which.",
    );
    expect(
      line({
        ...split,
        sample: 1,
        sample_outcomes: { held: 0, did_not_hold: 1, undecided: 0 },
      }),
    ).toBe(
      "1 of these 11 deals is sample data. The signed file does not mark which.",
    );
  });
});

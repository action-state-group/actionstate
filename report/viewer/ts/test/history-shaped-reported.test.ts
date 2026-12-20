// SPDX-License-Identifier: Apache-2.0
// What a shaped History reports is said beside its rung or under the ladder, by whom, and never as this page's own
// result (capsule-viewer#693): a page the host ran, a static page and a failed report.

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import { historyViewHtml, renderHistoryView } from "../src/history-view.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;

const mesh = (where: "page" | "builder", status: "pass" | "fail"): Json => ({
  ...structuredClone(cases["mesh-peers"]!),
  checked: { where, by: "the host" },
  rows: [],
  checks: [
    { id: "witness", status },
    { id: "readable", status },
  ],
});

const drawn = (input: Json, entry: "static" | "dom"): Element => {
  const doc = new JSDOM("<body><div id=r></div></body>").window.document;
  const host = doc.getElementById("r")!;
  if (entry === "static") host.innerHTML = historyViewHtml(input);
  else expect(renderHistoryView(input, host)).toBe(true);
  return host.querySelector("[data-technical-details]")!;
};

describe("a shaped History's reported checks (#693)", () => {
  for (const [label, where, status, entry] of [
    ["a page the host ran", "page", "pass", "dom"],
    ["a static page", "page", "pass", "static"],
    ["a failed report", "builder", "fail", "static"],
  ] as const)
    it(`${label}: the witness on rung 7, the rest under the ladder, no rung passed or failed`, () => {
      const section = drawn(mesh(where, status), entry);
      const word = status === "pass" ? "passed" : "failed";
      expect(
        section.querySelector('[data-rung="7"] [data-reported]')?.textContent,
      ).toContain(`Result: ${word}. Reported by the host.`);
      const other = section.querySelector('[data-reported="readable"]')!;
      expect(other.textContent).toContain(
        `Result: ${word}. Reported by the host.`,
      );
      expect(other.closest("li[data-rung]")).toBeNull();
      expect(
        [...section.querySelectorAll("li[data-rung]")].map((li) =>
          li.getAttribute("data-rung-status"),
        ),
      ).toEqual(Array(11).fill("NOT_CHECKED"));
      // No records named: the section still stands, and no record reads FAIL or NOT_PRESENT.
      expect(section.querySelectorAll("details.td-rec")).toHaveLength(0);
    });

  it("a page-level second-signature check reports on rung 11 and nowhere else (#1297)", () => {
    const input = mesh("page", "pass");
    input["checks"] = [{ id: "second_signature", status: "pass" }];
    for (const entry of ["static", "dom"] as const) {
      const section = drawn(input, entry);
      expect(
        section.querySelector('[data-rung="11"] [data-reported]')?.textContent,
      ).toContain("Result: passed. Reported by the host.");
      expect(section.querySelectorAll("[data-reported]")).toHaveLength(1);
      expect(
        [...section.querySelectorAll("li[data-rung]")].map((li) =>
          li.getAttribute("data-rung-status"),
        ),
      ).toEqual(Array(11).fill("NOT_CHECKED"));
      // Nothing is written onto a record: none is named, and none reads a result.
      expect(section.querySelectorAll("details.td-rec")).toHaveLength(0);
    }
  });

  it("a record the input only names keeps its id and reads NOT_CHECKED", () => {
    const input = cases["muse-owner"]!;
    const section = drawn(input, "static");
    const rows = [...section.querySelectorAll("details.td-rec")];
    const named = (input["rows"] as Json[]).map((r) => r["record"]);
    expect(rows.map((r) => r.querySelector("code")?.textContent)).toEqual(
      named,
    );
    expect(rows.map((r) => r.querySelector(".td-cov")?.textContent)).toEqual(
      named.map(() => "checkpoint not checked here"),
    );
  });

  it("a check the input leaves out is reported by nobody", () => {
    const input = structuredClone(cases["muse-owner"]!);
    input["checks"] = [];
    expect(drawn(input, "static").querySelector("[data-reported]")).toBeNull();
  });

  it("a card's rung says only what the verifier answered", () => {
    const input = structuredClone(cases["card-yours"]!);
    const verify = (input["machine"] as { verify: { checks: Json } }).verify;
    verify.checks["graph_closure"] = "fail";
    expect(
      drawn(input, "static").querySelector('[data-rung="3"] [data-reported]')
        ?.textContent,
    ).toContain(
      `Result: passed. Reported by ${(input["checked"] as { by: string }).by}.`,
    );
  });

  it('"Both sides signed" opens the other side\'s rung, not the producer envelope (#1421)', () => {
    const page = new JSDOM(
      historyViewHtml(structuredClone(cases["card-yours-final-terms"]!)),
    ).window.document;
    const link = page.querySelector(
      '[data-check-row="signed"] a[data-opens-rung]',
    )!;
    expect(link.getAttribute("data-opens-rung")).toBe("9");
    expect(link.textContent).toContain("the other side");
    const rung = page
      .querySelector(`[id="${link.getAttribute("href")!.slice(1)}"]`)!
      .closest("li[data-rung]")!;
    expect(rung.getAttribute("data-rung")).toBe("9");
    // The card's statement, never a verifier's pass (Sherlock2 on #1376).
    expect(rung.querySelector("[data-reported]")?.textContent).toBe(
      "Both sides signed the agreement, not its outcome. Result: not checked. Reported by this copy.",
    );
    expect(
      page.querySelector('[data-rung="3"] [data-reported]')?.textContent,
    ).not.toContain("Both sides signed");
  });

  it("a card's rungs name the verifier as the input does, or as the verifier (#1235)", () => {
    for (const [by, shown] of [
      ["host verify", "host verify"],
      ["\u202ehost", "the verifier"],
      ["\u200b", "the verifier"],
      ["   ", "the verifier"],
    ] as const) {
      const input = structuredClone(cases["card-yours"]!);
      input["checked"] = { where: "builder", by };
      const page = drawn(input, "static");
      expect(
        page.querySelector('[data-rung="3"] [data-reported]')?.textContent,
      ).toContain(`Reported by ${shown}.`);
      expect(
        page.querySelector('[data-rung="7"] [data-reported]')?.textContent,
      ).toContain(`(reported by ${shown}).`);
    }
  });

  it("the same History drawn twice keeps each copy's ids and record group", () => {
    const doc = new JSDOM("<body><div></div><div></div></body>").window
      .document;
    const hosts = [...doc.querySelectorAll("div")].slice(0, 2);
    // Drawn before either is attached, as a host that builds off-document does.
    const built = hosts.map(() => doc.createElement("div"));
    for (const box of built) renderHistoryView(cases["muse-owner"], box);
    hosts.forEach((host, i) => host.append(built[i]!));
    const names = hosts.map((h) =>
      h.querySelector("details.td-rec")?.getAttribute("name"),
    );
    expect(names[0]).not.toBe(names[1]);
    const ids = [...doc.querySelectorAll("[id^=cvh-rung-]")].map((e) => e.id);
    expect(new Set(ids).size).toBe(ids.length);
    for (const host of hosts)
      for (const link of host.querySelectorAll("a[data-opens-rung]"))
        expect(
          host.querySelector(`[id="${link.getAttribute("href")!.slice(1)}"]`),
        ).not.toBeNull();
  });

  it("a card page keeps its verify command, download line and expected fingerprint", () => {
    const section = drawn(cases["card-yours"]!, "static");
    expect(section.querySelector("[data-verify-command]")?.textContent).toMatch(
      /^capsulectl verify --bundle /u,
    );
    expect(section.querySelector("[data-expect]")).not.toBeNull();
    expect(section.querySelector('[data-history="check"]')).not.toBeNull();
  });
});

describe("a History's About this file (capsule-viewer#1347)", () => {
  it("still draws an input with no canonical form", () => {
    const input = mesh("page", "pass");
    input["holder"] = {
      ...(input["holder"] as Json),
      name: "a\ud800",
    };
    expect(drawn(input, "dom").textContent).toContain(
      "Not stated by this file",
    );
  });
});

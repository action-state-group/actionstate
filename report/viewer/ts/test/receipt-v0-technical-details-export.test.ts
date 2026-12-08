// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// `renderReceipt` draws the v0 receipts' Technical details as the full page does (capsule-viewer#693).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderReceipt } from "../src/receipt.js";

const receipt = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "receipt", name),
      "utf8",
    ),
  ) as Record<string, unknown>;

const CASES = [
  "keep",
  "seller-keep",
  "bilateral-keep",
  "mesh-provider-selected",
] as const;

describe("renderReceipt on a v0 receipt (#693)", () => {
  it.each(CASES)("%s ends on the shared section", async (name) => {
    const host = document.createElement("div");
    document.body.append(host);
    const drawn = () =>
      renderReceipt(receipt(`${name}.bundle.json`), host, {
        verifierReport: receipt(`${name}.verify.json`),
        depth: "L2",
      });
    expect((await drawn()).kind).toBe("checked");
    expect(host.querySelectorAll("[data-technical-details]")).toHaveLength(1);
    expect(host.querySelectorAll('[data-surface="check"]')).toHaveLength(1);
    expect(host.querySelector("[data-td-records]")).toBeNull();
    expect(host.querySelector("[data-td-verification]")).toBeNull();
    // The moved re-check block's download still hands out the proof file under its name.
    const link = host.querySelector<HTMLAnchorElement>(
      "a[data-proof-download]",
    )!;
    link.addEventListener("click", (e) => e.preventDefault());
    link.click();
    expect(link.getAttribute("href")).toMatch(/^(blob|data):/u);
    expect(link.download).toBe(link.dataset.proofDownload);
    // Two on one document never share a record group.
    const other = document.createElement("div");
    document.body.append(other);
    await renderReceipt(receipt(`${name}.bundle.json`), other, {
      verifierReport: receipt(`${name}.verify.json`),
      depth: "L2",
    });
    const group = (root: Element) =>
      root.querySelector("details.td-rec")!.getAttribute("name");
    expect(group(other)).not.toBe(group(host));
    document.body.replaceChildren();
  });

  it("a copy made for the other side shows no member record time, opened or exported", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    await renderReceipt(receipt("bilateral-counterparty.bundle.json"), host, {
      verifierReport: receipt("bilateral-counterparty.verify.json"),
      depth: "L2",
    });
    const rows = [
      ...host.querySelectorAll<HTMLDetailsElement>("h4 ~ * details.td-rec"),
    ];
    expect(rows.length).toBeGreaterThan(1);
    for (const row of rows) {
      row.open = true;
      row.dispatchEvent(new Event("toggle"));
      // The record's own times, as the record page's fields and its raw JSON name them; an offer's "valid_until"
      // is deal content.
      expect(row.textContent).not.toMatch(
        /(seal time|action time|timestamp|committed_at"|observed_at")[:\s"]*\d{4}-/u,
      );
    }
    document.body.replaceChildren();
  });

  it("says the fingerprint once, and keeps a table that names a record the file lacks", async () => {
    const host = document.createElement("div");
    await renderReceipt(receipt("keep.bundle.json"), host, {
      verifierReport: receipt("keep.verify.json"),
    });
    expect(host.querySelectorAll("[data-bundle-digest]")).toHaveLength(1);
    const payer = document.createElement("div");
    const result = await renderReceipt(
      receipt("mesh-payer-selected.bundle.json"),
      payer,
      { verifierReport: receipt("mesh-payer-selected.verify.json") },
    );
    expect(result.kind).toBe("checked");
    expect(payer.querySelector("[data-td-records] table")).not.toBeNull();
  });

  it("names each carried copy as its module does, and the bundle's record count says theirs beside it", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    await renderReceipt(receipt("bilateral-keep.bundle.json"), host, {
      verifierReport: receipt("bilateral-keep.verify.json"),
      depth: "L2",
    });
    const section = host.querySelector("[data-technical-details]")!;
    const names = [...section.querySelectorAll("h4")]
      .map((h) => h.textContent!)
      .filter((name) => name.includes("copy ("));
    expect(names).toHaveLength(2);
    expect(section.textContent).toContain(
      "These checks cover this file's own records only",
    );
    const count = section.querySelector('[data-anchor="records"]')!;
    for (const name of names) expect(count.textContent).toContain(`${name}: `);
    document.body.replaceChildren();
  });

  it.each(CASES)(
    "%s: the re-check box expects this file's fingerprint, states no verdict, and holds the independent line (#1170)",
    async (name) => {
      const host = document.createElement("div");
      const bundle = receipt(`${name}.bundle.json`);
      await renderReceipt(bundle, host, {
        verifierReport: receipt(`${name}.verify.json`),
        depth: "L2",
      });
      const box = host.querySelector('[data-surface="check"]')!;
      const expected = box.querySelector<HTMLElement>("[data-expect]")!;
      expect(expected.dataset.expect).toBe(
        receipt(`${name}.verify.json`).bundle_digest,
      );
      expect(expected.textContent).toMatch(
        /^Expect: proof fingerprint [0-9a-f]{8}.*\.$/u,
      );
      expect(expected.textContent).not.toMatch(/VALID|INCOMPLETE/u);
      expect(box.textContent).toContain("verify.agentactioncapsule.org");
      // The full page alone says what the verifier left out.
      expect(host.textContent).not.toContain(
        "This page did not check interval coverage.",
      );
    },
  );

  it("names each of the seller's records by its role where it has one (#1170)", async () => {
    const host = document.createElement("div");
    await renderReceipt(receipt("seller-keep.bundle.json"), host, {
      verifierReport: receipt("seller-keep.verify.json"),
      depth: "L2",
    });
    const names = [
      ...host.querySelectorAll("details.td-rec > summary > :first-child"),
    ].map((n) => n.textContent!);
    for (const role of [
      "Proposed offer",
      "Offer",
      "Commit",
      "Acceptance",
      "Evidence",
      "Handover",
    ])
      expect(names.some((n) => n.startsWith(`${role} · `))).toBe(true);
    expect(host.querySelector("[data-td-roles]")).toBeNull();
  });

  it("names a carried seller copy's records as that copy's own receipt does, and no other row (#1177)", async () => {
    type Member = { id: string; bundle: Record<string, unknown> };
    const bundle = receipt("bilateral-keep.bundle.json");
    const members = (
      bundle.extensions as Record<string, { members: Member[] }>
    )["composed/v1"]!.members;
    const reports = (
      receipt("bilateral-keep.verify.json").extensions as {
        kind: string;
        composed?: { members: { id: string; bundle: unknown }[] };
      }[]
    ).find((e) => e.kind === "composed/v1")!.composed!.members;
    const draw = async (b: Record<string, unknown>, report: unknown) => {
      const host = document.createElement("div");
      await renderReceipt(b, host, {
        verifierReport: report as Record<string, unknown>,
        depth: "L2",
      });
      return host;
    };
    // Each record row's name, by its whole capsule id.
    const rows = (root: Element) =>
      new Map(
        [...root.querySelectorAll<HTMLElement>("li[data-capsule-id]")].flatMap(
          (li) => {
            const name = li.querySelector(
              ":scope > details > summary > :first-child",
            );
            return name === null
              ? []
              : [[li.dataset.capsuleId!, name.textContent!] as const];
          },
        ),
      );
    const page = await draw(bundle, receipt("bilateral-keep.verify.json"));
    const seller = members.find(
      (m) =>
        page.querySelector(`[data-party="${m.id}"] [data-seller-line]`) !== null,
    )!;
    const alone = rows(
      await draw(
        seller.bundle,
        reports.find((r) => r.id === seller.id)!.bundle,
      ),
    );
    const roles =
      /^(Proposed offer|Proposed commit|Offer|Commit|Acceptance|Evidence|Payment|Handover) · /u;
    const named = [...alone].filter(([, name]) => roles.test(name));
    expect(named.length).toBeGreaterThan(0);
    expect(named.length).toBeLessThan(alone.size);
    // Section 2 holds one list per copy, under its name: only the seller copy's takes roles, row for row as alone.
    const lists = [
      ...page.querySelectorAll("[data-technical-details] li[data-capsule-id]"),
    ].reduce(
      (all, li) => all.add(li.parentElement!),
      new Set<HTMLElement>(),
    );
    const sellers = [...lists].filter((list) =>
      [...rows(list).keys()].every((id) => alone.has(id)),
    );
    expect(sellers).toHaveLength(1);
    expect([...rows(sellers[0]!)].sort()).toEqual([...alone].sort());
    expect(lists.size).toBeGreaterThan(1);
    for (const list of lists)
      if (list !== sellers[0])
        for (const name of rows(list).values())
          expect(name).not.toMatch(roles);
    expect(page.querySelector("[data-td-roles]")).toBeNull();
  });

  it("a damaged record draws no receipt and empties the host", async () => {
    const bundle = receipt("keep.bundle.json") as {
      records: { action_id: string }[];
    };
    bundle.records[0]!.action_id += "-changed";
    const host = document.createElement("div");
    host.append(document.createElement("p"));
    const result = await renderReceipt(bundle, host, {
      verifierReport: receipt("keep.verify.json"),
    });
    expect(result.kind).not.toBe("checked");
    expect(host.childNodes).toHaveLength(0);
  });
});

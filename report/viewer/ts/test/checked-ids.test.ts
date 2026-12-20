// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// Two receipts of one bundle in one document (capsule-viewer#1166): each
// render has its own check-section id, and its check and rung links resolve
// inside it.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  createPresentationRegistry,
  keepIdsOwn,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules, renderReceipt } from "../src/receipt.js";

type Obj = Record<string, unknown>;
const run = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "ard-run", name),
      "utf8",
    ),
  ) as Obj;

async function fullPage(host: HTMLElement, noScript = false): Promise<void> {
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  await renderEvidenceGraph(run("kestrel-ruled.bundle.json"), host, undefined, {
    depth: "L2",
    registry,
    verifierReport: run("kestrel-ruled.verify.json"),
    noScript,
  });
}
const ownPage = async (host: HTMLElement): Promise<void> => {
  await renderReceipt(run("kestrel-ruled.bundle.json"), host, {
    depth: "L2",
    verifierReport: run("kestrel-ruled.verify.json"),
  });
};

const sectionId = (host: HTMLElement): string =>
  host.querySelector("[data-checked]")!.id;

/** Every matching link of `host` lands, document-wide, inside `host`. */
function landsInside(host: HTMLElement, selector: string): void {
  const links = [...host.querySelectorAll<HTMLAnchorElement>(selector)];
  expect(links.length, selector).toBeGreaterThan(0);
  for (const link of links) {
    const id = link.getAttribute("href")!.slice(1);
    expect(host.contains(document.getElementById(id)), id).toBe(true);
  }
}

const attached = (): HTMLElement => {
  const host = document.createElement("main");
  document.body.append(host);
  return host;
};

describe("check-section ids across hosts in one document", () => {
  beforeEach(() => document.body.replaceChildren());

  it("one receipt keeps cv-checked, drawn again or in a new host; no-script pages too", async () => {
    const first = attached();
    await fullPage(first);
    await fullPage(first);
    expect(sectionId(first)).toBe("cv-checked");
    for (let i = 0; i < 2; i++) {
      const still = document.createElement("main");
      await fullPage(still, true);
      expect(sectionId(still)).toBe("cv-checked");
    }
    first.remove();
    const next = attached();
    await fullPage(next);
    expect(sectionId(next)).toBe("cv-checked");
  });

  it("a redraw takes the lowest free id", async () => {
    const [a, b] = [attached(), attached()];
    await fullPage(a);
    await fullPage(b);
    expect(sectionId(b)).toBe("cv-checked-2");
    a.remove();
    await fullPage(b);
    expect(sectionId(b)).toBe("cv-checked");
    // The removed host, put back and drawn again, takes a free one.
    document.body.append(a);
    await fullPage(a);
    expect(sectionId(a)).toBe("cv-checked-2");
  });

  it.each([
    [
      "the full page",
      fullPage,
      ["a.cv-shell-link", "a[data-cites-core]", "a[data-opens-rung]"],
    ],
    ["renderReceipt", ownPage, ["a[data-opens-rung]"]],
  ] as const)(
    "%s: two hosts drawn at once keep their own",
    async (_, draw, links) => {
      const hosts = [attached(), attached()] as const;
      await Promise.all(hosts.map((host) => draw(host)));
      expect(sectionId(hosts[0])).not.toBe(sectionId(hosts[1]));
      for (const host of hosts)
        for (const selector of links) landsInside(host, selector);
      const ids = [...document.querySelectorAll("[data-checked], .td-rb[id]")]
        .map((node) => node.id)
        .filter((id) => id !== "");
      expect(new Set(ids).size).toBe(ids.length);
    },
  );

  it("a second copy of the runtime, as an embedded fragment runs, sees the first's id", async () => {
    const one = attached();
    await fullPage(one);
    vi.resetModules();
    const copy = await import("../src/receipt.js");
    expect(copy.renderReceipt).not.toBe(renderReceipt);
    const two = attached();
    await copy.renderReceipt(run("kestrel-ruled.bundle.json"), two, {
      depth: "L2",
      verifierReport: run("kestrel-ruled.verify.json"),
    });
    expect(sectionId(two)).not.toBe(sectionId(one));
    // The copy counts its record groups from 1 again: the rung ids differ too.
    landsInside(two, "a[data-opens-rung]");
  });

  it("a render and one nested in it, finished first by another runtime copy, end with their own", async () => {
    const draw = '<a href="#cv-checked"></a><div data-checked id="cv-checked">';
    const [other, outer] = [attached(), attached()];
    other.innerHTML = `${draw}</div>`;
    outer.innerHTML = `${draw}</div><main></main><i id='a"b' class="td-rb"></i>`;
    const inner = outer.querySelector("main")!;
    inner.innerHTML = `${draw}</div>`;
    vi.resetModules();
    const copy = await import("../src/evidence-graph-view.js");
    expect(copy.keepIdsOwn).not.toBe(keepIdsOwn);
    copy.keepIdsOwn(inner);
    keepIdsOwn(outer);
    expect(
      [...document.querySelectorAll("[data-checked]")].map((n) => n.id),
    ).toEqual(["cv-checked", "cv-checked-3", "cv-checked-2"]);
    expect(
      [...outer.querySelectorAll("a")].map((a) => a.getAttribute("href")),
    ).toEqual(["#cv-checked-3", "#cv-checked-2"]);
  });

  it("a host moved to another document is counted there once redrawn", async () => {
    const moved = attached();
    await fullPage(moved);
    const other = document.implementation.createHTMLDocument();
    other.body.append(other.adoptNode(moved));
    await fullPage(moved);
    const second = other.createElement("main");
    other.body.append(second);
    await fullPage(second);
    expect(sectionId(moved)).toBe("cv-checked");
    expect(sectionId(second)).toBe("cv-checked-2");
  });
});

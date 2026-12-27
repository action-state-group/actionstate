// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// Two receipts of one bundle in one document (capsule-viewer#1197): their
// badge tips and other-side-half pages have their own ids, and each
// receipt's references land inside it.

import { beforeEach, describe, expect, it, vi } from "vitest";
import { receiptModules } from "../src/receipt.js";
import {
  ARD_RUN,
  DEAL_MODULE,
  drawn,
} from "./helpers/receipt-deal-v1-pages.js";

const fixture = ARD_RUN.find((f) => f.name === "ard-run/kestrel-ruled")!;
const OURS = '[id^="cv-rcpt-tip-"], [id^="cv-half-"]';

const attached = (): HTMLElement => {
  const host = document.createElement("main");
  document.body.append(host);
  return host;
};
const ids = (host: HTMLElement): string[] =>
  [...host.querySelectorAll(OURS)].map((node) => node.id);

/** Every tip button, half link and back link of `host` reaches its own element. */
function referencesStayInside(host: HTMLElement): void {
  const references = [
    ...[...host.querySelectorAll(".cv-rcpt-circle__button")].map(
      (node) => node.getAttribute("aria-controls")!,
    ),
    ...[...host.querySelectorAll("a[data-half-link], a.cv-rcpt-halfback")].map(
      (node) => node.getAttribute("href")!.slice(1),
    ),
  ];
  expect(host.querySelector(".cv-rcpt-circle__button")).not.toBeNull();
  expect(host.querySelector("a[data-half-link]")).not.toBeNull();
  expect(host.querySelector("a.cv-rcpt-halfback")).not.toBeNull();
  for (const id of references)
    expect(host.contains(document.getElementById(id)), id).toBe(true);
}

/** A runtime of its own, as a second embedded copy on the page has. */
async function runtime() {
  vi.resetModules();
  const view = await import("../src/evidence-graph-view.js");
  const fresh = await import("../src/receipt.js");
  const registry = view.createPresentationRegistry();
  for (const module of fresh.receiptModules()) registry.register(module);
  return async (host: HTMLElement, noScript = false): Promise<void> => {
    await view.renderEvidenceGraph(fixture.bundle(), host, undefined, {
      depth: "L2",
      registry,
      verifierReport: fixture.report(),
      noScript,
    });
  };
}

describe("tip and half-page ids across receipts in one document", () => {
  beforeEach(() => document.body.replaceChildren());

  it("two runtime copies share no id, and a redraw keeps each one's", async () => {
    const [first, second] = [await runtime(), await runtime()];
    const [a, b] = [attached(), attached()];
    await first(a);
    const alone = ids(a);
    expect(alone).toContain("cv-rcpt-tip-1");
    expect(alone.some((id) => /^cv-half-.*-own$/u.test(id))).toBe(true);
    await second(b);
    expect(ids(b)).toHaveLength(alone.length);
    expect(ids(b).filter((id) => alone.includes(id))).toEqual([]);
    referencesStayInside(a);
    referencesStayInside(b);
    await first(a);
    expect(ids(a)).toEqual(alone);
    // Each half link, the drawer's too, sends its own receipt's back link to itself.
    for (const host of [a, b]) {
      const links = [
        ...host.querySelectorAll<HTMLAnchorElement>("a.cv-rcpt-halflink"),
      ];
      expect(links.length).toBeGreaterThan(1);
      for (const link of links) {
        link.click();
        const page = document.getElementById(
          link.getAttribute("href")!.slice(1),
        )!;
        expect(host.contains(page)).toBe(true);
        expect(
          page.querySelector(".cv-rcpt-halfback")!.getAttribute("href"),
        ).toBe(`#${link.id}`);
      }
    }
    const taken = ids(b);
    await second(b);
    expect(ids(b)).toEqual(taken);
  });

  it("a page that runs no script keeps its ids beside a drawn receipt", async () => {
    const draw = await runtime();
    const [a, b] = [attached(), attached()];
    await draw(a);
    await draw(b, true);
    const half = (host: HTMLElement) =>
      host.querySelector('[data-surface="half-page"]')!.id;
    expect(half(b)).toBe(half(a));
  });

  it("render() called again into the same regions takes the next free ids", async () => {
    const { contexts } = await drawn(fixture, null);
    document.body.replaceChildren();
    const module = receiptModules().find(
      (m) => m.manifest.id === DEAL_MODULE,
    )! as unknown as {
      buildModel(context: unknown): Promise<unknown>;
      render(model: unknown, host: object): void;
    };
    const model = await module.buildModel(contexts.at(-1));
    const host = attached();
    const [L0, L1, L2] = [0, 1, 2].map(() =>
      host.appendChild(document.createElement("div")),
    );
    const draw = () => module.render(model, { L0, L1, L2, depth: "L2" });
    const drawing = (n: number) =>
      Object.assign(document.createElement("div"), {
        innerHTML: [L0!, L1!, L2!]
          .map((region) => region.children[n]!.outerHTML)
          .join(""),
      });
    draw();
    const first = drawing(0).innerHTML;
    draw();
    const second = drawing(1).innerHTML;
    draw();
    expect(drawing(0).innerHTML).toBe(first);
    expect(drawing(1).innerHTML).toBe(second);
    const [one, two, three] = [0, 1, 2].map((n) => ids(drawing(n)));
    expect(one!.length).toBeGreaterThan(0);
    const all = [...one!, ...two!, ...three!];
    expect(new Set(all).size).toBe(all.length);
    expect(two).toContain("cv-rcpt-tip-1-2");
    expect(three).toContain("cv-rcpt-tip-1-3");
    const third = drawing(2);
    const page = third.querySelector('[data-surface="half-page"]');
    expect(page).not.toBeNull();
    const link = third.querySelector("a[data-half-link]")!;
    expect(page!.id).toMatch(/-3$/u);
    expect(link.id).toBe(`${page!.id}-link`);
    expect(link.getAttribute("href")).toBe(`#${page!.id}`);
  });
});

// @vitest-environment jsdom
// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import * as panes from "../src/panes.js";

const HOSTILE = `<img src=x onerror=alert(1)>`;

function draw(tree: panes.PaneNode | readonly panes.PaneNode[]): HTMLElement {
  const host = document.createElement("div");
  for (const node of Array.isArray(tree) ? tree : [tree as panes.PaneNode])
    host.append(panes.paneToDom(node, document));
  return host;
}

const line: panes.CheckLineInput = {
  anchor: "check-1",
  name: "Signed",
  mark: "here",
  glyph: "✓",
  highlighted: false,
  yours: {
    kind: "cell",
    chip: "c1",
    label: "passed",
    tone: "good",
    recomputed: true,
    detail: "why",
    source: ["· ", "checked here"],
  },
  theirs: { kind: "none", text: "—" },
};

const input = (open: boolean, raw: string | null): panes.CheckListInput => ({
  label: "Security checks for x",
  heading: "checks",
  headline: "1 of 1",
  legend: "legend",
  columns: {
    yours: "your record",
    yoursId: "y1",
    theirs: "their record",
    theirsId: null,
    theirsNote: "not asked",
  },
  groups: [
    {
      key: "rewritten",
      open,
      question: [open ? "▾" : "▸", " ", "Rewritten?"],
      summary: "1 of 1 passed",
      lines: [
        line,
        {
          ...line,
          anchor: null,
          name: "Same digest",
          highlighted: true,
          yours: {
            kind: "digest",
            short: "aaaa…",
            whole: "aaaaaaaa",
            compared: { text: "same", tone: "good" },
          },
          theirs: { kind: "text", text: HOSTILE, tone: "muted" },
        },
      ],
    },
  ],
  record: {
    title: [open ? "▾" : "▸", " The record itself"],
    open,
    raw,
    identity: {
      heading: "identity",
      yours: { value: "id1", note: "yours" },
      theirs: null,
    },
    header: {
      heading: "header",
      rows: [
        {
          label: "key id",
          yours: "k",
          theirs: { value: "k2", note: "held" },
        },
      ],
    },
    commits: {
      heading: "what it commits to",
      rows: [
        {
          label: "request",
          yours: "d1",
          theirs: { value: "d2", note: "held", whole: "d2 held" },
        },
      ],
    },
  },
  saveNote: "a page for someone else",
});

describe("pane checks", () => {
  it("draws nothing inside a closed group or record", () => {
    const host = draw(panes.checkList(input(false, null)));
    expect(host.querySelector("[data-check-line]")).toBeNull();
    expect(host.querySelector('[data-slot="record-tools"]')).toBeNull();
    expect(host.querySelector("[data-check-group] button")?.textContent).toBe(
      "▸ Rewritten?1 of 1 passed",
    );
  });

  it("draws each side of a line, keeping record text as text", () => {
    const host = draw(panes.checkList(input(true, null)));
    const [signed, digest] = [
      ...host.querySelectorAll("[data-check-line]"),
    ] as [Element, Element];
    expect(signed.id).toBe("check-1");
    expect(signed.textContent).toBe("✓Signedpassed· checked here—");
    expect(
      signed.querySelector("[data-recomputed]")?.getAttribute("data-source"),
    ).toBe("recomputed-in-browser");
    expect(signed.querySelector("[data-chip]")?.getAttribute("data-chip")).toBe(
      "c1",
    );
    expect(digest.getAttribute("data-highlighted")).toBe("true");
    expect(digest.querySelector("[data-digest]")?.getAttribute("title")).toBe(
      "aaaaaaaa",
    );
    expect(host.querySelector("img")).toBeNull();
    expect(host.textContent).toContain(HOSTILE);
    expect(host.textContent).toContain("requestd1d2held");
    expect(host.querySelector('[title="d2 held"]')?.textContent).toBe("d2held");
    expect(
      [...host.querySelectorAll("[data-slot]")].map((s) =>
        s.getAttribute("data-slot"),
      ),
    ).toEqual(["fetch", "record-tools", "save"]);
  });

  it("shows the bytes in place of the readable record", () => {
    const host = draw(panes.checkList(input(true, "{}")));
    expect(host.querySelector("pre")?.textContent).toBe("{}");
    expect(host.textContent).not.toContain("what it commits to");
  });

  it("keeps the pieces a host draws apart, in order", () => {
    const host = draw(panes.checkList(input(true, null)));
    const pieces = (selector: string) =>
      [...host.querySelector(selector)!.childNodes].map((n) =>
        n.nodeType === Node.TEXT_NODE ? n.nodeValue : (n as Element).tagName,
      );
    expect(pieces('[data-part="check-question"]')).toEqual([
      "▾",
      " ",
      "Rewritten?",
    ]);
    expect(pieces("[data-check-source-words]")).toEqual(["· ", "checked here"]);
    expect(pieces('[data-part="record-head"]')).toEqual([
      "▾",
      " The record itself",
    ]);
    const [explained] = panes.checkExplanation({
      parts: [{ label: "What this means: ", text: "x" }],
    });
    const [label, text] = [...draw(explained!).firstElementChild!.childNodes];
    expect([(label as Element).tagName, label!.textContent]).toEqual([
      "SPAN",
      "What this means: ",
    ]);
    expect([text!.nodeType, text!.nodeValue]).toEqual([Node.TEXT_NODE, "x"]);
  });

  it("draws an explanation's parts under their labels", () => {
    const host = draw(
      panes.checkExplanation({
        parts: [{ label: "What this means: ", text: "x" }],
      }),
    );
    expect(host.textContent).toBe("What this means: x");
  });
});

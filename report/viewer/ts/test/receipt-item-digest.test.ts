// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * A bare 64-lowercase-hex item (a local-gguf model's weights hash, written by the plugin's Deal::baseline(), Sherlock's rule on
 * Mesh-LLM/capsules-plugin#693) is labelled, never named: the Mesh receipt pack says "Local model, weights sha256 4ff195f7…",
 * the generic pack "Unnamed item, digest 4ff195f7…", the whole digest in the node's title (and in the step's facts under
 * Technical details). A "sha256:"-prefixed item hashes a refused name, not weights, and is no bare digest; a named item is
 * unchanged.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderReceipt } from "../src/receipt.js";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import { ARD_RUN } from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const core = RECEIPT_CORE as {
  createModule(
    kind: string,
    env: object,
  ): {
    buildModel(context: unknown): Promise<Obj>;
    render(model: unknown, host: object): unknown;
  };
};
const DIGEST = "4ff195f7" + "a1b2c3d4".repeat(7);
const text = (e: Element): string =>
  (e.textContent ?? "").replace(/\s+/gu, " ").trim();

/** Make every module built from now on put *item* where the page reads the item, and say whether it is a mesh payment. */
function withItem(item: string, mesh: boolean | null): void {
  vi.restoreAllMocks();
  const real = core.createModule.bind(core);
  vi.spyOn(core, "createModule").mockImplementation((kind, env) => {
    const mod = real(kind, env);
    const build = mod.buildModel.bind(mod);
    mod.buildModel = async (context) => {
      const m = await build(context);
      if (m["headline"] && typeof m["headline"]["item"] === "object")
        m["headline"]["item"] = { ...m["headline"]["item"], value: item };
      if (m["item"] && typeof m["item"] === "object")
        m["item"] = { ...m["item"], value: item };
      // The record the item was read from says it too, as the plugin writes it.
      for (const step of m["steps"] ?? [])
        for (const f of step.facts ?? [])
          if (f.name === "item" || f.name === "asked.item") f.value = item;
      if (mesh !== null) m["mesh_payment"] = mesh;
      return m;
    };
    return mod;
  });
}

async function mesh(item: string, isMesh = true): Promise<string> {
  withItem(item, isMesh);
  const bundle = readFileSync(
    resolve(
      process.cwd(),
      "..",
      "tests",
      "testdata",
      "receipt",
      "mesh-payer-selected.bundle.json",
    ),
    "utf8",
  );
  const host = document.createElement("div");
  document.body.replaceChildren(host);
  await renderReceipt(JSON.parse(bundle), host, { depth: "L2" });
  return text(host.querySelector("[data-headline-cards], [data-l0]") ?? host);
}

afterEach(() => vi.restoreAllMocks());

describe("a bare digest item is labelled, never named (#2580)", () => {
  it("the Mesh receipt pack says Local model, weights sha256 with the first eight hex", async () => {
    const page = await mesh(DIGEST);
    expect(page).toContain("Local model, weights sha256 4ff195f7…");
    expect(page).not.toContain("Unnamed item");
  });

  it("the whole digest stays the node's title, so Technical details and the title carry it", async () => {
    withItem(DIGEST, true);
    const host = document.createElement("div");
    document.body.replaceChildren(host);
    const bundle = JSON.parse(
      readFileSync(
        resolve(
          process.cwd(),
          "..",
          "tests",
          "testdata",
          "receipt",
          "mesh-payer-selected.bundle.json",
        ),
        "utf8",
      ),
    );
    await renderReceipt(bundle, host, { depth: "L2" });
    const titles = [...host.querySelectorAll("[title]")].map((e) =>
      e.getAttribute("title"),
    );
    expect(titles).toContain(DIGEST);
  });

  it("the whole digest is drawn as text in the opening record's facts (Technical details)", async () => {
    const page = await mesh(DIGEST);
    expect(page).toContain(DIGEST);
  });

  it("the generic pack says Unnamed item, digest with the first eight hex", async () => {
    const page = await mesh(DIGEST, false);
    expect(page).toContain("Unnamed item, digest 4ff195f7…");
    expect(page).not.toContain("weights");
  });

  it("a named model stays as it is", async () => {
    const page = await mesh("local-gguf/llama-3-8b");
    expect(page).toContain("local-gguf/llama-3-8b");
    expect(page).not.toMatch(/Local model|Unnamed item/u);
  });

  it("a sha256:-prefixed item hashes a refused name: no weights label, shown as recorded", async () => {
    const page = await mesh("sha256:" + DIGEST);
    expect(page).not.toMatch(/weights|Local model|Unnamed item/u);
    expect(page).toContain("sha256:");
  });

  it("not 64 lowercase hex: 63 hex, 65 hex and uppercase hex are not digests", async () => {
    for (const odd of [DIGEST.slice(1), DIGEST + "0", DIGEST.toUpperCase()]) {
      const page = await mesh(odd);
      expect(page).not.toMatch(/weights|Local model|Unnamed item/u);
    }
  });

  it("the deal receipt's Item tile says Unnamed item, digest for a bare digest and keeps a name", async () => {
    for (const [item, want] of [
      [DIGEST, "Unnamed item, digest 4ff195f7…"],
      ["200 conference badges", "200 conference badges"],
    ] as const) {
      withItem(item, null);
      const f = ARD_RUN.find((x) => x.name === "ard-run/kestrel-ruled")!;
      const { drawPage } = await import("./helpers/receipt-deal-v1-pages.js");
      const root = await drawPage(f, null);
      expect(text(root)).toContain(want);
    }
  });
});

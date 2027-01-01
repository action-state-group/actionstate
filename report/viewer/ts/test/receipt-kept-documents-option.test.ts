// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The holder's kept documents (actionstate#4573, #4599): what the page's maker passes as `keptDocuments` reaches the
 * receipt module on the holder's own page, and on no shared copy, as `heldOrders` does. Nothing draws it yet.
 */
import { describe, expect, it } from "vitest";
import {
  FIXTURES,
  type Fixture,
  type Obj,
  drawn,
} from "./helpers/receipt-deal-v1-pages.js";

const KEPT = [{ step: 9, type: "shop.terms-page", size: 2048 }];

/** The x-deal-v1 entry the page added for the receipt module (withVerifierReport), on the keep-copy fixture. */
async function entryWith(options: Obj): Promise<Obj> {
  const keep = FIXTURES.find((f) => f.name === "keep-copy")!;
  const fixture: Fixture = { ...keep, options: () => options };
  const { root, contexts } = await drawn(fixture, null);
  root.parentElement!.remove();
  const context = contexts[contexts.length - 1] ?? {};
  const extensions = ((context["verification"] as Obj | undefined)?.[
    "extensions"
  ] ?? []) as Obj[];
  const entry = extensions.find(
    (e) => e["kind"] === "x-deal-v1" && e["report"] === "standalone",
  );
  expect(entry).toBeDefined();
  return entry!;
}

describe("keptDocuments reaches the holder's own page only", () => {
  it("on the holder's own page the receipt module is given it", async () => {
    const entry = await entryWith({ keptDocuments: KEPT });
    expect(entry["kept_documents"]).toEqual(KEPT);
  });

  it("on a shared copy it is dropped", async () => {
    const entry = await entryWith({
      keptDocuments: KEPT,
      trust: { copy: "shared" },
    });
    expect(entry).not.toHaveProperty("kept_documents");
  });

  it("not given, nothing is added", async () => {
    const entry = await entryWith({});
    expect(entry).not.toHaveProperty("kept_documents");
  });
});

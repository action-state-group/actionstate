// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
//
// #1255: a record that states no seal time shows "not stated" under the
// "seal time" label, not a sentence that repeats the label. The library's
// verified context is frozen and a sealed record always carries a timestamp,
// so the library's `recordTimes` is read through a copy that leaves one
// record's seal time out (the other fields as the library gives them).

import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { expect, it, vi } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

const unsealed = vi.hoisted(() => ({ id: "" }));

vi.mock("@action-state-group/agent-action-capsule", async (original) => {
  const real =
    await original<typeof import("@action-state-group/agent-action-capsule")>();
  return {
    ...real,
    recordTimes: (record: Parameters<typeof real.recordTimes>[0]) => {
      const { sealTime: _sealTime, ...rest } = real.recordTimes(record);
      return record.capsule_id === unsealed.id
        ? rest
        : real.recordTimes(record);
    },
  };
});

it("#1255: 'seal time' reads exactly 'not stated' for a cited record with no seal time", async () => {
  const { bundle, ids } = await sealEvidenceBundle(
    JSON.parse(
      await readFile(
        resolve(process.cwd(), "test", "testdata", "report-rows-bundle.json"),
        "utf8",
      ),
    ) as Record<string, unknown>,
  );
  unsealed.id = ids["act-established"]!;
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  for (const record of root.querySelectorAll<HTMLDetailsElement>(
    "details.cv-record",
  )) {
    record.open = true;
    record.dispatchEvent(new Event("toggle"));
  }
  const sealTimes = Array.from(root.querySelectorAll("dl"))
    .filter((list) => list.textContent?.includes(unsealed.id))
    .flatMap((list) =>
      Array.from(list.querySelectorAll("dt"))
        .filter((term) => term.textContent === "seal time")
        .map((term) => term.nextElementSibling as HTMLElement),
    );
  expect(sealTimes.length).toBeGreaterThan(0);
  for (const cell of sealTimes) {
    expect(cell.textContent).toBe("not stated");
    expect(cell.dataset.time).toBe("not-stated");
  }
});

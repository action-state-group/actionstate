// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
//
// The evaluation-graph and report/v1 pages, the verify-first rule (H1, H2),
// times as given and checkpoint coverage, against this viewer's renderer.
// Ported from agent-action-capsule's test/evidence-graph-view.test.ts at
// cd68af7, which agent-action-capsule#398 deletes with its own copy of the
// renderer (agent-action-capsule#379). Where this viewer's page differs by
// design (the verification page folded into the L2 region, the records list
// kept on every page) the assertion says so and keeps its intent.

import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import {
  buildEvidenceGraph,
  buildVerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  axisCounts,
  mmrLeafCount,
  reportRowCountLine,
} from "../src/evidence-graph-view.js";
import { VIEWER_BUILD } from "../src/viewer-build.js";
import { openToggle } from "../src/report-levels.js";
import { derivedFixture } from "./helpers/derived-fixtures.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

async function fixture(name: string): Promise<unknown> {
  return JSON.parse(
    await readFile(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  );
}

// The verification page comes after all other content: in this viewer it is
// folded into the page's last region, L2, ahead of the module's own L2 part.
function expectVerificationLast(root: HTMLElement, page: Element): void {
  const last = root.lastElementChild as HTMLElement;
  expect(last.dataset.region).toBe("L2");
  expect(root.querySelector('[data-region="L2-core"]')!.firstElementChild).toBe(
    page.closest("[data-checked]"),
  );
}

it("renders the dated drill-down view and verifies the bundle", async () => {
  const bundle = await fixture("week-bundle.json");
  const graph = await buildEvidenceGraph(bundle);
  const root = document.createElement("main");

  await renderEvidenceGraph(bundle, root);

  const tiles = root.querySelectorAll<HTMLElement>("[data-report-date]");
  expect(tiles).toHaveLength(graph.reports.length);
  expect(tiles[0]?.dataset.reportDate).toBe(
    [...graph.reports].sort((a, b) => a.date.localeCompare(b.date))[0]?.date,
  );

  tiles[0]?.click();
  const caseNode = root.querySelector<HTMLElement>("[data-case-id]");
  expect(caseNode).not.toBeNull();

  caseNode?.click();
  const selectedCase = graph.reports[0]!.cases[0]!;
  const drawer = Array.from(root.querySelectorAll("h3")).find(
    (heading) => heading.textContent === `Case ${selectedCase.caseId}`,
  )?.parentElement;
  expect(drawer).toBeDefined();
  const rationale = selectedCase.judgments[0]!.rationale;
  expect(rationale.length).toBeGreaterThan(0);
  expect(
    Array.from(drawer!.querySelectorAll("p")).some((paragraph) =>
      paragraph.textContent?.includes(rationale),
    ),
  ).toBe(true);
  const act = selectedCase.acts[0]!;
  expect(act.agentInput).toBeDefined();
  expect(act.agentOutput).toBeDefined();
  const transcript = Array.from(drawer!.querySelectorAll("pre")).map(
    (region) => region.textContent,
  );
  expect(transcript).toContain(JSON.stringify(act.agentInput));
  expect(transcript).toContain(JSON.stringify(act.agentOutput));
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
});

it("renders disclosed calibration agreement and drift per clause as k of n", async () => {
  const root = document.createElement("main");
  const { bundle } = await sealEvidenceBundle(
    (await fixture("week-bundle-calibration.json")) as Record<string, unknown>,
  );
  await renderEvidenceGraph(bundle, root);
  const cells = Object.fromEntries(
    Array.from(root.querySelectorAll("dt"), (term) => [
      term.textContent,
      term.nextElementSibling as HTMLElement,
    ]),
  );
  // integer k of n, never a rate
  const agreement = cells["policy_compliance.refund agreement"]!;
  expect(agreement.textContent).toBe("3 of 4");
  expect(agreement.dataset.k).toBe("3");
  expect(agreement.dataset.n).toBe("4");
  expect(cells["policy_compliance.refund drift"]!.textContent).toBe("1 of 4");
  expect(root.textContent).not.toContain("confusion matrix");
  expect(root.textContent).not.toContain("0.75");
});

it("says a calibration record that does not match calibration-summary/v1 is not read", async () => {
  const source = (await fixture("week-bundle-calibration.json")) as {
    disclosures: Record<string, { agent_input: Record<string, unknown> }>;
  };
  source.disclosures.calibration!.agent_input.agreement = "0.75";
  const { bundle } = await sealEvidenceBundle(
    source as unknown as Record<string, unknown>,
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  expect(root.textContent).toContain("does not match calibration-summary/v1");
  expect(root.textContent).not.toContain("0.75");
  expect(root.textContent).not.toContain("3 of 4");
});

it("renders only digests for undisclosed case acts without leaking transcripts", async () => {
  const bundle = (await fixture("week-bundle.json")) as {
    disclosures: Record<string, unknown>;
    records: Array<{
      capsule_id: string;
      model_attestation: {
        compute_attestation: {
          agent_input_digest: string;
          agent_output_digest: string;
        };
      };
    }>;
  };
  const selectedCase = (await buildEvidenceGraph(bundle)).reports[0]!.cases[0]!;
  expect(selectedCase.acts.length).toBeGreaterThan(0);
  const closed = { ...bundle, disclosures: { ...bundle.disclosures } };
  for (const act of selectedCase.acts) {
    const record = bundle.records.find(
      (record) => record.capsule_id === act.capsuleId,
    )!;
    delete closed.disclosures[act.capsuleId];
  }
  const closedCase = (await buildEvidenceGraph(closed)).reports[0]!.cases.find(
    (candidate) =>
      candidate.taskId === selectedCase.taskId &&
      candidate.trial === selectedCase.trial,
  )!;
  const root = document.createElement("main");
  await expect(renderEvidenceGraph(closed, root)).resolves.toBeUndefined();
  root.querySelector<HTMLElement>("[data-report-date]")!.click();
  const button = Array.from(
    root.querySelectorAll<HTMLElement>("[data-case-id]"),
  ).find((candidate) => candidate.dataset.caseId === closedCase.caseId);
  expect(button).toBeDefined();
  button!.click();
  const drawer = Array.from(root.querySelectorAll("h3")).find(
    (heading) => heading.textContent === `Case ${closedCase.caseId}`,
  )?.parentElement;
  expect(drawer).toBeDefined();
  expect(drawer!.querySelectorAll("pre")).toHaveLength(0);
  for (const act of selectedCase.acts) {
    expect(act.agentInput).toBeDefined();
    expect(act.agentOutput).toBeDefined();
    expect(root.textContent).not.toContain(JSON.stringify(act.agentInput));
    expect(root.textContent).not.toContain(JSON.stringify(act.agentOutput));
  }
  for (const act of selectedCase.acts) {
    expect(root.textContent).toContain(act.capsuleId);
    const record = bundle.records.find(
      (record) => record.capsule_id === act.capsuleId,
    )!;
    const digests = record.model_attestation.compute_attestation;
    expect(root.textContent).toContain(digests.agent_input_digest);
    expect(root.textContent).toContain(digests.agent_output_digest);
  }
});

/** Click every report tile and every case button, and open every fold (a
 * record entry builds its body when it opens), so any transcript the view
 * is willing to show has been drawn into the DOM. */
function drillEverywhere(root: HTMLElement): void {
  for (const tile of root.querySelectorAll<HTMLElement>("[data-report-date]")) {
    tile.click();
    for (const button of root.querySelectorAll<HTMLElement>("[data-case-id]"))
      button.click();
  }
  for (const fold of root.querySelectorAll("details")) openToggle(fold);
}

it("H1: a forged disclosure keyed by the payload digest is never rendered as the transcript", async () => {
  const bundle = (await fixture("week-bundle.json")) as {
    disclosures: Record<string, unknown>;
    records: Array<{
      capsule_id: string;
      model_attestation: {
        compute_attestation: { agent_output_digest: string };
      };
    }>;
  };
  const act = (await buildEvidenceGraph(bundle)).reports[0]!.cases[0]!.acts[0]!;
  const record = bundle.records.find(
    (candidate) => candidate.capsule_id === act.capsuleId,
  )!;
  const digest =
    record.model_attestation.compute_attestation.agent_output_digest;
  const tampered = {
    ...bundle,
    disclosures: {
      ...bundle.disclosures,
      [digest]: { agent_output: "tampered transcript" },
    },
  };
  const root = document.createElement("main");
  await renderEvidenceGraph(tampered, root);
  expect(root.querySelector('[data-verify="failed"]')).not.toBeNull();
  drillEverywhere(root);
  expect(root.textContent).not.toContain("tampered transcript");
});

it("H1: a capsule_id-keyed value that does not hash to the committed digest renders as withheld with the digest, never the text", async () => {
  const bundle = (await fixture("week-bundle.json")) as {
    disclosures: Record<string, Record<string, unknown>>;
    records: Array<{
      capsule_id: string;
      model_attestation: {
        compute_attestation: { agent_output_digest: string };
      };
    }>;
  };
  const act = (await buildEvidenceGraph(bundle)).reports[0]!.cases[0]!.acts[0]!;
  const record = bundle.records.find(
    (candidate) => candidate.capsule_id === act.capsuleId,
  )!;
  const digest =
    record.model_attestation.compute_attestation.agent_output_digest;
  const tampered = {
    ...bundle,
    disclosures: {
      ...bundle.disclosures,
      [record.capsule_id]: {
        ...bundle.disclosures[record.capsule_id],
        agent_output: "tampered transcript",
      },
    },
  };
  const root = document.createElement("main");
  await renderEvidenceGraph(tampered, root);
  expect(root.querySelector('[data-verify="failed"]')).not.toBeNull();
  drillEverywhere(root);
  expect(root.textContent).not.toContain("tampered transcript");
  // whatever the view drew for this act, it is the digest, not a payload.
  // (The verification page lists every supplied record's identity in its
  // coverage rows; that is not the act being drawn, so it is left out.)
  const drawn = root.cloneNode(true) as HTMLElement;
  drawn.querySelector('[data-page="verification"]')!.remove();
  const content = drawn.textContent ?? "";
  const shownDigest = Array.from(root.querySelectorAll("dd")).some(
    (cell) => cell.textContent === JSON.stringify(digest),
  );
  const shownAct = content.includes(record.capsule_id);
  expect(shownDigest).toBe(shownAct);
});

it("accepts a withheld disclosure as verified", async () => {
  const bundle = (await fixture("week-bundle.json")) as {
    disclosures: Record<string, unknown>;
    records: Array<{ capsule_id: string }>;
  };
  const withheld = { ...bundle, disclosures: { ...bundle.disclosures } };
  delete withheld.disclosures[bundle.records[0]!.capsule_id];
  const withheldRoot = document.createElement("main");
  await renderEvidenceGraph(withheld, withheldRoot);
  expect(
    withheldRoot.querySelector('[data-verify="incomplete"]'),
  ).not.toBeNull();
});

const CHECK_WITHOUT_PAGE =
  "To check this file without this page, open the checks above. A check that shows a command can be run with it; one that shows none has no command here yet.";

it("renders the verification page as the last page with the page ladder and a command to check it", async () => {
  const bundle = await fixture("week-bundle.json");
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);

  const page = root.querySelector<HTMLElement>('[data-page="verification"]');
  expect(page).not.toBeNull();
  expectVerificationLast(root, page!);
  expect(page!.textContent?.toLowerCase()).not.toContain("certificate");
  // v15 ends on no verify-independently line (#1210). With no host hint the section ends, outside every fold, on a
  // line that points into the checks and names no command (#532).
  expect(page!.textContent).not.toMatch(/verify independently/iu);
  const end = page!.querySelector("[data-technical-details]")!.lastElementChild;
  expect(end?.textContent).toBe(CHECK_WITHOUT_PAGE);
  // The neutral core names no capsulectl command (#532); a rung row that has a tool command shows it, which the closing line points to.
  expect(page!.textContent).not.toContain("capsulectl");
  expect(page!.textContent).toContain(
    "agent-action-capsule verify capsule.json",
  );
  const hinted = document.createElement("main");
  await renderEvidenceGraph(bundle, hinted, undefined, {
    verifierHint: "example-verifier",
  });
  expect(hinted.querySelector("[data-verifier-hint]")?.textContent).toBe(
    "example-verifier",
  );
  expect(hinted.textContent).not.toContain(CHECK_WITHOUT_PAGE);
  // A blank hint names no route.
  const blank = document.createElement("main");
  await renderEvidenceGraph(bundle, blank, undefined, { verifierHint: " " });
  expect(blank.textContent).toContain(CHECK_WITHOUT_PAGE);
  expect(page!.querySelectorAll("li[data-rung]")).toHaveLength(11);
  expect(page!.querySelector('[data-stamp-kind="none"]')?.textContent).toBe(
    "Countersigned: none",
  );
});

it("renders the hollow countersignature stamp when countersignatures[] is an empty array", async () => {
  const bundle = await derivedFixture(
    "week-bundle-empty-countersignatures.json",
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  const stamp = root.querySelector("[data-stamp-kind]");
  expect(stamp?.getAttribute("data-stamp-kind")).toBe("none");
  expect(stamp?.textContent).toBe("Countersigned: none");
});

it("renders the producer-key stamp as not independent", async () => {
  const bundle = await derivedFixture(
    "week-bundle-producer-countersigned.json",
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  const stamp = root.querySelector('[data-stamp-kind="not_independent"]');
  expect(stamp?.querySelector("span")?.textContent).toBe(
    "not independent: signed by a key that signs a record in this Bundle, or by one named as its producer's · recomputed 2026-09-10T00:00:00Z · not checked here",
  );
  expect(stamp?.textContent).toContain(
    "This signer's statement of what it recomputed:",
  );
});

it("renders the resolved stamp with the countersigner list's name and each check as the signer's statement", async () => {
  const bundle = await derivedFixture(
    "week-bundle-directory-countersigned.json",
  );
  const countersigners = (await fixture("countersigners.json")) as never;
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, countersigners);
  const stamp = root.querySelector<HTMLElement>('[data-stamp-kind="resolved"]');
  expect(stamp?.querySelector("span")?.textContent).toBe(
    "Countersigned by Example Countersigners Ltd · key not tied to any record key in this bundle · recomputed 2026-09-12T00:00:00Z · not checked here",
  );
  expect(stamp?.textContent).not.toMatch(/independent|anyone else/iu);
  expect(stamp?.textContent).toContain(
    "Example Countersigners Ltd's statement of what it recomputed:",
  );
  const rows = Array.from(
    stamp!.querySelectorAll("[data-check-result]"),
    (row) => row.textContent,
  );
  expect(rows).toEqual([
    "chain consistency: established",
    "range membership: failed",
    "key hygiene: not present",
  ]);
  // No logo, no total: results are listed per check and never combined.
  expect(stamp?.querySelector("img")).toBeNull();
  expect(stamp?.textContent).not.toMatch(/\d+ of \d+/u);
  expect(stamp?.querySelector("[data-countersign-receipt]")).toBeNull();
});

it("renders an unlisted signer's stamp when no countersigner list is passed", async () => {
  const bundle = await derivedFixture(
    "week-bundle-directory-countersigned.json",
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  const stamp = root.querySelector('[data-stamp-kind="unresolved_signer"]');
  expect(stamp?.querySelector("span")?.textContent).toBe(
    "Countersigned by an unlisted key · not tied to any record key in this bundle · recomputed 2026-09-12T00:00:00Z · not checked here",
  );
  expect(stamp?.textContent).not.toMatch(/independent|anyone else/iu);
});

it("chrome rule: a presentation/v1 VERIFIED badge renders in the header only, never near the checks", async () => {
  const bundle = await derivedFixture("week-bundle-presentation.json");
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);

  const header = root.querySelector<HTMLElement>(
    '[data-presentation="header"]',
  );
  expect(header).not.toBeNull();
  expect(root.firstElementChild).toBe(header);
  expect(header!.textContent).toContain("VERIFIED");
  const badgeSrc = header!.querySelector("img")!.src;
  expect(badgeSrc).toContain("data:image/png;base64,");

  const page = root.querySelector<HTMLElement>('[data-page="verification"]')!;
  expect(page.textContent).not.toContain("VERIFIED");
  expect(page.innerHTML).not.toContain(badgeSrc);
  const checksList = page.querySelector("ol")!;
  expect(checksList.textContent).not.toContain("VERIFIED");
  expect(checksList.querySelector("img")).toBeNull();
});

it("the header says the producer's name and the report title apart, never run together (#640)", async () => {
  const bundle = await derivedFixture("week-bundle-presentation.json");
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  const header = root.querySelector<HTMLElement>(
    '[data-presentation="header"]',
  )!;
  const name = header.querySelector(
    '[data-presentation-field="producer-display-name"]',
  );
  const title = header.querySelector('[data-presentation-field="title"]');
  // The fixture carries both; the separator sits between them and nowhere else.
  expect(name).not.toBeNull();
  expect(title).not.toBeNull();
  expect(name!.nextElementSibling!.textContent).toBe(" · ");
  expect(name!.nextElementSibling!.nextElementSibling).toBe(title);
});

it("renders a report/v1 bundle as generic rows, never the evaluation-graph view", async () => {
  const { bundle, ids } = await sealEvidenceBundle(
    (await fixture("report-rows-bundle.json")) as Record<string, unknown>,
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);

  const page = root.querySelector<HTMLElement>('[data-page="report-rows"]');
  expect(page).not.toBeNull();
  expect(root.querySelector("[data-report-date]")).toBeNull();

  const rowButtons = page!.querySelectorAll<HTMLElement>("[data-row-id]");
  expect(rowButtons).toHaveLength(3);
  const statusCells = page!.querySelectorAll<HTMLElement>("[data-row-status]");
  expect(Array.from(statusCells).map((cell) => cell.dataset.rowStatus)).toEqual(
    ["established", "not_checked", "not_present"],
  );

  // click through the established row to its cited, disclosed evidence
  const establishedButton = Array.from(rowButtons).find(
    (button) => button.dataset.rowId === "art-50",
  )!;
  establishedButton.click();
  expect(page!.textContent).toContain(ids["act-established"]);
  expect(page!.textContent).toContain("disclosed evidence for art-50");

  // click through the not_checked row: its citation is undisclosed, so the
  // capsule ID appears but never a fabricated payload -- only "withheld"
  const notCheckedButton = Array.from(rowButtons).find(
    (button) => button.dataset.rowId === "art-14",
  )!;
  notCheckedButton.click();
  expect(page!.textContent).toContain(
    "pack runtime did not evaluate this clause in the demo window",
  );
  expect(page!.textContent).toContain(ids["act-not-checked"]);
  expect(page!.textContent).toContain("withheld");

  // the not_present row cites nothing -- the honest shape, not hidden
  const notPresentButton = Array.from(rowButtons).find(
    (button) => button.dataset.rowId === "art-26-6",
  )!;
  notPresentButton.click();
  expect(page!.textContent).toContain(
    "The report cites no record for this row.",
  );

  const verificationPage = root.querySelector('[data-page="verification"]');
  expect(verificationPage).not.toBeNull();
  expectVerificationLast(root, verificationPage!);
});

it("renders referenced non-tau2 withheld acts by their committed digests", async () => {
  const bundle = (await fixture("week-bundle.json")) as {
    disclosures: Record<string, unknown>;
    records: Array<{
      capsule_id: string;
      action_id?: string;
      model_attestation: {
        compute_attestation: {
          agent_input_digest: string;
          agent_output_digest: string;
        };
      };
    }>;
  };
  const selected = (await buildEvidenceGraph(bundle)).reports[0]!.cases[0]!
    .acts[0]!;
  const record = bundle.records.find(
    (candidate) => candidate.capsule_id === selected.capsuleId,
  )!;
  record.action_id = "producer:action:42";
  const digests = record.model_attestation.compute_attestation;
  const closed = { ...bundle, disclosures: { ...bundle.disclosures } };
  delete closed.disclosures[record.capsule_id];
  // the edited record must be re-sealed (its report and the root follow) so
  // the bundle still verifies; its committed digests are carried unchanged
  const { bundle: resealed } = await sealEvidenceBundle(closed);
  const root = document.createElement("main");
  await renderEvidenceGraph(resealed, root);
  root.querySelector<HTMLElement>("[data-report-date]")!.click();
  root.querySelector<HTMLElement>("[data-case-id]")!.click();
  expect(root.textContent).toContain(digests.agent_input_digest);
  expect(root.textContent).toContain(digests.agent_output_digest);
});

// --- H2: verify before render -------------------------------------------

function tamperCheckpoint(bundle: unknown): unknown {
  const value = bundle as { checkpoint: { mmr_size: number } };
  return {
    ...value,
    checkpoint: {
      ...value.checkpoint,
      mmr_size: value.checkpoint.mmr_size + 1,
    },
  };
}

it("H2: an unverified evaluation bundle renders the banner, a refusal, and the verification page -- no tiles, cases, or payloads", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(
    tamperCheckpoint(await fixture("week-bundle.json")),
    root,
  );

  const banner = root.querySelector<HTMLElement>('[data-verify="failed"]');
  expect(banner).not.toBeNull();
  const refusal = root.querySelector<HTMLElement>(
    '[data-refusal="unverified-bundle"]',
  );
  expect(refusal).not.toBeNull();
  expect(root.querySelectorAll("[data-report-date]")).toHaveLength(0);
  expect(root.querySelectorAll("[data-case-id]")).toHaveLength(0);
  expect(root.querySelectorAll("[data-row-id]")).toHaveLength(0);
  expect(root.querySelectorAll("pre")).toHaveLength(0);
  expect(root.textContent).not.toContain("Daily reports");
  const page = root.querySelector<HTMLElement>('[data-page="verification"]');
  expect(page).not.toBeNull();
  expectVerificationLast(root, page!);
  expect(
    banner!.compareDocumentPosition(page!) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

it("H2: an unverified report/v1 bundle renders no rows", async () => {
  const { bundle } = await sealEvidenceBundle(
    (await fixture("report-rows-bundle.json")) as Record<string, unknown>,
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(tamperCheckpoint(bundle), root);
  expect(root.querySelector('[data-verify="failed"]')).not.toBeNull();
  expect(
    root.querySelector('[data-refusal="unverified-bundle"]'),
  ).not.toBeNull();
  expect(root.querySelector('[data-page="report-rows"]')).toBeNull();
  expect(root.querySelectorAll("[data-row-id]")).toHaveLength(0);
  expect(root.textContent).not.toContain("disclosed evidence for art-50");
});

it("H2: a forged disclosure fails verification, so the case rows it would have fed are never built", async () => {
  const bundle = (await fixture("week-bundle.json")) as {
    disclosures: Record<string, Record<string, unknown>>;
    records: Array<{ capsule_id: string }>;
  };
  const target = bundle.records[0]!.capsule_id;
  const tampered = {
    ...bundle,
    disclosures: {
      ...bundle.disclosures,
      [target]: {
        ...bundle.disclosures[target],
        agent_output: "tampered transcript",
      },
    },
  };
  const root = document.createElement("main");
  await renderEvidenceGraph(tampered, root);
  expect(root.querySelector('[data-verify="failed"]')).not.toBeNull();
  expect(root.querySelectorAll("[data-report-date]")).toHaveLength(0);
  expect(root.querySelectorAll("[data-case-id]")).toHaveLength(0);
  expect(root.textContent).not.toContain("tampered transcript");
});

it("H2: on a verified bundle the banner precedes every tile and the drill-down content", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(await fixture("week-bundle.json"), root);
  const banner = root.querySelector<HTMLElement>('[data-verify="incomplete"]')!;
  expect(root.querySelector("[data-refusal]")).toBeNull();
  const tiles = root.querySelectorAll<HTMLElement>("[data-report-date]");
  expect(tiles.length).toBeGreaterThan(0);
  for (const tile of tiles)
    expect(
      banner.compareDocumentPosition(tile) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  tiles[0]!.click();
  root.querySelector<HTMLElement>("[data-case-id]")!.click();
  const transcript = root.querySelector("pre")!;
  expect(
    banner.compareDocumentPosition(transcript) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

// --- day: tiles come from date -------------------------------------------

it("renders a tile for a report that carries date and no day", async () => {
  const { bundle } = await sealEvidenceBundle(
    (await fixture("report-date-only-bundle.json")) as Record<string, unknown>,
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  const tiles = root.querySelectorAll<HTMLElement>("[data-report-date]");
  expect(tiles).toHaveLength(1);
  expect(tiles[0]!.dataset.reportDate).toBe("2026-09-14");
  expect(tiles[0]!.textContent).toBe(
    "2026-09-14: met rate 1/1 · open this day's detail",
  );
  tiles[0]!.click();
  root.querySelector<HTMLElement>("[data-case-id]")!.click();
  expect(root.textContent).toContain("date-only report act");
});

it("renders every tile of the week when the report payloads carry only date", async () => {
  const week = (await fixture("week-bundle.json")) as {
    disclosures: Record<string, Record<string, unknown>>;
  };
  const dateOnly = {
    ...week,
    disclosures: Object.fromEntries(
      Object.entries(week.disclosures).map(([id, entry]) => {
        const input = entry.agent_input as Record<string, unknown> | undefined;
        if (input?.spec_version !== "evaluation-report/v1") return [id, entry];
        const { day: _day, ...rest } = input;
        return [id, { ...entry, agent_input: rest }];
      }),
    ),
  };
  const { bundle } = await sealEvidenceBundle(dateOnly);
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  expect(
    Array.from(
      root.querySelectorAll<HTMLElement>("[data-report-date]"),
      (tile) => tile.dataset.reportDate,
    ),
  ).toEqual(["2026-09-14", "2026-09-15", "2026-09-16"]);
});

// --- times as given: verbatim, marked when no zone is stated ----------------

it("prints a naive report timestamp verbatim with a timezone-not-stated marker, and a Z one without", async () => {
  const { bundle, ids } = await sealEvidenceBundle(
    (await fixture("report-mixed-tz-bundle.json")) as Record<string, unknown>,
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();

  const tiles = root.querySelectorAll<HTMLElement>("[data-report-date]");
  expect(tiles).toHaveLength(2);
  const [zulu, naive] = Array.from(tiles);
  expect(zulu!.dataset.reportDate).toBe("2026-08-26T03:00:00Z");
  expect(zulu!.textContent).toBe(
    "2026-08-26T03:00:00Z: met rate 0/1 · open this day's detail",
  );
  expect(zulu!.querySelector('[data-tz="stated"]')).not.toBeNull();
  expect(zulu!.querySelector("[data-tz-marker]")).toBeNull();

  expect(naive!.dataset.reportDate).toBe("2026-08-26T20:15:00.123456");
  expect(naive!.textContent).toBe(
    "2026-08-26T20:15:00.123456 (timezone not stated): met rate 1/1 · open this day's detail",
  );
  expect(naive!.querySelector('[data-tz="not-stated"]')).not.toBeNull();
  expect(naive!.querySelector("[data-tz-marker]")?.textContent).toBe(
    " (timezone not stated)",
  );
  // no assigned zone is ever printed on the naive time
  expect(naive!.textContent).not.toContain("Z");
  expect(naive!.textContent).not.toContain("UTC");

  naive!.click();
  const heading = Array.from(root.querySelectorAll("h2")).find((candidate) =>
    candidate.textContent?.startsWith("Cases for "),
  )!;
  expect(heading.textContent).toBe(
    "Cases for 2026-08-26T20:15:00.123456 (timezone not stated)",
  );
  expect(heading.querySelector('[data-tz="not-stated"]')).not.toBeNull();

  // the backfilled act: both times shown, labelled, each as written
  root.querySelector<HTMLElement>("[data-case-id]")!.click();
  const panel = Array.from(root.querySelectorAll("dl")).find((list) =>
    list.textContent?.includes(ids["act-naive"]!),
  )!;
  const rows = Object.fromEntries(
    Array.from(panel.querySelectorAll("dt"), (term) => [
      term.textContent,
      term.nextElementSibling as HTMLElement,
    ]),
  );
  expect(rows["provenance"]!.textContent).toBe(JSON.stringify("backfilled"));
  expect(rows["action time"]!.textContent).toBe(
    "2026-08-26T20:14:58.000001 (timezone not stated)",
  );
  expect(
    rows["action time"]!.querySelector('[data-tz="not-stated"]'),
  ).not.toBeNull();
  expect(rows["seal time"]!.textContent).toBe("2026-09-14T00:00:00Z");
  expect(rows["seal time"]!.querySelector('[data-tz="stated"]')).not.toBeNull();
});

it("says 'not stated' under 'action time' for a record with a seal time and no action time, never the seal time", async () => {
  const { bundle, ids } = await sealEvidenceBundle(
    (await fixture("report-mixed-tz-bundle.json")) as Record<string, unknown>,
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  root.querySelector<HTMLElement>("[data-report-date]")!.click(); // the Z tile
  root.querySelector<HTMLElement>("[data-case-id]")!.click();
  const panel = Array.from(root.querySelectorAll("dl")).find((list) =>
    list.textContent?.includes(ids["act-zulu"]!),
  )!;
  const rows = Object.fromEntries(
    Array.from(panel.querySelectorAll("dt"), (term) => [
      term.textContent,
      term.nextElementSibling as HTMLElement,
    ]),
  );
  expect(rows["provenance"]).toBeUndefined();
  expect(rows["action time"]!.textContent).toBe("not stated");
  expect(rows["action time"]!.dataset.time).toBe("not-stated");
  expect(rows["seal time"]!.textContent).toBe("2026-09-14T00:00:00Z");
  // the report tile, case header and every provenance panel: the seal time
  // appears exactly where it is labelled as such, nowhere as an action time
  const sealCells = Array.from(root.querySelectorAll("dd")).filter(
    (cell) => cell.textContent === "2026-09-14T00:00:00Z",
  );
  for (const cell of sealCells)
    expect(cell.previousElementSibling?.textContent).toBe("seal time");
});

// --- uncheckpointed records render with their own status ------------------

it("renders records that sit outside the checkpoint as uncheckpointed, one status per record, and counts them on the verification page", async () => {
  // 2 of 4 supplied records have no membership entry: the backfilled turn
  // and a turn appended after the last checkpoint. Root and the live turn
  // are bound to the range root.
  const { bundle, ids } = await sealEvidenceBundle(
    (await fixture("report-rows-uncheckpointed-bundle.json")) as Record<
      string,
      unknown
    >,
    { uncheckpointed: ["act-backfilled", "act-late"] },
  );
  const memberships = (
    bundle.completeness_certificate as { memberships: Record<string, unknown> }
  ).memberships;
  expect(Object.keys(memberships).sort()).toEqual(
    [ids.root, ids["act-live"]].sort(),
  );
  expect((bundle.records as unknown[]).length).toBe(4);

  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);

  // the rows still render (what is proven, is proven): records that claim no
  // log position are the one INVALID a page still shows, as incomplete
  // (agent-action-capsule#913, #1406)
  const banner = root.querySelector<HTMLElement>("[data-verify]")!;
  expect(banner.dataset.verify).toBe("incomplete");
  expect(banner.dataset.verdict).toBe("incomplete");
  expect(banner.dataset.uncheckpointed).toBe("2");
  expect(root.querySelector("[data-banner-detail]")!.textContent).toMatch(
    /^2 of 4 records are sealed, not yet checkpointed \(bound to no log position\)\./u,
  );
  expect(root.querySelector("[data-refusal]")).toBeNull();

  // every row rendered; none dropped
  const page = root.querySelector<HTMLElement>('[data-page="report-rows"]')!;
  expect(page.querySelectorAll("[data-row-id]")).toHaveLength(3);

  // each cited record carries ITS OWN seal status in its provenance panel.
  // The checkpoint here is not signed, so a record under it reads "not
  // checked", never "checkpointed", though the bundle fails too (#1407)
  const panelFor = (capsuleId: string): HTMLElement =>
    Array.from(page.querySelectorAll("dl")).find((list) =>
      list.textContent?.includes(capsuleId),
    )!;
  const sealOf = async (rowId: string, capsuleId: string): Promise<string> => {
    Array.from(page.querySelectorAll<HTMLElement>("[data-row-id]"))
      .find((button) => button.dataset.rowId === rowId)!
      .click();
    // The relabel of a panel a click builds runs just after it.
    await new Promise((done) => setTimeout(done, 0));
    // exactly two panels: the root's and the clicked row's one citation
    expect(page.querySelectorAll("[data-seal]")).toHaveLength(2);
    return panelFor(capsuleId).querySelector<HTMLElement>("[data-seal]")!
      .dataset.seal!;
  };
  expect(
    panelFor(ids.root!).querySelector<HTMLElement>("[data-seal]")!.dataset.seal,
  ).toBe("not_checked");
  expect(await sealOf("grounded-live", ids["act-live"]!)).toBe("not_checked");
  expect(page.textContent).toContain("evidence from a checkpointed turn");
  expect(page.textContent).toContain("action timenot stated");
  expect(await sealOf("grounded-backfilled", ids["act-backfilled"]!)).toBe(
    "uncheckpointed",
  );
  expect(page.textContent).toContain("evidence from a backfilled turn");
  expect(page.textContent).toContain(
    "2026-08-26T05:34:57.860343 (timezone not stated)",
  );
  expect(await sealOf("grounded-late", ids["act-late"]!)).toBe(
    "uncheckpointed",
  );
  expect(page.textContent).toContain("evidence from a late turn");

  // the verification page: the count in words, and one row per record
  const verification = root.querySelector<HTMLElement>(
    '[data-page="verification"]',
  )!;
  const count = verification.querySelector<HTMLElement>(
    '[data-coverage="uncheckpointed"]',
  )!;
  expect(count.dataset.count).toBe("2");
  expect(count.textContent).toBe(
    "Sealed, not yet checkpointed: 2 of 4 records supplied",
  );
  const rows = verification.querySelectorAll<HTMLElement>(
    '[data-records="coverage"] > li',
  );
  expect(rows).toHaveLength((bundle.records as unknown[]).length);
  const statuses = Object.fromEntries(
    Array.from(rows, (row) => [
      row.dataset.capsuleId,
      row.querySelector<HTMLElement>("[data-record-status]")!.dataset
        .recordStatus,
    ]),
  );
  expect(statuses).toEqual({
    // Under the unsigned checkpoint (#1407).
    [ids.root!]: "checkpoint_not_checked",
    [ids["act-live"]!]: "checkpoint_not_checked",
    [ids["act-backfilled"]!]: "uncheckpointed",
    [ids["act-late"]!]: "uncheckpointed",
  });
  expect(
    Array.from(rows).filter((row) =>
      row.querySelector('[data-record-status="uncheckpointed"]'),
    ),
  ).toHaveLength(2);
  expect(verification.textContent).toContain(
    "Sealed, not yet checkpointed: 2 of 4",
  );

  // no receipt: the checkpoint witnesses only itself, said in those words
  expect(
    verification.querySelector<HTMLElement>('[data-witness="self"]')
      ?.textContent,
  ).toBe("self-witnessed: no transparency-service receipt");
});

it("#693: a page the banner calls failed keeps the old layout with its check lists, not Technical details", async () => {
  // A producer signature that does not verify: the records still show, and the banner reads failed.
  const vectors = (await fixture("aac-vectors/bundle/strict/vectors.json")) as {
    cases: { id: string; bundle: Record<string, unknown> }[];
  };
  const bundle = structuredClone(
    vectors.cases.find((c) => c.id === "pos-signed-whole-log")!.bundle,
  );
  const first = (bundle.records as { signature: string }[])[0]!;
  first.signature =
    first.signature.slice(0, -2) +
    (first.signature.endsWith("00") ? "01" : "00");
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  expect(root.querySelector<HTMLElement>("[data-verify]")!.dataset.verify).toBe(
    "failed",
  );
  expect(root.querySelector("[data-technical-details]")).toBeNull();
  expect(root.querySelector('ul[data-checks="failed"] > li')).not.toBeNull();
});

it("summarizes checkpoint coverage by status, with the full per-record list behind a collapsed details", async () => {
  // Same 4-record fixture as above (2 checkpointed, 2 uncheckpointed) --
  // this test only checks the summary/collapse shape a real 500+-record
  // book's verification page needs, not the per-status math again.
  const { bundle } = await sealEvidenceBundle(
    (await fixture("report-rows-uncheckpointed-bundle.json")) as Record<
      string,
      unknown
    >,
    { uncheckpointed: ["act-backfilled", "act-late"] },
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  const verification = root.querySelector<HTMLElement>(
    '[data-page="verification"]',
  )!;

  expect(
    verification.querySelector<HTMLElement>('[data-coverage="uncheckpointed"]')!
      .dataset.count,
  ).toBe("2");

  // the full list is still there, every record present; it is a titled section,
  // not a toggle of its own (a toggle inside the folded card is as deep as the
  // page may nest, #548)
  const details = verification.querySelector<HTMLElement>(
    '[data-records="coverage-detail"]',
  )!;
  expect(details.tagName).toBe("SECTION");
  expect(details.closest("details")?.hasAttribute("open")).toBe(false);
  expect(
    details.querySelectorAll('[data-records="coverage"] > li'),
  ).toHaveLength(4);
});

it("still fails the bundle for any membership finding other than an unbound record", async () => {
  const { bundle } = await sealEvidenceBundle(
    (await fixture("report-rows-uncheckpointed-bundle.json")) as Record<
      string,
      unknown
    >,
    { uncheckpointed: ["act-backfilled"] },
  );
  // corrupt the live turn's inclusion proof: now one record is unbound AND
  // one is bound by a proof that does not verify
  const certificate = bundle.completeness_certificate as {
    memberships: Record<
      string,
      { inclusion_proof: { witness: string[]; leaf_index: number } }
    >;
  };
  const [id, member] = Object.entries(certificate.memberships)[1]!;
  certificate.memberships[id] = {
    ...member,
    inclusion_proof: {
      ...member.inclusion_proof,
      witness: member.inclusion_proof.witness.map(() => "00".repeat(32)),
    },
  };
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  expect(root.querySelector('[data-verify="failed"]')).not.toBeNull();
  expect(
    root.querySelector('[data-refusal="unverified-bundle"]'),
  ).not.toBeNull();
  expect(root.querySelectorAll("[data-row-id]")).toHaveLength(0);
});

// --- coverage on the failure path: a rejected entry is never "uncheckpointed",
// --- and nothing is "checkpointed" until the verifier established coverage --

type MembershipEntry = { log_coordinates: { log_id: string } };
type Sealed = Record<string, unknown> & {
  completeness_certificate: { memberships: Record<string, MembershipEntry> };
};

async function uncheckpointedFixture(
  uncheckpointed: readonly string[],
): Promise<{ bundle: Sealed; ids: Readonly<Record<string, string>> }> {
  const { bundle, ids } = await sealEvidenceBundle(
    (await fixture("report-rows-uncheckpointed-bundle.json")) as Record<
      string,
      unknown
    >,
    { uncheckpointed },
  );
  return { bundle: bundle as Sealed, ids };
}

const coverageStatuses = (
  root: HTMLElement,
): Record<string, string | undefined> =>
  Object.fromEntries(
    Array.from(
      root.querySelectorAll<HTMLElement>('[data-records="coverage"] > li'),
      (row) => [
        row.dataset.capsuleId,
        row.querySelector<HTMLElement>("[data-record-status]")!.dataset
          .recordStatus,
      ],
    ),
  );

it("lists a record whose supplied membership entry was rejected as membership invalid, never uncheckpointed, and keeps it out of the uncheckpointed count", async () => {
  const { bundle, ids } = await uncheckpointedFixture(["act-late"]);
  // the live turn's entry is supplied but names another log: the verifier
  // rejects the coordinates before it binds the record, so it also emits
  // the unbound finding for the same id
  bundle.completeness_certificate.memberships[
    ids["act-live"]!
  ]!.log_coordinates.log_id = "some-other-log";
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);

  const banner = root.querySelector<HTMLElement>("[data-verify]")!;
  expect(banner.dataset.verify).toBe("failed");
  expect(banner.dataset.uncheckpointed).toBe("1");
  expect(
    root.querySelector('[data-refusal="unverified-bundle"]'),
  ).not.toBeNull();
  expect(root.querySelectorAll("[data-row-id]")).toHaveLength(0);

  const verification = root.querySelector<HTMLElement>(
    '[data-page="verification"]',
  )!;
  const live = verification.querySelector<HTMLElement>(
    `[data-records="coverage"] > li[data-capsule-id="${ids["act-live"]}"] [data-record-status]`,
  )!;
  expect(live.dataset.recordStatus).toBe("membership_invalid");
  expect(live.textContent).toBe("membership invalid");
  expect(live.className).toBe("seal-membership_invalid");
  expect(coverageStatuses(verification)).toEqual({
    [ids.root!]: "unverified",
    [ids["act-live"]!]: "membership_invalid",
    [ids["act-backfilled"]!]: "unverified",
    [ids["act-late"]!]: "uncheckpointed",
  });
  expect(
    verification.querySelectorAll('[data-record-status="uncheckpointed"]'),
  ).toHaveLength(1);
  // the count line is not "N records uncheckpointed of M supplied": the
  // claim failed on more than clean unbound records (the rejected entry,
  // and the log position it left unaccounted for)
  expect(
    verification.querySelector('[data-coverage="uncheckpointed"]'),
  ).toBeNull();
  const line = verification.querySelector<HTMLElement>(
    '[data-coverage="not-established"]',
  )!;
  expect(line.textContent).toBe(
    "coverage not established: membership_coordinates_invalid, membership_record_missing",
  );
  expect(line.dataset.claim).toBe("not_established");
});

it("marks no record checkpointed when the certificate carries no memberships object at all", async () => {
  const { bundle } = await uncheckpointedFixture([]);
  delete (bundle.completeness_certificate as Record<string, unknown>)
    .memberships;
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);

  expect(root.querySelector('[data-verify="failed"]')).not.toBeNull();
  const verification = root.querySelector<HTMLElement>(
    '[data-page="verification"]',
  )!;
  const line = verification.querySelector<HTMLElement>(
    '[data-coverage="not-established"]',
  )!;
  expect(line.textContent).toBe("coverage not established: memberships_absent");
  expect(verification.textContent).not.toContain(
    "Sealed, not yet checkpointed: ",
  );
  const statuses = coverageStatuses(verification);
  expect(Object.keys(statuses)).toHaveLength(4);
  expect(Object.values(statuses)).toEqual(Array(4).fill("unverified"));
  expect(
    verification.querySelector('[data-record-status="checkpointed"]'),
  ).toBeNull();
  expect(
    verification.querySelector<HTMLElement>(
      '[data-record-status="unverified"]',
    )!.textContent,
  ).toBe("membership unverified");
});

it("omits the coverage counts when there is no checkpoint to stand under, and still says coverage was not established", async () => {
  const { bundle } = await uncheckpointedFixture([]);
  delete bundle.checkpoint;
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);

  const banner = root.querySelector<HTMLElement>("[data-verify]")!;
  expect(banner.dataset.verify).toBe("failed");
  expect(banner.dataset.verify).not.toBe("verified");
  const verification = root.querySelector<HTMLElement>(
    '[data-page="verification"]',
  )!;
  expect(verification.textContent).toContain("Checkpoint coverage");
  const line = verification.querySelector<HTMLElement>(
    '[data-coverage="not-established"]',
  )!;
  expect(line.textContent).toBe(
    "coverage not established: completeness_evidence_absent",
  );
  expect(line.dataset.claim).toBe("withheld");
  // The records list is still drawn (by design here: it is where every link
  // to a record lands), with no counts by status and no record read as
  // checkpointed.
  expect(
    verification.querySelector('[data-records="coverage-summary"]'),
  ).toBeNull();
  expect(
    verification.querySelectorAll('[data-records="coverage"] > li'),
  ).toHaveLength((bundle.records as unknown[]).length);
  expect(
    verification.querySelector('[data-record-status="checkpointed"]'),
  ).toBeNull();
  expect(
    verification.querySelector('[data-coverage="uncheckpointed"]'),
  ).toBeNull();
  expect(verification.textContent).not.toContain(
    "Sealed, not yet checkpointed: ",
  );
});

it("a bundle of a log in the mmr-profile-01 leaf format reads as one of an older log does, and only under the leaf it names", async () => {
  const source = (await fixture("report-mixed-tz-bundle.json")) as Record<
    string,
    unknown
  >;
  const draw = async (
    bundle: Record<string, unknown>,
  ): Promise<HTMLElement> => {
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root);
    return root;
  };
  const older = (await sealEvidenceBundle(source)).bundle;
  const newer = (
    await sealEvidenceBundle(source, { leafFormat: "mmr-profile-01" })
  ).bundle;
  const banner = (root: HTMLElement): string =>
    root.querySelector<HTMLElement>("[data-banner-detail]")!.textContent!;
  const page = await draw(newer);
  expect(banner(page)).toBe(banner(await draw(older)));
  expect(page.querySelectorAll("[data-report-date]")).toHaveLength(2);

  const unnamed = structuredClone(newer) as {
    completeness_certificate: Record<string, unknown>;
  };
  delete unnamed.completeness_certificate.leaf;
  const refused = await draw(unnamed);
  expect(banner(refused)).toContain("range_proof_invalid");
  expect(refused.querySelectorAll("[data-report-date]")).toHaveLength(0);
});

it("evaluation graph: an uncheckpointed act shows its own status and its checkpointed neighbour keeps its coordinates", async () => {
  const { bundle, ids } = await sealEvidenceBundle(
    (await fixture("report-mixed-tz-bundle.json")) as Record<string, unknown>,
    { uncheckpointed: ["act-naive"] },
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  expect(
    root.querySelector<HTMLElement>("[data-banner-detail]")!.textContent,
  ).toMatch(
    /^1 of 5 records is sealed, not yet checkpointed \(bound to no log position\)\./u,
  );
  expect(root.querySelectorAll("[data-report-date]")).toHaveLength(2);
  const panelFor = (capsuleId: string): HTMLElement =>
    Array.from(root.querySelectorAll("dl")).find((list) =>
      list.textContent?.includes(capsuleId),
    )!;
  const [zulu, naive] = Array.from(
    root.querySelectorAll<HTMLElement>("[data-report-date]"),
  );
  zulu!.click();
  root.querySelector<HTMLElement>("[data-case-id]")!.click();
  const live = panelFor(ids["act-zulu"]!);
  expect(live.querySelector<HTMLElement>("[data-seal]")!.dataset.seal).toBe(
    "checkpointed",
  );
  expect(live.textContent).toContain("sequence");
  naive!.click();
  root.querySelector<HTMLElement>("[data-case-id]")!.click();
  const backfilled = panelFor(ids["act-naive"]!);
  expect(
    backfilled.querySelector<HTMLElement>("[data-seal]")!.dataset.seal,
  ).toBe("uncheckpointed");
  expect(backfilled.textContent).toContain("Sealed, not yet checkpointed");
  expect(backfilled.textContent).not.toContain("sequence");
  // the neighbour's coordinates never leak into the uncheckpointed panel
  expect(backfilled.textContent).not.toContain(ids["act-zulu"]!);
});

// ---------------------------------------------------------------------------
// The report page's own explanations (capsule-viewer #756-#762).

function openRecords(root: HTMLElement): void {
  for (const d of root.querySelectorAll<HTMLDetailsElement>(
    "details.cv-record",
  )) {
    d.open = true;
    d.dispatchEvent(new Event("toggle"));
  }
}

async function sealedRows(): Promise<{
  root: HTMLElement;
  ids: Record<string, string>;
}> {
  const { bundle, ids } = await sealEvidenceBundle(
    (await fixture("report-rows-bundle.json")) as Record<string, unknown>,
  );
  const root = document.createElement("main");
  document.body.replaceChildren(root);
  await renderEvidenceGraph(bundle, root);
  return { root, ids };
}

it("#756: the page says who checked and when, and each identifier what it identifies", async () => {
  const { root } = await sealedRows();
  const by = root.querySelector<HTMLElement>("[data-checked-by]")!;
  expect(by.dataset.checkedBy).toBe("time");
  // The verifier and its version (#756): the build this page ran.
  expect(by.textContent).toContain(
    `verifier @action-state-group/agent-action-capsule ${VIEWER_BUILD.verifierVersion}`,
  );
  expect(by.textContent).toMatch(
    /The checks ran on [A-Z][a-z]{2} \d{1,2}, \d{4}, \d\d:\d\d UTC\.$/u,
  );
  // Beside each record's anatomy, where v15 does not explain them (#693).
  for (const d of root.querySelectorAll<HTMLDetailsElement>(
    "details.cv-record",
  )) {
    d.open = true;
    d.dispatchEvent(new Event("toggle"));
  }
  const dl = root.querySelector("[data-file-identifiers]")!;
  const digest = [...dl.querySelectorAll("dt")].find(
    (dt) => dt.textContent === "bundle digest",
  )!.nextElementSibling!;
  expect(digest.firstChild!.textContent).toMatch(/^[0-9a-f]{64}$/u);
  expect(digest.querySelector("[data-hint]")?.textContent).toContain(
    "SHA-256 fingerprint",
  );
  for (const hint of [
    "hash.checkpoint-root",
    "hash.checkpoint-size",
    "hash.capsule-id",
  ])
    expect(root.querySelector(`[data-hint="${hint}"]`)).not.toBeNull();
  // No identifier on the report page is printed as a JSON string.
  const page = root.querySelector('[data-page="report-rows"]')!;
  expect(page.textContent).not.toMatch(/"[0-9a-f]{64}"/u);
});

it("#756: a page drawn from a supplied verified context with no time omits the time, never the render time", async () => {
  const { bundle } = await sealEvidenceBundle(
    (await fixture("report-rows-bundle.json")) as Record<string, unknown>,
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(await buildVerifiedBundleContext(bundle), root);
  const by = root.querySelector<HTMLElement>("[data-checked-by]")!;
  expect(by.dataset.checkedBy).toBe("no-time");
  expect(by.textContent).toContain("The time of the check is not stated.");
  const at = new Date("2026-11-30T08:00:00Z");
  const timed = document.createElement("main");
  await renderEvidenceGraph(
    await buildVerifiedBundleContext(bundle),
    timed,
    undefined,
    { trust: { checkedAt: at } },
  );
  expect(timed.querySelector("[data-checked-by]")!.textContent).toContain(
    "The checks ran on Nov 30, 2026, 08:00 UTC.",
  );
  // A shared copy says it in named UTC, the same text in every zone (D1, #1630).
  const zone = process.env["TZ"];
  try {
    // A page that runs no script cannot know the reader's zone either.
    for (const [tz, options] of [
      ["UTC", { trust: { checkedAt: at, copy: "shared" as const } }],
      ["Asia/Tokyo", { trust: { checkedAt: at, copy: "shared" as const } }],
      ["Asia/Tokyo", { noScript: true, trust: { checkedAt: at } }],
    ] as const) {
      process.env["TZ"] = tz;
      const shared = document.createElement("main");
      await renderEvidenceGraph(
        await buildVerifiedBundleContext(bundle),
        shared,
        undefined,
        options,
      );
      expect(shared.querySelector("[data-checked-by]")!.textContent).toContain(
        "The checks ran on Nov 30, 2026, 08:00 UTC.",
      );
    }
  } finally {
    if (zone === undefined) delete process.env["TZ"];
    else process.env["TZ"] = zone;
  }
});

it("#757: by the headline, the checks' scope, what passed means, and what the file does not carry", async () => {
  const { root } = await sealedRows();
  const scope = root.querySelector<HTMLElement>("[data-report-scope]")!;
  // Right under the banner, before the module's content.
  expect(
    scope.compareDocumentPosition(root.querySelector(".cv-shell-bar")!),
  ).toBe(Node.DOCUMENT_POSITION_PRECEDING);
  expect(
    scope.compareDocumentPosition(root.querySelector('[data-region="L1"]')!),
  ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  expect(scope.querySelector('[data-scope="checks"]')?.textContent).toBe(
    "These checks cover the records' integrity and their place in the log only. No rule result follows from them.",
  );
  const missing = [
    ...scope.querySelectorAll<HTMLElement>("li[data-not-shown]"),
  ].map((li) => li.dataset.notShown);
  // The sealed fixture: no witness receipt, no countersignature, no producer signature.
  expect(missing).toEqual([
    "witness.none",
    "countersign.none",
    "signature.unchecked",
  ]);
  expect(scope.textContent).not.toMatch(/nobody|no one/iu);
});

it("#757: a one-line count of the row statuses, in the order they first appear", async () => {
  const { root } = await sealedRows();
  expect(root.querySelector("[data-row-counts]")?.textContent).toBe(
    "3 rows: 1 established, 1 not checked, 1 not present",
  );
  const row = (status: string) => ({
    rowId: status,
    label: status,
    status,
    citations: [],
  });
  expect(reportRowCountLine([row("context")])).toBe("1 row: 1 context");
  expect(reportRowCountLine([])).toBe("This report has no rows.");
});

it("#757: a page that did not verify carries no scope note and no record content", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(await fixture("report-rows-bundle.json"), root);
  expect(root.querySelector("[data-report-scope]")).toBeNull();
  expect(root.querySelector("[data-checked-by]")).toBeNull();
  expect(root.querySelector('[data-records="not-shown"]')).not.toBeNull();
});

it("#758: range and membership under an unauthenticated checkpoint never read as passed", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(await fixture("week-bundle.json"), root);
  const rung = root.querySelector<HTMLElement>(
    '[data-technical-details] li[data-rung="5"]',
  )!;
  expect(rung.dataset.rungStatus).not.toContain("PASS");
  expect(rung.textContent).toContain("checkpoint is not authenticated");
  expect(
    [...rung.querySelectorAll<HTMLElement>("[data-checkpoint=unanchored]")].map(
      (p) => p.dataset.ranHere,
    ),
  ).toEqual(["range", "membership"]);
});

it("#759: a row's detail opens directly under the row clicked, names its records or says none, and closes again", async () => {
  const { root, ids } = await sealedRows();
  const button = (id: string) =>
    root.querySelector<HTMLButtonElement>(`[data-row-id="${id}"]`)!;
  button("art-50").click();
  const detail = () => root.querySelector<HTMLElement>("tr[data-row-detail]");
  expect(detail()!.previousElementSibling).toBe(button("art-50").closest("tr"));
  expect(button("art-50").getAttribute("aria-expanded")).toBe("true");
  const judged = detail()!.querySelector<HTMLElement>("[data-judged-on]")!;
  expect(judged.textContent).toContain(ids["act-established"]);
  expect(judged.querySelector("a")!.getAttribute("href")).toBe(
    `#record-${ids["act-established"]}`,
  );
  // Another row moves the detail under it.
  button("art-26-6").click();
  expect(root.querySelectorAll("tr[data-row-detail]")).toHaveLength(1);
  expect(detail()!.previousElementSibling).toBe(
    button("art-26-6").closest("tr"),
  );
  expect(button("art-50").getAttribute("aria-expanded")).toBe("false");
  expect(detail()!.querySelector("[data-judged-on]")!.textContent).toBe(
    "The report cites no record for this row.",
  );
  button("art-26-6").click();
  expect(detail()).toBeNull();
});

it("#760: the page says which status set gives the rule's outcome, in Sherlock2's words, and heads the column with whose status it is", async () => {
  const { root } = await sealedRows();
  const legend = root.querySelector('[data-legend="statuses"]')!;
  expect(
    [...legend.querySelectorAll<HTMLElement>("li")].map(
      (li) => li.dataset.legend,
    ),
  ).toEqual(["rows", "not-checked", "checks", "ladder"]);
  expect(legend.textContent).toContain(
    "Of the three kinds of status on this page, it is the only one that says whether a requirement was met.",
  );
  expect(
    [...root.querySelectorAll('[data-page="report-rows"] th')].map(
      (th) => th.textContent,
    ),
  ).toEqual(["Requirement", "Status (as the report states it)"]);
});

it("#761: per-axis results are a labelled table, counts are words, met rate is defined, and days open under the day", async () => {
  const root = document.createElement("main");
  document.body.replaceChildren(root);
  await renderEvidenceGraph(await fixture("week-bundle.json"), root);
  const L1 = root.querySelector('[data-region="L1"]')!;
  expect(L1.textContent).not.toMatch(/[{}]/u);
  const axes = [...root.querySelectorAll<HTMLElement>("tr[data-axis]")];
  expect(axes.map((row) => row.dataset.axis).sort()).toEqual([
    "grounded_communication",
    "policy_compliance",
    "task_resolution",
  ]);
  const grounded = axes.find(
    (row) => row.dataset.axis === "grounded_communication",
  )!;
  expect([...grounded.children].map((cell) => cell.textContent)).toEqual([
    "grounded communication",
    "6",
    "3",
    "0",
    "0",
    "6/9",
  ]);
  expect(root.querySelector("[data-counts]")?.textContent).toBe(
    "3 daily reports, 9 cases.",
  );
  expect(root.querySelector('[data-note="axes.rate.unstated"]')).not.toBeNull();
  expect(root.querySelector('[data-met-rate="defined"]')?.textContent).toMatch(
    /^Met rate: /u,
  );
  const tiles = [
    ...root.querySelectorAll<HTMLButtonElement>("[data-report-date]"),
  ];
  tiles[1]!.click();
  const detail = root.querySelector<HTMLElement>("[data-day-detail]")!;
  expect(detail.previousElementSibling).toBe(tiles[1]);
  expect(tiles[1]!.dataset.judge).toBe("tau2-airline-eval");
  expect(detail.querySelector('[data-judged-by="day"]')?.textContent).toBe(
    "Judged by tau2-airline-eval.",
  );
  expect(root.querySelector('[data-judged-by="1"]')?.textContent).toBe(
    "Judged by tau2-airline-eval.",
  );
  // A case opens directly under its own button.
  const caseButton = detail.querySelector<HTMLButtonElement>("[data-case-id]")!;
  caseButton.click();
  expect(caseButton.nextElementSibling).toBe(
    detail.querySelector("[data-case-detail]"),
  );
});

it("#761: per_axis is read defensively: nothing invented for a missing or malformed block or count", () => {
  expect(axisCounts(undefined)).toEqual([]);
  expect(axisCounts("x")).toEqual([]);
  expect(axisCounts([1, 2])).toEqual([]);
  expect(
    axisCounts({ a: { pass: 2, unjudgeable: 1 }, b: "nope", c: { pass: -1 } }),
  ).toEqual([{ axis: "a", pass: 2, unjudgeable: 1 }, { axis: "c" }]);
});

it("#762: a bundle with no aggregate lists its records (action, time, status) and links each to its entry", async () => {
  const { bundle, ids } = await sealEvidenceBundle({
    root: "only",
    records: [
      {
        capsule_id: "only",
        action_type: "fyi",
        action_id: "order-1",
        timestamp: "2026-11-29T12:00:00Z",
      },
    ],
  });
  const root = document.createElement("main");
  document.body.replaceChildren(root);
  await renderEvidenceGraph(bundle, root);
  // The list stands for itself (#4106): no sentence about a summary the file does not have.
  expect(root.textContent).not.toContain("no aggregate view");
  const item = root.querySelector<HTMLElement>(
    '[data-records="listed"] li[data-capsule-id]',
  )!;
  expect(item.dataset.capsuleId).toBe(ids["only"]);
  expect(item.textContent).toContain("fyi · order-1");
  expect(item.textContent).toContain("2026-11-29T12:00:00Z");
  // The fixture's checkpoint is unsigned (#1398); unchecked-checkpoint.test.ts has the signed one.
  expect(item.querySelector("[data-seal]")?.textContent).toBe(
    "checkpoint not checked here",
  );
  const href = item.querySelector("a")!.getAttribute("href")!;
  expect(root.querySelector(href)).not.toBeNull();
});

it("the report page's additions stay off a contract report page", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(await fixture("compliance-bundle.json"), root);
  for (const mark of [
    "[data-report-scope]",
    "[data-checked-by]",
    "[data-check-what]",
    "[data-hint]",
    "[data-report-page-css]",
    '[data-checks="unanchored"]',
  ])
    expect(root.querySelector(mark), mark).toBeNull();
});

it("#757: a checkpoint witnessed through a parent log and verified here is not listed as unwitnessed; one not verified is", async () => {
  const vectors = JSON.parse(
    await readFile(
      resolve(
        process.cwd(),
        "test",
        "testdata",
        "aac-parent-log-witness",
        "vectors.json",
      ),
      "utf8",
    ),
  ) as {
    witness_directory: unknown;
    cases: { id: string; bundle: unknown }[];
  };
  const notShown = async (id: string, directory: boolean) => {
    const bundle = vectors.cases.find((c) => c.id === id)!.bundle;
    const root = document.createElement("main");
    await renderEvidenceGraph(
      await buildVerifiedBundleContext(bundle, {
        ...(directory ? { witnessDirectory: vectors.witness_directory } : {}),
      }),
      root,
    );
    return [
      ...root.querySelectorAll<HTMLElement>(
        "[data-report-scope] li[data-not-shown]",
      ),
    ].map((li) => li.dataset.notShown);
  };
  for (const id of ["pos-witnessed-whole", "pos-witnessed-part"])
    expect(
      (await notShown(id, true)).filter((k) => k!.startsWith("witness")),
      id,
    ).toEqual([]);
  expect(
    (await notShown("pos-no-directory", false)).filter((k) =>
      k!.startsWith("witness"),
    ),
  ).toEqual(["witness.unchecked"]);
});

it("#756: the checkpoint size is shown as tree nodes and the log entries they hold, which differ", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(await fixture("week-bundle.json"), root);
  openRecords(root);
  const size = [...root.querySelectorAll("[data-file-identifiers] > dt")].find(
    (dt) => dt.textContent === "checkpoint size",
  )!.nextElementSibling!;
  // AAC's checkpointSize is the MMR size: 321 nodes hold the 162 records.
  expect(size.firstChild!.textContent).toBe("321 tree nodes (162 log entries)");
  expect(size.querySelector("[data-hint]")!.textContent).toContain(
    "counted in tree nodes, and the number of entries the log held then",
  );
});

it("#756: an MMR size gives its leaf count, and a size no MMR has gives none", () => {
  // n leaves make 2n - popcount(n) nodes.
  for (const n of [0, 1, 2, 3, 4, 5, 7, 8, 162, 1000])
    expect(mmrLeafCount(2 * n - n.toString(2).replaceAll("0", "").length)).toBe(
      n,
    );
  for (const size of [2, 5, 6, 9, -1, 1.5])
    expect(mmrLeafCount(size)).toBeUndefined();
});

it("#761: the summary's own disclosed notes are shown as written", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(await fixture("week-bundle.json"), root);
  const notes = root.querySelector<HTMLElement>("[data-summary-notes]");
  expect(notes).not.toBeNull();
  expect(notes!.querySelectorAll("li").length).toBe(
    Number(notes!.dataset.summaryNotes),
  );
});

it("#756: a one-entry checkpoint reads in the singular", async () => {
  const { bundle } = await sealEvidenceBundle({
    root: "only",
    records: [{ capsule_id: "only", action_type: "fyi", action_id: "a" }],
  });
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  openRecords(root);
  const size = [...root.querySelectorAll("[data-file-identifiers] > dt")].find(
    (dt) => dt.textContent === "checkpoint size",
  )!.nextElementSibling!;
  expect(size.firstChild!.textContent).toBe("1 tree node (1 log entry)");
});

it("at closure_depth 0 the closure check is under not checked, not under checked on this page (#2502)", async () => {
  const vectors = (await fixture("aac-vectors/bundle/strict/vectors.json")) as {
    cases: { id: string; bundle: Record<string, unknown> }[];
  };
  const bundle = structuredClone(
    vectors.cases.find((c) => c.id === "pos-signed-whole-log")!.bundle,
  ) as { completeness: Record<string, unknown> };
  bundle.completeness["closure_depth"] = 0;
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  const lists = (which: string): string =>
    root.querySelector(`[data-checks="${which}"]`)?.textContent ?? "";
  expect(lists("page")).not.toMatch(/every record the root cites/iu);
  expect(lists("not-checked")).toMatch(/every record the root cites/iu);
  // The banner counts it as one more check not run.
  expect(root.textContent).toContain("8 passed · 0 failed · 3 not checked");
  // Counted once: the numbered check's not-run, not also as an "other check not run here".
  expect(root.textContent).not.toContain("other check");
});

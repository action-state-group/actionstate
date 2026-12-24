// @vitest-environment jsdom
// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import * as panes from "../src/panes.js";

const tip = (key: string) => ({ key, text: `about ${key}` });
const HOSTILE = `<img src=x onerror=alert(1)> "quoted" & more`;

function draw(tree: panes.PaneNode | readonly panes.PaneNode[]): HTMLElement {
  const host = document.createElement("div");
  for (const node of Array.isArray(tree) ? tree : [tree as panes.PaneNode])
    host.append(panes.paneToDom(node, document));
  return host;
}

const slots = (host: HTMLElement) =>
  [...host.querySelectorAll("[data-slot]")].map((s) =>
    s.getAttribute("data-slot"),
  );

describe("pane modules", () => {
  it("draws a verdict line with its count and the host's control", () => {
    const host = draw(
      panes.verdictLine({
        direction: "delivered",
        text: "a referee ruled",
        againstReader: true,
        count: "2 verdicts in all",
      }),
    );
    expect(host.textContent).toBe("a referee ruled2 verdicts in all");
    expect(host.querySelector("p")?.getAttribute("data-tone")).toBe("bad");
    expect(slots(host)).toEqual(["open-verdict"]);
  });

  it("draws witnesses, and nothing when there is nothing to say", () => {
    expect(panes.witnessList({ heading: "W", rows: [] })).toBeNull();
    const host = draw(
      panes.witnessList({
        heading: "Witnesses",
        rows: [
          {
            name: "n",
            url: "https://w.example",
            status: "held",
            tone: "good",
            detail: "why",
            key: "a key",
          },
        ],
        note: "restart",
        problems: ["bad key"],
      })!,
    );
    expect(host.textContent).toBe("Witnessesnheldwhy· a keyrestartbad key");
    expect(host.querySelector("[title]")?.getAttribute("title")).toBe(
      "https://w.example",
    );
  });

  it("draws an agreement with each tip, and leaves out what is absent", () => {
    const host = draw(
      panes.agreementLine({
        label: "agreement",
        coverageKey: "over_cap",
        coverage: null,
        finding: { text: "not accepted", tip: tip("f") },
        side: { text: "as the requester", tip: tip("s") },
        count: "request 2 of 5",
        overCap: "over the cap",
        spend: { text: "1 of 2", source: "agent said", tip: tip("cap") },
      }),
    );
    expect(host.textContent).toBe(
      "not acceptedas the requesterrequest 2 of 5over the cap1 of 2agent said",
    );
    expect(host.querySelector('[role="alert"]')?.textContent).toBe(
      "over the cap",
    );
    expect(
      [...host.querySelectorAll("[data-tip-key]")].map((e) =>
        e.getAttribute("data-tip-key"),
      ),
    ).toEqual(["f", "s", "cap"]);
  });

  it("draws the payer's, the provider's and the recorded payment lines", () => {
    const badge = (text: string) => ({ text, tone: "good", tip: tip(text) });
    const payer = draw(
      panes.paymentLine({
        label: "payment",
        stateKey: "settled",
        chip: badge("paid"),
        state: badge("settled"),
        providerBook: { text: "not seen", tip: tip("p") },
        walletPaid: "3 msat",
        finalAmount: null,
        depositKept: "kept",
        termsNote: null,
      }),
    );
    expect(payer.textContent).toBe("paidsettlednot seen3 msatkept");
    const provider = draw(
      panes.providerPaymentLine({
        label: "payment as provider",
        stateKey: "settled",
        served: badge("served"),
        state: badge("received"),
        whoPaid: "paid by x",
        delivered: "12 tokens",
        termsNote: "two terms",
      }),
    );
    expect(provider.textContent).toBe(
      "servedreceivedpaid by x12 tokenstwo terms",
    );
    expect(
      panes.paymentRecords({ label: "r", heading: "h", records: [] }),
    ).toBeNull();
    const records = draw(
      panes.paymentRecords({
        label: "payment records",
        heading: "Payment records",
        records: [
          {
            phase: "final_accounted",
            source: { text: "wallet", tip: tip("src") },
            amount: "3100 msat",
            payment: { text: "payment abc", hash: "abcdef" },
            walletNote: "note",
            referenceNote: "ref",
          },
        ],
      })!,
    );
    expect(records.textContent).toBe(
      "Payment recordsfinal_accountedwallet3100 msatpayment abcnoteref",
    );
    expect(records.querySelector("[title]")?.getAttribute("title")).toBe(
      "abcdef",
    );
  });

  it("draws a split's stages and hand-offs, and a stage node's own row", () => {
    expect(
      draw(panes.stageStrip({ view: "stage", headline: "you ran a stage" }))
        .textContent,
    ).toBe("you ran a stage");
    const host = draw(
      panes.stageStrip({
        view: "requester",
        label: "Split stages",
        headline: "you asked",
        cellsSource: "per coordinator:",
        cells: [
          { state: "ok", text: "a 0-1", words: null, tip: tip("ok") },
          {
            state: "not_received",
            text: "b 2-3",
            words: "gone",
            tip: tip("n"),
          },
        ],
        handoffsLabel: "hand-offs:",
        handoffs: [{ state: "gap", text: "a→b gap", tip: tip("gap") }],
        terminalState: "completed",
        terminalText: ["request: ", "completed"],
      }),
    );
    expect(host.textContent).toBe(
      "you askedper coordinator:a 0-1· b 2-3 gonehand-offs:a→b gap·request: completed",
    );
    expect(slots(host)).toEqual(["cells-info", "handoffs-info"]);
    expect(
      host.querySelector('[data-part="stage-terminal"]')?.childNodes,
    ).toHaveLength(2);
  });

  it("draws a verdict record in each state", () => {
    const loading = draw(
      panes.verdictRecord({ state: "loading", text: "Loading" }),
    );
    expect(loading.textContent).toBe("Loading");
    const gone = draw(
      panes.verdictRecord({ state: "unavailable", text: "gone" }),
    );
    expect(gone.querySelector('[role="status"]')?.textContent).toBe("gone");
    const record = draw(
      panes.verdictRecord({
        state: "record",
        verdict: "V",
        margin: { text: "M", lowered: true },
        signature: "S",
        signedBy: "by k",
        answers: null,
        refereeAnswer: "own",
      }),
    );
    expect(record.textContent).toBe("VMSby kown");
    expect(record.querySelector('[role="note"]')?.textContent).toBe("M");
  });

  it("says a report status once", () => {
    const input = {
      heading: "Reports",
      headingId: "h",
      status: "no report yet",
      note: "no report yet",
      unavailable: "needs an agent",
    };
    expect(draw(panes.reportStatus(input)).textContent).toBe(
      "Reportsno report yetneeds an agent",
    );
    expect(
      draw(panes.reportStatus({ ...input, note: "saved" })).textContent,
    ).toBe("Reportsno report yetsavedneeds an agent");
  });

  it("draws money totals and cap notices, and nothing without either", () => {
    expect(
      panes.moneyTotals({ totals: [], unlisted: "x", notices: [] }),
    ).toBeNull();
    const host = draw(
      panes.moneyTotals({
        totals: [
          { label: "Paid today", amount: "3 msat", also: [" · ", "0 sats"] },
        ],
        unlisted: "Includes 1 msat",
        notices: ["over"],
      })!,
    );
    expect(
      host.querySelector('[data-part="money-also"]')?.childNodes,
    ).toHaveLength(2);
    expect(host.textContent).toBe(
      "Paid today: 3 msat · 0 satsIncludes 1 msatover",
    );
  });

  it("draws attack cards with a slot for every host control", () => {
    const host = draw(
      panes.attackCards({
        label: "attacks",
        cards: [
          {
            id: "swap",
            tone: "bad",
            title: "Swapped",
            badge: "Caught",
            badgeNote: "why",
            summary: "sum",
            factsHeading: "Would show up as",
            facts: [
              { label: "L", value: "1", tip: "t", note: "n", records: 2 },
            ],
            hasAction: true,
          },
        ],
      }),
    );
    expect(host.textContent).toBe("SwappedCaughtsumWould show up asL1n");
    expect(slots(host)).toEqual([
      "badge-info:swap",
      "fact-info:swap:0",
      "records:swap:0",
      "action:swap",
    ]);
  });

  it("draws a peer's facts and adds no score", () => {
    const host = draw(
      panes.peerFactRows({
        facts: [
          {
            title: "Left out",
            badge: { text: "Not checked", tone: "muted" },
            detail: "d",
          },
        ],
        ids: "Ids they use: not checked",
        footnote: "routing",
      }),
    );
    expect(host.textContent).toBe(
      "Left outNot checkeddIds they use: not checkedrouting",
    );
    expect(slots(host)).toEqual(["action:0"]);
  });

  it("draws the receipt's state line", () => {
    const host = draw(
      panes.receiptState({
        label: { case: "no_record", text: "Receipt: no record" },
        lines: [{ case: null, text: "why" }],
      }),
    );
    expect(host.textContent).toBe("Receipt: no recordwhy");
    expect(panes.receiptState({ label: null, lines: [] })).toEqual([]);
  });

  const bracket: panes.BracketInput = {
    label: "Twin comparison x",
    testId: "twin-bracket-x",
    swapCaught: false,
    title: "Same request, two machines",
    pairId: "x",
    fullPairId: "x-full",
    time: { machine: "2026-09-14T00:00:00Z", text: "Sep 14" },
    badge: { text: "not adjudicated", tone: "muted" },
    sentence: "s",
    machines: [
      {
        label: "Machine A",
        id: "a",
        fullId: null,
        facts: "f",
        pill: { text: "p", tone: "good" },
      },
    ],
    referee: { label: "Referee", asked: false, text: "No ruling yet." },
    compare: { state: "pending", text: "pending", tip: tip("pending") },
    parameters: "temp 0",
    pairSentence: "marked",
    footnote: null,
  };

  it("draws the both-sides bracket, asked or not", () => {
    const host = draw(panes.twinBracket(bracket));
    expect(host.textContent).toBe(
      "Same request, two machines · x · Sep 14not adjudicatedsMachine AafpRefereeNo ruling yet.pendingtemp 0marked",
    );
    expect(slots(host)).toContain("rows");
    expect(slots(host)).not.toContain("signature");
    const asked = draw(
      panes.twinBracket({
        ...bracket,
        swapCaught: true,
        referee: {
          label: "Referee",
          asked: true,
          id: "r",
          fullId: "r-full",
          reran: "Re-ran the request.",
          verdict: { label: "Verdict ", id: ["abc", "…"] },
          hasRecord: true,
        },
      }),
    );
    expect(asked.textContent).toContain("Re-ran the request. Verdict abc");
    expect(slots(asked)).toContain("signature");
    expect(
      asked.querySelector('[data-part="bracket-verdict-id"]')?.childNodes,
    ).toHaveLength(2);
    expect(
      asked.querySelector("[data-swap-caught]")?.getAttribute("data-part"),
    ).toBe("bracket");
  });

  it("keeps the pieces and the wrappers a host draws apart", () => {
    const stage = panes.paymentRecords({
      label: "l",
      heading: "h",
      records: [
        {
          phase: "p",
          source: { text: "s", tip: tip("s") },
          amount: null,
          payment: { text: ["payment ", "abc"], hash: "abc" },
          walletNote: null,
          referenceNote: null,
        },
      ],
    })!;
    expect(
      draw(stage).querySelector('[data-part="payment-hash"]')?.childNodes,
    ).toHaveLength(2);

    const asked = draw(
      panes.twinBracket({
        ...bracket,
        time: { machine: null, text: "—" },
        badge: { text: "not adjudicated", tone: "muted", explained: true },
        referee: {
          label: "Referee",
          asked: true,
          id: "r",
          fullId: null,
          reran: "Re-ran the request.",
          verdict: { missing: "Verdict id not recorded." },
          hasRecord: false,
        },
      }),
    );
    expect(asked.querySelector("time")?.hasAttribute("datetime")).toBe(false);
    expect(
      [...asked.querySelector('[data-part="badge-group"]')!.children].map((e) =>
        e.getAttribute("data-part"),
      ),
    ).toEqual(["badge", "slot"]);
    expect(asked.textContent).toContain(
      "Re-ran the request. Verdict id not recorded.",
    );
    expect(asked.querySelector('[data-part="bracket-verdict-id"]')).toBeNull();

    const caught = draw(
      panes.twinBracket({
        ...bracket,
        badge: { text: "Swap caught", tone: "bad", dot: true },
      }),
    );
    expect(caught.querySelector("[data-dot]")?.textContent).toBe("Swap caught");
    expect(caught.querySelector('[data-part="badge-group"]')).toBeNull();
  });

  it("keeps record text as text, in the DOM and in HTML", () => {
    const tree = panes.verdictLine({
      direction: "issued",
      text: HOSTILE,
      againstReader: false,
    });
    expect(draw(tree).querySelector("img")).toBeNull();
    const host = document.createElement("div");
    host.innerHTML = panes.paneToHtml(tree);
    expect(host.querySelector("img")).toBeNull();
    expect(host.textContent).toBe(HOSTILE);
  });
});

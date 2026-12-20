// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

import { expect, it } from "vitest";
import {
  caseAddress,
  caseCard,
  caseParts,
  deferBody,
  exactText,
  fillPendingBodies,
  foldCase,
  judgedOf,
  judgeNote,
  levelToggle,
  listsCases,
  nestingProblems,
  openCasesIn,
  openToggle,
  revealCase,
  renderChat,
  ruleWord,
} from "../src/report-levels.js";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import { ladderWords } from "./helpers/ladder-pack.js";

const W = DEFAULT_WORDS.lines;
const L = ladderWords();

it("a toggle is level-tagged and builds its body only when first opened", () => {
  let builds = 0;
  const toggle = levelToggle(1, "Show the 3 conversations", () => {
    builds += 1;
    return document.createElement("div");
  });
  expect(toggle.dataset.level).toBe("1");
  expect(builds).toBe(0);
  openToggle(toggle);
  openToggle(toggle);
  expect(builds).toBe(1);
  expect(
    levelToggle(2, "Proofs", () => document.createElement("p"), {
      eager: true,
    }).querySelector("p"),
  ).not.toBeNull();
});

it("the conversation reads as a chat: who spoke, and each tool called with its arguments", () => {
  const chat = renderChat(
    {
      state: "verified",
      transcriptRecordId: "tx",
      caseRecordId: "case",
      inputDigest: "d".repeat(64),
      turns: [
        { role: "user", content: "cancel my trip", toolCalls: [] },
        {
          role: "assistant",
          content: "looking it up",
          toolCalls: [
            { name: "get_user_details", arguments: '{"user_id":"u1"}' },
          ],
        },
        {
          role: "tool",
          content: '{"user_id":"u1","flights":[]}',
          toolCalls: [],
        },
      ],
    },
    "case",
    W,
  );
  const turns = [...chat.querySelectorAll<HTMLElement>("li.turn")];
  expect(turns.map((t) => t.querySelector(".who")!.textContent)).toEqual([
    "User",
    "Agent",
    "Tool result",
  ]);
  const call = chat.querySelector<HTMLElement>(
    '[data-tool-call="get_user_details"]',
  )!;
  // the arguments as the model hands them over, never claimed verbatim
  expect(call.textContent).toBe('called get_user_details {"user_id":"u1"}');
  expect(call.querySelector("code")!.dataset.exact).toBe("as-modelled");
  expect(chat.textContent).toContain(
    "Tool arguments are shown as the report model hands them over, re-serialised",
  );
  // a JSON tool result is indented for reading, the words unchanged
  expect(turns[2]!.querySelector("pre")!.textContent).toBe(
    JSON.stringify({ user_id: "u1", flights: [] }, null, 2),
  );
  expect(chat.textContent).toContain("3 messages, 1 tool call.");
});

it("a transcript read from the case the claims cite (the reports withheld) is drawn, and never called the conversation the judge read", () => {
  const chat = renderChat(
    {
      state: "cited",
      transcriptRecordId: "case",
      caseRecordId: "case",
      inputDigest: "d".repeat(64),
      turns: [{ role: "user", content: "cancel my trip", toolCalls: [] }],
    },
    "case",
    W,
  );
  expect(chat.dataset.transcript).toBe("cited");
  expect(chat.querySelectorAll("li.turn")).toHaveLength(1);
  expect(chat.textContent).toContain(
    "The judge's reports are withheld, so which conversation the judge read is not shown.",
  );
  expect(chat.textContent).not.toContain(
    "the conversation the judge read, checked",
  );
  expect(chat.textContent).not.toContain(
    "The exact conversation the judge read",
  );
});

it("a missing or refused transcript says so in plain words and points to the case record under Proofs", () => {
  // The case record's digest is not printed here: it is in the report's Proofs (#594, V5).
  // The note gives no reason: the viewer cannot tell whether the case record's
  // contents are missing, hold no conversation, or are not tied (#962).
  const absent = renderChat({ state: "absent" }, "abc", W).textContent!;
  expect(absent).toBe(
    "This report has no transcript for this conversation. Its conversation record is listed under Proofs.",
  );
  expect(absent).not.toContain("abc");
  // With no case record stated, the note says the reports do not say which record holds it.
  expect(renderChat({ state: "absent" }, undefined, W).textContent).toBe(
    "The conversation is not in this bundle, and the reports do not say which record holds it.",
  );
  expect(
    renderChat({ state: "mismatch", reason: "it does not check" }, "abc", W)
      .textContent,
  ).toContain("not shown: it does not check");
});

it("result words: plain in the default pack; the grade ladder is a pack, inconclusive only when a judge ran", () => {
  expect(ruleWord("met", "yes", W).word).toBe("met");
  expect(ruleWord("not_applicable", "yes", W).word).toBe("not applicable");
  expect(ruleWord("not_evaluable", "yes", W).word).toBe("could not decide");
  expect(ruleWord("met", "yes", L).word).toBe("established");
  expect(ruleWord("not_met", "yes", L).word).toBe("failed");
  expect(ruleWord("not_applicable", "yes", L).word).toBe("not present");
  expect(ruleWord("not_evaluable", "yes", L).word).toBe("inconclusive");
  expect(ruleWord("not_evaluable", "no", L).word).toBe("not checked");
});

it("judged: a withheld report reads 'withheld', a report in the bundle that cannot be read is never called withheld, and neither says 'not checked'", () => {
  expect(judgedOf("disclosed", "f".repeat(64))).toBe("yes");
  expect(judgedOf("disclosed", undefined)).toBe("no");
  expect(judgedOf("withheld", undefined)).toBe("withheld");
  for (const state of ["mismatch", "unreadable", "invalid"] as const) {
    expect(judgedOf(state, undefined)).toBe("unknown");
    const word = ruleWord("not_evaluable", judgedOf(state, undefined), L);
    expect(word.word).toBe("could not decide (report not available)");
    expect(word.word).not.toContain("withheld");
  }
  const withheld = ruleWord(
    "not_evaluable",
    judgedOf("withheld", undefined),
    L,
  );
  expect(withheld.word).toBe("could not decide (report withheld)");
  expect(withheld.word).not.toBe("not checked");
});

it("a failed or unsupported claim reads the same on both word sets, never 'not checked'", () => {
  for (const words of [W, L]) {
    expect(ruleWord("failed", "yes", words)).toEqual({
      word: "failed verification",
      tone: "ne",
    });
    expect(ruleWord("unsupported", "unknown", words)).toEqual({
      word: "evidence missing",
      tone: "ne",
    });
  }
});

it("tool results are shown exactly as sealed: indented only when that changes nothing but whitespace", () => {
  // a number JSON cannot hold exactly: JSON.parse would print 12345678901234567000
  expect(exactText('{"id":12345678901234567890}')).toEqual({
    text: '{"id":12345678901234567890}',
    indented: false,
  });
  // duplicate keys: parsing would drop the first
  expect(exactText('{"a":1,"a":2}')).toEqual({
    text: '{"a":1,"a":2}',
    indented: false,
  });
  // an escape written another way, or a number written another way
  expect(exactText('{"a":"\\u0041"}').indented).toBe(false);
  expect(exactText('{"n":1.0}').indented).toBe(false);
  // a whitespace-only difference indents; whitespace inside strings is kept
  expect(exactText('{ "a" : [1, 2], "b": "x  y" }')).toEqual({
    text: JSON.stringify({ a: [1, 2], b: "x  y" }, null, 2),
    indented: true,
  });
  expect(exactText("not json")).toEqual({ text: "not json", indented: false });
  const chat = renderChat(
    {
      state: "verified",
      turns: [
        {
          role: "tool",
          content: '{"id":12345678901234567890,"id":1}',
          toolCalls: [],
        },
      ],
    },
    "case",
    W,
  );
  const pre = chat.querySelector<HTMLElement>("li.turn pre")!;
  expect(pre.textContent).toBe('{"id":12345678901234567890,"id":1}');
  expect(pre.dataset.exact).toBe("verbatim");
});

it("a role named like an object property is shown as written, never looked up on the prototype", () => {
  const chat = renderChat(
    {
      state: "verified",
      turns: [
        { role: "constructor", content: "x", toolCalls: [] },
        { role: "toString", content: "y", toolCalls: [] },
      ],
    },
    "case",
    W,
  );
  expect([...chat.querySelectorAll(".who")].map((w) => w.textContent)).toEqual([
    "constructor",
    "toString",
  ]);
});

function foldCard(id: string, builds: string[]): HTMLDetailsElement {
  const card = caseCard("conv");
  card.dataset.case = id;
  const head = document.createElement("div");
  head.className = "conv-h";
  head.append(`case ${id}`);
  foldCase(card, head, () => {
    builds.push(id);
    const claim = document.createElement("p");
    claim.dataset.claimRef = `${id}::rule`;
    return claim;
  });
  return card;
}

function cardList(
  ids: readonly string[],
  builds: string[],
): HTMLDetailsElement {
  const toggle = levelToggle(1, "Show the conversations", () => {
    const list = document.createElement("div");
    list.append(...ids.map((id) => foldCard(id, builds)));
    return list;
  });
  listsCases(toggle, ids);
  return toggle;
}

const cardsIn = (root: ParentNode): HTMLDetailsElement[] => [
  ...root.querySelectorAll<HTMLDetailsElement>("details[data-case-card]"),
];

it("a case's card is the level-2 toggle: closed when its list opens, its body built when it opens, its address inside it", () => {
  const builds: string[] = [];
  const list = cardList(["a", "b"], builds);
  document.body.append(list);
  try {
    openToggle(list);
    const cards = cardsIn(list);
    expect(cards.map((c) => [c.dataset.level, c.open])).toEqual([
      ["2", false],
      ["2", false],
    ]);
    expect(builds).toEqual([]);
    // The summary is the header line, the toggle's glyph first.
    const summary = cards[0]!.querySelector(":scope > summary")!;
    expect(summary.className).toBe("conv-h");
    expect(summary.firstElementChild!.className).toBe("tg");
    // The case's address is in the card's body, so a link lands inside it.
    const target = document.getElementById(caseAddress("a"))!;
    expect(target.dataset.caseSlot).toBe("");
    expect(target.parentElement).toBe(cards[0]);
    openToggle(cards[1]!);
    expect(builds).toEqual(["b"]);
    expect(nestingProblems(list)).toEqual([]);
  } finally {
    list.remove();
  }
});

it("a list of exactly one card opens that card", () => {
  const builds: string[] = [];
  const list = cardList(["solo"], builds);
  openToggle(list);
  expect(cardsIn(list).map((c) => c.open)).toEqual([true]);
  expect(builds).toEqual(["solo"]);
});

it("revealCase opens the card that holds a case's address and the list around it", () => {
  const builds: string[] = [];
  const list = cardList(["a", "b"], builds);
  document.body.append(list);
  try {
    revealCase(document, "b");
    const [a, b] = cardsIn(list);
    expect(list.open).toBe(true);
    expect(b!.open).toBe(true);
    expect(a!.open).toBe(false);
    expect(builds).toEqual(["b"]);
  } finally {
    list.remove();
  }
});

it("openCasesIn opens every card of the toggle's own body that holds one of the cases, before any other copy", () => {
  const builds: string[] = [];
  // An earlier list holds a copy of case b, already open on the page.
  const other = cardList(["b", "x"], builds);
  // The row: a table row whose toggle builds its body into a sibling detail row.
  const table = document.createElement("table");
  const row = document.createElement("tr");
  const detail = document.createElement("tr");
  const cell = document.createElement("td");
  detail.append(cell);
  const toggle = document.createElement("details");
  toggle.className = "lv lv1";
  toggle.dataset.level = "1";
  toggle.append(document.createElement("summary"));
  row.append(document.createElement("td"));
  row.firstElementChild!.append(toggle);
  table.append(row, detail);
  deferBody(
    toggle,
    () => {
      const list = document.createElement("div");
      list.append(...["a", "b", "c"].map((id) => foldCard(id, builds)));
      return list;
    },
    false,
    cell,
  );
  document.body.append(other, table);
  try {
    openToggle(other);
    const opened = openCasesIn(toggle, ["a", "b", "a"]);
    expect(opened.map((c) => c.dataset.case)).toEqual(["a", "b"]);
    expect(opened.every((c) => cell.contains(c) && c.open)).toBe(true);
    // The row's third card holds none of the claims: it stays closed.
    expect(cardsIn(cell).map((c) => c.open)).toEqual([true, true, false]);
    // The other list's copy of b is not the one opened.
    expect(cardsIn(other).map((c) => c.open)).toEqual([false, false]);
  } finally {
    other.remove();
    table.remove();
  }
});

it("printing opens every card inside an open list, never one in a closed list, and restores each card's state after", () => {
  const builds: string[] = [];
  const open = cardList(["a", "b", "c"], builds);
  const closed = cardList(["d", "e"], builds);
  // A list in a sibling detail row whose toggle is open, and one whose toggle is closed.
  const rows = (shown: boolean): [HTMLElement, HTMLElement] => {
    const table = document.createElement("table");
    const row = document.createElement("tr");
    const detail = document.createElement("tr");
    const cell = document.createElement("td");
    detail.append(cell);
    const toggle = document.createElement("details");
    toggle.className = "lv lv1";
    toggle.dataset.level = "1";
    toggle.append(document.createElement("summary"));
    row.append(toggle);
    table.append(row, detail);
    deferBody(
      toggle,
      () => {
        const list = document.createElement("div");
        list.append(
          ...(shown ? ["f", "g"] : ["h", "i"]).map((id) =>
            foldCard(id, builds),
          ),
        );
        return list;
      },
      true,
      cell,
    );
    toggle.open = shown;
    return [table, cell];
  };
  const [shownTable, shownCell] = rows(true);
  const [hiddenTable, hiddenCell] = rows(false);
  document.body.append(open, closed, shownTable, hiddenTable);
  try {
    openToggle(open);
    fillPendingBodies(document.body);
    // The reader opened b.
    const [a, b, c] = cardsIn(open);
    openToggle(b!);
    window.dispatchEvent(new Event("beforeprint"));
    expect([a, b, c].map((x) => x!.open)).toEqual([true, true, true]);
    expect(cardsIn(shownCell).map((x) => x.open)).toEqual([true, true]);
    expect(cardsIn(closed).map((x) => x.open)).toEqual([false, false]);
    expect(cardsIn(hiddenCell).map((x) => x.open)).toEqual([false, false]);
    // The bodies of the cards opened for the print are built.
    expect(builds).toEqual(expect.arrayContaining(["a", "c", "f", "g"]));
    window.dispatchEvent(new Event("afterprint"));
    expect([a, b, c].map((x) => x!.open)).toEqual([false, true, false]);
    expect(cardsIn(shownCell).map((x) => x.open)).toEqual([false, false]);
  } finally {
    for (const node of [open, closed, shownTable, hiddenTable]) node.remove();
  }
});

it("case labels name the task and trial, with the agent model beside them", () => {
  expect(
    caseParts("tau2:airline:claude-3-7-sonnet-20250219:task-13:trial-2", W),
  ).toEqual({
    label: "Conversation 13, trial 2",
    model: "claude-3-7-sonnet-20250219",
  });
  expect(caseParts("tau2:airline:task-20:trial-0", W)).toEqual({
    label: "Conversation 20",
  });
  expect(caseParts("something-else", W)).toEqual({ label: "something-else" });
});

it("the judge's synthesized rationale reads as how sure it was; any other note is shown as sealed", () => {
  expect(
    judgeNote(
      "jev choice: not_met (probabilities={'met': 0.22, 'not_met': 0.78, 'not_evaluable': 0.0}, confidence=0.67). No free-text reasoning.",
      "not_met",
      W,
    ),
  ).toBe("The judge gave this verdict a probability of 78%.");
  expect(
    judgeNote(
      "first assistant turn is the runner's greeting",
      "not_evaluable",
      W,
    ),
  ).toBe("first assistant turn is the runner's greeting");
  // an exponent is not a probability: never "a probability of 120%"
  const exponent = "jev choice: met (probabilities={'met': 1.2e2}).";
  expect(judgeNote(exponent, "met", W)).toBe(exponent);
  // the verdict is looked up as the parse's own key, never on the prototype
  const plain = "jev choice: met (probabilities={'met': 0.5}).";
  expect(judgeNote(plain, "constructor", W)).toBe(plain);
});

// What a held order's answer entry says, by who recorded the answer (#2645, Sherlock's words).
// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { editedDealPage, read } from "./helpers/receipt-deal-v1-pages.js";

const answers = async (order: Record<string, unknown>) => {
  document.body.innerHTML = "";
  const page = await editedDealPage(
    {
      name: "money-direction/sale-buyer",
      bundle: () => read("money-direction", "sale-buyer.bundle.json"),
      report: () => read("money-direction", "sale-buyer.verify.json"),
    },
    () => {},
    undefined,
    {
      held_orders: [
        {
          at: "2026-12-30T12:00:00Z",
          result: "pause",
          reasons: ["Check the item: desk lamp"],
          ...order,
        },
      ],
    },
  );
  return [...page.querySelectorAll('[data-held="answer"]')].map(
    (e) => e.textContent,
  );
};
const yes = { choice: "proceed", label: "Pay $60" };
const byCard = { choice: "hold", label: "Hold", by: "agent_card" };
const recorded =
  "Your agent recorded your answer: Hold. The record doesn't hold your own words.";

describe("a held order's answer", () => {
  it("is the agent's record, never 'You chose', without the person's words", async () => {
    expect(await answers({ answer: byCard })).toEqual([recorded]);
  });

  it("shows both kinds in order", async () => {
    expect(await answers({ earlier_answers: [yes], answer: byCard })).toEqual([
      "You chose Pay $60",
      recorded,
    ]);
  });

  it("says so where there is none", async () => {
    expect(await answers({ answer: null })).toEqual(["No answer recorded"]);
  });
});

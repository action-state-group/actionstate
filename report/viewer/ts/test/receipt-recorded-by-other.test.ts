// What a page heads a payment with when only the other side recorded it (#4458).
// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import {
  editedDealPage,
  read,
  type Obj,
} from "./helpers/receipt-deal-v1-pages.js";

const DIR = "money-direction";
// The payment as the only term: the state that headed a seller's page "Payment recorded as received".
const paymentOnly = (model: Obj) => {
  model["rows"] = (model["rows"] as Obj[]).filter(
    (r) => r["id"] === "paid_as_agreed",
  );
};
const headline = (el: HTMLElement) =>
  el.querySelector("[data-headline]")!.textContent;

// A payment only the other side recorded is said as their record (#4458, Sherlock's words).
describe("a payment only the other side recorded", () => {
  const ownBook = (s: Obj) => (s["book"] as Obj)["value"] === "holder";
  const legOf = (s: Obj) => (s["leg"] as Obj | null)?.["value"] as Obj;
  const sale = (side: string, edit: (steps: Obj[]) => Obj[]) =>
    editedDealPage(
      {
        name: `${DIR}/sale-${side}`,
        bundle: () => read(DIR, `sale-${side}.bundle.json`),
        report: () => read(DIR, `sale-${side}.verify.json`),
      },
      (model) => {
        paymentOnly(model);
        model["sealed_steps"] = edit(model["sealed_steps"] as Obj[]);
      },
    );
  const without = (steps: Obj[]) =>
    steps.filter((s) => !(s["leg"] && ownBook(s)));
  const failed = (steps: Obj[]) => {
    for (const s of steps)
      if (s["leg"] && ownBook(s)) legOf(s)["status"] = "failed";
    return steps;
  };
  const note = (el: HTMLElement) =>
    el.querySelector("[data-recorded-by-other]")?.textContent;

  it.each([
    [
      "seller",
      "The buyer recorded paying $40.00",
      "You haven't recorded receiving it.",
      "You recorded it as failed.",
    ],
    [
      "buyer",
      "The seller recorded receiving $40.00",
      "You haven't recorded paying it.",
      "You recorded it as failed.",
    ],
  ])("on the %s's page", async (side, head, none, asFailed) => {
    let el = await sale(side, without);
    expect(headline(el)).toBe(head);
    expect(note(el)).toBe(none);
    el = await sale(side, failed);
    expect(headline(el)).toBe(head);
    expect(note(el)).toBe(asFailed);
  });

  it.each([
    [
      "seller",
      "This copy holds no record of the seller receiving it.",
      "The seller recorded it as failed.",
    ],
    [
      "buyer",
      "This copy holds no record of the buyer paying it.",
      "The buyer recorded it as failed.",
    ],
  ])("a copy made for someone else (%s's)", async (side, none, asFailed) => {
    const shared = (edit: (steps: Obj[]) => Obj[]) =>
      editedDealPage(
        {
          name: `${DIR}/sale-${side}`,
          bundle: () => read(DIR, `sale-${side}.bundle.json`),
          report: () => read(DIR, `sale-${side}.verify.json`),
        },
        (model) => {
          (model["report"] as Obj)["audience"] = "counterparty";
          paymentOnly(model);
          model["sealed_steps"] = edit(model["sealed_steps"] as Obj[]);
        },
      );
    expect(note(await shared(without))).toBe(none);
    expect(note(await shared(failed))).toBe(asFailed);
  });

  it("several payments say them", async () => {
    const el = await sale("seller", (steps) => {
      const theirs = steps.find((s) => s["leg"] && !ownBook(s))!;
      return [...without(steps), structuredClone(theirs)];
    });
    expect(headline(el)).toBe("The buyer recorded the payments");
    expect(note(el)).toBe("You haven't recorded receiving them.");
  });

  it.each(["seller", "buyer"])(
    "a payment both sides recorded reads as before (%s)",
    async (side) => {
      const el = await sale(side, (steps) => steps);
      expect(headline(el)).not.toMatch(/recorded (paying|receiving)/u);
      expect(note(el)).toBeUndefined();
    },
  );
});

// Where the page cannot match the payment to the offer it would read "Nothing is due yet" (#4458, Sherlock).
describe("a payment this page cannot match to the offer", () => {
  const ownBook = (s: Obj) => (s["book"] as Obj)["value"] === "holder";
  const UNMATCHED = "This page can't match it to the offer.";
  const page = (side: string, audience: string, edit: (s: Obj[]) => Obj[]) =>
    editedDealPage(
      {
        name: `${DIR}/sale-${side}`,
        bundle: () => read(DIR, `sale-${side}.bundle.json`),
        report: () => read(DIR, `sale-${side}.verify.json`),
      },
      (model) => {
        (model["report"] as Obj)["audience"] = audience;
        model["sealed_steps"] = edit(model["sealed_steps"] as Obj[]);
      },
    );
  const without = (steps: Obj[]) =>
    steps.filter((s) => !(s["leg"] && ownBook(s)));
  const theirsFailed = (steps: Obj[]) => {
    for (const s of without(steps))
      if (s["leg"]) ((s["leg"] as Obj)["value"] as Obj)["status"] = "failed";
    return without(steps);
  };
  const note = (el: HTMLElement) =>
    el.querySelector("[data-recorded-by-other]")?.textContent;

  it.each([
    ["keep", "You haven't recorded receiving it."],
    ["counterparty", "This copy holds no record of the seller receiving it."],
  ])("the seller's page, audience %s", async (audience, second) => {
    let el = await page("seller", audience, without);
    expect(headline(el)).toBe("The buyer recorded paying $40.00");
    expect(note(el)).toBe(`${UNMATCHED} ${second}`);
    el = await page("seller", audience, theirsFailed);
    expect(headline(el)).toBe("The buyer recorded a payment as failed");
    expect(note(el)).toBe(UNMATCHED);
  });

  it("a payment whose book is not known is nobody's", async () => {
    const el = await page("seller", "keep", (steps) => {
      const kept = without(steps);
      for (const s of kept) if (s["leg"]) (s["book"] as Obj)["value"] = null;
      return kept;
    });
    expect(headline(el)).not.toMatch(/buyer recorded/u);
    expect(note(el)).toBeUndefined();
  });

  it("the buyer's own page has a payment line, not nothing due", async () => {
    const el = await page("buyer", "keep", (steps) =>
      steps.filter((s) => !(s["leg"] && !ownBook(s))),
    );
    expect(headline(el)).not.toBe("Nothing is due yet");
  });
});

// The shop finds the order by the reference in the copy made for it (#4454).
describe("the payment reference in the payment step", () => {
  const steps = async (audience: string) => {
    const el = await editedDealPage(
      {
        name: `${DIR}/sale-buyer`,
        bundle: () => read(DIR, "sale-buyer.bundle.json"),
        report: () => read(DIR, "sale-buyer.verify.json"),
      },
      (model) => {
        (model["report"] as Obj)["audience"] = audience;
      },
    );
    return [...el.querySelectorAll("li[data-step-book]")]
      .map((li) => li.textContent)
      .join("\n");
  };

  it("is said in the copy made for the seller and nowhere new", async () => {
    expect(await steps("counterparty")).toContain("Payment reference");
    expect(await steps("keep")).not.toContain("Payment reference");
  });
});

// An answer the held order's timeline entry shows is not said again under the headline (#2395, #2385).
// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { drawYouChose } from "../src/evidence-graph-view.js";

const receipt = {
  dealV1: true,
  ownPage: true,
  shared: false,
} as unknown as Parameters<typeof drawYouChose>[1];

describe("the you-chose line beside a held order", () => {
  it("leaves out the answer the timeline shows and keeps another", () => {
    const root = document.createElement("div");
    root.innerHTML =
      '<h2 data-headline data-top-line="settled">Settled</h2><ol><li data-held="answer"><p data-held-answer="Buy anyway">You chose Buy anyway</p></li></ol>';
    drawYouChose(root, receipt, ["you chose Buy anyway", "you chose Hold"]);
    expect(
      [...root.querySelectorAll("[data-you-chose-line]")].map(
        (p) => p.textContent,
      ),
    ).toEqual(["you chose Hold"]);
  });

  it("still says a second answer with the same words", () => {
    const root = document.createElement("div");
    root.innerHTML =
      '<h2 data-headline data-top-line="settled">Settled</h2><ol><li data-held="answer"><p data-held-answer="Buy anyway">You chose Buy anyway</p></li></ol>';
    drawYouChose(root, receipt, [
      "you chose Buy anyway",
      "you chose Buy anyway",
    ]);
    expect(root.querySelectorAll("[data-you-chose-line]")).toHaveLength(1);
  });
});

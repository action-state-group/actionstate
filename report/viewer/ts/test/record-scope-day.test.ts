// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A second render's record links end in `~<n>` (capsule-viewer#1152); the
// day view still reads each as the record it names, so its claims keep their
// day.

import { expect, it } from "vitest";
import { addRecordScope, recordTarget } from "../src/record-scope.js";
import { readCalendar } from "../src/report-view-panels.js";

it("dates a case by a copy's record link as by the plain one", () => {
  const figure = document.createElement("figure");
  figure.innerHTML =
    '<div data-day-section="2026-09-02"><a href="#record-abc~2" data-record-link="record-abc">1</a></div>';
  expect(readCalendar(figure, new Map([["abc", "case-1"]])).dayOf).toEqual(
    new Map([["case-1", "2026-09-02"]]),
  );
});

it("keeps an outer render off the address of one inside it that finished first", () => {
  const records =
    '<span class="cv-record-anchor" id="record-abc"></span><a href="#record-abc">1</a>';
  const outer = document.createElement("div");
  outer.innerHTML = `<div></div>${records}`;
  const inner = outer.querySelector("div")!;
  inner.innerHTML = records;
  document.body.replaceChildren(outer);
  addRecordScope(inner);
  addRecordScope(outer);
  const [mine, theirs] = [outer.lastElementChild!, inner.lastElementChild!];
  expect(mine.getAttribute("href")).toBe("#record-abc~2");
  expect(theirs.getAttribute("href")).toBe("#record-abc");
  expect(recordTarget(mine, "record-abc")!.parentElement).toBe(outer);
  expect(recordTarget(theirs, "record-abc")!.parentElement).toBe(inner);
});

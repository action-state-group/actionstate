// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A second render's record links end in `~<n>` (capsule-viewer#1152); the
// day view still reads each as the record it names, so its claims keep their
// day.

import { expect, it } from "vitest";
import { readCalendar } from "../src/report-view-panels.js";

it("dates a case by a copy's record link as by the plain one", () => {
  const figure = document.createElement("figure");
  figure.innerHTML =
    '<div data-day-section="2026-09-02"><a href="#record-abc~2" data-record-link="record-abc">1</a></div>';
  expect(readCalendar(figure, new Map([["abc", "case-1"]])).dayOf).toEqual(
    new Map([["case-1", "2026-09-02"]]),
  );
});

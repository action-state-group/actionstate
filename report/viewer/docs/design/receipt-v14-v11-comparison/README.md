<!-- SPDX-License-Identifier: Apache-2.0 -->
# The receipt page beside Steven's v14 and v11 mocks (capsule-viewer#680, #682)

Each picture has the mock on the left and the page on the right, at 393 and 1280 px. The pages are drawn by this change's
receipt module and page runtime from the records of Steven's ARD run of 2026-11-29 (`tests/testdata/ard-run`): the ruled
Kestrel deal at 18:32 against v14, the clean Alder deal at 18:37 against v11. `page-paid-short-*` is Kestrel's page at 18:14,
the one whose headline read "Terms: Not due (1 of 2); Waiting for the other side (1 of 2)". Pictures are headless Chrome, a
closed page (the Technical details and every toggle shut), in the machine's own time zone (Central here).

| | 393 px | 1280 px |
|---|---|---|
| ruled, v14 | [compare-mock-v14-vs-page-ruled-393.png](compare-mock-v14-vs-page-ruled-393.png) | [compare-mock-v14-vs-page-ruled-1280.png](compare-mock-v14-vs-page-ruled-1280.png) |
| clean, v11 | [compare-mock-v11-vs-page-clean-393.png](compare-mock-v11-vs-page-clean-393.png) | [compare-mock-v11-vs-page-clean-1280.png](compare-mock-v11-vs-page-clean-1280.png) |
| Kestrel before the dispute | [page-paid-short-393.png](page-paid-short-393.png) | [page-paid-short-1280.png](page-paid-short-1280.png) |

## What matches

The order of the mocks: the seller card, the verdict, the tiles, a callout where the records give one, three status circles
that each open a tip, "Save proof", one "What happened" timeline across both books (a chip per book, each step naming who did
it, under its book's colour), "How you can trust this receipt" (a line saying what it is, the counts including "0 failed", one
row per check that opens), the closing lines. The headline is one sentence every row below agrees with: no counter, no "Terms:"
prefix, no Due tile or "not due" for a payment recorded as settled. The first phone screen carries no "top-level records" and no
witness notice above the headline.

## What differs, and why

1. **The three circles read "reported", not "passed", where capsulectl alone said it.** The mock draws ✓ for "Both sides signed" and a dot
   for "Witnessed". These answers are the verifier's, which this page did not re-run, and a check the page did not run is never shown
   as passed (PAGE_VERIFICATION V12): the circle is ◐ and its tip says who said it. The five tests this page also runs itself in the
   browser (record digests and signatures, graph closure, interval coverage, per-record membership) are ✓ in the list, and the line
   under the counts says what ✓ and ◐ mean. The count line reads "5 passed, 2 reported, 1 not checked here, 0 failed" (the last in
   grey) where the mock reads "6 of this page's checks passed".
2. **The check list takes the mock's titles where one test maps to one title** (Sherlock2, Buzz 05107c28 and a13b8e6a): "{Seller}'s
   half matches yours", "Nothing was changed after sealing", "Signed by the keys named in the deal", and the witness row titled
   "Time-stamped by {witness}" with the time and link in the grey line. The other three tests keep the page's own names ("No step
   missing from first to last", "Each step links to the one before", "Every step is in this deal's log"). The mock's extra rows (the
   adjudicator and the money, every sealed record, the signed envelope, challenge the ruling, show this deal to someone else) are in
   Technical details and the page's actions, not rows of the list.
3. **The seller card says what the record can.** The mock's "demo site, nothing proves who runs it" and its dashed mock note
   cannot come from records; the card shows the sealed opening's name and site and Sherlock2's line (Buzz 20e1e49b).
4. **The callout "Kestrel hadn't answered after 2 minutes" is not drawn.** No record of the copy says when a side was asked or
   that it did not answer (#556); Sherlock2 agreed (Buzz 20e1e49b). The run's own page, too, does not match it (the 2 minutes is
   the demo's setting).
5. **The ruled tile says "Not met", not the ruling's date,** the amount tile is labelled "Payment" (Sherlock2: it matches "Payment
   recorded" and the closing note that the page checks no payment proof) and has no "test money" sub line: the page words what the
   report gives (the ruling's outcome and remedy; the amount in its recorded unit and the other).
6. **One step per record, not one step per exchange.** The mock joins both halves of the agreement into one step ("Agreed on
   the terms · halves match") with its own sub checks, and shows "Sent its book, after the ruling", a record the copy does not
   hold. The page draws a step for each record the copy carries; the halves' comparison stays in the check list ("The seller's
   signed agreement"). The step icons, the legend dots and the chevrons of the mock are not drawn.
7. **Times follow D1, not "Pacific".** Each time names the reader's own zone (here CST); the mock's "Times are Pacific (PST,
   UTC−8)" line is not drawn (Sherlock2: the reader's zone, named; Buzz 96da7920). On Steven's machine every time reads Pacific.
8. **The runtime's top bar keeps its pill and loses its number.** "✓ Unchanged since it was sealed · How this page was checked" is the
   page runtime's, above the header; the mock has no such bar. The pill's claim is the page's own check of every record's digest and
   signature, and the list's "Nothing was changed after sealing" and "Signed by the keys named in the deal" are ✓ for the same
   reason; the bar no longer says "10 of 10 checks passed" (a number the list does not show), "top-level records" or a witness
   notice. The full count stays in Technical details' "How this page was checked".
9. **The desktop page fills the container,** where the mock is one narrow column.
10. **The clean mock (v11) shows the deal after "Received" and the countersignature, which Steven's run did not reach.** The
    Alder page stops after the seller's statement, so it reads "Payment recorded. The seller has said how it went; waiting for
    you to say." with no "Delivered ✓ Both agree" tile and no countersigned circle; after Maya's "Received" the same page reads
    "Going as agreed so far" (`ts/test/receipt-deal-v1-headline.test.ts`).
11. **A line under the ruled headline** ("{seller}'s own record says it delivered 150 of 200. The ruling records that. It doesn't
    move money.") is drawn on a buyer's own copy when the seller's delivery record states the term not met and the ruling orders
    no remedy (Sherlock2, Buzz 20e1e49b); the count is read from the record's `observed` field.

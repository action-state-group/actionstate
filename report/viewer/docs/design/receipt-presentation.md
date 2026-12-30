# The receipt presentation rules (design note)

Status: capsule-viewer#373, from Steven's hand run of the deal receipt page (deal
998d912, 2026-11-24). One spec for the page capsule-viewer draws and for any other view
of the same evidence, so that no second view forks the wording: the mesh-llm console's
request-evidence components are held to these rules (follow-up issue linked from #373).

A view that shows a receipt, a request's evidence or a verifier's result follows rules
R1 to R8 below. Each rule names the wording keys that carry its words, in
`go/receipt/wording-en.json` (the English pack, `capsuleviewer.receipt.wording.en/v1`); a view
that words these lines differently says why in its own spec and sends the text to
Sherlock2 first. The page script (`go/receipt/receipt_core.js`, the one receipt renderer
since #383) draws the page, and the frozen Python twin (`src/capsule_viewer/receipt/`)
drew the same page at 0.25.0; `tests/test_receipt_373.py` and `js-tests/receipt_373.test.js`
hold each rule.

| Rule | What a view does | Wording keys | Held by |
| --- | --- | --- | --- |
| R1 top line | Opens with the verifier's outcome and says who reported it and what it tested (each check with its own result, the witness check left to R8). When the page's own verifier ran the checks in full in this browser, it says so ("Checked in this browser by ..."); an outside verifier's report says the page did not re-check any of it; a page whose own check cannot run here (no Ed25519) draws no receipt, only the can't-check line and where to check it (#391, #392). Never a bare "Verified" on a receipt page (the provider page, which is not a deal receipt, still draws the shell's badge). | `verify.tested`, `verify.tested_here`, `verify.reported` | `test_the_top_line_says_what_the_verifier_tested...`, `test_an_incomplete_result_is_never_worded_as_verified`, `js-tests/receipt_373.test.js` |
| R2 test money | A payment on a simulated rail (`rail` is exactly `simulated`) is stated once, near the top, and the rail is not repeated per step. | `money.test` | `test_test_money_is_said_once...` |
| R3 plain words | A sealed token (`proceed`, `money.purchase`, `out`, `pay`, `card`, `not_configured` and the like) reads as plain words with its code kept small beside them for checkers; a token with no word is shown as sealed. A long record id is shown in full in its own step and shortened (first 8, last 4) in the one records table. | `value.<fact>.<token, lower case>`, `record.short` | `test_raw_codes_read_as_words...`, `test_records_table_shortens_each_id...` |
| R4 table headers | A one-word column header is never broken across lines ("Ste" over "p"). | none (kit.css `.cv-table th`) | `js-tests/receipt_layout.test.js` (`brokenHeaders`) |
| R5 amounts | Amounts group thousands with a comma, by hand and not by locale (a US dollar amount as "$2,000.00", any other currency with its code, "2,000.00 EUR"); bitcoin is said in the one exact form of `go/receipt/amount-format.js`: a whole sat as "2 sat", anything else in msat ("1,990 msat"), with no second unit beside it (Sherlock2's ruling, #844; the frozen Python twin still says every amount in msat, which `js-tests/receipt_parity.test.js` names as its one exception and `js-tests/receipt_btc_amount_form.test.js` pins); a provider amount in another asset (`× 10^-scale`) is shown as sealed. Never converted or summed across legs (D2, below). | none | `test_amounts_group_thousands`, `js-tests/receipt_amount.test.js` |
| R6 times | One rule for every page the viewer draws (receipt, report and History): a sealed instant is said in the reader's time zone where the page has a script ("Oct 27, 2026, 5:09 PM CDT"); a script-free page says it in words in UTC ("Oct 27, 2026, 22:09 UTC") and does not claim the reader's zone. The sealed instant stays on the element (`data-time`). On the x-deal-v1 receipt only the holder's own private page says its times in the reader's zone; anything made to send (a counterparty copy, an adjudicator's or audit copy, the holder's copy carried in a report or page) says them in UTC, the zone named, and marks the element `data-zone="utc"` so the page's script leaves it alone (D1, below). A contract report is made to send, so a shared copy of it says every time the page formats (generated, "Checked by this page" and Technical details) in UTC, the zone named, like a receipt's (D1, below, applied to reports in evidencebook#1170; capsule-viewer#1630); only a private copy says them in the reader's zone. History's "Time" paragraph (history-view.md, section 4, "The anatomy, and its words") already matches. | none | `test_an_instant_is_said_in_utc_words...`, `js-tests/receipt_373.test.js` |
| R7 problems | One section "Problems spotted". When nothing is listed it says "None reported." once, not once per side. On an x-deal-v1 receipt the Checks row carries no mark and reads "Problems spotted: none reported" (a plain row, no chevron), "Problems spotted: N" (N = the terms the opened list names, chevron kept) or "Problems spotted: not shown" (the copy withholds its terms, chevron kept); a failed copy has no such row in Checks (#1488). | `section.anomalies`, `anomalies.none` | `test_problems_are_one_section_with_one_none` |
| R8 time stamp | One sentence about the outside time stamp (the witness receipt), worded about this copy and not about the deal. | `rung.unwitnessed`, `rung.witness_verified`, `rung.witness_failed`, `rung.unreported` | `tests/test_receipt_golden.py` |

## What is not here

- Steven's items on the rules line and on "what you approved" are record fields, not
  presentation: evidencebook-skills#261.
- R6 is met for pages that run a script (the module-slot scripts, `receipt_*.js`). The
  script-free Python page keeps `default-src 'none'` (kit/components.py): a saved page
  that checks nothing and runs nothing is a property worth more than a time format
  (coordinator ruling, 2026-11-24), so it says UTC in words.
- The verifier's bare outcome badge that a host draws above a module (the Python shell is
  covered: a module with `states_outcome` takes its place) is the host's own; the TS page
  runtime and capsulectl are tracked in their own issues.

On the buyer's receipt, L0 shows an Amount card only when a signed field carries the amount (the acted step's `amount_minor`). A deal that records its payment only in the producer's words shows no card, and no figure is parsed from prose (#391, `js-tests/receipt_391.test.js`).

## The x-deal-v1 receipt: one template, four modes (#556 step 2)

Steven's rulings u659 (2026-11-28, recs 1 to 3) and u660 (D1 to D4) make the x-deal-v1 receipt (R1) one template
with modes. The copy is Sherlock2's, from the v14 mock (Buzz channel 0d760ea3, event 1d866498). The page is drawn
top to bottom by `drawDealTagged` (`go/receipt/receipt_core.js`):

1. Header: the mode's title ("Order receipt" for a buyer's keep copy, "Sale receipt" for a seller's, "Deal receipt"
   for an adjudicator's or audit copy) and its tag: "🔒 Your private copy", or "Copy made for the buyer / the seller / the
   other side / an adjudicator".
2. As-of bar: "Your copy as of <time> · A newer copy may show more." ("This copy as of <time>" on a copy made to send).
3. Party line: a buyer's keep copy that carries the seller's sealed name opening (evidencebook#1031, #1174) names the
   seller as the buyer recorded them, once the page checked the opening (#461); without one it says the seller is not
   named in this copy and identifies them by the agreement's key, labelled as a key, never as a name (#741), and with no
   key it says only that they are not named. Other keep copies say the other side is not named in this copy; a shared
   copy says names are left out; an audit copy has its own panel.
4. Verdict: one headline coloured by the outcome, the Done or "Didn't go as agreed" line, the seal (48px on a phone, rec 2).
5. Four tiles, only those with data: Item, Paid or Received (a keep copy) or Amount, the state (Due, Outcome or Ruled; keep
   copies only; the outcome tile names the terms it was said of, #744), the window tile ("Either side can dispute until"; "could" once it ended; none on a deal with a ruling, because the
   only window a copy carries is the dispute window and the challenge window is the adjudicator's own, #869); an adjudicator's copy has Disputed in place of the state.
6. At most one amber callout, first match wins. Sherlock2's copy has two: a ruling made without the ruled-against side's
   answer, and a challenge recorded beside a ruling. Only the challenge is drawn: "didn't answer in time" is a fact no
   record of the copy states (the report's row `late` would; the page does not read it yet), and guessing it from the
   statements asserted a non-answer that was not one in each of three review rounds. A failed check is never the
   callout; it warns in the verdict layer.
7. Three badges (Both sides signed, Witnessed, Countersigned), each with the state of its trust row, or a fact with its fact line (below). One checks list
   (`checkList`) feeds the badges, the pills and the rows, so they cannot disagree (V6). On the holder's own copy, a copy
   that carries no countersignature has no Countersigned row: the Checks section says "No countersignature" as a fact line
   outside its rows (Steven's #790 ruling, #1027), and the Countersigned badge says the same words as a fact (#1034): no
   mark, a solid neutral ring, its label kept, "No countersignature" under it, the hint "What this means" and the tip
   "Not countersigned in this copy. ..." (Sherlock2, Buzz thread 79ce90a8). V6 holds a fact badge to that fact line. The
   Witnessed badge with no witness reading stays not checked: nothing on the page establishes the book has none.
   The first badge and its row say "Both sides signed" only where the copy carries the other side's signed agreement
   (#4394). Without it, the row says "No signed agreement from the other side in this copy" where the report's
   `counterparty_proof` is `held`, and the row opens to "If this check passes, both sides signed the agreement. It says
   nothing about the outcome."; otherwise the row says "No signed agreement from the other side had arrived when this
   page was made.", with no such line. The line under the badge is short: "Other side: not in this copy", or "Other
   side: not received".
8. The steps ("n steps", no lede), one level of rows. A row shows human words only; the record kind, leg token, payment reference and
   record id are in the technical details (V5).
9. "Checks": one legend line (✓ this page ran it · ◐ your verifier's answer · ○ not checked here), and one row per check that did not fold
    (failed first, then the other side's half, in whatever state, and the witness where reported, then not checked here; the half never folds, even when this page ran its check, #733), each opening to its note; the checks
    that passed are one folded row ("✓ n other checks passed", #713 step 5, #733: "other" because the other side's half is a row of its own) and the ones only the verifier reported another ("◐ n reported by your
    verifier", step 6b), each opening to its checks with title and limit at once. "Intact, not true" is said once, in the closing. No tally pills. Beside the page core the core's list is the one list,
    and this section gives the rows of the badges and the checkpoint and points there. The grey line under a row's title is
    inside the row (shown when it opens), except the reason of a failed row and of a row not checked here (#713 step 6).
10. "Next" (#713 step 6), after the Checks: the main action, "Save proof", full width in its card (rec 3), with a line per
    mode, then the rows that start something (dispute a term or challenge a ruling, share the deal; once a deal is ruled the challenge row says the adjudicator sets the deadline and this copy does not show it, #869). "Every sealed record"
    is in Technical details, with the one inventory of records.
11. The closing line, per mode, one paragraph; where a payment row exists it ends with "The payment is recorded as {status}; this page checks no payment proof." (the recorded status word, Sherlock2 on #728). A page with no script ran no check, so it says none: the lines start at "These records"
    and never claim a check time. (Sherlock2's copy has "Checked by this page <time>:" for a page that ran one; the
    page has no time of its own check to source, so that prefix is not drawn yet.)

A state is the issue's word (Sherlock2's rule, §3 and #581): ✓ passed is a check this page ran (a countersigned copy it
checked itself); ◐ reported, not checked here is the verifier's pass, the row naming the verifier (V12); ○ not checked here
is an answer that is absent or withheld; ✗ failed is either one failing (#542). Independence is not a state: a witness or
countersigner whose directory entry does not list it as independent of the parties keeps its state, and its row carries the
pack's sentence saying so (u650). The closing line follows the same rule: "The verifier reported these records unchanged…"
for a report-only pass, a plain claim only where this page ran the checks, none with no answer at all, and "A check
failed, so these records may have been changed since they were sealed. Don't rely on them until it is resolved." after a
failure.

The markup the page-structure checks read: `data-section="trust"`, `data-row` on a step, `data-badge`, `data-trust-row`,
`data-state` (passed, reported, not-checked, failed; a badge may also be `fact`), `data-by` (who ran the check),
`data-trust-fact` (a fact line in the trust section: the provider receipt draws one in its Checks section, with no badge; the deal receipt
draws none, the badge is the one place, hand run 0.36.0 F1), `data-fact-words` (the words a fact badge says, and its fact line
where there is one), `data-headline`, `data-outcome`.

Decisions in this step that Sherlock2 or Steven may overrule (marked in the PR; the first two are also drawn against recorded rulings: u236 lets an adjudicator's page name the source and time of each deciding record, while V10 keeps record and witness times out of the bytes, and V10 is followed; and the four-question trust line and "As offered" were ruled word by word and are replaced without a ruling that removes them): an adjudicator's copy carries both
books by role and short key (Sherlock2's reading; V10 keeps names, payees, contact and record times out of its bytes); an
audit copy (evidencebook#1058) is a fifth cut the issue's four modes do not name and is drawn as a shared copy with its own
panel; the old four-question trust line's "As offered" answer is not carried, since the outcome is the headline's.


## A guest run takes no dispute (#1110)

The page's caller says so with `renderEvidenceGraph`'s `guestRun: true`; the host hands it to the deal receipt module, and
a receipt carried in a report gets the same value. `false` or absent draws the page as above; any other value is refused
with a `TypeError` before anything is drawn. `capsulectl deal report --html` would pass it as
`guestRun: capsulectlDealPage.guest_run` in its bootstrap, setting `guest_run: true` only for such a run.

With it the main page announces no window to raise or dispute a term and offers no dispute or challenge: the window tile
(open or ended), "Dispute a term" and "Challenge the ruling" are not drawn, the window sentences stop before the window,
the Save proof line names no challenge, and "You cannot dispute a deal in the guest run." is said once under the headline.
A money row with no adjudicator line is titled "About the money". What the records carry (a ruling and its disclosure, a
recorded dispute or challenge) is still said, the sealed records are unchanged, and Technical details still give each
term's sealed contest-window end (words: Sherlock2, ops f0639dbe).

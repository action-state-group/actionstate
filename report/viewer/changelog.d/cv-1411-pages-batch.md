### Fixed

- The EU report's row conditions for Art 12(3), 26(11) and 27 state each article's own scope (#1410).
- The dealing wording pack has words for the model check on a Mesh row, which compares a record with its advertisement and calls no request a deal: `trust.as_offered.advertised.met.one`, `.not_met.one`, `.not_met` and `.absent` (#1411).
- A Mesh payment receipt carried inside a report calls it a payment, not a deal, in its banner (#1392).
- The other side's half with an unsigned checkpoint reads as not checked, not as failed, and record rows under an unchecked or invalid checkpoint no longer read "checkpointed" on a bundle that fails for another reason (#1407).
- The deal receipt in narrow windows and under a large root font: "No countersignature" is the size of the captions beside it, the Sealed words values keep a readable column, and nothing runs past a 320px window (#1361, #1352).
- A deal receipt's term row prints what the term owes, labelled Owed, so a price held only in the terms is on the page (#1387).
- A deal receipt with no witness time-stamp says so once under Checks; the sentence about a History card that is not attached, and its gloss, are gone (#1352).
- The EU report shows the Result's note on its re-grades as quoted record text under the page's own summary (#1352).
- A report's top line names the pack and when it was built; the Result id and judge pin moved to Technical details (#1353).
- A report title no longer breaks inside a date on a phone (#1353).
- A report's closing paragraph is gone: what this page's check shows and does not show, and what a shared copy leaves out, is one core line under the trust statement; the "Witnessed by" row says "None." without repeating why (#1299).
- A deal receipt says its closing sentence once; the copy under "About this file" is gone (#1299).
- The static History page states trust once at the top of its Checks block, in the same words as the other pages: with no witness it is incomplete; a witness answer it only passes on says it was not checked there; a failed one says so (#1299).
- Where the holder's own verifier checked the witness, the holder's History pages and deal receipt say so at the top ("A witness vouched for this log; your verifier checked it, not this page") instead of saying no witness vouched, and the witness row says the verifier checked it, not the page (#1299).
- A History card's "Backed by" badge shows the same tick as its Checks row where the reader's own verifier checked the witness, and the line under a receipt's top statement says the verifier checked the book's time-stamp (#1299).

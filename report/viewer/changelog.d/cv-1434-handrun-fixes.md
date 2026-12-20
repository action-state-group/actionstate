### Fixed

- The deal receipt's Checks no longer repeat what the trust strip says: an unchecked witness time-stamp and an absent countersignature are said once, in the strip (#1434).
- The deal receipt reads a record check as passed only where the holder's own verifier names who ran it and when (`checks[].by` and `.at`, as the History card does): the row then says "Checked by your capsulectl at <time>", and the footer says "Your verifier checked". A check with no such names stays a ◐ "reported, not checked here" with the footer "The verifier reported"; a received copy never reads the names as its own (#1434, Sherlock2 on #790 and #794).
- The provider receipt's passed-checks row reads "Show the checks that passed" instead of repeating the summary's count (#1434).
- The History card's headline is the one place the count of deals that did not go as agreed is said (#1434).
- A report page says its check counts once, under the strip, not again in the banner; "did not apply" is no longer followed by "(not applicable)"; a quoted producer note no longer ends in `.".`; the count tiles' labels start at one column on a phone (#1434).

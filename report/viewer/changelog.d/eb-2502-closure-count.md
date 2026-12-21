### Fixed

- The verifier's tally on a receipt page ("9 of 10 checks passed, 1 not run") no longer counts the closure walk as passed when the bundle declares `completeness.closure_depth` 0: no linked record was followed, so it reads "8 of 10 checks passed, 2 not run", as the page's other count already does (evidencebook#2502). The page's "checked on this page" list no longer names the closure check there either; it is listed under "not checked".

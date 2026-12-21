### Changed: faster daily runs in judge/report.sh

- `judge/report.sh` reads every case book of its range once, strictly, before it judges or seals anything (`judge/run_daily.py --check-shelf`), and each daily run now reads a case book's records only when its day needs them: a book whose first source row is on the day, or that may have committed its conversation on it. A day no case falls on reads no conversation or report, so a month's report makes far fewer capsulectl calls; the runs write what they wrote before (evidencebook#2477).

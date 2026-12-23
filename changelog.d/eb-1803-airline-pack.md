- The tau2 live demo judges with the `airline-support-outcomes` pack and gives an Evidence Result with its report
  page, built and checked through the same path as every other case set (actionstate#1803). `evaluate.py` now takes
  `--model` (or `--judge mock`), judges only a case whose offer cites that pack's digest, and needs the judge plugin;
  `deal_report.py` replaces `report.py` for the airline's sealed deal report. The second pack `tau2-outcomes` and the
  `tau2-evaluation/v0` record are removed; the committed sample no longer holds an evaluator verdict or a
  `report.html`.

- The hosted cases seed (`server.py seed-cases`, evidencebook#2482) builds its page with `--carry examples`, so the page
  leaves cases out for an auditor to fetch. `run_case_set.py` carries every case by default. The seed publishes nothing
  when the page leaves no case out.
- `examples/ard/hosted/cases.py check`, which the `cases` deploy and the hourly probe run, starts by itself: it failed with
  `No module named 'r1'`. A fetch that prints no result is reported as that.

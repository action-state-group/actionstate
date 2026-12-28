- The hosted `cases` service of the ARD demo is removed: `server.py cases` and `seed-cases`, `hosted/cases.py`, its deploy
  choice and its hourly probe. It was never deployed. A holder answers fetches of the cases a report page leaves out with
  `capsulectl book serve`, and an auditor fetches them with `capsulectl book report fetch`; both are unchanged (#2125).

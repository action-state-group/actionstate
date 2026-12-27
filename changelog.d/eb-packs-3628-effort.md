- Engine (actionstate#3628): an `effort_recorded` check in Go and Python and an optional `agent_effort` member in
  the checker input (where the agent looked, how many options it found, a recommendation of the item bought). A
  failure records only: it neither asks nor refuses. `asg/everyday` 0.3.12 and
  Everyday Rules row 28 cite it. Purchases and bookings only. A tool that
  sends no `agent_effort` is not checked; one that sends it with no notes is not met, and one that says
  `journal_unreadable` is not evaluable. `capsulectl deal` shows no reason for its failure.

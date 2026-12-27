- Engine (actionstate#3628): an `effort_recorded` check in Go and Python and an optional `agent_effort` member in
  the checker input (where the agent looked, how many options it found, a recommendation of the item bought). A
  failure records only: it neither asks nor refuses. `asg/everyday` 0.3.12 and
  Everyday Rules row 28 cite it. The rule does not apply when no
  `agent_effort` is sent, and `capsulectl deal` shows no reason for its failure.

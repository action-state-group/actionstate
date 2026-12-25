# Security policy

## Reporting a vulnerability

Please report suspected vulnerabilities **privately**. Do not put any detail of a suspected vulnerability in a public
issue, pull request or discussion.

- **GitHub:** *Security → Report a vulnerability* on this repository
  ([the private reporting form](https://github.com/action-state-group/actionstate/security/advisories/new)).
- **Email:** security@actionstate.ai with `[actionstate security]` in the subject.

A maintainer acknowledges each report as soon as they can.

## What to report first

- A check that allows an act it should have held or refused.
- A record, bundle or report that verifies, or reads as verified, but should not.
- Content that leaves the machine when it should not. A witness is meant to see hashes, sizes and times, never
  content.
- A release asset or install step that could run or install something other than what was published.

A flaw in the capsule format itself or in its verification belongs to
[agent-action-capsule](https://github.com/action-state-group/agent-action-capsule); one in the evidence store or the
`capsulectl` core belongs to [capsule-evidence](https://github.com/action-state-group/capsule-evidence). If you are
not sure, report it here and we will move it.

### Security

- If you set a limit on an MCP tool with `capsule-evidence` (`constraints=`), upgrade it to 0.29.0: up to 0.28.0 the limit does not stop the call ([security notice](https://github.com/action-state-group/capsule-evidence/security/advisories/GHSA-7crv-35cq-q5gm)). The Python packages here now install beside 0.29.0. They set no such limit themselves.
- `capsule-evidence` 0.29.0 and `capsule-evidence-store` 0.0.14 each sign every checkpoint in the draft -04 form, also on an older log. `capsule-evidence` 0.24.0 and older cannot read it and calls the intact log `INVALID`: update every reader before you take either of the two. An install that names no version takes both.

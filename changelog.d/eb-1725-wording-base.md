### Added: one wording layer, `wording/en.json` (#1725)

- `wording/en.json` maps each machine enum to one of the four words a user sees: met, missed, could not decide, not this pack's concern (`not_evaluable` and `not_read` read "could not decide", `not_applicable` reads "not this pack's concern"). The enums themselves are unchanged. `compiler/wording_base.py` reads it; the `terms` report page and the readiness table take their words from it instead of their own copies.
- A pack's own wording can no longer override the four: `compiler/wording_pack.py` refuses a `verdict.<enum>` entry that says something else. The two shipped wording packs now say "Missed" and "Could not decide", with their digests updated.
- The terms-pack-author skill names the four words and says to use no other for a verdict.

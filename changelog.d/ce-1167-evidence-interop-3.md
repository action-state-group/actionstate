### Changed: Evidence Requests use `evidence-interop/3` only ([capsule-evidence#1167](https://github.com/action-state-group/capsule-evidence/issues/1167))

- **Breaking: `capsulectl book serve` needs `--endpoint https://HOST`,** the address auditors reach it at, and does not start without it. `evidence-interop/3` requires the manifest to name the full request URL, and the `--listen` address need not be the one auditors use. Add the flag to every `book serve` command (`http://127.0.0.1:PORT` for this machine only).
- **A book you already have stops answering Evidence Requests when you update.** Its log uses the older log format; a refusal says so and what to do. Its records stay readable and can be verified. To answer again, start a new log:
  - a `book` profile: `capsulectl profile retire NAME --new-log LOG_ID`;
  - a deal profile: `capsulectl profile retire NAME`, then `capsulectl deal init --profile NAME --dir NEW_DIR --signing-key-file OLD_DIR/signing.seed --checkpoint-key-file OLD_DIR/checkpoint.seed`, then `deal standard-history declare` again. History cards are answered from the first `deal tick` on.
- **Update capsulectl and the plugins together, and whoever checks your files first.** An earlier version reports a file from a new log as changed after it was locked.
- The plugins ask, answer and check under `evidence-interop/3` alone. A History file or a staple made under an earlier version is refused by that version's name, never as a changed file or a missing history. A deal node refuses a request under an earlier version, or under none, with the version it speaks; it no longer holds one or answers it in the deal's own form.
- `book serve` does not start for a book on an older log, since it could answer nothing. `book report fetch` shows the holder's note beside a refusal's reason, quoted and marked as unchecked. A `request_malformed` refusal reads "this book can't answer this version", with the reason beside it.
- A deal bundle's witnessed chain names the leaf format of its cadence log, and `deal verify` reads it.
- The hosted demo sellers and the `cases` endpoint need new books: `examples/ard/hosted/DEPLOY.md`, section 11.

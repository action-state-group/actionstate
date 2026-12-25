# Contributing to actionstate

Contributions are welcome. Contributions are licensed under the Apache License 2.0 (see [`LICENSE`](LICENSE)), except
changes to the files whose SPDX header says BSD-3-Clause, which stay under that license
([README.md, "License"](README.md#license)).

## Before you write code

- Open or find an issue that says what is wrong or missing.
- A new kind of thing (a component, page, pack, format or pin) needs the product owner's approval first. Name the
  existing one your change extends; if none fits, say why in the pull request.

## A change

- Sign off every commit ([Developer Certificate of Origin 1.1](https://developercertificate.org/)):
  `git commit -s`. No CLA is required.
- Use [conventional commit](https://www.conventionalcommits.org/) messages.
- New behavior comes with tests in the same change, error paths included.
- A user-visible change adds a fragment under `changelog.d/`, not an edit to a changelog
  ([changelog.d/README.md](changelog.d/README.md)).
- This repository is public: keep vendor, customer and internal names out of it.

## Before you push

```bash
git fetch origin main
scripts/pre-push.sh
```

It checks what your branch changes against `origin/main`; `--plan` prints the steps without running them. The
pull request's CI runs the rest, and its required checks hold the merge. The commands for each part of the
repository are in [`CLAUDE.md`](CLAUDE.md#commands), which is the guide for people and coding agents working on
this repository.

## Pull requests from a fork

Two checks read a term list held in a repository secret, which a fork's pull request does not receive, so they fail
on it. A maintainer reads the diff and re-creates the change on a branch of this repository; you do not need to do
anything about those two red checks.

## Security

Do not report a vulnerability in an issue or a pull request: see [`SECURITY.md`](SECURITY.md).

#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Write the next release-set.json from a company release's pairing.json and the set before it
(evidencebook#1297, docs/design/one-release.md section 2.6, docs/RELEASE-SET.md).

    release_set_cut.py PAIRING PREVIOUS [--out FILE]

PAIRING is the release's pairing.json, verified first (the command is in docs/RELEASE-SET.md): this script reads it and
does not check its signature. From it come the `capsulectl` entry (tag, commit, the company's assets) and the core entry
(version, assets; its commit is the one its tag names). `capsule-cli` is dropped: the company release carries its
launchers. It also writes ``capsule-engine.engine_version``, the engine/go version plugin/go/go.mod pins at the release commit, and
refuses a pin whose tag lacks a change that engine/go has at that commit (its own CHANGELOG.md and README.md apart, which no binary holds; actionstate#3698).
Every other entry and the packs are PREVIOUS's, so change those by hand where the release moved them, then run
`release_set_drift.py manifest FILE --online`, which reads every entry live. It cuts and publishes nothing.
Exit 1 when the result is not a valid set, 2 when something cannot be read."""
from __future__ import annotations

import argparse
import copy
import json
import sys
from pathlib import Path

import release_set_drift as rsd


# engine/go's own two documents, at its root: no build reads them. A .md in an embedded folder is not one of them.
ENGINE_DOCS = ("CHANGELOG.md", "README.md")


def engine_differences(tagged: dict, released: dict) -> list[str]:
    """The engine/go files a build would take differently from the tag than from the release commit, given each
    side's {path below engine/go: object id}. release_plan.py refuses a release on the same comparison."""
    return sorted(p for p in set(tagged) | set(released) if p not in ENGINE_DOCS and tagged.get(p) != released.get(p))


def engine_pin(commit: str, remote: rsd.Remote) -> tuple[str, list[str]]:
    """(the engine version the release's binaries are built with, why the set cannot state it)."""
    repo = rsd.COMPANY_REPO
    text = remote.file(repo, commit, "plugin/go/go.mod").decode("utf-8", "replace")
    pin = rsd.gomod_version(text, rsd.ENGINE_MODULE)
    if pin is None:
        raise rsd.Cannot(f"plugin/go/go.mod at {commit} requires no {rsd.ENGINE_MODULE}")
    tag = f"engine/go/{pin}"
    if remote.tag_commit(repo, tag) is None:
        raise rsd.Cannot(f"{repo} has no tag {tag}, which plugin/go/go.mod at {commit} pins")
    tagged, released = remote.tree(repo, tag, "engine/go"), remote.tree(repo, commit, "engine/go")
    differs = engine_differences(tagged, released)
    if not differs:
        return pin, []
    return pin, [f"capsule-engine: the release pins engine/go {pin}, and engine/go at its commit {commit[:12]} differs from "
                 f"{tag} in {', '.join(differs[:5])}{' and more' if len(differs) > 5 else ''}"]


def cut(pairing: dict, previous: dict, remote: rsd.Remote) -> dict:
    try:
        core, tag, commit = pairing["core"], pairing["tag"], pairing["commit"]
        schema = pairing["schema"]
        assets = {o: {a["name"]: a["sha256"] for a in pairing["assets"] if a["origin"] == o} for o in ("company", "core")}
        core_tag, core_repo, core_version = core["release_tag"], core["repository"], core["version"]
    except (KeyError, TypeError) as exc:
        raise rsd.Cannot(f"pairing.json lacks {exc}") from exc
    if schema != rsd.PAIRING_SCHEMA:
        raise rsd.Cannot(f"pairing.json is {schema}, this script reads {rsd.PAIRING_SCHEMA}")
    core_commit = remote.tag_commit(core_repo, core_tag)
    if core_commit is None:
        raise rsd.Cannot(f"{core_repo} has no tag {core_tag}")
    out = copy.deepcopy(previous)
    out["release_set"] = previous["release_set"] + 1
    components = out["components"]
    components.pop("capsule-cli", None)
    components["capsulectl"] = {"repo": rsd.COMPANY_REPO, "tag": tag, "commit": commit, "release": True,
                                "assets": assets["company"]}
    components[rsd.CORE] = {"repo": core_repo, "tag": core_tag, "commit": core_commit,
                            "go_module": rsd.GO_MODULES[rsd.CORE], "go_version": core_version, "release": True,
                            "assets": assets["core"]}
    return out


def main(argv: list[str] | None = None, remote: rsd.Remote | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("pairing")
    ap.add_argument("previous")
    ap.add_argument("--out", help="write here instead of standard output")
    ns = ap.parse_args(argv)
    try:
        try:
            pairing = json.loads(Path(ns.pairing).read_text())
        except (OSError, ValueError) as exc:
            raise rsd.Cannot(f"cannot read {ns.pairing}: {exc}") from exc
        doc = cut(pairing, rsd.load_set(Path(ns.previous)), remote or rsd.Remote())
        pin, errs = engine_pin(doc["components"]["capsulectl"]["commit"], remote or rsd.Remote())
        doc["components"]["capsule-engine"]["engine_version"] = pin
        errs += rsd.check_set(doc) + rsd.pairing_errs(doc, pairing)
    except rsd.Cannot as exc:
        print(f"cannot cut: {exc}", file=sys.stderr)
        return 2
    if errs:
        print("\n".join(errs), file=sys.stderr)
        return 1
    text = json.dumps(doc, indent=2) + "\n"
    if ns.out:
        Path(ns.out).write_text(text)
    else:
        sys.stdout.write(text)
    return 0


if __name__ == "__main__":
    sys.exit(main())

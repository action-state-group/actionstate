#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Write the next release-set.json from a company release's pairing.json and the set before it
(evidencebook#1297, docs/design/one-release.md section 2.6, docs/RELEASE-SET.md).

    release_set_cut.py PAIRING PREVIOUS [--out FILE]

PAIRING is the release's pairing.json, verified first (the command is in docs/RELEASE-SET.md): this script reads it and
does not check its signature. From it come the `capsulectl` entry (tag, commit, the company's assets) and the core entry
(version, assets; its commit is the one its tag names). `capsule-cli` is dropped: the company release carries its
launchers. Every other entry and the packs are PREVIOUS's, so change those by hand where the release moved them, then run
`release_set_drift.py manifest FILE --online`, which reads every entry live. It cuts and publishes nothing.
Exit 1 when the result is not a valid set, 2 when something cannot be read."""
from __future__ import annotations

import argparse
import copy
import json
import sys
from pathlib import Path

import release_set_drift as rsd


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
        errs = rsd.check_set(doc) + rsd.pairing_errs(doc, pairing)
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

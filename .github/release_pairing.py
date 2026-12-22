#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Write `pairing.json`, the machine-readable pairing of one company release with the capsulectl it carries.

Design: docs/design/one-release.md 2.6. The field list is on #1628 (schema ``actionstate-pairing/1``).
The release workflow runs this after every asset is in ``dist`` and before the release is published; the
file is built from the build's own SHA256SUMS and the asset bytes, never typed::

    release_pairing.py --dist DIR --tag actionstate/v0.2.0 --commit SHA --core-version v0.1.5 \\
        [--cli-version v0.1.19 --cli-launcher capsulectl-result ...]

``origin`` of each asset: ``core`` (``capsulectl-<core>-<target>`` and its bundle), ``capsule_cli`` (the
named launchers at the capsule-cli version, and the plugins bundle), else ``company``. ``capsule_cli`` is
absent from a release that carries none of capsule-cli's binaries. Stdlib only.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import re
import sys
from pathlib import Path

SCHEMA = "actionstate-pairing/1"
SIGNER = {"repository": "action-state-group/actionstate", "workflow": ".github/workflows/release.yml"}
CORE = {"repository": "action-state-group/capsule-evidence", "workflow": ".github/workflows/capsulectl-release.yml"}
CAPSULE_CLI = {"repository": "action-state-group/capsule-cli", "workflow": ".github/workflows/release.yml"}
SEMVER = r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z]+(\.[0-9A-Za-z]+)*)?"
OUTPUT = "pairing.json"
ASSET_ORIGINS = ("company", "core", "capsule_cli")


class PairingError(Exception):
    pass


def sums(dist: Path) -> dict[str, str]:
    """SHA256SUMS as name -> sha256 (sha256sum's text and binary forms)."""
    path = dist / "SHA256SUMS"
    if not path.exists():
        raise PairingError(f"{path} does not exist")
    found: dict[str, str] = {}
    for line in path.read_text().splitlines():
        match = re.fullmatch(r"([0-9a-f]{64}) [ *](\S+)", line)
        if match is None:
            raise PairingError(f"SHA256SUMS line {line!r} is not `sha256  name`")
        if match[2] in found:
            raise PairingError(f"SHA256SUMS lists {match[2]} twice")
        found[match[2]] = match[1]
    return found


PACKAGES = Path(__file__).with_name("company-packages.json")


def attested_prefixes(path: Path) -> list[str]:
    """This repository's own release assets, as the `launchers` entry of company-packages.json names them."""
    try:
        found = json.loads(path.read_text())["launchers"]["attested_prefixes"]
    except (OSError, KeyError, ValueError) as exc:
        raise PairingError(f"{path}: no launchers.attested_prefixes ({exc})") from exc
    if not found or not all(isinstance(p, str) and p for p in found):
        raise PairingError(f"{path}: launchers.attested_prefixes is empty or malformed")
    return found


def tool(version: str, release_tag: str, repository: str, signer: dict, bundle: str) -> dict:
    return {"version": version, "release_tag": release_tag, "repository": repository, "signer": dict(signer), "bundle": bundle}


def origin_of(name: str, company_version: str, core_version: str, cli_version: str | None, cli_launchers: list[str],
              prefixes: list[str]) -> str:
    """The asset's origin, or a refusal. A company asset is `<prefix>v<V>` plus `-` or `.` or nothing, for a prefix
    the `launchers` entry of company-packages.json attests (`attested_prefixes`): a file that is neither the core's,
    a named capsule-cli launcher's nor that is not guessed to be ours, even when its version equals V."""
    if name == f"capsulectl-{core_version}.sigstore.json" or name.startswith(f"capsulectl-{core_version}-"):
        return "core"
    if cli_version and (name == f"capsulectl-plugins-{cli_version}.sigstore.json"
                        or any(name.startswith(f"{launcher}-{cli_version}-") for launcher in cli_launchers)):
        return "capsule_cli"
    if any(re.fullmatch(rf"{re.escape(prefix)}v{re.escape(company_version)}([.-].*)?", name) for prefix in prefixes):
        return "company"
    raise PairingError(f"{name}: not the core's, a named capsule-cli launcher's, or an attested company asset at v{company_version}")


def build(dist: Path, tag: str, commit: str, core_version: str, cli_version: str | None = None,
          cli_launchers: list[str] | None = None, prefixes: list[str] | None = None) -> dict:
    """The pairing of the release in `dist`. Refuses any value it cannot read from the build."""
    cli_launchers = cli_launchers or []
    prefixes = list(prefixes if prefixes is not None else attested_prefixes(PACKAGES))
    match = re.fullmatch(rf"actionstate/v({SEMVER})", tag)
    if match is None:
        raise PairingError(f"{tag!r} is not actionstate/v<version>")
    company_version = match[1]
    if not re.fullmatch(r"[0-9a-f]{40}", commit):
        raise PairingError(f"{commit!r} is not a 40-hex commit")
    if not re.fullmatch(rf"v{SEMVER}", core_version):
        raise PairingError(f"the core version {core_version!r} is not a v-prefixed release version")
    if core_version == f"v{company_version}":
        raise PairingError(f"the company version {company_version} equals the core's (the plan refuses V == C)")
    if cli_version is not None and not re.fullmatch(rf"v{SEMVER}", cli_version):
        raise PairingError(f"the capsule-cli version {cli_version!r} is not a v-prefixed release version")
    if bool(cli_version) != bool(cli_launchers):
        raise PairingError("--cli-version and --cli-launcher go together: capsule_cli is absent or complete")
    listed = sums(dist)
    present = sorted(p.name for p in dist.iterdir() if p.is_file() and p.name not in (OUTPUT, f"{OUTPUT}.sigstore.json"))
    if "SHA256SUMS" in present:
        present.remove("SHA256SUMS")
    if sorted(listed) != present:
        extra, missing = sorted(set(present) - set(listed)), sorted(set(listed) - set(present))
        raise PairingError(f"SHA256SUMS and {dist} disagree: unlisted {extra}, missing {missing}")
    assets = []
    for name in listed:  # SHA256SUMS order, which carries the upstream assets after this repository's
        actual = hashlib.sha256((dist / name).read_bytes()).hexdigest()
        if actual != listed[name]:
            raise PairingError(f"{name}: SHA256SUMS says {listed[name]}, the file is {actual}")
        assets.append({"name": name, "sha256": actual, "origin": origin_of(name, company_version, core_version, cli_version, cli_launchers, prefixes)})
    doc = {
        "schema": SCHEMA,
        "company_version": company_version,
        "tag": tag,
        "commit": commit,
        "signer": dict(SIGNER),
        "core": tool(core_version, f"capsulectl/{core_version}", CORE["repository"], CORE, f"capsulectl-{core_version}.sigstore.json"),
    }
    if cli_version:
        doc["capsule_cli"] = tool(cli_version, cli_version, CAPSULE_CLI["repository"], CAPSULE_CLI, f"capsulectl-plugins-{cli_version}.sigstore.json")
    doc["assets"] = assets
    problems = validate(doc)
    if problems:
        raise PairingError("; ".join(problems))
    return doc


def validate(doc: object) -> list[str]:
    """What a resolver may rely on: the shape of `actionstate-pairing/1`, and that each origin's bundle is among the assets."""
    if not isinstance(doc, dict):
        return ["not an object"]
    problems = []
    if doc.get("schema") != SCHEMA:
        problems.append(f"unknown schema {doc.get('schema')!r}")
        return problems
    for key, pattern in (("company_version", SEMVER), ("commit", r"[0-9a-f]{40}")):
        if not isinstance(doc.get(key), str) or re.fullmatch(pattern, doc[key]) is None:
            problems.append(f"{key} is missing or malformed")
    if doc.get("tag") != f"actionstate/v{doc.get('company_version')}":
        problems.append("tag is not actionstate/v<company_version>")
    names = {a.get("name") for a in doc.get("assets", []) if isinstance(a, dict)}
    trusted = {"signer": SIGNER, "core": CORE, "capsule_cli": CAPSULE_CLI}
    for key in ("signer", "core", "capsule_cli"):
        if key == "capsule_cli" and key not in doc:
            continue  # absent when the release carries none of capsule-cli's binaries
        value = doc.get(key)
        if not isinstance(value, dict):
            problems.append(f"{key} is missing")
            continue
        signer = value if key == "signer" else value.get("signer")
        if signer != trusted[key]:
            problems.append(f"{key}.signer is {signer!r}, not the identity {trusted[key]['repository']} {trusted[key]['workflow']}")
        if key != "signer":
            for field in ("version", "release_tag", "repository", "bundle"):
                if not isinstance(value.get(field), str) or not value[field]:
                    problems.append(f"{key}.{field} is missing")
            if value.get("bundle") not in names:
                problems.append(f"{key}.bundle {value.get('bundle')!r} is not among the assets")
            version = value.get("version")
            want = {"core": (f"capsulectl/{version}", trusted[key]["repository"], f"capsulectl-{version}.sigstore.json"),
                    "capsule_cli": (version, trusted[key]["repository"], f"capsulectl-plugins-{version}.sigstore.json")}[key]
            if (value.get("release_tag"), value.get("repository"), value.get("bundle")) != want:
                problems.append(f"{key}: release_tag, repository and bundle must be {want} for version {version}")
    assets = doc.get("assets")
    if not isinstance(assets, list) or not assets:
        problems.append("assets is missing or empty")
        return problems
    seen = set()
    for asset in assets:
        if not isinstance(asset, dict) or set(asset) != {"name", "sha256", "origin"}:
            problems.append(f"asset {asset!r} needs exactly name, sha256, origin")
            continue
        if asset["name"] in seen:
            problems.append(f"asset {asset['name']} is listed twice")
        seen.add(asset["name"])
        if not re.fullmatch(r"[0-9a-f]{64}", str(asset["sha256"])):
            problems.append(f"asset {asset['name']}: sha256 is malformed")
        if asset["origin"] not in ASSET_ORIGINS or (asset["origin"] == "capsule_cli" and "capsule_cli" not in doc):
            problems.append(f"asset {asset['name']}: origin {asset['origin']!r} is not one this release carries")
    return problems


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--dist", type=Path, required=True)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--core-version", required=True)
    parser.add_argument("--cli-version")
    parser.add_argument("--cli-launcher", action="append", default=[])
    parser.add_argument("--packages", type=Path, default=PACKAGES, help="company-packages.json, for the attested asset prefixes")
    args = parser.parse_args(argv)
    try:
        doc = build(args.dist, args.tag, args.commit, args.core_version, args.cli_version, args.cli_launcher,
                    attested_prefixes(args.packages))
    except (PairingError, OSError) as exc:
        print(f"refused: {exc}", file=sys.stderr)
        return 1
    (args.dist / OUTPUT).write_text(json.dumps(doc, indent=2) + "\n")
    print(f"wrote {args.dist / OUTPUT}: {len(doc['assets'])} assets")
    return 0


if __name__ == "__main__":
    sys.exit(main())

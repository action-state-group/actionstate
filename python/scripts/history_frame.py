# SPDX-License-Identifier: BSD-3-Clause
"""The History frame's instance documents (the company copy of ``history-frame-v0.md``, cited as HF).

Each instance of the frame pins one counting table and one wording pack, by the digests HF §6
lists. ``DIGESTS`` restates that list. ``load`` reads an instance's two documents from the directory its
caller gives (the ``docs`` argument, else ``HISTORY_FRAME_DOCS``), or from ``spec/history-frame/`` here
for a document that directory does not hold. It fails unless their digests are the listed ones and the
pack meets HF §5.3. The instance generators call it and then assert that each document equals, member for
member, the one their own constants and cases give (HF §6.3): when a document and the instance's text
disagree, the change that made them disagree is wrong, and the generator stops it.

Standard library only.
"""
from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
DOCS = ROOT / "spec" / "history-frame"
FRAME = "history-frame/0"

# HF §6 (the company copy of history-frame-v0.md): each instance identifier, its two documents and their digests (SHA-256 of UTF-8 of JCS).
FILES = {
    "standard_history/1": ("standard-history-1-table.json", "standard-history-1-pack.json"),
    "standard_history/2": ("standard-history-2-table.json", "standard-history-2-pack.json"),
    "standard_history/3": ("standard-history-3-table.json", "standard-history-3-pack.json"),
    "standard_history/4": ("standard-history-4-table.json", "standard-history-4-pack.json"),
    "standard_history/5": ("standard-history-5-table.json", "standard-history-5-pack.json"),
    "standard_history/6": ("standard-history-6-table.json", "standard-history-6-pack.json"),
    "standard_history/7": ("standard-history-7-table.json", "standard-history-7-pack.json"),
    "standard_history/8": ("standard-history-8-table.json", "standard-history-8-pack.json"),
    "standard_history/9": ("standard-history-9-table.json", "standard-history-9-pack.json"),
    "personal_history_basic/1": ("personal-history-basic-1-table.json", "personal-history-basic-1-pack.json"),
    "personal_history_outcome/1": ("personal-history-outcome-1-table.json", "personal-history-outcome-1-pack.json"),
    "inference-service-history/0": ("inference-service-history-0-table.json", "inference-service-history-0-pack.json"),
    "inference-service-history/1": ("inference-service-history-1-table.json", "inference-service-history-1-pack.json"),
    "inference-service-history/2": ("inference-service-history-2-table.json", "inference-service-history-2-pack.json"),
    "inference-service-history/3": ("inference-service-history-3-table.json", "inference-service-history-3-pack.json"),
    "inference-service-history/4": ("inference-service-history-4-table.json", "inference-service-history-4-pack.json"),
}
DIGESTS = {
    "standard_history/1": {
        "table": "31122b837d2bea44dd3f559ca90a69f666c146ebb3f1b4d9f7df1c1fd3d47c53",
        "pack": "dcea1ee99942d0b4dc78b380b63f7854964d132925de18fdeb30b336e9877b74",
    },
    "standard_history/2": {
        "table": "c18c28b9830440fddb0d2963c6731da698b019d00606e3f3e4205dfb34c48a1a",
        "pack": "212fa32bf4a5193f4161ecc86059cf4b79bac9af183350a1800a05834797a564",
    },
    "standard_history/3": {
        "table": "9672d76a964d863b50596a4c8f0fc8f7823fd157a30f225ec258c724b3d6b670",
        "pack": "86da7c4ec596e54cd289cd3df857e4cba32af50e1cba313f63bcd05b1d8ed802",
    },
    "standard_history/4": {
        "table": "38406ce224eaff3088759f07c0ec06fe63577bad742a60fdc86f6b5b7dec6bea",
        "pack": "b3c8273673decfaeb38945f5c90a3b99b0ac633a0a291c3acd2cc4e6703bc930",
    },
    "standard_history/5": {
        "table": "caa99362eedaf6b326540074aef49f5fb5b1772bc57f6293cdd4d08e9695f767",
        "pack": "012162aa88de462f70e2448c6f058c34e2f0b4fd960fc70d4f28a73b4798ff1a",
    },
    "standard_history/6": {
        "table": "13937c77ac451d25f4d9cc88384fd1e0383c1ae46c462e52b5e36d47a5586f4c",
        "pack": "b3825664b77f10f48095059cf182947b9bb75fa71776f20a73e8ce8e884fd183",
    },
    "standard_history/7": {
        "table": "7aa964a3329dd48e49d0f03d20cd9050fb7a44945f0003333d2bb051596dcc8e",
        "pack": "b4afe37f05f0ec574cf6a567de7c90c64b9a568ba63ba47b66bb762a6353cc95",
    },
    "standard_history/8": {
        "table": "b198141ef821574493b115428ae6c70cf9365a60db8284c65531d9993b8cff53",
        "pack": "6cdff8440189b839bd297e26939367f45950e8163c0ba77371b37ca528c55978",
    },
    "standard_history/9": {
        "table": "b631a312d93a198d9427c5f82b18023e92066609f38c18734c645eb82a49ad8f",
        "pack": "540f8fa0cfe3567209bf22a3b94a26add82bca79b15468ab631c7cb00b254967",
    },
    "personal_history_basic/1": {
        "table": "d7f17129d98f5b849c59fb4d906bc3e9c57ce13fe08d00433fbe09161125ebb1",
        "pack": "b3e4868affdaeede5eeadb0d909d4e4f665260d6a68a3c10896ab9a0abf6be60",
    },
    "personal_history_outcome/1": {
        "table": "a332d408c5ea2566b8f650769f92044c1b075c028cfcd64b112b626fc7b7e97c",
        "pack": "00dce14b0bfdda0187b274727dd34d7b6a8bd5d5bf3884b934f6840604fc6d47",
    },
    "inference-service-history/0": {
        "table": "3307e6f1e58759aea656b3e84afa8e21b00a14a260e5cc11513c379eb92c7057",
        "pack": "693ae7f8f259ec37bf9b177f6373c295d6a851abf359859e8e5a3e627d08ed82",
    },
    "inference-service-history/1": {
        "table": "591090aab054e05bec51d823c2d36645c637cd09baf81366af9bdb02ea9f5e7f",
        "pack": "d5f5c2f807335fdc8d003ae04fecc87bcdcbaad1ed54cb30f1c496901826718b",
    },
    "inference-service-history/2": {
        "table": "ed9d7e391d6b4a6118e4f6416b117bd1eb86250fb03a6ac8d0beee5503ca3ea6",
        "pack": "3c45ea22064380e4b8e67a52375fdaa68edfe4e7722f4f6e0ba68485295a8c79",
    },
    "inference-service-history/3": {
        "table": "7ef77065c13b95ab9ae69092042be8001fcea06265554407fefdc5f957566b17",
        "pack": "9e9158817caffb4a2edf6581493b94c2141a5254dc34a12ee5bebc8afdf8b8f2",
    },
    "inference-service-history/4": {
        "table": "811bcc541ed83d178cb0e6222f49dbd0b62c9374c9ddfa520fe2bc5659f7fa88",
        "pack": "ae1a6cd8348b94a088c8252eda688ac1621458c7f91abe5b1b1b2fbc3392fa39",
    },
}


def jcs(value: Any) -> bytes:
    """UTF-8 of RFC 8785 JCS for the value space of these documents: no numbers, ASCII member names."""
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"), sort_keys=True).encode("utf-8")


def json_digest(value: Any) -> str:
    return hashlib.sha256(jcs(value)).hexdigest()


def read(name: str, docs: Path | str | None = None) -> dict:
    given = docs or os.environ.get("HISTORY_FRAME_DOCS")
    path = Path(given) / name if given else None
    if path is None or not path.is_file():
        path = DOCS / name
    return json.loads(path.read_text(encoding="utf-8"))


def strings(value: Any) -> set[str]:
    """Every text string in ``value``: member names and string values, at every level."""
    if isinstance(value, str):
        return {value}
    if isinstance(value, dict):
        out = set(value)
        for v in value.values():
            out |= strings(v)
        return out
    if isinstance(value, list):
        out = set()
        for v in value:
            out |= strings(v)
        return out
    return set()


def header_ok(doc: dict, kind: str, instance: str) -> bool:
    return doc.get("document") == kind and doc.get("frame") == FRAME and doc.get("instance") == instance


def pack_form(table: dict, pack: dict, instance: str) -> bool:
    """HF §5.3: exactly the pack members, every string a non-empty text, and no string one that the
    instance's counting table carries (those are what its properties check)."""
    if set(pack) != {"document", "frame", "instance", "language", "strings"} or not header_ok(pack, "wording_pack",
                                                                                              instance):
        return False
    texts = pack["strings"]
    if not isinstance(texts, dict) or not texts or not all(isinstance(v, str) and v for v in texts.values()):
        return False
    carried = strings({k: v for k, v in table.items() if k not in ("document", "frame", "instance")})
    return not (set(texts.values()) & carried)


def load(instance: str, docs: Path | str | None = None) -> tuple[dict, dict]:
    """The instance's counting table and wording pack, checked against HF §6 and §5.3."""
    table_file, pack_file = FILES[instance]
    table, pack = read(table_file, docs), read(pack_file, docs)
    assert header_ok(table, "counting_table", instance), f"{table_file}: not {instance}'s counting table"
    assert json_digest(table) == DIGESTS[instance]["table"], f"{table_file}: digest is not the one HF §6 lists"
    assert json_digest(pack) == DIGESTS[instance]["pack"], f"{pack_file}: digest is not the one HF §6 lists"
    assert pack_form(table, pack, instance), f"{pack_file}: not a wording pack under HF §5.3"
    return table, pack


def header(kind: str, instance: str) -> dict:
    """HF §5.1's members of one document."""
    return {"document": kind, "frame": FRAME, "instance": instance}


def not_checked_when_accepted(accepted_statuses: list[dict], order: list[str]) -> list[str]:
    """The properties, in report order, that are ``NOT_CHECKED`` in some accepted case: what the
    vectors show the instance's ``may_be_not_checked`` to be (HF §4.5)."""
    seen = {k for statuses in accepted_statuses for k, v in statuses.items() if v == "NOT_CHECKED"}
    return [k for k in order if k in seen]


def accepted(statuses: dict, may_be_not_checked: list[str]) -> bool:
    """HF §4.5: every property ``PASS``, except that one the instance lists may be ``NOT_CHECKED``."""
    return all(v == "PASS" or (v == "NOT_CHECKED" and k in may_be_not_checked) for k, v in statuses.items())

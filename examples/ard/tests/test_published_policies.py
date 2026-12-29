"""Each policy kept in ``hosted/published-policies/`` is the bytes its file name's digest names."""
import hashlib
from pathlib import Path

KEPT = Path(__file__).resolve().parents[1] / "hosted" / "published-policies"

#: Every policy a hosted seller served before; none is ever dropped.
SERVED = [
    ("alder", "9d4f6f413314c0a9120820d584bd549a7183bd0ee17b5ed71d8bf7dc2544cd9b"),
    ("kestrel", "fc16a2a5645a6c416d87b96871c98040c9a6ab24b91b0a69d36a58b45fe1f5c4"),
]


def test_each_kept_policy_is_the_bytes_its_name_says():
    kept = sorted(KEPT.glob("*.json"))
    assert {p.stem for p in kept} >= {f"{seller}-{digest}" for seller, digest in SERVED}
    for p in kept:
        assert p.stem.rsplit("-", 1)[1] == hashlib.sha256(p.read_bytes()).hexdigest()

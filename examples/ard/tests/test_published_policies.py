"""Each policy kept in ``hosted/published-policies/`` is the bytes its file name's digest names."""
import hashlib
from pathlib import Path

KEPT = Path(__file__).resolve().parents[1] / "hosted" / "published-policies"


def test_each_kept_policy_is_the_bytes_its_name_says():
    kept = sorted(KEPT.glob("*.json"))
    assert kept
    for p in kept:
        assert p.stem.rsplit("-", 1)[1] == hashlib.sha256(p.read_bytes()).hexdigest()

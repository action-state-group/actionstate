# SPDX-License-Identifier: Apache-2.0
"""A return never approves a pause it did not expect (evidencebook#3066): it stops, and nothing is sealed or sent."""
import buyer
import desktop_server as ds
from test_scenario_b_tools import _paid_dock, _website, becket, world  # noqa: F401


def test_a_return_under_another_shop_id_is_the_persons_to_answer(becket, monkeypatch):  # noqa: F811
    s, _ = becket
    _paid_dock(s, monkeypatch, "fake", _website)
    # another shop on the same main domain: the check still offers to go on, so only the demo's own rule stops it
    monkeypatch.setattr(buyer, "payee", lambda me, seller: {"domain": "tallbrook.yzhang.io", "profile_id": "sparrow.yzhang.io"})
    out = ds.ard_return_item("Tallbrook", "used")
    assert out.startswith("REFUSED:") and "Nothing was returned" in out and "CHECK THIS" in out, out
    assert "return sent" not in out
    assert not s.maya.notes(ds.buyer_b.RETURNED) and not s.maya.notes(ds.buyer_b.RETURN_SENT)

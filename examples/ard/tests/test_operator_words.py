# SPDX-License-Identifier: Apache-2.0
"""Who the screens say runs a hosted seller: Action State for exactly our own domain only (Sherlock, Buzz eb735ab4)."""
import pytest

import screens


@pytest.mark.parametrize("domain,ours", [("yzhang.io", True), ("YZHANG.IO.", True), ("shops.example", False),
                                         ("yzhang.io.shops.example", False), ("xyzhang.io", False), ("a.yzhang.io", False)])
def test_only_our_own_sellers_are_said_to_be_run_by_action_state(monkeypatch, domain, ours):
    monkeypatch.setenv("ARD_DNSAID_DOMAIN", domain)
    note = screens.hosted_demo_note("kestrel")
    intro = screens.discovery_lines("dns-aid", domain, ["_index"], [], "", "", True)[1]
    behind = screens.hosted_build_mismatch("a" * 40, "b" * 40)
    assert ("run by Action State" in note and "run by Action State" in intro) is ours, (note, intro)
    if ours:
        assert behind.startswith("The hosted demo sellers") and behind.endswith(screens.HOSTED_SELLER_BEHIND)
        return
    assert note == (f"Seller found at {domain}, which is not one of Action State's demo sellers. Action State has not checked "
                    "who runs it. This is a demo purchase: payment is simulated and no money moves. Its history may include sample deals "
                    "made before anyone bought from it.")
    assert f"the sellers were found at {domain} and are not Action State's demo sellers" in intro
    assert behind.startswith(f"The sellers at {domain}") and f"it is the sellers at {domain} that need" in behind
    assert behind.endswith(f"Only whoever runs the sellers at {domain} can update them.")
    assert "Action State Group" not in behind and "demo sellers that" not in behind


def test_a_build_refusal_before_payment_names_another_domains_sellers(monkeypatch, tmp_path):
    from types import SimpleNamespace

    import buyer
    import link
    monkeypatch.setenv("ARD_DNSAID_DOMAIN", "shops.example")
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    monkeypatch.setattr(link, "links", {"maya": SimpleNamespace(endpoint=lambda s: "https://kestrel.shops.example/mcp")})
    monkeypatch.setattr(buyer, "local_deal_commit", lambda: "a" * 40)
    monkeypatch.setattr(buyer, "seller_build_commit", lambda origin: "b" * 40)
    text = buyer.hosted_problem(tmp_path, SimpleNamespace(name="maya", log=lambda _: None), "kestrel")
    assert text.startswith("This seller and your copy") and "the sellers at shops.example need updating" in text
    assert text.endswith("Only whoever runs the sellers at shops.example can update them.")
    assert "demo sellers" not in text and "Action State" not in text

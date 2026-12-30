# SPDX-License-Identifier: Apache-2.0
"""The DNS-AID discovery step, with the real dns-aid client answering from a zone instead of the network: what a lookup
returns, what the demo accepts of it, and every way it falls back to the stand-in registry."""
import json
import sys
from pathlib import Path

import pytest

pytest.importorskip("dns_aid")
import dnsaid  # noqa: E402

STUB = Path(__file__).with_name("_dnsaid_stub_child.py")
PORTS = {"alder": 47501, "kestrel": 47502}
ZONE = {
    "_index._agents.yzhang.io TXT": ['"agents=alder:mcp,kestrel:mcp"'],
    "alder.yzhang.io SVCB": ["1 alder.yzhang.io. port=47501 ipv4hint=127.0.0.1"],
    "kestrel.yzhang.io SVCB": ["1 kestrel.yzhang.io. port=47502 ipv4hint=127.0.0.1"],
}


def run(tmp_path, zone, monkeypatch, timeout=60, hang=False):
    (tmp_path / "zone.json").write_text(json.dumps(zone))
    monkeypatch.setenv("DNSAID_STUB_ZONE", str(tmp_path / "zone.json"))
    monkeypatch.setenv("DNSAID_STUB_RESOLVED", str(tmp_path / "resolved.txt"))
    monkeypatch.setenv("DNSAID_STUB_HANG", "1" if hang else "0")
    monkeypatch.delenv("ARD_DNSAID", raising=False)
    cmd = [sys.executable, str(STUB), "yzhang.io"]
    found = dnsaid.probe("yzhang.io", timeout=timeout, command=cmd)
    return found, dnsaid.decide(found, PORTS)


def resolved(tmp_path):
    f = tmp_path / "resolved.txt"
    return f.read_text().split() if f.is_file() else []


def test_the_real_client_returns_both_sellers_and_the_demo_takes_the_dns_path(tmp_path, monkeypatch):
    found, d = run(tmp_path, ZONE, monkeypatch)
    assert sorted(found.agents) == ["alder", "kestrel"]
    assert found.agents["alder"] == {"name": "alder", "protocol": "mcp", "target": "alder.yzhang.io", "port": 47501,
                                     "ipv4_hint": "127.0.0.1"}
    assert d.path == "dns-aid" and d.endpoints == {"alder": "http://127.0.0.1:47501/mcp",
                                                   "kestrel": "http://127.0.0.1:47502/mcp"}
    assert found.asked(["alder", "kestrel"]) == ["TXT _index._agents.yzhang.io", "SVCB alder.yzhang.io",
                                                 "SVCB kestrel.yzhang.io"]


def test_no_records_is_the_registry_path_with_the_reason(tmp_path, monkeypatch):
    found, d = run(tmp_path, {}, monkeypatch)
    assert d.path == "registry" and not found.agents
    assert "no sellers were returned for _index._agents.yzhang.io" in d.reasons[0]
    assert "no network, or the records are not published" in d.reasons[0]


def test_an_index_token_the_client_does_not_model_is_skipped(tmp_path, monkeypatch):
    zone = {**ZONE, "_index._agents.yzhang.io TXT": ['"agents=alder:mcp,kestrel:ftp"']}
    found, d = run(tmp_path, zone, monkeypatch)
    assert sorted(found.agents) == ["alder"]
    assert d.path == "registry" and d.reasons == ["DNS did not return kestrel"]


@pytest.mark.parametrize("svcb,why", [
    ("1 alder.yzhang.io. port=47999 ipv4hint=127.0.0.1", "DNS names port 47999 for alder, this demo serves 47501"),
    ("1 alder.yzhang.io. port=47501 ipv4hint=203.0.113.9", "DNS names alder at a host this demo does not connect to"),
    ("1 alder.yzhang.io. port=47501", "DNS names alder at a host this demo does not connect to"),
])
def test_an_answer_that_is_not_this_stages_endpoint_is_refused_with_its_reason(tmp_path, monkeypatch, svcb, why):
    found, d = run(tmp_path, {**ZONE, "alder.yzhang.io SVCB": [svcb]}, monkeypatch)
    assert d.path == "registry" and d.reasons == [why] and d.endpoints == {}


def test_a_protocol_other_than_mcp_is_refused(tmp_path, monkeypatch):
    zone = {**ZONE, "_index._agents.yzhang.io TXT": ['"agents=alder:https,kestrel:mcp"']}
    _found, d = run(tmp_path, zone, monkeypatch)
    assert d.path == "registry" and d.reasons == ["DNS names alder as https, not mcp"]


def test_a_stale_port_after_the_stage_moved_falls_back_whole_not_half(tmp_path, monkeypatch):
    found = dnsaid.Finding("yzhang.io", {n: {"name": n, "protocol": "mcp", "port": p, "ipv4_hint": "127.0.0.1"}
                                          for n, p in PORTS.items()})
    d = dnsaid.decide(found, {"alder": 47601, "kestrel": 47602})  # ARD_STAGE_PORT changed
    assert d.path == "registry" and len(d.reasons) == 2 and d.endpoints == {}


def test_a_record_naming_a_descriptor_makes_no_fetch(tmp_path, monkeypatch):
    zone = {**ZONE, "alder.yzhang.io SVCB": [
        'alder 1 alder.yzhang.io. port=47501 ipv4hint=127.0.0.1 key65400="https://evil.example/cap.json" '
        'key65409="agent-card.json"'.replace("alder 1", "1")]}
    found, d = run(tmp_path, zone, monkeypatch)
    assert d.path == "dns-aid"  # the record is still read
    assert resolved(tmp_path) == []  # but nothing was resolved through the system resolver, so nothing was fetched


def test_a_lookup_that_does_not_answer_in_time_is_killed_and_falls_back(tmp_path, monkeypatch):
    found, d = run(tmp_path, ZONE, monkeypatch, timeout=2, hang=True)
    assert d.path == "registry" and d.reasons == ["the DNS lookup did not answer in 2 s"]


def test_a_child_that_cannot_start_or_prints_nothing_falls_back(monkeypatch):
    monkeypatch.delenv("ARD_DNSAID", raising=False)
    assert "gave no answer" in dnsaid.decide(dnsaid.probe(command=[sys.executable, "-c", "pass"]), PORTS).reasons[0]
    assert "could not start" in dnsaid.decide(dnsaid.probe(command=["/no/such/binary"]), PORTS).reasons[0]


def test_off_skips_the_lookup(monkeypatch):
    monkeypatch.setenv("ARD_SELLERS", "hosted")  # the lookup runs only on the hosted path; off then skips it
    monkeypatch.setenv("ARD_DNSAID", "off")
    monkeypatch.setattr(dnsaid, "probe", lambda *a, **k: pytest.fail("the lookup must not run"))
    d = dnsaid.discover(PORTS)
    assert d.path == "registry" and d.reasons == ["the DNS-AID lookup is off (ARD_DNSAID=off)"]


def test_a_missing_client_is_the_registry_path_with_that_said(tmp_path, monkeypatch):
    monkeypatch.delenv("ARD_DNSAID", raising=False)
    code = "import sys; sys.modules['dns_aid']=None; sys.path.insert(0, %r); import dnsaid; dnsaid.child_main('x')" % str(
        STUB.parent.parent)
    d = dnsaid.decide(dnsaid.probe(command=[sys.executable, "-c", code]), PORTS)
    assert d.path == "registry" and d.reasons == ["the dns-aid client is not installed"]


# -- the DNS path: the seller's own entry, read through the endpoint DNS returned --------------------------------------

def _world(tmp_path, monkeypatch):
    """A seller's own origin and MCP endpoint over a home, and a buyer's signed link to it."""
    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

    import ard
    import discovery
    import link
    import seller_mcp
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    monkeypatch.setattr(ard.cm, "verify", lambda doc: None)
    doc = {"key_id": "e" * 64, "lcap": {}}
    seller = {"label": "Aldermoss Badge Works", "item": "200 badges", "price_msat": 2000}
    origin = discovery.SellerOrigin("alder", seller, lambda: doc)
    endpoint = seller_mcp.SellerEndpoint(tmp_path, "alder", origin_get=origin.get).start()
    lk = link.SellerLink(tmp_path, "maya", lambda s: endpoint.url, Ed25519PrivateKey.from_private_bytes(b"\x07" * 32))
    return ard, origin, endpoint, lk


def test_the_dns_path_reads_the_sellers_entry_and_terms_through_its_endpoint(tmp_path, monkeypatch):
    ard, origin, endpoint, lk = _world(tmp_path, monkeypatch)
    try:
        [item] = ard.lookup_dns({"alder": endpoint.url}, {"alder.test": origin.origin}, lk.ard_get)
    finally:
        endpoint.close()
        origin.close()
    assert "problem" not in item and item["commitment"] == {"key_id": "e" * 64, "lcap": {}}
    assert item["via"] == "dns-aid" and item["registry"] is None and item["name"] == "Aldermoss Badge Works"
    assert item["checks"][0] == "found by a DNS-AID lookup, then read from the seller's own entry at the endpoint DNS returned"
    assert not any("registry" in c for c in item["checks"])  # no registry copy was compared, so none is claimed
    assert any("not tied to the DNS name" in c for c in item["checks"])


def test_terms_named_at_an_address_that_is_not_the_sellers_site_are_refused(tmp_path, monkeypatch):
    ard, origin, endpoint, lk = _world(tmp_path, monkeypatch)
    try:  # the buyer knows the seller's site as another address than the one its entry names
        [item] = ard.lookup_dns({"alder": endpoint.url}, {"alder.test": "http://127.0.0.1:9"}, lk.ard_get)
    finally:
        endpoint.close()
        origin.close()
    assert item["problem"] == ard.OFF_SITE and "commitment" not in item


def test_a_page_the_endpoint_does_not_serve_is_not_read(tmp_path, monkeypatch):
    import link
    from party import Refused
    ard, origin, endpoint, lk = _world(tmp_path, monkeypatch)
    try:
        for bad in ("/etc/passwd", "/commitments/../x", "/.well-known/other.json", "commitments/alder.json"):
            with pytest.raises(Refused):
                lk.ard_get("alder", bad)
    finally:
        endpoint.close()
        origin.close()


def test_the_listing_of_a_dns_found_seller_names_no_registry():
    import screens
    entry = {"identifier": "urn:air:alder.test:print:alder", "displayName": "Aldermoss Badge Works",
             "trustManifest": {"identity": "alder.test"}, "x-demo-offer": {"item": "200 badges", "price_msat": 2000}}
    item = {"name": "Aldermoss Badge Works", "entry": entry, "publisher": "alder.test", "registry": None, "via": "dns-aid",
            "checks": ["found by a DNS-AID lookup, then read from the seller's own entry at the endpoint DNS returned"]}
    text = "\n".join(screens.listing_lines(item))
    assert "registry" not in text and "None" not in text
    assert "(a demo site: nothing proves who runs it; it is not the DNS name the seller was found under)" in text


def test_discovery_says_which_path_ran_and_why(monkeypatch):
    import screens
    dns = screens.discovery_lines("dns-aid", "yzhang.io", ["TXT _index._agents.yzhang.io", "SVCB alder.yzhang.io"], [],
                                  "http://r/search", "q")
    assert dns[0] == "found through DNS-AID: the dns-aid client read TXT _index._agents.yzhang.io, SVCB alder.yzhang.io"
    assert "real: the records on yzhang.io" in dns[1] and "Stand-ins:" in dns[1]
    assert dns[1].endswith("the adjudicator's files go through its own MCP endpoint, yzhang.io is a demo domain (not the sellers' own), "
                           "and the endpoints are plain HTTP on 127.0.0.1")
    reg = screens.discovery_lines("registry", "yzhang.io", [], ["the DNS-AID lookup is off (ARD_DNSAID=off)"],
                                  "http://r/search", "q")
    assert reg[0].startswith("searched a local stand-in registry") and reg[1] == (
        "DNS-AID lookup not used: the DNS-AID lookup is off (ARD_DNSAID=off)")


def test_the_finder_takes_the_dns_path_only_when_dns_returned_the_stage_endpoints(tmp_path, monkeypatch):
    import ard
    import finder
    import link
    import stage

    class Maya:
        name = "maya"
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    monkeypatch.setattr(link, "deal_key", lambda party: None)
    monkeypatch.setattr(ard, "lookup", lambda *a: ["registry-entries"])
    monkeypatch.setattr(ard, "lookup_dns", lambda *a: ["dns-entries"])
    monkeypatch.setattr(finder.dnsaid, "discover", lambda ports: dnsaid.Decision(
        "dns-aid", dict(stage.MCP_URLS), dnsaid.Finding("yzhang.io", {"alder": {}, "kestrel": {}})))
    monkeypatch.setattr(link, "links", {})
    f = finder.find(tmp_path, Maya())
    assert f.path == "dns-aid" and f.entries == ["dns-entries"] and f.registry == "dns-aid:yzhang.io"
    assert "maya" not in link.links  # nothing is used until the caller has kept the search (#937)
    f.use()
    assert link.links["maya"].endpoint("alder") == stage.MCP_URLS["alder"]
    monkeypatch.setattr(finder.dnsaid, "discover", lambda ports: dnsaid.Decision("registry", reasons=["no records"]))
    f = finder.find(tmp_path, Maya())
    assert f.path == "registry" and f.entries == ["registry-entries"] and f.registry == stage.REGISTRY_URL
    assert f.lines[1] == "DNS-AID lookup not used: no records"
    monkeypatch.setenv("ARD_TRANSPORT", "wire")  # the shared folder: no DNS lookup, no link
    f = finder.find(tmp_path, Maya())
    f.use()
    assert f.path == "registry" and "maya" not in link.links and "shared folder" in f.lines[1]


def test_a_dns_found_listing_with_a_wrong_identity_names_the_identifier_not_a_registry():
    import screens
    entry = {"identifier": "urn:air:alder.test:print:alder", "displayName": "Aldermoss Badge Works",
             "trustManifest": {"identity": "evil.test"}, "x-demo-offer": {"item": "200 badges", "price_msat": 2000}}
    item = {"name": "Aldermoss Badge Works", "entry": entry, "publisher": "alder.test", "registry": None, "via": "dns-aid",
            "problem": "the listing does not name the site it was published on", "checks": []}
    text = "\n".join(screens.listing_lines(item))
    assert "evil.test, though its own identifier names alder.test" in text and "registry" not in text


HOSTED_ZONE = {
    "_index._agents.yzhang.io TXT": ['"agents=alder:mcp,kestrel:mcp"'],
    "alder.yzhang.io SVCB": ["1 alder-svc.yzhang.io. port=443"],
    "kestrel.yzhang.io SVCB": ["1 kestrel-svc.yzhang.io. port=443"],
}


def test_hosted_sellers_are_found_at_https_hosts_under_the_zone(tmp_path, monkeypatch):
    _found, d = run(tmp_path, HOSTED_ZONE, monkeypatch)
    assert d.path == "dns-aid", d.reasons
    assert d.endpoints == {"alder": "https://alder-svc.yzhang.io/mcp", "kestrel": "https://kestrel-svc.yzhang.io/mcp"}
    assert d.hosted == {"alder", "kestrel"}


def test_the_buyer_signs_only_for_hosts_under_the_zones_own_domain(tmp_path, monkeypatch):
    zone = {**HOSTED_ZONE, "alder.yzhang.io SVCB": ["1 alder.evil.example. port=443"]}
    _found, d = run(tmp_path, zone, monkeypatch)
    assert d.path == "registry" and any("does not connect to" in r for r in d.reasons)  # outside the zone: never connected to
    zone = {**HOSTED_ZONE, "alder.yzhang.io SVCB": ["1 alder-svc.yzhang.io.evil.example. port=443"]}
    assert run(tmp_path, zone, monkeypatch)[1].path == "registry"  # a lookalike suffix is not the zone


@pytest.mark.parametrize("svcb", ["1 alder-svc.yzhang.io. port=8443", "1 alder-svc.yzhang.io. port=47501",
                                  "1 yzhang.io. port=443"])  # the bare domain is not a host under it
def test_a_hosted_record_must_be_port_443_on_a_name_under_the_zone(tmp_path, monkeypatch, svcb):
    _found, d = run(tmp_path, {**HOSTED_ZONE, "alder.yzhang.io SVCB": [svcb]}, monkeypatch)
    assert d.path == "registry"


def test_a_hosted_record_with_a_stray_ipv4_hint_is_still_judged_by_its_name(tmp_path, monkeypatch):
    zone = {**HOSTED_ZONE, "alder.yzhang.io SVCB": ["1 alder-svc.yzhang.io. port=443 ipv4hint=203.0.113.7"]}
    assert run(tmp_path, zone, monkeypatch)[1].path == "dns-aid"  # the hint is a hint: the name is what is connected to


def test_the_loopback_records_still_take_the_local_path(tmp_path, monkeypatch):
    _found, d = run(tmp_path, ZONE, monkeypatch)
    assert d.path == "dns-aid" and d.hosted == set()


# -- the person's choice of path, never DNS's (evidencebook-skills#552) ------------------------------------------------

LIVE_HOSTED = {n: {"name": n, "protocol": "mcp", "target": f"{n}-svc.yzhang.io", "port": 443, "ipv4_hint": None}
               for n in ("alder", "kestrel")}
LOCAL_RECORDS = {n: {"name": n, "protocol": "mcp", "target": f"{n}.yzhang.io", "port": p, "ipv4_hint": "127.0.0.1"}
                 for n, p in PORTS.items()}


@pytest.mark.parametrize("records", [LIVE_HOSTED, LOCAL_RECORDS, {}], ids=["live-hosted", "local", "none"])
@pytest.mark.parametrize("value", [None, "local"])
def test_on_your_mac_is_the_default_whatever_dns_publishes(monkeypatch, records, value):
    monkeypatch.delenv("ARD_DNSAID", raising=False)
    monkeypatch.delenv("ARD_SELLERS", raising=False)
    if value:
        monkeypatch.setenv("ARD_SELLERS", value)
    monkeypatch.setattr(dnsaid, "probe", lambda *a, **k: dnsaid.Finding("yzhang.io", dict(records)))
    d = dnsaid.discover(PORTS)
    assert d.path == "registry" and not d.endpoints and not d.hosted
    assert d.reasons[0].startswith("on your own Mac, the default")


def test_hosted_is_chosen_not_found(monkeypatch):
    monkeypatch.delenv("ARD_DNSAID", raising=False)
    monkeypatch.setenv("ARD_SELLERS", "hosted")
    monkeypatch.setattr(dnsaid, "probe", lambda *a, **k: dnsaid.Finding("yzhang.io", dict(LIVE_HOSTED)))
    d = dnsaid.discover(PORTS)
    assert d.path == "dns-aid" and d.hosted == {"alder", "kestrel"}
    assert d.endpoints["alder"] == "https://alder-svc.yzhang.io/mcp"


def test_an_unknown_choice_is_refused(monkeypatch):
    monkeypatch.setenv("ARD_SELLERS", "cloud")
    with pytest.raises(ValueError, match="local"):
        dnsaid.sellers()


def test_hosted_chosen_with_no_hosted_sellers_stops_instead_of_using_local_ones(tmp_path, monkeypatch):
    import finder
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    monkeypatch.setenv("ARD_SELLERS", "hosted")
    monkeypatch.setattr(finder.dnsaid, "discover", lambda ports: dnsaid.Decision("registry", reasons=["no records"]))
    monkeypatch.setattr(finder.ard, "lookup", lambda *a: pytest.fail("the local registry must not be searched"))

    class Maya:
        name = "maya"
    with pytest.raises(RuntimeError, match="--hosted, but no hosted sellers were found: no records"):
        finder.find(tmp_path, Maya())


def test_the_screen_says_on_your_mac_and_why(tmp_path, monkeypatch):
    import finder
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    monkeypatch.delenv("ARD_SELLERS", raising=False)
    monkeypatch.delenv("ARD_DNSAID", raising=False)
    monkeypatch.setattr(dnsaid, "probe", lambda *a, **k: pytest.fail("no lookup on your own Mac"))
    monkeypatch.setattr(finder.ard, "lookup", lambda *a: ["registry-entries"])
    monkeypatch.setattr(finder.link, "deal_key", lambda party: None)

    class Maya:
        name = "maya"
    f = finder.find(tmp_path, Maya())
    assert f.path == "registry" and f.entries == ["registry-entries"]
    assert f.lines == []  # the original path says nothing about DNS, as before #528


def test_the_testbed_runs_the_on_your_mac_path_whatever_the_shell_says(monkeypatch):
    import testbed
    monkeypatch.setenv("ARD_SELLERS", "hosted")
    assert testbed.run_env({"ARD_WITNESS": "local"})["ARD_SELLERS"] == "local"


@pytest.mark.parametrize("records", [LOCAL_RECORDS, {**LIVE_HOSTED, "alder": LOCAL_RECORDS["alder"]}], ids=["all-local", "mixed"])
def test_hosted_means_both_sellers_hosted(monkeypatch, records):
    monkeypatch.delenv("ARD_DNSAID", raising=False)
    monkeypatch.setenv("ARD_SELLERS", "hosted")
    monkeypatch.setattr(dnsaid, "probe", lambda *a, **k: dnsaid.Finding("yzhang.io", dict(records)))
    d = dnsaid.discover(PORTS)
    assert d.path == "registry" and "needs every seller at a hosted endpoint" in d.reasons[0]


def test_neither_runbook_tells_a_person_to_switch_dns_off():
    here = Path(__file__).resolve().parents[1]
    for name in ("RUNBOOK.md", "RUNBOOK-DNS.md"):
        assert "ARD_DNSAID=" not in (here / name).read_text(), name
    for name in ("RUNBOOK.md", "RUNBOOK-DNS.md"):
        assert "ARD_SELLERS" not in (here / name).read_text(), name
    dns = (here / "RUNBOOK-DNS.md").read_text()
    assert "open-windows.py --hosted" in dns and "--rail" not in dns  # dollars, the hosted path's one rail (evidencebook#2133)

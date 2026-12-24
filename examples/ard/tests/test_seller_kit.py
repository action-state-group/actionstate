# SPDX-License-Identifier: Apache-2.0
"""The seller kit (examples/ard/seller-kit, evidencebook#1744): its DNS records are the ones the buyer takes, and its
compose file keeps each seller's state apart from the seed's work directory."""
import sys
from pathlib import Path

import pytest
import yaml

ARD = Path(__file__).resolve().parents[1]
KIT = ARD / "seller-kit"
sys.path.insert(0, str(KIT))

import dns_records  # noqa: E402
import dnsaid  # noqa: E402


def test_the_records_are_what_the_buyer_takes_as_two_hosted_sellers():
    records = dns_records.records("Kit.Example.com.", ip="203.0.113.7")
    assert records[0] == '_index._agents.kit.example.com.  TXT    "agents=alder:mcp,kestrel:mcp"'
    found = dnsaid.Finding("kit.example.com")
    for line in records:
        name, kind, *value = line.split()
        if kind == "SVCB":
            seller = name.split(".")[0]
            found.agents[seller] = {"name": seller, "protocol": dnsaid.PROTOCOL, "target": value[1],
                                    "port": int(value[2].split("=")[1]), "ipv4_hint": None}
    decision = dnsaid.decide(found, {"alder": 1, "kestrel": 2})
    assert decision.path == "dns-aid" and decision.hosted == {"alder", "kestrel"}
    assert decision.endpoints["alder"] == "https://alder-svc.kit.example.com/mcp"
    assert [r.split()[1:] for r in records[3:]] == [["A", "203.0.113.7"]] * 2


def test_an_ipv6_address_and_a_cname():
    assert dns_records.records("example.com", ip="2001:db8::1")[-1].split()[1] == "AAAA"
    assert dns_records.records("example.com", cname="Box.example.net.")[-1].split()[1:] == ["CNAME", "box.example.net."]


@pytest.mark.parametrize("args", [{"zone": "nodot", "ip": "203.0.113.7"}, {"zone": "example.com"},
                                  {"zone": "example.com", "ip": "203.0.113.7", "cname": "a.example.com"},
                                  {"zone": "example.com", "ip": "not-an-address"}, {"zone": "example.com", "cname": "x"}])
def test_records_that_could_not_work_are_refused(args):
    with pytest.raises(ValueError):
        dns_records.records(**args)


def test_only_each_sellers_own_store_is_kept():
    compose = yaml.safe_load((KIT / "compose.yaml").read_text())
    services = compose["services"]
    for name in ("alder", "kestrel"):
        for service in (services[name], services[f"seed-{name}"]):
            env = service["environment"]
            assert service["volumes"] == [f"{name}:{env['ARD_HOSTED_STORE_DIR']}"]
            # the seed's work directory, with the throwaway buyer's and adjudicator's keys, is in no volume
            assert not env["ARD_HOSTED_ROOT"].startswith(env["ARD_HOSTED_STORE_DIR"])
        assert services[f"seed-{name}"]["command"] == ["seed", name]
        assert services[name]["command"] == ["serve", name]
        assert services[name]["environment"]["ARD_HOSTED_ORIGIN"].startswith(f"https://{name}-svc.")
        assert "ports" not in services[name]
    assert services["proxy"]["ports"] == ["80:80", "443:443"]


def test_the_proxy_serves_exactly_the_two_hosts_and_the_readme_names_what_is_missing():
    caddy = (KIT / "Caddyfile").read_text()
    for name in ("alder", "kestrel"):
        assert f"{name}-svc.{{$ZONE}} {{" in caddy and f"reverse_proxy {name}:8080" in caddy
    readme = (KIT / "README.md").read_text()
    for missing in ("Taking disputes (off by default)", "No warranty claim or return", "No inbox", "Action State", "`alder.test` or `kestrel.test`"):
        assert missing in readme
    for needed in ("docker compose version", "docker buildx version", "brew install docker-compose docker-buildx",
                   "--origin https://", "--out tree", "--source kestrel="):
        assert needed in readme

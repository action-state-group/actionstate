# SPDX-License-Identifier: Apache-2.0
"""The DNS-AID discovery step: Maya's agent finds the sellers in DNS, with the real dns-aid-core client.

The client (``dns-aid`` 0.28.1, infobloxopen/dns-aid-core; this was written against its source at that version) reads
the zone's index, the TXT record ``_index._agents.<domain>`` (``agents=name:proto,...``), then each seller's SVCB record
at the flat owner ``<name>.<domain>``, and returns what the records say: the protocol, the target, the port and the
``ipv4hint``. This module runs that lookup, decides whether what came back is the demo's two sellers at the addresses
this stage serves them at, and says so either way. It never connects to anything DNS names: the buyer uses an endpoint
only when its host is 127.0.0.1 (a seller of this demo runs on this computer) and its port is the one the stage serves
that seller's endpoint on (:data:`stage.MCP_PORTS`); any other answer sends the demo down today's path, the stand-in
registry, with the reason.

The lookup runs in a child process (``python dnsaid.py --probe <domain>``): the client reads a ``cap`` or ``well-known``
URL from a record and would fetch it, so the child replaces that fetch with one that fetches nothing before it asks, and
the parent kills it at :data:`TIMEOUT_S`. Nothing is shared with this process, so overlapping lookups cannot affect each
other and a slow one leaves nothing running.

The person's choice of path (evidencebook-skills#552), never DNS's, is ``open-windows.py --hosted``, which passes it on as ``ARD_SELLERS=hosted`` (an internal variable no guide shows): unset or ``local`` is the on-your-Mac
path (every role on this computer, the stand-in registry, no lookup acts on the run, so what the zone publishes cannot change
it); ``hosted`` runs the lookup and takes the sellers it returns. ``ARD_DNSAID=off`` skips the lookup (the tests set it);
``ARD_DNSAID_DOMAIN`` names the zone (default :data:`DOMAIN`)."""
from __future__ import annotations

import json
import os
import re
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path

ENV_OFF, ENV_DOMAIN, ENV_SELLERS = "ARD_DNSAID", "ARD_DNSAID_DOMAIN", "ARD_SELLERS"
DOMAIN = "yzhang.io"
TIMEOUT_S = 10
CLIENT = "dns-aid 0.28.1 (dns-aid-core)"
#: What a seller's record must say for the demo to use it: the endpoint speaks MCP, on this computer.
PROTOCOL, HOST = "mcp", "127.0.0.1"
#: The names the lookup asks, for the screen: the index and each seller's own record (the client's own query shape).
INDEX_NAME = "_index._agents"


def domain(env=None) -> str:
    """The zone, from ``env`` (default: this process's environment)."""
    return (os.environ if env is None else env).get(ENV_DOMAIN) or DOMAIN


def sellers() -> str:
    """The path the person chose: ``local`` (the default) or ``hosted``. Anything else is refused, never guessed."""
    v = (os.environ.get(ENV_SELLERS) or "local").strip().lower()
    if v not in ("local", "hosted"):
        raise ValueError(f"{ENV_SELLERS}={v!r}: use local (every role on this Mac, the default) or hosted")
    return v


def enabled() -> bool:
    return os.environ.get(ENV_OFF, "on").lower() not in ("off", "0", "no", "false")


@dataclass
class Finding:
    """What the lookup returned: each agent the records name, or why there is none."""
    domain: str
    agents: dict[str, dict] = field(default_factory=dict)  # name -> {protocol, target, port, ipv4_hint}
    reason: str = ""  # why there is nothing to use ("" when agents is not empty)

    def asked(self, names: list[str]) -> list[str]:
        """The records the lookup is set to ask for, in the form the screen names them (not an observed query log)."""
        return [f"TXT {INDEX_NAME}.{self.domain}"] + [f"SVCB {n}.{self.domain}" for n in names]


# -- the child process ----------------------------------------------------------------------------------------------

def child_main(dom: str) -> None:
    """Run the client against ``dom`` and print what it found as JSON. Run in a child: see the module's text."""
    import asyncio

    try:
        from dns_aid import discover
        from dns_aid.core import discoverer
    except ImportError:
        print(json.dumps({"error": "the dns-aid client is not installed"}))
        return

    async def no_fetch(*_a, **_k):  # a record's cap / well-known URL is never fetched: the demo reads no capability document
        return None

    discoverer.fetch_cap_document = no_fetch
    try:
        result = asyncio.run(discover(dom, enrich_endpoints=False, allow_legacy=False))
    except Exception as exc:  # noqa: BLE001 -- any failure of the lookup is "no usable answer"
        print(json.dumps({"error": f"the lookup failed: {type(exc).__name__}"}))
        return
    print(json.dumps({"agents": [{"name": a.name, "protocol": getattr(a.protocol, "value", str(a.protocol)),
                                  "target": a.target_host, "port": a.port, "ipv4_hint": a.ipv4_hint}
                                 for a in result.agents]}))


def probe(dom: str | None = None, timeout: float = TIMEOUT_S, command: list[str] | None = None) -> Finding:
    """Look the zone up with the real client, in a child process killed at ``timeout``. ``command`` replaces the child
    (a test's, which answers from a zone file instead of the network)."""
    dom = dom or domain()
    found = Finding(dom)
    cmd = command or [sys.executable, str(Path(__file__).resolve()), "--probe", dom]
    try:
        run = subprocess.run(cmd, capture_output=True, text=True, timeout=timeout, stdin=subprocess.DEVNULL, check=False)
    except subprocess.TimeoutExpired:
        found.reason = f"the DNS lookup did not answer in {int(timeout)} s"
        return found
    except OSError as exc:
        found.reason = f"the DNS lookup could not start ({exc.__class__.__name__})"
        return found
    try:
        out = json.loads(run.stdout.strip().splitlines()[-1])
    except (ValueError, IndexError):
        found.reason = "the DNS lookup gave no answer"
        return found
    if "error" in out:
        found.reason = out["error"]
        return found
    for a in out.get("agents", []):
        if isinstance(a, dict) and isinstance(a.get("name"), str):
            found.agents[a["name"]] = a
    if not found.agents:
        found.reason = f"no sellers were returned for {INDEX_NAME}.{dom} (no network, or the records are not published)"
    return found


# -- the decision ---------------------------------------------------------------------------------------------------

@dataclass
class Decision:
    """Which way the demo goes: ``dns-aid`` (the sellers' endpoints, as DNS returned them) or ``registry`` (today's
    path, the stand-in registry), and why."""
    path: str
    endpoints: dict[str, str] = field(default_factory=dict)  # seller -> MCP endpoint URL, on the DNS path
    finding: Finding | None = None
    reasons: list[str] = field(default_factory=list)  # why the registry path, one plain line each
    hosted: set[str] = field(default_factory=set)  # the sellers whose endpoint is a hosted one (https, under the zone's domain)


HOSTED_PORT = 443
_HOSTNAME = re.compile(r"[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+")


def hosted_target(agent: dict, domain: str) -> str | None:
    """The host of a hosted seller's record, or None when the record is not one. Hosted means the record names an MCP endpoint at
    port 443 on a host under the zone's own domain (``alder-svc.yzhang.io`` in ``yzhang.io``): the buyer signs every request with
    its deal key, so it connects only where the zone's owner points it, never to a host outside the zone."""
    target = str(agent.get("target") or "").lower().rstrip(".")
    if agent.get("port") != HOSTED_PORT or not _HOSTNAME.fullmatch(target):
        return None
    return target if target.endswith("." + domain.lower().rstrip(".")) else None


def decide(found: Finding, ports: dict[str, int]) -> Decision:
    """The DNS path only when DNS returned every seller of the demo (``ports``: seller -> the port the stage serves its
    endpoint on) as an MCP endpoint on this computer at exactly that port; otherwise the registry path, with the
    reason for each seller that did not meet it."""
    if not found.agents:
        return Decision("registry", finding=found, reasons=[found.reason or "DNS returned nothing"])
    why, urls, hosted = [], {}, set()
    for name, port in ports.items():
        a = found.agents.get(name)
        if a is None:
            why.append(f"DNS did not return {name}")
        elif a.get("protocol") != PROTOCOL:
            why.append(f"DNS names {name} as {a.get('protocol')}, not {PROTOCOL}")
        elif a.get("ipv4_hint") != HOST:
            target = hosted_target(a, found.domain)
            if target is None:
                why.append(f"DNS names {name} at a host this demo does not connect to")
            else:  # a hosted seller: a host under the zone's own domain, over HTTPS
                urls[name] = f"https://{target}/mcp"
                hosted.add(name)
        elif a.get("port") != port:
            why.append(f"DNS names port {a.get('port')} for {name}, this demo serves {port}")
        else:
            urls[name] = f"http://{HOST}:{port}/mcp"
    if why:
        return Decision("registry", finding=found, reasons=why)
    return Decision("dns-aid", urls, found, hosted=hosted)


def discover(ports: dict[str, int], command: list[str] | None = None) -> Decision:
    """The step. On your Mac (the default, ``ARD_SELLERS`` unset or ``local``) nothing is looked up: the registry path, with the
    choice and the records' state said. ``hosted``: look the zone up and decide. ``ARD_DNSAID=off`` is the registry path with that said."""
    local = Path(__file__).resolve().parent / "handrun" / "local.json"  # SCRATCH BRANCH ONLY: the sellers on this Mac
    if sellers() == "hosted" and local.is_file():
        urls = json.loads(local.read_text())["endpoints"]
        return Decision("dns-aid", urls, Finding(domain()), hosted=set(urls))
    if sellers() == "local":
        return Decision("registry", reasons=[f"on your own Mac, the default ({ENV_SELLERS} unset or local): every role runs on this "
                                              f"computer and no DNS lookup is made; open-windows.py --hosted looks the sellers up in DNS-AID instead"])
    if not enabled():
        return Decision("registry", reasons=[f"the DNS-AID lookup is off ({ENV_OFF}=off)"])
    d = decide(probe(command=command), ports)
    if d.path == "dns-aid" and d.hosted != set(ports):  # the hosted path is the hosted sellers, both: never a mix with sellers on this Mac
        return Decision("registry", finding=d.finding, reasons=[
            f"--hosted needs every seller at a hosted endpoint, and DNS did not name {', '.join(sorted(set(ports) - d.hosted))} as one"])
    return d


if __name__ == "__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "--probe":
        child_main(sys.argv[2])
    else:
        sys.exit("usage: dnsaid.py --probe <domain>")

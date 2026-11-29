# SPDX-License-Identifier: Apache-2.0
"""A stand-in for the child process of dnsaid.probe in the tests: the REAL dns-aid client, answering from a zone given as
JSON ({"<name> <TYPE>": ["rdata text", ...]}) instead of the network, and recording every name it tries to resolve through
the system resolver (a descriptor fetch would) in the file named by ``DNSAID_STUB_RESOLVED``."""
import json
import os
import socket
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

import dns.rdata
import dns.rdataclass
import dns.rdatatype
import dns.resolver
import dns.asyncresolver

ZONE = json.loads(Path(os.environ["DNSAID_STUB_ZONE"]).read_text())
LOG = Path(os.environ["DNSAID_STUB_RESOLVED"])


class Resolver:
    async def resolve(self, name, rtype="A", *a, **k):
        key = f"{str(name).rstrip('.').lower()} {rtype}"
        if os.environ.get("DNSAID_STUB_HANG") == "1":
            import asyncio
            await asyncio.sleep(60)
        if key not in ZONE:
            raise dns.resolver.NXDOMAIN() if f"{str(name).rstrip('.').lower()} " not in " ".join(ZONE) else dns.resolver.NoAnswer()
        return [dns.rdata.from_text(dns.rdataclass.IN, dns.rdatatype.from_text(rtype), t) for t in ZONE[key]]


dns.asyncresolver.Resolver = Resolver
real = socket.getaddrinfo


def spy(host, *a, **k):
    with LOG.open("a") as f:
        f.write(f"{host}\n")
    return real(host, *a, **k)


socket.getaddrinfo = spy

import dnsaid  # noqa: E402

dnsaid.child_main(sys.argv[1])

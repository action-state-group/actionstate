#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Prints the DNS records that let the demo buyer find your two sellers by DNS-AID (HOST.md)::

    python3 dns_records.py --zone example.com --ip 203.0.113.7
    python3 dns_records.py --zone example.com --cname host.example.net

The buyer asks ``TXT _index._agents.<zone>`` and then ``SVCB <seller>.<zone>``, and takes a seller only at port 443 on a
host under the zone itself."""
from __future__ import annotations

import argparse
import ipaddress
import re
import sys

SELLERS = ("alder", "kestrel")  # both: the buyer takes the DNS path only when the zone names every seller
_HOST = re.compile(r"[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+")


def records(zone: str, ip: str | None = None, cname: str | None = None) -> list[str]:
    zone = zone.lower().rstrip(".")
    if not _HOST.fullmatch(zone):
        raise ValueError(f"not a domain name: {zone!r}")
    if bool(ip) == bool(cname):
        raise ValueError("give one of --ip (the host's public address) or --cname (its name)")
    if ip:
        addr = ipaddress.ip_address(ip)
        point = ("A" if addr.version == 4 else "AAAA", str(addr))
    else:
        target = cname.lower().rstrip(".")
        if not _HOST.fullmatch(target):
            raise ValueError(f"not a host name: {cname!r}")
        point = ("CNAME", target + ".")
    out = [f'_index._agents.{zone}.  TXT    "agents={",".join(f"{s}:mcp" for s in SELLERS)}"']
    out += [f"{s}.{zone}.  SVCB   1 {s}-svc.{zone}. port=443" for s in SELLERS]
    out += [f"{s}-svc.{zone}.  {point[0]:<6} {point[1]}" for s in SELLERS]
    return out


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(description="Print the DNS records for your two sellers.")
    p.add_argument("--zone", required=True, help="your domain, or a subdomain you control")
    p.add_argument("--ip", help="the host's public IPv4 or IPv6 address")
    p.add_argument("--cname", help="the host's own name, instead of an address")
    a = p.parse_args(argv)
    try:
        print("\n".join(records(a.zone, a.ip, a.cname)))
    except ValueError as exc:
        print(f"dns_records: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())

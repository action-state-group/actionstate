# What your host must run and expose

This page lists everything the two demo sellers need from you.

## Run

- A Linux host (or a Mac with Docker) with Docker and its Compose and buildx plugins (README.md, "Set up", says how to
  check and get them). amd64 and arm64 both work.
- The containers in `compose.yaml`: the two sellers and a TLS proxy (Caddy).

## Expose

| Direction | Port | For |
|---|---|---|
| In | 443 | the buyer's signed requests, and each seller's public pages |
| In | 80 | Caddy's certificate check (HTTP-01) and the redirect to 443 |
| Out | 443 | the witness at `witness.agentactioncapsule.org`, run by Action State, which time-stamps each seller's checkpoints: it receives hashes, log sizes and times only, never what a deal says |
| Out | 443 | Caddy's certificate authority (`letsencrypt.org`); while the image builds, GitHub, `mirror.gcr.io` and PyPI |
| Out | 80 | Debian's package mirror, while the image builds |
| Out | 443 | only with `ARD_ADJUDICATOR_URL` set: the adjudicator at that address, which the buyer runs and which receives the seller's full records of a disputed deal |

Nothing else. The sellers' own port (8080) stays inside Docker.

## DNS

The buyer finds the sellers by DNS-AID under one zone you control. Print your records with
`python3 dns_records.py --zone <your zone> --ip <your host's public address>`:

| Name | Type | Value |
|---|---|---|
| `_index._agents.<zone>` | TXT | `agents=alder:mcp,kestrel:mcp` |
| `alder.<zone>` | SVCB | `1 alder-svc.<zone>. port=443` |
| `kestrel.<zone>` | SVCB | `1 kestrel-svc.<zone>. port=443` |
| `alder-svc.<zone>` | A (or CNAME) | your host |
| `kestrel-svc.<zone>` | A (or CNAME) | your host |

Both sellers are needed: the buyer takes this path only when the zone names both. A CAA record, if your zone has one, must
allow the certificate authority Caddy uses (`letsencrypt.org`).

## Certificates (Caddy)

Caddy gets and renews the certificates itself once the A records point at your host and ports 80 and 443 reach it: leave
`KIT_TLS` empty in `.env`, start the kit, and watch `docker compose logs proxy` until both names have a certificate.

## Keys

Each seller's signing key is made inside its seed container and stays in that seller's Docker volume (`alder`,
`kestrel`), with its book. No key is printed, and none leaves your host. Back up the two volumes to keep the sellers'
identities; deleting a volume and seeding again makes a new seller with a new key.

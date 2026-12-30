# Host the demo sellers yourself

This kit runs the seller side of the ARD demo, Aldermoss and Kestrelwick, on your own host and your own domain. A buyer on another
computer finds them through DNS and deals with them on a **simulated** payment rail: no goods exist and no money moves.
The sellers hold their own keys and books. There is no buyer, adjudicator or demo window in the kit.

[HOST.md](HOST.md) lists what your host must run and expose.

## Set up

You need git, Python 3, Docker with its Compose and buildx plugins, and a domain (or subdomain) whose DNS you control.
Check the two plugins; each command prints a version:

```bash
docker compose version
docker buildx version
```

Docker Desktop includes both. With a Docker from Homebrew (for example with colima) run
`brew install docker-compose docker-buildx`, then point Docker at Homebrew's plugin folder: add this key to
`~/.docker/config.json`, keeping what is there (`brew info docker-compose` prints your folder; it differs on Intel Macs):

```json
"cliPluginsExtraDirs": ["/opt/homebrew/lib/docker/cli-plugins"]
```

Without buildx, Compose builds the same image more than once at the same time and can fill the disk. The image is about
3.4 GB; allow about 8 GB of free Docker disk for the build.

The commands build the clone's `main`; to build a fixed version, `git checkout <commit>` first.

```bash
git clone https://github.com/action-state-group/actionstate.git
cd actionstate/examples/ard/seller-kit
cp .env.example .env    # set ZONE to your domain; leave KIT_TLS empty for public certificates
export DEMO_SHA=$(git rev-parse HEAD)
docker compose build
python3 dns_records.py --zone <your zone> --ip <your host's public address>
```

Publish the records it prints at your DNS provider (TXT, SVCB and A, AAAA or CNAME; [HOST.md](HOST.md) lists them; any
TTL). Your host must be reachable on ports 80 and 443. Before `up -d`, check that the addresses answer, or Caddy cannot get
certificates: `dig +short alder-svc.<your zone>` and `dig +short kestrel-svc.<your zone>` (add `AAAA` for IPv6 records).

Seed each seller, once. A seed makes the seller's key and a short sample history, takes several minutes and ends with
`alder: base published` (or `kestrel:`). It refuses to run again for a seller that already has one.

```bash
docker compose run --rm seed-alder
docker compose run --rm seed-kestrel
docker compose up -d
```

Check from another computer:

```bash
curl https://alder-svc.<your zone>/health                  # ok
curl https://alder-svc.<your zone>/.well-known/ard.json    # JSON with one entry, "Aldermoss Badge Works"
```

The same two for `kestrel-svc` show "Kestrelwick Badge Works". The first request can fail while Caddy is still getting the
certificate; `docker compose logs proxy` shows its progress.

## The buyer's side

The buyer runs the demo's hosted path with your zone. Follow [RUNBOOK-DNS.md](../RUNBOOK-DNS.md), with
`export ARD_DNSAID_DOMAIN=<your zone>` set first in the terminal that runs its commands. The buyer's build of the deal
software must match the sellers': both take it from a release set. `curl https://alder-svc.<your zone>/build.json` names
the sellers' set (`release-set:`), and the buyer's `demo.py seed --hosted` compares the builds and stops on a difference.
Your sellers run the set that `examples/release-set.pin` names in your clone. On a difference, first see which side is
behind: the buyer runs the release set-up again, never with `--main`. If the sellers are the older side (if you checked out a
fixed commit, run `git checkout main` first):

```bash
git pull
export DEMO_SHA=$(git rev-parse HEAD)
docker compose build
docker compose up -d
```

The sellers keep their keys.

For your zone the buyer's screens do not say Action State runs the sellers: they name your domain and say Action State
has not checked who runs them.

## Taking disputes (off by default)

A dispute needs an adjudicator your sellers can reach. The buyer runs it: on their own host, with `demo.py run --hosted`
and `ARD_ADJUDICATOR_URL=https://<their name>/mcp` set, behind a TLS proxy that passes that name to the adjudicator's
port (`ARD_STAGE_PORT` + 22, 47503 by default) with the Host header unchanged, and `/adjudicator/rules` to
`ARD_STAGE_PORT`.

The buyer's name needs its own DNS record, an A, AAAA or CNAME pointing at the buyer's host (no SVCB, and
`dns_records.py` does not print it), and ports 80 and 443 open there for the proxy's certificate. With Caddy running on
the buyer's host itself, this Caddyfile is the whole proxy:

```
<their name> {
	handle /adjudicator/rules {
		reverse_proxy 127.0.0.1:47481
	}
	handle {
		reverse_proxy 127.0.0.1:47503
	}
}
```

These are the default ports; if you set `ARD_STAGE_PORT`, use that port and that port + 22.

To take disputes:

1. Put the same `ARD_ADJUDICATOR_URL` in `.env` and run `docker compose up -d`.
2. On a deal whose agreement names the adjudicator at that address, both sellers take a dispute. Kestrelwick records a
   delivery of 150 of 200 (the demo's short delivery); Aldermoss ships in full. On every other deal, both ship in full and
   take none.

When a deal is disputed, the seller sends that adjudicator its full records of that deal, including its copy of the
buyer's. The buyer runs this adjudicator, so it is not independent of them: set this only for a buyer you trust. A ruling
against a seller counts on the History card it shows every buyer. The adjudicator's private key stays on the buyer's
host.

## Keeping it

- Restarting or rebuilding the containers keeps each seller's key and book.
- `docker compose down` keeps the volumes. `docker compose down --volumes` deletes both sellers for good.

## What this kit does not do yet

- **No warranty claim or return.** The sellers refuse both.
- **No inbox.** Every file goes by a direct call, so both sides must be online for a purchase or a dispute to finish
  ([#3247](https://github.com/action-state-group/actionstate/issues/3247)).
- **The sellers keep test names.** Each seller's own entry identifies it as `alder.test` or `kestrel.test`, because the
  demo buyer accepts only that name, and the kit has no setting for it. A public listing under your own domain is a
  separate static tree that you build and host yourself, with [`../listing/build.py`](../listing/README.md) (Python
  3.12 or later and the `cryptography` package), from this folder:

  ```bash
  ARD_EVIDENCEBOOK="$(git rev-parse --show-toplevel)" python3 ../listing/build.py \
    --origin https://<the tree's host> --publisher <your domain> --out tree \
    --source alder=https://alder-svc.<your zone> --source kestrel=https://kestrel-svc.<your zone>
  ```

  The publisher is the origin's host or its parent domain. The tree lists the sellers under its own made-up names
  (Aldermoss and Kestrelwick Badge Works).
- **Both sellers, under one zone.** You cannot host one of them alone.

These are tracked in [#1744](https://github.com/action-state-group/actionstate/issues/1744).

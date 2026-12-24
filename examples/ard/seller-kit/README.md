# Host the demo sellers yourself

This kit runs the seller side of the ARD demo, Alder and Kestrel, on your own host and your own domain. A buyer on another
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
`brew install docker-compose docker-buildx`, then point Docker at Homebrew's plugin folder by adding the
`cliPluginsExtraDirs` line that `brew info docker-compose` prints to `~/.docker/config.json`. Without buildx, Compose
builds the same image more than once at the same time and can fill the disk.

```bash
git clone https://github.com/action-state-group/actionstate.git
cd actionstate/examples/ard/seller-kit
cp .env.example .env    # set ZONE to your domain
export DEMO_SHA=$(git rev-parse HEAD)
docker compose build
python3 dns_records.py --zone <your zone> --ip <your host's public address>
```

Publish the records it prints. Then seed each seller, once. A seed makes the seller's key and a short sample history, and
takes several minutes. It refuses to run again for a seller that already has one.

```bash
docker compose run --rm seed-alder
docker compose run --rm seed-kestrel
docker compose up -d
```

Check from another computer:

```bash
curl https://alder-svc.<your zone>/health                  # ok
curl https://alder-svc.<your zone>/.well-known/ard.json    # the seller's own entry
```

## The buyer's side

The buyer runs the demo's hosted path with your zone. Follow [RUNBOOK-DNS.md](../RUNBOOK-DNS.md), with
`export ARD_DNSAID_DOMAIN=<your zone>` set first in the terminal that runs its commands. The buyer's build of the deal
software must match the sellers': both take it from the same release set.

## Keeping it

- Restarting or rebuilding the containers keeps each seller's key and book.
- `docker compose down` keeps the volumes. `docker compose down --volumes` deletes both sellers for good.

## What this kit does not do yet

- **No dispute.** The sellers refuse a dispute, and a buyer on this path starts no adjudicator.
- **No inbox.** Every file goes by a direct call, so both sides must be online.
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
- **The buyer's screens say the sellers are run by Action State.** They say so for every seller on this path, yours too.
- **Both sellers, under one zone.** You cannot host one of them alone.

These are tracked in [#1744](https://github.com/action-state-group/actionstate/issues/1744).

# Host the demo sellers yourself

This kit runs the seller side of the ARD demo, Alder and Kestrel, on your own host and your own domain. A buyer on another
computer finds them through DNS and deals with them on a **simulated** payment rail: no goods exist and no money moves.
The sellers hold their own keys and books. There is no buyer, adjudicator or demo window in the kit.

[HOST.md](HOST.md) lists what your host must run and expose.

## Set up

You need git, Docker with the Compose plugin, and a domain (or subdomain) whose DNS you control.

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

- **No dispute.** A buyer cannot raise a problem against these sellers: the adjudicator runs on the buyer's own computer,
  which your host cannot reach, and both sides refuse a dispute on this path.
- **No inbox.** Every file goes by a direct call, so both sides must be online.
- **The History card is the one signed into the seller's commitment at seed time**, not a live view.
- **The buyer's screens say the sellers are run by Action State.** They say so for every seller on this path, yours too.
- **Both sellers, under one zone.** You cannot host one of them alone.

These are tracked in [#1744](https://github.com/action-state-group/actionstate/issues/1744).

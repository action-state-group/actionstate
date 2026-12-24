# A static, read-only listing of the demo sellers

`build.py` writes the files that let a public ARD registry find the hosted demo sellers. It publishes nothing: putting the
tree on a host, and telling a registry about it, are separate steps taken by the person who operates the listing.

All of them are **fictional demo sellers**: two of conference badges, listed by default, and two of scenario B (a dock
seller, and a seller of refurbished docks and used laptops), added with `--source`. Their history is sample history and the
payment rail is simulated: no goods exist and no money moves.

## Build

It reads the two hosted sellers over HTTPS. From a checkout of this repository, with Python 3.12 or later and the
`cryptography` package:

```bash
export ARD_EVIDENCEBOOK="$(git rev-parse --show-toplevel)"
cd "$ARD_EVIDENCEBOOK/examples/ard/listing"
python3 build.py --origin https://demo.example.ai --publisher demo.example.ai --out tree
```

`--publisher` is the domain inside each identifier (`urn:air:<publisher>:<kind>:<name>`, kind being `print`, `docks` or `refurb`): the origin's host or its
parent.
Pick one you will keep, because the identifiers name it.

The two scenario B sellers are added by naming where each is served:

```bash
python3 build.py --origin https://demo.example.ai --publisher demo.example.ai --out tree \
  --source tallbrook=https://tallbrook.example.ai --source sparrow=https://sparrow.example.ai
```

They are listed as `brackwillow` (Brackwillow Desk Supply) and `marlowick` (Marlowick Refurb). Give `--check` the same
`--source` arguments.

The tree holds:

| Path | What it is |
|---|---|
| `.well-known/ai-catalog.json`, `.well-known/ard.json` | The same ARD manifest (spec version 1.0) with one entry per seller |
| `commitments/aldermoss.json`, `commitments/kestrelwick.json` | Each seller's signed `evidence-commitment/1`, byte for byte as the seller serves it |
| `commitments/policies/*.json` | The disclosure policy each commitment names |
| `robots.txt` | The `Agentmap` line that points at the catalog |

Serve `ai-catalog.json` as `application/ai-catalog+json` and `ard.json` as `application/ard+json`, over HTTPS.

## Keep it current

The sellers' own hosts stay the source. After a seller is republished or replaced, check the tree and rebuild it:

```bash
python3 build.py --check tree     # names each stale file, and exits 1 when there is one
```

The check compares the commitments and policy files. It does not compare the entry text, so rebuild after changing
`build.py`.

## What the listing does not do

A visitor can find a seller and verify its signed commitment and policy. They cannot trade with it from this listing: the
commitment's `ask.endpoint` is `ard:stage`, the demo buyer's own name for it. The History card inside each commitment is
the one the seller signed when it was published, not a live one.

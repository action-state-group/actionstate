# SPDX-License-Identifier: Apache-2.0
"""Who is in the demo and what they sell: the facts every process reads, in one place."""
from __future__ import annotations

import json
import os
import re
import sys
from pathlib import Path

import yaml

sys.path.append(str(Path(__file__).resolve().parents[2] / "compiler"))
import disclosure_pack  # noqa: E402  the pack compiler's disclosure kind

#: Which demo this process runs (evidencebook#1818): ``a``, Maya buying badges from Alder and Kestrel (the default), or
#: ``b``, Becket buying from Tallbrook and Sparrow, which agree off their listings from their owners' offer-terms files
#: (``scenario_b/``). Read once at import, like every fact here.
SCENARIO_ENV = "ARD_SCENARIO"
SCENARIO = "b" if os.environ.get(SCENARIO_ENV) == "b" else "a"
_B = SCENARIO == "b"

#: What the buyer asks for (their words, sealed as each deal's intent).
ASK = ("I need a USB4 laptop dock by Thursday." if _B else
       "I need 200 conference badges by Friday, under $300." if os.environ.get("ARD_RAIL") == "ucp" else
       "I need 200 conference badges by Friday, under 3,000 msat.")

#: Each seller's own file (``sellers/<name>.yaml``, #299): its label, its offer, its deal terms pack and what it discloses.
SELLERS_DIR = Path(__file__).resolve().parent / "sellers"
#: What each seller's own delivery record says when it ships: the run's story, not a term the seller offers. Kestrel ships
#: 150 of the 200 badges, and its own delivery record says so: the dispute in deal 1 rests on that record.
#: In full: what every seller ships on the hosted guest path, where a guest cannot dispute (Sherlock2, 2026-12-01, buzz
#: 48e910c1, evidencebook-skills#693): a short delivery with no recourse would show a broken purchase, not the mechanism.
FULL_SHIP = ("delivered:badges_200_of_200", "200 of 200 badges")
SHIPS = {"alder": FULL_SHIP,
         "kestrel": ("partial:badges_150_of_200", "150 of 200 badges")}
#: What a seller's own delivery record states on the delivered row, beside its words (Sherlock2, 2026-11-25, buzz 4ec88700):
#: Kestrel states its delivery not met, so the adjudicator rules on Kestrel's own signed word, without a person
#: (evidencebook ``xdealv1.DecideCase``; evidencebook-skills#416). Alder states its rows in a statement of its own.
STATES = {"kestrel": {"delivered": "not_met"}}
#: Scenario B's shipments: Tallbrook's dock in full; Sparrow's used laptop with the battery reading it shipped at, the
#: figure its warranty row is held to (evidencebook#1818 issuecomment-7742495225). Neither states a row unmet.
SHIPS_B = {"tallbrook": ("delivered:dock_1_of_1", "1 of 1 dock"),
           "sparrow": ("delivered:laptop_1_of_1_battery_91", "1 used laptop, battery at 91%")}
#: What a scenario B seller ships of each product it lists: Sparrow also lists the dock, and a dock sold ships a dock
#: (Codex on #1920). A product not named here ships as SHIPS_B says.
SHIPS_B_PRODUCT = {("sparrow", "dock-usb4"): SHIPS_B["tallbrook"]}
#: Scenario B's catalog stand-in, with the terms each listing carries beside its title and price.
CATALOG_B = Path(__file__).resolve().parent / "scenario_b" / "catalog.yaml"
DISCLOSES = ("pack", "subjects", "derivations", "human_gated", "answers_within")


#: A product id: what the stage's catalog route serves (``stage.CATALOG_PATH``).
PRODUCT_ID = re.compile(r"[a-z0-9-]+")
#: The catalog stand-in (evidencebook-skills#382): each seller's products, their titles and prices.
CATALOG = Path(__file__).resolve().parent / "catalog.yaml"


class UnlistedProduct(ValueError):
    """A seller's file offers a product its catalog does not list (the one refusal a hand-started countersigner reads around)."""


def catalog(path: Path = CATALOG) -> dict[str, dict[str, dict]]:
    """``{seller: {product id: {title, price_msat}}}``, refused unless every product has a title and a price > 0."""
    c = yaml.safe_load(path.read_text()) or {}
    products = c.get("products") if isinstance(c, dict) else None
    try:
        ok = isinstance(c, dict) and set(c) == {"products"} and isinstance(products, dict) and all(
            isinstance(items, dict) and items and all(
                isinstance(pid, str) and PRODUCT_ID.fullmatch(pid) is not None and isinstance(p, dict) and set(p) == {"title", "price_msat"}
                and isinstance(p["title"], str) and p["title"] and type(p["price_msat"]) is int and p["price_msat"] > 0
                for pid, p in items.items())
            for items in products.values())
    except TypeError:
        ok = False
    if not ok:
        raise ValueError(f"{path}: needs products: <seller>: <product id (a-z, 0-9, -)>: title and price_msat > 0, only")
    return products


def listed_products() -> dict[str, dict[str, dict]]:
    """What the sellers list: the dollar run's (``ARD_RAIL=ucp``) from each seller's own UCP catalog, so the main run never reads
    ``catalog.yaml`` (evidencebook#2011); the older runs' from the catalog stand-in."""
    if os.environ.get("ARD_RAIL") == "ucp":
        from ucp import catalog as ucp_catalog

        # only ids the stage's catalog route can serve (PRODUCT_ID): UCP accepts others, the route would answer none
        return {seller: {pid: p for pid, p in cat.listed().items() if PRODUCT_ID.fullmatch(pid)}
                for seller, cat in ucp_catalog.demo_catalogs().items()}
    return catalog()


def offered_products() -> dict[str, dict[str, dict]]:
    """The products the sellers' own files offer, with the title and price they list: what the stage's catalog route serves and the
    catalog's screen shows (whichever run: the stand-in's other products are not the sellers')."""
    return {n: {s["product"]: {"title": s["item"], "price_msat": s["price_msat"]}} for n, s in SELLERS.items()}


def listings_b(path: Path = CATALOG_B) -> dict[str, dict[str, dict]]:
    """Scenario B's catalog whole: each product's title, price, condition, listed terms and any note a person reads."""
    return (yaml.safe_load(path.read_text()) or {}).get("products") or {}


def catalog_b(path: Path = CATALOG_B) -> dict[str, dict[str, dict]]:
    """Scenario B's catalog as :func:`catalog` reads one: each product's title and price (its other listed terms are
    the offer's, read by ``seller_b.listed``)."""
    products = listings_b(path)
    return {s: {pid: {"title": p["title"], "price_msat": p["price_msat"]} for pid, p in items.items()}
            for s, items in products.items()}


#: The pack home (``packs/<name>/``), where a seller's deal terms pack lives.
PACKS_DIR = Path(__file__).resolve().parents[2] / "packs"
#: A deal pack's id, which names its folder (compiler/deal_pack.py).
PACK_NAME = re.compile(r"[a-z][a-z0-9_-]*")


def terms_pack_ref(pack: str, seller_file_path: Path) -> dict[str, str]:
    """What the offer's delivery row owes under, naming the deal terms pack ``pack`` (evidencebook-skills#948): its id, version
    and definition digest, read from the committed ``packs/<pack>/compiled/compiled.json``. Nothing is compiled here."""
    bad = f"{seller_file_path}: terms_pack {pack!r}"
    if not isinstance(pack, str) or not PACK_NAME.fullmatch(pack):
        raise ValueError(f"{bad} is not a pack folder name (a-z, 0-9, - and _)")
    compiled = PACKS_DIR / pack / "compiled" / "compiled.json"
    try:
        c = json.loads(compiled.read_text())
        pack_id, _, version = c["contract_ref"].partition("@")
        digest, scope = c["definition_digest"], c["scope"]
        ok = (scope == "deal" and pack_id == pack and re.fullmatch(r"\d+\.\d+\.\d+", version) is not None
              and re.fullmatch(r"[0-9a-f]{64}", digest) is not None)
    except (OSError, ValueError, KeyError, TypeError, AttributeError) as exc:
        raise ValueError(f"{bad}: cannot read {compiled}: {exc}") from None
    if not ok:
        raise ValueError(f"{bad}: {compiled} is not that deal terms pack")
    return {"terms_pack_id": pack_id, "terms_pack_version": version, "terms_pack_digest": digest}


def disclosure_policy(pack: str, seller_file_path: Path) -> dict:
    """The ``disclosure-pack/0`` member the seller signs as its disclosure policy (evidencebook-skills#949): what the
    compiler makes of ``packs/<pack>/pack-source.yaml``, so nothing read from the compiled file reaches the signer and
    whatever the compiler refuses (all a signer must refuse, compiler/disclosure_pack.py) is never signed. The committed
    ``compiled/compiled.json``, which a reader opens, must be byte for byte that."""
    bad = f"{seller_file_path}: discloses.pack {pack!r}"
    if not isinstance(pack, str) or not PACK_NAME.fullmatch(pack):
        raise ValueError(f"{bad} is not a pack folder name (a-z, 0-9, - and _)")
    folder = PACKS_DIR / pack
    try:
        source = yaml.safe_load((folder / "pack-source.yaml").read_text())
        compiled = (folder / "compiled" / "compiled.json").read_bytes()
    except (OSError, ValueError, yaml.YAMLError) as exc:
        raise ValueError(f"{bad}: cannot read it: {exc}") from None
    if not disclosure_pack.is_disclosure(source) or disclosure_pack.validate_disclosure(source):
        raise ValueError(f"{bad}: {folder / 'pack-source.yaml'} is not a valid disclosure pack source")
    if compiled != disclosure_pack.compiled_bytes(source):
        raise ValueError(f"{bad}: {folder / 'compiled' / 'compiled.json'} is not what its pack source compiles to. Rebuild "
                         f"it: python3 compiler/pack_compile.py compile packs/{pack}/pack-source.yaml --out packs/{pack}/compiled")
    return disclosure_pack.member(source)


def _price(seller: str, product: str, listed: dict) -> int:
    """The price a seller lists, in the run's minor unit: the catalog stand-in's msat, or, on the ``ucp`` rail (the dollar run,
    evidencebook#2027), the cents of the seller's own UCP catalog, the one place a dollar price is written."""
    if os.environ.get("ARD_RAIL") != "ucp":
        return listed["price_msat"]
    from ucp import catalog as ucp_catalog

    v = ucp_catalog.demo_catalogs().get(seller, None)
    v = v.variant(product) if v is not None else None
    if v is None:
        raise ValueError(f"{seller} offers {product!r} on the ucp rail, but its UCP catalog does not list it")
    return v["price_cents"]


def seller_file(name: str, products: dict[str, dict[str, dict]] | None = None) -> dict:
    """One seller's file, refused unless it has exactly the members the commitment and the ARD entry read; its offer's
    title and price come from the catalog stand-in, by the product id the file names."""
    f = SELLERS_DIR / f"{name}.yaml"
    s = yaml.safe_load(f.read_text())
    products = listed_products() if products is None else products
    try:
        offer, discloses = s["offer"], s["discloses"]
        ok = (set(s) == {"label", "offer", "terms_pack", "discloses"} and set(offer) == {"product"} and isinstance(offer["product"], str)
              and set(discloses) == set(DISCLOSES) and isinstance(s["label"], str)
              and type(discloses["human_gated"]) is bool and isinstance(discloses["answers_within"], str)
              and all(isinstance(v, list) and v and all(isinstance(x, str) for x in v)
                      for v in (discloses["subjects"], discloses["derivations"])))
    except (TypeError, KeyError):
        ok = False
    if not ok:
        raise ValueError(f"{f}: needs label, offer (product), terms_pack and discloses ({', '.join(DISCLOSES)}) only")
    if "history_card/2" not in discloses["derivations"]:
        # the card stapled to the commitment is always history_card/2 (evidencebook commitment.build): a list without it
        # would contradict it
        raise ValueError(f"{f}: discloses.derivations keeps history_card/2, the card the commitment staples")
    policy = disclosure_policy(discloses["pack"], f)
    unlisted = [a for a in policy["tiers"]["stranger"]["answers"] if a not in discloses["subjects"] + discloses["derivations"]]
    if unlisted:
        raise ValueError(f"{f}: its disclosure pack answers anyone {', '.join(unlisted)}, which subjects and derivations do not list")
    listed = products.get(name, {}).get(offer["product"])
    if listed is None:
        raise UnlistedProduct(f"{f}: offers product {offer['product']!r}, which "
                         f"{'its UCP catalog (ucp/products.yaml, ids a-z, 0-9, -)' if os.environ.get('ARD_RAIL') == 'ucp' else CATALOG.name} "
                         f"does not list for {name}")
    return {"label": s["label"], "product": offer["product"], "item": listed["title"], "price_msat": _price(name, offer["product"], listed),
            "discloses": discloses, "policy": policy, "terms_pack": terms_pack_ref(s["terms_pack"], f)}


SELLERS = {n: {**seller_file(n, catalog_b() if _B else None), "observed": observed, "shipped": shipped,
               "states": {} if _B else STATES.get(n, {})}
           for n, (observed, shipped) in (SHIPS_B if _B else SHIPS).items()}
#: Each seller's sample history, made by ``demo.py seed`` (evidencebook-skills#317, Steven's ruling via Sherlock2):
#: different depths, so the cards give a choice. Kestrel keeps 10, the demo pack's band-history minimum (k=10 from
#: tier T1: pack-source.yaml ``band-history``); fewer would make it LIMIT before deal 1. Alder's count is the most that keeps
#: the seed near a minute.
SAMPLE_DEALS = {"tallbrook": 15, "sparrow": 10} if _B else {"alder": 15, "kestrel": 10}
BUYER = "becket" if _B else "maya"
SAMPLE_BUYER = "sample-buyer"
#: Scenario B's buyer history, made by ``demo.py seed`` like the sellers' (evidencebook#1818): Becket's purchases from a
#: sample seller of the operator's, so his card has a record for Tallbrook's terms file to read. Labelled wherever it is
#: shown as "sample history, backfilled by the demo operator" (:data:`BACKFILL_LABEL`).
BACKFILL = {"becket": 7} if _B else {}
BACKFILL_LABEL = "sample history, backfilled by the demo operator"
#: How many used returns the operator seeds for a backfilled buyer (the first purchase, seed.sample_deal ``returned``).
BACKFILL_RETURNS = 1 if _B else 0
#: What the backfilled purchases were for, and at what price (msat): the operator's sample seller's own. They are free:
#: sample history moves no money, and a priced one would count toward the buyer's own 7-day spending limit, which sums
#: every payment his key made in the window (capsule-engine's spend.weekly fold), so a run's first orders would read as
#: 7,000 msat over what the person spent (#1818's end-to-end run: 16,990 msat where the run paid 9,990).
BACKFILL_ITEM, BACKFILL_PRICE_MSAT = "Sample purchase", 0
#: The sample seller's name as the backfilled buyer seals it, so his History rows name it (evidencebook#2653).
BACKFILL_SELLER = "Sample seller"


def sample_seller(buyer: str) -> str:
    """The operator's sample seller of one buyer's backfilled history."""
    return f"sample-seller-{buyer}"


def sample_buyer(seller: str) -> str:
    """The sample buyer of one seller's sample history: one per seller, so both histories are made at once (one buyer's
    store takes one deal step at a time) and each store stays small."""
    return f"{SAMPLE_BUYER}-{seller}"
ADJUDICATOR = "adjudicator"
#: The file in the demo home that says when the sample deals can first count as held (seconds since the epoch): the start
#: of the first minute after their contest windows end (a stamp's time is cut to the minute).
HELD_FROM = "sample-held-from"
#: The file in the demo home that names the rail the sample history was made on (``ucp``, ``fake``): the history's bands carry
#: its currency, so windows on another rail would read none of it and every assessment would say the history is too small.
SEED_RAIL = "sample-rail"


def label(name: str) -> str:
    return {**{k: v["label"] for k, v in SELLERS.items()}, BUYER: "Becket" if _B else "Maya", ADJUDICATOR: "the adjudicator"}.get(name, name)

# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2027, PR 1a: the ``ucp`` rail is the dollar run (US cents, the seller's own UCP catalog price) and every other rail
keeps the frozen Lightning run's msat, unchanged. The currency is read from ``ARD_RAIL`` when the modules load, so each case
runs in its own interpreter."""
from __future__ import annotations

import json
import os
import re
import subprocess
import sys
from pathlib import Path

import pytest

ARD = Path(__file__).resolve().parent.parent
PROBE = ("import json, party, cast, ard; d = {'name': 'kestrel'}; "
         "e = ard.entry('kestrel', cast.SELLERS['kestrel'], d, 'http://x'); "
         "print(json.dumps({'cur': party.CURRENCY, 'price': {n: s['price_msat'] for n, s in cast.SELLERS.items()}, "
         "'listed': e['x-demo-offer']}, sort_keys=True))")


def _run(rail: str | None) -> dict:
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"}
    if rail is not None:
        env["ARD_RAIL"] = rail
    out = subprocess.run([sys.executable, "-c", PROBE], cwd=ARD, env=env, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr
    return json.loads(out.stdout.splitlines()[-1])


@pytest.mark.parametrize("rail", [None, "fake", "lightning", "local"])
def test_every_other_rail_keeps_the_frozen_msat_run(rail):
    got = _run(rail)
    assert got["cur"] == "BTC" and got["price"] == {"alder": 2000, "kestrel": 1000}  # catalog.yaml's msat, as before
    # the listing the buyer reads, exactly as the frozen run publishes it
    assert got["listed"] == {"item": "200 conference badges, delivered by Friday", "price_msat": 1000, "currency": "msat"}


def test_the_ucp_rail_is_dollars_at_the_sellers_own_ucp_catalog_price():
    got = _run("ucp")
    assert got["cur"] == "USD" and got["price"] == {"alder": 24000, "kestrel": 20000}  # ucp/products.yaml, in cents
    assert got["listed"]["price_msat"] == 20000 and got["listed"]["currency"] == "USD"  # not published as msat


def test_the_ucp_rail_pays_nothing_and_the_others_are_unchanged():
    import pay

    assert type(pay.from_env("ucp")) is type(pay.from_env("fake")) is pay.FakeRail
    assert type(pay.from_env("lightning")) is pay.LightningRail


def test_the_rail_flag_decides_the_run_and_ucp_is_a_choice_of_both_commands():
    """``ucp`` is a ``--rail`` choice of demo.py and open-windows.py; the flag, never an ARD_RAIL left in the shell, sets the currency."""
    import demo

    assert demo.parser().parse_args(["run", "--rail", "ucp"]).rail == "ucp"
    src = (ARD / "demo.py").read_text()
    assert 'os.environ["ARD_RAIL"] = _args.rail' in src  # before the demo's modules load
    assert 'os.environ["ARD_RAIL"] = args.rail' in (ARD / "goose" / "open-windows.py").read_text()


def test_ucp_is_the_default_rail_with_or_without_hosted():
    """The main run is the dollar run (design note section 5): no ``--rail`` is ``ucp``, with ``--hosted`` too, whose sellers
    price in dollars (any other rail is refused: tests/test_hosted_buyer.py; evidencebook#2133)."""
    import demo

    p = demo.parser()
    assert p.parse_args(["run"]).rail is None and demo.resolve_rail(p.parse_args(["run"])) == "ucp"
    assert demo.resolve_rail(p.parse_args(["seed"])) == "ucp"
    assert demo.resolve_rail(p.parse_args(["run", "--hosted"])) == "ucp"
    for rail in ("fake", "lightning", "local"):
        assert demo.resolve_rail(p.parse_args(["run", "--rail", rail])) == rail


def test_open_windows_defaults_to_ucp_with_and_without_hosted(monkeypatch, tmp_path):
    import importlib.util

    spec = importlib.util.spec_from_file_location("open_windows_default", ARD / "goose" / "open-windows.py")
    ow = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(ow)
    seen = []
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    for var in ("ARD_RAIL", "ARD_SELLERS"):  # main sets both: register them so the teardown restores them
        monkeypatch.setenv(var, "x")
    monkeypatch.setattr(ow.envhelp, "message", lambda command, rail, **k: seen.append(rail))
    monkeypatch.setattr(ow.reset, "goose_running", lambda: True)  # refuses before anything starts
    for argv in ([], ["--hosted"], ["--rail", "lightning"]):
        ow.main(argv)
    assert seen == ["ucp", "ucp", "lightning"]


@pytest.mark.parametrize("rail", ["fake", "lightning", "local"])
def test_the_hosted_seed_refuses_an_msat_rail_before_anything_is_looked_up_or_made(rail, monkeypatch, capsys, tmp_path):
    import demo

    def never(*a, **k):
        raise AssertionError("refused before this")

    monkeypatch.setattr(demo.finder, "hosted_build_problem", never)
    monkeypatch.setattr(demo.seeding, "seed_hosted", never)
    monkeypatch.setenv("ARD_HOME", str(tmp_path / "home"))
    monkeypatch.setenv("ARD_RAIL", rail)  # demo.main sets it from --rail: registered first so the teardown restores it
    assert demo.main(["seed", "--hosted", "--rail", rail]) == 2
    assert "the hosted sellers take US dollars" in capsys.readouterr().out and not (tmp_path / "home").exists()



def test_a_retry_names_the_runs_rail(monkeypatch):
    """The printed seed command keeps a non-default rail (a bare one would seed dollars under msat windows)."""
    import seed

    assert seed.seed_command("ucp") == seed.SEED_COMMAND
    assert seed.seed_command("fake").endswith("demo.py seed --rail fake)")
    assert seed.seed_command("local").endswith("demo.py seed --rail local)")
    monkeypatch.setenv("ARD_RAIL", "fake")
    assert seed._seed_word() == "demo.py seed --rail fake"  # the refusal texts of seed() name the run's rail too


@pytest.mark.parametrize("rail,reads", [("ucp", False), (None, True)])
def test_the_main_run_never_reads_catalog_yaml_and_the_older_runs_still_do(rail, reads):
    """#2011's box: on the dollar run (the default) the sellers' titles and prices come from their own UCP catalogs
    (``ucp/products.yaml``), so ``catalog.yaml`` (the Lightning run's stand-in) is never opened: not by the cast the stage and the
    sellers read, nor by the catalog's screen. The older runs still read it, as ever."""
    code = ("import builtins, pathlib, os\nopened = []\n"
            "real_open, real_read = builtins.open, pathlib.Path.read_text\n"
            "builtins.open = lambda f, *a, **k: opened.append(str(f)) or real_open(f, *a, **k)\n"
            "pathlib.Path.read_text = lambda self, *a, **k: opened.append(str(self)) or real_read(self, *a, **k)\n"
            "import cast, watch\nwatch.main(['catalog', '--once', '--home', '/nonexistent-ard-home'])\n"
            "print('READ', any(o.endswith('/examples/ard/catalog.yaml') for o in opened))\n"
            "print('KESTREL', cast.SELLERS['kestrel']['item'], cast.SELLERS['kestrel']['price_msat'])")
    out = _run_py(code, rail)
    assert out.returncode == 0, out.stderr[-600:]
    assert f"READ {reads}" in out.stdout
    assert ("KESTREL 200 conference badges, delivered by Friday " + ("20000" if rail == "ucp" else "1000")) in out.stdout


def test_a_countersigner_started_by_hand_never_opens_catalog_yaml_and_the_screen_lists_what_the_stage_serves(tmp_path):
    """Review of #2011's box: the countersigner of RUNBOOK step 5 has no ``ARD_RAIL`` and imports cast for names; the catalog's screen
    lists the products the stage serves (the sellers' offers), not every product of their UCP catalogs."""
    code = ("import builtins, pathlib, os\nopened = []\nreal_open, real_read = builtins.open, pathlib.Path.read_text\n"
            "builtins.open = lambda f, *a, **k: opened.append(str(f)) or real_open(f, *a, **k)\n"
            "pathlib.Path.read_text = lambda self, *a, **k: opened.append(str(self)) or real_read(self, *a, **k)\n"
            "os.environ.pop('ARD_RAIL', None)\nimport countersigner\nnames = countersigner._cast_names()\n"
            "print('NAMES', sorted(names[2]), 'ENV', os.environ.get('ARD_RAIL'))\n"
            "print('READ', any(o.endswith('/examples/ard/catalog.yaml') for o in opened))\n"
            "os.environ['ARD_RAIL'] = 'ucp'\nimport cast, feeds\n"
            "print('\\n'.join(feeds.catalog_lines(cast.offered_products(), lambda s: s)))")
    out = _run_py(code, None)
    assert out.returncode == 0, out.stderr[-600:]
    assert "READ False" in out.stdout and "ENV None" in out.stdout and "'alder', 'kestrel'" in out.stdout
    assert out.stdout.count("product ") == 2 and "lanyards" not in out.stdout and "stickers" not in out.stdout
    # scenario B (its sellers are not in the UCP catalogs) and the older runs' stand-in keep working for a hand-started countersigner
    b = _run_py("import countersigner\nprint(sorted(countersigner._cast_names()[2]))", None, {"ARD_SCENARIO": "b"})
    assert b.returncode == 0, b.stderr[-600:]
    assert "tallbrook" in b.stdout and "sparrow" in b.stdout
    # a broken UCP catalog (a price of 0) is refused by a hand-started countersigner, not read around through catalog.yaml
    import shutil
    d = str(tmp_path)
    shutil.copytree(Path(__file__).resolve().parent.parent / "ucp", Path(d) / "ucp", ignore=shutil.ignore_patterns("__pycache__"))
    prod = Path(d) / "ucp" / "products.yaml"
    prod.write_text(prod.read_text().replace("price_cents: 24000", "price_cents: 0", 1))
    bad = _run_py("import countersigner, sys\nsys.path.insert(0, %r)\n" % d + "countersigner._cast_names()", None)
    assert bad.returncode != 0
    # a description that happens to say "does not list for" is still a broken catalog, not an unlisted product
    prod.write_text(prod.read_text().replace("Full-colour printed badges", "The seller does not list for resale.", 1))
    bad = _run_py("import countersigner, sys\nsys.path.insert(0, %r)\n" % d + "countersigner._cast_names()", None)
    assert bad.returncode != 0 and "bad or repeated product" in bad.stderr


def test_the_catalog_route_names_the_runs_currency():
    probe = ("import json, stage, cast; s = stage.Stage.__new__(stage.Stage); s.home = __import__('pathlib').Path('/nonexistent'); "
             "import feeds; feeds.catalog_read = lambda *a: None; "
             "print(json.loads(s.page('/catalog/kestrel/badges-200.json'))['currency'])")
    for rail, want in ((None, "msat"), ("ucp", "USD")):
        env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"}
        if rail:
            env["ARD_RAIL"] = rail
        out = subprocess.run([sys.executable, "-c", probe], cwd=ARD, env=env, capture_output=True, text=True, timeout=120)
        assert out.returncode == 0, out.stderr
        assert out.stdout.strip() == want


@pytest.mark.parametrize("rail,minor,want", [(None, 1000, ("1000", "msat")), ("lightning", 1000, ("1000", "msat")),
                                             ("ucp", 20000, ("200.00", "USD")), ("ucp", 24005, ("240.05", "USD")),
                                             ("ucp", 5, ("0.05", "USD"))])
def test_the_engine_reads_the_price_in_the_runs_currency(rail, minor, want):
    probe = f"import json, party; print(json.dumps(party.engine_amount({minor})))"
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"}
    if rail:
        env["ARD_RAIL"] = rail
    out = subprocess.run([sys.executable, "-c", probe], cwd=ARD, env=env, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr
    assert tuple(json.loads(out.stdout)) == want


@pytest.mark.parametrize("rail,n,want", [(None, 1500, "1,500 msat"), ("lightning", 3000, "3 sat"),
                                         ("ucp", 20000, "$200.00"), ("ucp", 1234567, "$12,345.67"), ("ucp", 5, "$0.05")])
def test_screens_say_the_amount_in_the_runs_unit(rail, n, want):
    probe = f"import screens; print(screens.msat({n}))"
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"}
    if rail:
        env["ARD_RAIL"] = rail
    out = subprocess.run([sys.executable, "-c", probe], cwd=ARD, env=env, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr
    assert out.stdout.strip() == want


@pytest.mark.parametrize("rail,want", [(None, {"T0": 10, "T1": 1000, "T2": 10000}), ("lightning", {"T0": 10, "T1": 1000, "T2": 10000}),
                                       ("ucp", {"T0": 100, "T1": 1000, "T2": 100000})])
def test_the_packs_tier_ceilings_are_in_the_runs_unit(rail, want):
    """The sat decades in msat on the Lightning run (as ever); the USD decades in cents on the dollar run ($1, $10 and $1,000)."""
    probe = ("import json, pack, pathlib; "
             f"p = pack.Pack('x', '1', 'd', pathlib.Path('{ARD.parent.parent}/packs/ard-demo-buyer/compiled/pack-definition.json'), 0); "
             "print(json.dumps({t['id']: p.ceiling_msat(t['id']) for t in p.tiers()}))")
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"}
    if rail:
        env["ARD_RAIL"] = rail
    out = subprocess.run([sys.executable, "-c", probe], cwd=ARD, env=env, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr
    assert json.loads(out.stdout) == want


@pytest.mark.parametrize("rail,unit", [(None, "msat"), ("lightning", "msat"), ("ucp", "cents")])
def test_a_refused_limit_names_the_runs_unit(rail, unit):
    probe = "import limits\ntry:\n    limits.check_amount(-1)\nexcept limits.LimitError as e:\n    print(e)"
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"}
    if rail:
        env["ARD_RAIL"] = rail
    out = subprocess.run([sys.executable, "-c", probe], cwd=ARD, env=env, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr
    assert out.stdout.strip() == f"a spending limit is a whole number of {unit} above 0, not -1"


@pytest.mark.skipif(not os.environ.get("CAPSULE_ENGINE"), reason="CAPSULE_ENGINE names a capsule-engine binary")
@pytest.mark.parametrize("rail,minor", [(None, 2000), ("ucp", 24000), ("ucp", 20000)])
def test_the_sellers_pack_admits_a_deal_at_the_runs_prices(rail, minor):
    """#2027: the sellers' admission pack reads the msat run's price and the dollar run's price (cents) and admits both."""
    probe = f"import json, flow; print(flow.seller_decision({minor})['verdict'])"
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"}
    if rail:
        env["ARD_RAIL"] = rail
    out = subprocess.run([sys.executable, "-c", probe], cwd=ARD, env=env, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr[-500:]
    assert out.stdout.strip() == "GO"


@pytest.mark.parametrize("rail,want", [(None, "(fee 0 sat)"), ("lightning", "(fee 0 sat)"), ("ucp", "(fee $0.00)")])
def test_the_fee_and_the_amount_lines_name_the_runs_unit(rail, want):
    probe = "import screens, party; print(screens.fee_note(0, False), '|', party.money(1000))"
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"}
    if rail:
        env["ARD_RAIL"] = rail
    out = subprocess.run([sys.executable, "-c", probe], cwd=ARD, env=env, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr
    fee, amount = out.stdout.strip().split(" | ")
    assert fee.strip() == want
    assert amount == ("1 sat" if rail != "ucp" else "$10.00")


def _run_py(code: str, rail: str | None, extra_env: dict | None = None, cwd=None):
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"}
    if rail:
        env["ARD_RAIL"] = rail
    env.update(extra_env or {})
    return subprocess.run([sys.executable, "-c", code], cwd=cwd or ARD, env=env, capture_output=True, text=True, timeout=180)


@pytest.mark.parametrize("rail,price,unit", [(None, "2,000 msat", "msat"), ("ucp", "$240.00", "cents")])
def test_the_generated_seller_and_buyer_recipes_say_the_runs_prices_and_unit(rail, price, unit):
    code = ("import importlib.util, pathlib; s = importlib.util.spec_from_file_location('ow', 'goose/open-windows.py'); "
            "m = importlib.util.module_from_spec(s); s.loader.exec_module(m); "
            f"print(m.instructions('alder', {rail or 'fake'!r}, env={{}})); print('==='); print(m.instructions('maya', {rail or 'fake'!r}, env={{}}))")
    out = _run_py(code, rail)
    assert out.returncode == 0, out.stderr[-600:]
    seller, buyer = out.stdout.split("===")
    assert f"sells 200 conference badges at {price}" in seller
    assert ("This run is in US dollars: say every amount in dollars." in buyer) == (unit == "cents")
    assert "msat" not in seller.split("Follow the")[0] or unit == "msat"


@pytest.mark.parametrize("rail,want", [(None, ["Aldermoss Badge Works: product badges-200, 200 conference badges, delivered by Friday, 2 sat"]),
                                       ("ucp", ["Aldermoss Badge Works: product badges-200, 200 conference badges, delivered by Friday, $240.00"])])
def test_the_catalog_monitor_lists_the_runs_prices_and_needs_no_checkout(rail, want):
    """feeds.py is read by standalone monitors: no ARD_EVIDENCEBOOK, so no party import (#2027, Codex)."""
    code = ("import feeds, cast; print('\\n'.join(feeds.catalog_lines(cast.catalog(), lambda s: cast.SELLERS[s]['label'])))")
    out = _run_py(code, rail, {"ARD_EVIDENCEBOOK": ""})  # the standalone monitor has no checkout variable (testbed.py exports ARD_HOME only)
    assert out.returncode == 0, out.stderr[-600:]
    assert want[0] in out.stdout
    code2 = "import feeds; print(feeds.money(1000))"
    bare = _run_py(code2, rail, {"ARD_EVIDENCEBOOK": ""})
    assert bare.returncode == 0, bare.stderr[-600:]
    assert bare.stdout.strip() == ("1 sat" if rail is None else "$10.00")


def test_a_limit_sealed_on_one_run_is_not_read_on_the_other(tmp_path):
    """#2027 (Codex): sealed limits carry the run's currency; the Lightning run's records are as they were, and a profile
    used on both runs never reads 3,000 msat as $30.00."""
    code = (
        "import limits\n"
        "class B:\n"
        "    def __init__(s): s.n = []\n"
        "    def note(s, kind, st): s.n.append({'statement': st})\n"
        "    def notes(s, kind): return s.n\n"
        "import sys\n"
        "b = B(); limits.seal(b, 3000, 'yes', 'per_order')\n"
        "print(sorted(b.n[0]['statement']) if b.n else 'none')\n")
    msat = _run_py(code, None)
    usd = _run_py(code, "ucp")
    assert msat.returncode == 0 and usd.returncode == 0, (msat.stderr[-400:], usd.stderr[-400:])
    assert msat.stdout.strip() == "['limit_msat', 'period', 'said']"  # the Lightning run's record, unchanged
    assert usd.stdout.strip() == "['currency', 'limit_msat', 'period', 'said']"
    read = ("import limits\n"
            "class B:\n    def notes(s, k): return [{'statement': {'period': 'per_order', 'limit_msat': 3000, 'said': 'y'}}]\n"
            "print(limits.sealed(B()).per_order)")
    assert _run_py(read, None).stdout.strip() == "3000"
    assert _run_py(read, "ucp").stdout.strip() == "None"
    usd = ("import limits\n"
           "class B:\n    def notes(s, k): return [{'statement': {'period': 'per_order', 'limit_msat': 30000, 'currency': 'USD', 'said': 'y'}},"
           " {'statement': {'period': 'weekly', 'limit_msat': 50000, 'currency': 'USD', 'said': 'y'}}]\n"
           "l = limits.sealed(B()); print(l.per_order, l.weekly)")
    assert _run_py(usd, "ucp").stdout.split() == ["30000", "50000"]  # both periods read back on the dollar run
    assert _run_py(usd, None).stdout.split() == ["None", "None"]  # and never on the Lightning run


@pytest.mark.skipif(not os.environ.get("CAPSULE_ENGINE"), reason="CAPSULE_ENGINE names a capsule-engine binary")
def test_the_sellers_tier_admits_under_a_thousand_dollars_and_not_at_it():
    """USD: 2 = under $1,000: $999.99 is admitted, $1,000.00 is not (cents on the dollar run)."""
    code = "import flow; print(flow.seller_decision(99999)['verdict'], flow.seller_decision(100000)['verdict'])"
    out = _run_py(code, "ucp")
    assert out.returncode == 0, out.stderr[-500:]
    assert out.stdout.split() == ["GO", "LIMIT"]


def _maya_tools(rail):
    code = ("import anyio, json, desktop_server as ds\nfrom mcp.client.client import Client\n"
            "async def run():\n    async with Client(ds.server, mode='legacy') as c:\n"
            "        return [t.model_dump(mode='json') for t in (await c.list_tools()).tools]\n"
            "print(json.dumps(anyio.run(run)))")
    out = _run_py(code, rail, {"ARD_ROLE": "maya"})
    assert out.returncode == 0, out.stderr[-600:]
    return {t["name"]: t for t in json.loads(out.stdout)}


def _props(tool):
    return list((tool.get("input_schema") or tool.get("inputSchema"))["properties"])


def test_the_dollar_runs_limit_tools_take_dollars_and_the_lightning_run_keeps_msat():
    """The tester's Run 2: a model given ``per_order_msat`` parameters asks for a rate however the text reads, so on the dollar run
    the schema itself is in dollars, and no tool Maya lists names msat at all (names, descriptions, schemas)."""
    usd, btc = _maya_tools("ucp"), _maya_tools(None)
    assert _props(usd["ard_set_limit"]) == ["per_order_usd", "weekly_usd"]
    assert _props(usd["ard_find_sellers"]) == ["ask", "per_order_usd", "weekly_usd"]
    assert "msat" not in json.dumps(usd).lower()
    assert _props(btc["ard_set_limit"]) == ["per_order_msat", "weekly_msat"]
    assert _props(btc["ard_find_sellers"]) == ["ask", "per_order_msat", "weekly_msat"]
    assert "in msat" in btc["ard_set_limit"]["description"] and "usd" not in json.dumps(btc).lower()


@pytest.mark.parametrize("role", ["maya", "alder", "kestrel", "adjudicator"])
def test_no_dollar_run_agent_instruction_names_msat(role):
    code = ("import importlib.util; s = importlib.util.spec_from_file_location('ow', 'goose/open-windows.py'); "
            "m = importlib.util.module_from_spec(s); s.loader.exec_module(m); "
            f"print(m.instructions({role!r}, 'ucp', env={{}}))")
    out = _run_py(code, "ucp")
    assert out.returncode == 0, out.stderr[-600:]
    assert "msat" not in out.stdout.lower() and "millisat" not in out.stdout.lower()
    assert not re.search(r"\d sat\b", out.stdout), "a bitcoin amount in a dollar run's instructions"
    if role == "maya":
        assert "per_order_usd" in out.stdout and "per_order_msat" not in out.stdout


def test_the_dollar_tool_converts_to_cents_and_refuses_what_is_not_whole_cents():
    code = ("import desktop_server as ds\n"
            "print(ds._cents(220), ds._cents(1500.50), ds._cents('0.07'), ds._cents(None))\n"
            "for bad in (0, -1, 1.005):\n"
            "    try:\n        ds._cents(bad)\n    except RuntimeError as e:\n        print('refused', str(e)[:30])")
    out = _run_py(code, "ucp", {"ARD_ROLE": "maya"})
    assert out.returncode == 0, out.stderr[-600:]
    assert out.stdout.split("\n")[0] == "22000 150050 7 None" and out.stdout.count("refused") == 3


def test_the_command_refuses_a_hosted_msat_rail_before_it_reports_a_missing_variable():
    env = {k: v for k, v in os.environ.items() if not k.startswith(("ARD_", "CAPSULE"))}
    for argv, extra in ((["seed", "--hosted"], {}), (["run", "--hosted"], {}), (["run"], {"ARD_SELLERS": "hosted"})):
        r = subprocess.run([sys.executable, str(ARD / "demo.py"), *argv, "--rail", "local"], env={**env, **extra},
                           stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=60)
        assert r.returncode == 2 and "the hosted sellers take US dollars" in r.stdout and "wallet" not in r.stdout + r.stderr, r

#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Generate every design-token site from tokens/tokens.json, the one source.

    python3 scripts/gen-tokens.py           # rewrite the generated sites
    python3 scripts/gen-tokens.py --check   # exit 1, naming each site, if one differs
    ... --source FILE                        # read FILE instead of tokens/tokens.json

Sites: the TOKENS and KIT_DARK tables in src/capsule_viewer/kit/tokens.py, the
--cv-* block in src/capsule_viewer/static/kit.css, the whole of
src/capsule_viewer/static/kit-dark.css (from "kit-dark"), the :root block of both emitter shells
(go/emitter/shell.html, ts/src/emitter-shell.html) and the report-frame
variables in ts/src/frame-tokens.generated.ts, the kit tokens the standalone History page declares
on itself (ts/src/history-view-tokens.generated.ts) and the case-set report tokens
(ts/src/report-tokens.generated.ts, from "report"). Only the token blocks are
rewritten; everything around them is hand-written.
"""
from __future__ import annotations

import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "src"))

from capsule_viewer.kit import tokens as kit_tokens  # noqa: E402

SOURCE = ROOT / "tokens" / "tokens.json"
TOKENS_PY = ROOT / "src/capsule_viewer/kit/tokens.py"
KIT_CSS = ROOT / "src/capsule_viewer/static/kit.css"
KIT_DARK_CSS = ROOT / "src/capsule_viewer/static/kit-dark.css"
SHELLS = (ROOT / "go/emitter/shell.html", ROOT / "ts/src/emitter-shell.html")
FRAME_TS = ROOT / "ts/src/frame-tokens.generated.ts"
HISTORY_TS = ROOT / "ts/src/history-view-tokens.generated.ts"
REPORT_TS = ROOT / "ts/src/report-tokens.generated.ts"
# The case-set scope (capsule-viewer#963): a page whose <body> holds evidencebook's case-set notice. The notice is in
# the page from its first byte, so the runtime's frame check reads the same look before and after a module renders.
REPORT_SCOPE = "body:has(> .aac-banner[data-case-set])"

PY_BEGIN = "# BEGIN GENERATED TOKENS (tokens/tokens.json) -- do not edit by hand\n"
PY_END = "# END GENERATED TOKENS\n"
DARK_BEGIN = "# BEGIN GENERATED KIT-DARK (tokens/tokens.json) -- do not edit by hand\n"
DARK_END = "# END GENERATED KIT-DARK\n"
SHELL_ROOT = re.compile(r"      :root \{\n.*?\n      \}\n", re.S)
# Emitted before this shell variable, inside :root.
SHELL_FRAME_COMMENT = (
    "        /* A report page: the grey of its inner panels (the legend, a\n"
    "           row's detail); its one column and side gutter, as the design\n"
    "           target draws them (docs/design-targets/outcomes-report-sample.html\n"
    "           .wrap: the width holds both gutters); and the inner padding of\n"
    "           every box in it (capsule-viewer#942). */\n"
)


def load(source: Path) -> dict:
    return json.loads(source.read_text(encoding="utf-8"))


def py_table(src: str, begin: str, end_marker: str, table: dict[str, str]) -> str:
    start, end = src.index(begin), src.index(end_marker)
    lines = [f"    {json.dumps(name)}: {json.dumps(value)}," for name, value in table.items()]
    return src[: start + len(begin)] + "\n".join(lines) + "\n" + src[end:]


def tokens_py(src: str, kit: dict[str, str], kit_dark: dict[str, str]) -> str:
    return py_table(py_table(src, PY_BEGIN, PY_END, kit), DARK_BEGIN, DARK_END, kit_dark)


def shell_root(data: dict) -> str:
    palette = data["palette"]
    out = ["      :root {\n"]
    for name, value in data["shell"].items():
        if name == "page-bg":
            out.append(SHELL_FRAME_COMMENT)
        if value.startswith("@"):
            value = palette[value[1:]]
        out.append(f"        --aac-{name}: {value};\n")
    out.append("      }\n")
    return "".join(out)


DARK_PAIRS_RE = re.compile(r"      /\* BEGIN GENERATED DARK PAIRS .*?      /\* END GENERATED DARK PAIRS \*/\n", re.S)


def dark_pairs(data: dict) -> str:
    """The --aac-pal-*, --aac-rpt-* and --aac-lit-* light-dark() pairs the report pages' frames, tokens and styles read (capsule-viewer#1275)."""
    def pair(name: str, light: str, dark: str) -> str:
        # Spelt as prettier writes it (the shell is formatted): numbers without a trailing zero, a pair over 80 columns on three lines.
        light, dark = (re.sub(r"(\d\.\d*?)0+(?=[,)])", r"\1", c) for c in (light, dark))
        one = f"          --aac-{name}: light-dark({light}, {dark});\n"
        if len(one) <= 81:
            return one
        return f"          --aac-{name}: light-dark(\n            {light},\n            {dark}\n          );\n"

    rows = [pair(f"pal-{k}", data["palette"][k], v) for k, v in data["palette-dark"].items()]
    rows += [pair(f"rpt-{k}", data["report"][k], v) for k, v in data["report-dark"].items()]
    rows += [f"          --aac-rpt-band: {data['report']['band']};\n"]
    rows += [pair(f"lit-{k}", lo, hi) for k, (lo, hi) in data["literal"].items()]
    return (
        "      /* BEGIN GENERATED DARK PAIRS (tokens/tokens.json: palette-dark, report-dark, literal) -- do not edit by hand */\n"
        "      @supports (color: light-dark(#000, #fff)) {\n        :root {\n" + "".join(rows) + "        }\n      }\n"
        "      /* END GENERATED DARK PAIRS */\n"
    )


def shell_html(src: str, data: dict) -> str:
    if not SHELL_ROOT.search(src):
        raise SystemExit("shell has no :root block")
    if not DARK_PAIRS_RE.search(src):
        raise SystemExit("shell has no generated dark-pairs block")
    src = DARK_PAIRS_RE.sub(lambda _: dark_pairs(data), src, count=1)
    return SHELL_ROOT.sub(lambda _: shell_root(data), src, count=1)


def frame_vars(data: dict, frame: str) -> str:
    spec = data["frames"][frame]
    # Frames spell hex upper-case, as they always have, so emitted pages stay byte-identical.
    # Each colour reads the shell's --aac-pal-<name> pair (light-dark, so the dark value follows the page's scheme); the light value
    # is the fallback for a page that declares no scheme and a browser without light-dark() (capsule-viewer#1275).
    decls = [f"--{name}:var(--aac-pal-{name},{data['palette'][name].upper()});" for name in spec["palette"]]
    return "".join(decls) + f"--r:{spec['radius']};"


def frame_ts(data: dict) -> str:
    lines = [
        "// GENERATED from tokens/tokens.json by scripts/gen-tokens.py. Do not edit by hand.",
        "",
        "/** Custom properties a report frame (`.cc`, `.oi`) declares on itself. */",
    ]
    for frame, const in (("cc", "COMPLIANCE_FRAME_VARS"), ("oi", "OUTCOME_FRAME_VARS")):
        lines += [f"export const {const} =", f"  {json.dumps(frame_vars(data, frame))};", ""]
    return "\n".join(lines)


def history_ts(data: dict) -> str:
    """The kit's colour tokens for the History page, which embeds only its own stylesheet: light on `.cv-history`, and the dark
    values on a dark screen (the page declares no other way to ask for them)."""
    light = "".join(f"--cv-{k}:{v};" for k, v in data["kit"].items() if k.startswith("color-") or k.startswith("radius") or k in ("shadow-card", "focus-ring"))
    dark = "".join(f"--cv-{k}:{v};" for k, v in data["kit-dark"].items())
    css = f".cv-history{{{light}}}\n@media screen and (prefers-color-scheme:dark){{.cv-history{{{dark}}}}}\n"
    return "\n".join([
        "// GENERATED from tokens/tokens.json by scripts/gen-tokens.py. Do not edit by hand.",
        "",
        "/** The kit tokens the standalone History page declares on itself (its styles read var(--cv-*), never a hex). */",
        f"export const HISTORY_TOKENS_CSS =\n  {json.dumps(css)};",
        "",
    ])


def ts_string(text: str) -> str:
    """A TypeScript string literal as prettier writes it: double quotes, or single quotes when that needs fewer escapes."""
    if '"' in text and "'" not in text:
        return "'" + text.replace("\\", "\\\\").replace("\n", "\\n") + "'"
    return json.dumps(text)


def report_ts(data: dict) -> str:
    """The case-set report tokens: --rpt-* declared on the case-set scope only, with the narrow values under 640 px."""
    dark = data["report-dark"]
    decls = "".join(f"--rpt-{k}:var(--aac-rpt-{k},{v});" if k in dark or k == "band" else f"--rpt-{k}:{v};" for k, v in data["report"].items())
    narrow = "".join(f"--rpt-{k}:{v};" for k, v in data["report-narrow"].items())
    css = f"{REPORT_SCOPE}{{{decls}}}\n@media (max-width:640px){{{REPORT_SCOPE}{{{narrow}}}}}\n"
    return "\n".join([
        "// GENERATED from tokens/tokens.json by scripts/gen-tokens.py. Do not edit by hand.",
        "",
        "/** The case-set scope every report-redesign rule is written under (capsule-viewer#963). */",
        f"export const REPORT_SCOPE = {json.dumps(REPORT_SCOPE)};",
        "",
        "/** The report root on a case-set page: the shell's #app with the chrome class the core gives it. */",
        f"export const REPORT_ROOT =\n  {json.dumps(REPORT_SCOPE + ' > #app.cv-shell-chrome')};",
        "",
        "/** The --rpt-* tokens, declared on the case-set scope only (docs/design/report-visual-redesign.md, Tokens). */",
        f"export const REPORT_TOKENS_CSS =\n  {ts_string(css)};",
        "",
    ])


CARD_CSS = ROOT / "src/capsule_viewer/static/standard_history.css"
CARD_DARK_BEGIN = "/* BEGIN GENERATED DARK (scripts/gen-tokens.py, from tokens/tokens.json \"kit-dark\"). Do not edit by hand. */\n"
CARD_DARK_END = "/* END GENERATED DARK */\n"


def card_css(css: str, data: dict) -> str:
    """The History card's dark screen: the card takes the kit's dark values under the scheme the page declares (the emitter
    shell declares "light dark" from the first paint, #2306). The module declares none itself: a scheme that changes as the
    module is drawn makes an older page builder's frame check refuse the page (#4461)."""
    dark = kit_tokens.dark_stylesheet(data["kit"], data["kit-dark"])
    block = dark[dark.index("@supports (") :].replace("[data-receipt-module]", ".cv-kit[data-sh-module]")
    head, _, rest = css.partition(CARD_DARK_BEGIN)
    tail = rest.partition(CARD_DARK_END)[2]
    return f"{head}{CARD_DARK_BEGIN}{block}{CARD_DARK_END}{tail}"


def main() -> int:
    check = "--check" in sys.argv[1:]
    args = sys.argv[1:]
    source = Path(args[args.index("--source") + 1]) if "--source" in args else SOURCE
    data = load(source)
    kit_tokens.TOKENS = data["kit"]  # token_block()/regenerate() read the module global
    wanted: dict[Path, str] = {
        TOKENS_PY: tokens_py(TOKENS_PY.read_text(encoding="utf-8"), data["kit"], data["kit-dark"]),
        KIT_CSS: kit_tokens.regenerate(KIT_CSS.read_text(encoding="utf-8")),
        KIT_DARK_CSS: kit_tokens.dark_stylesheet(data["kit"], data["kit-dark"]),
        CARD_CSS: card_css(CARD_CSS.read_text(encoding="utf-8"), data),
        FRAME_TS: frame_ts(data),
        HISTORY_TS: history_ts(data),
        REPORT_TS: report_ts(data),
    }
    for shell in SHELLS:
        wanted[shell] = shell_html(shell.read_text(encoding="utf-8"), data)
    stale = [p for p, text in wanted.items() if not p.exists() or p.read_text(encoding="utf-8") != text]
    if check:
        for path in stale:
            print(f"out of date: {path.relative_to(ROOT)} (run python3 scripts/gen-tokens.py)")
        return 1 if stale else 0
    for path in stale:
        path.write_text(wanted[path], encoding="utf-8")
        print(f"wrote {path.relative_to(ROOT)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

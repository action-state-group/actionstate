#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Build a design mockup of a case-set report page (capsule-viewer#963).

    python3 build-mockups.py BASELINE.html OUT.html [--css report-redesign.css] [--variant folded]

It changes only what sits outside the page's evidence: it adds a mockup label
after <body>, the stylesheet as one <style> at the end of <head>, and that style's sha256 to the CSP meta's style-src.
The bundle, the runtime and every script stay byte for byte (checked below), so the page renders and verifies as
the baseline does.
"""
from __future__ import annotations

import base64
import hashlib
import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent


def build(page: str, css: str, label: str) -> str:
    style = "\n" + css.strip() + "\n"
    digest = base64.b64encode(hashlib.sha256(style.encode("utf-8")).digest()).decode()
    csp = re.compile(r'(<meta http-equiv="Content-Security-Policy" content="[^"]*?style-src )')
    if len(csp.findall(page)) != 1:
        raise SystemExit("expected one CSP meta with a style-src")
    out = csp.sub(lambda m: m.group(1) + f"'sha256-{digest}' ", page, count=1)
    if out.count("<body>") != 1 or out.count("</head>") != 1:
        raise SystemExit("expected one <body> and one </head>")
    out = out.replace("<body>", '<body>\n    <p class="rpt-mockup-label"><span>' + label + "</span></p>", 1)
    # In <head>, so it applies before the runtime's script runs: the runtime compares the core's frame (bar, strip,
    # counts, identity) as drawn before and after the report module renders, and refuses the module
    # ("presentation-failed") when its look changed in between (ts/src/evidence-graph-view.ts, looks and sameLook).
    out = out.replace("</head>", f"<style>{style}</style>\n  </head>", 1)
    scripts = lambda s: re.findall(r"<script\b[^>]*>.*?</script>", s, re.S)
    if scripts(out) != scripts(page):
        raise SystemExit("a script changed")
    return out


def main() -> int:
    args = sys.argv[1:]
    src, dst = Path(args[0]), Path(args[1])
    css_path = Path(args[args.index("--css") + 1]) if "--css" in args else HERE / "report-redesign.css"
    css = css_path.read_text(encoding="utf-8")
    label = "Design mockup (capsule-viewer#963): the proposed look on a real page, not a shipped page"
    if "--variant" in args:
        variant = args[args.index("--variant") + 1]
        css += "\n" + (HERE / f"report-redesign-{variant}.css").read_text(encoding="utf-8")
        label += f"; variant: {variant}"
    dst.write_text(build(src.read_text(encoding="utf-8"), css, label), encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

#!/usr/bin/env python3
"""dump_dom.py CHROME PAGE_URL PROFILE_DIR: the DOM of a report page once it is drawn, on stdout.

`chrome --dump-dom` writes the DOM when the page has loaded. A packed page (evidencebook#2102) unpacks its bundle
after that, so a dump can come before anything is drawn. This drives Chrome over its debugging pipe, waits for the
page's `__BUNDLE_READY__` (an unpacked page has none), for the checks to finish drawing, and then for the DOM to
stop growing. Exit 1 with the reason
on stderr when Chrome gives no DOM."""
import json
import os
import select
import subprocess
import sys
import time

READ = r"""(async () => {
  while (document.readyState !== 'complete') await new Promise(r => setTimeout(r, 100));
  await window.__BUNDLE_READY__;
  // The page verifies before it draws; Technical details' headings are drawn after the checks run. A page that
  // draws none (a refused bundle) is dumped as it stands after 90 s, for the caller's own checks to name.
  for (const started = Date.now(); Date.now() - started < 90000;) {
    if (!document.querySelector('[data-verify="checking"]') &&
        document.querySelectorAll('[data-technical-details] h3.td-h').length >= 3) break;
    await new Promise(r => setTimeout(r, 500));
  }
  for (let seen = -1, same = 0; same < 4;) {
    await new Promise(r => setTimeout(r, 500));
    const now = document.documentElement.outerHTML.length;
    same = now === seen ? same + 1 : 0;
    seen = now;
  }
  return document.documentElement.outerHTML;
})()"""


def dump(chrome, page, profile, seconds=180):
    to_r, to_w = os.pipe()
    from_r, from_w = os.pipe()

    def wire():  # Chrome reads the pipe on fd 3 and writes on fd 4
        a, b = os.dup(to_r), os.dup(from_w)
        os.dup2(a, 3)
        os.dup2(b, 4)

    proc = subprocess.Popen(
        [chrome, "--headless=new", "--use-mock-keychain", "--password-store=basic", f"--user-data-dir={profile}",
         "--disable-gpu", "--window-size=1280,2400", "--remote-debugging-pipe"],
        preexec_fn=wire, close_fds=False, stdout=subprocess.DEVNULL, stderr=sys.stderr)
    os.close(to_r)
    os.close(from_w)
    buf, sent, deadline = b"", 0, time.monotonic() + seconds

    def call(method, params, session=None):
        nonlocal buf, sent
        sent += 1
        message = {"id": sent, "method": method, "params": params, **({"sessionId": session} if session else {})}
        os.write(to_w, json.dumps(message).encode() + b"\0")
        while True:
            while b"\0" not in buf:
                left = deadline - time.monotonic()
                if left <= 0 or not select.select([from_r], [], [], left)[0]:
                    raise RuntimeError(f"Chrome did not answer {method} in {seconds} s")
                chunk = os.read(from_r, 1 << 16)
                if not chunk:
                    raise RuntimeError("Chrome closed its debugging pipe")
                buf += chunk
            raw, buf = buf.split(b"\0", 1)
            got = json.loads(raw)
            if got.get("id") == sent:
                return got

    try:
        target = call("Target.createTarget", {"url": page})["result"]["targetId"]
        session = call("Target.attachToTarget", {"targetId": target, "flatten": True})["result"]["sessionId"]
        while True:  # an evaluation sent while the page is still loading loses its context: ask again
            time.sleep(1)
            got = call("Runtime.evaluate", {"expression": READ, "awaitPromise": True, "returnByValue": True}, session)
            result = got.get("result", {})
            value = result.get("result", {}).get("value")
            if value:
                return value
            if "exceptionDetails" in result or time.monotonic() > deadline:
                raise RuntimeError(f"the page was not drawn: {json.dumps(got)[:500]}")
    finally:
        proc.kill()
        proc.wait()


if __name__ == "__main__":
    try:
        print(dump(*sys.argv[1:4]))
    except (RuntimeError, OSError, KeyError) as why:
        sys.exit(f"dump_dom: {why}")

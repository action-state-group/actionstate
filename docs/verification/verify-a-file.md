# Verify a file someone sent you

**Promised by:** <https://actionstate.ai/install> ("Check a download yourself"), [skills/deal/README.md](https://github.com/action-state-group/actionstate/blob/main/skills/deal/README.md), `capsulectl --help` (`verify`)
**Needs:** path A of [install.md](install.md) done first, and in your terminal `export PATH="$HOME/.local/bin:$PATH"`, and the file made by [dispute-file.md](dispute-file.md) (run these commands in the same folder, which holds `na/`).

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

```bash
capsulectl verify --bundle na/lamp-silence.bundle.json
capsulectl deal verify --bundle na/lamp-silence.bundle.json
```

```bash
# change one sealed value, then run both again
python3 - <<'PY'
import base64, json, sys
d = json.load(open('na/lamp-silence.bundle.json'))
p = d['extensions']['evidencebook/payloads']
for k, v in p.items():
    raw = base64.urlsafe_b64decode(v + '==')
    if b'not_met' in raw:
        p[k] = base64.b64encode(raw.replace(b'not_met', b'met')).decode()
        break
else:
    sys.exit('nothing to change was found')
json.dump(d, open('changed.json', 'w'))
PY
capsulectl verify --bundle changed.json
capsulectl deal verify --bundle changed.json
```

## What you should see

An unchanged file: `"verdict": "VALID"`. A changed one: `INVALID` from `deal verify`. Plain `verify` can say `VALID` on a changed deal file and names what it did not read ([capsule-evidence#1395](https://github.com/action-state-group/capsule-evidence/issues/1395), [#3794](https://github.com/action-state-group/actionstate/issues/3794)).

## Where to stop

When you can say in one sentence whether the file is good.

## What to save

The file, both outputs.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Linux arm64: pass (unchanged file VALID, a changed sealed payload INVALID, exit 1). Plain `verify` said VALID on the changed file and pointed to `deal verify`. `deal verify` prints one long JSON object with no plain sentence.

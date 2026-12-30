# The libraries' first page (Python and Go)

**Promised by:** [docs/start/library.md](https://github.com/action-state-group/actionstate/blob/main/docs/start/library.md), [README.md](https://github.com/action-state-group/actionstate/blob/main/README.md) ("The store from Go")
**Needs:** path A of [install.md](install.md); Go 1.27 for the Go program.

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

### Python

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

```bash
export PATH="$HOME/.local/bin:$PATH"
DIR=$HOME/capsule-library-$(date +%Y%m%d-%H%M%S) && mkdir -m 700 "$DIR" && cd "$DIR"
python3 -m venv .venv && . .venv/bin/activate
pip install -q capsule-evidence opentelemetry-sdk
```

```bash
(umask 077; python -c 'from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey as K
from cryptography.hazmat.primitives import serialization as s
open("key.pem","wb").write(K.generate().private_bytes(s.Encoding.PEM, s.PrivateFormat.PKCS8, s.NoEncryption()))')
export CAPSULE_SIGNING_KEY_PATH=$PWD/key.pem
```

```bash
cat > app.py <<'END'
from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import SimpleSpanProcessor
from capsule_evidence.otel import CapsuleOTelSpanExporter

provider = TracerProvider()
provider.add_span_processor(SimpleSpanProcessor(CapsuleOTelSpanExporter(
    operator="my-app", developer="me", ledger="./capsule-ledger")))
trace.set_tracer_provider(provider)

with trace.get_tracer("app").start_as_current_span("execute_tool send_receipt") as span:
    span.set_attribute("gen_ai.operation.name", "execute_tool")
    span.set_attribute("gen_ai.tool.name", "send_receipt")
provider.shutdown()
END
CAPSULE_WITNESS=off python app.py
```

```bash
CAPSULE_WITNESS=stub python -c 'import capsule_evidence; capsule_evidence.push("./capsule-ledger")'
CAPSULE_WITNESS=off capsule-evidence verify --store ./capsule-ledger
capsule-evidence bundle ./capsule-ledger --all -o bundle.json
capsulectl verify --bundle bundle.json | jq '{verdict, say}'
```

### Go: save the program under "The store from Go" in README.md as `main.go`, then

```bash
go mod init example.com/demo
go get github.com/action-state-group/capsule-evidence/go/store@v0.19.0
```

`go run .`

## What you should see

Python: `"verdict": "VALID"`. Go: `appended <id>; bundle of store.Bundle`.

## Where to stop

After both.

## What to save

Outputs, `bundle.json`.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Linux arm64: both pass (Python `capsule-evidence` 0.31.0; Go in `golang:1.27`). The Python run prints a STUB WITNESS notice that a newcomer has not been told about.

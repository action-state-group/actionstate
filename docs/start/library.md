# Start: a Python library with OpenTelemetry

Your app already makes spans; one exporter seals a signed record for each span that changes something, and
`capsulectl verify --bundle` checks the result. The library is capsule-evidence, from
[action-state-group/capsule-evidence](https://github.com/action-state-group/capsule-evidence). Nothing here makes a
payment or calls a model.

## What you need

macOS on Apple silicon or Linux, with Python 3.10 or later (with `venv`), `git`, `curl`, `jq`, `shasum` and `tar`.

## 1. Install

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

That gives you `capsulectl`. Then a folder for this run, with the library:

```bash
export PATH="$HOME/.local/bin:$PATH"
DIR=$HOME/capsule-library-$(date +%Y%m%d-%H%M%S) && mkdir -m 700 "$DIR" && cd "$DIR"
python3 -m venv .venv && . .venv/bin/activate
pip install -q capsule-evidence opentelemetry-sdk
```

## 2. A signing key

```bash
(umask 077; python -c 'from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey as K
from cryptography.hazmat.primitives import serialization as s
open("key.pem","wb").write(K.generate().private_bytes(s.Encoding.PEM, s.PrivateFormat.PKCS8, s.NoEncryption()))')
export CAPSULE_SIGNING_KEY_PATH=$PWD/key.pem
```

`key.pem` is private: do not send it or commit it. Each run of this page makes its own folder and key.

## 3. Add the exporter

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

In your own app, keep the two `add_span_processor` lines. What each record holds, and the other ways to connect
OpenTelemetry, are in
[capsule-evidence's OTel examples](https://github.com/action-state-group/capsule-evidence/tree/main/examples/otel).

## 4. Checkpoint, bundle, verify

```bash
CAPSULE_WITNESS=stub python -c 'import capsule_evidence; capsule_evidence.push("./capsule-ledger")'
CAPSULE_WITNESS=off capsule-evidence verify --store ./capsule-ledger
capsule-evidence bundle ./capsule-ledger --all -o bundle.json
capsulectl verify --bundle bundle.json | jq '{verdict, say}'
```

**Expect:** the last command ends with `"verdict": "VALID"`.

The checkpoint here is a **local stub**: nothing leaves your machine, and nobody else has vouched for the log, so this
does not show that records were not removed before it was cut. For real use, set `CAPSULE_WITNESS_URL` to a witness
you choose ([capsule-evidence's checkpoint page](https://github.com/action-state-group/capsule-evidence/blob/main/docs/checkpoint.md)).
`VALID` means the records are unchanged since they were signed by the key they carry, not that you have checked whose
key that is.

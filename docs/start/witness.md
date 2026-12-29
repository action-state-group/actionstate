# Start: a witness on your own machine

A witness is a service that takes the signed checkpoint of your log (its size, a root hash, a time, the log and key
ids; never your records) and returns a receipt, so that a reader can see the log was registered with someone. This
page runs one on your own machine and checks its receipt. **It shows how the path works; it is not an independent
witness**, because you run both sides. The [Python library page](library.md) comes first: this page uses its folder,
key and `app.py`; keep its terminal, or set `CAPSULE_SIGNING_KEY_PATH=$PWD/key.pem` again.

`capsulectl deal init` offers only the default public witness or none (`--no-witness`), so what is below is for the
Python library, not for a deal profile.

## What you need

The library page's needs, with Python 3.11 or later (the witness needs it), and `openssl`.

## 1. Start the witness

In the library page's folder, with its `.venv` active:

```bash
pip install -q capsule-anchor uvicorn
openssl req -x509 -newkey ed25519 -nodes -days 2 -subj /CN=localhost -addext subjectAltName=DNS:localhost \
  -keyout witness.key -out witness.crt 2>/dev/null
CAPSULE_ANCHOR_SIGNING_KEY=$(python3 -c 'import secrets; print(secrets.token_hex(32))') \
CAPSULE_ANCHOR_PUBLIC_HOST=localhost CAPSULE_ANCHOR_INSECURE_IN_MEMORY=1 \
  uvicorn --factory capsule_anchor.app:create_app --host 127.0.0.1 --port 8443 \
  --ssl-keyfile witness.key --ssl-certfile witness.crt > witness.log 2>&1 &
sleep 8; curl -s --cacert witness.crt https://localhost:8443/health; echo
```

**Expect:** `"ok":true`. The library sends a checkpoint only to an `https` witness whose key you name, which is why
this makes a certificate for `localhost`. The log is in memory and is lost when you stop the witness.

## 2. Name the witness's key

```bash
KEY=$(curl -s --cacert witness.crt https://localhost:8443/.well-known/did.json | python3 -c 'import sys, json, base64
x = json.load(sys.stdin)["verificationMethod"][0]["publicKeyJwk"]["x"]; print(base64.urlsafe_b64decode(x + "==").hex())')
printf '{"directory_version":"1","witnesses":[{"name":"local test witness","endpoint":"https://localhost:8443","key_ids":["%s"],"since":"%s"}]}\n' \
  "$KEY" "$(date -u +%F)" > witnesses.json
python -m capsule_evidence.witness_directory witnesses.json
```

**Expect:** `witnesses.json: ok`.

## 3. Record, checkpoint and verify

```bash
rm -rf capsule-ledger bundle.json
python -c 'from cryptography.hazmat.primitives import serialization as s
k = s.load_pem_private_key(open("key.pem", "rb").read(), None)
open("key.pub.pem", "wb").write(k.public_key().public_bytes(s.Encoding.PEM, s.PublicFormat.SubjectPublicKeyInfo))'
CAPSULE_WITNESS=off python app.py
SSL_CERT_FILE=$PWD/witness.crt CAPSULE_WITNESS_DIRECTORY=$PWD/witnesses.json CAPSULE_WITNESS_URL=https://localhost:8443 \
  python -c 'import capsule_evidence; capsule_evidence.push("./capsule-ledger")'
CAPSULE_WITNESS=off capsule-evidence bundle ./capsule-ledger --all -o bundle.json
CAPSULE_WITNESS=off capsule-evidence verify --bundle bundle.json --witness-directory witnesses.json \
  --public-key-file key.pub.pem
grep 'POST /checkpoints' witness.log
kill %1
```

**Expect:** `A witness's receipt shows the checkpoint was registered with it, under a key this verifier knows.` marked
`PASS`, the witness's line ending `ok (receipt carries no grade label)`, `VALID`, and one `POST /checkpoints` line in
`witness.log`. Without `--public-key-file` the same file reads `INCOMPLETE`: a reader needs your public key from you,
not from the file.

The first run of the witness line prints a long notice about what is sent; that is expected.

`rm -rf capsule-ledger` above deletes the ledger the library page made: keep a copy first if you want it.

*Run as written on 2026-12-29: Linux arm64 (Ubuntu 24.04, Python 3.12), `capsule-evidence` 0.31.0,
`capsule-anchor` 0.4.0.*

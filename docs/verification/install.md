# Install and first record

**Promised by:** [README.md](https://github.com/action-state-group/actionstate/blob/main/README.md) (Install), the release notes of [actionstate/v0.51.0](https://github.com/action-state-group/actionstate/releases/tag/actionstate%2Fv0.51.0) (Install), <https://actionstate.ai/install>
**Needs:** nothing; macOS on Apple silicon or Linux. Three independent paths, each on its own clean machine.

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

### A. The README line

It needs `git`, `curl`, `jq`, `shasum`, `tar` and Python 3.10 or later with `venv`. On a Mac whose `python3` is older
and without Homebrew, this gets one for your user only:

```bash
curl -LsSf https://astral.sh/uv/install.sh | UV_NO_MODIFY_PATH=1 sh && ~/.local/bin/uv python install 3.12
export PATH="$(dirname "$(~/.local/bin/uv python find 3.12)"):$PATH"
```

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

To test the release's own files rather than the current `main` checkout, run the same line with `QUICKSTART_REF=bb34c5a98c6ed342394b01f583e0d5e384860b9c` in front of `/bin/bash`. That pins the source only: the installer still takes the newest release. Check
`"$HOME/.local/bin/capsulectl" plugin ls` afterwards; if it does not list v0.51.0, do not count the run as a v0.51.0 run.

### B. The release notes' install

Download from the release for your platform (`darwin-arm64`, `linux-arm64`, `linux-amd64`): `SHA256SUMS`, `capsulectl-v0.1.29-*`, `capsulectl-{book,deal,presentation}-v0.51.0-*`, `deal-view-v0.51.0.tar.gz`, `standard-history-v0.51.0.tar.gz`. Replace `OS-ARCH` below with your platform. On a Mac use `shasum -a 256` in place of `sha256sum`. Then:

```bash
sha256sum --ignore-missing -c SHA256SUMS
cp capsulectl-v0.1.29-OS-ARCH capsulectl && chmod +x capsulectl
chmod +x capsulectl-*-v0.51.0-OS-ARCH
./capsulectl plugin install ./capsulectl-book-v0.51.0-OS-ARCH
./capsulectl plugin install ./capsulectl-deal-v0.51.0-OS-ARCH
./capsulectl plugin install ./capsulectl-presentation-v0.51.0-OS-ARCH
tar -xzf deal-view-v0.51.0.tar.gz -C ~/.local/lib/capsulectl/plugins
tar -xzf standard-history-v0.51.0.tar.gz -C ~/.local/lib/capsulectl/plugins
./capsulectl plugin ls
```

### C. The site's install page (install, first receipt, its page)

```bash
PLATFORM=$(uname -s | tr A-Z a-z)-$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
tag=v0.47.0 \
  && echo "release: $tag" \
  && base=https://github.com/action-state-group/actionstate/releases/download/actionstate/$tag \
  && curl --fail-early -fsSL -O "$base/SHA256SUMS" \
  && core=$(grep -E " capsulectl-v[0-9]+\.[0-9]+\.[0-9]+-$PLATFORM\$" SHA256SUMS) \
  && [ "$(printf '%s\n' "$core" | wc -l)" -eq 1 ] \
  && core_file=${core##* } && core_tag=${core_file#capsulectl-} && core_tag=${core_tag%-$PLATFORM} \
  && curl --fail-early -fsSL -O "$base/$core_file" -O "$base/capsulectl-$core_tag.sigstore.json" \
  && printf '%s\n' "$core" | sha256sum -c - \
  && gh attestation verify "$core_file" --bundle capsulectl-$core_tag.sigstore.json --repo action-state-group/capsule-evidence --signer-workflow action-state-group/capsule-evidence/.github/workflows/capsulectl-release.yml \
  && echo "attestation verified: $core_file" \
  && cp "$core_file" capsulectl && chmod +x capsulectl \
  && { out=$(./capsulectl plugin install presentation --release actionstate/$tag) || { printf '%s\n' "$out" >&2; false; }; } \
  && echo "plugin installed: presentation" \
  && ./capsulectl --version \
  || { echo "release v0.47.0 could not be installed; see any message above" >&2; false; }
```

```bash
key() { ./capsulectl key generate --output "$1" | sed -n 's/.*"public_key":"\([0-9a-f]*\)".*/\1/p'; }
./capsulectl profile create --name first-receipt --type sqlite --sqlite-path "$PWD/capsules.db" \
  --namespace first-receipt --log-id first-receipt-log \
  --signing-key-file "$PWD/producer.seed" --trusted-key "$(key producer.seed)" \
  --checkpoint-signing-key-file "$PWD/checkpoint.seed" --checkpoint-trusted-key "$(key checkpoint.seed)"
./capsulectl store init --profile first-receipt
echo '{"spec_version":"capsule-seal-request/v1","capsule":{"ActionID":"order-1","ActionType":"fyi","Operator":"me","Developer":"me","Timestamp":"2026-11-29T12:00:00Z"},"payload":{"order":1}}' > request.json
./capsulectl seal --profile first-receipt --request request.json --output receipt.json
./capsulectl verify --profile first-receipt --capsule receipt.json
```

```bash
./capsulectl cll append --profile first-receipt --capsule receipt.json
./capsulectl cll checkpoint create --profile first-receipt
./capsulectl bundle --profile first-receipt --root "$(sed -n 's/.*"capsule_id": *"\([0-9a-f]\{64\}\)".*/\1/p' receipt.json | head -n 1)" --out bundle.json --html receipt.html
```

## What you should see

A: ends `Set-up is done at actionstate <commit>, capsulectl v0.1.29 ...`; `capsulectl plugin ls` lists ten plugins at v0.51.0.
B: every `sha256sum` line `OK`; `plugin ls` shows no `presentations_refused`.
C: `attestation verified`, `plugin installed: presentation`, then `"capsule_identity":"passed"` and `"producer_signature_and_trust":"passed"`; `receipt.html` is written.

## Where to stop

At the first line that stops or that you cannot act on. In C, a `gh` older than 2.56 stops the block: record it.

## What to save

Terminal output, `capsulectl --version`, `capsulectl plugin ls`, `receipt.html` (C).

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

| Path | Platform | Result |
|---|---|---|
| A | Linux arm64 container (Ubuntu 24.04) | pass, about 1 minute |
| A | Linux amd64, full-system emulated VM | pass |
| A | Linux amd64 container under qemu-user | not counted: the Go programs crash inside the emulator (segfaults in the Go runtime), 3 of 3 attempts |
| A | clean macOS account, system Python 3.9.6 | **stops** (Python 3.10 needed; only a Homebrew way is offered) |
| A | same, with a user-level Python 3.12 (uv) | pass |
| B | clean macOS account | pass, after giving each plugin as `./file` |
| C | Linux arm64 container with `gh` | pass at **v0.47.0** (capsulectl v0.1.27): the page does not install v0.51.0 |


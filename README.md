# evidencebook

`evidencebook` is a Go implementation of the evidence layer: a local evidence
store that records evidence and the typed links between records, commits
payload digests while payload bytes are resolved separately, keeps three
distinct classes of index, and answers requests for evidence with portable
bundles that anyone can verify.

A book embeds a commitment substrate and never exposes it. The Checkpointed
Local Log ([CLL Go](https://github.com/action-state-group/checkpointed-local-log/tree/main/go)) is the
reference substrate; a SCITT receipt-holding binding shows the book does not
depend on it. Every record is sealed as an
[Agent Action Capsule](https://github.com/action-state-group/agent-action-capsule),
so a bundle from a book on the CLL substrate verifies, interval and all, with
the neutral Evidence Bundle verifier alone.

## Install

Requires Go 1.27 or newer. In a new directory:

```bash
go mod init example.com/demo
go get github.com/action-state-group/capsule-evidence/go/store@latest
```

## Guide

[docs/GUIDE.md](docs/GUIDE.md) starts with three calls that cover the common
case (record an act, get the report, open a deal), then walks the SDK's paths: join the
loop, seal a Result, build a Report, and serve a History. Each path has a runnable
`Example` on a corpus vector. [VECTORS.md](VECTORS.md) lists the vector sets
this repository holds and where each comes from.

Want to contribute? Start with the [contributor jump-start](docs/contributing/jump-start.md): run the ARD demo, then pick up a `help wanted` issue.

## Use

Save this as `main.go` in that directory and run `go run .` (it ran as written
in a fresh `golang` container against the latest release):

```go
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"log"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

func main() {
	ctx := context.Background()
	_, recordKey, _ := ed25519.GenerateKey(rand.Reader)
	_, checkpointKey, _ := ed25519.GenerateKey(rand.Reader)

	store, err := evidencebook.OpenFileStore("book/records")
	if err != nil {
		log.Fatal(err)
	}
	substrate, err := evidencebook.OpenCLL("book/cll.jsonl", "orders-log", checkpointKey)
	if err != nil {
		log.Fatal(err)
	}
	signer, err := evidencebook.NewEd25519Signer(recordKey)
	if err != nil {
		log.Fatal(err)
	}
	// Payload bytes live in an artifact store (capsule-emit's artifact.Store
	// contract); this is its JSONL backend, trusting the book's signer.
	originals, err := evidencebook.OpenOriginalsFile(ctx, "artifacts.jsonl", "orders", signer.PublicKey())
	if err != nil {
		log.Fatal(err)
	}

	book, err := evidencebook.Open(ctx, evidencebook.Config{
		BookID: "orders", Operator: "example-operator",
		Store: store, Substrate: substrate, Originals: originals, Signer: signer,
	})
	if err != nil {
		log.Fatal(err)
	}

	observed, err := book.Append(ctx, evidencebook.Entry{
		RecordType:    "observation",
		EpistemicType: evidencebook.ObservedEvent,
		SubjectRef:    "order-17",
		Payloads:      [][]byte{[]byte(`{"status":"approved"}`)},
	})
	if err != nil {
		log.Fatal(err)
	}

	bundle, err := book.Bundle(ctx, evidencebook.BundleRequest{Root: observed.RecordID})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("appended %s; bundle of %T\n", observed.RecordID, bundle)
}
```

It writes the book under `./book` and `./artifacts.jsonl`, appends one
observation and builds the bundle rooted at it.

The verbs are `Append`, `Query`,
`Bundle`, `Request`, `Respond`, `Reconcile` and `Close`. See
[docs/design.md](docs/design.md) for how each public type maps to the
specification, the cross-implementation checks, and the known limits.

## Answering requests

`Respond` implements the responder side of the Minimum Evidence
Interoperability Profile, `evidence-interop/0` and `evidence-interop/1`
(agent-action-capsule `spec/interop-profile-v0.md` and
`spec/interop-profile-v1.md`), over the request map of
`draft-mih-agent-evidence-request-00`, which -01 and -02 accept unchanged. A
request naming no profile is answered under `/0`; the envelope names the
profile the request asked for. It takes the request octets with their
media type (`application/json` or `application/cbor`) and answers in the same
encoding with a signed envelope carrying the canonical Artifact, or a signed
refusal with exactly one registered reason. The Artifact depends only on the
subject, the resolved anchor and the derivation: never on the requester, the
nonce, the route or the encoding. `Manifest` returns the profile's
history-free manifest.

A protected subject is answered only to a requester the transport has
authenticated: set `RespondOptions.AuthenticatedRequester` from that
authentication. With it empty, only the `checkpoints` subject (and a `checkpoint_range`) and
the `history_card/1` and `history_card/2` derivations pass the authorization
gate (a request that passes can still be refused for its subject, its coverage
or the operator's unsigned-ask limit), and every other subject gets a signed
refusal: `policy_declined` under the default uniform refusal policy, `not_authorized`
only if the operator opts into `RefusalPolicySpecific`. To see the reason the
gate decided under the uniform policy, set `RespondOptions.OnRefusal`, a
local callback that is never sealed, replied or served. A declared requester
id is never trusted and is not recorded. See the CHANGELOG for the upgrade note.

## Testing evidencebook with your own verifier

To check evidencebook's answers with a verifier you wrote yourself, from the
profile text and with keys you choose to trust, follow
[docs/THIRD-PARTY-VERIFIER.md](docs/THIRD-PARTY-VERIFIER.md). It starts from a
fresh machine. It names the pinned profile, request draft and conformance
vectors, and runs a test responder (`go -C test/interop run ./answer`) that
answers your own request octets. For each vector class it gives the request to
send and the result the vectors specify, and it says what to report back. Its
personal-evidence part reproduces the run the Personal-Agent History vectors
were cut from (`go -C test/interop run ./personal-history`) and gives the result
specified for each of their cases.

## Checking foreign evidence

Adapters check objects produced by other protocols under each protocol's own
verification method and report every property with the method used. The first
is x402 (the payer's signed transfer authorization, the settlement response,
and an optional payee receipt):

```bash
go run github.com/action-state-group/capsule-evidence/go/cmd/capsule-adapt@latest adapt x402 -policy trust-policy.json exchange.http
```

The ACP adapter (`adapt acp`) reads the Agentic Commerce Protocol's checkout
session, order and delegated payment token. ACP signs none of them, so it
reports possession of the exact octets and never a native `PASS`.

See [docs/ADAPTERS.md](docs/ADAPTERS.md) for the interface, what each adapter
checks and does not check, and how a failed check maps to a requirement.

## Development

```bash
cd test/interop   # the only Go module at the root level; the others are under deal/, report/, capsulectl/ and internal/plugin/
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
```

CI also checks bundles both ways: a bundle produced here is verified by the
Python Agent Action Capsule bundle verifier
(`test/interop/python-aac/verify_bundle.py`) and the Python CLL reference
(`test/interop/python-cll/verify_bundle.py`), and a bundle produced in Python
(`test/interop/python-cll/build_bundle.py`) is verified here
(`test/interop/verify`); a tampered copy must fail in each direction. The
profile's reference verifier checks this responder's replies against the
profile's conformance vectors (`test/interop/responder`,
`test/interop/python-profile/verify_responder.py`), over the native stream,
the A2A carriage (`Book.A2A`) and the MCP carriage (`Book.MCP`), and checks
that all three carry a byte-identical canonical Artifact. CI also reproduces
the responder run of the Personal-Agent History vectors byte for byte
(`test/interop/personal-history`), rebuilds the corpus from it, and runs the
corpus's own test. It does the same for a run that files each step under
`correlation.exchange_id`, as capsule-cli#264's deal steps are filed
(`-correlated`), and the History built from that run passes the same test.

## Other implementations and parity

- The Rust and Python stores are capsule-evidence's
  ([`rust/capsule-emit-store`](https://github.com/action-state-group/capsule-evidence/tree/main/rust/capsule-emit-store)
  and [`python-store`](https://github.com/action-state-group/capsule-evidence/tree/main/python-store)),
  which the crate and the package below re-export.
- **Rust:** the `evidencebook` crate in this repository
  ([`rust/evidencebook`](rust/evidencebook/), moved here from
  checkpointed-local-log with its history) implements the same evidence-layer
  semantics over the Rust Checkpointed Local Log: records, epistemic types,
  links, disclosure, retention, requests and reconcile/close.
- **Python:** the `capsule-evidencebook` package in this repository
  ([`python/`](python/), imported as `evidencebook`) implements the book
  and the evidence request interaction on both sides of it: asking,
  receiving and responding, with the same records, checkpoints and reply
  octets as this module. It is on PyPI: `pip install capsule-evidencebook`.
- **The engine:** [`engine/`](engine/) (Go, Python and Rust) evaluates a pack
  against records, live as a guard and after the fact as admission. It was
  capsule-engine, imported here with its history (evidencebook#1291); its
  [README](engine/README.md) describes it, and its conformance vectors are in
  [`vectors/engine/`](vectors/engine/). The `engine` workflow runs its suites
  and `engine result` is the check to require.
- **The skills tree:** [`compiler/`](compiler/) (pack sources and register drafting
  into a compiled pack), [`judge/`](judge/) (judged rows, daily and weekly runs,
  calibration, blind-expert grading), [`packs/`](packs/) (the pack catalog),
  [`skills/`](skills/) (one skill per module), [`examples/`](examples/) (the
  demos and runbooks) and [`vectors/skills/`](vectors/skills/) (their fixtures).
  They were evidencebook-skills, imported here with its history
  (evidencebook#1292); its [README](docs/skills/README.md) describes them. The
  `skills` workflow runs their suites and `skills result` is the check to
  require.
- **Parity vectors** shared across implementations, all checked in CI:
  - `schemas/vendor/epistemic-types.json`: the epistemic type value set
    (`TestEpistemicTypeThreeWayParity`);
  - `testdata/refusal-interop/`: a refusal signed in Python, verified here;
    a refusal signed here is verified in Python;
  - `testdata/evidence-request/`: the request draft's spec-derived request,
    resolution and refusal vectors, vendored with their upstream SHA-256s
    (`TestRequestVectors`, `TestResolutionVectors`, `TestRefusalVectors`);
- **Bundles** are Evidence Bundle v2: anything that verifies one (the Go and
  Python Agent Action Capsule bundle verifiers) checks a bundle from a book.

[docs/design.md](docs/design.md) lists every cross-implementation check.

## License

Apache-2.0 ([LICENSE](LICENSE)), except the files whose SPDX header
says BSD-3-Clause, which are under that license
([LICENSE-BSD-3-Clause](LICENSE-BSD-3-Clause)):

- `.github/workflows/prepare-release.yml`, `.github/workflows/tag-release.yml`
- `test/interop/personal-history/main.go`
- `python/scripts/generate_*_vectors.py`, `python/tests/test_*_vectors.py`
- `deal/rust/tests/card_registration_vectors.rs`
- `deal/python/actionstate_deal/standard_history_card.py`, `deal/python/actionstate_deal/publicsuffix.py`
- `schemas/_judge_types.py`, `schemas/check_evidence_dataset_examples.py`,
  `schemas/check_judge_record_examples.py`, `schemas/check_judgment_extension_examples.py`,
  `schemas/generate_dataset_examples.py`, `schemas/generate_judge_examples.py`
- `spec/check-verification-display-terms.py`

The `capsule-evidencebook` source distribution and the `actionstate-deal` distribution ship some of them, so each is
`Apache-2.0 AND BSD-3-Clause` and carries both texts.

Third-party data keeps its own license, beside it:
[`deal/rust/vendor/x-net-publicsuffix/LICENSE`](deal/rust/vendor/x-net-publicsuffix/LICENSE),
[`deal/python/actionstate_deal/_data/publicsuffix/LICENSE`](deal/python/actionstate_deal/_data/publicsuffix/LICENSE).

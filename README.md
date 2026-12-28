# actionstate

Looking for the evidence store? It moved to [capsule-evidence](https://github.com/action-state-group/capsule-evidence).

`actionstate` is the company layer on top of that evidence, for people who run
AI agents that act and pay on someone's behalf, and for the people who have to
answer for what those agents did. Records are
[Agent Action Capsules](https://github.com/action-state-group/agent-action-capsule)
([agentactioncapsule.org](https://agentactioncapsule.org)). This repository adds:

- **check:** rules run before an act ([`engine/`](engine/), [`packs/`](packs/));
- **record:** what was done ([`deal/`](deal/) for terms and records between two parties);
- **ask:** the other side for evidence, or answer when it asks;
- **verify:** what comes back, including rows judged after the fact by a pinned judge ([`judge/`](judge/));
- **show:** a record, a card or the pages a person reads ([`report/`](report/)).

The Terms Packs, their catalog and the compiler are in [`packs/`](packs/) and [`compiler/`](compiler/).

## Start from what you use

The first three end in a bundle you check with `capsulectl`:

- [A Python library with OpenTelemetry](docs/start/library.md)
- [Claude Code](docs/start/claude-code.md)
- [Goose](docs/start/goose.md)
- An MCP server: [capsule-evidence's MCP example](https://github.com/action-state-group/capsule-evidence/blob/main/examples/mcp-capsule/README.md)
  (repository `action-state-group/capsule-evidence`). It ends in `capsule-evidence verify --store`, not in
  `capsulectl verify --bundle`.
- A Mesh-LLM node: [the capsules plugin](https://github.com/Mesh-LLM/capsules-plugin#readme) (repository
  `Mesh-LLM/capsules-plugin`). Its README ends at the Evidence page in the node's console, not at a command that
  verifies a record.

## Install

On macOS (Apple silicon) or Linux (amd64 or arm64), with `git`, `curl`, `jq`,
`python3` 3.10 or later (with `venv`), `shasum` and `tar`. Intel Macs and Windows are not planned.

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

It installs the latest [release](https://github.com/action-state-group/actionstate/releases)
(`capsulectl`, `capsule-engine` and eleven `capsulectl` plugins) and
clones this repository into `~/outcome-report/evidencebook-skills`. With `gh`
2.68 or later it also checks the release's signature.

Then, for a report over your own Claude Code session's tool calls:
[A report over your own agent's log](examples/terms-pack-report/START.md).

## Use

[The quickstart runbook](examples/quickstart/RUNBOOK.md) goes from that install
to a verified outcome report: compile a pack, book recorded conversations,
judge them, and open a `report.html` that checks itself offline. With no judge
account it uses a mock judge, and the page says so.

To record your own agent's acts from Go and check them against a Terms Pack,
or to build a report page from Go, start with [docs/GUIDE.md](docs/GUIDE.md).

Want to contribute? Start with the [contributor jump-start](docs/contributing/jump-start.md): run the ARD demo, then pick up a `help wanted` issue.

## The store from Go

The store itself is [capsule-evidence](https://github.com/action-state-group/capsule-evidence)'s. This first program stays here until it has moved there.

Requires Go 1.27 or newer. In a new directory:

```bash
go mod init example.com/demo
go get github.com/action-state-group/capsule-evidence/go/store@v0.15.0
```

Save this as `main.go` in that directory and run `go run .` (it ran as written
against `capsule-evidence/go` v0.15.0):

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
Interoperability Profile, `evidence-interop/3` (agent-action-capsule
`spec/interop-profile-v3.md`), over the request map of
`draft-mih-agent-evidence-request-00`, which later drafts accept unchanged. A
request that names an earlier profile, or none, is refused, and so is every
request to a book whose log is in the older format, with a `detail` that says
how its owner starts a new log. It takes the request octets with their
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

## Testing with your own verifier

To check the responder's answers with a verifier you wrote yourself, from the
profile text and with keys you choose to trust, follow
[docs/THIRD-PARTY-VERIFIER.md](docs/THIRD-PARTY-VERIFIER.md). It starts from a
fresh machine. It names the pinned profile, request draft and conformance
vectors, and runs a test responder (`go -C test/interop run ./answer`) that
answers your own request octets. For each vector class it gives the request to
send and the result the vectors specify, and it says what to report back. Its
personal-evidence part reproduces the run the Personal-Agent History vectors
were cut from (`go -C test/interop run ./personal-history`) and gives the result
specified for each of their cases.

## Development

```bash
cd test/interop   # the only Go module at the root level; the others are under deal/, report/, plugin/go/ and internal/plugin/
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

[VECTORS.md](VECTORS.md) lists the vector sets this repository holds.

- The Rust and Python stores are capsule-evidence's
  ([`rust/capsule-emit-store`](https://github.com/action-state-group/capsule-evidence/tree/main/rust/capsule-emit-store)
  and [`python-store`](https://github.com/action-state-group/capsule-evidence/tree/main/python-store)),
  which the crate and the package below re-export.
- **Rust:** the `evidencebook` crate in this repository
  ([`rust/evidencebook`](rust/evidencebook/), moved here from
  checkpointed-local-log with its history) implements the same evidence-layer
  semantics over the Rust Checkpointed Local Log: records, epistemic types,
  links, disclosure, retention, requests and reconcile/close.
- **Python:** the `capsule-evidencebook` package has moved, and 0.1.1 is its final release. Install
  [`capsule-evidence-store`](https://pypi.org/project/capsule-evidence-store/) for the store and
  [`actionstate-deal`](https://pypi.org/project/actionstate-deal/) for `evidence` and `row_status`
  ([`deal/python/`](deal/python/)).
- **Parity vectors** shared across implementations, all checked in CI:
  - `schemas/vendor/epistemic-types.json`: the epistemic type value set
    (`TestEpistemicTypeThreeWayParity`);
  - `testdata/refusal-interop/`: a refusal signed in Python, verified here;
    a refusal signed here is verified in Python;
  - `testdata/evidence-request/`: the request draft's spec-derived request,
    resolution and refusal vectors, vendored with their upstream SHA-256s
    (checked in `capsule-evidence`'s `go/store` by `interop_vectors_test.go`,
    `interop_resolution_test.go` and `unavailable_window_test.go`, and in
    Rust and Python; see [VECTORS.md](VECTORS.md));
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
- `deal/python/actionstate_deal/standard_history_card.py`
- `schemas/_judge_types.py`, `schemas/check_evidence_dataset_examples.py`,
  `schemas/check_judge_record_examples.py`, `schemas/check_judgment_extension_examples.py`,
  `schemas/generate_dataset_examples.py`, `schemas/generate_judge_examples.py`
- `spec/check-verification-display-terms.py`

The `capsule-evidencebook` source distribution and the `actionstate-deal` distribution ship some of them, so each is
`Apache-2.0 AND BSD-3-Clause` and carries both texts.

Third-party data keeps its own license, beside it:
[`deal/rust/vendor/x-net-publicsuffix/LICENSE`](deal/rust/vendor/x-net-publicsuffix/LICENSE),
[`deal/python/actionstate_deal/_data/publicsuffix/LICENSE`](deal/python/actionstate_deal/_data/publicsuffix/LICENSE).

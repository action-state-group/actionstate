# Testing evidencebook with your own verifier

This page is for a developer who wants to check evidencebook's answers with a
verifier they wrote themselves. You write the requests, you choose which keys
to trust, and you verify the replies. You need nothing from us beyond this
page and the public documents it links to.

This is the third-party verifier test in §8 of this repository's
[evidence interoperability requirements](PRD-EVIDENCE-INTEROP.md), for the
Minimum Evidence Interoperability Profile, `evidence-interop/3`. You implement
the requester and verifier sides from the profile text, using none of
evidencebook's code and none of the Agent Action Capsule (AAC) project's client
or verifier code. Then you show that your verifier gives the results the
profile's conformance vectors specify for these classes: positive, invariance,
tampered, declined, missing evidence, backdated acceptance and unsupported
version.

§8 also asks for one personal-evidence disclosure to be processed alongside a
service-evidence response, each keeping its own units and source assertions.
Sections 1 to 5 cover the service-evidence response. Section 6 covers the
personal-evidence disclosure: a holder's History at the Basic level of the
Personal-Agent History Profile, with its own conformance vectors, which this
repository's `Respond` produced. Section 6.4 says how to keep the two apart.

Section 7 adds a third input that no test program made: a bundle that a node
on a live test network sealed and published, with the per-property findings
recorded when it was published.

The commands below are for a Unix shell (bash or zsh) on Linux or macOS, with
`git` and `curl` installed. `test/cleanroom/run.sh` in this repository runs all
of them and checks every value this page states; `test/cleanroom/Dockerfile`
builds a container that holds only Debian, `git`, `curl` and Go to run it in
(§8).

## 1. The normative inputs

All three come from the public
[agent-action-capsule](https://github.com/action-state-group/agent-action-capsule)
repository, pinned at commit `8e4a5d13d3a748c55326cb2d305be86b653c7b46`.
Read them at that commit, not at the tip of `main`, which may have moved on.
The personal-evidence part (§6) is written against the same revision of the
interop profile.

| Input | Path at the pinned commit |
|---|---|
| The profile | `spec/interop-profile-v3.md` |
| The request draft the profile builds on, at the revision it pins | `spec/draft-mih-agent-evidence-request-02.txt` |
| The profile's conformance vectors | `vectors/interop-profile-v3/` (`vectors.json`, with `README.md` explaining how to read it) |

The vectors at this commit hold 78 cases. They are byte-for-byte the same as
when they were last regenerated, in commit
`6f8afae337d82149c493e836739ebd6e901c25b0`. evidencebook's continuous
integration runs the profile's reference verifier against this responder over
these same vectors.

Download them into a working directory:

```bash
mkdir -p ~/eb-verifier-test && cd ~/eb-verifier-test
AAC=8e4a5d13d3a748c55326cb2d305be86b653c7b46
for f in spec/interop-profile-v3.md spec/draft-mih-agent-evidence-request-02.txt \
  vectors/interop-profile-v3/README.md vectors/interop-profile-v3/manifest.json \
  vectors/interop-profile-v3/vectors.json vectors/interop-profile-v3/SHA256SUMS; do
  curl -fsSL --create-dirs -o "aac/$f" \
    "https://raw.githubusercontent.com/action-state-group/agent-action-capsule/$AAC/$f"
done
(cd aac/vectors/interop-profile-v3 && sha256sum -c SHA256SUMS)
```

On macOS, use `shasum -a 256 -c SHA256SUMS` in the last line. All three files
should report `OK`.

## 2. Install Go and get evidencebook

evidencebook needs Go 1.27.5 or newer (see `go.mod`). If `go version` already
reports 1.27.5 or newer, skip the first three lines. Otherwise install Go into
your home directory. Use `linux-amd64` as shown, or swap in your platform:
`linux-arm64`, `darwin-arm64` or `darwin-amd64`. The full list is at
<https://go.dev/dl/>.

```bash
mkdir -p "$HOME/sdk"
curl -fsSL https://go.dev/dl/go1.27.5.linux-amd64.tar.gz | tar -C "$HOME/sdk" -xz
export PATH="$HOME/sdk/go/bin:$PATH"
go version
cd ~/eb-verifier-test
git clone https://github.com/action-state-group/evidencebook.git
cd evidencebook
```

Every remaining command runs from this `evidencebook` directory. The first
`go build` downloads evidencebook's Go dependencies and compiles. That takes a
minute or two. Later builds start within a few seconds.

## 3. The test responder

`test/interop/answer` is a test command, not part of evidencebook's API. It
reads one request from a file or from stdin, with its media type, and writes the
signed reply that evidencebook's `Respond` returns for it.

```bash
go -C test/interop build -o "$PWD/answer" ./answer
./answer -info
```

`-info` prints what you need to pin and to ask for:

- `responder_key`: the Ed25519 key that signs every envelope and refusal. This
  is the profile's key identifier form (§5.2).
- `checkpoints`: two signed checkpoints. For each, `expected_pin` is the
  digest you put in a request's `coverage`, and `log_key` is the
  `(iss, sub, kid)` of the checkpoint's signer.
- `records`: the digests of the seven records the book holds, in log order.
  The first three are under both checkpoints. The last four are only under
  the second.
- `manifest`: the profile's manifest (§11.4.2).

Each run creates a new book in a temporary directory and seeds it the same way,
using test keys whose seeds are the SHA-256 of public labels. So these values
are the same on every run and on every machine:

| Value | |
|---|---|
| `responder_key` | `e84fed8190a6116016bf68ef2fc1780a919e9ed2d9f88efb895a954ffd7f0117` |
| log key `kid` | `c82acf66ef2bdc106017544b91873dfbdc92f0963b099d49b0f621bedf76e2af` |
| checkpoint 1 `expected_pin` | `632324e2de83e5d6b985938bbf48531b4da0e993796114b107dfe87b64021f49` (`iss` `evidence-stream-1`, `sub` `evidence-stream-1`) |
| checkpoint 2 `expected_pin` | `16ae241ea65ecb5d8e84b74a31eda27893b0e46910e7c05af9bd059459304740` (`iss` `evidence-stream-1`, `sub` `evidence-stream-1`) |
| record 1 | `9ee397aff9224efcd4e1f2dfbd2cc09b7764e676bc4d1ac37ada9d156fb7a116` |
| record 2 | `a5a6a3a8edbaf8b84808e36cf7020b11136126620bef4f5b6174790de8b0c6d4` |
| record 3 | `19477cb8d49e03ee5cbca2d40d3dde694dcfe78fbf6d7f586ed76e185fe1961a` |
| record 4 | `39a9bbc033c5e4e4add0601b9c3fa70f53b30c184c791cb7e54b66f1fac3833c` |
| record 5 | `dfa50c357cf7e08998c8dc3f6ddd0e7819fe653534f5726c60edbd5733c786d4` |
| record 6 | `ead1f97e9710a7c2bb1ab2a83964433f26ce12b2ee845517a02b4a539caea691` |
| record 7 | `1767d96492dc2c22c5d648cd9077b131e1a28fef6a69d119693ecd94c8a61487` |

The responder key and the log key are the vectors' `responder` and `log` test
keys (`test_keys` in `vectors.json`). You can derive both yourself from their
`seed_label`. **They are test keys whose private halves anyone can compute.
Trusting them is your own choice, for this test only. Never use them for
anything else.**

Nothing in the reply depends on how you reach the command. Only `issued_at`
(the time of the run), `request_digest` (the SHA-256 of your request octets)
and the signature over them change from run to run. The canonical Artifact
for a given subject, anchor and derivation is the same for every requester it is answered to, whatever
the nonce, encoding or run (profile §6.2).

Options:

| Option | Meaning |
|---|---|
| `-media-type` | `application/json` or `application/cbor`, the encoding of your request. The reply comes back in the same encoding |
| `-in`, `-out` | request file and reply file; `-` (the default) is stdin or stdout |
| `-requester` | stands in for your transport's authentication. It is the identity a transport would have authenticated you as. Without it, only the `checkpoints` and `checkpoint_range` subjects and the `history_card/1` and `history_card/2` derivations are answered, and every other subject is refused with `not_authorized`. Every seeded record names `alice` as its counterparty: only `alice` is answered a record or exchange, and any other name is refused them with `not_authorized` |
| `-decline` | answer from a responder that has no capacity left for any request. The reply is a signed `capacity_exceeded` refusal |

The command uses neither a network nor a server. evidencebook also carries this
exchange over the profile's other bindings (A2A and MCP, §11.4). The
profile requires the same Artifact on every binding, so this test needs only
the octets.

## 4. Requests

You build the request octets yourself. Under the profile you MUST encode them
deterministically: JCS (RFC 8785) for JSON, or RFC 8949 §4.2.1 deterministic
CBOR (§5.1). Keep the exact octets you sent, because `request_binding` is
checked against them. Each command below writes one request with `printf`, so
that you can compare your own encoder's output with it, and then gets the reply.

```bash
mkdir -p run
PIN=16ae241ea65ecb5d8e84b74a31eda27893b0e46910e7c05af9bd059459304740
REC=19477cb8d49e03ee5cbca2d40d3dde694dcfe78fbf6d7f586ed76e185fe1961a
```

**Positive.** Record 3 under checkpoint 2, as `alice`:

```bash
printf '%s' '{"coverage":{"expected_pin":"'$PIN'"},"nonce":"alice-1","profile":"evidence-interop/3","subject":{"record":"'$REC'"}}' > run/positive.req.json
./answer -media-type application/json -requester alice -in run/positive.req.json -out run/positive.reply.json
```

**Invariance.** The same question, as `alice` again with another nonce, in
deterministic CBOR. Your encoder's output must be these 211 bytes, with SHA-256
`086bb7b12c925604b1dcbdcf6a4d682cf4cb71e24470d7667caa75554504793c`:

```bash
printf '%b' '\xa4\x65nonce\x65again\x67profile\x72evidence-interop/3\x67subject\xa1\x66record\x78\x40'$REC'\x68coverage\xa1\x6cexpected_pin\x78\x40'$PIN > run/invariance.req.cbor
./answer -media-type application/cbor -requester alice -in run/invariance.req.cbor -out run/invariance.reply.cbor
```

Under `counterparties` a record is answered to its one counterparty, so this
pair varies the nonce and the encoding, not the caller. Check this pair
together with the positive pair (`run/positive.*`).

**Declined.** The positive request, sent to a responder that declines it for
its own load:

```bash
./answer -media-type application/json -requester alice -decline -in run/positive.req.json -out run/declined.reply.json
```

**Missing evidence: no such subject.** A record digest this book does not
hold (the SHA-256 of the empty string):

```bash
printf '%s' '{"coverage":{"expected_pin":"'$PIN'"},"nonce":"alice-2","profile":"evidence-interop/3","subject":{"record":"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"}}' > run/missing.req.json
./answer -media-type application/json -requester alice -in run/missing.req.json -out run/missing.reply.json
```

**Unsupported version.** A profile identifier this responder does not
implement:

```bash
printf '%s' '{"coverage":{"expected_pin":"'$PIN'"},"nonce":"alice-3","profile":"evidence-interop/9","subject":{"record":"'$REC'"}}' > run/unsupported.req.json
./answer -media-type application/json -requester alice -in run/unsupported.req.json -out run/unsupported.reply.json
```

**Unsupported version: none named.** The same request without its `profile`
member:

```bash
printf '%s' '{"coverage":{"expected_pin":"'$PIN'"},"nonce":"alice-5","subject":{"record":"'$REC'"}}' > run/unversioned.req.json
./answer -media-type application/json -requester alice -in run/unversioned.req.json -out run/unversioned.reply.json
```

**Missing evidence: recorded absence.** An absence is the requester's own
record that no reply came within its window (§6.4), so the responder plays no
part. Write a request, do not send it, and once your window has closed write
your absence record for it. Below is an unsigned example. A signed one adds
`key_id` and `sig` under your own key, both or neither. Its signing input is
JCS of every member except `sig`, so `key_id` is signed (§6.4). That differs
from a refusal's signing input, which leaves `key_id` out:

```bash
printf '%s' '{"coverage":{"expected_pin":"'$PIN'"},"nonce":"alice-4","profile":"evidence-interop/3","subject":{"record":"'$REC'"}}' > run/absence.req.json
D=$( (sha256sum run/absence.req.json 2>/dev/null || shasum -a 256 run/absence.req.json) | cut -d' ' -f1)
printf '%s' '{"outcome":"recorded_absence","recorded_at":"2026-10-12T00:01:10Z","request_digest":"'$D'","window":{"closed":"2026-10-12T00:01:10Z","opened":"2026-10-12T00:00:10Z"}}' > run/absence.record.json
ls run
```

`ls run` should list 13 files.

## 5. What to verify, and what result is specified

Verify each exchange with your own verifier and the trust policy you chose:

- `responder_keys`: the `responder_key` above;
- `log_keys`: the two `log_key` entries from `-info`;
- offline, with `evaluation_time` the time you verify.

For the classes the responder cannot produce (tampered replies, backdated
acceptance, and the verifier-side unsupported-version cases), run your verifier
over the named vector case's own `inputs`, under that case's own `pins`. Those
cases are signed with the same test keys.

The result specified for each exchange is the `expected` block of the vector
case named in the table: each reply's `message_type`, every per-property status
in `properties` (§7), and for requirement `r-record` the §8.1 `row`, `status`,
`sufficiency` and `verdict`. Where a reply comes from this responder, the
digests differ from the vectors', because this book holds different records.
So compare everything except the digests that name those bytes:
`request_digest` (`request_digests` and `artifact_digest` in the invariance
case) and the digests in `claim`. Check those against your own request octets
and the replies you received instead (§8.3).

| Class | What you run | Vector case whose `expected` is the specified result | In short |
|---|---|---|---|
| Positive | `run/positive.req.json` and its reply | `valid-exchange` | envelope; every required property `PASS`; row `envelope-7`: `UNKNOWN`, `UNKNOWN`, `not_evaluable`, because the profile fixes no content rule, so with no content evaluator the requirement is `UNKNOWN`; `claim.evidence` is the `artifact_digest`, and `claim.proofs` is the `cll-inclusion-proof` entry |
| Invariance | the positive pair and the second CBOR pair, as one set of two exchanges | `invariance-two-nonces-two-transports` | two envelopes, each as for the positive class; the Artifact octets are identical; `caller_invariance` `PASS` |
| Tampered | the vector inputs of `tampered-artifact`, `wrong-request-digest`, `envelope-bad-signature`, `envelope-untrusted-responder`, `envelope-subject-mismatch`, `envelope-anchor-not-the-pin`, `verification-material-tampered`, `inclusion-proof-forged-and-signed`, `envelope-small-order-key`, `envelope-identity-r`, `forged-refusal-untrusted-key`, `forged-refusal-bad-signature`, `forged-refusal-small-order-key`, `forged-refusal-identity-r`, `refusal-policy-digest-tampered`, `refusal-policy-digest-stripped`, `refusal-policy-digest-unsigned`, `refusal-policy-digest-not-a-digest`, `refusal-no-profile-policy-digest-signed` and `refusal-unimplemented-identifier-policy-digest-not-a-digest` | each case itself | the property each case breaks is `FAIL`; row `envelope-2` (`INSUFFICIENT`) for the ten envelope cases and `refusal-failed` (`UNKNOWN`) for the ten refusals. A conforming responder never sends these. To check your verifier on this responder's bytes as well, flip one bit of the decoded `artifact` in `run/positive.reply.json`: `artifact_digest` is then `FAIL`, row `envelope-2` |
| Declined | `run/positive.req.json` and `run/declined.reply.json` | `capacity-exceeded` | refusal `capacity_exceeded`; every refusal property but `responder_key_current` `PASS`; row `refusal-capacity_exceeded`: `UNKNOWN`, `UNKNOWN`, `not_evaluable`. The responder says it has no room, which says nothing about the record |
| Declined | the vector inputs of `declined` | the case itself | refusal `policy_declined`: the responder's policy does not answer this; row `refusal-withheld`: `WITHHELD`, `GAP`, `not_evaluable`, with presentation `analysis` or `story`. This test responder has no policy that declines, so the case comes only from the vectors |
| Declined | the vector inputs of `request-unauthenticated` | the case itself | refusal `request_unauthenticated`; row `refusal-request_unauthenticated`: `UNKNOWN`, `UNKNOWN`, `not_evaluable` |
| Missing evidence | `run/missing.req.json` and its reply | `missing-evidence-no-such-subject` | refusal `no_such_subject`; row `refusal-no_such_subject`: `NOT_FOUND`, `GAP`, `not_evaluable` |
| Missing evidence | the vector inputs of `refusal-policy-digest-signed`, `refusal-policy-digest-absent`, `refusal-no-profile-verifies`, `refusal-no-profile-policy-digest-unbound`, `refusal-unimplemented-identifier-policy-digest-unbound` and `refusal-unimplemented-identifier-policy-digest-signed` | each case itself | the same refusal with and without a `policy_digest`, to a request that names `evidence-interop/3`, no profile or an identifier you do not implement: `refusal_signature` `PASS` over the signing input §6.3 of the profile gives for that request, and the same row `refusal-no_such_subject` |
| Missing evidence | `run/absence.req.json` with `run/absence.record.json` and no reply | `missing-evidence-recorded-absence` | absence form `conforming`; row `absence`: `UNKNOWN`, `UNKNOWN`, `not_evaluable`; presentation `story` |
| Missing evidence | the vector inputs of `missing-evidence-recorded-absence-signed`, `missing-evidence-recorded-absence-key-id-unsigned`, `missing-evidence-recorded-absence-key-id-without-sig` and `missing-evidence-recorded-absence-sig-without-key-id` | each case itself | the signed record: form `conforming`, and the same row `absence` as the unsigned one. The other three are signed over the refusal's signing input, or carry `key_id` or `sig` alone: form `not_conforming`, with no requirement row and no claim. These are requester-side records signed by the vectors' requester test key, so they come only from the vectors |
| Backdated acceptance | the vector inputs of `acceptance-absent` and `acceptance-backdated-A-no-ordering-evidence` to `acceptance-backdated-G-policy-requires-other-party`, including `acceptance-after-action-D`, and of `acceptance-equal-time-H` and `acceptance-after-action-by-a-second-I` | each case itself | each candidate's §11.1.7 properties and the §11.1.8 finding. These are acceptance records and receipts (§11.1), which no responder sends, so they come only from the vectors |
| Unsupported version | `run/unsupported.req.json` and its reply | `unsupported-version-refused` | refusal `request_malformed`; row `refusal-deadline_or_malformed`: `UNKNOWN`, `UNKNOWN`, `not_evaluable` |
| Unsupported version | `run/unversioned.req.json` and its reply | `request-without-profile-refused` | the same refusal and row: a request that names no profile asks for no version, and is refused. The refusal's `detail` says so and lists the supported identifiers |
| Unsupported version | the vector inputs of `unsupported-version-mismatch`, `unsupported-version-absent` and `unsupported-version-unimplemented` | each case itself | `profile_version` `FAIL`, `NOT_PRESENT` or `NOT_CHECKED` respectively, under the version rules of §3.3 step 5. A conforming `evidence-interop/3` responder never sends these envelopes |

The vectors also hold cases outside these seven classes: foreign objects (§5.1),
lifecycle (§11.2) and carriage (§11.4). They are welcome but not required.

The Artifact this responder returns is an Agent Action Capsule record, in
JSON. You do not need to interpret it. Every property above treats it as
octets.

## 6. Personal evidence: a holder's History

The personal-evidence part uses the Personal-Agent History Profile v0
(`personal_history_basic/1`, its Basic level), an informational host profile
written against the interop profile of §1. In it, the subject is a holder's
signing key, and the unit is a deal the holder selected for one recipient. A
History is a recipient-specific disclosure: one request and one envelope per
selected deal, all under a definition document that names the recipient and the
selection. The request's `derivation` is the SHA-256 of that document.

### 6.1 The inputs

The host profile and its vectors are in the `evidencebook` clone of §2:

| Input | Path in `evidencebook` |
|---|---|
| The host profile | `spec/personal-agent-history-profile-v0.md` |
| Its conformance vectors | `testdata/personal-history-basic-v0/` (`vectors.json`, 23 cases, with `README.md` explaining how to read it) |
| The responder run the vectors are built from | `testdata/personal-history-basic-v0/responder-run.json` |
| The program that produced that run | `testdata/personal-history-basic-v0/producer/main.go` |

The Evidence Result document the profile takes its claim, sufficiency and
verdict from, `spec/evidence-result-v0.md`, is in the §1 repository at the §1
commit. So is the interop profile the host profile is written against, which
§1 already downloaded, with the request draft at the revision both pin.

Download the Evidence Result document next to the §1 inputs, and check the
corpus:

```bash
cd ~/eb-verifier-test
AAC=8e4a5d13d3a748c55326cb2d305be86b653c7b46
curl -fsSL --create-dirs -o aac/spec/evidence-result-v0.md \
  "https://raw.githubusercontent.com/action-state-group/agent-action-capsule/$AAC/spec/evidence-result-v0.md" &&
  cd evidencebook &&
  (cd testdata/personal-history-basic-v0 && sha256sum -c SHA256SUMS)
```

On macOS, use `shasum -a 256 -c SHA256SUMS` in the last line. All five corpus
files should report `OK`. `vectors.json` has SHA-256
`0328e59fd25cb76d5abf53b2b51daf095e5317dcc5918fe575dc97e397354c36`.

### 6.2 Reproduce the responder run

The vectors' positive run is not hand-made. It is the octets that the store's
`Respond`, unmodified, sent. The store is `go/store` of
[capsule-evidence](https://github.com/action-state-group/capsule-evidence),
which holds the same run as `go/vectors/testdata/personal-history-basic-v0/responder-run.json`.
The program that drove it is in
this repository as `test/interop/personal-history`. It seeds a holder stream of
four deals, with a checkpoint after the sixth record and another after the
eighth, and registers the Basic level definition for one recipient. Then it
asks for each deal as the requester each exchange names. Its clock is fixed and
its keys are test keys, so every run on every machine gives the same bytes.

Its `main.go` makes the same calls as the corpus's `producer/main.go`. It also
has a `-correlated` flag that adds a second run, which is not the corpus's. Without the flag
the output is the corpus run, byte for byte.

In the `evidencebook` clone of §2:

```bash
cd ~/eb-verifier-test/evidencebook
PH=testdata/personal-history-basic-v0
go -C test/interop build -o "$PWD/personal-history" ./personal-history
./personal-history > run/responder-run.json
cmp "$PH/responder-run.json" run/responder-run.json
(sha256sum run/responder-run.json 2>/dev/null || shasum -a 256 run/responder-run.json) | cut -d' ' -f1
```

Both `cmp` commands print nothing, and the last line prints
`103fb6e80e12899795227cbf5b44b8e45afea4b700c4a3661b74633baa50a543`. That is
`run_sha256` in the corpus `manifest.json`. evidencebook's continuous
integration reproduces the run on every change, so a later commit gives the
same bytes. If yours does not, report it as a finding.

The run holds every request and reply as the octets carried, the definitions,
the holder stream (four deals, three selected, eight records) and its two
checkpoints. Your verifier can read the exchanges from your own copy. For the
cases whose `source` is `responder`, the vector inputs are those same octets.

### 6.3 What to verify, and what result is specified

Each case pins its own policy in `pins`. Use it as given:

- `trust_policy`: the holder key
  `27cb07b534232cb4f4b7b269a8436fafb17c19be41fbab20ac948d1c81b0a034` as the
  only accepted responder key (`mutant-second-trusted-key` adds the second
  holder key `020126b36be66edbb505b7c18f5164055d99e457f0cdf42b0430ea0c93c00a1b`),
  and the holder log key
  `74897b69738198f3322a53d7e4ac2f70ffd568e7303f8549655ccffe14d28320` for
  `iss` and `sub` `holder-stream-1`, once for each of its two checkpoints. The
  two tick cases (`multi-stream-earlier-tick` and `mutant-tick-path-consistency-changed`)
  add the holder tick log's two checkpoints, `iss` and `sub` `holder-tick-log`, under the same
  key;
- `verification_policy`: offline, `evidence-interop/3`, its two CLL kinds;
- the contract `H@1`, with SHA-256
  `5d4b7da72c8de9ef089f02b4f39dde25fe06d7659c9b4800e5fe79c6e8b12d34`, given
  in `contract.document`. Its one requirement, `r-deal-steps`, has a Basic
  level answer as its only evidence;
- `evaluation_time` `2026-10-15T01:00:00Z`.

These are test keys, derived from the `seed_label` values in `test_keys` like
the keys of §3. **Trust them for this test only.**

A case's `inputs` is either a History in the profile's one-file form (§8.2:
`history`, `definition`, `exchanges`) or, for the refusal, one `request` and
its `reply`. The requests are the recipient's own (`recipient-1`, `mode`
`asked`), but your verifier did not send them. For every History case:

1. verify each exchange as §7.3 of the interop profile describes, and apply the host profile's §6.1 to decide
   whether each envelope is accepted;
2. evaluate the seven History properties of the host profile's §6.2 over the
   accepted envelopes only;
3. for an accepted History, derive each selected deal's state (host profile §5).

The specified result is the case's whole `expected` block: per exchange, its
`properties`, `accepted`, row for `r-deal-steps` and `claim`; then
`history_properties`, `accepted`, and `deal_states` for the accepted History.
`fails` names the property the host profile's §6.4 table names for that
mutant. It is one of those the table below lists. Unlike §5, compare the
digests too: these cases are fixed octets, not replies to requests of your own,
so every value must match.

In every case, an accepted envelope has `profile_version`, `envelope_signature`, `responder_trust`, `issued_at_form`, `request_binding`, `subject_binding`, `artifact_digest` and `anchor_match` `PASS`; `responder_key_current` and `anchor_inclusion` `NOT_CHECKED`; and `verification_binding` `NOT_PRESENT`.
Its row for `r-deal-steps` is `envelope-4`: `UNKNOWN`, `UNKNOWN`, `not_evaluable`, and its `claim.proofs` is empty.
An envelope that is not accepted has the one property the table names as `FAIL`, and its row is `envelope-2`: `INSUFFICIENT`, `INSUFFICIENT`, `not_evaluable`.
`anchor_inclusion` stays `NOT_CHECKED` because the interop profile registers
no verification material for a derivation's answer. So no case yields `met` or
`not_met`. The Basic level makes no outcome claim for a requirement to meet.

| Case | Source | What it holds | Envelopes accepted | Envelope not accepted | History property `FAIL` | History |
|---|---|---|---|---|---|---|
| `history-basic` | responder | the History: three of the four deals, at the second checkpoint | 3 of 3 | none | none | accepted |
| `mutant-step-kind-in-transit` | derived | one step's kind changed in an artifact after signing, not re-signed | 2 of 3 | exchange 1: `artifact_digest` `FAIL` | `selection_coverage` | not accepted |
| `mutant-deal-added-to-definition` | derived | the run's replies, under a definition with one more deal | 3 of 3 | none | `definition_binding`, `selection_coverage` | not accepted |
| `mutant-envelope-for-deal-not-selected` | responder | the History and an envelope, signed by the holder key, for the deal not selected | 4 of 4 | none | `selection_coverage` | not accepted |
| `mutant-selected-deal-not-answered` | derived | the replies for two of the three selected deals | 2 of 2 | none | `selection_coverage` | not accepted |
| `mutant-second-trusted-key` | derived | one envelope re-signed by the second holder key, which the case's pins also trust | 3 of 3 | none | `single_signer` | not accepted |
| `mutant-deal-at-another-anchor` | responder | one deal asked for and answered at the first checkpoint | 3 of 3 | none | `single_anchor` | not accepted |
| `mutant-deal-at-another-anchor-request-at-history-anchor` | derived | that answer, re-signed over a request that names the History's checkpoint | 2 of 3 | exchange 3: `anchor_match` `FAIL` | `selection_coverage` | not accepted |
| `mutant-record-kind-outside-list` | derived | one record's `record_type` changed to a kind outside the host profile's §3, re-signed by the holder key | 3 of 3 | none | `record_kinds` | not accepted |
| `mutant-member-outside-reads` | derived | `counterparty_ref` added to one record, re-signed by the holder key | 3 of 3 | none | `artifact_form` | not accepted |
| `mutant-definition-reads-widened` | responder | answers under a definition whose `reads` adds `statement` and `counterparty_ref` | 3 of 3 | none | `definition_form` | not accepted |
| `multi-stream-one-tick` | derived | the three deals of `history-basic`, each moved to a stream of its own and answered at one witnessed checkpoint tick (a label digest, see the note below), re-signed by the holder key | 3 of 3 | none | none | accepted |
| `mutant-multi-stream-mixed-anchor` | derived | `multi-stream-one-tick` with one deal answered at its own stream's checkpoint | 3 of 3 | none | `single_anchor` | not accepted |
| `mutant-artifact-not-jcs` | derived | a space added after the opening brace in history-1's artifact, re-signed by the holder key | 3 of 3 | none | `artifact_form`, `record_kinds` | not accepted |
| `mutant-entry-digest-not-digest` | derived | the first record's digest in uppercase hex in history-1's artifact, re-signed by the holder key | 3 of 3 | none | `artifact_form` | not accepted |
| `mutant-entry-leaf-index-text` | derived | the first record's leaf_index as text in history-1's artifact, re-signed by the holder key | 3 of 3 | none | `artifact_form` | not accepted |
| `mutant-read-member-object` | derived | the first record's committed_at replaced by an object in history-1's artifact, re-signed by the holder key | 3 of 3 | none | `artifact_form` | not accepted |
| `mutant-committed-at-fraction` | derived | the first record's committed_at given with fractional seconds in history-1's artifact, re-signed by the holder key | 3 of 3 | none | `artifact_form` | not accepted |
| `mutant-event-time-claim-offset` | derived | the first record's event_time_claim given as +00:00 in history-1's artifact, re-signed by the holder key | 3 of 3 | none | `artifact_form` | not accepted |
| `mutant-epistemic-type-outside-el` | derived | the first record's epistemic_type made verified_fact in history-1's artifact, re-signed by the holder key | 3 of 3 | none | `artifact_form` | not accepted |
| `multi-stream-earlier-tick` | derived | `multi-stream-one-tick` requested at a tick log checkpoint and re-signed by the holder key, with a tick path for history-3's stream | 3 of 3 | none | none | accepted |
| `mutant-tick-path-consistency-changed` | derived | `multi-stream-earlier-tick` with one octet of the consistency proof's last right peak flipped | 3 of 3 | none | none | accepted |
| `refused-other-requester` | responder | a request under the definition from `requester-2`, who is not its recipient | no envelope | refusal `not_authorized`; every refusal property `PASS` except `responder_key_current` `NOT_CHECKED`; row `refusal-withheld`: `WITHHELD`, `GAP`, `not_evaluable` | no History | no History |

For `history-basic`, `deal_states` counts 3 selected deals: 1 with a recorded failed step, 2 with recorded completed steps only, 0 with no recorded step.

For `multi-stream-earlier-tick`, `deal_states` counts 3 selected deals: 1 with a recorded failed step, 2 with recorded completed steps only, 0 with no recorded step. These are the same three deals as in `history-basic` (selected deals, 3 in `multi-stream-earlier-tick`).

For `mutant-tick-path-consistency-changed`, `deal_states` counts 3 selected deals: 1 with a recorded failed step, 2 with recorded completed steps only, 0 with no recorded step. These are the same three deals as in `history-basic` (selected deals, 3 in `mutant-tick-path-consistency-changed`).

For `multi-stream-one-tick`, `deal_states` counts 3 selected deals: 1 with a recorded failed step, 2 with recorded completed steps only, 0 with no recorded step. These are the same three deals as in `history-basic` (selected deals, 3 in `multi-stream-one-tick`).

The multi-stream cases are derived, not part of the responder run: each
selected deal's records move to a stream of their own, and each request names
one tick. That tick, and the stream checkpoint in
`mutant-multi-stream-mixed-anchor`, are label digests, not real checkpoints.
At the Basic level you check only that every envelope names the same anchor.
The definition, and so the derivation, is the one of the positive run.
The corpus README describes how they were built.

The two tick cases (`multi-stream-earlier-tick` and `mutant-tick-path-consistency-changed`)
also carry `tick_paths`: each tick path's check status under the host profile's
§8.3, reported beside the History properties and never among them. In
`mutant-tick-path-consistency-changed` the tick path check is `FAIL` and the
History is still accepted, because that check does not change `accepted`. The
corpus README describes how the tick paths were built.

The two other-anchor cases are two readings of one row of the host profile's
§6.4 table. That row names both `single_anchor` and `anchor_match`, and the
two cannot fail together: the corpus README explains why. Each case's `expected` is the result for its
own reading.

### 6.4 Keeping the two kinds of evidence apart

Report the service-evidence response of §5 and this History as two separate
results. Each is evaluated under its own fixture's pins, against its own
contract and requirement. Do not combine their counts, keys or requirement
rows, and do not show either as support for the other.

| | Service-evidence response (§3 to §5) | Personal-evidence disclosure (§6) |
|---|---|---|
| Subject | one record, named by its digest (`{"record": …}`), in the book of the responder key `e84fed81…` | the holder key `27cb07b5…`, the `responder` of every envelope in the History. Each request names one deal (`{"correlation": …}`) |
| Unit | records: each exchange answers for one record | selected deals, 3 in `history-basic`. A deal's records are counted separately, as records. No figure adds deals to records |
| Coverage | the record, under the checkpoint you pinned | the holder's selection, with `completeness` `not_asserted`: not a claim that it is all of the holder's deals |
| Source assertion | the responder key's envelope over the record, and an inclusion proof to the pinned checkpoint: `anchor_inclusion` `PASS`, `claim.proofs` the `cll-inclusion-proof` entry | the holder key's envelope over the deal's records. Each record's `epistemic_type` (`producer_claim`) is the holder's agent's own label, never corroboration by anyone else. `event_time_claim` (the agent's claim) and `committed_at` (the holder stream's time) are two separate times. `anchor_inclusion` `NOT_CHECKED`, `claim.proofs` empty |
| Requirement row | `r-record` of the interop vectors' contract, as §5 specifies | `r-deal-steps` of `H@1`: row `envelope-4`, `UNKNOWN`, `UNKNOWN`, `not_evaluable` |
| Not established | what the record's content means: the profile fixes no content rule, so the Artifact is octets to you (§5) | any outcome of a deal (sale, payment, delivery, receipt or return); that anything happened at a claimed time; who holds the holder key |

## 7. A node's bundle from a live test network

§3 to §6 check replies that test programs made. This section checks a bundle
that a node made on its own: three records that the node `stevenmih-1` on the
evidence network's lab sealed into its book, with the per-property findings
recorded when the bundle was published. The evidence network publishes these in its
public [loop](https://github.com/evidence-network/loop) repository. Nothing
here is a test key: the records, their checkpoint and both keys are the node's
own.

### 7.1 The inputs

| Input | Repository and commit | Path |
|---|---|---|
| The bundle format | agent-action-capsule `8e4a5d13d3a748c55326cb2d305be86b653c7b46` (§1) | `spec/draft-mih-zhang-agent-disclosure-bundle-01.md` |
| The record format each enclosed Capsule follows | the same commit | `spec/draft-mih-scitt-agent-action-capsule-05.md` |
| The disclosure member paths the bundle draft cites | the same commit | `spec/draft-mih-agent-disclosure-envelope-00.md` |
| The log and its COSE checkpoint | [checkpointed-local-log](https://github.com/action-state-group/checkpointed-local-log) `0f74297761f3a0b81d27a116f32ac556c0ecb59d` (tag `crates/checkpointed-local-log-v0.3.1`, the log the node's book embeds) | `spec/draft-mih-scitt-checkpointed-local-log-01.md`, the form this checkpoint is in (§7.3) |
| The MMR hashing, the single root and the proofs' JSON form | the same commit | `mmr-conformance-vectors/README.md` and `vectors.json`, the only place these are written down (§7.3) |
| The JSON checkpoint record of §7.4 | the same commit | `checkpoint-conformance-vectors/README.md` and its `vectors.json` |
| The two nodes' exchange of §7.4 | evidence-network/loop `5905bf0970c76e8bf419a47e86a1b151b018d47a` | `findings/2026-10-30-live/05-deal/stevenmih-{1,2}/` (`held-18…` and `checks.json`; `held-11…` and `checks.json`), and the listing of `stevenmih-2` under `nodes/` |
| The bundle | evidence-network/loop `cfeaf098bde73d31ed9b08a0ba38a56cd8c333f8` | `findings/2026-10-28-live/02-book/stevenmih-1/bundle.json` |
| The findings recorded with it | the same commit | `findings/2026-10-28-live/02-book/stevenmih-1/verify.json` |
| The node's listing, which names its key | the same commit | `nodes/16a607c33006dd4243cb2347c4bdbaa5129a590b5257eea62ac5047abcf87864.json` (`key_id`) |
| The book's description, which names its checkpoint key | the same commit | `lab/runs/2026-10-28/join/stevenmih-1/book.json` (`checkpoint_key`) |

Download them next to the §1 inputs:

```bash
cd ~/eb-verifier-test
AAC=8e4a5d13d3a748c55326cb2d305be86b653c7b46
for f in spec/draft-mih-zhang-agent-disclosure-bundle-01.md spec/draft-mih-scitt-agent-action-capsule-05.md \
  spec/draft-mih-agent-disclosure-envelope-00.md; do
  curl -fsSL --create-dirs -o "aac/$f" \
    "https://raw.githubusercontent.com/action-state-group/agent-action-capsule/$AAC/$f"
done
CLL=0f74297761f3a0b81d27a116f32ac556c0ecb59d
for f in spec/draft-mih-scitt-checkpointed-local-log-01.md mmr-conformance-vectors/README.md \
  mmr-conformance-vectors/vectors.json checkpoint-conformance-vectors/README.md \
  checkpoint-conformance-vectors/vectors.json; do
  curl -fsSL --create-dirs -o "cll/$f" \
    "https://raw.githubusercontent.com/action-state-group/checkpointed-local-log/$CLL/$f"
done
LOOP=cfeaf098bde73d31ed9b08a0ba38a56cd8c333f8
NODE=findings/2026-10-28-live/02-book/stevenmih-1
for f in "$NODE/bundle.json" "$NODE/verify.json" \
  nodes/16a607c33006dd4243cb2347c4bdbaa5129a590b5257eea62ac5047abcf87864.json \
  lab/runs/2026-10-28/join/stevenmih-1/book.json; do
  curl -fsSL --create-dirs -o "loop/$f" \
    "https://raw.githubusercontent.com/evidence-network/loop/$LOOP/$f"
done
DEAL=5905bf0970c76e8bf419a47e86a1b151b018d47a
X=findings/2026-10-30-live/05-deal
for f in nodes/91abddbcdf24bfa5920edb467fa125a4506f8a7bad204880b68f92675f62e2d9.json \
  $X/stevenmih-1/{held-18,held-18-inclusion,held-18-citing,checks}.json \
  $X/stevenmih-2/{held-11,held-11-inclusion,held-11-citing,checks}.json; do
  curl -fsSL --create-dirs -o "loop/$f" \
    "https://raw.githubusercontent.com/evidence-network/loop/$DEAL/$f"
done
(sha256sum "loop/$NODE/bundle.json" 2>/dev/null || shasum -a 256 "loop/$NODE/bundle.json") | cut -d' ' -f1
```

The last line prints
`aba8bc0f6792a355f1fc8c34d8994b5c204a18d1fa978b40e26f5a7d0f14dbb0`. The
same command on `verify.json` prints
`9a1ad3b2c39c7d7862d259cce52dab46df9eb686b1a6f915816f9d6597b5e244`.

### 7.2 Your trust choice

Pin two keys, each from where the network published it:

- the node key `1dd25d9938ba4841f5e127e39e8dcc71df82b2072d9186ece75e431063ab26d9`,
  the `key_id` of the node's listing;
- the checkpoint key `dbcc770a60a673668470b1a8083d88f00fd290b92234f9fbb610eec52a689922`,
  the `checkpoint_key` of the book's description, for the log `lab-1-book`.

Whether a listing in that repository is a good reason to trust a key is your
choice. The test asks only that you say which keys you pinned and why.

### 7.3 What to verify, and what result is specified

Verify the bundle offline, as the bundle draft's Verification section
requires, and report each result separately. The bundle's own
`verification` member is the producer's self-report: label it so, and do not
count it as a result. `verify.json` is what the evidence network's own
verifier (`capsulectl verify --bundle`, an implementation this test is
independent of) found. Its member names are that tool's, so compare meanings,
not names:

| Result | Specified | `verify.json` member |
|---|---|---|
| Bundle digest (draft §Bundle Digest) | `aba8bc0f6792a355f1fc8c34d8994b5c204a18d1fa978b40e26f5a7d0f14dbb0`; the file is already in canonical form, so this is also its SHA-256 | `bundle_digest` |
| Each of the three enclosed Capsules, under the record format | each `capsule_id` recomputes, and each signature verifies under the node key: `cd567ccf…`, `9c004a2b…` and `3d1cea60…`. `root` is `cd567ccf…` | `record_identity`: `passed`; `record_signatures`: `authored` for each record; `producer_signatures`: `pass`, the same signature result over all three |
| Disclosures (draft §Bundle-Level Disclosures) | `agent_input` of each Capsule is WITHHELD: there is no overlay, so nothing is revealed and nothing fails | `disclosures`: `withheld` |
| Graph closure | holds, with `completeness.missing` empty | `graph_closure`: `pass` |
| Interval coverage | holds for `lab-1-book` sequences 4 to 6 under the range root, verified from the checkpoint itself: `checkpoint.cose` verifies under the checkpoint key, its CWT `iss` is `lab-1-book`, its `log_size` is 10, and the root its `commitment` folds to, `72ea0ded3b6fabfb29af0bb36dae918853863533b536a326483f27e1e96cff58`, equals the certificate's `range_root` and the checkpoint's `root` | `interval_coverage`: `pass`; `checkpoint`: `pass` |
| Per-record membership | holds for each of the three records, each by its own inclusion proof at `leaf_index = seq - 1` and `size` 10 | `per_record_membership`: `pass` |
| Transparency | no Receipt from a Transparency Service and no witness: interval coverage and membership rest on the checkpoint signature alone. Say so; do not report them as witnessed | `witnesses`: `withheld`, `witness_receipt_absent` |
| `producer-key/v1` | declares `1dd25d99…`. It is used only to judge whether a countersignature is independent, and there are none, so it changes no result | `extensions`: `uninterpreted` |
| Countersignatures | none | `countersignatures`: empty |
| Verdict | every result above holds | `verdict`: `VALID` |

Four things the texts leave to you, which a verifier written from these texts
has to infer (§9 item 9 asks you to say how you read them):

- **The checkpoint's form.** It follows CLL -01, not the -02 draft at the same
  tag: `commitment` and `prev_commitment` are the CBOR-encoded peak list (-01
  §Commitment Representation), the consistency proof rides along as an extra
  claim, and its CWT `sub` is `lab-1-book#10`, naming the checkpoint rather
  than the log. A strict -02 verifier rejects it, because the logs that write
  the -02 form are not released yet
  ([checkpointed-local-log#89](https://github.com/action-state-group/checkpointed-local-log/issues/89));
  report which draft you applied.
- **The single root.** `checkpoint.root` and `range_root` are the peak list
  folded to one hash. CLL -01 leaves the fold to the implementation; the fold
  this log uses is the one `mmr-conformance-vectors/README.md` shows, as are
  the leaf and parent hashing and the JSON form of the inclusion and range
  proofs.
- **The log entry.** Each record's log entry is its `capsule_id`, as
  `completeness_certificate.body_digests` lists them, so its leaf is the
  README's `leaf` over that digest.
- **The signature carriage.** Each record's `signature` is a hex-encoded
  COSE_Sign1 by `key_id`.

The bundle shows that this node signed these three records and placed them at
these positions in its book, under a checkpoint signed by its book's
checkpoint key. It does not show what the records' actions meant, that
anything happened at a claimed time, or that anyone else saw the checkpoint.

### 7.4 Two nodes, one exchange

§7.1 to §7.3 check one node's own records. This part checks one exchange
between two nodes, as each side holds it: `stevenmih-2` asked `stevenmih-1`
for one inference, each sealed its own half of that exchange, and each pushed
its half to the other, which holds it and seals a record of its own that
names both halves. The evidence network ran this as its step 05 on
2026-10-30, on a lab build that includes
[capsules-plugin#138](https://github.com/Mesh-LLM/capsules-plugin/pull/138),
which adds the node's own half to that record. The files are at
evidence-network/loop `5905bf0970c76e8bf419a47e86a1b151b018d47a`, a different
commit from §7.1's, so §7.1 to §7.3 are unchanged.

The inputs, under `findings/2026-10-30-live/05-deal/` at that commit, with
their SHA-256:

| Node | File | What it is | SHA-256 |
|---|---|---|---|
| `stevenmih-1` | `stevenmih-1/held-18.json` | the half `stevenmih-2` sealed and pushed | `f071d026fead89237d7a49b5a571ecb6beda1ab497425cde3a9f5e9fd32df603` |
| `stevenmih-1` | `stevenmih-1/held-18-inclusion.json` | that half's inclusion proof and the signed checkpoint it was pushed under | `f19085f0bfa48450378ee450702d80bf2ab10840537965c36b9299fcebd78cea` |
| `stevenmih-1` | `stevenmih-1/held-18-citing.json` | `stevenmih-1`'s own record naming both halves | `fe87de94db7c28b88e59b7a0f433bd29568b7cfcc9deef2fdb6ac4e6c3b70639` |
| `stevenmih-1` | `stevenmih-1/checks.json` | the findings recorded for `stevenmih-1` | `63b5ffd93a7ffb5e3400b705fef7689e74b178219fa0066baca50260fa031132` |
| `stevenmih-2` | `stevenmih-2/held-11.json` | the half `stevenmih-1` sealed and pushed | `54f021f1ae9c1dbb775dc455f7b59d2645ceedbd08acfcdbf8c828218cd7c683` |
| `stevenmih-2` | `stevenmih-2/held-11-inclusion.json` | its inclusion proof and checkpoint | `b8f9e03c820003aab00b059dde6f06dff4c98e801999c7ed2cf5f4baade7abfd` |
| `stevenmih-2` | `stevenmih-2/held-11-citing.json` | `stevenmih-2`'s own record naming both halves | `8631e3937fc7f23f9ff8d1795696c48f113e7f699b911bb4821a151b2aa64d7b` |
| `stevenmih-2` | `stevenmih-2/checks.json` | the findings recorded for `stevenmih-2` | `50cdd2af9aa9d15e197557124be178aadfc1461cc54b8913cbab501f85a64112` |

The other files in those directories belong to other exchanges, and so do
the other entries of each `checks.json`: compare only the entry whose `held`
is `held-18` (`stevenmih-1`) or `held-11` (`stevenmih-2`).

Each node's key is in its listing under `nodes/`: `stevenmih-1` is node
`16a607c3…`, key `1dd25d9938ba4841f5e127e39e8dcc71df82b2072d9186ece75e431063ab26d9`
(§7.2); `stevenmih-2` is node
`91abddbcdf24bfa5920edb467fa125a4506f8a7bad204880b68f92675f62e2d9`, key
`6216dcc48158cdb961a544f30201796aa3401ea58a295f359fc2000c040b9e26`. Pin both.
Each node signs its own records, and the checkpoints of its capsule log
(`capsules/…`), with that one key. The book of §7.2 is a different log, with
its own checkpoint key.

The texts are the record format of §7.1 for the halves and the citing records,
and checkpointed-local-log at the §7.1 commit for the checkpoint and the proof:
the checkpoint here is the JSON checkpoint record, whose signing body, digest
and signature `checkpoint-conformance-vectors/README.md` defines, and the
proof's JSON form is the one `mmr-conformance-vectors/README.md` shows. Each
half's log entry is its `capsule_id`, as in §7.3.

What to verify, for each side, and the result specified:

| Check | Held by `stevenmih-1` | Held by `stevenmih-2` | `checks.json` member |
|---|---|---|---|
| The held half | `capsule_id` `a930596b…` recomputes; its signature verifies under `stevenmih-2`'s key | `587eea74…` recomputes; its signature verifies under `stevenmih-1`'s key | `held_by_digest` |
| The checkpoint it was pushed under: the `checkpoint` object's signing-body digest (the README's `digest_hex`), which equals the file's `checkpoint_digest` | `13bff0c79f3ac215a1eef34aaa0a4ef26dfe491a26661acc7ff58bd84cc8d413`, log `capsules/7e04d3e3fec1332f`, `mmr_size` 1278; its signature verifies under `stevenmih-2`'s key | `d53b0d1834e942ef116a52799cede11df972600f656cf1e8a478d7ecda2a435b`, log `capsules/511b5b4246cf58e7`, `mmr_size` 1979; its signature verifies under `stevenmih-1`'s key | `pushed_under_checkpoint` |
| Inclusion | the half is the leaf at `leaf_index` 609 under that checkpoint's `root` | the same, `leaf_index` 960 | `pushed_under_checkpoint` |
| The holder's own record | `1ed02f21…` recomputes, verifies under `stevenmih-1`'s key, and cites `a930596b…` with `citation_purpose` `counterparty_half` | `d195e7ac…` recomputes, verifies under `stevenmih-2`'s key, and cites `587eea74…` the same way | `cited` |
| The holder's own half, named by that record | `received_half.own_half_capsule_id` is `587eea74…`, the half `stevenmih-2` holds | it is `a930596b…`, the half `stevenmih-1` holds | `tied` |
| Where it came from | received from `stevenmih-2` (node `91abddbc…`) by push | received from `stevenmih-1` (node `16a607c3…`) by push | `provenance` |

Then join the two halves: both carry the same `client_nonce`
(`5362ca82-acc2-44a2-b21f-bafbf5be74ba`) and the same `agent_output_digest`,
and `stevenmih-1`'s half names `stevenmih-2`'s node as its requesting party.
So they are the two halves of one exchange, each signed by its own side and
each held by the other. The holders' records say the same thing without the
nonce: each names the half it holds as `cited_capsule_id` and its own half as
`own_half_capsule_id`, and each one's own half is the half the other holds
(`587eea74…` and `a930596b…`). A third link: each holder's own record chains
to its own half (`chain.parent_capsule_id`: `1ed02f21…` to `587eea74…`,
`d195e7ac…` to `a930596b…`). Do not join on `serving_provenance.exchange_id`: each side's half has its own.

This shows that the two nodes each signed their own account of one exchange,
each holds the other's under the other's signed checkpoint, and each one's
record names both halves. It does not show:
- that the inference was correct;
- that anything was paid;
- that either half cites the other half or the other side's checkpoint (the
  halves are sealed before either side knows the other's `capsule_id`; only
  the holder's record names both);
- that the holder accepted the push under anything stronger than the peer
  identity its host announced (`accepted_via` is `host_announced`). The
  records' `controller_binding_digest` and `same_controller_as_receiver`
  members, and the `accepted` member of `checks.json`, which records that the
  digest equals the one in the sender's published commitment
  (`nodes/commitments/…` in loop), belong to a check this test neither
  fetches nor specifies.

## 8. Running it all in a clean room

`test/cleanroom/run.sh` runs every command of §1 to §7 and stops at the first
value that differs from this page. Run it in a container that holds nothing
but Debian, `git`, `curl` and Go:

```bash
docker build -t eb-cleanroom test/cleanroom
docker run --rm eb-cleanroom
```

To run your own verifier at the end, mount it and name it in `VERIFIER`: the
script calls `$VERIFIER ~/eb-verifier-test` once every input is in place, and
prints its output as well as keeping it as `~/eb-verifier-test/verifier.out`
inside the container. The image holds no language runtime but Go, so the
verifier must be a static binary, a Go program, or run on an image you build
`FROM eb-cleanroom` with your runtime added. For example, with a static
verifier at `./myverifier/run`, keeping its output in `verifier.log`:

```bash
docker run --rm -v "$PWD/myverifier:/verifier:ro" -e VERIFIER=/verifier/run eb-cleanroom > verifier.log
```

Without Docker, run the script itself; it needs bash, `git`, `curl` and Go
1.27.5 or newer. An earlier `run/` in the evidencebook checkout is moved aside,
not deleted.

A clean run means only that your inputs match this page. It judges nothing your
verifier outputs: `verifier.out` is kept, not checked. Only the pass rule of §9
counts, and this page is the third-party verifier test of the requirements'
§8, not this section.

## 9. What to report back

Open an issue on the
[evidencebook repository](https://github.com/action-state-group/evidencebook/issues)
with:

1. the agent-action-capsule commits you read (they should be the one in §1), the checkpointed-local-log and evidence-network/loop commits of
   §7.1, and the evidencebook commit you ran (`git rev-parse HEAD`);
2. your verifier: language, the libraries it uses for Ed25519, SHA-256, JCS,
   CBOR and COSE, and a statement that it uses no code from evidencebook,
   agent-action-capsule, checkpointed-local-log or capsule-cli;
3. the key pins you chose, and your `evaluation_time`;
4. for each row of the table in §5: the request and reply octets (JSON as text,
   CBOR as hex) or the vector case id, your verifier's per-property statuses,
   and your `row`, `status`, `sufficiency` and `verdict` for `r-record`, with
   the claim's `evidence` and `proofs`;
5. the SHA-256 of the `run/responder-run.json` you produced in §6.2;
6. for each of the 23 cases of §6.3, by case id: per exchange, your
   per-property statuses, whether you accepted the envelope, your `row`,
   `status`, `sufficiency` and `verdict` for `r-deal-steps`, and the claim;
   then your seven History properties, whether you accepted the History, and,
   for `history-basic` and `multi-stream-one-tick`, the number of selected deals and each deal's state;
7. the two results side by side as §6.4 lays them out: for each, its subject,
   its unit and count, its coverage, its source assertion, and what it does not
   establish;
8. for the node's bundle of §7: the keys you pinned and why, and your result
   for each row of the table in §7.3; for the exchange of §7.4, your result
   for each row of its table on each side, and how you joined the two halves;
9. every place the texts left you unsure, or where you think the text, the
   vectors, this responder and the node's bundle disagree.

**Pass** means all three of these hold. For every row of the table in §5, your
results equal the named vector case's `expected` block as §5 describes. For
every case of §6.3, your results equal that case's whole `expected` block, and
your report keeps the two results apart as §6.4 describes. For the node's
bundle, your results equal every row of the table in §7.3, and for the
exchange, every row of the table in §7.4 on both sides. Any difference is a
finding. Report it even if you think the mistake is ours.

## Other implementations

evidencebook's continuous integration checks this responder with a Python
reference verifier from the agent-action-capsule project. It also reproduces the
§6.2 run and runs this repository's test for the History vectors, which
uses that reference verifier and a History evaluator of its own. Those, and
evidencebook's Go code, are the implementations this test is meant to be
independent of. So, for §7, are capsule-cli (`capsulectl`) and the
checkpointed-local-log libraries. Do not use any of them for the test. Comparing results with
them afterwards is fine.

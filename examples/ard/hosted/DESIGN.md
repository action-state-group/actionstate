# Hosting Alder and Kestrel on Cloud Run (evidencebook-skills#526)

Status: plan, before code. Stacked on `claude/eskills-dnsaid-discovery` (#524). Everything here lives in `examples/ard/hosted/`;
what the buyer side must change (other lane's files) is listed under "Requests to the discovery lane".

## 0. What is hosted, and what is not

Each seller (Alder, Kestrel) is one Cloud Run service (project `fluxxom`, `us-central1`) that runs the existing code:
`seller_mcp.SellerEndpoint` (signed MCP endpoint, #524), the seller's ARD entry and signed evidence commitment
(`discovery.SellerOrigin`), and the seller's capsulectl-deal profile (`flow.SellerAgent` steps). The guest runs only the
buyer side (Maya, her local stage with the registry/catalog stand-ins and her own local adjudicator profile). The rail is
the simulated one; no payment code is reachable.

## 1. Names (checked against dns-aid-core 0.28.1 `core/discoverer.py` `_query_single_agent`, lines 633-830)

The client asks `SVCB <name>.<domain>` (the flat owner, `alder.yzhang.io`), falls back to `HTTPS` on NoAnswer, follows an
AliasMode record (priority 0) once, and takes `target`, `port` (default 443) and hints from the ServiceMode record. A CNAME
at `alder.yzhang.io` would answer the SVCB query with NoAnswer at its target (ghs.googlehosted.com), so the flat owner
cannot be the Cloud Run mapping. Cloud Run's domain mapping for a subdomain is a CNAME record (its doc: "Select the type
returned in the DNS record ...: A, AAAA, or CNAME"; exact values from `gcloud beta run domain-mappings describe`).

| Owner name | Record | Carries |
|---|---|---|
| `_index._agents.yzhang.io` | `TXT agents=alder:mcp,kestrel:mcp` | the zone index (as #524) |
| `alder.yzhang.io`, `kestrel.yzhang.io` | `SVCB 1 alder-svc.yzhang.io. port=443` (no ipv4hint) | the DNS-AID identity; points at the host below |
| `alder-svc.yzhang.io`, `kestrel-svc.yzhang.io` | `CNAME` to the mapping's target (value given by `domain-mappings describe` after the mapping exists) | the Cloud Run domain mapping, TLS certificate, `/mcp` and `/.well-known/ard.json` |

So the seller's HTTPS name is `<seller>-svc.yzhang.io`, not `<seller>.yzhang.io` as the issue text says; the flat owner stays
SVCB-only. The ARD entry's `url` and the commitment's endpoint name the `-svc` host. Records are delivered to the
coordinator as text; nobody but Ethan writes to yzhang.io.

Risk stated: Cloud Run domain mappings are Preview ("not production-ready ... not recommended for production services", Cloud
Run docs, mapping-custom-domains; us-central1 is listed as supported; certificate issuance "usually about 15 minutes but up
to 24 hours"). The alternative the doc recommends is a global external Application Load Balancer, which bills a forwarding
rule around the clock (not costed here; it would not fit the under-20-USD plan with two services without a price check).
This plan keeps Ethan's choice (CNAME to a domain mapping) and treats mapping latency as acceptable for a demo.

## 2. Where keys and books live

- Private bucket `gs://fluxxom-ard-demo-state` (uniform bucket-level access, no public member, `us-central1`), holding
  one object per seller: `base/<seller>.tar`, the seller's capsulectl-deal profile after the seed (its key and the 15 or 10
  sample deals). The image holds none of it; the repository holds none of it.
- The object is exactly the seller's own directory (`home/<seller>`), never the seed home: that also holds the adjudicator's
  and the sample buyers' keys. `seed.py` makes all sellers in one home with one `HELD_FROM` gate, so `hosted/seed_one.py`
  makes one seller's profile and sample history by calling `party`/`flow`/`seed.sample_deal` (no edit to `seed.py`) and
  tars only that directory. The base card is cut by the seed job only after the sample deals' held-from minute
  (`seed_one.py` replicates `seed.py`'s gate), so every guest's first card counts the sample
  deals held.
- The seed runs as a Cloud Run Job from the same image (`entrypoint seed <seller>`): it makes the profile and the sample
  history with `seed.py`'s code, then uploads the tar. The key is generated inside Google's network and is never printed or
  logged (the entrypoint logs key ids only, the public half). Nothing passes through a laptop.
- A redeploy replaces only the image: the seller's key and sample history come from `base/<seller>.tar`, and each guest's book from
  `fork/<seller>/<key>.tar`, on demand (section 3). Same key and same books after any restart or redeploy. Replacing a seller's identity is DEPLOY.md section 8.
- Reading the tar needs bucket object access, which the service's runtime account has (the default compute account holds
  Editor). Editor can read the object too (it is not a Secret Manager value); a Secret Manager design needs an IAM grant
  from Steven, so it is not used. This is a stated trade-off: the demo seller keys protect no money.
- Steven-only steps (Editor cannot do them): (a) `allUsers` `roles/run.invoker` on both services (an IAM policy change; the
  org may also restrict it, to be seen at deploy); (b) a budget alert on the billing account (optional, billing admin).
  Ethan-only: verify `yzhang.io` for the Google account that creates the mappings (Search Console / `gcloud domains
  verify`), and publish the DNS records.

## 3. Guests: one shared book per seller (the book-per-guest design below was replaced, see 3d)

> **Replaced by 3d.** The text below describes the per-guest books first deployed. They cannot all be witnessed (3d), so the hosted sellers
> serve one shared book. What still holds from this section: all work happens inside the request, the lock, the generation check and the
> snapshot before the answer, the wedge rule, the limits table (per client address, per key), and the isolation of a guest's own deals.
> What does not: forks, `fork/` objects, the 24-hour expiry, the new-book limits, the per-book caps.


Sherlock2's rulings (the final one: Buzz message f79ad86050ffd574058a7e4dedcc768f0103e0ad028d8bf1508e757ec7ded18d; the earlier shared-book call is the fallback, 3b): each guest gets their own seller
book, seeded with the sample history and holding only that guest's deals; the card counts everything in that book (a card never
leaves out deals in the seller's own book), so the guest sees their deal in it; nobody sees another guest's deal; the book
expires with the guest's session. If a book per guest proves too costly the fallback is one shared book where every deal is
counted and the page says when it resets. Never leave deals out of the count.

A guest is the key that signs their requests (#524). Their **book** is a complete demo home for that seller: the seller's profile
(same seller key, the sample deals), the bindings, the deal files and its card, made from `base/<seller>.tar` on the guest's first
binding call (`from` or `offer`) and kept as the private object `fork/<seller>/<key_id>.tar`. Every other call from a key without
a book is answered from the base (its ard.json, commitment and card): a throwaway key that never binds a deal costs nothing.

**All work happens inside the request.** Cloud Run request-based billing gives a container CPU only while a request is being
served, so nothing is left to a background thread or a worker that outlives its request. A request from a guest:

0. pins the guest's book on this instance (constant time, under the provider lock; a pinned book is never evicted, so
   nothing deletes a book between being picked and being locked), then
1. takes that guest's lock (waits at most 15 s, under the buyer's 20 s call timeout so a busy answer arrives instead of a client timeout, else `REFUSED: busy, retry later`, which the buyer retries, section 8 item 6);
2. loads the guest's book into the instance if it is not there (from `fork/...`, or made from `base/` on a first binding call)
   and, if it is there, checks the object's generation (a cheap metadata read) and reloads if another instance wrote since;
3. does its write (the signed `deal_put`, bound to the key as in #524) and runs one round of that book's cached `SellerAgent`
   (`start=False`; the eight steps and the cadence-gated `republish()`), starting no step with under 15 s of the request's 100 s left;
4. snapshots the book to `fork/<seller>/<key_id>.tar` if it changed, conditional on the generation it loaded;
5. only then answers. If the snapshot loses the race (Cloud Run may briefly run a second instance) the request answers 503, the
   book reloads, and nothing the guest was told is lost: no answer leaves before its state is committed.

The whole request has one 100 s deadline (lock, load, work, round, commit) under the 120 s request timeout; loading a book
and building its agent happen under that book's own lock, never the provider lock, so one guest's cold start blocks no other
guest. If a round has not finished by the deadline the instance is wedged: this request and every later one answer an error
(503-like, so the buyer retries) and the instance exits a second later; the next instance restores the books from the bucket (steps are idempotent
through their done-markers). `CORE_TIMEOUT_S` bounds only `Party.core`; this join bounds every capsulectl call and witness stamp.

**Failure leaves nothing half-done.** Any failure after a book was touched (a failed or lost upload, an exception in the
round) drops the book's in-memory agent and files and reloads what the bucket holds on the next request, so a later request
never sees or serves uncommitted state. A book whose snapshot would exceed 16 MiB (`MAX_BOOK_BYTES`, to be set from the measured
seed in 7b) is refused and not stored; at most 2 snapshots are built at once. Cloud Run's writable disk is memory, so the
instance has 2 GiB for 20 books (20 x 16 MiB of files, the same again for a tar being built, the agents' processes).

**Memory and eviction.** An instance keeps at most 20 books loaded (a book's home is on the instance's disk, an agent beside
it); a request for a 21st evicts the least recently used book idle 5 minutes or more, losslessly (its state is in the bucket and
comes back on the guest's next request), else answers `REFUSED: busy, ...`, which the buyer retries (any capacity answer starts with `busy`; the daily new-guest allowance
being used up is a terminal refusal that says to come back tomorrow).

**What a book's snapshot holds** (the seller's whole operational state, no other party's keys): `<seller>` (profile, key, book,
`*.bound` bindings), `stage/wire/<seller>` (incoming deal files), `stage/outbox/<seller>` (files for each buyer),
`stage/commitments`, `stage/cards/<seller>.json`. Restart between any two handoffs resumes the deal (tested). Disposable card
bundles (`<12 hex>-card-shared.json`, `<12 hex>-card.json`, the only files in the party's `tmp/` nothing refers to later)
older than 10 minutes are deleted after each round; every other file there is left, since step markers name them, so polling cannot grow a book; the snapshot
size is measured and bounded (section 7b).

**Expiry.** The bucket has a lifecycle rule that deletes `fork/` objects 24 hours after their last write (a rewrite restarts the
age): a guest's book lives 24 hours past their last state change. A returning guest after that starts a new book and is told so
(`REFUSED: this seller restarted; start the deal again` for a mutating call on a deal it no longer has).

**Isolation.** A guest's `deal_list`, `deal_get` and `deal_withdraw` read only that guest's book, which holds no other guest's
data at all. The card in a book counts that book's deals, so after the guest's deal it shows one more than the sample history;
the public ard.json and commitment (from the base) never change.

Limits, all checked before any capsulectl call, with a plain `REFUSED:` line or HTTP 429, tested offline:

| What | Limit |
|---|---|
| request body | 1 MiB counted as it is read (a chunked body declares no length), 10 s to read it, both before the signature check buffers it |
| requests | per client address 600 per minute (the last `X-Forwarded-For` entry Google adds, HTTP 429 with Retry-After), per key 300 per minute (`REFUSED: busy, retry later`), both above the buyer's `wait` poll rate (0.3 to 0.5 s, `link.py`), set from its measured request count per deal |
| unsigned or bad-signature requests | rejected first (no disk, no capsulectl); counted against the client address |
| new books | 10 per client address per day, 300 per seller per day, counted in memory per instance (an instance restart resets the count; the storage bound is the 24 h expiry, the 16 MiB per book and the 20 loaded books, not this counter); a book is charged only when it is actually made |
| per book | 5 deals and 60 incoming files, beyond the copied sample history |
| payment | simulated rail only; the entrypoint has no real-rail code path or configuration |

The seed job publishes `base/` with a create-only write (`if-generation-match=0`) and refuses when the object exists, so a
repeated or concurrent job cannot replace an identity (tested with two concurrent seeds against the local-directory store).
Replacing an identity follows DEPLOY.md section 8. A public, unsigned `GET /build.json` on the seller's HTTPS origin reports the capsulectl version and demo
commit (3c). If the hosted witness is down, stamps stay pending and cards publish without receipts (`keep_stamped`); the guest
text says so.

## 4. The adjudicator step

Today the adjudicator's files go by its own MCP endpoint on the guest's computer, which a hosted seller cannot reach, and the
hosted adjudicator is evidencebook#861 PR 3. Sherlock2's ruling: in v1 a guest's run ends at the completed deal, and the guest
screen says disputes are not in the guest run; a hosted adjudicator, labelled a stand-in, is #526-p2 (not this lane). The
meeting run keeps the dispute (local). So a guest's run is one deal through delivery and both statements, naming the guest's own
local adjudicator (the offer's adjudicator key and rules page are the guest's local stage, as today). A dispute against a hosted
seller is refused by the buyer with one plain line that says disputes are not in the guest run (section 8).

## 5. Image and entrypoint

`hosted/Dockerfile` (python slim, non-root) installs the Python dependencies, the release set `examples/release-set.pin` names (capsulectl with its
book and deal plugins and capsule-engine, each file checked against the set's digest; the set, versions and SHAs are
printed by the build and written to `/home/ard/ard-hosted-build`), and the evidencebook Goose reference the demo's `_paths.py` needs,
then copies `examples/ard`. `hosted/server.py` is the entrypoint: `serve <seller>` (start the ASGI app on `$PORT`), `seed <seller>`
(the seed job). The ASGI app wraps `SellerEndpoint.app()` with the limits layer, `/health` (no state; not `/healthz`: Cloud Run reserves URL paths ending in `z`, so a request to `/healthz` never reaches the container and gets Google's own 404, found on the first deploy), `/build.json`, and
`/.well-known/ard.json` and `/commitments/...` from the base. The MCP transport's host check accepts the configured public hosts (`ARD_HOSTED_ORIGIN`'s host and `ARD_HOSTED_HOSTS`: the `*.run.app`
name and `SELLER-svc.yzhang.io`), and a request to one of them is signed and checked as `https://<Host>` (section 8 item 3, done).

## 3b. The shared book

This was the fallback and is now the design: see 3d (why, the limits, what a guest can read). The reset it first described (weekly, or at 50 deals,
by replacing `live/` with `base/`) is NOT built and must not be: a book behind what the witness already accepted is refused (409) for ever.

## 3c. Version: the sellers run the pinned release set

Sherlock2's ruling (same thread): guests only ever see released code, so the hosted sellers run that, and the pin moves when a
release ships; main is for internal runs (#525). No compatibility statement is made or tested. The image is built from the release
set `examples/release-set.pin` names (evidencebook-skills#1150; `setup.sh` gives a guest the newest published set) and this repository at
its newest release tag. This repository has no release today (`gh release list` is empty), so until one exists the image pins one
full commit SHA, which the guest README names as the checkout to use; the coordinator cuts a release when the whole flow passes
(standing rule 3). A scheduled `hosted/check_skew.py` (`.github/workflows/hosted-skew.yml`, read-only, no secrets) compares the pinned set with the
image's recorded set and capsule-engine asset (`/build.json`; a seller on the same set with another engine is a difference too); a difference is a `ci-red` issue, so an image never stays
behind the pin; the hourly workflow also dispatches the redeploy workflow on a confirmed difference (one automatic run per
release, never over an active run), so the `hosted-sellers` environment approval is the only manual step (#1115, DEPLOY.md section 6).

## Gate: nothing live before Steven's go

Sherlock2 asked Steven for his go: a public service is a public surface and Cloud Run is spend. This lane builds and tests
locally and does not deploy, map a domain or ask for a DNS record to be published until the coordinator relays that go.

## 6. Cost, USD per month (Cloud Run Tier 1, request-based, us-central1; rates from the Cloud Run pricing page via search
result: vCPU 0.000024 per second, memory 0.0000025 per GiB-second, 0.40 per million requests, free per billing account:
180,000 vCPU-s, 360,000 GiB-s, 2 million requests)

Assumption: 200 guest deals a month across both sellers, each keeping an instance busy about 10 minutes with 1 vCPU and
1 GiB: 120,000 vCPU-s and 120,000 GiB-s. Inside the free tier; with no free tier left (fluxxom's other services use it):
2.88 + 0.30 + about 0.01 (requests) = about 3.2. Storage and registry: under 0.2 (bucket under 1 GB at 0.02 per GB; two
images). Domain mappings and Cloud Run Jobs for the seed: no charge beyond the same CPU/memory seconds. Per-guest books add object writes (a snapshot per changed round, one metadata read per request) and bytes: about 2,000 writes at
0.005 per 1,000 and under 1 GB stored for a day each, under 0.1 USD, so the estimate is unchanged. Plan total:
about 3.5 USD a month, 0 with the free tier unused by others. Exposure, stated plainly: rate limits bound request counts, not busy time, and a rejected request still reaches the billable
container; two instances busy all month at 1 vCPU/1 GiB would cost about 137 USD in CPU and memory alone (plus requests). Max
instances 1, concurrency 20 and the 120 s timeout bound it to that. A budget alert at 20 USD is a Steven step (2b); if it fires,
the response is `gcloud run services update <service> --scaling=0` on both services (Cloud Run's documented way to disable a
service; the bucket's base and live objects are kept) until someone looks.
Verified later against a measured bill and the pricing calculator before the deploy gate.

## 7. Tests

Offline (CI): 
Rate limiter and the new-book, per-key and per-book caps, the request path (per-guest lock, generation check, snapshot before answer, 503 for the losing instance with nothing acknowledged), the book provider (fork and shared), eviction of an idle book and its lossless reload, expiry, the wedged-round exit, snapshot scope and a restart between every handoff, tmp cleanup under repeated polling, key isolation of two guests, the limits layer over ASGI with the real
`httpsig`, the state store against a local-directory stand-in for the bucket (restore, upload, no key bytes in any log
line), host header acceptance, `/health`, refusal of every unsigned path, and a check that the image's files and the
repository hold no seed or key (`git ls-files` scan), a signature verified behind TLS termination (client signs the
`https://<host>/mcp` target, the server sees plain http and a Host from its configured public hosts: `_Signed(app, public_hosts)`, no
forwarded header is read, because a client could forge one), snapshot generation-match refusal between two instances, the per-seller lock under overlapping
calls, a stalled step against the 100 s join, create-only seed.

With the real binaries (my local run, not CI's fast set): restore a seeded profile, run two guests
through delivery and both statements using only signed requests, check that each guest sees only its own deals, that the card counts both guests' deals, and that it verifies (`capsulectl verify --bundle`). Then the deployed buyer-only hand run (DNS, TLS,
signatures, a restart in the middle).

## 7b. First build step: snapshot and restore (done for the path question)

Result of the relocation test (real `capsulectl-deal` v0.1.3 via the demo's `Party`, a scratch home): a profile made at one absolute
path names that path in its profile yaml (`.config/capsule/profiles/ard-<seller>.yaml`, the signing-seed path), so a copy
restored elsewhere fails once the original is gone ("cannot read the secret file ... homeA/alder/deal/signing.seed"). Therefore
`state.pack` records the root it packed at and `state.unpack` rewrites it in the profile yaml; the container also uses one
fixed state root. Measured with the real binaries and the entrypoint (`tests/hand_guests.py` (then `hand_two_guests.py`), witness off so no network, Kestrel's 10 sample
deals): the seeded base is 1.9 MB; a guest's book object after a full deal (offer, agreement, payment, delivery, both
statements) is 2.0 to 2.1 MB; a whole guest deal took 3 s of requests; two guests at once ran through the real server with each
seeing only its own deal. So a snapshot per changed round is about 2 MB and the per-book byte budget (now 48 MiB, for 100 deals' growth) is many times the real size.
The image was built (Docker on Colima, `linux/arm64`: the installer takes the platform from the machine; a `linux/amd64` build under emulation
crashes Go itself, an environment artifact) and run against the seeded base: `/health` ok, `/build.json` names the demo commit,
capsulectl v0.1.3 and capsule-engine go/v0.8.0, the public `ard.json` is served, an unsigned MCP request gets 401, the process is
non-root, and two guests at once each completed a full deal against it over signed MCP (16 s). That build also found that
capsule-engine needs Go 1.27 (the Dockerfile had 1.24). Not built or run: the `linux/amd64` image Cloud Run runs.
Not measured: the same with the hosted witness (each stamp adds its network time), Alder's 15 deals, and a card that counts the
guest's own deal: by the card code a /3 card counts a deal once the witness has timed any of its records
(`deal/go/internal/deal/deal_standard_history3.go:276-289`, else it is left out as `no_witness_time`), and counts it as
undecided, "not final yet", while its rows are `agreed_so_far` inside the contest window (`rowstatus/rowstatus.go:24`,
`go/standardhistory/standardhistory.go:603-610` in agent-action-capsule); `held` moves only after the window (7 days from
`party.offer`'s `window_s`, `examples/ard/party.py:340-346`). Sherlock2's ruling: the guest's deal is counted at once with the card's
own words, "N deals, 0 didn't go as agreed, 1 not final yet", and the deal's own line keeps "Still open to dispute"; no hidden
record, no shortened window, no demo-only setting. This needs the witness, so it is checked in the hosted hand run.

## 8. Changes to the discovery lane's files (made in this PR after #524 merges and this branch is rebased; the coordinator widens the Files line then; none are made now)

0a. Guest receipt or screen, one added line (wording through the twin, then Sherlock2, with the other guest text): when the
   deal becomes final (the 7-day contest window) and that this demo book is gone 24 hours after the last write, so the guest will
   not see it turn final. Sherlock2: Buzz message 870d3ec35caf3c305e2d0632689a026d5595a7fc16b9ef28de3df0833384a4eb
0. Sherlock2's condition: every hosted seller's listing and screen says it is a demo seller run by Action State on a demo
   domain, not an independent business (the ARD entry's description or displayName from `ard.manifest`, and the buyer's screen
   line that names the seller); and the guest screen says disputes are not in the guest run.

1. `dnsaid.decide`: accept a record whose target is a host under the zone's domain at port 443 as `https://<target>/mcp`
   (SVCB-named `*.yzhang.io` only; the buyer signs requests with its deal key, so it must not follow any other host);
   keep the 127.0.0.1 path.
2. `seller_mcp.ard`: also serve `/cards/<seller>.json`; `flow.fetch_card` reads it through `link.ard_get` when the seller is
   reached through a remote endpoint (today it reads the card from the local stage folder).
3. DONE in this PR (`seller_mcp.SellerEndpoint(public_hosts=...)`, `_Signed(app, public_hosts)`): found live on the first deploy, where every
   signed request was refused (401: the signed target was rebuilt as `http://<Host>` while the buyer signs `https://<Host>/mcp`; and,
   signed for `http://`, 421 from the MCP transport's host check, which allowed only 127.0.0.1). A Host in `public_hosts`
   (`ARD_HOSTED_HOSTS` plus the origin's host: the exact names `SELLER-svc.yzhang.io` and both `run.app` names of the service; the first redeploy run
   failed its signed check at the hash `run.app` URL, a service's second name, which the project-number host list did not have) is signed and
   checked as `https://<Host>`, and the endpoint itself refuses any other Host with 421 (the transport keeps its own Host and Origin checks, with these exact names added to this computer's); every other request is judged as on this computer, so #528's local path is unchanged. Tests:
   `hosted/tests/test_signed_https.py` (both public hosts accepted; the old behaviour reproduced as 401/421 without the hosts; an
   unlisted host not trusted as https; the local case unchanged; a signature for another path refused) and `signed_check.py` (a signed
   `deal_list` and `ard_get` with a throwaway key), run by `smoke.sh` against the container served as a public https host and by the
   redeploy workflow against each deployed URL. The localhost tests and the unsigned smoke could not see this.
4. `buyer.dispute`: against a hosted seller, one plain refusal line (section 4).
5. README/RUNBOOK guest section (buyer-only install, what a guest sees, the limits in plain words); asked of the twin and
   Sherlock2 before it is written, since a guest reads it.
6. `link`: treat HTTP 429 and an answer starting `REFUSED: busy` as retryable with backoff, not as an endpoint that is down or a refused file; and give a call to a hosted endpoint a longer timeout than the 20 s `CALL_S` (a request that changes state can legitimately take up to the server's 100 s deadline when the witness is slow), so the buyer does not abandon a call the seller is still serving. An abandoned call still holds one of the instance's 20 request slots until it ends, which is why the lock wait is 15 s.
7. A public `SellerAgent.round()` (the loop body: the eight steps and the cadence-gated `republish()`), so the hosted layer does not call the private step methods.
8. Optional: `ard.publisher` for the hosted sellers is the DNS-AID name, not `alder.test`.

## 9. Redeploy workflow and the settings it needs

Ethan (2026-11-29): "evidencebook-skill 那个 mcp 应该弄一个手动触发的 action 用来 re-deploy". `.github/workflows/hosted-sellers-deploy.yml`
is one `workflow_dispatch` workflow (no schedule, no push trigger) with inputs `ref` (default `main`) and `sellers` (both, alder,
kestrel). It builds the image from that ref on the runner (no layer cache, the pinned release set, the commit in
`/build.json`), pushes it to Artifact Registry, checks the pushed image's build record against the one approved, redeploys each service that already exists with the flags of DEPLOY.md section 4 except the invoker-IAM one (a redeploy keeps
it from the first deploy; adding it would break the path where Steven grants `allUsers` instead)
(it refuses a service that is not deployed: the first deploy, the seed jobs and the mappings stay DEPLOY.md's, after Steven's go),
and checks `/health` and that `/build.json` names the deployed commit, service by service in the same loop (so a later service's
failure never leaves an earlier one's new revision unchecked). The commit is resolved by a first job before the environment approval
and shown in its summary, and the deploy job builds exactly that commit. The same job reads the pinned set (`examples/release-set.pin`): the capsulectl version, the
core's commit (`capsule-evidence-capsulectl` from release set 6, `capsule-cli` before) and the evidencebook commit and the capsule-engine asset (its name and digest) and shows them; the build reads the same pin for
itself, and after the push the run compares the image's `/home/ard/ard-hosted-build` with what was approved, deploying nothing on
a difference. This catches a build that differs from what was approved; it is no check on the chosen commit, whose own
code writes the record, so approving a run is trusting that commit. The image is built before the auth step runs, and the
auth action's credential file is excluded from the image context. Its existence is not a go to deploy, and this lane never
dispatches it without the coordinator's relay of Steven's go.

Hardening, each checked by `tests/test_deploy_workflow.py`: workflow-level `permissions: {}` and a job block of only `contents:
read` and `id-token: write`; every action pinned to a commit SHA (tag in a comment); `ref` reaches the shell only through
`actions/checkout`'s `with:`, `sellers` only through an environment variable that a `case` checks before use, and no `${{ }}`
appears in a `run:` line; no secret and no key (`credentials_json`) anywhere: auth is Workload Identity Federation; a job
`environment` so a run waits for approval; concurrency of one run, never cancelled; a `github.repository` guard against forks.

**Settings it needs (none created by this lane; each is a settings change that needs a yes, Steven being the org owner):**

| Where | Setting |
|---|---|
| GitHub `action-state-group/evidencebook` (was `evidencebook-skills`) | An environment named `hosted-sellers` with required reviewers (Steven and Ethan) and a deployment-branch policy of `main` only (so the workflow definition that runs is main's, whatever `ref` is built) |
| GitHub, repository (or environment) variables, not secrets | `HOSTED_WIF_PROVIDER` = `projects/<fluxxom project number>/locations/global/workloadIdentityPools/<pool>/providers/<provider>`; `HOSTED_DEPLOY_SA` = the service account's email |
| GCP `fluxxom`: an OIDC provider (`evidencebook-skills-hosted`) in the existing Workload Identity pool `github` (done, verified) | Issuer `https://token.actions.githubusercontent.com`; attribute mapping `google.subject=assertion.sub`, `attribute.repository=assertion.repository`, `attribute.environment=assertion.environment`; attribute condition `assertion.repository == "action-state-group/evidencebook-skills" && assertion.environment == "hosted-sellers"` |
| GCP `fluxxom`: a deploy service account (for example `hosted-sellers-deploy`) | `roles/iam.workloadIdentityUser` on it for the principal set of that pool's `attribute.repository/action-state-group/evidencebook-skills` |
| The deploy service account's roles | `roles/run.developer` on the project (it includes `run.services.create`, `get`, `update` and no IAM policy permission: read from `gcloud iam roles describe`); `roles/artifactregistry.writer` on the `ard-demo` repository (`uploadArtifacts`, `repositories.get`: read the same way); `roles/iam.serviceAccountUser` on the runtime service account `ard-seller-runtime@fluxxom.iam.gserviceaccount.com` (Cloud Run needs `iam.serviceAccounts.actAs` to deploy a service that runs as it; present, read from the account's policy; not exercised until the first run) |
| GCP APIs | `iamcredentials.googleapis.com` and `sts.googleapis.com` enabled (an Editor can) |

The pool, provider, service account and every binding are IAM changes: Steven's (Owner). Until they exist the workflow fails at the
auth step and changes nothing.

**Move to evidencebook (evidencebook#1292):** the workflows now run in `action-state-group/evidencebook`. The provider rows above still describe the old repository (`evidencebook-skills`): the environment, the two variables, the provider's attribute condition and the service account's principal must also name `action-state-group/evidencebook` before a run there can authenticate. The old binding stays until the workflow `hosted-sellers-auth-check` (it authenticates only: no build, push or deploy) has passed from evidencebook, and is removed after that. `hosted-skew` runs hourly here; the old repository's schedule was turned off first.

**State of the settings (Steven's go and Owner steps done 2026-11-29; read back by this lane with `gcloud` and `gh api`, none created by it):**
the `hosted-sellers` environment (reviewers StevenMih and ethanyzhang, branch policy `main`), the two repository variables, the provider
`evidencebook-skills-hosted` in the existing pool `github` (state ACTIVE, the repository and environment condition and the mapping as
in the table), the deploy account with its three roles, the runtime account `ard-seller-runtime` (object admin on the state bucket
only), the repository `ard-demo`, the bucket (private, public access prevented, `fork/` one-day lifecycle) and the budget.
Coordinator decision (company-internal-all#162): every service and job carries `--labels app=ard-demo` (the budget counts only labeled
resources) and runs as `ard-seller-runtime`, so it does not run as the compute default account, which has Editor and secret access
across fluxxom. The compute-account `serviceAccountUser` binding on the deploy account can be dropped once a deploy has used the runtime account.

**Why exact names, not `*.run.app` (the coordinator's question, answered from the code):** the signature does bind the authority. `httpsig`
signs `@target-uri`, and `_Signed` rebuilds that URI from the Host it received, so a request signed for kestrel's host does not verify under
alder's Host (tested: `test_a_request_for_the_other_sellers_host_is_refused`). A pattern would therefore not enable a cross-seller replay by
itself, and Cloud Run's front end routes by Host so such a request does not reach the other service anyway; but a pattern also admits every
other Cloud Run service's name and gives no defence in depth, so the endpoint takes exact names only. The deploy reads each service's own
URLs after the fact (the `run.googleapis.com/urls` annotation lists both) and sets `ARD_HOSTED_HOSTS` in the same deploy, from the existing
service; no second revision is needed because the URLs of an existing service are stable. A failed check disables every service this run
deployed, waits 180 s and puts each one it disabled back on the revision it served (`update-traffic --to-revisions`). A service it
could not disable or move keeps its traffic, so the two sellers can then be on different images; the log says what to do by hand. The next
deploy restores the traffic (`--to-latest`). The revision rolled back to is the one traffic is allocated to (`status.traffic`), read before the
deploy, not the latest ready one, so a second failed run goes back to the good revision, and a service is registered for rollback before its
deploy runs, so a deploy that applied its change and then errored is put back too.

## 3d. The shared book, and why the per-guest books were dropped

**What failed (found in the e2e on the live services, reproduced locally with the real hosted witness).** Every guest book was a fork of one
base: the same seller key and the same checkpoint chain. The hosted witness accepts only a checkpoint that continues the last one it
accepted for that chain, so the first fork to stamp advanced the chain and every other fork's checkpoints came back refused. Evidence: `Party.tick()` on
the second book returned `pending: [{reason: "witness_error", text: "not delivered: the witness refused it again after a retry, as not continuing
the checkpoint it last accepted (HTTP 409) ..."}]`. A /3 card leaves a deal out when the witness has timed none of its records
(`deal/go/internal/deal/deal_standard_history3.go:276-289`), so guest B's deal was never counted (`in_window` of 11, counted 10) while guest A's
was (11 counted, 1 undecided). The same showed on the live Alder and Kestrel. No step raised: the refusal is inside the tick result, which is why
the service log was silent; the service now logs each `pending` entry (its checkpoint and reason) to stdout.

**What is built instead.** One shared book per seller (`live/<seller>.tar`; `ARD_HOSTED_BOOK=shared`, the only mode `server.py` serves), one lock,
one chain. Every guest deal goes into it and is counted on the seller's one card, as Sherlock2's ruling asks:
her first call, Buzz message 82d3babf03a960bb7fe85e3c66e2d8b4db1b5ab777365736e2059c89a3bc976b
("the seller's History card is the seller's own record, so it counts every deal, guests' included. A guest sees only counts, never another guest's
key, deal ids or files. Write the reset policy for the hosted sellers' books into #526, because one guest's dispute or no-show will move everyone's
counts."), and her fallback, Buzz message f79ad86050ffd574058a7e4dedcc768f0103e0ad028d8bf1508e757ec7ded18d
("If engineering says a book per guest is too costly for v1, fall back to my first call (every deal counted, a stated reset), not to leaving deals out.").
Coordinator decision (Ethan's agent), 2026-11-29: option 1, a shared book with no reset in v1.

**The one deviation from her fallback: no reset.** A "stated reset" restores the seed book, which puts the book behind what the witness has
already accepted, so every later checkpoint is refused (409) for ever. The reset policy is therefore a limit and a replacement:
- The book takes `MAX_GUEST_DEALS` (100) guest deals in all, and one guest key may start 3 deals a day (`MAX_DEALS_PER_KEY_DAY`); both are the
  refusal lines below, a refusal is terminal, nothing else is touched.
- At the limit the seller is replaced by a new one: a new identity (a fresh seed job: new key, new chain, new base) and a redeploy. That is a
  manual step and needs Ethan's approval each time (DEPLOY.md). Guests re-read the commitment on every discovery, so a new key is fine.
- Nothing expires: the 24-hour lifecycle rule on `fork/` is not needed. Guest text that said a demo book is gone 24 hours after the last write
  is dropped.

**The allowance read, before the payment question (#678).** A refusal after the guest's yes was the UX tester's finding on #677, and nothing
reaches the seller before that yes (#289), so the buyer asks the seller first with `deal_allowance` (no arguments: the key is the one that
signed the request). The answer is `{"limit": 3, "window_s": 86400, "remaining": n, "oldest_leaves_at": <unix seconds or null>, "refusal":
<sentence or null>}`. `refusal` is the sentence a new deal from this key would be refused with now (the book full, or the key's 3 deals),
and `endpoint.py` computes it with the same functions `_caps` decides a new deal by, so the read and the decision cannot drift. The
read's own work only reads: it binds nothing, prunes nothing and writes no deal file (it goes through the same request path as `deal_list`,
round included). The on-your-Mac sellers answer `{}`, meaning no such limit.

The buyer (`buyer.hosted_problem`) acts on the answer as follows:
- It says a `refusal` before any dialog, and, for the per-key limit, logs when the oldest counted deal leaves the window.
- For a seller with no such tool (the MCP answer `Unknown tool: deal_allowance`, a seller not yet redeployed), it falls back to its own
  records, an estimate with a 30-minute margin (#677).
- When the seller has the tool but gives no answer (busy twice, down, slow, or a malformed or partial answer; only a busy answer, which
  comes at once, is asked again), it never says the limit. If its own records say the limit may be used up, it says that the seller did
  not answer and to try again; otherwise it goes on to the question.

The read is a snapshot, taken after the round its request runs (so an offer the round takes is counted), not a reservation: a
reservation before the yes would break #289. So a refusal after the yes stays possible when something else takes the room meanwhile:
another guest's deal fills the shared book (its 100 deals count every key), a second payment flow under the same key takes its last deal,
or the per-address start limit (held in memory on each instance, so not reported) is reached.

**No per-key file cap (#678).** The key's 60-file cap is removed. It counted a key's files for the book's whole life, so it refused a key for
good once its deals had written 60 files, and the deal whose files crossed it was cut off mid-deal, after the yes. It bounded nothing the deal limits do
not: every file a key can store belongs to one of its deals (a bare binding and its files are dropped after 15 minutes), a deal holds at
most one file of each kind a buyer hands a seller (`wire.TO_SELLER`, each replaced whole), and the book takes 100 guest deals.

**What a guest can read of other guests' deals** (checked: the paths the endpoint serves, and the card file itself):
- `deal_list`, `deal_get`, `deal_withdraw` reach only the deals bound to the guest's own signing key (tested with two guests in one book).
- `deal_allowance` counts only the caller's own deals; its `refusal` can say the book is full, which the card's counts already show.
- `ard_get` serves only `/.well-known/ard.json`, `/commitments/...` and `/cards/<seller>.json`. The card is the seller's shared card bundle:
  counts, price bands, the witness anchor. A card read from the hosted Kestrel contains no deal id (0 matches of `deal-<hex>` in its 8 kB), and
  `tests/hand_guests.py` asserts that no guest's deal id appears in the card text. The seller's outbox, inbox, receipts and every counterparty copy
  are under `stage/` and are never served.
- A guest sees how many deals the seller has and how they stand ("not final yet"), which also shows that other guests dealt; it never gets
  another guest's key, deal id, file or receipt.

**Concurrency, proved with the real witness** (`tests/hand_guests.py`, `GUESTS=2` then `GUESTS=4`; each run seeds a new seller, because a
second run from the same base is itself a fork): every guest completes a full deal over signed MCP, every deal is counted on the card as
still open after a card read (which asks the seller for a fresh stamp first), and the service log has no `witness pending` entry and no
failed step. Results with the real hosted witness, local server, 2026-11-29: 2 guests, each a full deal, 5 s; the card then showed
`held 10, undecided 2, of 12`, 54 s after the last deal, with no `witness pending` entry and no failed step in the service log; 4 guests,
9 s; `held 10, undecided 4, of 14`, 55 s after the last deal, same clean log. The delay is the witness's time resolution (a stamp's time is cut to
the minute and the card counts a deal agreed before its checkpoint's minute), so the guest wording says "within about a minute".

**Guest wording owed a real Sherlock2 review.** Drafted here and sent to the twin only (twin-e5, 2026-11-29; its reply is a reading, not a ruling:
it read only the quoted rulings and ran nothing). The real Sherlock2's review of the same wording is held by Ethan's 2026-11-29 instruction until
the end-to-end test has passed, and is owed after it; the twin's and her answers are both to be logged. The wording as it stands after the twin's changes:
1. On a hosted seller's screen and listing: "Demo seller run by Action State, not an independent business. Payment is simulated and no money moves;
   its first N deals are sample history made before the guest run. It is replaced after 100 guest deals." (N is the seller's real count: 10 for Kestrel,
   15 for Alder.) The twin: "on a demo domain" tells a first-time guest nothing, so what is made up is said instead, and the limit is stated once here.
2. After a deal, on the guest's screen: "Your deal is on this seller's card within about a minute. Its record keeps a 7-day dispute window, so until
   then it counts as not final. You cannot dispute a deal in the guest
   run. It counts as final after 7 days; this demo cannot show you that, and the seller may be replaced before then. This seller's history is shared by
   every guest and grows with each deal." (changed in evidencebook-skills#990, Sherlock2's wording) The twin: a deal's own state names its reason ("still open to dispute"); "not
   final yet" stays a count label; the card's count words, read by a guest, are "N not final yet"; nothing here may read as a promise or claim a check that was not run.
3. At the limit: "This demo seller has reached its limit of 100 guest deals. A new demo seller, with a new key and fresh records, replaces it; try
   again once it is listed." (No promise about the old deals and no time.)
4. For one key: "This demo seller takes 3 deals in 24 hours from one buyer key; try again later." (The code's window is a rolling 24 hours.)
5. A dispute against a hosted seller: "The guest run does not include disputes: this is a demo seller."
The twin also noted the one open point, which the ruling already settles: guests see counts that include other guests' deals; the real Sherlock2's ruling
is followed, and the screens say "counts only, never keys, ids or files".

## 8b. State of section 8 (the changes to the buyer side), 2026-11-29

Done in the shared-book PR: 1 (`dnsaid.decide` takes a hosted record: MCP at port 443 on a host under the zone's own domain, https; every other
host is refused; the loopback path is unchanged), 2 (a hosted seller's card is read through its endpoint, `flow.fetch_card(..., remote)`, and the endpoint
stamps first), 3 (the public hosts; done earlier), 4 (a dispute against a hosted seller is refused: "The guest run does not include disputes: this is a
demo seller."), 6 (`link`: a `REFUSED: busy` answer is retried, a hosted call may take 130 s), the demo-seller listing note, the discovery lines for a hosted
find, the after-deal line, and the RUNBOOK section "Hosted sellers: a guest's run with only the buyer side". Tests: `tests/test_hosted_buyer.py`,
`tests/test_dnsaid.py`. Not done: 7 (`SellerAgent.round()` public: the hosted layer still calls the private steps), 8 (`ard.publisher` is still
`alder.test`, so a hosted listing's identity is `alder.test`, not the DNS name it was found under), the README, Goose Desktop by hand, and the DNS path
against the live services.

**3d, additions after the review (Codex and Kimi, round 1):**
- **Rolling this out needs a new identity for each seller first.** The two live bases were forked once already: the witness's last accepted checkpoint
  for each seller key is past the base's, so a shared book restored from today's `base/` would be refused (409) from its first tick, for every guest. Before
  the redeploy that serves shared mode: Ethan's approval, then DEPLOY.md 8 for each seller (scale to 0, delete `base/` and `live/`, seed again, redeploy).
- **A deal counts against the limit once its offer is in.** A binding is made by a deal's first file (`from`), and a key is free, so a bare binding must not
  spend the 100-deal budget or grow the book: bindings with no offer after 15 minutes are dropped with their files, and deal starts are bounded per client
  address (30 a day) and per seller (400 a day), in memory per instance.
- **A card read stamps at most once in 30 seconds** (`STAMP_EVERY_S`): the stamp holds the seller's one lock for a witness round trip (up to 12 s), so a reader
  polling the card cannot starve the guests who are dealing; a read inside the interval gets the current card. The guest wording says "within about a minute".
- A book over its byte budget answers with a seller-full line, the same wording as the deal limit's ("This demo seller has reached its size limit ...").
- **Also enforced at the endpoint, not only in the buyer** (review round 1, Codex): a signed `dispute` put is refused at the hosted endpoint (a caller
  can bypass the buyer's code); a withdrawal of a deal that is not the key's own answers `unknown` and writes nothing (it would otherwise leave a lock
  file and a marker no quota counts, and would tell another key's deal from none); a deal
  counts against the limit only once the seller *accepted* it (its `agreed` mark, written only after the offer was verified and the agreement sealed), so an offer file a key writes
  for free never counts and is dropped with its binding after 15 minutes.
- **What construction stamps is committed first** (review round 1, Codex P1): building the agent stamps (the chain moves on), so `serve` commits the book
  right after the load, before the request's own work can fail and put the book back behind the witness.
- **Buyer side:** the endpoints a discovery verified are kept in Maya's own records (`ard_seller_endpoints`), so a window opened again keeps a hosted seller
  hosted (its deals' files and the dispute refusal); a busy page read (`ard_get`) is retried a few times with a pause.
- **Rollout and replacement:** the redeploy hands scaling back to Cloud Run (`--scaling=auto`) because a service scaled to 0 by the kill switch or a
  replacement keeps manual scaling over a revision's own limits.
- **Review round 2 (Codex), applied:** a book that could not be written to the bucket is *kept* (not thrown away) and committed first by the next request,
  because a stamp already given by the witness cannot be taken back (only a lost race reloads); a deal counts against the limit once the seller
  *accepted* it (its `agreed` mark; the `offer` mark is written for a refused offer too), and the limit is enforced where a deal becomes accepted,
  so two bindings made at 99 deals cannot both be accepted; a deal begins with its `from`: an offer with none (or after the binding was dropped, 15
  minutes) is refused with "start the deal again" and spends no allowance; the redeploy passes `--scaling=auto` in the deploy command itself, so the new
  revision and automatic scaling arrive together (an earlier separate step would have switched the old revision on first). If a replacement run fails
  after that, scale the service back to 0 by hand before anything else (DEPLOY.md 8).
- **The generation is claimed before the agent stamps** (Kimi, round 2): a cold load restores the book, commits it at once (a write under the generation
  check, even unchanged), and only then builds the agent. Two cold instances that restored the same generation cannot both stamp children of it: the one that
  loses the claim reloads without ever having stamped, so the witness only sees the surviving chain.
- **Review round 3 (Codex), applied:** the deploy step assigns `hosts` again (a test checks each shell variable is assigned before use); a dirty book is
  committed *before* the generation check and is never wiped by a failure while dirty; an offer is checked against the limit again where the agent takes it
  (`HostedAgent` wraps `_take_offer`), so offers stored while the seller could not take them cannot all be accepted later. **Fixed (evidencebook#1765):** an
  instance that died after the witness took a checkpoint and before the bucket took the book left the book one checkpoint behind the witness. Each
  `deal tick` of the hosted seller is now two: a cut that records the checkpoint and sends nothing (`--deliver-for 1ms`, below the 2 s minimum it needs to send, so
  nothing is sent), a save of the book to the bucket, then the tick that sends it (`server.two_phase`). A stamp taken inside another verb (`deal agree`) is
  only recorded there and goes with the next such tick, and a poll within 10 s of a due checkpoint sends nothing, so a checkpoint can reach the witness
  late by design. A book restored from the save between the two sends the same checkpoint again and keeps the receipt
  (`tests/test_two_phase.py`). A save that fails sends nothing
  (`test_a_book_that_cannot_be_saved_sends_nothing`; on a witness, `test_a_checkpoint_whose_save_failed_never_reached_the_witness`). One narrow case is left open:
  the delivering tick cuts a checkpoint that comes due as it runs, so an instance stalled more than 10 s between the due check and that tick, and then
  dying before the request's save, is still left behind; closing it needs a send that never cuts, which `deal tick` does not have. The two-instance
  overlap below also remains; it shows as the `witness pending` log line.
- **Review round 4 (Codex verify on the merged code):** a dirty book that loses the generation to another instance is reloaded from the winner instead of retrying
  the stale commit for good; a deal already accepted (its own `agreed` mark) is completed at the cap rather than rejected. **Known limit, not fixed:** the
  generation claim (commit before the agent stamps) narrows but does not exclude two overlapping instances: A claims G+1, B restores G+1 and claims G+2
  before A stamps, and both then stamp children of one checkpoint. Excluding that needs a lease held across restore, stamp and snapshot. The service runs
  with max instances 1, so only a revision change or a Cloud Run overshoot overlaps; detection is the `witness pending` log, recovery is the identity
  replacement (DEPLOY.md 8). Same family as evidencebook#1172.
- **Review round 5 (Codex), decision (b) of the coordinator:** the overlap at a revision change is prevented, not detected. The redeploy switches the service
  off (scaling 0), waits 180 s (the code bounds every request to 100 s and then exits the instance, Cloud Run's timeout is 120 s, its stop signal 10 s; a seller stamps only inside a request), deploys with no traffic, gives the new revision its traffic while nothing runs, then
  restores automatic scaling; a failed run leaves the service off. If the witness refuses a checkpoint as not continuing its chain (HTTP 409) anyway,
  the request answers 503 (`books.StampRefused`) and the instance reloads the bucket's book, so a buyer is never told its deal will show on the card
  by a seller that can no longer stamp; the `witness pending` log line carries the witness's own text, including `HTTP 409`. What remains: a Cloud Run
  overshoot of max-instances outside a deploy (not seen; one instance, one stamping lock); it ends in 503 for guests, a log line, and the identity replacement of DEPLOY.md 8 (the seller's key and demo deals are lost).
- **Round 5 findings (Codex on 3028b9f), applied:** a refusal while the agent is *built* (construction stamps) is watched too (the `Party` class methods are wrapped
  while it is built) and raised before the book is committed; the drain wait is 180 s and a test ties it to the code's own request bound. Codex
  also observed that a timeout does not terminate a container: the argument rests on the code's request deadline and exit (books.py), not on Cloud Run's
  timeout, and a stamp can only happen inside a request.
- **Correction (run 46318518909):** the redeploy design assumed manual scaling 0 keeps a revision off. It does not: Cloud Run starts an instance at a traffic shift
  (system log: `Starting new instance. Reason: DEPLOYMENT_ROLLOUT`, alder-00004-pjm at 22:39:58Z, alder-00003-rf9 again at 22:40:36Z, both with the service at
  manual count 0). The no-overlap argument still holds because the old revision is drained (180 s) before any shift, so the instance that starts is the new
  revision's; but "scaling 0 means nothing runs" is not a guarantee, and a service left at 0 after a failed run can still answer.
- **Found in the hand run of 2026-11-29 (from the service's own log):** the body-read limit (`hostlimits.IpLimits`, `READ_S`) also applied to the MCP transport's
  second `receive()` call, which waits for the client to disconnect for as long as the answer takes, so a request slower than `READ_S` (a card read that makes
  the seller stamp) died with `BodyRefused` inside the transport's task group (an `ExceptionGroup`, a failed read for the guest). The limit now ends when the
  whole body is in; a test fails on the old code. This reaches the live sellers only with a redeploy.

## 9. The HTTP API for evidence requests (evidencebook-skills#1203; off unless `ARD_HOSTED_EVIDENCE_HTTP=1`)

`evidence_http.py` serves Evidence Request -04's HTTP API beside the signed MCP endpoint: `/.well-known/evidence-manifest` (one static JCS object), `POST /evidence/request` (RFC 9421 signed), `GET /evidence/status/<token>` (signed over `@method` and `@target-uri`, answered only to the key that asked) and the holder's `POST /evidence/status/<token>/decline` (signed by the seller's own key). It reuses the request path of section 3: each request's work runs under the book's lock inside `BookProvider.serve`, and its state (`<seller>/http-ask`: the request, its reply, the status token, the nonce seen) is in the snapshot, so it commits before the answer leaves.

- A request that does not authenticate, is too large or would pass the bounds is answered a signed `request_unauthenticated` or `capacity_exceeded` that the handler signs with the base's key (the shared book is forked from it; no capsulectl verb signs those two reasons for a request it never ran: a derived task against capsulectl would replace this). Everything else is `deal respond`'s own answer, a deal-shaped one unwrapped from `{"refusal": ...}` to its top-level form (`http ask` classifies only a top-level `reason` or `artifact_digest`).
- Retry and replay: identical bytes from the same requester get the stored reply or the same Location whatever the clock says (a record is per requester and request digest, so another key signing the same public bytes is another request); other bytes under a nonce the same requester used are refused. The refusals the API makes for an authenticated request (`capacity_exceeded`, `derivation_unsupported`) are stored like a reply, up to 200 of them, so a retry never becomes an artifact; a deadline more than 7 days off is refused `capacity_exceeded`. A second key asking the same bytes is its own request with its own hold (the plugin keys a hold by requester and digest, evidencebook#1699): decided by `deal respond` (its deadline check included) or by its own `deal decline --requester KEY`. Each held request reserves 64 KiB that no ordinary commit of the book may use (`BookProvider.reserve`, at the post-request commit), plus 256 KiB (`STAMP_ROOM`) while any waits, for the stamps restarted instances make when they build their agent (a few KiB each): that startup commit runs under the whole limit (the witness already took the stamp, so it is never refused) and takes only that extra room. The commit that completes a hold does not need the stamp room back (its own reserve, released by the decision, holds its reply), so the holder's decline fits after any number of restarts the room covers. A request is admitted only while all that room remains. The plugin must support `deal decline --requester` (evidencebook#1700, in the capsulectl-deal of the next release set, which the hosted image installs): the switch is turned on a live seller only with that image. A deal adjudicator's copy (`deal_adjudicator_copy/1`) is not an envelope this API carries: `derivation_unsupported`.
- Held requests ("ask me") finish only by their holder's `deal decline`, which stores the signed refusal at the same Location. The reply is kept 24 hours after the later of its storing and the request's deadline, then deleted with its nonce (a request with no deadline: 24 hours after its reply was stored).
- Growth: at most 20 new requests per requester and 200 in all a day, 8 MiB of this state, a reply of at most 1 MiB (past it the stored reply is a signed `capacity_exceeded`), and a new request only with room left in the book's size limit for its reply.
- The target URI a signature is checked over is the one the requester used (`https` for a configured public host): behind Cloud Run's proxy it is built from the Host header, as the MCP endpoint's is.

## 10. The hosted cases endpoint (evidencebook#2125; DEPLOY.md 10)

**What it is.** It is a third service, `cases`, that answers auditors' Evidence Requests for the cases a sealed EU report
page lists. `server.py cases` restores the cases book from `cases/book.tar` and starts `capsulectl book serve` on the
instance's own loopback. It then serves the front in `cases.py` on `$PORT`. The front forwards two routes and nothing else:
the manifest (GET or HEAD) and the request URL (POST).

Each instance answers from its own copy of the book. The answers it records are not written back, so a restart forgets
them, and two revisions may run side by side. It is a service of its own, not a route on a seller, so a burst of fetches
cannot take a seller's one instance, and a seller redeploy does not drop fetches.

**Limits.** They are the hosted deploy's, in front of serve. They are not serve's, and not the store's: the store's
unsigned-ask limit is a disclosure-policy count, not a cost bound.

- **Per client:** 120 requests an hour per client address, the last `X-Forwarded-For` entry; an IPv6 address counts by its
  /64. One `fetch --all` of a 50-case page is about 47 requests, so two full checks an hour pass. A refusal is 429 problem
  details, type `/problems/client-limit`, with the real `Retry-After`. The limiter holds at most 50,000 addresses at once:
  an unseen address waits while the table is full, and expired addresses are dropped without a scan (`hostlimits.RateLimiter`,
  which the sellers share).
- **For everyone:** 1 GiB of reply bytes a UTC day, about 2,500 case answers of about 415 KB each. The allowance is kept in
  the bucket as `cases/allowance/<day>.json` and taken in 8 MiB blocks, each with one generation-matched write.
  - A write conflict reads the object again. A throttled call (429 or 503) waits 0.5, 1, 2 and 4 s; if it still fails,
    the request is refused (503, `/problems/allowance-unavailable`). The allowance's bucket calls have a 3 s timeout and
    none of the client library's own retries (3 s applies to connecting and to each read, so it is not a cap on a call),
    and a charge starts no attempt 10 s after its call, waiting for another request's charge included. Cloud Run's 60 s is
    the client's deadline, not the charge's: a request cut off there has sent no reply, but a bucket call in flight
    may go on and hold the next charges back until it returns (they refuse with 503 after 10 s).
  - A block whose write lands after midnight is dropped, so no reply is charged to a day that has passed.
  - Each reply is read from serve in full, charged to the instance's block, and only then sent. A reply that cannot be
    charged is not sent (429, `/problems/daily-allowance`, with `Retry-After` until 00:00 UTC). So no reply leaves
    uncharged, at any concurrency and across restarts.
  - A block belongs to its day and is dropped at midnight. An instance that stops forfeits what it holds; 24 hourly cold
    probes forfeit at most 192 MiB.
  - Once the day is spent, the allowance makes no more bucket calls until the next day.
- **The trade-off:** a flood that spends the day's allowance also refuses real auditors until 00:00 UTC.
- **The switch-off:** at about 100,000 requests in a UTC day the service asks Cloud Run to turn it off, until it is off, and then stays
  off until a person turns it on. Cloud Run bills every request that reaches the container, so refusing them there would not stop the bill.
  - Every request counts: refused ones, unknown paths and `/health` too. Each
    instance writes its own count to `cases/requests/<day>/<revision>.json` when 1,000 requests are not yet in it, with one
    generation-matched write. A failed write is tried again after 30 s.
  - The day is over when the sum of the stored counts or the instance's own count reaches the limit, so a bucket that is down does not
    hide a flood. The front then answers 503 (`/problems/daily-requests`), forwards nothing (`/health` stays 200), and sets its own service to
    manual scaling 0 through the Cloud Run API. It repeats that at most every 30 s while requests still arrive.
  - It is a brake on the bill (100,000 requests are an estimated 0.04 USD), not an exact quota. An instance that stops loses the
    requests it had not written: about 1,000 at most while its writes keep up, more when they are slow or fail.
  - Turning it on makes a new revision, which counts from zero. `ARD_HOSTED_DAY_REQUESTS` may lower the limit, for a
    rehearsal or a check of the switch.
  - The trade-off: anyone who sends that many requests turns the endpoint off.

**Cost, USD a month** (section 6's rates; internet egress 0.12 per GiB, Google's Premium-tier table, 0 to 1 TiB, with
1 GiB free in North America):

- **Bounded by the allowance:** answer egress of at most 31 GiB in a 31-day month, about 3.6 USD. Committed block writes are
  at most 128 a day, about 0.02 USD.
- **Bounded by the settings, not by the limits:** one instance busy all month (1 vCPU, 1 GiB) is about 69 USD. This is an
  estimate: Cloud Run can briefly run more instances than its maximum.
- **Bounded by the switch-off, while it works:** request fees, an estimated 0.04 USD a day or 1.24 a month (0.40 per million). A
  flood that stays under the limit every day, with one instance busy and the allowance used up, is about 76 USD a month
  before logging: an estimate, not a bound.
- **Not bounded by anything the service does:**
  - If the switch-off fails, every request is billed again, refused or not: a sustained 100 requests a second is about
    104 USD a month in fees, on top of the instance.
  - Its request log line goes to Cloud Logging, and the bytes of a refusal are egress too.
  - Bucket reads after restarts and retries on conflicts also vary with traffic.
  - No Cloud Run setting caps spending. The 20 USD budget alert is a notice, and the kill switch (`--scaling=0`) is the
    response to what the switch-off does not catch.
- **Expected:** a few hundred fetches a month, inside the free tier.

**Checks.** The deploy, and the hourly probe in `hosted-skew.yml`, run `cases.py check`: one
`capsulectl book report fetch` of a case the published page leaves out. Only the line "fetched, checked" passes, because
serve answers a signed refusal with HTTP 200 too.

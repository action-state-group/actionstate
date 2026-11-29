# Hosting Alder and Kestrel on Cloud Run (evidencebook-skills#526)

Status: plan, before code. Stacked on `claude/eskills-dnsaid-discovery` (#524). Everything here lives in `demo/ard/hosted/`;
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
  `fork/<seller>/<key>.tar`, on demand (section 3). Same key and same books after any restart or redeploy. Replacing a seller's identity means deleting its object and rerunning the seed job.
- Reading the tar needs bucket object access, which the service's runtime account has (the default compute account holds
  Editor). Editor can read the object too (it is not a Secret Manager value); a Secret Manager design needs an IAM grant
  from Steven, so it is not used. This is a stated trade-off: the demo seller keys protect no money.
- Steven-only steps (Editor cannot do them): (a) `allUsers` `roles/run.invoker` on both services (an IAM policy change; the
  org may also restrict it, to be seen at deploy); (b) a budget alert on the billing account (optional, billing admin).
  Ethan-only: verify `yzhang.io` for the Google account that creates the mappings (Search Console / `gcloud domains
  verify`), and publish the DNS records.

## 3. Guests: one book per guest, expiring with the session

Sherlock2's rulings (the final one: buzz://message?channel=0d760ea3-529d-4dec-b309-24184967f8e0&id=f79ad86050ffd574058a7e4dedcc768f0103e0ad028d8bf1508e757ec7ded18d&thread=3beeb4c5d2733a991aa1789034f4f22119dff53ec707f89957be09eacb043d2d; the earlier shared-book call is the fallback, 3b): each guest gets their own seller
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
Replacing an identity: scale the service to 0, delete `base/<seller>.tar` and every `fork/<seller>/` object, rerun the seed
job, scale up. A public, unsigned `GET /build.json` on the seller's HTTPS origin reports the capsulectl version and demo
commit (3c). If the hosted witness is down, stamps stay pending and cards publish without receipts (`keep_stamped`); the guest
text says so.

## 4. The adjudicator step

Today the adjudicator's files go by a shared folder on one computer. A guest's buyer and a hosted seller share none, and the
hosted adjudicator is evidencebook#861 PR 3. Sherlock2's ruling: in v1 a guest's run ends at the completed deal, and the guest
screen says disputes are not in the guest run; a hosted adjudicator, labelled a stand-in, is #526-p2 (not this lane). The
meeting run keeps the dispute (local). So a guest's run is one deal through delivery and both statements, naming the guest's own
local adjudicator (the offer's adjudicator key and rules page are the guest's local stage, as today). A dispute against a hosted
seller is refused by the buyer with one plain line that says disputes are not in the guest run (section 8).

## 5. Image and entrypoint

`hosted/Dockerfile` (python slim, non-root) installs the Python dependencies, the latest published capsulectl release with its
book and deal plugins (capsule-cli and evidencebook releases, as `setup.sh` resolves them; the resolved versions and SHAs are
printed by the build and written to `/etc/ard-hosted-build`), and the evidencebook Goose reference the demo's `_paths.py` needs,
then copies `demo/ard`. `hosted/server.py` is the entrypoint: `serve <seller>` (start the ASGI app on `$PORT`), `seed <seller>`
(the seed job). The ASGI app wraps `SellerEndpoint.app()` with the limits layer, `/health` (no state; not `/healthz`: Cloud Run reserves URL paths ending in `z`, so a request to `/healthz` never reaches the container and gets Google's own 404, found on the first deploy), `/build.json`, and
`/.well-known/ard.json` and `/commitments/...` from the base. The MCP transport's host check accepts the configured public hosts (`ARD_HOSTED_ORIGIN`'s host and `ARD_HOSTED_HOSTS`: the `*.run.app`
name and `SELLER-svc.yzhang.io`), and a request to one of them is signed and checked as `https://<Host>` (section 8 item 3, done).

## 3b. Fallback: one shared book

If a book per guest costs too much (measured: snapshot size and per-round object writes, section 7b), the provider seam
`BookProvider.book_for(key_id)` returns the seller's one book instead (`ARD_HOSTED_BOOK=shared`; default `fork`). The same request
path, limits and snapshot code apply to that one book, stored as `live/<seller>.tar`. Every deal is counted in its card, and the
page states when it resets: weekly, or when 50 guest deals are in it, only after 30 minutes with no state change (an untouched
deal is abandoned and never blocks it), done inside the request that finds it due, under the lock, by replacing `live/` with
`base/` conditional on the generation loaded. A reset restores the seed (key unchanged); to replace an identity, scale to 0 and
delete `live/` and `base/` before reseeding. Per key: 3 new deals per 24 hours. Not built until needed.

## 3c. Version: the sellers run the release guests install

Sherlock2's ruling (same thread): guests only ever see released code, so the hosted sellers run that, and the pin moves when a
release ships; main is for internal runs (#525). No compatibility statement is made or tested. The image is built from the latest
published capsulectl release (capsule-cli and evidencebook, the version `setup.sh` installs for a guest) and this repository at
its newest release tag. This repository has no release today (`gh release list` is empty), so until one exists the image pins one
full commit SHA, which the guest README names as the checkout to use; the coordinator cuts a release when the whole flow passes
(standing rule 3). A nightly `hosted/check_skew.py` (read-only, no secrets) compares the latest published release with the
image's recorded versions (`/etc/ard-hosted-build`, `/build.json`); a difference is a `ci-red` issue, so an image never stays
behind a release a guest installs.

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
fixed state root. Measured with the real binaries and the entrypoint (`tests/hand_two_guests.py`, witness off so no network, Kestrel's 10 sample
deals): the seeded base is 1.9 MB; a guest's book object after a full deal (offer, agreement, payment, delivery, both
statements) is 2.0 to 2.1 MB; a whole guest deal took 3 s of requests; two guests at once ran through the real server with each
seeing only its own deal. So a snapshot per changed round is about 2 MB and the 16 MiB per-book budget is 8 times the real size.
The image was built (Docker on Colima, `linux/arm64`: the installer takes the platform from the machine; a `linux/amd64` build under emulation
crashes Go itself, an environment artifact) and run against the seeded base: `/health` ok, `/build.json` names the demo commit,
capsulectl v0.1.3 and capsule-engine go/v0.8.0, the public `ard.json` is served, an unsigned MCP request gets 401, the process is
non-root, and two guests at once each completed a full deal against it over signed MCP (16 s). That build also found that
capsule-engine needs Go 1.27 (the Dockerfile had 1.24). Not built or run: the `linux/amd64` image Cloud Run runs.
Not measured: the same with the hosted witness (each stamp adds its network time), Alder's 15 deals, and a card that counts the
guest's own deal: by the card code a /3 card counts a deal once the witness has timed any of its records
(`capsulectl/internal/deal/deal_standard_history3.go:276-289`, else it is left out as `no_witness_time`), and counts it as
undecided, "not final yet", while its rows are `agreed_so_far` inside the contest window (`rowstatus/rowstatus.go:24`,
`go/standardhistory/standardhistory.go:603-610` in agent-action-capsule); `held` moves only after the window (7 days from
`party.offer`'s `window_s`, `demo/ard/party.py:340-346`). Sherlock2's ruling: the guest's deal is counted at once with the card's
own words, "N deals, 0 didn't go as agreed, 1 not final yet", and the deal's own line keeps "Still open to dispute"; no hidden
record, no shortened window, no demo-only setting. This needs the witness, so it is checked in the hosted hand run.

## 8. Changes to the discovery lane's files (made in this PR after #524 merges and this branch is rebased; the coordinator widens the Files line then; none are made now)

0a. Guest receipt or screen, one added line (wording through the twin, then Sherlock2, with the other guest text): when the
   deal becomes final (the 7-day contest window) and that this demo book is gone 24 hours after the last write, so the guest will
   not see it turn final. Sherlock2: buzz://message?channel=0d760ea3-529d-4dec-b309-24184967f8e0&id=870d3ec35caf3c305e2d0632689a026d5595a7fc16b9ef28de3df0833384a4eb&thread=3beeb4c5d2733a991aa1789034f4f22119dff53ec707f89957be09eacb043d2d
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
kestrel). It builds the image from that ref on the runner (no layer cache, the latest published releases, the commit in
`/build.json`), pushes it to Artifact Registry, redeploys each service that already exists with the flags of DEPLOY.md section 4 except the invoker-IAM one (a redeploy keeps
it from the first deploy; adding it would break the path where Steven grants `allUsers` instead)
(it refuses a service that is not deployed: the first deploy, the seed jobs and the mappings stay DEPLOY.md's, after Steven's go),
and checks `/health` and that `/build.json` names the deployed commit, service by service in the same loop (so a later service's
failure never leaves an earlier one's new revision unchecked). The commit is resolved by a first job before the environment approval
and shown in its summary, and the deploy job builds exactly that commit; the image is built before the auth step runs, and the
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
| GitHub `action-state-group/evidencebook-skills` | An environment named `hosted-sellers` with required reviewers (Steven and Ethan) and a deployment-branch policy of `main` only (so the workflow definition that runs is main's, whatever `ref` is built) |
| GitHub, repository (or environment) variables, not secrets | `HOSTED_WIF_PROVIDER` = `projects/<fluxxom project number>/locations/global/workloadIdentityPools/<pool>/providers/<provider>`; `HOSTED_DEPLOY_SA` = the service account's email |
| GCP `fluxxom`: an OIDC provider (`evidencebook-skills-hosted`) in the existing Workload Identity pool `github` (done, verified) | Issuer `https://token.actions.githubusercontent.com`; attribute mapping `google.subject=assertion.sub`, `attribute.repository=assertion.repository`, `attribute.environment=assertion.environment`; attribute condition `assertion.repository == "action-state-group/evidencebook-skills" && assertion.environment == "hosted-sellers"` |
| GCP `fluxxom`: a deploy service account (for example `hosted-sellers-deploy`) | `roles/iam.workloadIdentityUser` on it for the principal set of that pool's `attribute.repository/action-state-group/evidencebook-skills` |
| The deploy service account's roles | `roles/run.developer` on the project (it includes `run.services.create`, `get`, `update` and no IAM policy permission: read from `gcloud iam roles describe`); `roles/artifactregistry.writer` on the `ard-demo` repository (`uploadArtifacts`, `repositories.get`: read the same way); `roles/iam.serviceAccountUser` on the runtime service account `ard-seller-runtime@fluxxom.iam.gserviceaccount.com` (Cloud Run needs `iam.serviceAccounts.actAs` to deploy a service that runs as it; present, read from the account's policy; not exercised until the first run) |
| GCP APIs | `iamcredentials.googleapis.com` and `sts.googleapis.com` enabled (an Editor can) |

The pool, provider, service account and every binding are IAM changes: Steven's (Owner). Until they exist the workflow fails at the
auth step and changes nothing.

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
service; no second revision is needed because the URLs of an existing service are stable. A failed check puts every service this run
deployed back on the revision it served (`update-traffic --to-revisions`), so alder and kestrel never end on different images; the next
deploy restores the traffic (`--to-latest`). The revision rolled back to is the one traffic is allocated to (`status.traffic`), read before the
deploy, not the latest ready one, so a second failed run goes back to the good revision, and a service is registered for rollback before its
deploy runs, so a deploy that applied its change and then errored is put back too.

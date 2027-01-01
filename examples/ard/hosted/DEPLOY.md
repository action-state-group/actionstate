# Deploying the hosted sellers (evidencebook-skills#526)

For a second person. Read [DESIGN.md](DESIGN.md) first (names, state, limits, cost). Nothing here runs before Steven's go for the
public surface and the spend. Project `fluxxom`, region `us-central1`; `SELLER` is `alder` or `kestrel`.

## Who does what

| Step | Who |
|---|---|
| Build, seed, deploy, create the domain mappings, verify | any Editor on `fluxxom` (Ethan) |
| Verify `yzhang.io` for the Google account that creates the mappings (`gcloud domains verify yzhang.io`, or Search Console) | Ethan only |
| Publish the DNS records (section 5) at the DNS host of `yzhang.io` | Ethan only; nobody else writes to the domain |
| Public access to each service, if `--no-invoker-iam-check` is refused to an Editor: `allUsers` with `roles/run.invoker` | Steven (Owner) |
| A budget alert at 20 USD on the billing account | Steven or a billing admin |

## 0. Already done (Steven's go, 2026-11-29; Sherlock2 ran the Owner steps as Steven; verified read-only by this lane)

GitHub environment `hosted-sellers` (reviewers StevenMih and ethanyzhang, deployment branch `main` only) and the variables
`HOSTED_WIF_PROVIDER` and `HOSTED_DEPLOY_SA`; in fluxxom the OIDC provider `evidencebook-skills-hosted` in the existing `github`
pool (condition: this repository and the `hosted-sellers` environment), the service account `hosted-sellers-deploy` (workload
identity user for the repository, `run.developer` on the project, `artifactregistry.writer` on `ard-demo`, `serviceAccountUser`
on `ard-seller-runtime`), the runtime account `ard-seller-runtime` (object admin on the state bucket only), the Artifact Registry
repository `ard-demo`, the private bucket `gs://fluxxom-ard-demo-state` (public access prevented) and
the budget `ard-demo-sellers` (20 USD, filtered on the label `app=ard-demo`). Section 1 below is what to repeat to rebuild them.

## 1. One-time project set-up (Editor)

```
gcloud config set project fluxxom
gcloud services enable run.googleapis.com artifactregistry.googleapis.com cloudbuild.googleapis.com storage.googleapis.com
gcloud artifacts repositories create ard-demo --repository-format=docker --location=us-central1
gcloud storage buckets create gs://fluxxom-ard-demo-state --location=us-central1 --uniform-bucket-level-access --public-access-prevention
```

The bucket is private. The first design kept each guest's book as a `fork/` object with a one-day lifecycle rule; the shared-book design writes only
`base/SELLER.tar`, `live/SELLER.tar` and, for each checkpoint a History card was answered as of, `anchors/SELLER/DIGEST.json` (about 2 KB,
at most 200 a day per seller, the API's own limit on new requests). They are not deleted: under 150 MB a year for each seller, so no lifecycle rule is
needed (an existing one on `fork/` is harmless).

## 2. Build the image (the pinned release set)

From the repository root, at the commit the guest README names:

```
IMAGE=us-central1-docker.pkg.dev/fluxxom/ard-demo/seller:$(git rev-parse --short=12 HEAD)
gcloud builds submit --config examples/ard/hosted/cloudbuild.yaml --substitutions _IMAGE=$IMAGE,_DEMO_SHA=$(git rev-parse HEAD) .
```

The build always runs without the layer cache (`--no-cache`) and installs the release set `examples/release-set.pin` names, with its capsule-engine asset, each file checked against the set's digest, and writes the
set, versions and commits, the engine asset and its digest, and the demo commit, into the image (`/build.json` reports them). Record the image digest you deploy.

## 3. Seed each seller (once; the key is made inside GCP and never printed)

```
gcloud run jobs create seed-SELLER --image $IMAGE --region us-central1 --memory 2Gi --task-timeout 900 \
  --service-account ard-seller-runtime@fluxxom.iam.gserviceaccount.com --labels app=ard-demo \
  --set-env-vars ARD_HOSTED_BUCKET=fluxxom-ard-demo-state --args seed,SELLER
gcloud run jobs execute seed-SELLER --region us-central1 --wait
```

It takes a few minutes (the sample deals' contest windows). It refuses to run again if `base/SELLER.tar` exists. Replacing a
seller's identity (never part of a reset) is section 8.

## 4. Deploy each seller

```
gcloud run deploy SELLER --image $IMAGE --region us-central1 --args serve,SELLER \
  --min-instances 0 --max-instances 1 --concurrency 20 --timeout 120 --cpu 1 --memory 2Gi \
  --service-account ard-seller-runtime@fluxxom.iam.gserviceaccount.com --labels app=ard-demo \
  --set-env-vars "^|^ARD_HOSTED_BUCKET=fluxxom-ard-demo-state|ARD_HOSTED_ORIGIN=https://SELLER-svc.yzhang.io|ARD_HOSTED_HOSTS=SELLER-svc.yzhang.io,SELLER-1020437450833.us-central1.run.app,SELLER-<hash>-uc.a.run.app|ARD_HOSTED_BOOK=shared|ARD_HOSTED_EVIDENCE_HTTP=1" \
  --no-invoker-iam-check
```

Every service and job carries `--labels app=ard-demo`: the 20 USD budget `ard-demo-sellers` filters on that label, so without it the alert never fires. They run as `ard-seller-runtime@fluxxom.iam.gserviceaccount.com`, an account with object admin on the state bucket only, not the project's default compute account (which has Editor). The hash-form `run.app` name exists only once the service does: a first deploy ships the two names you know (`SELLER-svc.yzhang.io` and
`SELLER-1020437450833.us-central1.run.app`), then run the redeploy workflow (it reads the service's own URLs and sets all of them) or redeploy by hand
with the hash name read from `gcloud run services describe SELLER --format 'value(status.url)'`; `signed_check.py` against `status.url` fails until that is done.
`ARD_HOSTED_EVIDENCE_HTTP=1` turns on the sellers' evidence requests over HTTPS (DESIGN.md section 9), which the
redeploy workflow sets too; the runbook's "an evidence request over HTTPS" variant checks it.
Request-based billing (the default): no CPU outside a request, which is why all work happens inside the request. If
`--no-invoker-iam-check` is refused, deploy without it and ask Steven for `allUsers` `roles/run.invoker` on the service.
The service answers only to the exact Host names in `ARD_HOSTED_HOSTS`: `SELLER-svc.yzhang.io` and both of its `run.app` names (Cloud Run gives
a service two: the project-number form and a hash form; `gcloud run services describe SELLER --format 'value(metadata.annotations."run.googleapis.com/urls")'`
lists them; the redeploy workflow reads them and sets the variable). A signed request is judged against the `https://` target of the Host it
arrived with, so one signed for the other seller's host fails, and the endpoint refuses any other Host with 421.
Check: `curl https://<the *.run.app URL>/health` answers `ok`, `/build.json` names the release, and
`python3 examples/ard/hosted/signed_check.py https://<the *.run.app URL>` (needs `mcp` and `cryptography`) answers `SIGNED CHECK OK`: a
signed `deal_list` and `ard_get`, as a buyer sends them. The unsigned checks alone passed on the first deploy while every signed
request was refused.

## 5. Names and DNS (Ethan)

Cloud Run domain mappings are Preview. Google's own words (mapping-custom-domains page): "Cloud Run domain mappings are in the
preview launch stage ... Due to latency issues, they are not production-ready and are not supported at General Availability. At
the moment, this option is not recommended for production services." This is a demo service, so the mappings are kept; the
global external Application Load Balancer the page recommends would bill a forwarding rule around the clock and is not used.
Certificates "usually take about 15 minutes but can take up to 24 hours".

```
gcloud beta run domain-mappings create --service SELLER --domain SELLER-svc.yzhang.io --region us-central1
gcloud beta run domain-mappings describe --domain SELLER-svc.yzhang.io --region us-central1   # the resourceRecords to publish
```

Records on `yzhang.io` (the CNAME value is the one `describe` prints; the flat owner holds only the SVCB, because the DNS-AID
client asks SVCB there and a CNAME would answer nothing):

```
TXT   _index._agents    "agents=alder:mcp,kestrel:mcp"
SVCB  alder             1 alder-svc.yzhang.io. port=443
SVCB  kestrel           1 kestrel-svc.yzhang.io. port=443
CNAME alder-svc         <resourceRecords value from describe>
CNAME kestrel-svc       <resourceRecords value from describe>
```

A CAA record, if the zone has one, must allow `pki.goog` and `letsencrypt.org`. Check, from a terminal with internet:
`dig SVCB alder.yzhang.io +short` and `curl https://alder-svc.yzhang.io/build.json`.

## 6. Operating it

- A redeploy by hand from GitHub: the manually triggered workflow `hosted-sellers-deploy` (DESIGN.md section 9 lists the settings it
  needs; it redeploys only services that exist). Actions, Run workflow, choose the ref and the sellers; the run waits for approval.
  Before approving, read the `resolve` job's summary: the commit, the capsulectl version, the core's commit (the `capsule-evidence-capsulectl` line from release set 6, the `capsule-cli` line before) and the evidencebook
  commit and the capsule-engine asset (name and digest) the image must contain. The run deploys nothing if the built image's record differs from them. A run that
  fails after deploying switches the seller off, or says in its log that it could not: section 8, step 6, says what to do.
  Its last step, **A new buyer's retail rules admit each seller**, runs `hosted/buyer_check.py`: a new buyer with the released plugin asks each
  seller by its public name, and the retail rules decide an order of $9.99 and one of $200.00, paid as the
  seller's listing says. When only that step is red, the sellers stay on. `REFUSED` names a seller such a buyer cannot buy from, and why (after a
  new key, section 12 is the usual cure). `could not check` means that a seller or a tool did not answer: run the check again.
  The step after it, **A guest's deal with each seller reaches its end**, runs `hosted/tests/hand_guests.py` from the built image against
  each seller's public name: offer, agreement, payment on the simulated rail, delivery and both statements. Each run is one of that
  seller's guest deals and shows on its card. `NO GUEST DEAL` names a seller that did not finish one; the sellers stay on.
- The workflow **hosted sellers version** (`.github/workflows/hosted-skew.yml`; it runs hourly, and GitHub may start it
  late or drop a run) runs that check and, when it fails, opens or comments on the `ci-red` issue "hosted ARD sellers lag the
  release set or cannot be checked". A guest may be refused while the sellers are behind. When the check confirms a
  difference (its exit 1; an unreachable seller or a crash is exit 2 and dispatches nothing) the workflow itself starts
  **hosted sellers deploy** on main, named `[skew release-set/vN]` for the set it answers. That run waits in the `hosted-sellers`
  environment like any other: **approving it (after reading its `resolve` summary) is the only manual step**, and the sellers
  move onto the pinned set's build when it finishes. The workflow dispatches nothing while any deploy run is active (a manual one
  waiting for approval included) or when a second probe right before the dispatch no longer finds the lag, and only one automatic run per set: if that run failed or was rejected, a person decides
  the next one (the cure is the manual **hosted sellers deploy**, above). A newer set gets its own run. The lag is therefore
  one hourly probe plus the approval wait; when GitHub drops the scheduled runs, run **hosted sellers version** by hand on main
  to start it at once. Once the deploy has finished and **hosted sellers version** passes, close the `ci-red` issue (also when a
  network fault cleared by itself: while it stays open, the next lag only adds a comment), and answer any guest's report of the
  refusal, saying it is done.
- Redeploy after the pinned release set moves (`hosted/check_skew.py https://alder-svc.yzhang.io https://kestrel-svc.yzhang.io` says whether
  the image is behind): approve the run the version check started, or run **hosted sellers deploy** (the first bullet), not `gcloud run deploy` by hand, which skips the record check and the drain that
  keeps two revisions from writing one book (state is in the bucket, so keys and base survive; guests' open deals continue
  because their books are bucket objects).
- Kill switch if the bill climbs: `gcloud run services update SELLER --region us-central1 --scaling=0` on both services.  (a request then gets 503, but a revision change can still start one instance, see section 8)
- Logs show request lines and the names and sizes of objects, never a key or a file's content.
- Cost: DESIGN.md 6 (about 3.5 USD a month expected; the ceiling if both services were busy all month is about 137 USD, which is
  what the budget alert is for).

## 7. Hand run of the hosted flow (before guests are told)

As a guest does it, on a Mac with only the buyer side installed by the README (the hosted path is chosen with `.venv/bin/python examples/ard/goose/open-windows.py --hosted`, Maya's window only, after the release set-up (no `--main`), the reset and `demo.py seed --hosted`; `demo.py run --hosted` is a development-only terminal tool, never the hand run; the path is in `examples/ard/RUNBOOK-DNS.md`): install, start the demo, confirm the first screen
says it found the sellers through DNS-AID and that they are demo sellers run by Action State; run one deal to the end on the
simulated rail; open Maya's view of the seller's card and check that after the witness stamps the deal (about a minute) the card shows N+1 deals, 1 not final yet (a guest's deal is on the card and stays not final for 7 days; the guest screen says so, and that the seller's history is shared by every guest); try a dispute and read the plain refusal; then repeat from a second Mac or
a second home folder at the same time; stop in the middle of a deal, wait for the instance to scale to zero, and continue.
**Ethan's rule (2026-11-30): a demo test or hand run is done in Goose Desktop only; a goose CLI or terminal-script run (`demo.py run`, `--agents cli`) is never the hand run and is not merge evidence.** So everything recorded below was run in a terminal (`demo.py run --hosted`) and is development evidence only: the by-hand hosted run of this section is NOT RUN until it is done in Goose Desktop (`open-windows.py --hosted`, Maya's window). Record each screen's text and every defect. Status (2026-11-29, 18:46 to 19:08 CST, after the records on `yzhang.io` went live and both certificates were issued): what was run by hand in tmux from a scratch home (`ARD_HOME`), on the terminal path the README calls "Without Goose" (`demo.py seed`, then `demo.py run`), with the default discovery: the first screen said "found through DNS-AID: the dns-aid client read TXT _index._agents.yzhang.io, SVCB alder.yzhang.io, SVCB kestrel.yzhang.io" and named the sellers as demo sellers run by Action State with a simulated rail and no disputes in the guest run; both commitments verified; both History cards verified with the witness's receipt (Aldermoss 19 deals, Kestrelwick 14, "4 not final yet" each: other guests' earlier deals); Maya picked Kestrelwick, the offer, both signatures, the invoice and the delivery went through the hosted Kestrelwick; Kestrelwick's card then read 15 deals, 5 not final yet (this deal counted). Transcript: `~/.claude/coordinator/notes/eskills-526-hosted-sellers-evidence/guest-run-demo-py-2026-11-29.txt`. Defects found: (1) `demo.py run` always disputes deal 1; against a hosted seller `buyer.dispute` refuses with the right sentence ("The guest run does not include disputes: this is a demo seller.") but `demo.py` does not catch it, so the guest sees a Python traceback and the story never reaches deal 2; (2) `demo.py seed` still makes the local sample history (20 s) that the hosted run does not use; (3) the card lines say "Its first 15 deals are sample history the operator made" and do not say the rest are other guests' deals. The terminal development run was redone on 2026-11-30 on main after the fixes (`demo.py run --hosted`, scratch home, own stage port 50481): discovery through DNS-AID, both commitments verified, Kestrelwick's card with the new line, pick, payment, offer, signatures, invoice, delivery, the received-question and the plain end ("The guest run does not include disputes: this is a demo seller. This run ends here.", no traceback); this run's own post-deal card count was not read (the earlier run of 2026-11-29 read Kestrelwick's card at 16 deals, 6 not final yet, with its deal counted). **Stop in the middle of a deal and continue after scale to zero: verified in the terminal only; Goose Desktop NOT RUN** (04:14:56 to 04:33:08 CST: stopped at the payment dialog, 18 minutes idle; the next request started a new instance, system log `Starting new instance. Reason: AUTOSCALING` at 04:33:09 CST with the startup probe passing 2 s later, and the deal went on to the end). Transcripts: `~/.claude/coordinator/notes/eskills-526-hosted-sellers-evidence/guest-run-hosted-flag-2026-11-30.txt` and `guest-run-stop-and-continue-2026-11-30.txt`. The terminal development run of 2026-11-29 also found a defect that is fixed (PR 569: the body-read limit, 10 s, was also applied to the transport's wait for the client to disconnect, so a request that took longer than that, such as a card read on a cold instance that makes the seller stamp, died with an ExceptionGroup). After the redeploy of run 46343181084 the same kind of read, on alder after hours idle, took 20.8 s and succeeded (04:38 CST 2026-11-30), with no error line in the service log. NOT RUN, by name: the README's set-up script on a fresh Mac, Goose Desktop and its Maya window, the model sign-in, the dispute refusal as an agent says it in a window, the card's "still open for 7 days" wording as the agent shows it, a second computer at the same time, the third-deal-per-key and the 100-deal limit lines. Scripted, not by hand: `hosted/tests/hand_guests.py` (N guests at once over signed MCP, card counts read back; 2 guests on `https://alder-svc.yzhang.io/mcp` counted, card 23 deals, 8 not final yet) and `hosted/signed_check.py`.

## 8. Replacing a seller (the guest-deal limit, rolling out the shared book, or any reason to start over) — manual, needs Ethan's approval each time

**Rolling out the shared book (DESIGN.md 3d) needs this for both sellers first:** the live bases were forked once already, so the witness has
accepted checkpoints past them and a shared book restored from them would be refused (409) from its first tick.

**The negotiation packs (actionstate#2167):** a scenario B seller (Marlowick or Brackwillow Desk Supply) seals its pack's digest, not its
terms file's, so one seeded before this must be seeded again, and so must one whose pack changes; the server refuses it
otherwise. The redeploy workflow does not choose these two sellers. The image's `capsule-engine` must have the
`negotiation` command.

A hosted seller's one shared book takes 100 guest deals; then it refuses new ones ("this demo seller has reached its limit ..."). A reset to the
seed is not possible (the witness refuses checkpoints that do not continue its last one, HTTP 409), so a seller is replaced by a new identity.
The same replacement recovers a seller whose stamps are refused with 409 (the `witness pending` log line). The known cause left is two instances
overlapping (DESIGN.md, which also names one narrow stall case); an instance that dies between a stamp and its save no longer causes it
(evidencebook#1765):
1. Ethan approves the replacement (a new key, a new commitment, a redeploy).
2. While the seller still serves: the `seed-SELLER` job keeps the image it was last given, which no redeploy changes. Build an
   image (section 2) and set it: `gcloud run jobs update seed-SELLER --region us-central1 --image $IMAGE`.
3. Scale the service to 0 (`gcloud run services update SELLER --region us-central1 --scaling=0`), then wait 180 s so no request is still writing state.
4. Retire the old book: move `base/SELLER.tar`, and `live/SELLER.tar` if there is one, to names of their own inside the same private
   bucket. `move FROM TO` makes a copy that replaces nothing and deletes the original only once the copy has the same hash.
   Paste the block, then the two moves with a `RUN` no earlier replacement used:

   ```
   B=gs://fluxxom-ard-demo-state
   move() {
     local all gen md5 copy new
     all=$(gcloud storage ls "$B/**") || return 1
     case $(printf '%s\n' "$all" | grep -cxF "$B/$1") in 1) ;; 0) echo "none $1"; return ;; *) return 1 ;; esac
     gen=$(gcloud storage objects describe "$B/$1" --format='value(generation)') && [ -n "$gen" ] || return 1
     md5=$(gcloud storage objects describe "$B/$1#$gen" --format='value(md5_hash)') && [ -n "$md5" ] || return 1
     gcloud storage cp --if-generation-match=0 "$B/$1#$gen" "$B/$2" || return 1
     copy=$(gcloud storage objects describe "$B/$2" --format='value(md5_hash)') || return 1
     new=$(gcloud storage objects describe "$B/$2" --format='value(generation)') && [ -n "$new" ] || return 1
     [ "$copy" = "$md5" ] || { echo "the copy of $1 differs: the original is kept"; return 1; }
     echo "copied $1 to $2, hash $md5, generation $new"
     gcloud storage rm --if-generation-match="$gen" "$B/$1" && echo "moved $1"
   }

   SELLER=alder RUN=$(date +%Y%m%d-%H%M%S)
   move "base/$SELLER.tar" "retired/$RUN/base/$SELLER.tar" && move "live/$SELLER.tar" "retired/$RUN/live/$SELLER.tar"
   ```

   Go on only when it says `moved base/...` and `moved live/...`, or `none live/...` for a seller that never served. Keep all its lines.
   If `copied ...` has no `moved ...` after it, the answer may have been lost: list the bucket. The original is listed: it was not
   moved, and a new try takes a new `RUN`. Only the copy is listed: it was moved.

   The person who runs the replacement deletes the retired copies the same day, one command for each
   `copied` line of every try (`gcloud storage rm --if-generation-match=GENERATION`, with its name and generation), once the new seller has answered: its signed check passes, a guest's deal went through and its listing shows its prices. They hold the old key. If the
   new seller has not answered after 7 days, delete nothing: undo the replacement, or ask the coordinator how long to keep
   them. With them go any `fork/SELLER/` objects (only the first design wrote them) and any `backup/SELLER-*` objects of section 9.

   **To undo** before that, with no seed execution running and no workflow run active, and the service at scaling 0 for 180 s: if
   step 5 made a new base, move it and its `live/SELLER.tar` to `retired/RUN/new/...`; then move back every object step 4
   moved, to its old name, and check that `copied` prints the hash step 4 printed. Never start a seller whose `live/` object was
   retired and is not back: its older base would be refused by the witness. Then run the workflow for this seller with `ref` set
   to the commit it served before. A guest on a newer release cannot buy from it (section 6), so a fix forward usually serves them better.
5. Execute the seed job (the second command of section 3; do not create it again): a new key, a new chain, a new base.
6. Run the redeploy workflow, choosing this seller only, not `both`, and approve what its `resolve` job shows (section 6). A build
   that differs from what that job showed fails the run before any Cloud Run change: start a new run. The workflow never lets two revisions run at once: it scales the service to 0, waits 180 s (a request is bounded to 100 s by the code, 120 s by Cloud Run, then the instance exits), deploys
   the new revision with no traffic, gives it all traffic while nothing runs, and only then restores `--scaling=auto` (so the first instance that
   starts is the new revision's). The service is therefore OFF for about 3 minutes per seller during a run. Manual scaling 0 keeps requests from reaching an instance but does NOT keep a revision from starting one: Cloud Run starts an instance at a traffic shift anyway (seen in run 46318518909: `Starting new instance. Reason: DEPLOYMENT_ROLLOUT` for alder-00004-pjm at 22:39:58Z, and for alder-00003-rf9 again at the rollback). That is why the order matters: the old revision is drained first, so the only instance that starts is the new revision's. A service at scaling 0 can therefore still answer `/health` 200 right after a rollback.
   - If a run fails after deploying, the workflow scales each service it deployed to 0, waits 180 s and moves its traffic back to the
     revision it served before. It stays at 0 on purpose: that revision must not serve against the new base. Where the log says a
     service could not be disabled, its traffic was not moved: run the commands the log prints.
   - A cancelled run, or one that stopped during the rollback, may not have finished it. Check each chosen service with
     `gcloud run services describe SELLER --region us-central1` and scale it to 0 if it is not.
   - Do not switch the service on by hand with `--scaling=auto`. Run the workflow again; a run that succeeds is what switches it on.

   Then the hand run (section 7).
Open deals of guests in the old seller are lost; say so in the guest text.

**What a guest sees while a redeploy runs (and one thing not yet explained).** The workflow turns each seller off on purpose for about three minutes
(scaled to 0, answering HTTP 503). Separately, twice after `--scaling=auto` the service answered HTTP 500 before its first 200, with no log line at all:
alder-00004-pjm in run 46318518909 (traffic shifted 22:40:03Z, 500s from 22:40:06Z to 22:40:31Z, when the old 30 s check gave up and rolled back; it never
reached a 200) and kestrel-00003-cfh in run 46322199588 (traffic shifted 23:24:34Z, 500s from 23:24:38Z to 23:25:33Z, then 200, and the signed check passed). Two
observations are not a rule: a redeploy may or may not show this window and its length varies. Cloud Run's system log shows the instance starting and its
startup probe passing and nothing else, and the app cannot answer `/health` with a 500, so what answers is not known:
https://github.com/action-state-group/evidencebook-skills/issues/550. The workflow now retries for two minutes and prints the last answer and the
revision's log if it still fails. What a guest's buyer does with a failing seller (`link.py`): the files it sends (offer, agreement, payment, statements)
are queued and re-sent while the endpoint is down, slow or reset, so a deal that is mid-way continues once the seller is back (the seller's steps are
idempotent and its book is saved before every answer); a page read (the seller's card or entry) is retried only when the seller answers "busy", so
during the window it fails and the guest repeats that step. All of this is an ordinary redeploy: across an identity replacement
(the steps above) a deal mid-way does not continue, because the old seller's key and book are deleted, and the guest starts a new deal.
Say a redeploy is on when you run one.

## 9. Publishing a changed seller file or disclosure pack — writes the bucket, needs the coordinator's approval each time

A redeploy does not change what a hosted seller publishes: its commitment and disclosure policy are served from
`base/SELLER.tar`, written once by the seed. After a change to `examples/ard/sellers/SELLER.yaml` (what it discloses) or to its
disclosure pack, publish them under the identity the seller already has. `server.py publish` re-signs those two files with
the seller's own key and leaves the rest of the base, and the live book, as they are (`hosted/publish.py`).

Before anything is switched off:
- Pick one full commit SHA that holds the change. The image of step 1 and the redeploy of step 4 are both of that commit.
- Check that no **hosted sellers deploy** run is active or waiting for approval (one would switch the services back on in
  the middle), and approve none until step 3 has finished.
- Check you may do all of it on project `fluxxom`: update a job, execute it with `--args` (Cloud Run Developer; Invoker is
  not enough) and change a service's scaling.
- For each seller, note what it runs and publishes now; an undo goes back to it: the commit
  (`curl -fsS https://SELLER-svc.yzhang.io/build.json`), and the SHA-256 of the commitment
  (`curl -fsS -o SELLER.json https://SELLER-svc.yzhang.io/commitments/SELLER.json && shasum -a 256 SELLER.json`).
- Run one publish or restore at a time, and no second operator alongside.

1. Build the image from that commit (section 2) and give it to a seed job:
   `gcloud run jobs update seed-alder --project fluxxom --region us-central1 --image $IMAGE`.
2. Scale both services to 0, then wait 180 s:
   `gcloud run services update SELLER --project fluxxom --region us-central1 --scaling=0`.
3. Publish both:
   `gcloud run jobs execute seed-alder --project fluxxom --region us-central1 --wait --args publish,alder,kestrel`.
   Its log prints, per seller, the backup it keeps of the earlier base (`backup/SELLER-GENERATION.tar`) before it writes,
   and after the write the new generation and the command that undoes it. Keep the logs of every run: if a write's answer
   was lost, the rerun prints the generation and the failed run's log names the backup. If the run fails, keep both services off and run the same command again: it
   leaves a published base alone and finishes the rest. Deploy only after a run that ends without an error.
4. Run the redeploy workflow (section 6) for both sellers with `ref` set to that full SHA. It switches them on again.
5. Read both back: `curl https://SELLER-svc.yzhang.io/commitments/SELLER.json` lists no `full_history` and has the
   `derivations` of `examples/ard/sellers/SELLER.yaml` at that commit, and a request for each of them gets an artifact; its
   `lcap.policy_digest` is the SHA-256 of the file at `lcap.policy_uri`; and that file's `policy` member equals
   `packs/ard-demo-disclosure/compiled/compiled.json` at that commit.
6. Once both read back right, delete the backups the log named (`gcloud storage rm
   "gs://fluxxom-ard-demo-state/backup/SELLER-GENERATION.tar" --project fluxxom`): each holds the seller's key.

To undo (before step 6): scale both services to 0, wait 180 s, and run, for each seller the run published, the command
step 3 printed (`--args restore,SELLER,backup/SELLER-GENERATION.tar,NEW_GENERATION`; it refuses if the base was written
since). Then run the redeploy workflow with `ref` set to the commit you noted: once for `both` if the two ran the same
commit, else once per seller with its own. Only that run switches a seller on again: do not set `--scaling=auto` by hand.
Each seller's commitment must now have the SHA-256 you noted before step 1 (the checks of step 5 are for the new
publication, not for this one).

## 10. The dollar sellers (evidencebook#2133): one replacement of both, needs the coordinator's approval

Aldermoss and Kestrelwick list and take US dollars, payment simulated. The image sets its own rail (`ARD_RAIL=ucp`; any other is refused),
for the seed and for serving, so no job or workflow variable changes. A seed marks the book as a dollar one, and the
server does not start on a book of either seller without the mark, `live/` included. So the first image with this change
serves only a seller that was replaced; on an old book its health check fails and the workflow rolls back. It also refuses a
`live/` book under another key than the base's, one left from the seller before.

A guest's demo files follow main, and a buyer and a seller in different currencies refuse each other's listing before any
payment. A guest who sets up between the merge and this deploy cannot buy and has paid nothing. Either `demo.py seed --hosted` or
opening the window stops first, because the sellers run another build of the deal software ("The hosted demo sellers run the deal
software built from evidencebook ..."): once the deploy is done, they do the set-up again. Or both sellers are found with
"listing refused: the listing's offer is not the one the catalog lists for this seller": a new search works then. So
the change is merged right before this deploy, with nothing else waiting between them:

1. What asks and verifies is on the release already (section 11, step 1), and `examples/release-set.pin` at the merge commit names the
   release set of `actionstate/v0.51.0` or a later one: `examples/ard/release_set.sh pinned set.json`, then
   `examples/ard/release_set.sh get set.json components.capsulectl.tag` prints the tag. The image of the seed jobs and the redeploy
   both install that set. Books seeded from an earlier set (`release-set/v12`, v0.47.0, or older) would refuse `evidence-interop/3`
   and have to be replaced again (section 11). The approval names the merge commit, the set and its capsulectl tag.
2. No **hosted sellers deploy** run is active or waiting for approval. One that waits from before the merge is rejected, and none is
   approved until step 5: it would put the old code on the new books.
3. Note, for each seller, the commit (`/build.json`), the serving revision and its image digest.
4. Section 8, steps 2 to 5, for both sellers, with one image of the merge commit for both seed jobs. Step 1's approval is this one.
5. One run of the redeploy workflow with `both` and `ref` set to that same full commit.
6. Check each seller: section 7's signed check, the price in `https://SELLER-svc.yzhang.io/.well-known/ard.json` (`"currency":"USD"`), and
   the hand run in Goose Desktop. Then delete the retired copies.

The host names, and so the records on `yzhang.io`, stay as they are.

## 11. Moving the demo books to `evidence-interop/3`: needs Ethan's approval

From the first release with [capsule-evidence#1167](https://github.com/action-state-group/capsule-evidence/issues/1167),
requests are asked and answered under `evidence-interop/3` only, and only by a book whose log was started by that
release or a later one. An older book refuses every request and says why. A reader from before that release calls a
file from a new log changed, so the readers go first.

1. **Everything that asks or verifies.** Update capsulectl and its plugins together on every machine that asks, and
   the published verify pages.
2. **Each book, one at a time.** Stop its responder, install the new release, start a new log, start the responder.
   - A hosted seller (`alder`, `kestrel`): replace it as in section 8, with an image of the new release.
   - A book kept by the `book` plugin, or with `--log store`:
     `capsulectl profile retire NAME --new-log NEW_LOG_ID`.
   - A deal profile on your own machine, whose store only the deal plugin writes:

     ```
     capsulectl profile retire NAME
     capsulectl deal init --profile NAME --dir NEW_DIR --signing-key-file OLD_DIR/signing.seed --checkpoint-key-file OLD_DIR/checkpoint.seed
     capsulectl deal standard-history declare --profile NAME --holder-kind node
     ```

     The new profile takes nothing but the keys from the old one. Give `declare` the same answers as before, and set the
     same witness: `--no-witness` if the old profile had none, and its endpoint and key under `checkpoint:` in the new
     profile's file if it was not the default one. If you forget the witness, the profile still answers, and `respond`
     says "no witness receipt is held for the checkpoint this card is as of": the one who asked cannot tell the card's
     age, and a retail buyer's rules do not accept it. A scheduled `cll checkpoint cadence` that names the profile goes on with
     the new store. Until the first tick, about five minutes later, a History card is refused with
     `coverage_unsatisfiable`.
3. **Ask it once from another machine.** Section 7 for a seller.
4. **Its commitment last.** Publish it again only when the answer in step 3 is an artifact, not a refusal. A hosted seller replaced
   as in section 8 needs no publishing: its seed wrote the commitment and policy of the image's commit.

The old log stays readable as `NAME-retired-YYYYMMDD` on a machine that keeps its store. Open deals and past records stay
with it, so any record the demo has to show is made again on the new log.

## 12. The shop's key file on `yzhang.io` (actionstate#4161): published by the domain's owner

A buyer's retail rules take a History card as a shop's only when `https://yzhang.io/.well-known/ucp` names the key that signed it: the
check reduces `SELLER.yzhang.io` and `SELLER-svc.yzhang.io` to `yzhang.io`, follows no redirect and reads no other host. One file names both
sellers. It holds public keys only.

1. Write it from the sellers' live signed commitments, with the Python environment `setup.sh` makes:
   `python examples/ard/hosted/shop_profile.py https://alder-svc.yzhang.io https://kestrel-svc.yzhang.io > ucp`.
2. The owner of `yzhang.io` publishes it at `/.well-known/ucp`.
3. Check it: `python examples/ard/hosted/shop_profile.py --check https://yzhang.io https://alder-svc.yzhang.io https://kestrel-svc.yzhang.io`
   exits 0.

Each replacement of a seller (section 8) makes a new key, so these three steps are run again right after it. Until then a buyer
under the retail rules is refused, because the answer is signed by a key the shop does not publish.

The file is not a complete `evidence_link` configuration: the extension's schema also requires `sealed_terms`, and the sellers have no sealed
standing terms to point to. The buyer's check reads `record_kids` and `keys` only.

package deal

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/actionstate/report/viewer/go/receipt"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
)

// Who answered a judged section's row.
const (
	judgedByModel = "model"
	judgedByCode  = "code_check"
	judgedByNone  = "not_judged"
)

// judgedSection is what your own receipt page shows of the rows a model judged
// over this same bundle (judge/judge_bundle.py, evidencebook#2876). It is page
// data only: the bundle, its records and the report are not touched.
//
// The bundle's sealed report must say settled (nothing is judged before the
// fact), the Result must be of this bundle (every claim cites a record it holds)
// and of this pack; a row is called judged only where it carries a model's pin.
func judgedSection(b map[string]interface{}, result, pack []byte) (map[string]interface{}, error) {
	var r struct {
		Claims []struct {
			Requirement string `json:"requirement_ref"`
			Contract    string `json:"contract_ref"`
			Tier        string `json:"tier"`
			Verdict     string `json:"verdict"`
			Rationale   string `json:"x-rationale"`
			Evidence    []struct {
				Digest string `json:"digest"`
			} `json:"evidence"`
			Pin struct {
				Digest string `json:"pin_digest"`
				Pin    struct {
					Model string `json:"model_id"`
				} `json:"pin"`
			} `json:"x-judge-pin"`
			Book string `json:"x-judged-book"`
		} `json:"claims"`
	}
	var p struct {
		Ref     string `json:"contract_ref"`
		Clauses []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"clauses"`
	}
	if err := json.Unmarshal(result, &r); err != nil || len(r.Claims) == 0 {
		return nil, cli.InputError("--judged is not an Evidence Result with claims")
	}
	if err := json.Unmarshal(pack, &p); err != nil || p.Ref == "" {
		return nil, cli.InputError("--judged-pack is not a compiled pack")
	}
	exts, _ := b["extensions"].(map[string]interface{})
	sealed, _ := exts[DealReportExtension].(map[string]interface{})
	input, _ := sealed["agent_input"].(map[string]interface{})
	if settled, _ := input["settled"].(bool); !settled {
		return nil, cli.InputError("--judged is for a settled deal: nothing is judged before the fact")
	}
	labels := map[string]string{}
	for _, c := range p.Clauses {
		labels[c.ID] = c.Label
	}
	held := map[string]bool{}
	records, _ := b["records"].([]interface{})
	for _, record := range records {
		m, _ := record.(map[string]interface{})
		if id, _ := m["capsule_id"].(string); id != "" {
			held[id] = true
		}
	}
	rows, model := []interface{}{}, ""
	for _, c := range r.Claims {
		if c.Contract != p.Ref || labels[c.Requirement] == "" {
			return nil, cli.InputError("--judged and --judged-pack are not of one pack: " + c.Contract + " " + c.Requirement)
		}
		if len(c.Evidence) == 0 {
			return nil, cli.InputError("--judged has a row that cites no record")
		}
		for _, e := range c.Evidence {
			if !held[e.Digest] {
				return nil, cli.InputError("--judged was not made from this bundle: judge the file `deal report --bundle` writes for this deal")
			}
		}
		by := judgedByNone
		switch {
		case c.Tier == "recomputed":
			by = judgedByCode
		case c.Pin.Digest != "" && c.Pin.Pin.Model != "":
			if model != "" && model != c.Pin.Pin.Model {
				return nil, cli.InputError("--judged has rows judged by more than one model: " + model + " and " + c.Pin.Pin.Model)
			}
			by, model = judgedByModel, c.Pin.Pin.Model
		}
		rows = append(rows, map[string]interface{}{"label": labels[c.Requirement], "verdict": c.Verdict, "answered_by": by, "rationale": c.Rationale})
	}
	// Whether every claim names this copy's own deal book (judge/judge_bundle.py, judged_book_digest). Payloads are
	// outside the book, so the page says no more than that (evidencebook#3799).
	block, _ := exts["x-deal-v1"].(map[string]interface{})
	same := false
	if book, ok := block["book"].(map[string]interface{}); ok {
		digest, err := canonical.JSONDigest(book)
		same = err == nil
		for _, c := range r.Claims {
			same = same && c.Book == digest
		}
	}
	return map[string]interface{}{"contract_ref": p.Ref, "model": model, "rows": rows, "same_book": same}, nil
}

// dealSellerExtension is the bundle extension kind every copy of a deal the
// user sells engages (its own, the counterparty's and an adjudicator's), so
// a viewer can choose a seller's presentation from the engaged kinds alone.
// It is packaging: its block is empty and it is never authority. Which side
// the user is on is what the deal's opening intent sealed (party_role),
// which a reader re-reads; a buyer's copy engages nothing new.
const dealSellerExtension = "x-deal-seller/v0"

// dealReportBundle builds the deal's Evidence Bundle: every step of the deal's
// own log with membership proofs, the chain closed from the last step back to
// the opening one, and every step's x-deal-v0 record disclosed (records carry
// fingerprints and commitments, never raw values). The three-part report and
// one plain-words line per step, read from this device's local store, ride
// along as the x-deal-v0 extension. The page shows a step's line only when
// that step's record verified. Message text is in a line only when an
// anomaly cites that message.
//
// A shared copy (audience counterparty or adjudicator) withholds every record
// that carries more than that audience may see, rewrites the deal section
// for it; the command then checks the final page (dealPageGate). Every copy
// states its scope and carries the command that verifies it.
//
// With sealReport, the copy's deal section is sealed as its own record on
// the deal's log (dealSealReport) and the bundle's x-deal-v0 extension only
// points at it; every earlier report's record is withheld, so a copy
// discloses its own text and no other copy's. Without it (a report that
// writes no file), nothing is put on the log and the section rides
// unsealed.
func (s *dealSession) dealReportBundle(ctx context.Context, events []sealedEvent, report dealReport, audience, verifyCommand string, sealReport bool, referee string) (map[string]interface{}, error) {
	return s.dealReportBundleAt(ctx, events, report, audience, verifyCommand, sealReport, "", referee)
}

// dealRefereeOf is the referee a copy seals: for an adjudicator's copy, the
// adjudicator it is handed to (--to), which dealprofile normalizes; no other
// audience names one.
func dealRefereeOf(audience, recipient string) string {
	if audience == dealprofile.AudienceAdjudicator {
		return recipient
	}
	return ""
}

// dealReportBundleAt is dealReportBundle, or, with heldReport naming a report
// already sealed on the deal's log, the copy that report was sealed for: it
// is disclosed and pointed at, every other report is withheld, and nothing
// new goes on the log, so the copy stays at the checkpoint that report was
// cut under (an expected_pin answer, deal_evidence.go).
func (s *dealSession) dealReportBundleAt(ctx context.Context, events []sealedEvent, report dealReport, audience, verifyCommand string, sealReport bool, heldReport, referee string) (map[string]interface{}, error) {
	if s.dp.Checkpoint.Signing == (cli.Secret{}) {
		return nil, cli.InputError("a deal report needs the profile's checkpoint key (see `deal init`)")
	}
	shared := audience != dealprofile.AudienceKeep
	var private dealPrivate
	withhold := map[string]bool{}
	if shared {
		// TEMPORARY (evidencebook#462, evidencebook-deal#218): the holder's own
		// note is never in a shared copy (u597). The note has one value, so a
		// record that confirms the close would say what it says even with its
		// payload withheld, and the copy is one log's chain: no copy of a log
		// that holds the note is made until the computed row status replaces it.
		if holdsOutcomeNote(events) {
			return nil, cli.InputError("this deal holds your outcome note, which is never in a shared copy (u597), so no copy of it can be shared while the note exists; your own copy (`deal report --deal ID`) is not affected")
		}
		private = dealPrivateValues(events)
		var err error
		if withhold, err = s.dealWithholdRecords(events, audience, private); err != nil {
			return nil, err
		}
	}
	dealID := events[0].Event.DealID
	reports, err := s.reportIDs(ctx, dealID)
	if err != nil {
		return nil, err
	}
	for id := range reports {
		withhold[id] = true
	}
	if heldReport != "" {
		if !reports[heldReport] {
			return nil, cli.ErrConflict
		}
		delete(withhold, heldReport)
	}
	// An x-deal-v0 report has no place for the key an ML-DSA signature
	// needs: refused before a checkpoint is cut or a report appended.
	if s.identity != nil && sealReport && heldReport == "" {
		return nil, cli.Hint(cli.ErrInput, "an x-deal-v0 deal's report cannot be signed with an ML-DSA record key")
	}
	b, cadence, err := s.dealAssemble(ctx, events, withhold)
	if err != nil {
		return nil, err
	}
	if heldReport != "" && sealedReportCarriesWitnessCoverage(b, heldReport) {
		return nil, heldReportCoverageError(dealID)
	}
	offLog, err := s.reportsOffLog(ctx, dealID)
	if err != nil {
		return nil, err
	}
	var standalone map[string]interface{}
	if offLog && sealReport && heldReport == "" {
		// The report is computed at the bound checkpoint's time, so its
		// lifecycle states the deal's state then, never the copy's time.
		if s.reportAt, err = bundleCheckpointTime(b); err != nil {
			return nil, err
		}
		defer func() { s.reportAt = time.Time{} }()
	}
	ext, err := s.dealReportExtension(events, report, audience, verifyCommand, private, withhold)
	if err != nil {
		return nil, err
	}
	if offLog && sealReport && heldReport == "" {
		var id string
		if id, standalone, err = s.dealStandaloneReport(dealID, audience, referee, ext, b); err != nil {
			return nil, err
		}
		ext = map[string]interface{}{dealprofile.ReportPointer: id}
	} else if heldReport != "" {
		ext = map[string]interface{}{dealprofile.ReportPointer: heldReport}
	} else if sealReport {
		id, err := s.dealSealReport(ctx, dealID, audience, referee, ext)
		if err != nil {
			return nil, err
		}
		if b, cadence, err = s.dealAssemble(ctx, events, withhold); err != nil {
			return nil, err
		}
		ext = map[string]interface{}{dealprofile.ReportPointer: id}
	}
	// The copy carries no witnessed chain (u219, u225: it shows the holder's
	// shelf position and cadence); cadence is the holder's own state, for
	// the holder's output only.
	extensions := map[string]interface{}{dealprofile.Profile: ext}
	if s.hostCadence, err = s.markCopyReceipts(b, cadence); err != nil {
		return nil, err
	}
	if standalone != nil {
		extensions[dealprofile.ReportExtension] = standalone
	}
	if dealRole(events) == dealRoleSeller {
		extensions[dealSellerExtension] = map[string]interface{}{}
	}
	b["extensions"] = extensions
	if err = s.verifyProducedBundle(b, true); err != nil {
		return nil, err
	}
	// A copy is written only when its standalone report verifies, as a
	// reader's verify --bundle checks it.
	if err = checkProducedReport(b); err != nil {
		return nil, err
	}
	return b, nil
}

// dealAssemble cuts the deal's checkpoint and assembles its bundle with the
// records in withhold withheld, the checkpoint's portable signature, a held
// witness receipt, and the deal's witness state through the cadence log.
func (s *dealSession) dealAssemble(ctx context.Context, events []sealedEvent, withhold map[string]bool) (map[string]interface{}, map[string]interface{}, error) {
	// A deal whose reports are off its log has a checkpoint at every step
	// already: a copy cuts none, so no checkpoint says when it was made.
	offLog, err := s.reportsOffLog(ctx, events[0].Event.DealID)
	if err != nil {
		return nil, nil, err
	}
	// Cut locally: a report, like every deal event, never queues anything
	// for the witness; only a due tick does.
	if !offLog && !s.shared {
		if _, err := cutCheckpoint(ctx, localOnly(s.dp), s.t.Log); err != nil {
			return nil, nil, err
		}
	}
	// A read session cuts nothing: it reads the deal at its latest
	// checkpoint, which must cover every step.
	if s.shared {
		state, err := s.t.Log.LoadCLL(ctx)
		if err != nil {
			return nil, nil, err
		}
		if state.Checkpoint == nil {
			return nil, nil, errNotCovered
		}
		record, err := checkpoint.ParseRecord(state.Checkpoint.Bytes)
		if err != nil {
			return nil, nil, err
		}
		steps, err := s.stepsIn(ctx, events[0].Event.DealID, mmrLeafCount(record.MMRSize))
		if err != nil {
			return nil, nil, err
		}
		if steps < uint64(len(events)) {
			return nil, nil, errNotCovered
		}
	}
	return s.dealAssembleAtCheckpoint(ctx, events, withhold)
}

// discloseDeal adds to b the originals of the deal's own steps and reports
// that withhold does not name. The core carries those of the root and what it
// cites, and no step cites a report sealed on the deal's log. A record on the
// log that is neither stays as the core left it, so nothing the plugin does
// not know is handed over.
func (s *dealSession) discloseDeal(ctx context.Context, b map[string]interface{}, events []sealedEvent, withhold map[string]bool) error {
	own, err := s.reportIDs(ctx, events[0].Event.DealID)
	if err != nil {
		return err
	}
	for _, e := range events {
		own[e.CapsuleID] = true
	}
	records, _ := b["records"].([]interface{})
	var leaves [][]byte
	for _, r := range records {
		record, _ := r.(map[string]interface{})
		id, _ := record["capsule_id"].(string)
		if !own[id] || withhold[id] {
			continue
		}
		leaf, err := hex.DecodeString(id)
		if err != nil {
			return err
		}
		leaves = append(leaves, leaf)
	}
	_, overlay, err := cli.Disclosures(ctx, s.t.Artifacts, leaves, "selected", cli.BundleOptions{CandidateKeys: s.coseKeys})
	if err != nil {
		return err
	}
	if len(overlay) == 0 { // a copy that withholds every payload carries no disclosures member
		return nil
	}
	disclosed, _ := b["disclosures"].(map[string]interface{})
	if disclosed == nil {
		disclosed = make(map[string]interface{}, len(overlay))
	}
	for id, members := range overlay {
		disclosed[id] = members
	}
	b["disclosures"] = disclosed
	return nil
}

// dealAssembleAtCheckpoint is dealAssemble over the log's latest checkpoint
// as it stands: it cuts nothing, so every event in events must be covered
// by that checkpoint.
func (s *dealSession) dealAssembleAtCheckpoint(ctx context.Context, events []sealedEvent, withhold map[string]bool) (map[string]interface{}, map[string]interface{}, error) {
	b, err := cli.AssembleBundle(ctx, s.t.Artifacts, s.t.Log, s.dp.LogID, cli.BundleOptions{CandidateKeys: s.coseKeys,
		Root: events[len(events)-1].CapsuleID, ClosureDepth: len(events) - 1, Payloads: "selected", WithDisclosure: true, Withhold: withhold,
	})
	if err != nil {
		return nil, nil, err
	}
	if err = s.discloseDeal(ctx, b, events, withhold); err != nil {
		return nil, nil, err
	}
	cp, _ := b["checkpoint"].(map[string]interface{})
	statement, err := base64.RawURLEncoding.DecodeString(fmt.Sprint(cp["cose"]))
	if err != nil {
		return nil, nil, err
	}
	// A witness receipt already held for this checkpoint, re-verified now
	// under the profile's pinned witness key, rides in checkpoint.witnesses,
	// where `capsulectl deal verify --bundle --witness-directory` checks it. The
	// report itself never contacts the witness. It carries nothing private,
	// so a shared copy keeps it too.
	entry, err := s.heldWitnessReceipt(ctx, statement)
	if err != nil {
		return nil, nil, err
	}
	if entry != nil {
		cp["witnesses"] = []interface{}{entry}
	}
	// Where this checkpoint stands with the witness, through the cadence log.
	// The cadence chain is digests, salts and proofs, nothing private, so a
	// shared copy carries it too.
	cadence, err := s.dealWitnessState(ctx, events[0].Event.DealID, statement)
	if err != nil {
		return nil, nil, err
	}
	if cadence, err = s.registeredOnly(ctx, s.p, cadence); err != nil {
		return nil, nil, err
	}
	return b, cadence, nil
}

// dealReportExtension is a copy's deal section: for a shared copy, the one
// rewritten for its audience; for the user's own copy, the full report.
func (s *dealSession) dealReportExtension(events []sealedEvent, report dealReport, audience, verifyCommand string, private dealPrivate, withhold map[string]bool) (map[string]interface{}, error) {
	if audience != dealprofile.AudienceKeep {
		ext := dealShareExtension(events, report, audience, private, withhold, s.shareUnchecked)
		if !s.reportAt.IsZero() {
			ext["lifecycle"] = shareLifecycle(buildDealLifecycle(events, s.reportAt))
		}
		ext["did_line"] = dealDidLine(dealDidSources(events))
		ext["verify_command"] = verifyCommand
		return ext, nil
	}
	cited := map[string]bool{}
	for _, item := range report.Anomalies {
		for _, id := range item.Steps {
			cited[id] = true
		}
	}
	steps := make([]interface{}, len(events))
	restated := restatedIntents(events)
	for i, se := range events {
		line := dealStepLine(se.Event, cited[se.CapsuleID])
		if restated[se.CapsuleID] {
			line = trailLineIn(events, restated, i)
			line = strings.ToUpper(line[:1]) + line[1:]
		}
		steps[i] = map[string]interface{}{
			"n": cli.Integer(uint64(se.Event.N)), "kind": se.Event.Kind, "capsule_id": se.CapsuleID, "at": se.Event.At,
			"line": line,
		}
	}
	items := func(list []dealReportItem) []interface{} {
		out := make([]interface{}, len(list))
		for i, item := range list {
			ids := make([]interface{}, len(item.Steps))
			for j, id := range item.Steps {
				ids[j] = id
			}
			m := map[string]interface{}{"kind": item.Kind, "text": item.Text, "steps": ids}
			if item.Side != "" {
				m["side"] = item.Side
			}
			if item.Self != "" {
				m["self"] = item.Self
			}
			if item.At != "" {
				m["at"] = item.At
			}
			out[i] = m
		}
		return out
	}
	builtBy := currentProducer()
	ext := map[string]interface{}{
		"deal_id": events[0].Event.DealID, "steps": steps, "asked": report.Asked, "asked_step": report.AskedStep,
		// The opening of the user's own words, so the page can check them
		// against the baseline's sealed verbatim_commitment.
		"asked_opening": map[string]interface{}{"nonce": events[0].Event.Nonces["verbatim"], "text": events[0].Event.Open.Intent.Verbatim},
		// The openings of the materiality predicates' names and versions,
		// committed in the records (label_commitment): the user's own
		// copy says which predicate decided, a shared copy only its digest.
		"materiality_openings": materialityOpenings(events),
		// The openings of the cards the user answered on (each approval's
		// card_commitment, under its check's card nonce), in this copy only:
		// a card can hold the counterparty's raw values.
		"card_openings": cardOpenings(events),
		// The openings of the claims' words and source notes, committed in
		// the records (text_commitment, source_ref_commitment).
		"claim_openings": claimOpenings(events, nil, func(dealClaim) bool { return true }),
		// Where the user sells: what their agent told the buyer.
		"representations": representations(events, nil, func(dealClaim) bool { return true }),
		// The openings of the user's floor (bounds_commitment): the
		// commercial-bounds/v0 document and its nonce, in this copy only.
		"bounds_openings": boundsOpenings(events),
		"did":             items(report.Did), "anomalies": items(report.Anomalies),
		"told":     toldItems(report.Told, true),
		"did_line": dealDidLine(dealDidSources(events)),
		// Which builds sealed the steps, and which one made this page:
		// the page compares the two from data it already holds. Nothing
		// is fetched to do it.
		"instructions": report.Instructions,
		"produced_by":  stringList(dealProducers(events)), "page_built_by": builtBy.String(), "page_version": cli.CLIVersion,
		// The page's build as structured data, so the page compares names
		// without parsing page_built_by (capsule-cli#326).
		"page_producer": map[string]interface{}{"name": builtBy.Name, "version": builtBy.Version, "commit": builtBy.Commit},
		"scope":         dealScopeLine, "audience": dealprofile.AudienceKeep, "verify_command": verifyCommand,
		// The errand's moves (capsule-cli#370), worded on the page from the
		// pack the page carries: a shared copy has none, its labels name the
		// merchant, the item and what was told.
		"journey": sealedJourney(dealJourney(events, cli.BuiltinWording())),
	}
	// Who the deal was with and what the buyer wrote, opened in this copy
	// only (evidencebook-deal#56); a deal with none carries neither field.
	if o := counterpartyOpenings(s.dkey, events); o != nil {
		ext["counterparty_openings"] = o
	}
	if o := acceptanceOpenings(events); len(o) > 0 {
		ext["acceptance_openings"] = o
	}
	// The merchant rows carry only strings and booleans; round-trip them to
	// the generic JSON shape the bundle encoder takes.
	var merchant []interface{}
	raw, err := json.Marshal(report.Merchant)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &merchant); err != nil {
		return nil, err
	}
	ext["merchant"] = merchant
	ext["email_scope"] = emailScopeAnySender
	if notes := dealReleaseNotes(); notes != "" {
		ext["release_notes"] = notes
	}
	if opening := saleAuthorityOpening(events); opening != nil {
		ext["sale_authority_opening"] = opening
	}
	if report.Money != nil {
		money, err := bundleJSON(report.Money)
		if err != nil {
			return nil, err
		}
		ext["money"] = money
	}
	// The AUTHORITY block: the user's own copy only (it carries their words).
	if report.Authority != nil {
		authority, err := bundleJSON(report.Authority)
		if err != nil {
			return nil, err
		}
		ext["authority"], ext["authority_order"] = authority, dealAuthorityOrder
	}
	now := cli.Clock()
	if !s.reportAt.IsZero() {
		now = s.reportAt
	}
	for key, v := range map[string]any{"deadlines": dealDeadlines(events, now, 2), "cancellations": dealCancellations(events), "lifecycle": buildDealLifecycle(events, now)} {
		generic, err := bundleJSON(v)
		if err != nil {
			return nil, err
		}
		ext[key] = generic
	}
	return ext, nil
}

// A deal page is one local, self-contained file: the bundle, the vendored
// page runtime and its presentation modules, built through the emitter's
// slots, whose Content-Security-Policy lists the digest of every inline
// script and stylesheet and allows no network. It needs no network to open or
// verify, and nothing is hosted: the agent attaches or hands over the file.
// A copy's page is dealReportHTML.
// dealReportHTML is an x-deal-v0 copy's receipt page: the bundle, drawn by
// capsule-viewer's x-deal-v0 receipt modules (go/receipt's unilateral and
// seller, the one receipt renderer, capsule-viewer#383), with this binary's
// own `verify --bundle` report of it carried beside it as the page's
// verifierReport, as the x-deal-v1 page does (v1ReportPage). The modules
// recompute what the bundle shows themselves; capsulectl's checks the page
// cannot make reach it only through that report, in capsulectl's voice: the
// countersignatures, resolved against countersign's directory (nil: not
// checked, and the page says only that a countersignature is carried).
//
// Before anything is written, the page gate and the openings check run as
// before (dealPageOpenings refuses an asked-words, card or statement opening
// that does not recompute), and a countersignature capsulectl found invalid,
// or could not check against the directory asked for, refuses the page.
func dealReportHTML(ctx context.Context, b map[string]interface{}, countersign *v0PageCountersign, pageWitness *v0PageWitness, verifyCommand string, shared bool) (string, error) {
	if err := dealCopyPageGate(b); err != nil {
		return "", err
	}
	openings, err := dealPageOpenings(b)
	if err != nil {
		return "", err
	}
	bundle, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	var extra []string
	if countersign != nil {
		extra = append(extra, "--"+countersignDirectoryFlag, countersign.directory)
		for _, k := range countersign.producerKeys {
			extra = append(extra, "--"+producerKeyFlag, k)
		}
	}
	if pageWitness != nil {
		dir, err := os.MkdirTemp("", "capsulectl-deal-witness-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		raw, err := json.Marshal(pageWitness.proof)
		if err != nil {
			return "", err
		}
		proofPath := filepath.Join(dir, "proof.json")
		if err := os.WriteFile(proofPath, raw, 0o600); err != nil {
			return "", err
		}
		extra = append(extra, "--"+stampProofFlag, proofPath, "--witness-directory", pageWitness.directory)
	}
	if err := refuseMLDSAPage(ctx, b); err != nil {
		return "", err
	}
	report, err := selfVerifyReport(ctx, bundle, nil, "", extra)
	if err != nil {
		return "", err
	}
	if err := pageCountersignRefusal(report); err != nil {
		return "", err
	}
	var modules []emitter.Module
	for _, kind := range []string{receipt.Unilateral, receipt.Seller} {
		module, err := receipt.Module(kind)
		if err != nil {
			return "", err
		}
		modules = append(modules, module)
	}
	// A copy handed to another party says so (`trust.copy`): the page then
	// prints times in UTC, as the sender's own page does for them, rather
	// than in the recipient's zone (evidencebook#1156). The runtime never
	// infers it.
	trust := ""
	if shared {
		trust = "shared"
	}
	keys, err := pageKeys(ctx)
	if err != nil {
		return "", err
	}
	return emitter.BuildOfflineHTML(b, pageruntime.IIFE, emitter.OfflineOptions{
		Audience:          "*",
		Title:             dealPageTitle(b, openings),
		ThemeCSS:          dealThemeCSS,
		CoreRuntimeSHA256: pageruntime.SHA256,
		Modules:           modules,
		VerifierReport:    string(report),
		CandidateKeys:     pageRecordKeys(keys, b),
		VerifyCommand:     verifyCommand,
		VerifierHint:      verifyCommand,
		TrustCopy:         trust,
	})
}

// v0PageCountersign is what an x-deal-v0 page's verify run resolves the copy's
// countersignatures with: the countersigner directory and the producer's own
// keys (the profile's trusted_keys, as 64 hex characters each).
type v0PageCountersign struct {
	directory    string
	producerKeys []string
}

// pageCountersignRefusal refuses a page whose verify report says capsulectl
// could not check the countersignatures it was asked to, or found one
// invalid: the page never shows a countersignature that does not verify, as
// `deal report` never did (dealCountersignVerify).
func pageCountersignRefusal(report []byte) error {
	var r struct {
		Extensions []struct {
			Kind        string `json:"kind"`
			Countersign *struct {
				Error   string                       `json:"error"`
				Entries []cli.CountersignatureReport `json:"entries"`
			} `json:"countersign"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(report, &r); err != nil {
		return err
	}
	for _, e := range r.Extensions {
		if e.Kind != DealProfile || e.Countersign == nil {
			continue
		}
		if e.Countersign.Error != "" {
			return cli.InputError("the countersignatures could not be checked: " + e.Countersign.Error)
		}
		if err := cli.HasInvalidCountersignature(e.Countersign.Entries); err != nil {
			return cli.InputError("refusing to show a countersignature that does not verify: " + err.Error())
		}
	}
	return nil
}

// dealPageTitleWords caps the words a page title quotes.
const dealPageTitleWords = 120

// dealPageTitle is the page's title: what a tab, or a host's preview of the
// file, shows before (or without) any script. It says only what this copy
// already shows in the clear: on the user's own copy, the words they asked,
// and only when they were checked against their sealed commitment when the
// page was built (dealPageOpenings); on a shared copy, from which those
// words are withheld, only whom the copy is for. Never a structured field:
// no floor, limit or withheld value. The share gate scans the title with
// the rest of a shared page.
func dealPageTitle(b map[string]interface{}, openings map[string]interface{}) string {
	report := dealPageReport(b)
	switch audience, _ := report["audience"].(string); audience {
	case dealprofile.AudienceCounterparty:
		return "Receipt report: a shared copy for the other party"
	case dealprofile.AudienceAdjudicator:
		return "Receipt report: a shared copy for an adjudicator"
	}
	opening, _ := report["asked_opening"].(map[string]interface{})
	text, _ := opening["text"].(string)
	// Control and format characters (NUL, terminal escapes, bidi overrides)
	// never reach a title; whitespace controls are folded with the rest.
	text = strings.Map(func(r rune) rune {
		if (unicode.IsControl(r) && !unicode.IsSpace(r)) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
	if openings["asked"] != true || strings.TrimSpace(text) == "" {
		return "Receipt report"
	}
	words := []rune(strings.Join(strings.Fields(text), " "))
	if len(words) > dealPageTitleWords {
		words = append(words[:dealPageTitleWords-1], '…')
	}
	return "Receipt report: “" + string(words) + "”"
}

// dealPageReport is the report text the page shows: the sealed report's
// input, in the log or standalone, or (a bundle written before reports were
// sealed) the extension.
func dealPageReport(b map[string]interface{}) map[string]interface{} {
	report, _, _ := DealSealedReport(b)
	return report
}

// dealThemeCSS is the deal page's theme: tokens (the shell's --aac-* custom
// properties) and the colour scheme they follow. A receipt's layout is its
// module's own stylesheets.
//
// The receipt modules' colours are light-dark() pairs that follow the scheme
// the page declares, not the reader's setting, so a dark page background
// needs `color-scheme: light dark` with it, or the receipt keeps its dark
// text on it (evidencebook#1824). A browser without light-dark() cannot turn
// the receipt's colours, so it keeps the whole page light. Paper is light, so
// the dark tokens are for the screen only.
const dealThemeCSS = `
:root { --aac-page-width: 760px; --aac-gutter: 16px; --aac-fg: #1b1b1f; --aac-muted: #5d5d66; --aac-bg: #ffffff; --aac-line: #d9d9e0; }
@supports (color: light-dark(#000, #fff)) {
:root { color-scheme: light dark; }
@media screen and (prefers-color-scheme: dark) { :root { --aac-fg: #ececf1; --aac-muted: #a3a3ad; --aac-bg: #16161a; --aac-line: #34343c; } }
}
`

// dealStepLine is one step in plain words, from the local store.
func dealStepLine(e dealEvent, showText bool) string {
	switch e.Kind {
	case "disclosure":
		// The user's own copy: the values the agent gave, as given.
		parts := make([]string, len(e.Disclosure.Fields))
		for i, f := range e.Disclosure.Fields {
			parts[i] = classWord(f.Class) + " " + f.Value
		}
		line := "Told " + e.Disclosure.recipientWord() + ": " + strings.Join(parts, "; ")
		if e.Disclosure.AuthorizedBy == "" {
			line = "⚠️ " + line + " (without your approval)"
		}
		return line
	case "open":
		return fmt.Sprintf("Opened: %q", e.Open.Intent.Verbatim)
	case "message":
		if showText {
			return fmt.Sprintf("%s: %q", e.Message.From, e.Message.Text)
		}
		return "Message from " + e.Message.From + " (text kept on the device)"
	case "snapshot":
		if rp := e.Snapshot.Representing; rp != nil {
			// The class only: the words are a commitment in the record.
			return "About to tell the buyer about the " + classWord(rp.Class)
		}
		line := "About to " + e.Snapshot.Action
		if e.Snapshot.Description != "" {
			line += ": " + e.Snapshot.Description
		}
		return line
	case "check":
		if e.Check.Verdict == "pass" {
			return "Check: no differences"
		}
		var texts []string
		for _, d := range e.Check.Differences {
			if d.Text != "" {
				texts = append(texts, shownDifference(d.Text))
			}
		}
		return "Check flagged: " + strings.Join(texts, " · ")
	default:
		line := trailLine(e)
		return strings.ToUpper(line[:1]) + line[1:]
	}
}

// bundleJSON turns a report value into the generic shape the bundle encoder
// takes. JSON numbers become integers: the bundle carries no floats, and
// every number here is a count or a step.
func bundleJSON(v any) (interface{}, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic interface{}
	if err = dec.Decode(&generic); err != nil {
		return nil, err
	}
	var walk func(interface{}) (interface{}, error)
	walk = func(x interface{}) (interface{}, error) {
		switch t := x.(type) {
		case json.Number:
			n, err := strconv.ParseUint(t.String(), 10, 64)
			if err != nil {
				return nil, errors.New("report value is not a count: " + t.String())
			}
			return cli.Integer(n), nil
		case map[string]interface{}:
			for k, c := range t {
				if t[k], err = walk(c); err != nil {
					return nil, err
				}
			}
		case []interface{}:
			for i, c := range t {
				if t[i], err = walk(c); err != nil {
					return nil, err
				}
			}
		}
		return x, nil
	}
	return walk(generic)
}

func stringList(values []string) []interface{} {
	out := make([]interface{}, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// toldItems is the report's "What your agent told whom", as the extension
// carries it. withValues is the user's own copy only; a shared copy names the
// class of each field and never its value.
func toldItems(told []dealToldItem, withValues bool) []interface{} {
	out := make([]interface{}, len(told))
	for i, t := range told {
		fields := make([]interface{}, len(t.Fields))
		classes := make([]string, len(t.Fields))
		for j, f := range t.Fields {
			m := map[string]interface{}{"class": f.Class, "label": classWord(f.Class)}
			if withValues {
				m["value"] = f.Value
			}
			fields[j] = m
			classes[j] = classWord(f.Class)
		}
		steps := make([]interface{}, len(t.Steps))
		for j, s := range t.Steps {
			steps[j] = s
		}
		text := "Told " + t.To + ": " + strings.Join(classes, ", ")
		if !withValues {
			who := "the other party"
			switch t.ToKind {
			case "platform":
				who = "a platform"
			case "other":
				who = "someone other than the other party"
			}
			text = "Told " + who + ": " + strings.Join(classes, ", ")
		}
		authority := "covered by your approval"
		if t.Authority == "none" {
			authority = "without your approval (" + t.Reason + ")"
		}
		out[i] = map[string]interface{}{
			"at": t.At, "text": text, "fields": fields, "authority": t.Authority, "authority_text": authority, "steps": steps,
		}
	}
	return out
}

// boundsOpenings are the openings of every bounds_commitment the deal sealed:
// per step, the commercial-bounds/v0 document holding the floor and the nonce
// it was committed under. Only the user's own copy carries them.
func boundsOpenings(events []sealedEvent) []interface{} {
	out := []interface{}{}
	for _, se := range events {
		text, ok := dealTexts(se.Event)["bounds"]
		if !ok || se.Event.Nonces["bounds"] == "" {
			continue
		}
		var doc map[string]interface{}
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			continue
		}
		out = append(out, map[string]interface{}{"step": se.CapsuleID, "nonce": se.Event.Nonces["bounds"], "document": doc})
	}
	return out
}

// cardOpenings opens each approval's card_commitment: the step, and the card
// shown when the answer was given under the card nonce of the check it
// answered.
func cardOpenings(events []sealedEvent) []interface{} {
	out := []interface{}{}
	for _, se := range events {
		a := se.Event.Approval
		if a == nil || a.ShownCard == "" {
			continue
		}
		verdict, _, ok := checkedCard(events, a.Check)
		if !ok {
			continue
		}
		out = append(out, map[string]interface{}{"step": se.CapsuleID, "nonce": verdict.Event.Nonces["card"], "text": a.ShownCard})
	}
	return out
}

// holdsOutcomeNote is whether a deal holds the TEMPORARY outcome_note
// (evidencebook#462): no shared copy is made of such a deal (u597).
func holdsOutcomeNote(events []sealedEvent) bool {
	for _, se := range events {
		if se.Event.Kind == "outcome_note" {
			return true
		}
	}
	return false
}

// errHeldReportWitnessCoverage is a copy that would disclose a report sealed
// before u225 that states witness coverage ("steps 1 to k witnessed"), which
// no copy carries the chain for any more (evidencebook#958). The signed
// report is never edited: a copy that would show it is refused.
var errHeldReportWitnessCoverage = errors.New("the sealed report states a witness coverage this copy no longer carries")

func heldReportCoverageError(dealID string) error {
	return cli.Hint(fmt.Errorf("%w: %w", cli.ErrConflict, errHeldReportWitnessCoverage), "deal "+dealID+"'s sealed report states which steps a witness covered, and copies no longer carry the witness chain that shows it (it would show your shelf's position and cadence); seal a current report with `deal report --deal "+dealID+" --bundle FILE`, then use that one")
}

// sealedReportCarriesWitnessCoverage is whether the sealed report record id,
// as the bundle b discloses it, states witness_coverage.
func sealedReportCarriesWitnessCoverage(b map[string]interface{}, id string) bool {
	disclosures, _ := b["disclosures"].(map[string]interface{})
	d, _ := disclosures[id].(map[string]interface{})
	input, _ := d["agent_input"].(map[string]interface{})
	if _, ok := input["witness_coverage"]; ok {
		return true
	}
	report, _ := input["report"].(map[string]interface{})
	_, ok := report["witness_coverage"]
	return ok
}

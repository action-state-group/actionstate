// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// `deal report` on an x-deal-v1 deal (evidencebook#626 B4b; PROFILE §10). A v1
// deal seals no Evidence Result: its report is a snapshot of each row's
// status the holder computes now, from what it holds, through
// xdealv1.StatusProvider.ReportSnapshot. Computing a report writes nothing,
// the store and the journal included. By default it prints the holder's own
// copy on a read session; --out also seals the report Capsule (standalone,
// appended to no book) and writes it. A shared copy (--share) is a disclose
// act: it opens the writable store, passes the share gate, is put on record
// with the digest of the exact file, and only then is written. --bundle FILE
// writes, instead of the pair, the holder's deal-book Evidence Bundle at the
// report's checkpoint with the report beside it (v1ReportBundle), built
// without writing anything to the book.

// v1ReportFlagRefusal refuses the v0 flags `deal report` takes that a v1 deal
// has no form for, each with why.
func v1ReportFlagRefusal(c *cobra.Command) error {
	f := c.Flags()
	readOnly, _ := f.GetBool("read-only")
	switch {
	case f.Changed("html") && (f.Changed("out") || f.Changed("bundle") || f.Changed("withheld")):
		return cli.InputError("--html writes your own copy's receipt page; it does not take --out, --bundle or --withheld")
	case (f.Changed("judged") || f.Changed("judged-pack")) && !(f.Changed("judged") && f.Changed("judged-pack") && f.Changed("html")):
		return cli.InputError("--judged takes --judged-pack and --html: the judged rows go on your own receipt page")
	case f.Changed("guest-run") && !f.Changed("html"):
		return cli.InputError("--guest-run says what your --html page offers; use it with --html")
	case f.Changed("witness-directory") && !f.Changed("html"):
		return cli.InputError("--witness-directory checks the witness time your --html page says; use it with --html")
	case f.Changed("html") && f.Changed("share") && f.Lookup("share").Value.String() != dealprofile.AudienceKeep:
		return cli.InputError("--html writes your own copy's receipt page; a copy for someone else goes to --bundle with --share")
	case f.Changed("email"):
		return cli.InputError("--email writes an x-deal-v0 deal's receipt email; it does not apply to an x-deal-v1 report")
	case f.Changed("from-bundle") || f.Changed("directory"):
		return cli.InputError("--from-bundle and --directory render an x-deal-v0 bundle with its countersignatures; they do not apply to an x-deal-v1 report")
	case f.Changed(includeAgentClaimsFlag) || f.Changed(includeUnauthorizedFlag):
		given := includeAgentClaimsFlag
		if f.Changed(includeUnauthorizedFlag) {
			given = includeUnauthorizedFlag
		}
		return cli.InputError("--" + given + " chooses what an x-deal-v0 adjudicator's copy carries; it does not apply to an x-deal-v1 report")
	case f.Changed("withheld") && !f.Changed("bundle"):
		return cli.InputError("--withheld writes the withheld form of your deal book's bundle, the one a countersigner is shown: use it with --bundle FILE")
	case f.Changed("withheld") && f.Changed("share") && f.Lookup("share").Value.String() != dealprofile.AudienceKeep:
		return cli.InputError("--withheld writes the bundle you ask a countersigner to sign (`countersign request`); it is not a copy for the other side or an adjudicator: drop --share")
	case f.Changed(shopAddressToldFlag) && f.Lookup("share").Value.String() != dealprofile.AudienceAudit:
		return cli.InputError("--" + shopAddressToldFlag + " goes with --share audit: only that copy shows its reader the shop's address")
	case f.Changed("out") && f.Changed("bundle"):
		return cli.InputError("--out writes the sealed report and --bundle the Evidence Bundle that carries it: choose one")
	case readOnly && (f.Changed("out") || f.Changed("bundle") || f.Changed("html") || f.Changed("share") || f.Changed("to")):
		return cli.InputError("--read-only writes nothing: it takes no --out, --bundle, --html, --share or --to")
	}
	for _, name := range []string{"out", "bundle", "html"} {
		if v, _ := f.GetString(name); f.Changed(name) && strings.TrimSpace(v) == "" {
			return cli.InputError("--" + name + " names the file to write; it cannot be empty")
		}
	}
	share, _ := f.GetString("share")
	to, _ := f.GetString("to")
	switch share {
	case dealprofile.AudienceKeep:
		if strings.TrimSpace(to) != "" {
			return cli.InputError("--to names who a shared copy is for; use it with --share counterparty, adjudicator or audit")
		}
	case dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator, dealprofile.AudienceAudit:
		out, _ := f.GetString("out")
		bundle, _ := f.GetString("bundle")
		if strings.TrimSpace(out)+strings.TrimSpace(bundle) == "" || strings.TrimSpace(to) == "" {
			return cli.InputError("--share writes a copy for someone else: it needs --out FILE or --bundle FILE, and --to (who it is for; for an adjudicator, the referee's name)")
		}
	default:
		return cli.InputError("--share must be keep, counterparty, adjudicator or audit")
	}
	return nil
}

// v1DealOfFlag says whether the --deal of c is an x-deal-v1 deal this profile
// holds, read without writing anything.
func v1DealOfFlag(c *cobra.Command) (bool, error) {
	dealID, _ := c.Flags().GetString("deal")
	if !dealIDPattern.MatchString(dealID) {
		return false, nil
	}
	p, err := cli.Selected(c)
	if err != nil {
		return false, err
	}
	s, err := openDealReadFor(c.Context(), p, dealID)
	if errors.Is(err, cli.ErrInput) {
		// No store, or one that is not on its shelf yet: the x-deal-v0
		// path says so the same way.
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer s.close()
	return s.isV1Deal(c.Context(), dealID)
}

// v1JudgedSection is the judged section --judged asks for on this page's
// bundle, nil without the flag.
func v1JudgedSection(c *cobra.Command, bundle []byte) (map[string]interface{}, error) {
	if !c.Flags().Changed("judged") {
		return nil, nil
	}
	judged, _ := c.Flags().GetString("judged")
	result, err := cli.ReadInput(judged)
	if err != nil {
		return nil, err
	}
	path, _ := c.Flags().GetString("judged-pack")
	pack, err := cli.ReadInput(path)
	if err != nil {
		return nil, err
	}
	b, err := cli.DecodeBundleJSON(bundle)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return judgedSection(m, result, pack)
}

// runV1Report is `deal report` on an x-deal-v1 deal.
func runV1Report(c *cobra.Command) error {
	return overOwnCheckpoint(c, writeV1Report)
}

// writeV1Report is runV1Report; cp is what it may do about a book past its
// checkpoint, or has done (overOwnCheckpoint).
func writeV1Report(c *cobra.Command, cp checkpointing) (err error) {
	if err := v1ReportFlagRefusal(c); err != nil {
		return err
	}
	dealID, _ := c.Flags().GetString("deal")
	out, _ := c.Flags().GetString("out")
	asBundle, asPage := false, false
	if b, _ := c.Flags().GetString("bundle"); b != "" {
		out, asBundle = b, true
	}
	// --html writes your own copy's receipt page: the bundle --bundle writes,
	// drawn by capsule-viewer with this binary's own verify report beside it
	// (v1ReportPage).
	if h, _ := c.Flags().GetString("html"); h != "" {
		out, asBundle, asPage = h, true, true
	}
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	share, _ := c.Flags().GetString("share")
	to, _ := c.Flags().GetString("to")
	to = strings.TrimSpace(to)
	if share == dealprofile.AudienceAdjudicator {
		// The referee is sealed and recorded spelled one way.
		to = dealprofile.NormalizeReferee(to)
	}
	// A file already at --out is refused before anything is sealed or
	// recorded: a shared copy put on record is never left without its file.
	if out != "" {
		if _, err := os.Lstat(out); err == nil {
			return cli.InputError(out + " exists: --out names a new file")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	shared := share != dealprofile.AudienceKeep
	ctx := c.Context()
	// A shared copy is a disclose act, put on record before the file is
	// written, so it needs the writable store; your own copy reads only.
	open := openDealReadFor
	if shared {
		open = openDealFor
	}
	s, err := open(ctx, p, dealID)
	if err != nil {
		return err
	}
	// From here the profile is the store's that holds the deal: its keys sign.
	p = s.p
	defer func() { err = errors.Join(err, s.close()) }()
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return err
	}
	if d == nil {
		return cli.InputError("unknown deal: " + dealID)
	}
	if d.OwnAgreementID == "" {
		return cli.InputError("deal " + dealID + " has no agreement of yours recorded yet, so no report: your deal book opens at your agreement (`deal agree`)")
	}
	// A deal held for good is still read, and the reader is told which record.
	if line := s.sentMismatch(ctx, dealID); line != "" {
		if shared {
			line += copyIsSilent
		}
		fmt.Fprintln(c.ErrOrStderr(), line)
	}
	// An adjudicator's copy goes only to a deal that chose one: the
	// agreement names its adjudicator by key, and the record carries that key
	// beside the referee's name.
	adjKey := ""
	if share == dealprofile.AudienceAdjudicator {
		book, err := s.ownBookV1(ctx, d)
		if err != nil {
			return err
		}
		var ag *xdealv1.AgreeBody
		ok := len(book) > 0
		if ok {
			ag, ok = agreeOf(book[0])
		}
		if !ok || ag.Kind != xdealv1.KindAgreement {
			return cli.InputError("the first record of your deal book is not your agreement")
		}
		if ag.Adjudicator.IsNull() || !ag.Adjudicator.Present {
			return cli.InputError("the agreement of deal " + dealID + " names no adjudicator, so no adjudicator's copy: use --share counterparty or your own copy")
		}
		adjKey = ag.Adjudicator.V.KeyID
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	at := cli.Clock().UTC().Truncate(time.Second)
	prov := &xdealv1.StatusProvider{Shelf: s.shelf, OfferPair: s.sentOfferPair}
	rc := xdealv1.ReportCopy{Audience: share, Nonce: hex.EncodeToString(nonce), AsOf: at.Format("2006-01-02T15:04:05Z")}
	if share == dealprofile.AudienceAdjudicator {
		rc.Referee = to
	}
	if err := s.sayNoRules(ctx, d, &rc); err != nil {
		return err
	}
	snap, err := prov.ReportSnapshot(ctx, d.OwnLogID, rc)
	if err != nil {
		if cp == mayCheckpoint && notCheckpointed(err) {
			return s.ownCheckpointFor(d.OwnLogID)
		}
		failed := v1ReportError(dealID, p, err)
		if notCheckpointed(err) {
			// The generic line for an input error ("something in the request
			// was not right") would hide that this is a wait
			// (evidencebook#1491): the report says what it waits for itself.
			if err := cli.Output(c, cli.Speak(map[string]any{"deal_id": dealID, "error": cli.SafeError(failed)}, p, func(w cli.Wording) cli.Narration {
				return cli.Narration{Voice: cli.VoiceError, Hold: true, Say: w.Line(notCheckpointedSay(p), nil)}
			})); err != nil {
				return errors.Join(failed, err)
			}
		}
		// Only a report that writes no file may be marked for a rerun: with a
		// file, the rerun signs with the holder's key, and a shared copy is
		// also put on record (evidencebook#2793; Sherlock).
		if notCheckpointed(err) && out == "" && !shared {
			return cli.HintActions(errReportNotYet{}, cli.SafeError(failed), "deal report")
		}
		return failed
	}
	if err := s.reportIndependence(ctx, c, d, &snap.Report); err != nil {
		return err
	}
	// Until the person's signature has a carrier (agent-action-capsule#627,
	// evidencebook#729), no v1 act carries one, so every act is one PROFILE
	// §8 says must not be relied on: the report says so beside settled.
	result := map[string]any{"deal_id": dealID, "report": snap.Report, "settled_note": personSignatureNote}
	if rc.Text != nil {
		result["selling_rules"], result["selling_rules_note"] = noRulesRun, noRulesSaid
	}
	var directory []byte
	if path, _ := c.Flags().GetString("witness-directory"); path != "" {
		if directory, err = os.ReadFile(path); err != nil {
			return cli.InputError("cannot read --witness-directory " + path)
		}
		if _, err = witness.ParseDirectory(directory); err != nil {
			return cli.InputError("--witness-directory " + path + " is not a witness directory: " + err.Error())
		}
	}
	witnessed, made := s.v1BookWitnessed(ctx, d, snap.Report.DealCheckpoint, directory), cp == checkpointMade
	if result["witnessed"] = witnessed; made {
		result["checkpoint_made"] = true
	}
	if witnessed.Status != "verified" {
		result = speakFor(c, result, witnessed.said(made))
	}
	// The deal terms pack the signed offer names, read from the rows both
	// sides signed and shown beside the report, never in the sealed payload
	// (evidencebook#1727). A pack file you pass only checks it. An
	// adjudicator's copy withholds the rows, so it shows none. A pack name the
	// report cannot read never stops the report: the pack is left out and the
	// report says so, and only a pack file you pass is refused.
	var termsPack *xdealv1.TermsPack
	var termsPackUnreadable string
	if share != dealprofile.AudienceAdjudicator {
		// The offer the agreement cites, as the report reads it: after a
		// counter-offer, another than the one the deal opened with. Looked up
		// here, not read from snap.Book: a copy may carry no offer.
		digest := d.OfferDigest
		book, err := s.ownBookV1(ctx, d)
		if err != nil {
			return err
		}
		if len(book) > 0 {
			if ag, ok := agreeOf(book[0]); ok {
				digest = ag.Offer.Digest
			}
		}
		offer, err := s.offerByDigest(ctx, digest)
		if err != nil {
			return err
		}
		// What was bought, in the words of the offer's author, as deal list
		// reads it (actionstate#3724): never a checked fact, and beside the
		// report, not in the sealed payload.
		result["asked"] = ""
		if offer != nil {
			if of, ok := proposeOf(offer.Record); ok {
				termsPack, termsPackUnreadable = xdealv1.TermsPackForReport(of.TermsRows.Rows)
				if item := strings.TrimSpace(of.Terms.Item); item != "" {
					result["asked"], result["asked_by"] = item, of.Role
				}
			}
		}
	}
	if c.Flags().Changed("terms-pack") {
		termsPackFile, _ := c.Flags().GetString("terms-pack")
		if share == dealprofile.AudienceAdjudicator {
			return cli.InputError("--terms-pack checks the pack the offer's rows name, and an adjudicator's copy withholds the rows")
		}
		if termsPackFile == "" {
			return cli.InputError("--terms-pack names a deal pack's compiled.json; it cannot be empty")
		}
		if termsPackUnreadable != "" {
			return cli.InputError("--terms-pack: " + termsPackUnreadable)
		}
		raw, err := os.ReadFile(termsPackFile)
		if err != nil {
			return cli.InputError("--terms-pack: " + err.Error())
		}
		if err := termsPack.CheckCompiled(raw); err != nil {
			return cli.InputError("--terms-pack " + termsPackFile + ": " + err.Error())
		}
	}
	if termsPack != nil {
		result["terms_pack"] = termsPack
	}
	if termsPackUnreadable != "" {
		result["terms_pack_note"] = termsPackUnreadable
	}
	// The countersign stamp from the stored countersignatures, beside the
	// report and never in the sealed payload (evidencebook#865).
	countersign, err := s.v1StoredCountersign(ctx, d)
	if err != nil {
		return err
	}
	result["countersign"] = countersign
	// What the person chose on a check, in the labels the host showed, is
	// said in the holder's own copy only: no shared copy (counterparty,
	// adjudicator or audit) carries it (Sherlock2, evidencebook#1590).
	var youChose []string
	youSaidNo := false
	var heldOrders []v1HeldOrder
	var keptDocuments []v1KeptDocument
	var codeChecks *v1CodeChecks
	var paidNotes []string
	var papers []v1Paper
	var pageLines []string // the papers' lines on the page
	if share == dealprofile.AudienceKeep {
		events, err := s.v1StoredEventsReadable(ctx, dealID)
		if err != nil {
			return err
		}
		youSaidNo = v1YouSaidNo(events)
		if youChose = v1YouChose(events, youSaidNo); len(youChose) > 0 {
			result["you_chose"] = youChose
		}
		if youSaidNo {
			result["you_said_no"] = true
		}
		// The shop's confirmation beside what was agreed, on your own copy
		// alone, never in the sealed payload (actionstate#3826).
		if withheld, _ := c.Flags().GetBool("withheld"); !withheld && agreementRole(snap.Book.Agreement) != xdealv1.RoleSeller {
			said := v1ConfirmationOf(s.withAgreedTotal(ctx, dealID, events)).withShopWords(events)
			said.Lines = append(slices.Clone(said.Lines), shopSignatureLines(events)...)
			result["confirmation"] = said
		}
		// What held each order and what the person answered, for the holder's
		// own copy alone (evidencebook#2107). The withheld form is the one a
		// countersigner is shown, so it carries none.
		if withheld, _ := c.Flags().GetBool("withheld"); !withheld {
			w, _ := cli.ActiveWording(p)
			if heldOrders, err = v1HeldOrders(w, events); err != nil {
				return err
			}
			if len(heldOrders) > 0 {
				result["held_orders"] = heldOrders
			}
			// The documents the holder kept on the deal, with their bytes, for
			// the holder's own copy alone (actionstate#4573). Not in this
			// command's output: it would print every document's bytes.
			if keptDocuments, err = s.v1KeptDocuments(ctx, dealID, events, time.Now()); err != nil {
				return err
			}
			// Which account the agent says it paid, where the check named
			// none (actionstate#4301).
			if paidNotes, err = s.v1PaidNotes(ctx, w, dealID, events); err != nil {
				return err
			}
			if len(paidNotes) > 0 {
				result["paid_account_notes"] = paidNotes
			}
			if papers, err = s.v1Papers(ctx, w, d, agreementRole(snap.Book.Agreement), events); err != nil {
				return err
			}
			result["papers"], pageLines = papers, paperLines(w, papers)
			checks := v1CodeChecksOf(events, snap.Report.Settled)
			codeChecks = &checks
		}
		// The point 6 sentence of a retail admission with no card
		// (retail-rules-pack.md section 7), derived from the admission
		// event, beside the report and never in the sealed payload.
		w, _ := cli.ActiveWording(p)
		if line := admittedNoCard(w, admittingEvent(events)); line != "" {
			result["admitted_note"] = line
		}
	}
	// A retail admission that rests on a yes in chat says so in this command's output, beside the
	// report and never in the sealed payload: your own report says the agent recorded your yes, a report
	// made for someone else says the buyer's agent did, and neither says anyone signed. The file written
	// for someone else (--bundle, --out) does not carry it; your own page does (approvalNotes). The
	// person's words are in neither.
	var approvalNotes []string
	if line, _ := result["admitted_note"].(string); line != "" {
		approvalNotes = append(approvalNotes, line)
	}
	if line := s.chatYesApprovalNote(ctx, dealID, share == dealprofile.AudienceKeep); line != "" {
		result["rules_approval_note"] = line
		approvalNotes = append(approvalNotes, line)
	}
	if said, ok := result["confirmation"].(v1ConfirmationSection); ok {
		approvalNotes = append(approvalNotes, said.Lines...)
	}
	approvalNotes = append(approvalNotes, pageLines...)
	// What the buyer sent about the person's approval, on the seller's own
	// page only (#4283). It stays beside the signed report.
	if share == dealprofile.AudienceKeep && agreementRole(snap.Book.Agreement) == xdealv1.RoleSeller {
		lines, err := s.approvalNoticeLines(ctx, d, snap.Payments)
		if err != nil {
			return err
		}
		approvalNotes = append(approvalNotes, lines...)
	}
	if share == dealprofile.AudienceKeep && agreementRole(snap.Book.Agreement) == xdealv1.RoleBuyer {
		lines, err := s.preparedNoticeLines(ctx, d)
		if err != nil {
			return err
		}
		approvalNotes = append(approvalNotes, lines...)
	}
	// The payment rows' notes sit beside the report, keyed by row id, so the
	// printed report stays the payload that is sealed (evidencebook#771).
	var ids []string
	for _, r := range snap.Report.Rows {
		if _, ok := snap.Payments[r.ID]; ok || snap.PaymentsNotRun[r.ID] != "" {
			ids = append(ids, r.ID)
		}
	}
	notes, err := s.v1PaymentRowNotes(ctx, d, ids, snap.Payments)
	if err != nil {
		return err
	}
	notes = v1RowStateNotes(notes, snap.Report.Rows, snap.Report.RestsOn.Counterparty != nil, snap.Payments, snap.PaymentsNotRun)
	if agreementRole(snap.Book.Agreement) == xdealv1.RoleSeller {
		sellerRowNotes(notes)
	}
	if row, note, err := s.settledRowNote(ctx, d, snap); err != nil {
		return err
	} else if note != "" {
		notes[row] = append(notes[row], note)
	}
	if len(notes) > 0 {
		result["row_notes"] = notes
	}
	if withheld, _ := c.Flags().GetBool("withheld"); withheld {
		return s.writeV1Withheld(c, dealID, d, snap, out, result)
	}
	if out != "" {
		pair, digest, err := s.sealV1Report(p, snap.Report, at)
		if err != nil {
			return err
		}
		// A report a reader cannot verify is never written: it is signed by
		// the key that signed the deal's agreement, or refused.
		// The file's exact bytes: what the gate reads, the record digests and
		// the file holds.
		file := append(append([]byte{}, pair...), '\n')
		if _, err := xdealv1.VerifyReport(pair, snap.Book.Agreement); err != nil {
			return cli.InputError("the report sealed with this profile's signing key does not verify against your agreement (" + err.Error() + "): the key that signed the agreement must sign the report; run it with the profile you agreed with (--profile)")
		}
		kind := "report"
		if asBundle {
			// The holder's own copy carries the other party's half when the
			// shelf holds it (evidencebook#850): what the History card
			// reads for "stamped by both", checked from the copy alone.
			var half []byte
			if share == dealprofile.AudienceKeep {
				if cp := snap.Report.RestsOn.Counterparty; cp != nil {
					if half, err = xdealv1.HeldCounterpartyHalfLog(ctx, s.shelf, snap.Book.Agreement, cp.LogID); err != nil {
						return err
					}
				}
			}
			// Your own page shows your order checks (actionstate#3185);
			// every other copy says they are not in it.
			ownPage := asPage && share == dealprofile.AudienceKeep
			bundle, err := s.v1ReportBundle(ctx, d.OwnLogID, snap, pair, digest, half, codeChecks, ownPage, keptDocuments, heldOrders...)
			if err != nil {
				return err
			}
			file, kind = append(bundle, '\n'), "bundle"
			if asPage {
				proof, dirPath, cleanupWitness, err := s.v1PageWitness(ctx, c, d, bundle)
				if err != nil {
					return err
				}
				defer cleanupWitness()
				// Only your own copy carries the countersigned copy: it holds
				// your book's place, checkpoint and payment legs, which no
				// shared copy shows (--html refuses --share today).
				var countersigned *v1PageCountersignedCopy
				notes := approvalNotes
				if share == dealprofile.AudienceKeep {
					countersigned = v1CountersignedCopy(countersign)
				}
				guestRun, _ := c.Flags().GetBool("guest-run")
				var pageOrderChecks *orderChecks
				if ownPage {
					notes = append(slices.Clone(notes), paidNotes...)
					// A signed offer cannot be cut, so your own page says what
					// its file holds (actionstate#3827). Read from the file
					// itself: no step of yours need be on record.
					if carriesFullAccount(bundle) {
						w, _ := cli.ActiveWording(s.p)
						notes = append(slices.Clone(notes), w.Line("report.account_in_file", nil))
					}
					if pageOrderChecks, err = s.orderChecksOf(ctx, dealID); err != nil {
						return err
					}
				}
				judged, err := v1JudgedSection(c, bundle)
				if err != nil {
					return err
				}
				page, err := v1ReportPageJudged(withPageKeys(ctx, s.p.TrustedCOSEKeys), judged, pageOrderChecks, bundle, dealVerifyCommand(out), proof, dirPath, countersigned, guestRun, share == dealprofile.AudienceKeep, youChose, youSaidNo, notes)
				if err != nil {
					return err
				}
				file, kind = page, "page"
			}
		}
		var record func() error
		if shared {
			// The exact bytes are checked to contain none of the deal's own
			// plain values (the person's words, the bounds, the
			// counterparty's details, kept only on this device), then put on
			// record, and only then written.
			events, err := s.v1Events(ctx, dealID)
			if err != nil {
				return err
			}
			// A leg's payment reference (and a merchant order's origin)
			// travels whole with the leg, so the gate scans the copy with
			// them blanked by structure (evidencebook#771); the file
			// written is the copy as it is. An audit copy is gated the same
			// way: a signed settle record cannot be cut, and the reference
			// is a rail reference, not a personal detail (evidencebook#1120).
			// The deal's own id is taken out as for a v0 deal: a v1 deal may
			// have no journey event to carry it (evidencebook#787).
			gated, address := file, ""
			switch share {
			case dealprofile.AudienceCounterparty:
				gated = v1WithoutShopTerms(v1WithoutOwnURL(v1WithoutAgreedPlace(file, snap.Book), snap.Book, onlyDomain(events)), snap.Book, events)
			case dealprofile.AudienceAudit:
				// The person may tell this reader where they bought: any
				// refund page the copy shows is asked about below (#4369).
				// Neither it nor the refund sentences may hold anything of
				// the person's; the shop's own address and values there are
				// then read past. An @ in the address could be anybody's
				// email address.
				var terms string
				address, terms = v1ShownRefunds(file)
				if strings.Contains(unescapedWhole(address), "@") || address+terms != "" && auditHoldsOwn(events, address, terms) {
					return cli.InputError(auditRefusal + ": the refund page's address or the refund sentences in the agreed offer")
				}
				gated = v1WithoutShopTerms(v1WithoutOwnURL(file, snap.Book, onlyDomain(events)), snap.Book, events)
			}
			if err := v1GateScrubbed(gated, events, share, v1OwnIDs(dealID, snap.Book)...); err != nil {
				if share == dealprofile.AudienceAudit && isPrivateValueRefusal(err) {
					// A signed record cannot be cut: when one the copy must
					// carry holds a personal detail, no audit copy of this
					// deal can be written, and the holder is told so.
					// The conditions the gate blamed, as it names them.
					_, names, _ := strings.Cut(err.Error(), "would carry a private value")
					if cause := s.auditPlaceCause(ctx, file, gated, dealID, snap.Book, events); cause != "" {
						names = cause
					}
					return cli.InputError(auditRefusal + names)
				}
				return err
			}
			switch share {
			case dealprofile.AudienceCounterparty:
			case dealprofile.AudienceAudit:
				if err := v1GateAuditTracking(c, file); err != nil {
					return err
				}
				if err := s.shopAddressTold(c, dealID, to, address); err != nil {
					return err
				}
				if address != "" {
					result["shop_address"] = address
				}
			default:
				if err := v1GateTracking(c, file); err != nil {
					return err
				}
			}
			record = func() error {
				rec, err := s.recordV1Share(ctx, p, dealID, kind, share, to, adjKey, file, snap.Book)
				if err != nil {
					return err
				}
				result["share"] = withItemNameNotice(rec, v1CopyNamesItem(file), share)
				return nil
			}
		}
		if share == dealprofile.AudienceAdjudicator {
			if err := s.refereeAccount(c, dealID, adjKey, file); err != nil {
				return err
			}
		}
		// Read before anything is staged beside the file.
		if share != "" && share != dealprofile.AudienceKeep {
			if err := s.refuseAccounts(ctx, []string{dealID}, file); err != nil {
				return err
			}
		}
		write := func() error { return writeNewFile(out, file) }
		if record != nil {
			write = func() error { return writeNewFileAfter(out, file, record) }
		}
		if err := write(); err != nil {
			return err
		}
		result["sealed_report"], result["file"] = digest, out
		switch {
		case asPage:
			result["html"] = out
		case asBundle:
			result["bundle"] = out
		}
	}
	// Your own bundle file holds the documents you kept, whole: it says so
	// where it is written, with the most one file holds (actionstate#4573),
	// and only when a document is in it with its bytes. Your own page is not
	// given them, so it does not say it.
	ownBundle := out != "" && asBundle && !asPage && share == dealprofile.AudienceKeep
	keptSaid := ownBundle && slices.ContainsFunc(keptDocuments, func(d v1KeptDocument) bool { return d.Content != "" })
	overTotal := ownBundle && slices.ContainsFunc(keptDocuments, func(d v1KeptDocument) bool { return d.overTotal })
	notCounted := false
	if slices.ContainsFunc(snap.Report.Rows, func(r xdealv1.ReportRow) bool { return r.Ruling != nil }) {
		if notCounted, err = s.rulingNotCounted(ctx, dealID); err != nil {
			return err
		}
	}
	if keptSaid || overTotal || notCounted {
		// What the report already says (the witness line) stays first, in
		// its own voice: these lines are added to it, never put in its place.
		prior, _ := result["say"].(string)
		voice, hasVoice := result["voice"]
		cli.Speak(result, s.p, func(w cli.Wording) cli.Narration {
			said := []string{prior}
			limit := cli.V{"limit": keptBytesText(maxKeptDocumentBytes)}
			if keptSaid {
				said = append(said, w.Line("say.report.kept_documents", limit))
			}
			if overTotal {
				said = append(said, w.Line("say.report.kept_documents.over", limit))
			}
			if notCounted {
				said = append(said, w.Line("say.ruling_not_counted", nil))
			}
			return line(said...)
		})
		if hasVoice {
			result["voice"] = voice
		}
	}
	return cli.Output(c, result)
}

// v1StoredEventsReadable is v1StoredEvents without its refusal of a step
// written without this command line's local form: such a step has no
// approval to say, and the report rests on the signed book, not on it.
func (s *dealSession) v1StoredEventsReadable(ctx context.Context, dealID string) ([]sealedEvent, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	steps, err := st.StoredSteps(ctx, dealID)
	if err != nil {
		return nil, libErr(err)
	}
	readable := steps[:0:0]
	for _, step := range steps {
		if string(step.Local) != "null" {
			readable = append(readable, step)
		}
	}
	return v1EventsOf(dealID, readable)
}

// personsNo is an approval that is the person's own no: they chose to hold.
func personsNo(a *dealApproval) bool { return a.Choice == "hold" && a.Approver == "user" }

// v1YouSaidNo is whether the person's latest answer is a no (choice hold, approver the person) and
// nothing is sealed: no act, so no payment. A later yes ends it. Said in the holder's own copy only.
func v1YouSaidNo(events []sealedEvent) bool {
	no := false
	for _, se := range events {
		switch a := se.Event.Approval; {
		case se.Event.Kind == "act":
			return false
		case se.Event.Kind == "approval" && a != nil && a.Approver == "user" && a.Reason == "":
			no = personsNo(a)
		}
	}
	return no
}

// v1YouChose is the line for each answer the person gave on a check, "you
// chose <label>", in the label the host showed for the option (the approval's
// shown_options), else the check's own label for that option: the x-deal-v1 report's
// counterpart of the x-deal-v0 report's line (buildDealReport). An answer a
// standing intent or the agent's own card gave, and one that was not applied,
// is not the person's choice and has no line.
func v1YouChose(events []sealedEvent, youSaidNo bool) []string {
	var lines []string
	for i, se := range events {
		a := se.Event.Approval
		if se.Event.Kind != "approval" || a == nil || a.Reason != "" || a.Approver == "standing_intent" || a.Approver == "agent_card" {
			continue
		}
		// One card answered once is one line, though two checks record it.
		if secondHalfRecord(events[:i], a.Check) {
			continue
		}
		if youSaidNo && personsNo(a) {
			// The page says "You said no" in its place.
			continue
		}
		label := a.ShownOptions[a.Choice]
		if label == "" {
			// No label the host showed: nothing is said (a label read from the check's own options may
			// never have been on the person's screen, and an id is nothing a person saw).
			continue
		}
		lines = append(lines, "you chose "+label)
	}
	return lines
}

// v1PaidNotes says, for each settled payment whose check named no account,
// which one the agent says it paid. A payment with no answer on record says
// that: the line comes from the missing answer, so no path that closed a send
// without asking leaves the page silent.
func (s *dealSession) v1PaidNotes(ctx context.Context, w cli.Wording, dealID string, events []sealedEvent) ([]string, error) {
	// Opened only where a payment check named no account: a report of any
	// other deal reads nothing more than before.
	var st *dealapi.Store
	var lines []string
	for i, se := range events {
		if se.Event.Snapshot == nil || se.Event.Snapshot.Action != "pay" {
			continue
		}
		state, err := foldDeal(events[:i])
		if err != nil {
			return nil, err
		}
		state.holdAccountAsIn(*se.Event.Snapshot)
		if !accountNotCompared(state, *se.Event.Snapshot) {
			continue
		}
		if st == nil {
			if st, err = s.v1Store(ctx); err != nil {
				return nil, err
			}
		}
		send, err := st.SendOf(ctx, dealID, se.Digest)
		if err != nil {
			return nil, libErr(err)
		}
		if send == nil || send.Leg == "" {
			continue
		}
		j := slices.IndexFunc(events, func(e sealedEvent) bool { return e.Event.N == send.N })
		if j < 0 || events[j].Event.Act == nil || events[j].Event.Act.AmountMinor == nil {
			// A failed payment counts no amount: nothing was paid.
			continue
		}
		// A line on record is always shown. Without one, the agent was asked
		// only where the agreed value has an ending to compare with: an
		// ending, or what fingerprintAccount makes one of. Read without the
		// deal's account key: a report makes none.
		line := events[j].Event.Act.Description
		if line == "" {
			agreed := state.agreed.Conditions[bankAccountCondition]
			if !isEnding(agreed) && !accountFingerprint.MatchString(agreed) && numbersIn(agreed) < accountMinDigits {
				continue
			}
			line = paidAccount{kind: paidNotSaid}.say(w)
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// personSignatureNote is the report's fixed interim line beside settled
// (Sherlock2, evidencebook#727): no act carries the person's own signature
// until its format exists. evidencebook#729 replaces it with the check per act.
const personSignatureNote = "No act on this deal carries the person's own signature yet (the format is still being defined: agent-action-capsule#627). \"Settled\" here is computed from the agent's records, which the person has not signed."

// shopSignedNothingNote is what a row says where the offer names no key of the shop's (Sherlock,
// Muse 3adf6971; the words of actionstate#3531): it is the person's own record, never a claim the shop left uncontested.
const shopSignedNothingNote = "Only you have said how this went. No signed records from the shop are part of this purchase, so no answer from it will appear here."

// buyerSignedNothingNote is that note on the seller's side, where the other side is
// the buyer (actionstate#3411; Sherlock's words).
const buyerSignedNothingNote = "Only you have said how this went. No signed records from the buyer are part of this sale, so no answer from them will appear here."

// agreementRole is the holder's side as their agreement record states it.
func agreementRole(agreement json.RawMessage) string {
	var rec struct {
		Payload struct {
			Body struct {
				Role string `json:"role"`
			} `json:"body"`
		} `json:"payload"`
	}
	_ = json.Unmarshal(agreement, &rec)
	return rec.Payload.Body.Role
}

// sellerRowNotes gives a seller's row notes the seller's words.
func sellerRowNotes(notes map[string][]string) {
	for _, row := range notes {
		for i, note := range row {
			if note == shopSignedNothingNote {
				row[i] = buyerSignedNothingNote
			}
		}
	}
}

// v1RowStateNotes adds to notes, for each row the report leaves open or
// unchecked, why: a waiting row (evidencebook#1491) and a payment check that
// did not run. The notes sit beside the report, whose values do not change.
// shopSigned is whether the report rests on a book of the other side. Where the shop
// signed nothing the row is the person's own record, and its window end is no
// dispute deadline: no one is there to dispute it (Sherlock, Muse 4009dd0a).
func v1RowStateNotes(notes map[string][]string, rows []xdealv1.ReportRow, shopSigned bool, payments map[string]xdealv1.PaymentResult, notRun map[string]string) map[string][]string {
	if notes == nil {
		notes = map[string][]string{}
	}
	for _, r := range rows {
		var add []string
		if !shopSigned && (r.Status == rowstatus.AgreedSoFar || r.Status == rowstatus.Waiting) {
			add = append(add, shopSignedNothingNote)
		} else if r.Status == rowstatus.AgreedSoFar {
			add = append(add, "agreed by both sides so far; the dispute window ends "+readInstant(r.WindowEnd))
		}
		if shopSigned && r.Status == rowstatus.Waiting {
			add = append(add, "waiting: only one side has said how this went; it counts as uncontested if the other side says nothing by "+readInstant(r.WindowEnd))
		}
		if r.Check == xdealv1.CheckNotRun {
			if why := v1NotRunNotes[notRun[r.ID]]; why != "" {
				add = append(add, why)
			} else {
				switch payments[r.ID].Reason {
				case xdealv1.ReasonNotAgreed:
					add = append(add, "the payment check did not run: it needs both sides' records of the payment, and this report has at most one side's")
				case xdealv1.ReasonSeveralPayments:
					add = append(add, "the payment check did not run: it does not yet handle terms with more than one payment row")
				case xdealv1.ReasonUnjoined:
					add = append(add, "the payment check did not run: the two sides' records of the payment cannot be matched to each other")
				case xdealv1.ReasonPending:
					add = append(add, "the payment check did not run: the payment is still recorded as pending")
				}
			}
		}
		if len(add) > 0 {
			notes[r.ID] = append(notes[r.ID], add...)
		}
	}
	return notes
}

// notCheckpointed reports whether a report failed only because the book has
// records after its last checkpoint.
func notCheckpointed(err error) bool {
	return strings.Contains(err.Error(), "has no checkpoint at its size")
}

// checkpointInterval is how often the profile's cadence checkpoints, as say
// words it.
func checkpointInterval(p cli.Profile, say func(time.Duration) string) string {
	every := 5 * time.Minute
	if cfg, err := dealCadenceOf(p); err == nil {
		every = cfg.Interval
	}
	return say(every)
}

// spokenInterval is a cadence interval said aloud: whole minutes in words.
func spokenInterval(d time.Duration) string {
	if d > 0 && d%time.Minute == 0 {
		if d == time.Minute {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", d/time.Minute)
	}
	return ShortDuration(d)
}

// notCheckpointedSay is the wording id a waiting report is said with: a host
// member's checkpoint is sent by its host.
func notCheckpointedSay(p cli.Profile) string {
	if hostDir, err := joinedHost(p); err == nil && hostDir != "" {
		return "say.report.not_checkpointed_host"
	}
	return "say.report.not_checkpointed"
}

// v1ReportError says in plain words why a report could not be computed.
// errReportNotYet is the pending class of a report that waits only for the
// next checkpoint: exit 4, and the same command can succeed later.
type errReportNotYet struct{}

func (errReportNotYet) Error() string        { return "the report is waiting for the next checkpoint" }
func (errReportNotYet) Is(target error) bool { return target == cli.ErrPending }

func v1ReportError(dealID string, p cli.Profile, err error) error {
	msg := err.Error()
	switch {
	case notCheckpointed(err):
		sent := "If a witness is set up and no schedule is running, it is also sent hashes, a size and the time, never the records."
		if hostDir, err := joinedHost(p); err == nil && hostDir != "" {
			sent = "Your host is asked to send hashes, a size and the time to its witness now, never the records."
		}
		return cli.InputError("Your deal book of " + dealID + " has records after its last checkpoint, and a report rests on a checkpoint. Run `capsulectl --profile " + p.Name + " deal tick --unless-scheduled`, then the same command again. This works without a network. " + sent + " An agent asks its person before it runs this.")
	case strings.Contains(msg, "after as_of"):
		return cli.InputError("a record of deal " + dealID + " is timed after now, so no report can be computed: this computer's clock or the time the other side's witness gave is off")
	}
	return err
}

// sealV1Report seals the report as PROFILE §10 gives it: v0's report Capsule
// (capsulectl-deal-report, payload deal_report) with profile x-deal-v1,
// standalone, signed by the profile's key, the key that signed the deal's
// first record (VerifyReport). It stores nothing and returns the pair and
// its Capsule id.
func (s *dealSession) sealV1Report(p cli.Profile, r xdealv1.Report, at time.Time) ([]byte, string, error) {
	// An ML-DSA store signs the report with its record key alone.
	if s.identity == nil {
		if key, err := s.signingKey(); err != nil || key == nil {
			return nil, "", cli.InputError("--out seals the report with your profile's signing key, and this profile has none")
		}
	}
	payload, err := xdealv1.ReportPayload(r)
	if err != nil {
		return nil, "", err
	}
	capsule, err := dealprofile.ReportCapsule(s.operator(), "capsulectl-deal", at)
	if err != nil {
		return nil, "", err
	}
	// The report is signed with the key that signed the deal's first record,
	// the store's record key; an ML-DSA pair carries that key.
	identity, err := s.recordSigningIdentity()
	if err != nil {
		return nil, "", err
	}
	record, err := cli.SealWith(cli.Request{Version: "capsule-seal-request/v1", Capsule: capsule, Payload: payload}, identity)
	if err != nil {
		return nil, "", err
	}
	pair, err := xdealv1.ReportPair(record.Capsule, record.ProducerEnvelope, payload, xdealv1.SignerKeys(s.shelf)...)
	if err != nil {
		return nil, "", err
	}
	return pair, record.CapsuleID, nil
}

// writeNewFile writes data, exactly, to a file that must not exist yet.
func writeNewFile(path string, data []byte) error {
	if _, err := os.Lstat(path); err == nil {
		return cli.InputError(path + " exists: --out names a new file")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return cli.AtomicFile(path, data, false)
}

// writeNewFileAfter writes data, exactly, to a file that must not exist yet,
// running before between staging the bytes and putting them in place (a
// shared copy's record). Everything that can fail on its own fails before
// before runs: the bytes are written and synced to a temporary file beside
// path, and the folder is shown to take a hard link, since the copy is
// linked into place and a link, unlike a rename, never replaces a file. Only
// the link (path taken meanwhile) and the folder's sync come after it, and
// each error says what is on record and what is on disk.
func writeNewFileAfter(path string, data []byte, before func() error) (err error) {
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".capsulectl-deal-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if e := os.Remove(tmp); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, e)
		}
	}()
	if err = f.Chmod(0o600); err == nil {
		if _, err = f.Write(data); err == nil {
			err = f.Sync()
		}
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	probe := tmp + ".link"
	if err = os.Link(tmp, probe); err != nil {
		return cli.InputError("the folder of " + path + " does not take a hard link (" + err.Error() + "), which a shared copy is put in place with, so it is never written over another file: choose --out on another drive")
	}
	if err = os.Remove(probe); err != nil {
		return err
	}
	if _, err = os.Lstat(path); err == nil {
		return cli.InputError(path + " exists: --out names a new file")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err = before(); err != nil {
		return err
	}
	if err = os.Link(tmp, path); err != nil {
		return fmt.Errorf("the shared copy is on record, but %s could not be written (%w). The person decides what to do.", path, err)
	}
	// The directory entry is made durable too, so a crash cannot keep the
	// record and lose the file.
	if err = v1SyncDir(dir); err != nil {
		return fmt.Errorf("the shared copy is on record and written to %s, but its folder could not be synced (%w): the file may not survive a crash until the system flushes it", path, err)
	}
	return nil
}

// syncDir syncs a directory, making the entries in it durable.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err = d.Sync(); err != nil {
		_ = d.Close()
		return err
	}
	return d.Close()
}

// v1SyncDir is syncDir, a seam for tests.
var v1SyncDir = syncDir

// v1ShareGate is dealShareGate, a seam for tests.
var v1ShareGate = dealShareGate

// recordV1Share puts a shared copy of an x-deal-v1 report on record before
// it is written (persistShare): the deal, the audience, the recipient, the
// digest of the exact bytes, the time and a fresh nonce; kind is report (the
// pair) or bundle, and a bundle's record also names the records it carries
// beside the deal book (the agreement and every record the rows rely on)
// and, when it carries the offer, the offer's record digest.
// A copy for anyone but the other side that carries a tracking number says
// so: it was written only because the person said yes (v1GateTracking).
// It carries none of an x-deal-v0 copy's receipt-page fields.
func (s *dealSession) recordV1Share(ctx context.Context, p cli.Profile, dealID, kind, audience, recipient, adjudicatorKey string, data []byte, book xdealv1.ReportBook) (map[string]any, error) {
	if err := s.refuseAccounts(ctx, []string{dealID}, data); err != nil {
		return nil, err
	}
	if err := s.refuseAccountInName(ctx, []string{dealID}, recipient); err != nil {
		return nil, err
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	record := map[string]interface{}{
		"profile": xdealv1.Profile, "kind": kind, "deal_id": dealID, "audience": audience, "recipient": recipient,
		"receipt_sha256": hex.EncodeToString(sum[:]),
		"at":             cli.Clock().UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z"),
		"nonce":          hex.EncodeToString(nonce),
	}
	if adjudicatorKey != "" {
		record["adjudicator_key_id"] = adjudicatorKey
	}
	if audience != dealprofile.AudienceCounterparty {
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		if holdsTracking(v) {
			record["tracking_numbers_included"] = true
		}
	}
	if kind == "full_bundle" {
		// A full answer (evidencebook#861): the whole deal book and the
		// copy of the other side's book went out.
		record["records"] = json.Number(strconv.Itoa(len(book.Records)))
		if book.Received != nil {
			record["received_log_id"], record["received_records"] = book.Received.LogID, json.Number(strconv.Itoa(len(book.Received.Records)))
		}
	}
	if kind == "bundle" || kind == "full_bundle" {
		ids := make([]interface{}, 0, len(book.ReliedOn))
		for _, id := range slices.Sorted(maps.Keys(book.ReliedOn)) {
			ids = append(ids, id)
		}
		record["relied_on"] = ids
		// The offer the copy carries (book.offer, evidencebook#1065): named
		// by its record digest, the one the agreement cites.
		if book.Offer != nil {
			sent, err := xdealv1.VerifySent(book.Offer, nil)
			if err != nil {
				return nil, err
			}
			record["offer"] = sent.Digest
		}
	}
	s.dp = p
	s.dp.LogID = dealLogID(dealID)
	return s.persistShare(ctx, dealID, record, audience, recipient)
}

// v1ReportBundle is the holder's deal-book Evidence Bundle at the
// checkpoint the report rests on, in capsule-cli's shape for a v1 report
// (verify_bundle.go, dealV1ReportEntry): every record of the book up to that
// checkpoint with its payload, the report Capsule in x-deal-report/v0 as
// {record, agent_input}, and x-deal-v1 as {sealed_report, book}. The book
// is not written to: the checkpoint is one it has and no disclosure record
// is appended (DisclosureRecordedElsewhere), since a non-x-deal-v1 record
// in it would make every later report refuse it. The bundle is checked as a
// reader checks it before it is returned.
func (s *dealSession) v1ReportBundle(ctx context.Context, logID string, snap xdealv1.ReportSnapshot, pair []byte, sealed string, half []byte, checks *v1CodeChecks, ownPage bool, kept []v1KeptDocument, held ...v1HeldOrder) ([]byte, error) {
	var carried struct {
		Record     json.RawMessage `json:"record"`
		AgentInput json.RawMessage `json:"agent_input"`
		PublicKey  json.RawMessage `json:"public_key"`
	}
	if err := json.Unmarshal(pair, &carried); err != nil {
		return nil, err
	}
	section := map[string]json.RawMessage{"record": carried.Record, "agent_input": carried.AgentInput}
	if carried.PublicKey != nil {
		section["public_key"] = carried.PublicKey
	}
	reportExt, err := json.Marshal(section)
	if err != nil {
		return nil, err
	}
	book := snap.Book
	if book.Opening, err = s.v1Opening(ctx, snap.Report.DealID, snap.Report.Audience, book); err != nil {
		return nil, err
	}
	if book.Words, err = s.v1Words(ctx, snap.Report.DealID, snap.Report.Audience, book); err != nil {
		return nil, err
	}
	if ownPage {
		if book.Words, err = pageWords(book.Words); err != nil {
			return nil, err
		}
	}
	v1Ext, err := json.Marshal(xdealv1.ReportBundle{SealedReport: sealed, Book: book})
	if err != nil {
		return nil, err
	}
	exts := map[string]json.RawMessage{xdealv1.Profile: v1Ext, dealprofile.ReportExtension: reportExt}
	if half != nil {
		exts[xdealv1.CounterpartyHalfExtension] = half
	}
	if len(held) > 0 {
		if exts[v1HeldOrdersExtension], err = json.Marshal(map[string]any{"held_orders": held}); err != nil {
			return nil, err
		}
	}
	if len(kept) > 0 {
		if exts[v1KeptDocumentsExtension], err = json.Marshal(map[string]any{"kept_documents": kept}); err != nil {
			return nil, err
		}
	}
	if ownPage {
		// The holder's own page alone carries what it was told beside the
		// deal's records (deal_v1_notices.go).
		d, err := s.v1DealOf(ctx, snap.Report.DealID)
		if err != nil {
			return nil, err
		}
		if d != nil {
			notices, err := s.v1Notices(ctx, d)
			if err != nil {
				return nil, err
			}
			if notices != nil {
				exts[v1NoticesExtension] = notices
			}
		}
	}
	if !ownPage {
		has, err := s.hasOrderChecks(ctx, snap.Report.DealID)
		if err != nil {
			return nil, err
		}
		if has {
			w, _ := cli.ActiveWording(s.p)
			if exts[orderChecksWithheldExtension], err = json.Marshal(map[string]any{"note": w.Line("report.order_checks_withheld", nil)}); err != nil {
				return nil, err
			}
		}
	}
	raw, err := s.v1BookBundle(ctx, logID, snap.Report.DealCheckpoint, exts, nil)
	if err != nil {
		return nil, err
	}
	if checks != nil {
		if raw, err = withCodeChecks(raw, *checks); err != nil {
			return nil, err
		}
	}
	decoded, err := cli.DecodeBundleJSON(raw)
	if err != nil {
		return nil, err
	}
	if err := s.verifyProducedBundle(decoded, true); err != nil {
		return nil, err
	}
	if err := checkProducedReport(decoded); err != nil {
		return nil, err
	}
	return raw, nil
}

// v1BookBundle is the deal book's Evidence Bundle at checkpoint at: every
// record of the book up to it with its payload, and the extensions given.
// The book is not written to: the checkpoint is one it has and no
// disclosure record is appended. A producerKey, when given, is declared in
// the producer-key/v1 extension.
func (s *dealSession) v1BookBundle(ctx context.Context, logID string, at dealprofile.Checkpoint, extensions map[string]json.RawMessage, producerKey ed25519.PublicKey) ([]byte, error) {
	book, err := s.shelf.Open(ctx, logID)
	if err != nil {
		return nil, err
	}
	cps, err := book.Checkpoints(ctx)
	if err != nil {
		return nil, err
	}
	var anchor *evidencebook.Checkpoint
	for i := range cps {
		if cps[i].Root == at.Root {
			anchor = &cps[i]
		}
	}
	if anchor == nil {
		return nil, cli.Hint(cli.ErrConflict, "the checkpoint the report rests on is not one of the deal book's. The person decides what to do.")
	}
	records, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: anchor.Entries})
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, cli.Hint(cli.ErrConflict, "the deal book holds no record at the report's checkpoint")
	}
	ids := make([]string, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.RecordID)
	}
	b, err := book.Bundle(ctx, evidencebook.BundleRequest{
		Root: ids[len(ids)-1], Include: ids, Payloads: evidencebook.PayloadsAll,
		At: anchor, DisclosureRecordedElsewhere: true, Extensions: extensions, ProducerKey: producerKey,
	})
	if err != nil {
		return nil, err
	}
	return b.JSON, nil
}

// shelfLogIDForm is a cadence log id as a shelf names it.
var shelfLogIDForm = regexp.MustCompile(`^deal-cadence/[0-9a-f]{16}$`)

// v1OwnIDs are the identifiers every copy of an x-deal-v1 deal carries,
// random hex and never a private value: the deal id, and the shelf log id
// each agreement in the copy's book names (deal-cadence/<16 hex>). The share
// gate takes them out before it checks, or one whose hex holds a Luhn-valid
// digit run reads as a card number (evidencebook#787).
func v1OwnIDs(dealID string, book xdealv1.ReportBook) []string {
	ids := []string{dealID}
	pairs := append([]json.RawMessage{book.Agreement}, mapValues(book.ReliedOn)...)
	// A full adjudicator copy also carries the whole book and the held copy
	// of the other side's, whose agreements name their shelf logs too.
	pairs = append(pairs, mapValues(book.Records)...)
	if book.Received != nil {
		pairs = append(pairs, mapValues(book.Received.Records)...)
	}
	for _, raw := range pairs {
		read, err := xdealv1.VerifyBook(raw)
		if err != nil {
			continue
		}
		// Only a cadence log id of the form a shelf gives: an agreement is
		// the other side's word, and an id it chose freely could whitelist a
		// card number.
		if ag, ok := agreeOf(read.Record); ok && shelfLogIDForm.MatchString(ag.ShelfLogID) && !slices.Contains(ids, ag.ShelfLogID) {
			ids = append(ids, ag.ShelfLogID)
		}
	}
	return ids
}

// v1WithoutAgreedPlace is the counterparty's copy as the share gate reads it
// (actionstate#3418): the other side signed the agreed offer, so that
// offer's own terms.place is no secret from them. Only that member is
// blanked, by structure, and only when it is the place of the offer the
// copy's agreement names, read from
// the signed records the copy holds: the same words
// anywhere else, or in a longer address, are still read. The file written is
// the copy as it is; data with no such member is returned as it is.
func v1WithoutAgreedPlace(data []byte, book xdealv1.ReportBook) []byte {
	prop, ok := v1AgreedOffer(book)
	if !ok || prop.Terms.Place == "" {
		return data
	}
	return v1EditOfferTerms(data, func(terms map[string]any) bool {
		if place, _ := terms["place"].(string); place != prop.Terms.Place {
			return false
		}
		terms["place"] = ""
		return true
	})
}

// v1WithoutOwnURL is the counterparty's copy as the share gate reads it
// (actionstate#3731): the agreed offer's terms.conditions.refund_policy_url
// on the counterparty's own origin (ownOrigin) is a value they publish, so that
// origin is cut out of that one member. The rest of the address is still read,
// as is the domain anywhere else. The file written is the copy as it is.
func v1WithoutOwnURL(data []byte, book xdealv1.ReportBook, domain string) []byte {
	prop, ok := v1AgreedOffer(book)
	if !ok {
		return data
	}
	agreed := prop.Terms.Conditions[refundPolicyCondition]
	origin := ownOrigin(agreed, domain)
	if origin == "" {
		return data
	}
	return v1EditOfferTerms(data, func(terms map[string]any) bool {
		conditions, _ := terms["conditions"].(map[string]any)
		if v, _ := conditions[refundPolicyCondition].(string); v != agreed {
			return false
		}
		conditions[refundPolicyCondition] = agreed[len(origin):]
		return true
	})
}

// v1ShownRefunds are the refund page the offer in a copy names, whosever site
// it is on, and its refund sentences; "" for what the copy does not hold.
func v1ShownRefunds(data []byte) (address, terms string) {
	v1EditOfferTerms(data, func(offered map[string]any) bool { //nolint:antislop // v1EditOfferTerms reads the signed offer as a document
		conditions, _ := offered["conditions"].(map[string]any)
		address, _ = conditions[refundPolicyCondition].(string)
		terms, _ = conditions[refundTermsCondition].(string)
		return false
	})
	return address, terms
}

// auditRefusal is said when an audit copy would hold a personal detail.
const auditRefusal = "refusing to write the audit copy: a record it must carry holds a personal detail you keep, and records travel whole, as they were signed, so no audit copy of this deal can be written"

// auditPlaceCause is what auditRefusal adds when the agreed offer's place is
// all that keeps the audit copy from being written, or "": gated is the copy as
// the gate read it. A tracking number or a bank account refuses it too, later
// on. The copy for the other side is named only when this one would pass that
// copy's gates: the two differ in witness evidence alone, since an audit copy
// that holds the offer holds it whole.
func (s *dealSession) auditPlaceCause(ctx context.Context, file, gated []byte, dealID string, book xdealv1.ReportBook, events []sealedEvent) string {
	ids := v1OwnIDs(dealID, book)
	var copied any
	if json.Unmarshal(file, &copied) != nil || holdsTracking(copied) || s.refuseAccounts(ctx, []string{dealID}, file) != nil ||
		v1GateScrubbed(v1WithoutAgreedPlace(gated, book), events, dealprofile.AudienceAudit, ids...) != nil {
		return ""
	}
	cause := ": the delivery place in the agreed offer"
	theirs := v1WithoutShopTerms(v1WithoutOwnURL(v1WithoutAgreedPlace(file, book), book, onlyDomain(events)), book, events)
	if v1GateScrubbed(theirs, events, dealprofile.AudienceCounterparty, ids...) != nil {
		return cause
	}
	return cause + ". The copy for the other side can still be written."
}

// shopAddressToldFlag carries the shop's refund page address the person was
// told the reader of an audit copy will see.
const shopAddressToldFlag = "shop-address-told"

// shopAddressTold is whether an audit copy that holds the shop's refund page
// address may be written: only once the person was told that very address
// (actionstate#4369). Until then the command pauses with the sentence to say,
// writes no file and puts nothing on record. That it was said is the agent's
// word.
func (s *dealSession) shopAddressTold(c *cobra.Command, dealID, reader, address string) error {
	told, _ := c.Flags().GetString(shopAddressToldFlag)
	switch {
	case !c.Flags().Changed(shopAddressToldFlag) && address == "":
		return nil
	case address == "":
		return cli.InputError("--" + shopAddressToldFlag + " names an address, and this copy shows its reader no address of the shop's refund page: nothing was written")
	case told == address:
		return nil
	case told != "":
		return cli.InputError("--" + shopAddressToldFlag + " names another address than the one this copy shows its reader: nothing was written")
	}
	out := map[string]any{"deal_id": dealID, "proceed": false, "verdict": "pause", "shop_address": address,
		"next": "nothing was written. Tell the user the sentence in say, and stop there until they answer. If they object, make no copy. If they are fine with it, run the same command with --" + shopAddressToldFlag + " and the address in shop_address"}
	cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
		return line(w.Line("say.share.shop_address", cli.V{"reader": reader, "address": address}))
	})
	if err := cli.Output(c, out); err != nil {
		return err
	}
	return cli.ErrPaused
}

// onlyDomain is the one domain the deal's steps name for a counterparty, or
// "" when they name none or more than one: which is the copy's reader is then
// not plain, and nothing is read past for them.
func onlyDomain(events []sealedEvent) string {
	domain := ""
	for i := range events {
		d := legWho(events[:i+1]).Domain
		switch {
		case d == "" || strings.EqualFold(d, domain):
		case domain == "":
			domain = d
		default:
			return ""
		}
	}
	return domain
}

// refundPolicyCondition is the terms condition that names the shop's refund
// policy page.
const refundPolicyCondition = "refund_policy_url"

// v1AgreedOffer is the offer the copy's agreement names, read from the signed
// records the copy holds.
func v1AgreedOffer(book xdealv1.ReportBook) (*xdealv1.ProposeBody, bool) {
	read, err := xdealv1.VerifyBook(book.Agreement)
	if err != nil {
		return nil, false
	}
	ag, ok := agreeOf(read.Record)
	if !ok || ag.Kind != xdealv1.KindAgreement {
		return nil, false
	}
	offer, err := xdealv1.VerifySent(book.Offer, nil)
	if err != nil || offer.Digest != ag.Offer.Digest {
		return nil, false
	}
	return proposeOf(offer.Record)
}

// v1EditOfferTerms is data with the terms of the offer it carries changed by
// edit; data as it is when it carries none or edit changes nothing.
func v1EditOfferTerms(data []byte, edit func(terms map[string]any) bool) []byte {
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&doc) != nil {
		return data
	}
	terms := doc
	for _, name := range []string{"extensions", "x-deal-v1", "book", "offer", "agent_input", "body", "terms"} {
		var ok bool
		if terms, ok = terms[name].(map[string]any); !ok {
			return data
		}
	}
	if !edit(terms) {
		return data
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if enc.Encode(doc) != nil {
		return data
	}
	return bytes.TrimRight(out.Bytes(), "\n")
}

// v1CopyNamesItem is whether the bytes of an x-deal-v1 copy name an item: a
// record it carries whole (the offer) states terms with an item. A copy for
// someone else shows exactly what it holds, so the warning follows the copy,
// not the deal's local state (a signed deal may have no local opening). A page
// carries the same records inside, found as text.
func v1CopyNamesItem(file []byte) bool {
	var doc any
	if json.Unmarshal(file, &doc) == nil {
		return jsonTermsItem(doc)
	}
	return v1ItemInText.Match(file)
}

var v1ItemInText = regexp.MustCompile(`"terms"\s*:\s*\{[^{}]*"item"\s*:\s*"[^"]+"`)

func jsonTermsItem(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		if terms, ok := x["terms"].(map[string]any); ok {
			if item, _ := terms["item"].(string); strings.TrimSpace(item) != "" {
				return true
			}
		}
		for _, c := range x {
			if jsonTermsItem(c) {
				return true
			}
		}
	case []any:
		for _, c := range x {
			if jsonTermsItem(c) {
				return true
			}
		}
	}
	return false
}

// chatYesApprovalNote is the receipt sentence of a retail admission whose approval is the person's
// yes in chat recorded by the agent, or "" for any other deal (a signed approval, no admission).
func (s *dealSession) chatYesApprovalNote(ctx context.Context, dealID string, own bool) string {
	events, err := s.v1StoredEventsReadable(ctx, dealID)
	if err != nil {
		return ""
	}
	adm := admittingEvent(events)
	if adm == nil || adm.Approval == "" {
		return ""
	}
	checker, err := s.packChecker(ctx)
	if err != nil {
		return ""
	}
	entries, err := s.packEntries(ctx, checker)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.id != adm.Approval || e.str("decision") != decisionChatYes {
			continue
		}
		chat, _ := e.payload["chat_yes"].(map[string]any)
		at, _ := chat["at"].(string)
		if t, err := time.Parse(time.RFC3339, at); err == nil {
			return chatYesReceipt(own, sideOf(isSellerDigest(adm.PackDigest)), chatYesDay(own, t))
		}
		return ""
	}
	return ""
}

// v1HeldOrdersExtension is the holder's own bundle's member naming what held
// each order (evidencebook#2107). It is not signed: a reader of the holder's own
// copy reads it as the holder's software's words, and no shared copy carries it.
const v1HeldOrdersExtension = "x-deal-held-orders/v0"

// v1HeldOrder is one paused check of the holder's own deal: every reason it
// was held, each limit finding's figures, what the order came to and the
// person's answer. It is read from the holder's journal, never computed again.
type v1HeldOrder struct {
	CheckID     string        `json:"check_id"`
	At          string        `json:"at"`
	Action      string        `json:"action"`
	Result      string        `json:"result"`
	Reasons     []string      `json:"reasons"`
	Limits      []v1HeldLimit `json:"limits,omitempty"`
	AmountMinor *int64        `json:"amount_minor,omitempty"`
	Currency    string        `json:"currency,omitempty"`
	// Answer is the person's own applied answer to this check, null when they
	// have given none.
	Answer *v1HeldAnswer `json:"answer"`
	// EarlierAnswers are applied answers given before Answer, where one of
	// them was recorded the other way (by the person's words, or by the card
	// alone): neither hides the other.
	EarlierAnswers []v1HeldAnswer `json:"earlier_answers,omitempty"`
}

// v1HeldLimit is a failing finding's figures as the checker sealed them; ID and
// Check say which limit it is (weekly or per order).
type v1HeldLimit struct {
	ID    string          `json:"id"`
	Check string          `json:"check,omitempty"`
	Limit json.RawMessage `json:"limit"`
	Value json.RawMessage `json:"value"`
}

// v1HeldAnswer is the choice and the label of the button it was (heldLabel).
type v1HeldAnswer struct {
	Choice string `json:"choice"`
	Label  string `json:"label,omitempty"`
	// By is "agent_card" for an answer the agent recorded without the person's
	// own words: the page never says "You chose" for it. Empty for the person's.
	By string `json:"by,omitempty"`
}

// v1HeldOrders is one v1HeldOrder for each paused check, in the order they were
// made.
func v1HeldOrders(w cli.Wording, events []sealedEvent) ([]v1HeldOrder, error) {
	var held []v1HeldOrder
	for i, se := range events {
		ck := se.Event.Check
		if se.Event.Kind != "check" || ck == nil || ck.Verdict != "pause" {
			continue
		}
		state, err := foldDeal(events[:i])
		if err != nil {
			return nil, err
		}
		var snap dealSnapshot
		for _, other := range events {
			if other.CapsuleID == ck.Snapshot && other.Event.Snapshot != nil {
				snap = *other.Event.Snapshot
			}
		}
		h := v1HeldOrder{CheckID: se.CapsuleID, At: se.Event.At, Action: ck.Action, Result: ck.Verdict,
			AmountMinor: snap.AmountMinor, Currency: checkCurrency(state, snap)}
		h.Reasons = v1HeldReasons(w, ck, state, snap, events)
		if r := ck.Rules; r != nil {
			for _, f := range r.Findings {
				if _, _, _, over := exceededLimit(f); over && !isDeclaredRule(f) {
					h.Limits = append(h.Limits, v1HeldLimit{ID: f.ID, Check: f.Check, Limit: f.Limit, Value: f.Value})
				}
			}
		}
		var applied []v1HeldAnswer
		for _, later := range events[i+1:] {
			a := later.Event.Approval
			if later.Event.Kind != "approval" || a == nil || a.Check != se.CapsuleID || a.Reason != "" || (a.Approver != "user" && a.Approver != "agent_card") {
				continue
			}
			answer := v1HeldAnswer{Choice: a.Choice, Label: heldLabel(ck, a)}
			if a.Approver == "agent_card" {
				answer.By = a.Approver
			}
			applied = append(applied, answer)
		}
		if n := len(applied); n > 0 {
			last := applied[n-1]
			h.Answer = &last
			if slices.ContainsFunc(applied, func(a v1HeldAnswer) bool { return a.By != last.By }) {
				h.EarlierAnswers = applied[:n-1]
			}
		}
		held = append(held, h)
	}
	return held, nil
}

// heldLabel is what the person's button read: the label the host showed for
// it, else, when the host named none for that choice, the one the recorded
// check offered (#3087). Never one from today's wording; "" when the record holds neither.
func heldLabel(ck *dealCheckResult, a *dealApproval) string {
	if label := a.ShownOptions[a.Choice]; label != "" {
		return label
	}
	for _, o := range ck.Options {
		if o.ID == a.Choice {
			return o.Label
		}
	}
	return ""
}

// quotedTime is a time of day as a delivery difference quotes it.
var quotedTime = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})"`)

// heldDay says each quoted time in a held reason as its UTC day: the page may
// be read anywhere, and the sealed difference keeps the time as it was given.
func heldDay(text string) string {
	return quotedTime.ReplaceAllStringFunc(text, func(q string) string {
		t, err := time.Parse(time.RFC3339, strings.Trim(q, `"`))
		if err != nil {
			return q
		}
		return t.UTC().Format("Jan 2, 2006") + " UTC"
	})
}

// v1HeldReasons is every reason a paused check was held: what the deal's own
// checks found, then each rule that failed (the same sentence once), then each
// rule that could not be checked, each in the check's own words.
func v1HeldReasons(w cli.Wording, ck *dealCheckResult, state dealState, snap dealSnapshot, events []sealedEvent) []string {
	r := ck.Rules
	evaluated := r != nil && r.Status == "evaluated"
	reasons, ofRules := []string{}, []string{}
	// The deal's own per-order cap, when the check found the order over it, is
	// said by its own difference: a rule's failing per-order finding of that
	// same cap is the same reason, and is not said again (actionstate#3680).
	capSaid, sameCap := false, false
	for _, d := range ck.Differences {
		capSaid = capSaid || d.Rule == "over_limit"
		// The rules' own differences are said from their findings below.
		if evaluated && (d.Rule == "rules_deny" || d.Rule == "rules_escalate" || d.Rule == "rules_not_evaluable") {
			ofRules = append(ofRules, d.Text)
			continue
		}
		// Where the delivery date came from is said only beside the date, as on
		// the card: on its own it reads as a raw source name (actionstate#4442).
		if d.Field == fieldDeliveryDateFrom && slices.ContainsFunc(ck.Differences, func(o dealDifference) bool { return o.Rule == d.Rule && o.Field == fieldDeliveryBy }) {
			continue
		}
		text := d.Text
		if d.Field == fieldDeliveryBy {
			text = heldDay(text)
		}
		reasons = append(reasons, text)
	}
	if !evaluated {
		mask := accountMask(w, state, snap, events)
		for i := range reasons {
			reasons[i] = mask.Replace(reasons[i])
		}
		return reasons
	}
	var failing, unchecked []string
	for _, f := range rulesShown(w, r, state, snap, events).Findings {
		limit, _, kind, over := exceededLimit(f.dealRulesFinding)
		switch {
		case isDeclaredRule(f.dealRulesFinding):
		case capSaid && over && kind == perOrderKind && state.intent.MaxTotalMinor != nil && limit == *state.intent.MaxTotalMinor:
			sameCap = true
		case f.Verdict == "fail" && r.Verdict != "allow" && !recordedOnly(r, f.dealRulesFinding):
			if !slices.Contains(failing, f.Words) {
				failing = append(failing, f.Words)
			}
		case f.Verdict == "not_evaluable" && !recordedOnly(r, f.dealRulesFinding):
			unchecked = append(unchecked, f.Words)
		}
	}
	// A rules verdict that names no finding, and why a History-only deny is
	// asked rather than refused, have no finding to say them.
	if len(failing)+len(unchecked) == 0 && !sameCap {
		reasons = append(reasons, ofRules...)
	} else if slices.Contains(ofRules, historyAloneText) {
		reasons = append(reasons, historyAloneText)
	}
	mask := accountMask(w, state, snap, events)
	held := append(append(reasons, failing...), unchecked...)
	for i := range held {
		held[i] = mask.Replace(held[i])
	}
	return held
}

// withReportCopy adds `deal report --copy` to the report command: the receipt
// page of a copy of a report made for someone else, for a reader who is no
// party to the deal, such as an adjudicator (evidencebook#2208). It reads the
// file alone: no profile book, no store, and nothing is sealed or recorded.
func withReportCopy(cmd *cobra.Command) *cobra.Command {
	cmd.Flags().String("copy", "", "With --html: draw the receipt page of a copy made for someone else (the `BUNDLE` file that deal report --share counterparty|adjudicator|audit --bundle wrote). The copy is verified first, and a copy that does not verify is refused; your own copy is refused, as it carries your private details. No --deal is needed, and nothing is sealed or recorded")
	run := cmd.RunE
	cmd.RunE = func(c *cobra.Command, args []string) error {
		if c.Flags().Changed("copy") {
			return runV1CopyPage(c)
		}
		return run(c, args)
	}
	return cmd
}

// v1CopyFlags are the report flags --copy takes beside it.
var v1CopyFlags = []string{"copy", "html"}

// runV1CopyPage writes the receipt page of the copy at --copy to --html.
func runV1CopyPage(c *cobra.Command) error {
	var other []string
	c.Flags().Visit(func(f *pflag.Flag) {
		// The command tree's own flags, such as --profile, are not the report's.
		if !slices.Contains(v1CopyFlags, f.Name) && c.InheritedFlags().Lookup(f.Name) == nil {
			other = append(other, "--"+f.Name)
		}
	})
	if len(other) > 0 {
		return cli.InputError("--copy reads a copy made for someone else and writes its page: it takes --html FILE and not " + strings.Join(other, ", "))
	}
	path, _ := c.Flags().GetString("copy")
	out, _ := c.Flags().GetString("html")
	if strings.TrimSpace(path) == "" || strings.TrimSpace(out) == "" {
		return cli.InputError("--copy names the copy to read and --html the page to write: both are needed")
	}
	if _, err := os.Lstat(out); err == nil {
		return cli.InputError(out + " exists: --html names a new file")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	bundle, err := os.ReadFile(path)
	if err != nil {
		return cli.InputError("cannot read --copy " + path + ": " + err.Error())
	}
	// The reader's profile, where one is named, lists the keys an ML-DSA copy
	// is checked with; without one the command still reads an Ed25519 copy.
	selected, err := cli.Selected(c)
	if name, _ := c.Flags().GetString("profile"); err != nil && name != "" {
		return err
	}
	ctx := withPageKeys(c.Context(), selected.TrustedCOSEKeys)
	audience, dealID, verified, err := v1CopyOf(ctx, bundle)
	if err != nil {
		return err
	}
	if err := v1GatePage(audience, bundle); err != nil {
		return err
	}
	page, err := v1ReportPage(ctx, bundle, dealVerifyCommand(out), nil, "", nil, false, false, nil, false, []string{v1CopyNote(bundle, audience)}, verified)
	if err != nil {
		return err
	}
	if err := writeNewFile(out, page); err != nil {
		return err
	}
	result := map[string]any{"deal_id": dealID, "audience": audience, "html": out}
	return cli.Output(c, result)
}

// v1CopyNote says on the page whose copy it shows and whom it was made for
// (evidencebook#2208). The holder's side is the role on the book's agreement,
// which verification holds to the report's own signer.
func v1CopyNote(bundle []byte, audience string) string {
	var b struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	var ext struct {
		Book struct {
			Agreement struct {
				Payload struct {
					Body struct {
						Role string `json:"role"`
					} `json:"body"`
				} `json:"payload"`
			} `json:"agreement"`
		} `json:"book"`
	}
	// An admitted copy has both; a side that cannot be read is not named.
	_ = json.Unmarshal(bundle, &b)
	_ = json.Unmarshal(b.Extensions[xdealv1.Profile], &ext)
	holder, other := "a party", "the other party"
	switch ext.Book.Agreement.Payload.Body.Role {
	case xdealv1.RoleBuyer:
		holder, other = "the buyer", "the seller"
	case xdealv1.RoleSeller:
		holder, other = "the seller", "the buyer"
	}
	switch audience {
	case dealprofile.AudienceAdjudicator:
		return "This is " + holder + "'s copy, made for an adjudicator."
	case dealprofile.AudienceAudit:
		return "This is " + holder + "'s copy, made for an outside reader."
	}
	return "This is " + holder + "'s copy, made for " + other + "."
}

// v1CopyOf checks that bundle is a verified x-deal-v1 report copy made for
// someone else, and returns who it is for and the deal it is of.
func v1CopyOf(ctx context.Context, bundle []byte) (audience, dealID string, report []byte, err error) {
	const notOne = "--copy is not a copy of a deal report (the file `deal report --share ... --bundle` writes), so nothing is written"
	b, err := cli.DecodeBundleJSON(bundle)
	if err != nil {
		return "", "", nil, cli.InputError(notOne)
	}
	exts, _ := b["extensions"].(map[string]interface{})
	sealed, _ := exts[dealprofile.ReportExtension].(map[string]interface{})
	payload, _ := sealed["agent_input"].(map[string]interface{})
	if _, v1 := exts[xdealv1.Profile]; !v1 || payload == nil || payload["profile"] != xdealv1.Profile {
		return "", "", nil, cli.InputError(notOne)
	}
	audience, _ = payload["audience"].(string)
	dealID, _ = payload["deal_id"].(string)
	if _, private := exts[v1HeldOrdersExtension]; private {
		return "", "", nil, cli.InputError("--copy carries a party's private held orders, which no copy made for someone else does; nothing is written")
	}
	if _, private := exts[v1KeptDocumentsExtension]; private {
		return "", "", nil, cli.InputError("--copy carries the documents a party kept, which no copy made for someone else does; nothing is written")
	}
	if audience == dealprofile.AudienceKeep {
		return "", "", nil, cli.InputError("--copy is a party's own copy, which carries its private details: give the copy made for you (`deal report --share ...`); nothing is written")
	}
	if _, private := exts[v1CodeChecksExtension]; private {
		return "", "", nil, cli.InputError("--copy carries a party's private rule answers, which no copy made for someone else does; nothing is written")
	}
	raw, err := selfVerifyReport(ctx, bundle, nil, "", nil)
	if err != nil {
		return "", "", nil, cli.InputError("this copy does not verify (" + err.Error() + "), so nothing is written")
	}
	var verified struct {
		Verdict    string `json:"verdict"`
		Extensions []struct {
			Kind   string `json:"kind"`
			Status string `json:"status"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(raw, &verified); err != nil {
		return "", "", nil, err
	}
	passed := slices.ContainsFunc(verified.Extensions, func(e struct {
		Kind   string `json:"kind"`
		Status string `json:"status"`
	}) bool {
		return e.Kind == xdealv1.Profile && e.Status == "pass"
	})
	if verified.Verdict != "VALID" || !passed {
		return "", "", nil, cli.InputError("this copy does not verify (verdict " + verified.Verdict + "), so nothing is written")
	}
	return audience, dealID, raw, nil
}

// carriesFullAccount reports whether the offer bundle carries states a
// bank_account that gives more than an account's ending.
func carriesFullAccount(bundle []byte) bool {
	var b struct {
		Extensions struct {
			Deal struct {
				Book struct {
					Offer struct {
						AgentInput struct {
							Body struct {
								Terms struct {
									Conditions map[string]any `json:"conditions"`
								} `json:"terms"`
							} `json:"body"`
						} `json:"agent_input"`
					} `json:"offer"`
				} `json:"book"`
			} `json:"x-deal-v1"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(bundle, &b); err != nil {
		return false
	}
	a, ok := b.Extensions.Deal.Book.Offer.AgentInput.Body.Terms.Conditions[bankAccountCondition].(string)
	return ok && !accountFingerprint.MatchString(a) && !isEnding(a) && numbersIn(a) >= 4
}

// approvalNoticeLines are what the seller's page says of the person's
// approval: each notice the buyer sent, in the words of the buyer's agent,
// with its payment and any signature, or that nothing was sent. No line says
// a notice was checked by the page, and none that the person did not approve.
// A deal whose other side has not agreed, or keeps no records, has none.
func (s *dealSession) approvalNoticeLines(ctx context.Context, d *v1Deal, checks map[string]xdealv1.PaymentResult) ([]string, error) {
	if d.CounterpartyAgreement == "" {
		return nil, nil
	}
	own, err := s.ownBookV1(ctx, d)
	if err != nil {
		return nil, err
	}
	var seen []string
	for _, r := range own {
		if r.Block.Seen.V != nil {
			seen = append(seen, *r.Block.Seen.V)
		}
	}
	notices, ok, err := xdealv1.ReadApprovalNotices(ctx, s.shelf, d.DealID, d.CounterpartyKey, seen, checks)
	if err != nil || !ok {
		return nil, err
	}
	w, _ := cli.ActiveWording(s.p)
	say := func(key string, v cli.V) string { return w.Line("report.approval_notice."+key, v) }
	if len(notices) == 0 {
		return []string{say("none", nil)}, nil
	}
	// Different statements about one payment are said once, after the last.
	lastOf := map[xdealv1.Ref]int{}
	for i, n := range notices {
		lastOf[n.Notice.Check] = i
	}
	var lines []string
	for i, n := range notices {
		amount := cli.V{"amount": formatMoney(n.Notice.AmountMinor, n.Notice.Currency)}
		lines = append(lines, say(n.Notice.Says, nil), say("payment."+n.Payment, amount), say("signature."+n.Signature, nil))
		if n.Differs && lastOf[n.Notice.Check] == i {
			lines = append(lines, say("differs", nil))
		}
	}
	return lines, nil
}

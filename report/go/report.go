// SPDX-License-Identifier: Apache-2.0

// Package report renders a verified Evidence Bundle rooted at a sealed
// Evidence Result v0 into one offline HTML page, and seals that page's
// digest in an evidence book.
//
// Build verifies before it renders: the neutral Evidence Bundle verifier,
// the root gate (the root carries the one Result the page is built on), the
// Result gate, the book's own verifier for a Result in book form, and the
// page gate (`capsulectl verify --bundle` must call the bundle VALID, unless the view asks for a marked diagnostic page). It
// reads only the bundle it is given and never a claim the bundle does not
// carry. The page is capsule-viewer's emitter shell around the bundle and
// capsule-cli's pinned browser runtime; it loads nothing from the network.
//
// SealPage seals a page's digest in a book; InspectPage judges the evidence
// a page embeds, with no book; and CheckPage also tells whether a page file
// is a page the book sealed. `capsulectl book report build` and `report
// check` are these functions behind flags.
package report

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/action-state-group/actionstate/internal/plugin/resultplugin"
	"github.com/action-state-group/actionstate/report/viewer/go/chartspec"
	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/disclosure"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/veraison/go-cose"
)

// ErrRefused is the class of every refusal this package makes about its
// input: a bundle that does not decode or verify, a root that is not one
// Result, a view outside the card set or with a bad presentation block,
// wording pack or contract, a permalink or seal for a page that cannot have
// one, a page that is not a report page.
// The page gate's refusal is not one of them: it carries capsule-cli's own
// class (cli.ErrPartial for INCOMPLETE, cli.ErrBundleInvalid for INVALID).
var ErrRefused = errors.New("report: refused")

// refusal is an ErrRefused whose message is the whole sentence.
type refusal string

func (r refusal) Error() string        { return string(r) }
func (r refusal) Is(target error) bool { return target == ErrRefused }

func refusef(format string, args ...any) error { return refusal(fmt.Sprintf(format, args...)) }

// quotedList is each name quoted, comma separated.
func quotedList(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = strconv.Quote(name)
	}
	return strings.Join(quoted, ", ")
}

// refusedBy is an ErrRefused that keeps the error it was refused by, and
// that error's message and class.
type refusedBy struct{ err error }

func (r refusedBy) Error() string        { return r.err.Error() }
func (r refusedBy) Unwrap() error        { return r.err }
func (r refusedBy) Is(target error) bool { return target == ErrRefused }

// cards is the closed profile set of the Evidence Contract schema (its
// `profile`-discriminated oneOf; TestCardsAreTheContractProfiles keeps this
// list equal to what the schema declares), sorted.
var cards = []string{"attribution", "human_role", "obligation", "outcome", "process", "quality", "settlement"}

// Cards returns the cards a View may name, sorted: the Evidence Contract's
// profile set. Every card renders the one Result page today; the card is
// recorded in the page's report-card/v1 block for the viewer to key on.
func Cards() []string { return slices.Clone(cards) }

// Presentation is the presentation/v1 header block: exactly what the
// viewer's header reads, and nothing else. Every member is optional, but a
// block names at least one, and a logo is an inline data:image/ URL.
type Presentation struct {
	ProducerDisplayName string `json:"producer_display_name,omitempty"`
	LogoDataURL         string `json:"logo_data_url,omitempty"`
	Title               string `json:"title,omitempty"`
}

// DecodePresentation reads one presentation/v1 block from JSON, refusing
// any member outside the three, and checks it.
func DecodePresentation(raw []byte) (Presentation, error) {
	// Member names are read exactly and once (evidencebook#1072).
	decoder := jsontext.NewDecoder(bytes.NewReader(raw))
	var block Presentation
	if err := jsonv2.UnmarshalDecode(decoder, &block, jsonv2.RejectUnknownMembers(true)); err != nil {
		return Presentation{}, refusal("presentation must be a JSON object with only producer_display_name, logo_data_url and title (all optional strings)")
	}
	if _, err := decoder.ReadToken(); err != io.EOF {
		return Presentation{}, refusal("presentation input must contain one JSON value")
	}
	return block, block.check()
}

func (p Presentation) check() error {
	if p.LogoDataURL != "" && !strings.HasPrefix(p.LogoDataURL, "data:image/") {
		return refusal("presentation logo_data_url must be an inline data:image/ URL; the report loads nothing from the network")
	}
	if p == (Presentation{}) {
		return refusal("presentation names none of producer_display_name, logo_data_url or title")
	}
	return nil
}

func (p Presentation) block() map[string]interface{} {
	out := make(map[string]interface{})
	if p.ProducerDisplayName != "" {
		out["producer_display_name"] = p.ProducerDisplayName
	}
	if p.LogoDataURL != "" {
		out["logo_data_url"] = p.LogoDataURL
	}
	if p.Title != "" {
		out["title"] = p.Title
	}
	return out
}

// View is how the one Result is shown: the card, an optional header,
// whether the page is a draft, an optional wording pack, and whether the
// page is the contract report. A draft page is marked so in its
// report-card/v1 block, gets no permalink and is never sealed.
type View struct {
	// ProducerKeys are the public COSE_Keys the caller accepts for ML-DSA producer
	// signatures (AAC -07: an ML-DSA envelope names its key by thumbprint, and
	// a bundle carries no key). A record an ML-DSA key signed verifies only
	// under one of them; without a matching key its signature is not checked
	// and Build refuses the page (a verdict short of VALID), never drawing it
	// as verified. Ed25519 records need none.
	// It also decides the carried receipts' records (Receipts).
	ProducerKeys []cosekey.Key
	Card         string
	Presentation *Presentation
	Draft        bool
	// VerifierHint is the host's own re-check command, as plain text (for
	// example `capsulectl verify --bundle report.html`): the page's check
	// lists show it, since the viewer core names no command itself
	// (capsule-viewer#532). Empty shows none. Like Wording, it lives in the
	// page, not in the bundle.
	VerifierHint string
	// Wording is the wording layer over the viewer's own base pack (SDK
	// SURFACE `report`: base plus the pack's): its entries replace the
	// base's for the same keys, and the entries the viewer locks stay
	// locked. A host with words of its own combines them with the pack's
	// into this one pack. The document <title> is the first of: the diagnostic
	// title on a diagnostic page, the pack's page.title, the presentation
	// title when it is not blank, and the viewer's default. Presentation.Title
	// is the header in the page whichever it is.
	// The layer lives in the page, not in the bundle it embeds, so a page
	// built with one gets no permalink: the permalink carries the bundle
	// alone, and the viewer it opens in would show its own words.
	Wording *Wording
	// ContractReport selects the contract report (AAC
	// spec/contract-report-v1.md): the page's bundle carries the empty
	// contract-report/v1 block, which the viewer's contract-report module
	// resolves on. A Result with no grouping data for the card draws the
	// generic Result page there, listing every claim. A bundle whose
	// outcome-report/v1 or eu-ai-act-compliance/v1 block already draws the
	// contract report looks the same; the block records the selection.
	ContractReport bool
	// Contract is the compiled Evidence Contract the Result cites, pinned
	// to its digest the way Wording is. It reaches the page as the
	// contract-report module's contract setting, from which the module reads
	// each row's tier by (contract_ref, requirement_ref), and the page
	// records its digest. Like Wording, it lives in the page, not in the
	// bundle, so a page built with one gets no permalink. Without one, every
	// row's tier is undecided.
	Contract *Contract
	// Charts are the view entries of a pack's chart-views/v1 block (a
	// calendar, timeline or co-failure; capsule-viewer docs/design/
	// report-views.md): declarations only. Build fills every chart in them
	// from the dataset the Result seals -- the window range filter and the
	// usermeta.capsule statement -- checks each with the viewer's own checker,
	// and hands them to the viewer as its `charts` setting. A Result with no
	// dataset, or an entry the filler cannot state, refuses the build. Like
	// Wording, they live in the page, not in the bundle, so a page built with
	// them gets no permalink. The pack's wording entries go into Wording.
	Charts []json.RawMessage
	// Diagnostic asks for a diagnostic page when the bundle does not verify
	// (or is incomplete), instead of the page gate's refusal. The page is
	// marked as one in its title, its body and its report-card/v1 block, and
	// carries the viewer's own failed-bundle callout; it gets no permalink
	// and is never sealed. A bundle that verifies is refused: a diagnostic
	// page is never a way to mark a good report.
	Diagnostic bool
	// Receipts are the deal receipts a settlement report carries, each deal's
	// receipt bundle or the mark that the holder's share policy keeps it off
	// the page (capsule-viewer#228). Nil carries none, and the page is then
	// the page built without the field. Like Wording, they live in the page,
	// not in the bundle, so a page built with them gets no permalink, and a
	// diagnostic page carries none.
	Receipts *Receipts
	// Coverage, for a report over a range of a holder's time windows
	// (evidencebook#689), has Build check from the bundle alone that the
	// windows link, tile the range the Result's window chain states, and
	// each has its answer, under the holder's checkpoint key the caller
	// obtained. A range with any gap is refused, every gap named, and no page
	// is rendered; a covered range is stated in a banner above the report,
	// with what the check does not show. A diagnostic page carries none.
	// Like Wording, the banner lives in the page, not in the bundle, so a
	// page built with one gets no permalink.
	Coverage *Coverage
	// CaseSet, for a report over a set of case books (evidencebook#1210),
	// has Build check from the bundle alone that every case of the Result's
	// case set is, at its listed tree under the holder's checkpoint key the
	// caller obtained, either carried whole or left out by its payload
	// commitment (not carried), and cited (VerifyCaseSet). A set
	// with any finding is refused, every finding named, and no page is
	// rendered; a passing set is stated in a notice directly after the
	// report with its case lines and what the check does not show. Required for, and
	// refused on anything but, a Result that cites a case set or a case
	// bundle; exclusive with Coverage. A diagnostic page carries none. The
	// banner lives in the page, so a page built with one gets no permalink.
	CaseSet *CaseSet
	// FetchEndpoint is the holder's https origin a reader fetches a left-out
	// case from (evidencebook#2486). Only for a report with CaseSet; the page
	// names it only when the set leaves a case out of the copy.
	FetchEndpoint string
	// OwnerPage keeps the record payloads on a settlement report, for the
	// node's owner alone: the page says so at its top and lists Exchanges.
	// Without it a settlement report embeds no record payload
	// (actionstate#2908). Refused for any other report.
	OwnerPage bool
	// Exchanges are the owner page's lines, one per exchange, as the caller
	// read them from its own records; they are never in the bundle. Refused
	// without OwnerPage.
	Exchanges []string
	// Demo marks the page's data as sample data, stated by the publisher
	// (#2420): nothing sealed carries it, and a page of real data never sets
	// it. Only an Outcomes page over a case set with conversations shows it,
	// and Build refuses it on any other page. That page is worded, so it gets
	// no permalink, which would carry the bundle alone.
	Demo bool
}

// CaseSet is what checking a report over a case set needs that the bundle
// does not carry: the holder's checkpoint key id, obtained independently.
type CaseSet struct {
	HolderCheckpointKey string
}

func (c CaseSet) check() error {
	if c.HolderCheckpointKey == "" {
		return refusal("a report over case books needs the holder's checkpoint key, obtained independently of the bundle")
	}
	return nil
}

// Coverage is what checking a report over windows needs that the bundle
// does not carry: the holder's checkpoint key, obtained independently, and
// the witness directory when the agreement names witnesses (every window's
// final checkpoint must then carry a receipt that verifies under it).
type Coverage struct {
	HolderCheckpointKey string
	Witnesses           []evidencebook.WitnessRow
}

func (c Coverage) check() error {
	if c.HolderCheckpointKey == "" {
		return refusal("coverage needs the holder's checkpoint key, obtained independently of the bundle")
	}
	return nil
}

// Wording is an aac.wording-pack/v0 wording pack as distributed: its exact
// text and the lowercase hex SHA-256 of its UTF-8 bytes (wording_sha256).
// Build checks the one against the other, and the pack's shape.
type Wording struct {
	Pack   string
	SHA256 string
}

// contractReportExtension is the block that opts a Result root into the
// contract report; it carries nothing.
const contractReportExtension = "contract-report/v1"

// outcomesLayoutID is the viewer's Outcomes layout, which a wording pack
// selects by id or by the "lines" grouping.
const outcomesLayoutID = "aac.contract-report.outcomes/v1"

// selectsContractReport reports whether the page's bundle carries a block the
// viewer draws the contract report from.
func selectsContractReport(value map[string]interface{}) bool {
	extensions, _ := value["extensions"].(map[string]interface{})
	_, contract := extensions[contractReportExtension]
	_, outcome := extensions["outcome-report/v1"]
	return contract || outcome
}

// citesConversation reports whether a claim cites a case of the set: the
// conversations the Outcomes page counts.
func citesConversation(claims []evidenceresult.Claim, set *CaseSetCoverage) bool {
	if set == nil {
		return false
	}
	cases := make(map[string]bool, len(set.Cases))
	for _, line := range set.Cases {
		cases[line.Record] = line.Record != ""
	}
	for _, claim := range claims {
		for _, id := range claim.Evidence {
			if cases[id] {
				return true
			}
		}
	}
	return false
}

// claimsPlaceByConversation reports whether the claims have the shape the
// Outcomes layout places: one contract, each claim "<conversation>::<rule>",
// no rule twice in a conversation. Claims of any other shape get the viewer's
// generic page, which shows no mark. The calibration of that contract
// ("<name>-calibration@1") is drawn apart, as the viewer pairs it.
func claimsPlaceByConversation(claims []evidenceresult.Claim) bool {
	contracts, seen := map[string]bool{}, map[[2]string]bool{}
	for _, claim := range claims {
		if claim.Type != "calibration" {
			contracts[claim.ContractRef] = true
		}
	}
	if len(contracts) != 1 {
		return false
	}
	paired := ""
	for ref := range contracts {
		if at := strings.LastIndex(ref, "@"); at > 0 {
			paired = ref[:at] + "-calibration@1"
		}
	}
	for _, claim := range claims {
		if claim.Type == "calibration" && claim.ContractRef == paired {
			continue
		}
		conversation, _, found := strings.Cut(claim.ID, "::")
		key := [2]string{conversation, claim.RequirementRef}
		if claim.Type != evidenceresult.TypeRequirement || !contracts[claim.ContractRef] || !found || conversation == "" || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

// The forms a Result root takes (Page.Form).
const (
	// FormPayload: the Result is a disclosed member of the root.
	FormPayload = evidenceresult.FormPayload
	// FormBook: the root's disclosed agent_input is an evidence_result
	// record header whose statement is the Result.
	FormBook = evidenceresult.FormBook
)

// The labels of a bundle's verification (Page.Verification).
const (
	VerificationPass = "pass"
	// VerificationClosureWithheld: the bundle declares records of its
	// closure missing; the claims citing them count as unsupported.
	VerificationClosureWithheld = "graph_closure withheld"
	// VerificationFailed: a diagnostic page was built from a bundle whose
	// verification failed.
	VerificationFailed = "failed"
)

// Page is a built report: what Build established about the bundle, and the
// page itself. HTML is nil when the bundle verified but the page gate
// refused it; the rest is still filled in.
type Page struct {
	// Root is the Result's record id; Form is FormPayload or FormBook;
	// Member is the disclosed member carrying the Result.
	Root, Form, Member string
	Card               string
	Draft              bool
	// Claims counts the Result's claims; UnsupportedClaims those whose cited
	// evidence is not all in the bundle, which the page shows unsupported,
	// never met.
	Claims, UnsupportedClaims int
	// Records counts the records the bundle holds and RecordsVerified those
	// whose capsule verifies on its own (the denominator and numerator of the
	// status line).
	Records, RecordsVerified int
	// Diagnostic marks a page built under View.Diagnostic from a bundle that
	// does not verify; DiagnosticReasons says what kept it from VALID.
	Diagnostic        bool
	DiagnosticReasons []string
	ContractRefs      []string
	// BundleDigest is the digest of the bundle the page embeds, with its
	// card and header blocks.
	BundleDigest string
	// Verification is VerificationPass, VerificationClosureWithheld or, on a
	// diagnostic page, VerificationFailed.
	Verification string
	// Verdict is `verify --bundle`'s verdict on the embedded bundle (VALID,
	// INCOMPLETE or INVALID); UnmetClaims names the claims that kept it
	// from VALID.
	Verdict     string
	UnmetClaims []string
	// ContractRef and ContractSHA256 name the View's Contract, when it has
	// one; Tiers is the tier of each requirement_ref the Result's claims
	// cite under ContractRef ("" when the contract names none).
	ContractRef, ContractSHA256 string
	Tiers                       map[string]string
	HTML                        []byte
	// IgnoredReceipts are the exchange capsule ids of View.Receipts entries
	// no deal of the report cites, in the order given. Such a receipt is
	// neither carried, held nor not closed (a node hands over every exchange it holds,
	// and the report's window decides which became deals), so a caller that
	// meant to carry one reads it here: an id that is not a deal's is
	// otherwise indistinguishable from a deal the caller handed nothing for.
	IgnoredReceipts []string
	// UncarriedReceipts are the receipts the page was built without: each
	// deal has no receipt, and a caller says so and does not report the build
	// as complete.
	UncarriedReceipts []UncarriedReceipt
	// Coverage is what Build's check of a report over windows found, when
	// View.Coverage asked for it: the range and the windows proved.
	Coverage *evidencebook.ReportCoverage
	// CaseSet is what Build's check of a report over a case set found, when
	// View.CaseSet asked for it: every case's line.
	CaseSet *CaseSetCoverage
	// CaseDays is the page setting `caseDays` (CaseDays), set for a report
	// over a case set only: case_bundle record id to the UTC day of the
	// case's first source row.
	CaseDays map[string]string

	bundle map[string]interface{}
	// failure is what kept a diagnostic page's bundle from VALID, with the
	// class a refusal of it carries (Failure).
	failure error
	// worded is set when the page carries a wording layer; contracted when
	// it carries a contract.
	worded, contracted, charted, receipted, covered, cased bool
	// settlement marks a settlement report, which gets no permalink.
	settlement bool
}

// Build verifies bundle, a held and disclosed Evidence Bundle (JSON) whose
// root is a sealed Evidence Result v0, and renders it under view.
//
// Every refusal of the bundle (including one that does not decode), its
// root or the view is an ErrRefused, and nothing is rendered; under
// View.Diagnostic a bundle that fails verification is not refused but rendered
// as a marked diagnostic page (Page.Diagnostic, Page.Failure), provided its
// root record still verifies on its own and carries a Result in a member
// whose disclosure matches its commitment (the root gate reads nothing
// else). Every page passes checkPage before it is
// returned. When all of those pass but the bundle is not VALID by
// `verify --bundle`'s verdict, Build returns the Page with no HTML and the
// page gate's error, so a caller can still report what it found.
func Build(bundle []byte, view View) (*Page, error) {
	if i := sort.SearchStrings(cards, view.Card); i >= len(cards) || cards[i] != view.Card {
		return nil, refusef("card must be one of %s (the contract's profile set); got %q", strings.Join(cards, ", "), view.Card)
	}
	if view.Presentation != nil {
		if err := view.Presentation.check(); err != nil {
			return nil, err
		}
	}
	if view.CaseSet != nil {
		if err := view.CaseSet.check(); err != nil {
			return nil, err
		}
		if view.Coverage != nil {
			return nil, refusal("a report is over windows (coverage) or over case books (case set), not both")
		}
		if view.Diagnostic {
			return nil, refusal("a diagnostic page carries no case set: a report whose bundle fails has no checked case")
		}
	}
	if view.Coverage != nil {
		if err := view.Coverage.check(); err != nil {
			return nil, err
		}
		if view.Diagnostic {
			return nil, refusal("a diagnostic page carries no coverage: a report whose bundle fails has no checked range")
		}
	}
	var wording *emitter.Wording
	wordedTitle, outcomesLayout := false, false
	if view.Wording != nil {
		wording = &emitter.Wording{Pack: view.Wording.Pack, SHA256: view.Wording.SHA256}
		entries, err := emitter.CheckWordingPack(*wording)
		if err != nil {
			return nil, refusal("wording: " + err.Error())
		}
		// The page ignores a calendar.* or lane.* key its views do not read,
		// with no sign that it did, so such a pack is refused
		// (evidencebook#1821).
		if unread := emitter.UnreadReportViewKeys(entries); len(unread) > 0 {
			return nil, refusef("wording: wording pack carries keys the report views do not read (check the spelling): %s", quotedList(unread))
		}
		wordedTitle = entries[emitter.WordingTitleKey] != ""
		outcomesLayout = entries["layout.grouping"] == "lines" || entries["layout.id"] == outcomesLayoutID
	}
	var contract checkedContract
	if view.Contract != nil {
		var err error
		if contract, err = checkContract(*view.Contract); err != nil {
			return nil, err
		}
	}
	value, err := cli.DecodeBundleJSON(bundle)
	if err != nil {
		return nil, refusedBy{err}
	}
	// An x-deal-v1 deal seals no Result (evidencebook#485): its page reads
	// the deal's v1 report, which a v1 bundle names under this extension.
	if extensions, _ := value["extensions"].(map[string]interface{}); extensions != nil {
		if _, v1 := extensions[dealV1Extension]; v1 {
			return nil, refusef("the bundle is an %s deal's, which seals no Evidence Result: render its v1 deal report (%s sealed_report) instead", dealV1Extension, dealV1Extension)
		}
	}
	// Verify first, then gate the root, then decorate, then render: nothing
	// is rendered until everything before it has passed. A diagnostic page
	// goes on past a verification failure, keeping what failed.
	var reasons []string
	var failure error
	// The root gate reads this verification too: only the per-record results
	// and disclosure statuses, which VerifyBundleForPage leaves unchanged.
	verified := aacbundle.VerifyBundleWithOptions(value, aacbundle.Options{CandidateKeys: view.ProducerKeys})
	verification, err := acceptHeldVerification(verified)
	if err != nil {
		if !view.Diagnostic {
			return nil, err
		}
		reasons = append(reasons, err.Error())
		failure = cli.Hint(cli.ErrBundleInvalid, err.Error())
		verification = VerificationFailed
	}
	root, err := resultRootFrom(value, verified)
	if err != nil {
		return nil, err
	}
	checked, err := resultplugin.CheckResult(root.document, "", resultRecords(value, verified.Disclosures))
	if err != nil {
		return nil, refusef("root %s carries a Result that cannot be rendered: %s", root.id, cli.SafeError(err))
	}
	// The book's own verifier, read once for every check below. A failed
	// record signature makes the bundle INVALID whatever else was asked for,
	// so what those options would check is left out and the page gate gives
	// the verdict.
	book, bookErr := evidencebook.VerifyBundle(bundle)
	signatureFailed := !view.Diagnostic && refusedForRecordSignatures(bookErr)
	if signatureFailed {
		view.Receipts, view.Coverage, view.CaseSet = nil, nil, nil
	}
	var receipts checkedReceipts
	if view.Receipts != nil {
		if view.Diagnostic {
			return nil, refusal("receipts: a diagnostic page carries none")
		}
		// A claim's deal is read from the headers the book's verifier
		// checked; a bundle it refuses picks no receipt by a prefix instead.
		if bookErr != nil {
			return nil, refusal("receipts: the bundle's records do not verify as an evidence bundle, so the subjects its claims cite cannot be read, and no receipt is filed by a claim id's prefix instead: " + bookErr.Error())
		}
		if receipts, err = checkReceiptsWithKeys(view.Receipts, checked.Claims, book.Records, view.ProducerKeys, exchangePayloadIDs(value, verified.Disclosures), meshPaymentRecords(value, verified.Disclosures)); err != nil {
			return nil, err
		}
		if view.Receipts.RequireStates {
			if err := receipts.requireStates(); err != nil {
				return nil, err
			}
		}
	}
	var tiers map[string]string
	if view.Contract != nil {
		if tiers, err = contract.against(checked.Contracts, root.document); err != nil {
			return nil, err
		}
	}
	if root.form == FormBook && !signatureFailed {
		// The book's own verifier checks the header the record commits and
		// the checkpoint under which it sits.
		if bookErr != nil {
			if !view.Diagnostic {
				return nil, refusal("the bundle does not verify as an evidence-book bundle: " + bookErr.Error())
			}
			reasons = append(reasons, "the bundle does not verify as an evidence-book bundle: "+bookErr.Error())
			failure = cli.Hint(cli.ErrBundleInvalid, reasons[len(reasons)-1])
		} else {
			verifiedRoot := false
			for _, r := range book.Records {
				verifiedRoot = verifiedRoot || (r.RecordID == root.id && r.HeaderVerified && r.CapsuleOK && book.Covers(r.Seq))
			}
			if !verifiedRoot {
				if !view.Diagnostic {
					return nil, refusef("root %s's disclosed header does not verify against its record, or the record is not under the bundle's checkpoint; nothing was rendered", root.id)
				}
				reasons = append(reasons, "the Result root's disclosed header does not verify against its record, or the record is not under the bundle's checkpoint")
				failure = cli.Hint(cli.ErrBundleInvalid, reasons[len(reasons)-1])
			}
		}
	}
	// A diagnostic page is for a bundle `verify --bundle` does not call VALID.
	diagnostic := false
	if view.Diagnostic {
		if diagnostic = len(reasons) > 0 || cli.PageGateWithKeys(value, view.ProducerKeys, nil) != nil; !diagnostic {
			return nil, refusal("diagnostic: this bundle verifies, so it gets a report page and no diagnostic one; build it without the diagnostic option")
		}
	}
	cardBlock := map[string]interface{}{"card": view.Card}
	if view.Draft {
		cardBlock["draft"] = true
	}
	if diagnostic {
		cardBlock["diagnostic"] = true
		// A bundle that already carries this same card block (without the
		// mark) gets the mark added; a different block still refuses.
		if extensions, _ := value["extensions"].(map[string]interface{}); extensions != nil {
			if existing, present := extensions[presentation.CardExtension]; present {
				plain := map[string]interface{}{"card": view.Card}
				if view.Draft {
					plain["draft"] = true
				}
				have, _ := json.Marshal(existing)
				want, _ := json.Marshal(plain)
				if bytes.Equal(have, want) {
					delete(extensions, presentation.CardExtension)
				}
			}
		}
	}
	if err = setExtension(value, presentation.CardExtension, cardBlock); err != nil {
		return nil, err
	}
	if view.Presentation != nil {
		if err = setExtension(value, presentation.PresentationExtension, view.Presentation.block()); err != nil {
			return nil, err
		}
	}
	if view.ContractReport {
		if err = setExtension(value, contractReportExtension, map[string]interface{}{}); err != nil {
			return nil, err
		}
	}
	// The charts are stated from the dataset of a verified, gated Result.
	var charts []json.RawMessage
	if len(view.Charts) > 0 {
		dataset, err := chartspec.DatasetOf(value)
		if err != nil {
			return nil, refusal("charts: " + err.Error())
		}
		if charts, err = fillCharts(view.Charts, dataset); err != nil {
			return nil, err
		}
	}
	requirements := make([]string, len(checked.Claims))
	for i, claim := range checked.Claims {
		requirements[i] = claim.RequirementRef
	}
	settlement := settlementPage(view.Card, checked.Contracts, requirements, disclosedPayloads(value, verified.Disclosures))
	if view.OwnerPage && !settlement {
		return nil, refusal("owner page: only a settlement report has one")
	}
	if len(view.Exchanges) > 0 && !view.OwnerPage {
		return nil, refusal("exchanges are listed on the owner's page alone")
	}
	if settlement && !view.OwnerPage {
		withoutRecords(value, root.id, root.member)
	}
	digest, err := aacbundle.BundleDigest(value)
	if err != nil {
		return nil, err
	}
	page := &Page{
		Root: root.id, Form: root.form, Member: root.member, Card: view.Card, Draft: view.Draft,
		Claims: len(checked.Claims), UnsupportedClaims: unsupportedClaims(value, checked.Claims), ContractRefs: checked.Contracts,
		Diagnostic: diagnostic, DiagnosticReasons: reasons,
		BundleDigest: digest, Verification: verification, bundle: value, worded: view.Wording != nil, contracted: view.Contract != nil, charted: len(charts) > 0, receipted: view.Receipts != nil, covered: view.Coverage != nil, cased: view.CaseSet != nil,
		IgnoredReceipts:   receipts.ignored,
		UncarriedReceipts: receipts.uncarried,
		settlement:        settlement,
	}
	if view.Contract != nil {
		page.ContractRef, page.ContractSHA256, page.Tiers = contract.ref, view.Contract.SHA256, tiers
	}
	if view.Coverage != nil {
		// Checked here, from the bundle the page embeds, as the verdict is:
		// the banner is never the caller's word.
		coverage, err := evidencebook.VerifyReportCoverage(bundle, evidencebook.CoverageOptions{CheckpointKey: view.Coverage.HolderCheckpointKey, Witnesses: view.Coverage.Witnesses, ProducerKeys: rawKeys(view.ProducerKeys)})
		if err != nil {
			return nil, refusal("coverage: " + err.Error())
		}
		if len(coverage.Findings) > 0 {
			texts := make([]string, len(coverage.Findings))
			for i, f := range coverage.Findings {
				texts[i] = f.Text
			}
			return nil, refusal("the report does not cover its range, so no page was rendered: " + strings.Join(texts, "; "))
		}
		page.Coverage = &coverage
	}
	if err := checkCaseSetView(bundle, view, page); err != nil {
		return nil, err
	}
	// The bundle is judged as `verify --bundle` reads it from a file.
	if reread, err := json.Marshal(value); err == nil {
		if judged, err := cli.DecodeBundleJSON(reread); err == nil {
			verdict, _, claims, _ := cli.AssessBundleWithKeys(judged, nil, view.ProducerKeys, nil)
			page.Verdict = verdict
			page.Records, page.RecordsVerified = countRecords(judged, claims)
			// cli.UnmetClaims falls back to a failure message when no claim
			// failed, which a VALID bundle must not report.
			if verdict != "VALID" {
				page.UnmetClaims = cli.UnmetClaims(claims)
			}
		}
	}
	// A page is written only when it can stand behind what it shows: the
	// bundle must be VALID by `verify --bundle`'s own verdict, which also
	// checks every record's signature and the checkpoint's.
	if err := cli.PageGateWithKeys(value, view.ProducerKeys, nil); err != nil {
		if !diagnostic {
			return page, err
		}
		page.DiagnosticReasons = append(page.DiagnosticReasons, cli.SafeError(err))
		// The page gate's own error carries the class `verify --bundle`
		// gives the bundle (INCOMPLETE or INVALID); the hints above stand in
		// only when the gate did not refuse.
		failure = err
	} else if signatureFailed {
		return nil, refusal("the bundle does not verify as an evidence-book bundle: " + bookErr.Error())
	}
	if diagnostic {
		page.Verification = VerificationFailed
	}
	page.failure = failure
	options := emitter.OfflineOptions{Audience: "*", Wording: wording, CoreRuntimeSHA256: pageruntime.SHA256, Pack: packable(value, emitter.MaxPackedBundleBytes)}
	if view.Contract != nil {
		options.Contract = &emitter.Contract{Text: view.Contract.Text, SHA256: view.Contract.SHA256}
	}
	options.Charts = charts
	// A page that would not show the mark is refused rather than written
	// without it (#2420).
	if view.Demo && !(view.Card == "outcome" && !diagnostic && outcomesLayout && selectsContractReport(value) &&
		citesConversation(checked.Claims, page.CaseSet) && claimsPlaceByConversation(checked.Claims)) {
		return nil, refusal("This page cannot show the sample-data mark: only an Outcomes page over a case set with conversations does. Nothing was built.")
	}
	options.Demo = view.Demo
	// A bundle carries no ML-DSA key: the page checks with the keys this
	// build was trusted with and says the page's writer supplied them.
	options.CandidateKeys = pageRecordKeys(view.ProducerKeys, value)
	options.VerifierHint = view.VerifierHint
	// Each case's first-source day, derived from the checked case set
	// (evidencebook#1227); the page draws a conversation under it
	// (capsule-viewer#828).
	options.CaseDays = page.CaseDays
	// A report page is made to send, sealed or draft: its times read the same
	// in every reader's zone, named UTC (capsule-viewer
	// docs/design/receipt-presentation.md R6, evidencebook#1170). Always the
	// sent form; the runtime never infers it.
	options.TrustCopy = "shared"
	// The owner's page is never sent: it must not say names are left out.
	if view.OwnerPage {
		options.TrustCopy = "private"
	}
	if view.Receipts != nil {
		options.Modules = append([]emitter.Module(nil), view.Receipts.Modules...)
		options.Receipts, options.ReceiptsWithheld, options.ReceiptsNotClosed = receipts.texts, receipts.withheld, receipts.notClosed
		options.ReceiptDeals = receipts.deals
		options.ReceiptsUnsealed = receipts.unsealed
		if options.ReceiptsWithheld == nil {
			options.ReceiptsWithheld = []string{}
		}
	}
	// The viewer draws every notice it is given, so only one is set: a
	// diagnostic page carries no verified banner.
	switch {
	case diagnostic:
		options.Notices = &emitter.Notices{Diagnostic: true}
	case page.Coverage != nil:
		options.Notices = &emitter.Notices{Coverage: coverageNotice(*page.Coverage, len(view.Coverage.Witnesses) > 0)}
	case page.CaseSet != nil:
		notice := caseSetNotice(*page.CaseSet, view.Contract)
		if notice.NotCarried > 0 {
			notice.FetchEndpoint = view.FetchEndpoint
		}
		options.Notices = &emitter.Notices{CaseSet: notice}
	}
	// The emitter's Title wins over the pack's page.title, so it is set only
	// when the pack names none; a diagnostic notice's title wins over both.
	if !diagnostic && !wordedTitle {
		options.Title = headerTitle(value)
	}
	html, err := emitter.BuildOfflineHTML(value, pageruntime.IIFE, options)
	if err != nil {
		return nil, err
	}
	switch {
	case view.OwnerPage:
		html, err = withPageNotice(html, pageNotice(ownerPageNotice, view.Exchanges, true))
	case settlement && len(receipts.texts) > 0:
		html, err = withPageNotice(html, pageNotice(sharedPageReceiptsNotice, nil, false))
	case settlement:
		html, err = withPageNotice(html, pageNotice(sharedPageNotice, nil, false))
	}
	if err != nil {
		return nil, err
	}
	// Nothing is published that fails the checks every page must pass.
	if err := checkPage(html, charts); err != nil {
		return nil, err
	}
	page.HTML = []byte(html)
	return page, nil
}

// headerTitle is the title of the presentation/v1 block the bundle carries,
// the one the page's header is drawn from, or "" when it names none. It is the
// document <title> a browser tab shows (capsule-viewer#1080).
func headerTitle(bundle map[string]interface{}) string {
	extensions, _ := bundle["extensions"].(map[string]interface{})
	block, _ := extensions[presentation.PresentationExtension].(map[string]interface{})
	title, _ := block["title"].(string)
	if strings.TrimSpace(title) == "" {
		return ""
	}
	return title
}

// Failure is, for a diagnostic page, the error the same bundle would have been
// refused with: a caller that writes the page still ends in this failure, so
// a diagnostic page is never mistaken for a success. It is nil for any other
// page.
func (p *Page) Failure() error {
	if !p.Diagnostic {
		return nil
	}
	return p.failure
}

// Permalink is a viewer link over the same bundle the page embeds, so both
// carriers hold identical bytes; base is the viewer's bundle URL, the
// public verifier's when empty. A draft page gets none, nor does a page with
// a wording layer or a contract, which the permalink would not carry.
func (p *Page) Permalink(base string) (string, error) {
	if p.Draft {
		return "", refusal("a draft page gets no permalink")
	}
	if p.Diagnostic {
		return "", refusal("a diagnostic page gets no permalink")
	}
	if p.HTML == nil {
		return "", refusal("no page was rendered, so there is no permalink")
	}
	if p.worded {
		return "", refusal("a page with a wording layer gets no permalink: the permalink carries the bundle alone, and the viewer would show its own words")
	}
	if p.charted {
		return "", refusal("a page with charts gets no permalink: the permalink carries the bundle alone, and the viewer would draw none of them")
	}
	if p.contracted {
		return "", refusal("a page with a contract gets no permalink: the permalink carries the bundle alone, and the viewer would draw every tier undecided")
	}
	if p.receipted {
		return "", refusal("a page with receipts gets no permalink: the permalink carries the bundle alone, and the viewer would draw no receipt")
	}
	if p.covered {
		return "", refusal("a page with coverage gets no permalink: the permalink carries the bundle alone, and the viewer would state no range")
	}
	if p.settlement {
		return "", refusal("a settlement report gets no permalink: the permalink carries the bundle alone, and the viewer would say nothing about what it leaves out")
	}
	if p.cased {
		return "", refusal("a page over case books gets no permalink: the permalink carries the bundle alone, and the viewer would state no case")
	}
	fragment, err := aacbundle.EncodeFragment(p.bundle)
	if err != nil {
		return "", err
	}
	decoded, err := aacbundle.DecodeFragment(fragment)
	if err != nil {
		return "", err
	}
	if _, ok := decoded.(map[string]interface{}); !ok {
		return "", errors.New("permalink fragment did not round-trip")
	}
	if base == "" {
		base = cli.DefaultBundleURL
	}
	link := strings.TrimRight(base, "#") + "#" + fragment
	if len(link) > permalinkMaxLength {
		return "", refusef("this bundle makes a permalink of %.1f MiB, longer than the %.1f MiB a browser takes in an address (the viewer plans for no more); a bundle this large is read from the offline page, which holds the same bundle", float64(len(link))/(1<<20), float64(permalinkMaxLength)/(1<<20))
	}
	return link, nil
}

// permalinkMaxLength is the longest permalink the viewer plans for
// (capsule-viewer's FragmentURLMaxLength, 1 MiB, the smallest limit among the
// major browsers). A bundle may be far larger than that (evidencebook#1224),
// so its link is refused rather than minted; a test lowers it.
var permalinkMaxLength = emitter.FragmentURLMaxLength

// coveragePasses says whether an interval-coverage or membership claim lets the
// page gate decide. A checkpoint with no signature makes the verifier withhold
// both claims with the one finding checkpoint_unverified; that bundle is not
// invalid but INCOMPLETE, which the page gate names with cli.ErrPartial (a page
// is drawn from it only as a diagnostic), so it is not refused here as a
// bundle that does not verify. Any other withheld claim, or another finding,
// still refuses.
func coveragePasses(c aacbundle.ClaimResult) bool {
	if c.Status == "pass" {
		return true
	}
	return c.Status == "withheld" && len(c.Findings) == 1 && c.Findings[0] == "checkpoint_unverified"
}

// acceptHeldVerification is the acceptance rule: interval coverage and
// per-record membership must pass, and no disclosed member may mismatch;
// graph_closure may be withheld (the bundle declares records of its closure
// missing -- the claims citing them then count as unsupported, never met),
// and the label says so. Anything else refuses.
func acceptHeldVerification(result aacbundle.VerificationResult) (string, error) {
	graph := result.GraphClosure.Status
	if (graph != "pass" && graph != "withheld") || !coveragePasses(result.IntervalCoverage) || !coveragePasses(result.PerRecordMembership) {
		return "", refusef("the bundle does not verify (graph_closure=%s, interval_coverage=%s, per_record_membership=%s); nothing was rendered", graph, result.IntervalCoverage.Status, result.PerRecordMembership.Status)
	}
	for _, d := range result.Disclosures {
		if d.Status == disclosure.Mismatch || d.Status == disclosure.Ineligible || d.Status == disclosure.NoCommittedDigest {
			return "", refusef("the bundle does not verify: disclosed %s of %s is %s; nothing was rendered", d.Member, d.CapsuleID, d.Status)
		}
	}
	if graph == "withheld" {
		return VerificationClosureWithheld, nil
	}
	return VerificationPass, nil
}

// The book-log record types whose disclosed header stands for the capsule
// it names as its subject.
const (
	recordTypePublished  = "published_capsule"
	recordTypeBackfilled = "backfilled_entry"
)

// resultRoot is what the root gate establishes: which disclosed member of
// the root carries the Result, in which form, and the document itself.
type resultRoot struct {
	id       string
	member   string
	form     string // FormPayload | FormBook
	document map[string]interface{}
}

// dealV1Extension is the bundle extension an x-deal-v1 deal's bundle
// carries (docs/design/461-deal-profile.md §2.3, §9): the record version's
// name, xdealv1.Profile.
const dealV1Extension = "x-deal-v1"

// resultRootOf is resultRootFrom under the bundle's own verification, for a
// caller that holds none. The gate reads only the per-record results and the
// disclosure statuses, which bundle.VerifyBundleForPage leaves as
// VerifyBundle gives them, so the plain verification suffices.
func resultRootOf(value map[string]interface{}) (resultRoot, error) {
	return resultRootFrom(value, aacbundle.VerifyBundle(value))
}

// resultRootFrom is agent-action-capsule's root gate (evidenceresult.RootOf,
// which owns the decision) under verified, the caller's verification of
// value: the root carries the one Result the page is built on, and no other
// verified member of the bundle (the root's other member, or any other
// record) carries one, so what the report renders is never a matter of
// which Result was found first. Only records whose identity verified and
// members whose disclosure matched are read. Its refusals are the report's
// own wording over the gate's typed refusal.
func resultRootFrom(value map[string]interface{}, verified aacbundle.VerificationResult) (resultRoot, error) {
	// A bundle that discloses nothing omits disclosures (agent-action-capsule's
	// producer writes none, and its verifier reads the absent member as
	// empty); the gate takes that for a malformed bundle
	// (agent-action-capsule#788), so it is given the empty object the
	// verifier read, and the root is refused for what it discloses.
	if _, present := value["disclosures"]; !present {
		shallow := make(map[string]interface{}, len(value)+1)
		for k, v := range value {
			shallow[k] = v
		}
		shallow["disclosures"] = map[string]interface{}{}
		value = shallow
	}
	root, err := evidenceresult.RootOf(value, verified)
	if err == nil {
		return resultRoot{id: root.CapsuleID, member: root.Member, form: root.Form, document: root.Document}, nil
	}
	var refused *evidenceresult.RootError
	if !errors.As(err, &refused) {
		return resultRoot{}, refusedBy{err}
	}
	return resultRoot{}, rootRefusal(refused, verified)
}

// rootRefusal words the root gate's refusal for the report; verified is the
// verification the gate ran under, which says why a disclosed member of the
// root was not read.
func rootRefusal(e *evidenceresult.RootError, verified aacbundle.VerificationResult) error {
	id := e.CapsuleID
	notSealed := "root " + id + " is not a sealed Evidence Result v0: "
	switch e.Kind {
	case evidenceresult.RootBundleMalformed:
		return refusal("the bundle carries no records list, or a disclosures member that is not an object, so it has no root to read; nothing was rendered")
	case evidenceresult.RootNotSupplied:
		return refusef("root %s is not among the bundle's records; nothing was rendered", id)
	case evidenceresult.RootFailedVerification:
		return refusef("root %s does not verify, so no Result it carries is read; nothing was rendered", id)
	case evidenceresult.RootBothMembers:
		return refusef("root %s carries a Result in both its agent_output and its agent_input; a report is rooted on exactly one Result document; nothing was rendered", id)
	case evidenceresult.RootSecondCarrier:
		other := e.Carriers[0]
		return refusef("the bundle carries two Result documents: root %s and record %s (its %s); a report is rooted on exactly one Result, so build the bundle on the one it reports, with a closure that reaches no other; nothing was rendered", id, other.CapsuleID, other.Member)
	case evidenceresult.RootStatementMissing:
		return refusef("root %s is an evidence_result record whose header carries no statement object; nothing was rendered", id)
	case evidenceresult.RootNotResult:
		n := e.NotResult
		if n == nil {
			n = &evidenceresult.NotResult{Reason: evidenceresult.NoCarrier}
		}
		switch n.Reason {
		case evidenceresult.NothingDisclosed:
			// The gate reads a member only when its disclosure matched: a
			// member the bundle discloses but the verifier did not match is
			// named for that, not as withheld.
			for _, d := range verified.Disclosures {
				if d.CapsuleID != id || d.Status == disclosure.Match || d.Status == "withheld" {
					continue
				}
				switch {
				case d.Member == "" && d.Status == disclosure.Mismatch:
					// The verifier names no member when the root's disclosure
					// entry is not an object.
					return refusal(notSealed + "the bundle's disclosure entry for it is not an object, so no Result it carries is read")
				case d.Member == "agent_output" || d.Member == "agent_input":
					return refusef(notSealed+"its disclosed %s does not match its commitment (%s), so no Result it carries is read", d.Member, d.Status)
				}
			}
			return refusal(notSealed + "the bundle discloses nothing for it (build the bundle with disclose, not bundle)")
		case evidenceresult.OtherRecordType:
			if n.HeaderMember == evidenceresult.RecordHeaderMember {
				return refusef(notSealed+"it is a book record of record_type %q, not %q", n.RecordType, evidencebook.RecordTypeEvidenceResult)
			}
			return refusef(notSealed+"its %s is a book record header of record_type %q, not %q", n.HeaderMember, n.RecordType, evidencebook.RecordTypeEvidenceResult)
		case evidenceresult.OtherDocument:
			return refusef(notSealed+"its %s is a %s document", n.Member, n.SpecVersion)
		}
		return refusef(notSealed+"no disclosed member carries an %s document or an %s record header", evidenceresult.Version, evidencebook.RecordTypeEvidenceResult)
	}
	return refusedBy{e}
}

// resultRecords is the records a Result rooted in the bundle is checked
// against (evidenceresult.Record): every record the bundle carries, keyed by
// its capsule_id, the id a Result cites it by, with its disclosed agent_input
// as the payload, or withheld. This is the record set capsule-cli's `result
// build` seals a Result against (every Capsule in the log, keyed by its
// Capsule ID, with its agent_input or withheld), but over the records this
// bundle carries, which are the Result's closure and may be fewer than the
// producer's log. A close claim's state is read from the links of every
// record supplied, cited or not, so none the bundle carries is left out. A
// copy that withholds a calibration summary or a Close is refused by the
// gate's own rule (Evidence Result section 4.1: a withheld summary is not
// its one summary, a withheld Close's state cannot be recomputed); a
// withheld rating is not. A disclosure
// counts only when the bundle verifier matched it to its commitment, so a
// diagnostic page, which goes on past a failed verification, never reads a
// mismatched payload as disclosed.
func resultRecords(value map[string]interface{}, checked []aacbundle.DisclosureResult) []evidenceresult.Record {
	matched := make(map[string]bool)
	for _, d := range checked {
		if d.Member == "agent_input" && d.Status == disclosure.Match {
			matched[d.CapsuleID] = true
		}
	}
	disclosures, _ := value["disclosures"].(map[string]interface{})
	var records []evidenceresult.Record
	for _, raw := range asSlice(value["records"]) {
		record, _ := raw.(map[string]interface{})
		id, _ := record["capsule_id"].(string)
		members, _ := disclosures[id].(map[string]interface{})
		if payload, disclosed := members["agent_input"]; disclosed && matched[id] {
			records = append(records, evidenceresult.Record{Digest: id, Payload: payload})
		} else {
			records = append(records, evidenceresult.Record{Digest: id, Withheld: true})
		}
	}
	return records
}

// exchangePayloadIDs maps each exchange record of the bundle to the capsule
// id of its payload, the id a node names the capsule it serves a deal's
// receipt by (the book record's own id is the id the Result cites). Only a
// payload the bundle verifier matched to its commitment counts, and only an
// exchange capsule (model_attestation.compute_attestation["x-mesh-poc-v1"],
// the evaluator's exchange kind): the payloads of a deal's observations and
// settlement legs name capsules no receipt is fetched by.
func exchangePayloadIDs(value map[string]interface{}, checked []aacbundle.DisclosureResult) map[string]string {
	ids := make(map[string]string)
	for id, payload := range disclosedPayloads(value, checked) {
		// The evaluator's classification (inference_deals.py _kind): a
		// capsule that is also an observation or a settlement leg is that, not
		// an exchange.
		if _, isExchange := computeAttestation(payload)[exchangeKind].(map[string]interface{}); !isExchange || isPaymentRecord(payload) {
			continue
		}
		if capsuleID, _ := payload["capsule_id"].(string); capsuleID != "" {
			ids[id] = capsuleID
		}
	}
	return ids
}

// meshPaymentRecords are the records of the bundle whose disclosed payload is a
// Mesh payment observation or settlement leg.
func meshPaymentRecords(value map[string]interface{}, checked []aacbundle.DisclosureResult) map[string]bool {
	ids := make(map[string]bool)
	for id, payload := range disclosedPayloads(value, checked) {
		if isPaymentRecord(payload) {
			ids[id] = true
		}
	}
	return ids
}

func isPaymentRecord(payload map[string]interface{}) bool {
	_, isObservation := computeAttestation(payload)["x-mesh-settlement-v1"].(map[string]interface{})
	_, isLeg := payload["settlement"].(map[string]interface{})
	return isObservation || isLeg
}

func computeAttestation(payload map[string]interface{}) map[string]interface{} {
	attestation, _ := payload["model_attestation"].(map[string]interface{})
	compute, _ := attestation["compute_attestation"].(map[string]interface{})
	return compute
}

// disclosedPayloads maps each record of the bundle whose disclosed payload
// matched its commitment to that payload.
func disclosedPayloads(value map[string]interface{}, checked []aacbundle.DisclosureResult) map[string]map[string]interface{} {
	matched := make(map[string]bool)
	for _, d := range checked {
		if d.Member == "agent_input" && d.Status == disclosure.Match {
			matched[d.CapsuleID] = true
		}
	}
	disclosures, _ := value["disclosures"].(map[string]interface{})
	payloads := make(map[string]map[string]interface{})
	for _, raw := range asSlice(value["records"]) {
		record, _ := raw.(map[string]interface{})
		id, _ := record["capsule_id"].(string)
		members, _ := disclosures[id].(map[string]interface{})
		payload, _ := members["agent_input"].(map[string]interface{})
		if matched[id] && payload != nil {
			payloads[id] = payload
		}
	}
	return payloads
}

// exchangeKind is the compute_attestation member of a Mesh exchange capsule.
const exchangeKind = "x-mesh-poc-v1"

func asSlice(value interface{}) []interface{} {
	items, _ := value.([]interface{})
	return items
}

// unsupportedClaims counts the claims whose cited evidence does not all
// resolve in the bundle -- by a record's capsule_id (a book profile's own
// capsule is a record, cited by that id), or by the published capsule a
// disclosed header of a wrapper that carries it names as its subject. The
// viewer renders such a claim `unsupported`, never met; this only reports
// how many.
func unsupportedClaims(value map[string]interface{}, claims []evidenceresult.Claim) int {
	held := make(map[string]bool)
	// A record that carries its header inside its capsule discloses its own
	// members (agent_input is its payload), never a header.
	inline := make(map[string]bool)
	for _, raw := range asSlice(value["records"]) {
		if record, ok := raw.(map[string]interface{}); ok {
			id, _ := record["capsule_id"].(string)
			if id != "" {
				held[id] = true
			}
			// A claim cites an own capsule by its record id; the plain id
			// its header names as subject_ref is a correlation key only, as
			// the neutral viewer reads it.
			if _, ok := record[evidencebook.RecordHeaderMember]; ok {
				inline[id] = true
			}
		}
	}
	disclosures, _ := value["disclosures"].(map[string]interface{})
	for id, raw := range disclosures {
		if inline[id] {
			continue
		}
		members, _ := raw.(map[string]interface{})
		if header, ok := members["agent_input"].(map[string]interface{}); ok {
			subject, _ := header["subject_ref"].(string)
			recordType, _ := header["record_type"].(string)
			// A wrapper written before capsule-cli#236 carries its capsule as
			// payloads; an own_capsule is a record above, by its own id.
			if subject != "" && (recordType == recordTypePublished || recordType == recordTypeBackfilled) && len(asSlice(header["payload_commitments"])) > 0 {
				held[subject] = true
			}
		}
	}
	unsupported := 0
	for _, claim := range claims {
		supported := len(claim.Evidence) > 0
		for _, digest := range claim.Evidence {
			supported = supported && held[digest]
		}
		if !supported {
			unsupported++
		}
	}
	return unsupported
}

// setExtension records block under key, refusing to overwrite a different
// block already there: the embedded copy states one card and one header.
func setExtension(value map[string]interface{}, key string, block map[string]interface{}) error {
	extensions, _ := value["extensions"].(map[string]interface{})
	if extensions == nil {
		extensions = make(map[string]interface{})
	}
	if existing, present := extensions[key]; present {
		have, _ := json.Marshal(existing)
		want, _ := json.Marshal(block)
		if !bytes.Equal(have, want) {
			return refusef("the bundle already carries a different %s block (%s); build the report from a bundle without one, or pass what it states", key, have)
		}
	}
	extensions[key] = block
	value["extensions"] = extensions
	return nil
}

// rawKeys are the public keys of keys, as evidencebook.CoverageOptions takes
// the producer keys that resolve ML-DSA window records.
func rawKeys(keys []cosekey.Key) [][]byte {
	var raw [][]byte
	for _, k := range keys {
		raw = append(raw, k.Pub)
	}
	return raw
}

// packable reports whether a page may carry the bundle packed. A packed page
// inflates to at most limit bytes, so a larger bundle (a month of a book can
// pass 100 MB) is written plain. json.Marshal escapes no less than the JCS
// bytes the emitter packs, so its length is a safe measure.
func packable(bundle interface{}, limit int) bool {
	raw, err := json.Marshal(bundle)
	return err == nil && len(raw) <= limit
}

// recordKeys keeps, of keys, those a signature in value names: a page carries
// the keys that check its own records, never the rest of the profile's trust
// list, and a page over Ed25519 records carries none (actionstate#2566). It
// reads every COSE_Sign1 in the value, those inside JSON held as text and
// inside base64url text, as a case bundle is carried, too (#3110).
func pageRecordKeys(keys []cosekey.Key, value any) []cosekey.Key {
	named := make([]bool, len(keys))
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for _, member := range v {
				walk(member)
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		case string:
			if strings.HasPrefix(v, "{") {
				var inner any
				if json.Unmarshal([]byte(v), &inner) == nil {
					walk(inner)
				}
				return
			}
			// A case bundle is carried as base64url text.
			if raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(v, "=")); err == nil {
				var inner map[string]any
				if json.Unmarshal(raw, &inner) == nil {
					walk(inner)
					return
				}
			}
			data, err := hex.DecodeString(v)
			if err != nil || len(data) == 0 {
				return
			}
			var message cose.Sign1Message
			if message.UnmarshalCBOR(data) != nil {
				return
			}
			kid, _ := message.Headers.Protected[cose.HeaderLabelKeyID].([]byte)
			if key, found := cosekey.Select(kid, keys); found {
				for i := range keys {
					if keys[i].Alg == key.Alg && bytes.Equal(keys[i].Pub, key.Pub) {
						named[i] = true
					}
				}
			}
		}
	}
	walk(value)
	var kept []cosekey.Key
	for i, key := range keys {
		if named[i] {
			kept = append(kept, key)
		}
	}
	return kept
}

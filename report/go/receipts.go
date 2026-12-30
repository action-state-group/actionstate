// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/envelope"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// ReceiptModuleIDs returns the modules a page opens a plain deal receipt with:
// capsule-viewer's receipt modules for an x-deal-v0 copy, the owner's or a
// seller's (capsule-viewer go/receipt, the one receipt renderer,
// capsule-viewer#383), which the page runtime's RECEIPT_MODULE_IDS lists from
// capsule-viewer v0.26.0. A page carrying receipts with any other module
// would answer every "Open receipt" with "no module". A composed receipt is
// rooted at the composer's composition record, which names no exchange
// capsule, so there is nothing yet to bind it to its deal by: it is refused
// here until that binding exists (agent-action-capsule#674,
// capsule-viewer#353).
func ReceiptModuleIDs() []string {
	return append([]string(nil), receiptModuleIDs...)
}

var receiptModuleIDs = []string{
	"capsuleviewer.receipt.unilateral/v0",
	"capsuleviewer.receipt.seller/v0",
}

// Receipts are the deal receipts a contract report page carries
// (capsule-viewer#228, #351): the receipt modules the page opens them with and
// what the node says of each exchange (Receipt). The report never decides what the policy allows: the caller
// states it per receipt. Nil carries nothing, and the page is then the page
// built without the field. A deal of the Result no entry names says
// "Receipt not carried with this page", which is true of it: nothing was
// handed over. The exception is a deal whose cited records are all disclosed
// payment observations or settlement legs: it reads as having no receipt
// ("records_only").
//
// A claim's deal is its subject (subject convention v0, evidencebook#116
// design note section 4). When a record the claim cites is a member of a
// subject_root, the deal is that root's subject_id, read from the headers
// the bundle's verifier checked (evidencebook.SubjectsOfRecord). Otherwise
// it is the part of the claim id before "::". Receipts are refused on a
// Result none of whose claims has a deal, and on one whose claim cites
// members of two subjects. The page files each receipt line under the deal
// this package decides (capsule-viewer's receiptDeals), so this package owns
// the rule.
type Receipts struct {
	// Modules are the receipt modules the page carries, each a script and
	// its pins (capsule-viewer go/receipt's Module). Each manifest names one
	// of ReceiptModuleIDs(), at most once, and the emitter checks that it pins
	// the script and stylesheets. A carried bundle must satisfy one module's
	// requires.bundle_kind, requires.extensions.required, forbids.extensions
	// and forbids.profiles, as the page's module resolution reads them, or the
	// page could not open it.
	Modules []emitter.Module
	// Deals are the receipts handed over, at most one per deal.
	Deals []Receipt
	// Gate, when set, is the caller's own check of each carried receipt
	// bundle, run after the page gate: a non-nil error refuses the receipt.
	// The page gate is capsule-cli's core, which reads no deal section
	// (capsule-cli#609), so the caller that defines the receipts' format
	// (capsulectl-book, through the deal plugin's verify) checks it here; this
	// package stays generic and links no format's code (evidencebook#735).
	// Its error is shown through cli.SafeError: return a cli.InputError for
	// its text to reach the refusal.
	Gate func(bundle []byte) error
	// RequireStates refuses the build when a deal on the page has no receipt
	// state (carried, held, not closed, or no deal sealed), before anything is written or
	// sealed: a page that reads "Receipt not carried" for a deal the caller
	// meant to carry is then a refusal, not a page (evidencebook#2440). It is
	// off by default, where a deal with no entry reads "not carried".
	RequireStates bool
	// AcceptRefused are exchange capsule ids of Refused entries whose deals
	// RequireStates lets through; their claims read "not carried". A node that
	// lost a deal record never gets it back, so without this one such deal
	// would refuse every later report whose window holds it. It is keyed by
	// the exchange capsule, which every window names the same way, where a
	// deal id can be numbered per window. An id with no Refused entry, or
	// whose deal has a receipt state, is refused; an id no claim cites is not.
	AcceptRefused []string
}

// Receipt is what the node says of one exchange's deal receipt: carried, held
// by policy, not closed, no deal sealed, or refused. It is named by the
// exchange capsule the node serves the receipt by.
type Receipt struct {
	// Exchange is the id of an exchange capsule of the deal: the capsule a
	// node serves a deal's receipt by. The deal is the one whose claims cite
	// it as evidence, or cite the book record whose payload it is (the
	// capsule id of an exchange record's disclosed payload). A carried
	// Bundle must name it. A receipt whose capsule no deal of the report cites is
	// ignored (a node hands over every exchange it holds, and the report's
	// window decides which became deals), and one the claims of two deals cite
	// is refused.
	Exchange string
	// Bundle is the receipt bundle as the node served it (JSON text, kept
	// exactly as given). It must pass the verdict of the page that opens it
	// (receiptPageGate), with every record signed by its producer, be one
	// that one of the page's receipt modules takes, and name Exchange: as its
	// root record, or in the steps of a line of its sealed report. The name
	// may also be the claims' record id of the exchange, or that record's
	// payload capsule id. One that names no exchange at all, and passes every
	// other check, is left off a page that is still built
	// (Page.UncarriedReceipts).
	Bundle string
	// Held says the holder's disclosure policy keeps this deal's receipt off
	// the page; the page says so on its claims.
	Held bool
	// NotClosed says the deal had not closed when the page was built, so it
	// has no receipt yet (an invoiced exchange with no settlement or delivery
	// recorded). The page says so apart from a held receipt and from one not
	// carried (capsule-viewer#358). Only the holder knows this: the Result
	// cannot tell a deal that never closes from one still in progress.
	NotClosed bool
	// NoDeal says the node sealed no deal for this exchange, so no receipt can
	// exist (evidencebook#2481). The deal's claims say so and it is listed
	// apart, unless another entry of the deal carries a receipt, holds it or
	// says it is not closed.
	NoDeal bool
	// Reason is why, when NoDeal is set and the node's records show it: one of
	// "paid", "missed" (paid, on a version that should have sealed a deal),
	// "served" or "no_invoice", or "". A deal with several NoDeal exchanges
	// takes the first of missed, paid, served, none and no_invoice.
	Reason string
	// Refused is why the node gives no receipt for a deal it did seal. It is no
	// receipt state, and it outweighs NoDeal on another exchange of the same
	// deal, so RequireStates refuses the build, naming the exchange and why
	// (AcceptRefused). At most one of Bundle, Held, NotClosed, NoDeal and
	// Refused is set, and one is.
	Refused string
}

// UncarriedReceipt is a receipt the page was built without: its deal has no
// receipt, and Reason says so.
type UncarriedReceipt struct {
	Exchange string `json:"exchange_capsule_id"`
	// Deal is the deal as the page names it, else by its first claim.
	Deal   string `json:"deal"`
	Reason string `json:"reason"`
}

// cannotCarry is an UncarriedReceipt's Reason. It names no command: what the
// caller's check covers is the caller's to know.
const cannotCarry = "this older receipt cannot be carried in a report"

// checkedReceipts are Receipts that passed checkReceipts, in the emitter's
// terms.
type checkedReceipts struct {
	texts map[string]string
	// deals are each claim's deal by claim id, for every claim that has one:
	// the page files a claim's receipt line by it (capsule-viewer's
	// receiptDeals), so the page keeps no copy of dealOf's rule.
	deals    map[string]string
	withheld []string
	// notClosed are the deal ids that had not closed, sorted.
	notClosed []string
	// unsealed is why, by deal id, the page's deals the node sealed no deal
	// for: a Receipt.Reason, or "records_only".
	unsealed map[string]string
	// refused are, by deal with no receipt state, the refused entries of its
	// exchanges, and accepted the deals RequireStates lets through.
	refused  map[string][]Receipt
	accepted map[string]bool
	// ignored are the exchange capsule ids of receipts no deal's claims cite,
	// in the order given. NoDeal and Refused entries are not receipts: a node
	// writes one for every such exchange it holds, in the window or not.
	ignored []string
	// uncarried are the receipts left off the page, in the order given.
	uncarried []UncarriedReceipt
	// states are the deals that have a receipt state (carried, held or not
	// closed), by deal.
	states map[string]string
	// positions and pageNames are each deal's first claim, by position, and
	// the name the page shows for it (pageName): a refusal names a deal so,
	// never by the name the Result or whoever sealed the records wrote.
	positions map[string]int
	pageNames map[string]string
}

// dealOf is a claim's deal, as Receipts describes it: the one subject the
// records it cites are members of, by the bundle's verified records, else
// its id's part before "::". A claim citing members of two subjects is
// refused, and so is a deal the page could not look up ("__proto__").
func dealOf(claim evidenceresult.Claim, records []evidencebook.PeerRecord) (deal string, ok bool, err error) {
	var subjects []string
	for _, id := range claim.Evidence {
		for _, subject := range evidencebook.SubjectsOfRecord(records, id) {
			if !slices.Contains(subjects, subject) {
				subjects = append(subjects, subject)
			}
		}
	}
	switch len(subjects) {
	case 0:
		at := strings.Index(claim.ID, "::")
		if at <= 0 {
			return "", false, nil
		}
		deal = claim.ID[:at]
	case 1:
		deal = subjects[0]
	default:
		// The names are whatever sealed the records wrote, so the claim's
		// position names the fault.
		return "", false, refusef("receipts: claims[%d] cites records of %d different deals, so which deal it belongs to is unclear", claim.Index, len(subjects))
	}
	if deal == "__proto__" {
		return "", false, refusef("receipts: claims[%d] belongs to the deal %q, which a page cannot carry a receipt for", claim.Index, "__proto__")
	}
	return deal, true, nil
}

// pageDealName is the form a pack gives a deal in its claim ids (d1, d2, ...),
// which the page shows a reader. Only that form is repeated in a refusal: it
// carries no text.
var pageDealName = regexp.MustCompile(`^d[0-9]{1,6}$`)

// pageName is the page's name for a claim's deal, "" when the claim id does
// not give one of that form.
func pageName(claim evidenceresult.Claim) string {
	if name, _, ok := strings.Cut(claim.ID, "::"); ok && pageDealName.MatchString(name) {
		return name
	}
	return ""
}

// nameDeal is how a refusal names a deal: as the page does, else by the
// position of its first claim.
func (c checkedReceipts) nameDeal(deal string) string {
	if name := c.pageNames[deal]; name != "" {
		return fmt.Sprintf("deal %s (claims[%d])", name, c.positions[deal])
	}
	return fmt.Sprintf("the deal named by claims[%d]", c.positions[deal])
}

// requireStates refuses a deal of the page that has no receipt state, naming
// each, in the order of its first claim.
func (c checkedReceipts) requireStates() error {
	deals := slices.SortedFunc(maps.Keys(c.positions), func(a, b string) int { return c.positions[a] - c.positions[b] })
	var missing []string
	for _, deal := range deals {
		// A deal whose receipt was left off has none, and is let through for
		// that alone: a refused receipt of it still needs accepting.
		left := len(c.refused[deal]) == 0 && slices.ContainsFunc(c.uncarried, func(u UncarriedReceipt) bool { return u.Deal == c.nameDeal(deal) })
		if _, ok := c.states[deal]; !ok && !c.accepted[deal] && !left {
			name := c.nameDeal(deal)
			for _, r := range c.refused[deal] {
				name += fmt.Sprintf(" (the node refused the receipt of exchange %s: %s)", r.Exchange, r.Refused)
			}
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return refusef("receipts: %d deal(s) on the page have no receipt state (carried, held, not closed or no deal sealed): %s; each is keyed by the record id or the payload capsule id of an exchange record its claims cite", len(missing), strings.Join(missing, ", "))
}

// noDealReasons are the reasons a NoDeal entry may give, the one a deal takes
// first first. "" comes before "no_invoice": a deal reads "no invoice" only
// when every one of its entries says so.
var noDealReasons = []string{"missed", "paid", "served", "", "no_invoice"}

// recordsOnly is the reason of a deal no node entry speaks of, whose cited
// records hold its terms or payment but not the exchange.
const recordsOnly = "records_only"

// checkReceipts judges receipts against the Result's claims before anything
// is rendered: each module is a receipt module, a receipt's exchange capsule is
// cited by the claims of at most one deal (one no deal cites is ignored), a
// deal has one receipt (entries for several of its exchange records that agree,
// by state or bundle digest, are one; ones that differ, or that name one
// exchange record twice, are refused), and each carried bundle of a deal on the page
// passes the page gate and is one that one of the page's receipt modules takes.
// records are the bundle's records as evidencebook.VerifyBundle read them.
func checkReceipts(receipts *Receipts, claims []evidenceresult.Claim, records []evidencebook.PeerRecord) (checkedReceipts, error) {
	return checkReceiptsWithKeys(receipts, claims, records, nil, nil, nil)
}

// checkReceiptsWithKeys is checkReceipts with the caller's ML-DSA keys
// (View.ProducerKeys) and the payload capsule ids of the exchange records the
// bundle discloses (exchangePayloadIDs): a receipt keyed by the node's own
// capsule id, which is the payload of the book record a claim cites, pairs
// with that record's deal as a receipt keyed by the record id does.
// paymentRecords are the records the bundle discloses as a Mesh observation or
// settlement leg (meshPaymentRecords).
func checkReceiptsWithKeys(receipts *Receipts, claims []evidenceresult.Claim, records []evidencebook.PeerRecord, keys []cosekey.Key, payloadIDs map[string]string, paymentRecords map[string]bool) (checkedReceipts, error) {
	var manifests []presentation.Manifest
	for _, module := range receipts.Modules {
		manifest, err := presentation.ParseManifest(module.Manifest)
		if err != nil || !isReceiptModule(manifest.ID) {
			return checkedReceipts{}, refusef("receipts: each module must carry the manifest of one of %s, the modules a page opens a plain deal receipt with", strings.Join(receiptModuleIDs, ", "))
		}
		for _, prior := range manifests {
			if prior.ID == manifest.ID {
				return checkedReceipts{}, refusef("receipts: the module %s is given twice", manifest.ID)
			}
		}
		manifests = append(manifests, manifest)
	}
	if len(manifests) == 0 {
		return checkedReceipts{}, refusef("receipts: no receipt module is given, so no receipt could open")
	}
	// The deals that cite each key, and the cited records each key names. A
	// key is a cited record's id or, for an exchange record, the capsule id of
	// its payload; the second is how a node names the capsule it serves a
	// receipt by.
	citedBy := make(map[string]map[string]bool)
	recordsOf := make(map[string]map[string]bool)
	cite := func(key, record, deal string) {
		if citedBy[key] == nil {
			citedBy[key] = make(map[string]bool)
			recordsOf[key] = make(map[string]bool)
		}
		citedBy[key][deal] = true
		recordsOf[key][record] = true
	}
	deals := make(map[string]string)
	positions := make(map[string]int)
	pageNames := make(map[string]string)
	for _, claim := range claims {
		deal, ok, err := dealOf(claim, records)
		if err != nil {
			return checkedReceipts{}, err
		}
		if !ok {
			continue
		}
		if _, seen := positions[deal]; !seen {
			positions[deal] = claim.Index
			pageNames[deal] = pageName(claim)
		}
		deals[claim.ID] = deal
		for _, id := range claim.Evidence {
			cite(id, id, deal)
			if payload := payloadIDs[id]; payload != "" {
				cite(payload, id, deal)
			}
		}
	}
	if len(deals) == 0 {
		return checkedReceipts{}, refusef("receipts: no claim of the Result has a deal (cites a member of a subject, or has an id of the form <deal>::<requirement>), so there is nothing to carry")
	}
	out := checkedReceipts{texts: make(map[string]string), deals: deals, positions: positions, pageNames: pageNames}
	// seenKey and seenRecord say which entry named a key and a cited record, so
	// one exchange given twice, by the same key or by its record id and its
	// payload id, is refused. state is each deal's receipt, as a string two
	// entries of the same state share.
	seenKey := make(map[string]bool)
	seenRecord := make(map[string]string)
	state := make(map[string]string)
	via := make(map[string]string)
	noDeal := make(map[string]int) // the deal's best index in noDealReasons
	refused := make(map[string][]Receipt)
	// left is, by deal, the signature of the receipt left off the page.
	left := make(map[string]string)
	for _, r := range receipts.Deals {
		dealsOf := citedBy[r.Exchange]
		switch len(dealsOf) {
		case 0:
			// A node hands over a receipt for every exchange it holds, before
			// the report decides which became deals of its window: one no deal
			// cites is not on this page, carried, held or not closed. The caller is told
			// which (Page.IgnoredReceipts), so a mis-keyed id is not silent.
			if !r.NoDeal && r.Refused == "" {
				out.ignored = append(out.ignored, r.Exchange)
			}
			continue
		case 1:
		default:
			return checkedReceipts{}, refusef("receipts: the claims of more than one deal cite %q, so its deal is ambiguous", r.Exchange)
		}
		var deal string
		for d := range dealsOf {
			deal = d
		}
		if seenKey[r.Exchange] {
			return checkedReceipts{}, refusef("receipts: the exchange capsule %q is given more than once", r.Exchange)
		}
		seenKey[r.Exchange] = true
		for record := range recordsOf[r.Exchange] {
			if prior, dup := seenRecord[record]; dup {
				return checkedReceipts{}, refusef("receipts: %q and %q name the same exchange record %q (its record id and its payload capsule id), so %s would carry it twice", prior, r.Exchange, record, out.nameDeal(deal))
			}
			seenRecord[record] = r.Exchange
		}
		states := 0
		for _, set := range []bool{r.Bundle != "", r.Held, r.NotClosed, r.NoDeal, r.Refused != ""} {
			if set {
				states++
			}
		}
		if states != 1 {
			return checkedReceipts{}, refusef("receipts: the receipt of %q (%s) must either carry its bundle, be held by the share policy, be not closed, have no deal sealed, or be refused, and exactly one of them", r.Exchange, out.nameDeal(deal))
		}
		// Neither is a receipt state: they are settled once every entry is read,
		// so a state from another exchange of the deal wins in any order.
		if r.NoDeal {
			rank := slices.Index(noDealReasons, r.Reason)
			if rank < 0 {
				return checkedReceipts{}, refusef("receipts: the no-deal entry of %q (%s) gives the reason %q, which is not one of missed, paid, served and no_invoice", r.Exchange, out.nameDeal(deal), r.Reason)
			}
			if best, ok := noDeal[deal]; !ok || rank < best {
				noDeal[deal] = rank
			}
			continue
		}
		if r.Refused != "" {
			refused[deal] = append(refused[deal], r)
			continue
		}
		signature := "held"
		switch {
		case r.NotClosed:
			signature = "not_closed"
		case r.Held:
		default:
			// Every carried copy is checked, so a deal's second receipt is
			// never accepted unread; two copies are the same receipt when
			// their bundle digests are (the evaluator's rule,
			// inference_deals.py receipt_digests), whatever their spacing,
			// member order or countersignatures.
			carried, err := checkReceiptBundleWithKeys(out.nameDeal(deal), r, manifests, keys)
			if err != nil {
				return checkedReceipts{}, err
			}
			if receipts.Gate != nil {
				if err := receipts.Gate([]byte(r.Bundle)); err != nil {
					return checkedReceipts{}, refusef("receipts: the receipt bundle of %s does not pass the caller's check, so it is not carried: %s", out.nameDeal(deal), cli.SafeError(err))
				}
			}
			value, err := cli.DecodeBundleJSON([]byte(r.Bundle))
			if err != nil {
				return checkedReceipts{}, refusef("receipts: the receipt bundle of %s does not decode: %s", out.nameDeal(deal), cli.SafeError(err))
			}
			digest, err := aacbundle.BundleDigest(value)
			if err != nil {
				return checkedReceipts{}, refusef("receipts: the receipt bundle of %s has no digest: %s", out.nameDeal(deal), cli.SafeError(err))
			}
			// The names of this entry's exchange: the key, and each cited
			// record it stands for with that record's payload capsule id.
			names := map[string]bool{r.Exchange: true}
			for record := range recordsOf[r.Exchange] {
				names[record] = true
				if payload := payloadIDs[record]; payload != "" {
					names[payload] = true
				}
			}
			// Asked last, so that a receipt with any other fault is refused
			// for it.
			if !receiptNames(carried, names) {
				if namesAnExchange(carried) {
					return checkedReceipts{}, refusef("receipts: the receipt bundle of %s does not name the exchange capsule %q it is given for, as its root record or in the steps of its sealed report, so it is not carried", out.nameDeal(deal), r.Exchange)
				}
				out.uncarried = append(out.uncarried, UncarriedReceipt{Exchange: r.Exchange, Deal: out.nameDeal(deal), Reason: cannotCarry})
				if prior, dup := left[deal]; dup && prior != "bundle "+digest {
					return checkedReceipts{}, refusef("receipts: %s has receipts that differ, so none is carried", out.nameDeal(deal))
				}
				left[deal] = "bundle " + digest
				continue
			}
			signature = "bundle " + digest
		}
		if prior, dup := state[deal]; dup {
			if prior != signature {
				return checkedReceipts{}, refusef("receipts: %s has receipts that differ (%q is %s, %q is %s), so none is carried", out.nameDeal(deal), via[deal], prior, r.Exchange, signature)
			}
			continue
		}
		state[deal] = signature
		via[deal] = r.Exchange
		switch {
		case r.NotClosed:
			out.notClosed = append(out.notClosed, deal)
		case r.Held:
			out.withheld = append(out.withheld, deal)
		default:
			out.texts[deal] = r.Bundle
		}
	}
	// A receipt left off the page is still the deal's: nothing else given for
	// the deal may differ from it.
	for _, u := range out.uncarried {
		for deal := range citedBy[u.Exchange] {
			if other, ok := state[deal]; ok && other != left[deal] {
				return checkedReceipts{}, refusef("receipts: %s has receipts that differ, so none is carried", out.nameDeal(deal))
			}
		}
	}
	acceptedEntries := make(map[string]bool)
	for _, id := range receipts.AcceptRefused {
		i := slices.IndexFunc(receipts.Deals, func(r Receipt) bool { return r.Exchange == id && r.Refused != "" })
		if i < 0 {
			return checkedReceipts{}, refusef("receipts: the accepted refused receipt %q has no refused entry for that exchange", id)
		}
		for deal := range citedBy[id] {
			if _, ok := state[deal]; ok {
				return checkedReceipts{}, refusef("receipts: the accepted refused receipt %q is of %s, which has a receipt state", id, out.nameDeal(deal))
			}
		}
		acceptedEntries[id] = true
	}
	// unaccepted are each deal's refusals the caller did not accept; refused
	// keeps them all, since an accepted one still cancels no_deal.
	accepted, unaccepted := make(map[string]bool), make(map[string][]Receipt)
	for deal, entries := range refused {
		for _, r := range entries {
			if !acceptedEntries[r.Exchange] {
				unaccepted[deal] = append(unaccepted[deal], r)
			}
		}
		accepted[deal] = len(unaccepted[deal]) == 0
	}
	out.unsealed = make(map[string]string)
	for deal, rank := range noDeal {
		if _, ok := state[deal]; !ok && left[deal] == "" && len(refused[deal]) == 0 {
			state[deal] = "no deal"
			out.unsealed[deal] = noDealReasons[rank]
		}
	}
	// A deal no entry speaks of, every cited record of which is positively an
	// observation or a settlement leg, has no exchange record the node could
	// name. One cited record that is not shown to be one denies it, so a
	// missing exchange cannot hide here.
	others := make(map[string]bool)
	cited := make(map[string]bool)
	for _, claim := range claims {
		deal, ok := deals[claim.ID]
		if !ok {
			continue
		}
		for _, id := range claim.Evidence {
			cited[deal] = true
			if !paymentRecords[id] {
				others[deal] = true
			}
		}
	}
	for deal := range cited {
		_, spoken := noDeal[deal]
		if _, ok := state[deal]; !ok && !spoken && left[deal] == "" && !others[deal] && len(refused[deal]) == 0 {
			state[deal] = "no deal"
			out.unsealed[deal] = recordsOnly
		}
	}
	out.refused, out.accepted = unaccepted, accepted
	out.states = state
	sort.Strings(out.withheld)
	sort.Strings(out.notClosed)
	return out, nil
}

// isReceiptModule says whether id is one of ReceiptModuleIDs().
func isReceiptModule(id string) bool {
	for _, known := range receiptModuleIDs {
		if id == known {
			return true
		}
	}
	return false
}

// checkReceiptBundle holds one carried receipt to what the page then shows:
// it passes the page gate (the verdict a deal page is written under) and a
// module the page carries takes it. checkReceipts also holds it to the
// exchange it is given for (receiptNames).
func checkReceiptBundle(deal string, r Receipt, modules []presentation.Manifest) error {
	_, err := checkReceiptBundleWithKeys("deal "+strconv.Quote(deal), r, modules, nil)
	return err
}

// verifiedReceipt is a receipt that passed checkReceiptBundleWithKeys: its
// decoded bundle and the verification it passed under.
type verifiedReceipt struct {
	value    map[string]interface{} //nolint:antislop // the decoded bundle, the map bundle verification takes
	verified aacbundle.VerificationResult
}

// sealedReportAction is the action_id of a deal's sealed report record.
const sealedReportAction = "capsulectl-deal-report"

// receiptNames says whether a receipt names one of names: its root record is
// one, or a record whose disclosed exchange payload is one, or a line of its
// sealed report lists one in its steps.
func receiptNames(r verifiedReceipt, names map[string]bool) bool {
	root, _ := r.value["root"].(string)
	if names[root] || names[exchangePayloadIDs(r.value, r.verified.Disclosures)[root]] {
		return true
	}
	return slices.ContainsFunc(sealedSteps(r), func(step string) bool { return names[step] })
}

// namesAnExchange says whether a receipt names any exchange: its root record
// is one, or its sealed report's steps list something that is none of the
// receipt's own records. A copy of a deal's own steps names none.
func namesAnExchange(r verifiedReceipt) bool {
	root, _ := r.value["root"].(string)
	if exchangePayloadIDs(r.value, r.verified.Disclosures)[root] != "" {
		return true
	}
	own := map[string]bool{}
	for _, raw := range asSlice(r.value["records"]) {
		record, _ := raw.(map[string]interface{})
		if _, isExchange := computeAttestation(record)[exchangeKind]; isExchange && record["capsule_id"] == root {
			return true
		}
		id, _ := record["capsule_id"].(string)
		input, _ := computeAttestation(record)["agent_input_digest"].(string)
		own[id], own[input] = true, true
	}
	return slices.ContainsFunc(sealedSteps(r), func(step string) bool { return !own[step] })
}

// sealedSteps are the steps of the lines of a receipt's sealed report
// (extensions["x-deal-v0"].sealed_report, a report record of the bundle,
// disclosed and matching its commitment).
func sealedSteps(r verifiedReceipt) (steps []string) {
	extensions, _ := r.value["extensions"].(map[string]interface{})
	deal, _ := extensions["x-deal-v0"].(map[string]interface{})
	sealed, _ := deal["sealed_report"].(string)
	if !slices.ContainsFunc(asSlice(r.value["records"]), func(raw interface{}) bool {
		record, _ := raw.(map[string]interface{})
		return record["capsule_id"] == sealed && record["action_id"] == sealedReportAction
	}) {
		return nil
	}
	payload := disclosedPayloads(r.value, r.verified.Disclosures)[sealed]
	report, _ := payload["report"].(map[string]interface{})
	for _, raw := range asSlice(report["did"]) {
		line, _ := raw.(map[string]interface{})
		for _, step := range asSlice(line["steps"]) {
			if id, _ := step.(string); id != "" {
				steps = append(steps, id)
			}
		}
	}
	return steps
}

// checkReceiptBundleWithKeys is checkReceiptBundle with the caller's ML-DSA keys;
// deal is the deal as a refusal names it.
func checkReceiptBundleWithKeys(deal string, r Receipt, modules []presentation.Manifest, keys []cosekey.Key) (checked verifiedReceipt, _ error) {
	value, err := cli.DecodeBundleJSON([]byte(r.Bundle))
	if err != nil {
		return checked, refusef("receipts: the receipt bundle of %s does not decode: %s", deal, cli.SafeError(err))
	}
	scan, err := scanReceipt([]byte(r.Bundle))
	if err != nil || scan.HasRepeat {
		// The decoded value keeps the last of two members of one name, and the
		// page carries the text as written: a check on the value alone could
		// not see the first (evidencebook#1174).
		return checked, refusef("receipts: the receipt bundle of %s repeats a member (%q) or is not one JSON value, so what the page carries could differ from what was checked", deal, scan.Repeated)
	}
	if scan.Opening {
		return checked, refusef("receipts: the receipt bundle of %s carries the buyer's opening (the seller's name and the buyer's own limits), which only the holder's own keep copy may carry, so it is not carried in a settlement report", deal)
	}
	if scan.Words {
		return checked, refusef("receipts: the receipt bundle of %s carries the holder's own words, which only their own stand-alone keep copy may carry, so it is not carried in a settlement report", deal)
	}
	if scan.CodeChecks {
		return checked, refusef("receipts: the receipt bundle of deal %q carries the holder's rule answers, which only their own stand-alone copy may carry, so it is not carried in a settlement report", deal)
	}
	if scan.HeldOrders {
		return checked, refusef("receipts: the receipt bundle of %s carries the holder's held orders (their own limits and answers), which only their own stand-alone copy may carry, so it is not carried in a settlement report", deal)
	}
	verified, err := receiptPageVerdict(value, keys)
	var unsigned unsignedRecordError
	if errors.As(err, &unsigned) {
		return checked, refusef("receipts: the receipt bundle of %s is not carried: %s", deal, unsigned)
	}
	if err != nil {
		return checked, refusef("receipts: the receipt bundle of %s does not pass the page gate, so it is not carried: %s", deal, cli.SafeError(err))
	}
	// The page resolves a module exactly this way (capsule-viewer's spec
	// section 4.3 over the carried manifests, for every audience and the
	// html format, with the reference runtime refusing a manifest it cannot
	// run), so a bundle that resolves here opens on the page.
	refuse := func(m presentation.Manifest) (presentation.Refusal, bool) {
		return presentation.RefusalOf(m, presentation.ReferenceRuntime())
	}
	resolved, rerr := presentation.ResolveManifests(modules, presentation.Describe(value, verified), "*", presentation.FormatHTML, nil, refuse)
	if rerr == nil && resolved.Kind == presentation.ResolutionModule {
		return verifiedReceipt{value, verified}, nil
	}
	ids := make([]string, 0, len(modules))
	for _, module := range modules {
		ids = append(ids, module.ID)
	}
	// Say which of the viewer's reasons applies: two modules drawing it, a
	// module the runtime refused, or none matching.
	why := "its kind, extensions or root profile do not meet their requires and forbids, or no module is for every audience in html"
	var ambiguous *presentation.AmbiguityError
	switch {
	case errors.As(rerr, &ambiguous):
		why = "two of them draw it (" + ambiguous.Error() + ")"
	case len(resolved.Refused) > 0:
		reasons := make([]string, 0, len(resolved.Refused))
		for _, refusal := range resolved.Refused {
			reasons = append(reasons, refusal.ID+": "+string(refusal.Reason))
		}
		why = "the page's runtime refuses a module that would draw it (" + strings.Join(reasons, ", ") + ")"
	}
	return checked, refusef("receipts: the receipt bundle of %s is not one the page's receipt modules (%s) draw: %s", deal, strings.Join(ids, ", "), why)
}

// receiptScan is what scanReceipt finds in a receipt's text.
type receiptScan struct {
	// Repeated is the name of the first member given twice in one object
	// (Go's decoder keeps the last, so a check of the decoded value does not
	// see the first), and HasRepeat says there was one (the name may be "").
	Repeated  string
	HasRepeat bool
	// Opening says a member named opening, in any case and however its
	// characters are escaped, sits anywhere under a member named x-deal-v1.
	Opening bool
	// Words says a member named words sits in a book under x-deal-v1: a keep
	// copy's own words (actionstate#3405).
	Words bool
	// HeldOrders says the member carrying a keep copy's held orders, which
	// name the holder's own limits and answers, sits anywhere (evidencebook#2107).
	HeldOrders bool
	// CodeChecks says the member carrying a keep copy's rule answers, which
	// no other copy may carry (evidencebook#2875).
	CodeChecks bool
}

// scanReceipt reads a receipt's JSON text as the page carries it, token by
// token, for what a check of the decoded value could miss (evidencebook#1174;
// Steven's u561 item 3, ops u565 and u553): a repeated member, and the
// opening of a keep copy, which holds the buyer's own limits in the clear and
// is the holder's stand-alone copy's alone, so a settlement report, a page
// for another reader, never carries it. Names are compared as decoded
// (escapes folded) and without case, as Go's decoder would read them.
func scanReceipt(raw []byte) (receiptScan, error) {
	var out receiptScan
	dec := json.NewDecoder(bytes.NewReader(raw))
	type frame struct {
		object bool
		keys   map[string]bool
		expect bool   // an object frame: the next token is a member name
		name   string // an object frame: the member whose value is being read
		v1     bool   // under a member named x-deal-v1, at any depth
	}
	var stack []*frame
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		if d, ok := tok.(json.Delim); ok {
			if d == '}' || d == ']' {
				stack = stack[:len(stack)-1]
				continue
			}
			v1 := false
			if top != nil {
				v1 = top.v1 || top.object && strings.EqualFold(top.name, "x-deal-v1")
				if top.object {
					top.expect = true
				}
			}
			stack = append(stack, &frame{object: d == '{', keys: map[string]bool{}, expect: d == '{', v1: v1})
			continue
		}
		if top == nil || !top.object {
			continue
		}
		if !top.expect {
			top.expect = true // a scalar value is read
			continue
		}
		name, _ := tok.(string)
		if top.keys[name] && !out.HasRepeat {
			out.Repeated, out.HasRepeat = name, true
		}
		top.keys[name], top.expect, top.name = true, false, name
		if top.v1 && strings.EqualFold(name, "opening") {
			out.Opening = true
		}
		if top.v1 && strings.EqualFold(name, "words") && len(stack) > 1 && strings.EqualFold(stack[len(stack)-2].name, "book") {
			out.Words = true
		}
		if strings.EqualFold(name, "x-deal-code-checks/v0") {
			out.CodeChecks = true
		}
		if strings.EqualFold(name, "x-deal-held-orders/v0") {
			out.HeldOrders = true
		}
	}
}

// receiptPageGate is the verdict of the page that opens a carried receipt:
// capsule-cli's page gate, or, for a producer-selected bundle only (a Mesh
// node's receipt: its interval coverage is withheld as
// selection_not_checkable, by design), agent-action-capsule's page verdict,
// which the page runtime and the receipt modules apply
// (bundle.VerifyBundleForPage and bundle.Verified; capsule-viewer#386), when
// every record's producer signature also verifies (evidencebook#1543). Any
// other bundle the page gate refuses stays refused, with its reason.
func receiptPageGate(value map[string]interface{}) error {
	_, err := receiptPageVerdict(value, nil)
	return err
}

// receiptPageVerdict is receiptPageGate that also returns a verification of
// value for the receipt's root profile to be read under: VerifyBundle when
// the page gate passes, and the page verdict's (VerifyBundleForPage) when it
// is needed to admit a selection. The profile reads only the per-record
// results and disclosure statuses, which the two give alike.
func receiptPageVerdict(value map[string]interface{}, keys []cosekey.Key) (aacbundle.VerificationResult, error) {
	gate := cli.PageGateWithKeys(value, keys, nil)
	opts := aacbundle.Options{CandidateKeys: keys}
	if gate == nil {
		return aacbundle.VerifyBundleWithOptions(value, opts), nil
	}
	verified := aacbundle.VerifyBundleForPageWithOptions(value, opts)
	if !admittedSelection(verified) {
		return verified, gate
	}
	if shown, total, ok := cli.ReportRowsShown(value); ok && (total == 0 || shown < total) {
		return verified, gate
	}
	if err := producerSignedWithKeys(value, gate, keys); err != nil {
		return verified, err
	}
	return verified, nil
}

// unsignedRecordError names a record of a receipt whose producer signature is
// missing or could not be checked, and says which.
type unsignedRecordError struct{ record, why string }

func (e unsignedRecordError) Error() string { return "record " + e.record + " " + e.why }

// producerSigned requires every record of value to carry a producer signature
// that verifies: the page verdict rejects an invalid one but admits a record
// with none, or one whose key is not available (evidencebook#1543). Such a
// record is named; anything else is gate, the page gate's own refusal.
func producerSigned(value map[string]interface{}, gate error) error {
	return producerSignedWithKeys(value, gate, nil)
}

// producerSignedWithKeys is producerSigned with the caller's ML-DSA keys.
func producerSignedWithKeys(value map[string]interface{}, gate error, keys []cosekey.Key) error {
	records, _ := value["records"].([]interface{})
	if len(records) == 0 {
		return gate
	}
	for _, raw := range records {
		record, _ := raw.(map[string]interface{})
		id, _ := record["capsule_id"].(string)
		switch grade, _ := envelope.VerifyRecordSignatureWithKeys(raw, keys); grade {
		case envelope.Authored:
		case envelope.Unclaimed:
			return unsignedRecordError{id, "is not signed by its producer"}
		case envelope.Unchecked:
			return unsignedRecordError{id, "has a signature that cannot be checked here, because the key it names is not available"}
		default:
			return gate
		}
	}
	return nil
}

// admittedSelection says whether a page verdict admits a bundle the page
// gate refused: only a producer selection (interval coverage withheld as
// selection_not_checkable, as agent-action-capsule's producerSelection reads
// it) that the page verdict calls verified. A bundle that is not a selection
// is never admitted here, whatever else the page verdict tolerates.
func admittedSelection(result aacbundle.VerificationResult) bool {
	coverage := result.IntervalCoverage
	if coverage.Status != "withheld" {
		return false
	}
	selection := false
	for _, finding := range coverage.Findings {
		if finding == "selection_not_checkable" {
			selection = true
		}
	}
	return selection && aacbundle.Verified(result)
}

// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/action-state-group/actionstate/report/viewer/go/chartspec"
	"github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
)

// The offline packaging of the presentation builder
// (spec/presentation-builder-v0.md), the Go twin of buildPresentation's
// "html" format and of offlineHtmlFromFragment in ts/src/presentation-builder.ts.
// For the same bundle, runtime and settings the two write the same bytes.
// Scoping, verification and module resolution happen in the TypeScript
// share builder before these inputs exist; this only packages.

const (
	// PresentationFragmentVersion is the fragment payload's version string.
	PresentationFragmentVersion = "aac.presentation-fragment/v0"
	// FragmentURLMaxLength is the longest permalink URL planned for (1 MiB).
	FragmentURLMaxLength = 1_048_576
	// FragmentTokenMaxLength is the URL limit less 2048 characters for the
	// viewer's address and the '#'.
	FragmentTokenMaxLength = FragmentURLMaxLength - 2_048
	// FragmentTokenDefaultBudget is the builder's default token budget: the
	// longest link it offers without being asked for more.
	FragmentTokenDefaultBudget = 65_536
	// WordingTitleKey is the wording key the builder reads for the page title.
	WordingTitleKey = "page.title"

	wordingPackVersion = "aac.wording-pack/v0"
)

var (
	wordingKey = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	locale     = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)
)

// Wording is a wording pack as distributed: its exact text and the
// lowercase hex SHA-256 of its UTF-8 bytes (wording_sha256).
type Wording struct {
	Pack   string
	SHA256 string
}

// Contract is a compiled Evidence Contract as distributed: its exact text
// and the lowercase hex SHA-256 of its UTF-8 bytes (contract_sha256).
type Contract struct {
	Text   string
	SHA256 string
}

// CheckedContract is what the page reads from a contract: its id, version
// and each listed requirement's tier ("" where it states none).
type CheckedContract struct {
	ID      string
	Version string
	Tiers   map[string]string
}

// CheckContract checks a compiled contract against its digest and its
// shape (spec/presentation-builder-v0.md, contract), the Go twin of
// ts/src/evidence-contract.ts checkContractInput: the same inputs are
// refused. The shape is what the page reads: a non-empty string id and
// version, and requirements, a list of objects with unique non-empty
// string ids and an optional tier of must_have or informational. Every
// other member is the contract's own and is not read.
func CheckContract(c Contract) (*CheckedContract, error) {
	if !hexPin.MatchString(c.SHA256) {
		return nil, fmt.Errorf("contract sha256 is not a lowercase hex SHA-256")
	}
	sum := sha256.Sum256([]byte(c.Text))
	if hex.EncodeToString(sum[:]) != c.SHA256 {
		return nil, fmt.Errorf("contract bytes do not hash to its contract_sha256")
	}
	var parsed interface{}
	decoder := json.NewDecoder(strings.NewReader(c.Text))
	decoder.UseNumber()
	if err := decoder.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("contract is not JSON")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("contract is not JSON")
	}
	bad := func(why string) (*CheckedContract, error) {
		return nil, fmt.Errorf("contract is not a compiled Evidence Contract: %s", why)
	}
	object, ok := parsed.(map[string]interface{})
	if !ok {
		return bad("not a JSON object")
	}
	id, ok := object["id"].(string)
	if !ok || id == "" {
		return bad("id is not a non-empty string")
	}
	version, ok := object["version"].(string)
	if !ok || version == "" {
		return bad("version is not a non-empty string")
	}
	requirements, ok := object["requirements"].([]interface{})
	if !ok {
		return bad("requirements is not a list")
	}
	tiers := make(map[string]string, len(requirements))
	for i, raw := range requirements {
		requirement, ok := raw.(map[string]interface{})
		if !ok {
			return bad(fmt.Sprintf("requirement %d is not an object", i+1))
		}
		rid, ok := requirement["id"].(string)
		if !ok || rid == "" {
			return bad(fmt.Sprintf("requirement %d id is not a non-empty string", i+1))
		}
		if _, listed := tiers[rid]; listed {
			return bad(fmt.Sprintf("requirement id %s is listed twice", strconv.Quote(rid)))
		}
		tier := ""
		if value, present := requirement["tier"]; present {
			tier, ok = value.(string)
			if !ok || (tier != "must_have" && tier != "informational") {
				return bad(fmt.Sprintf("requirement %s tier is not must_have or informational", strconv.Quote(rid)))
			}
		}
		tiers[rid] = tier
	}
	return &CheckedContract{ID: id, Version: version, Tiers: tiers}, nil
}

// OfflineOptions are the offline file's settings.
type OfflineOptions struct {
	// Audience is required; "*" is no particular audience.
	Audience string
	// Depth is "", "L0", "L1" or "L2".
	Depth string
	// Title wins over the wording pack's page.title.
	Title    string
	ThemeCSS string
	Wording  *Wording
	// Contract is the compiled Evidence Contract the contract-report module
	// reads each row's requirement tier from; checked (CheckContract) before
	// anything is written. It reaches the page as renderOptions' contract.
	Contract *Contract
	// CoreRuntimeSHA256 is the runtime's pin; checked when set.
	CoreRuntimeSHA256 string
	Modules           []Module
	// Charts are chart specs (docs/design/chart-spec.md) and view entries
	// (calendar, by-period, timeline, co-failure; docs/design/report-views.md),
	// drawn in L1 in this order. Each is checked against the dataset the bundle's Result
	// names before anything is written (chartspec.Check, or chartspec.CheckView for a view); one that fails
	// refuses the build. They reach the page as renderOptions' charts.
	Charts []json.RawMessage
	// Receipts are the deal receipts a report page carries (capsule-viewer#228),
	// by deal id (each claim's deal, ReceiptDeals): each deal's receipt bundle as
	// the JSON text the node served, kept exactly as given. A non-nil map, empty
	// or not, marks the page as a deal report: its claims whose deal is not here
	// say "receipt not carried with this page". Each text must be JSON
	// (checkReceipts); the page opens one with the receipt module the page
	// carries (Modules) and verifies it with the runtime's own verifier. They
	// reach the page as renderOptions' receipts.
	Receipts map[string]string
	// ReceiptsWithheld are the deal ids whose receipt the holder's disclosure policy
	// keeps off the page on purpose. They reach the page as `null` entries of
	// `receipts`, and their claims say so, apart from a deal that is simply
	// missing from Receipts (a page built wrong). A deal id may not be in both.
	// Setting it, even empty, marks the page as a deal report like Receipts.
	ReceiptsWithheld []string
	// ReceiptsNotClosed are the deal ids that had no settlement or delivery
	// when the page was built, so they have no receipt yet (capsule-viewer#358).
	// They reach the page as `{"state":"not-closed"}` entries of `receipts`, and
	// their claims say "No receipt: this deal had not closed when this page was
	// built.", apart from a deal missing from Receipts (a page built wrong) and
	// one in ReceiptsWithheld (the holder's choice). A deal id is in at most one
	// of the four states (with Receipts and ReceiptsUnsealed), once. Setting it, even empty, marks the page as a deal
	// report like Receipts. The page runtime embedded here reads this entry only
	// from the release that refreshes it after capsule-viewer#358.
	ReceiptsNotClosed []string
	// ReceiptsUnsealed are the deals the node sealed no deal for, so no
	// receipt can exist (evidencebook#2481), each with why as far as the
	// records show it: "" (they show no more), "paid" (paid, nothing says
	// why), "missed" (paid, on a version that should have sealed one),
	// "served" (this node served the request), "no_invoice" or "records_only"
	// (the report read the terms or payment, not the exchange). They reach the
	// page as `{"state":"unsealed","reason":...}` entries of `receipts` (no
	// reason member for ""), and their claims say "No receipt: this node sealed
	// no deal for this exchange." with what the reason adds. The page lists
	// them apart and counted, the paid and the missed ones each in their own
	// count, apart from a sealed deal missing from Receipts (a page built
	// wrong, still "not carried"). A deal id is in at most one of Receipts,
	// ReceiptsWithheld, ReceiptsNotClosed and this; only a carried receipt
	// (Receipts) gets an "Open receipt" control. Setting it, even empty, marks
	// the page as a deal report like Receipts.
	ReceiptsUnsealed map[string]string
	// ReceiptDeals is each claim's deal, by claim id, as the page's builder
	// decided it (evidencebook#116: evidencebook's report reads a claim's deal
	// from the subject of the records it cites, else the claim id's part
	// before "::", and owns that rule). A claim gets the receipt line of its
	// deal here and none when it is not here. Nil, the page takes a claim's
	// deal from its id's part before "::", as before. It reaches the page as
	// renderOptions' receiptDeals, and is refused without Receipts,
	// ReceiptsWithheld, ReceiptsNotClosed or ReceiptsUnsealed, and for a claim id or deal id
	// that is empty or "__proto__".
	ReceiptDeals map[string]string
	// VerifierHint is the host's own re-check command, as plain text (for
	// example "capsulectl verify --bundle <file>"). The viewer core names no
	// command; a page shows this one, when set, in its "For checkers"
	// section. "" shows none. It reaches the page as renderOptions'
	// verifierHint (HTML and embedded pages); like Charts and Receipts, a
	// fragment permalink does not carry it.
	VerifierHint string
	// VerifyCommand is the exact command that checks the file outside the
	// page, as plain text, shown when the viewer cannot verify the file
	// itself (the runtime's renderUnableToVerify). "" shows none. It reaches the
	// page as renderOptions' verifyCommand (HTML and embedded pages); a
	// fragment permalink does not carry it.
	VerifyCommand string
	// VerifierReport is the host's own verifier report of this bundle (for
	// example capsulectl's `capsule-cli-result/v1`), as JSON text kept exactly
	// as given: the page reads it only when it is this bundle's
	// (verifier-report.ts) and shows it as the verifier's report, never as a
	// check the page made. It must be JSON whose numbers are integers (the page's
	// options are canonical JSON). Empty sends none. It reaches the page as
	// renderOptions' verifierReport (HTML and embedded pages); a fragment
	// permalink does not carry it.
	VerifierReport string
	// TrustCopy is whose copy the page is: "shared" for one its builder made to
	// send, so its times read the same in every reader's zone (UTC); "private"
	// or "" for the holder's own copy. It reaches the page as renderOptions'
	// trust.copy, the only member of trust a host sets; the page's check time
	// stays the page's own. Any other value refuses the build.
	TrustCopy string
	// Demo is the publisher's statement that the page's data is sample data. It
	// reaches the page as renderOptions' demo, and an Outcomes page (a case set
	// with a positive conversation count) then says "Data: Sample data (marked
	// by the publisher)" (#2420); other pages show nothing for it. Nothing
	// sealed carries it; a page of real data never sets it. Html and embedded
	// packaging only: a fragment refuses it.
	Demo bool
	// CandidateKeys are the public COSE_Keys the writing program already
	// trusts for ML-DSA producer signatures (a bundle carries none). The page
	// checks the records that name one and says the page's writer supplied it;
	// a reader can load their own instead (actionstate#2566).
	CandidateKeys []cosekey.Key
	// CaseDays is the UTC day (YYYY-MM-DD) of each case of a case-set Result,
	// by the id of the case_bundle record a claim cites (capsule-viewer#828):
	// the day of the case's first source row, which evidencebook's report
	// build decides (report.CaseLine.FirstSource) and the page only draws. A
	// case with no timed source row has no entry. The page draws a
	// conversation under its case's day here instead of the day its reports
	// state (a case-set Result's reports are not in the page). It reaches the
	// page as renderOptions' caseDays; nil or empty sends none, and a
	// Result that cites no case_bundle record ignores it. Refused for a record
	// id that is empty or "__proto__" and for a day that is not a calendar date.
	CaseDays map[string]string
	// The x-deal-v1 receipt page's own options (actionstate#3208). Html
	// packaging only, like VerifierReport, and carried as renderOptions'
	// members of the same name. The holder's own-copy members (YouChose,
	// YouSaidNo, HeldOrders, KeptDocuments, Judged, OrderChecks) are the
	// caller's to leave unset on a page made for someone else: the page draws
	// what it is given.
	//
	// CountersignedCopy, HeldOrders, KeptDocuments, Judged and OrderChecks are
	// JSON text, read as VerifierReport is (integers only, no "__proto__"
	// member); empty sends none.
	CountersignedCopy string
	// HeldOrders is the orders the holder holds, for the holder's own page.
	// The emitter drops it on a shared page (TrustCopy "shared").
	HeldOrders string
	// KeptDocuments is the documents the holder kept on the deal
	// (actionstate#4573, #4599): what capsulectl read from the holder's own
	// journal, signed by nothing, for the holder's own page only. The emitter
	// drops it on a shared page (TrustCopy "shared"): the file holds none of
	// it.
	KeptDocuments string
	Judged        string
	OrderChecks   string
	// YouChose is one "you chose ..." line for each answer the person gave. Nil
	// sends none; empty sends an empty list, which the page reads as an own
	// copy with no choice to show.
	YouChose []string
	// ApprovalNotes are whole sentences the caller worded; nil or empty sends none.
	ApprovalNotes []string
	// YouSaidNo and GuestRun are sent only when true.
	YouSaidNo bool
	GuestRun  bool
	// Notices are the banners the page carries around its mount point (see
	// Notices). Html packaging only: an embedded snippet and a fragment
	// refuse them. Like every host option they are the caller's own data and
	// reach the page as given: the caller filters them for the audience.
	Notices *Notices
	// Pack writes the bundle deflate-packed (Options.Pack), so the page is
	// smaller and reads only in a browser with DecompressionStream. Html
	// packaging only: an embedded snippet and a fragment refuse it.
	Pack bool
}

// checkCaseDays refuses a case day the page cannot read: an empty or
// "__proto__" record id (the page reads its options as an object literal) or
// a day that is not a real YYYY-MM-DD date.
func checkCaseDays(days map[string]string) error {
	for record, day := range days {
		if record == "" || record == "__proto__" {
			return fmt.Errorf("case days: record id %q is empty or __proto__", record)
		}
		parsed, err := time.Parse("2006-01-02", day)
		if err != nil || parsed.Format("2006-01-02") != day {
			return fmt.Errorf("case days: day %q of record %q is not a YYYY-MM-DD date", day, record)
		}
	}
	return nil
}

// unsealedReasons are the reasons ReceiptsUnsealed takes.
var unsealedReasons = map[string]bool{"": true, "paid": true, "missed": true, "served": true, "no_invoice": true, "records_only": true}

// checkReceipts refuses a receipt that is not JSON, or one named by an empty
// deal id or "__proto__", so a report page never carries a receipt it cannot
// parse or reach. A deal id may contain "::": a subject id is any string
// (evidencebook#116), and the page looks a deal up by the whole id. A
// deal id given twice, or in more than one of carried, withheld, not closed and unsealed,
// is refused too.
func checkReceipts(receipts map[string]string, withheld, notClosed []string, unsealed, deals map[string]string) error {
	if deals != nil && receipts == nil && withheld == nil && notClosed == nil && unsealed == nil {
		return fmt.Errorf("receipt deals are given for a page that carries no receipts")
	}
	for claim, deal := range deals {
		if claim == "" || claim == "__proto__" {
			return fmt.Errorf("receipt deals: claim id %q is empty or __proto__", claim)
		}
		if err := checkReceiptDealID(deal); err != nil {
			return err
		}
	}
	unsealedDeals := make([]string, 0, len(unsealed))
	for deal, reason := range unsealed {
		if !unsealedReasons[reason] {
			return fmt.Errorf("receipt for deal %q: %q is not a reason a deal is unsealed", deal, reason)
		}
		unsealedDeals = append(unsealedDeals, deal)
	}
	sort.Strings(unsealedDeals)
	seen := make(map[string]bool, len(withheld)+len(notClosed)+len(unsealed))
	for _, deals := range [][]string{withheld, notClosed, unsealedDeals} {
		for _, deal := range deals {
			if err := checkReceiptDealID(deal); err != nil {
				return err
			}
			if _, carried := receipts[deal]; carried || seen[deal] {
				return fmt.Errorf("receipt for deal %q is given more than once (carried, withheld, not closed or unsealed)", deal)
			}
			seen[deal] = true
		}
	}
	for deal, text := range receipts {
		if err := checkReceiptDealID(deal); err != nil {
			return err
		}
		if !json.Valid([]byte(text)) {
			return fmt.Errorf("receipt for deal %q is not JSON", deal)
		}
	}
	return nil
}

func checkReceiptDealID(deal string) error {
	// "__proto__" is refused because the page reads its options as an
	// object literal, where that key sets a prototype and no own member.
	if deal == "" || deal == "__proto__" {
		return fmt.Errorf("receipt deal id %q is empty or __proto__", deal)
	}
	return nil
}

// invisible reports a format or default-ignorable character, which a pack id
// must not carry (the viewer's readWordingPack refuses it, capsule-viewer#851).
func invisible(r rune) bool {
	return unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
}

// CheckWordingPack checks a wording pack against its digest and its shape
// and returns its entries. The bytes are hashed exactly as given. It answers
// as the viewer's readWordingPack does (vectors/wording-pack-check). Of a key
// it checks only the grammar: which keys a view reads is the viewer's, and a
// key it does not read is left to its owner.
func CheckWordingPack(w Wording) (map[string]string, error) {
	if !hexPin.MatchString(w.SHA256) {
		return nil, fmt.Errorf("wording sha256 is not a lowercase hex SHA-256")
	}
	sum := sha256.Sum256([]byte(w.Pack))
	if hex.EncodeToString(sum[:]) != w.SHA256 {
		return nil, fmt.Errorf("wording pack bytes do not hash to its wording_sha256")
	}
	var pack map[string]interface{}
	decoder := json.NewDecoder(strings.NewReader(w.Pack))
	decoder.UseNumber()
	if err := decoder.Decode(&pack); err != nil || decoder.More() {
		return nil, fmt.Errorf("wording pack is not JSON")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("wording pack is not JSON")
	}
	bad := fmt.Errorf("wording pack is not an %s object", wordingPackVersion)
	for key := range pack {
		switch key {
		case "wording_pack_version", "id", "locale", "entries":
		default:
			return nil, bad
		}
	}
	id, idOK := pack["id"].(string)
	idOK = idOK && id != "" && strings.IndexFunc(id, invisible) < 0
	tag, tagOK := pack["locale"].(string)
	raw, entriesOK := pack["entries"].(map[string]interface{})
	if pack["wording_pack_version"] != wordingPackVersion || !idOK ||
		!tagOK || !locale.MatchString(tag) || !entriesOK || len(raw) == 0 {
		return nil, bad
	}
	entries := map[string]string{}
	for key, value := range raw {
		text, ok := value.(string)
		if !ok || text == "" || strings.IndexFunc(text, invisible) >= 0 || !wordingKey.MatchString(key) {
			return nil, bad
		}
		// The core. prefix is reserved for the core's own text (contract
		// section 7.4): a pack that carries such a key is refused at load, as
		// one whose bytes do not hash to its wording_sha256 is.
		if strings.HasPrefix(key, "core.") {
			return nil, fmt.Errorf("wording pack carries the reserved key %q", key)
		}
		// A pack may not name a layout document yet (capsule-viewer#1231): the
		// viewer refuses such a pack whole, so a page is never built with its
		// title, as the TS builder does not.
		if key == "layout.id" || key == "layout.sha256" {
			return nil, fmt.Errorf("wording pack names a layout document (%q), which a pack may not do yet", key)
		}
		entries[key] = text
	}
	return entries, nil
}

// StylePinsError is returned when a module's manifest pins other
// stylesheets than the module carries (contract section 5.1). No page is
// written; the error names both lists.
type StylePinsError struct {
	// Module is the manifest's id.
	Module string
	// ManifestStyleSHA256 is the manifest's executable.style_sha256, as given.
	ManifestStyleSHA256 []string
	// ModuleStyleSHA256 is the module's StyleSHA256, as given.
	ModuleStyleSHA256 []string
}

func (e *StylePinsError) Error() string {
	return fmt.Sprintf("module manifest %s style_sha256 [%s] does not equal the module's style pins [%s] as a set; no page is written",
		e.Module, strings.Join(e.ManifestStyleSHA256, ", "), strings.Join(e.ModuleStyleSHA256, ", "))
}

// moduleManifest is the part of a presentation manifest the offline
// builder checks against the module it inlines.
type moduleManifest struct {
	ID         string `json:"id"`
	Executable *struct {
		Carrier      string   `json:"carrier"`
		ScriptSHA256 string   `json:"script_sha256"`
		StyleSHA256  []string `json:"style_sha256"`
	} `json:"executable"`
}

func pinSet(pins []string) map[string]bool {
	set := make(map[string]bool, len(pins))
	for _, pin := range pins {
		set[pin] = true
	}
	return set
}

// checkModuleManifest checks a module given with its manifest: the
// manifest pins this module-slot script, and its style_sha256 equals the
// module's StyleSHA256 as a set (an absent list is empty).
func checkModuleManifest(m Module) error {
	if len(m.Manifest) == 0 {
		return nil
	}
	var manifest moduleManifest
	if err := json.Unmarshal(m.Manifest, &manifest); err != nil {
		return fmt.Errorf("module manifest is not a presentation manifest: %w", err)
	}
	if manifest.Executable == nil || manifest.Executable.Carrier != "module-slot" ||
		manifest.Executable.ScriptSHA256 != m.SHA256 {
		return fmt.Errorf("module manifest %s does not pin this module-slot script (sha256 %s)", manifest.ID, m.SHA256)
	}
	declared, carried := pinSet(manifest.Executable.StyleSHA256), pinSet(m.StyleSHA256)
	same := len(declared) == len(carried)
	for pin := range declared {
		same = same && carried[pin]
	}
	if !same {
		return &StylePinsError{
			Module:              manifest.ID,
			ManifestStyleSHA256: append([]string{}, manifest.Executable.StyleSHA256...),
			ModuleStyleSHA256:   append([]string{}, m.StyleSHA256...),
		}
	}
	return nil
}

// checkSettings checks what every packaging checks before it writes
// anything (buildPresentation's scopeAndVerify and refuseRefusedModules):
// the audience, the depth, each module against its manifest, and the
// wording pack and the contract. It returns the page title: the Title
// setting, else the wording pack's page.title, else "".
func checkSettings(o OfflineOptions) (string, error) {
	if o.Audience == "" {
		return "", fmt.Errorf("audience is required")
	}
	switch o.Depth {
	case "", "L0", "L1", "L2":
	default:
		return "", fmt.Errorf("depth is not L0, L1 or L2")
	}
	switch o.TrustCopy {
	case "", "private", "shared":
	default:
		return "", fmt.Errorf("trust copy is not private or shared")
	}
	for _, module := range o.Modules {
		if err := checkModuleManifest(module); err != nil {
			return "", err
		}
	}
	title := o.Title
	if o.Wording != nil {
		entries, err := CheckWordingPack(*o.Wording)
		if err != nil {
			return "", err
		}
		if title == "" {
			title = entries[WordingTitleKey]
		}
	}
	if o.Contract != nil {
		if _, err := CheckContract(*o.Contract); err != nil {
			return "", err
		}
	}
	return title, nil
}

// checkCharts decodes each chart spec and checks it against the dataset
// the bundle's root Result names (chartspec.DatasetOf), the build-time half
// of the check the page runs again before it draws. It returns the decoded
// specs, or an error naming the first chart refused; no page is written.
func checkCharts(bundleObject map[string]interface{}, charts []json.RawMessage) ([]interface{}, error) {
	if len(charts) == 0 {
		return nil, nil
	}
	specs := make([]interface{}, len(charts))
	for i, raw := range charts {
		decoder := json.NewDecoder(strings.NewReader(string(raw)))
		decoder.UseNumber()
		if err := decoder.Decode(&specs[i]); err != nil {
			return nil, fmt.Errorf("chart %d is not JSON; no page is written", i+1)
		}
		if _, err := decoder.Token(); err != io.EOF {
			return nil, fmt.Errorf("chart %d is not JSON; no page is written", i+1)
		}
	}
	dataset, err := chartspec.DatasetOf(bundleObject)
	for i, spec := range specs {
		if err == nil {
			if chartspec.IsView(spec) {
				_, err = chartspec.CheckView(spec, dataset)
			} else {
				_, err = chartspec.Check(spec, dataset)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("chart %d is refused: %w; no page is written", i+1, err)
		}
		specs[i] = integerSpelling(spec)
	}
	return specs, nil
}

// integerSpelling rewrites every number of a checked spec in its integer
// form: Check accepts only safe integers, but a json.Number keeps its
// spelling ("1.0", "1e2"), which canonical JSON refuses. TypeScript's
// JSON.parse reads the same text as the integer, so both builders carry it.
func integerSpelling(value interface{}) interface{} {
	switch v := value.(type) {
	case json.Number:
		if f, err := strconv.ParseFloat(v.String(), 64); err == nil {
			return json.Number(strconv.FormatInt(int64(f), 10))
		}
	case []interface{}:
		for i, item := range v {
			v[i] = integerSpelling(item)
		}
	case map[string]interface{}:
		for k, item := range v {
			v[k] = integerSpelling(item)
		}
	}
	return value
}

// renderOptions is the options argument a bootstrap passes to
// renderEvidenceGraph, as JCS text escaped for an inline script: the
// audience, the format, and the depth, wording pack, contract, checked
// chart specs and verifier hint when set.
func renderOptions(o OfflineOptions, format string, charts []interface{}) (string, error) {
	options := map[string]interface{}{"audience": o.Audience, "format": format}
	if len(o.CandidateKeys) > 0 {
		keys := make([]interface{}, len(o.CandidateKeys))
		for i, k := range o.CandidateKeys {
			// pub as numbers: the runtime reads it back with Uint8Array.from.
			pub := make([]interface{}, len(k.Pub))
			for j, b := range k.Pub {
				pub[j] = json.Number(strconv.Itoa(int(b)))
			}
			keys[i] = map[string]interface{}{"kty": json.Number(strconv.FormatInt(k.Kty, 10)), "alg": json.Number(strconv.FormatInt(k.Alg, 10)), "crv": json.Number(strconv.FormatInt(k.Crv, 10)), "pub": pub}
		}
		options["candidateKeys"] = keys
		options["candidateKeysSource"] = "page"
	}
	if len(charts) > 0 {
		options["charts"] = charts
	}
	if o.Depth != "" {
		options["depth"] = o.Depth
	}
	if o.Wording != nil {
		options["wording"] = map[string]interface{}{"pack": o.Wording.Pack, "sha256": o.Wording.SHA256}
	}
	if o.Contract != nil {
		options["contract"] = map[string]interface{}{"text": o.Contract.Text, "sha256": o.Contract.SHA256}
	}
	if o.Receipts != nil || o.ReceiptsWithheld != nil || o.ReceiptsNotClosed != nil || o.ReceiptsUnsealed != nil {
		receipts := make(map[string]interface{}, len(o.Receipts)+len(o.ReceiptsWithheld)+len(o.ReceiptsNotClosed)+len(o.ReceiptsUnsealed))
		for deal, text := range o.Receipts {
			receipts[deal] = text
		}
		for _, deal := range o.ReceiptsWithheld {
			receipts[deal] = nil
		}
		for _, deal := range o.ReceiptsNotClosed {
			receipts[deal] = map[string]interface{}{"state": "not-closed"}
		}
		for deal, reason := range o.ReceiptsUnsealed {
			entry := map[string]interface{}{"state": "unsealed"}
			if reason != "" {
				entry["reason"] = reason
			}
			receipts[deal] = entry
		}
		options["receipts"] = receipts
	}
	if o.ReceiptDeals != nil {
		deals := make(map[string]interface{}, len(o.ReceiptDeals))
		for claim, deal := range o.ReceiptDeals {
			deals[claim] = deal
		}
		options["receiptDeals"] = deals
	}
	if o.VerifierHint != "" {
		options["verifierHint"] = o.VerifierHint
	}
	if o.VerifyCommand != "" {
		options["verifyCommand"] = o.VerifyCommand
	}
	if o.VerifierReport != "" {
		report, err := verifierReportValue(o.VerifierReport)
		if err != nil {
			return "", err
		}
		options["verifierReport"] = report
	}
	if len(o.CaseDays) > 0 {
		days := make(map[string]interface{}, len(o.CaseDays))
		for record, day := range o.CaseDays {
			days[record] = day
		}
		options["caseDays"] = days
	}
	if o.TrustCopy != "" {
		options["trust"] = map[string]interface{}{"copy": o.TrustCopy}
	}
	if o.Demo {
		options["demo"] = true
	}
	receiptPage, err := addReceiptPageOptions(options, o)
	if err != nil {
		return "", err
	}
	encoded, err := canonical.JCS(options)
	if err != nil {
		return "", err
	}
	text := escapeJSONForHTMLScript(string(encoded))
	// The receipt page's options hold the host's free text, which may spell one
	// of the shell's placeholders (__TITLE_SLOT__ and the rest), and the shell
	// refuses a bootstrap that holds one. Underscores occur only inside JSON
	// strings, so escaping every "__" keeps the decoded value.
	if receiptPage {
		text = strings.ReplaceAll(text, "__", `\u005f\u005f`)
	}
	return text, nil
}

// addReceiptPageOptions puts the receipt page's options in options and reports
// whether there was one.
func addReceiptPageOptions(options map[string]interface{}, o OfflineOptions) (bool, error) {
	added := false
	set := func(name string, value interface{}) {
		options[name], added = value, true
	}
	for _, member := range []struct{ name, text string }{
		{"countersignedCopy", o.CountersignedCopy},
		{"heldOrders", o.HeldOrders},
		{"keptDocuments", o.KeptDocuments},
		{"judged", o.Judged},
		{"orderChecks", o.OrderChecks},
	} {
		if member.text == "" {
			continue
		}
		// The holder's held orders and kept documents are never in a page made
		// to send.
		if (member.name == "heldOrders" || member.name == "keptDocuments") && o.TrustCopy == "shared" {
			continue
		}
		value, err := jsonOptionValue(member.name, member.text)
		if err != nil {
			return false, err
		}
		set(member.name, value)
	}
	if o.YouChose != nil {
		set("youChose", stringList(o.YouChose))
	}
	if len(o.ApprovalNotes) > 0 {
		set("approvalNotes", stringList(o.ApprovalNotes))
	}
	if o.YouSaidNo {
		set("youSaidNo", true)
	}
	if o.GuestRun {
		set("guestRun", true)
	}
	return added, nil
}

func stringList(list []string) []interface{} {
	out := make([]interface{}, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

// verifierReportValue reads a verifier report's JSON text as the value the
// page's options carry, refusing text that is not one JSON value or holds a
// number canonical JSON cannot write.
func verifierReportValue(text string) (interface{}, error) {
	return jsonOptionValue("verifier report", text)
}

// jsonOptionValue reads one option's JSON text, what names it in a refusal.
func jsonOptionValue(what, text string) (interface{}, error) {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var value interface{}
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("%s is not JSON; no page is written", what)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("%s is not JSON; no page is written", what)
	}
	if _, err := canonical.JCS(value); err != nil {
		return nil, fmt.Errorf("%s cannot be carried: %w; no page is written", what, err)
	}
	if hasProtoMember(value) {
		return nil, fmt.Errorf(`%s has a member named "__proto__", which the page's options would read as a prototype; no page is written`, what)
	}
	return value, nil
}

// hasProtoMember reports a "__proto__" member at any depth: the page reads
// its options as an object literal, where that name sets the prototype
// instead of holding the member's value.
func hasProtoMember(value interface{}) bool {
	switch v := value.(type) {
	case map[string]interface{}:
		for name, member := range v {
			if name == "__proto__" || hasProtoMember(member) {
				return true
			}
		}
	case []interface{}:
		for _, member := range v {
			if hasProtoMember(member) {
				return true
			}
		}
	}
	return false
}

// BuildOfflineHTML packages a (scoped) bundle as one self-contained offline
// file with its per-page CSP. The default settings (audience "*", nothing
// else) write exactly EmitEvidenceGraphHTML's page. Each module's script
// and stylesheet pins reach the CSP; a module given with its manifest is
// checked against it first (checkModuleManifest), and on a mismatch no page
// is written. So with Charts: every spec is checked against the bundle's
// dataset first (checkCharts), and one refused chart writes no page.
func BuildOfflineHTML(value interface{}, runtime []byte, o OfflineOptions) (string, error) {
	bundleObject, ok := value.(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("bundle is not a JSON object")
	}
	title, err := checkSettings(o)
	if err != nil {
		return "", err
	}
	charts, err := checkCharts(bundleObject, o.Charts)
	if err != nil {
		return "", err
	}
	if err := checkReceipts(o.Receipts, o.ReceiptsWithheld, o.ReceiptsNotClosed, o.ReceiptsUnsealed, o.ReceiptDeals); err != nil {
		return "", err
	}
	if err := checkCaseDays(o.CaseDays); err != nil {
		return "", err
	}
	bootstrap := DefaultBootstrap
	if o.Audience != "*" || o.Depth != "" || o.Wording != nil || o.Contract != nil || len(charts) > 0 || o.Receipts != nil || o.ReceiptsWithheld != nil || o.ReceiptsNotClosed != nil || o.ReceiptsUnsealed != nil || o.VerifierHint != "" || o.VerifyCommand != "" || o.VerifierReport != "" || o.TrustCopy != "" || o.CountersignedCopy != "" || o.HeldOrders != "" || o.KeptDocuments != "" || o.Judged != "" || o.OrderChecks != "" || o.YouChose != nil || len(o.ApprovalNotes) > 0 || o.YouSaidNo || o.GuestRun || o.Demo || len(o.CaseDays) > 0 || len(o.CandidateKeys) > 0 {
		options, err := renderOptions(o, "html", charts)
		if err != nil {
			return "", err
		}
		bootstrap = `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ` + options + `);`
	}
	return EmitEvidenceGraphHTMLWithOptions(bundleObject, runtime, Options{
		Title:             title,
		ThemeCSS:          o.ThemeCSS,
		CoreRuntimeSHA256: o.CoreRuntimeSHA256,
		Modules:           o.Modules,
		Bootstrap:         bootstrap,
		Notices:           o.Notices,
		Pack:              o.Pack,
	})
}

// PresentationFragment is the fragment permalink payload.
type PresentationFragment struct {
	Audience          string
	Presentation      string
	Depth             string
	Title             string
	ThemeCSS          string
	Wording           *Wording
	Contract          *Contract
	CoreRuntimeSHA256 string
	ModuleSHA256      []string
	Bundle            interface{}
}

// DecodePresentationFragment decodes and checks a fragment token (a leading
// '#' is allowed) with the Evidence Bundle permalink codec. A token over
// maxLength (FragmentTokenMaxLength when 0) is refused before decoding.
func DecodePresentationFragment(token string, maxLength int) (*PresentationFragment, error) {
	if maxLength <= 0 {
		maxLength = FragmentTokenMaxLength
	}
	body := strings.TrimLeft(token, "#")
	if len(body) > maxLength {
		return nil, fmt.Errorf("fragment token is %d characters, over the %d-character maximum; it is refused, never truncated", len(body), maxLength)
	}
	value, err := bundle.DecodeFragment(body)
	if err != nil {
		return nil, err
	}
	return checkPresentationFragment(value)
}

// checkPresentationFragment checks a decoded fragment payload (TypeScript's
// checkPresentationFragment) and returns it as a PresentationFragment.
func checkPresentationFragment(value interface{}) (*PresentationFragment, error) {
	object, ok := value.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("presentation fragment: not a JSON object")
	}
	fail := func(why string) (*PresentationFragment, error) {
		return nil, fmt.Errorf("presentation fragment: %s", why)
	}
	known := map[string]bool{"fragment_version": true, "audience": true, "presentation": true, "depth": true,
		"title": true, "theme_css": true, "wording": true, "contract": true, "core_runtime_sha256": true, "module_sha256": true, "bundle": true}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !known[key] {
			return fail(fmt.Sprintf("unknown member %q", key))
		}
	}
	str := func(key string) (string, bool) {
		value, present := object[key]
		if !present {
			return "", true
		}
		text, ok := value.(string)
		return text, ok
	}
	out := &PresentationFragment{}
	if object["fragment_version"] != PresentationFragmentVersion {
		return fail("fragment_version is not " + PresentationFragmentVersion)
	}
	var okAll bool
	if out.Audience, okAll = str("audience"); !okAll || out.Audience == "" {
		return fail("audience is not a non-empty string")
	}
	if out.Presentation, okAll = str("presentation"); !okAll || out.Presentation == "" {
		return fail("presentation is not a non-empty string")
	}
	if out.Depth, okAll = str("depth"); !okAll {
		return fail("depth is not L0, L1 or L2")
	}
	if _, present := object["depth"]; present && out.Depth != "L0" && out.Depth != "L1" && out.Depth != "L2" {
		return fail("depth is not L0, L1 or L2")
	}
	if out.Title, okAll = str("title"); !okAll {
		return fail("title is not a string")
	}
	if out.ThemeCSS, okAll = str("theme_css"); !okAll {
		return fail("theme_css is not a string")
	}
	if raw, present := object["wording"]; present {
		w, ok := raw.(map[string]interface{})
		pack, packOK := w["pack"].(string)
		sum, sumOK := w["sha256"].(string)
		if !ok || len(w) != 2 || !packOK || !sumOK || !hexPin.MatchString(sum) {
			return fail("wording is not {pack, sha256}")
		}
		out.Wording = &Wording{Pack: pack, SHA256: sum}
	}
	if raw, present := object["contract"]; present {
		c, ok := raw.(map[string]interface{})
		text, textOK := c["text"].(string)
		sum, sumOK := c["sha256"].(string)
		if !ok || len(c) != 2 || !textOK || !sumOK || !hexPin.MatchString(sum) {
			return fail("contract is not {text, sha256}")
		}
		out.Contract = &Contract{Text: text, SHA256: sum}
	}
	if out.CoreRuntimeSHA256, okAll = str("core_runtime_sha256"); !okAll || !hexPin.MatchString(out.CoreRuntimeSHA256) {
		return fail("core_runtime_sha256 is not a lowercase hex SHA-256")
	}
	pins, ok := object["module_sha256"].([]interface{})
	if !ok {
		return fail("module_sha256 is not a list of lowercase hex SHA-256 pins")
	}
	for _, raw := range pins {
		pin, ok := raw.(string)
		if !ok || !hexPin.MatchString(pin) {
			return fail("module_sha256 is not a list of lowercase hex SHA-256 pins")
		}
		out.ModuleSHA256 = append(out.ModuleSHA256, pin)
	}
	bundleValue, present := object["bundle"]
	if !present {
		return fail("bundle is missing")
	}
	out.Bundle = bundleValue
	return out, nil
}

// FragmentTooLargeError refuses a fragment token over its budget, or a
// permalink URL over FragmentURLMaxLength. Nothing is truncated.
type FragmentTooLargeError struct {
	Length    int
	MaxLength int
	// Subject is "fragment token" or "permalink URL".
	Subject string
}

func (e *FragmentTooLargeError) Error() string {
	return fmt.Sprintf("%s is %d characters, over the %d-character maximum; it is refused, never truncated. Share the offline .html instead.",
		e.Subject, e.Length, e.MaxLength)
}

// EncodePresentationFragment checks a payload and encodes it as a fragment
// token with the Evidence Bundle permalink codec (TypeScript's
// encodePresentationFragment). A token over maxLength (FragmentTokenMaxLength
// when 0, never above it) is refused with *FragmentTooLargeError; with a
// viewerURL, so is a URL "viewerURL#token" over FragmentURLMaxLength, counted
// in UTF-16 code units as a browser counts it. Empty optional strings are
// absent members.
func EncodePresentationFragment(p PresentationFragment, maxLength int, viewerURL string) (token, url string, err error) {
	if maxLength == 0 {
		maxLength = FragmentTokenMaxLength
	}
	if maxLength < 1 || maxLength > FragmentTokenMaxLength {
		return "", "", fmt.Errorf("maxLength must be an integer from 1 to %d", FragmentTokenMaxLength)
	}
	payload := map[string]interface{}{
		"fragment_version":    PresentationFragmentVersion,
		"audience":            p.Audience,
		"presentation":        p.Presentation,
		"core_runtime_sha256": p.CoreRuntimeSHA256,
		"bundle":              p.Bundle,
	}
	for key, value := range map[string]string{"depth": p.Depth, "title": p.Title, "theme_css": p.ThemeCSS} {
		if value != "" {
			payload[key] = value
		}
	}
	if p.Wording != nil {
		payload["wording"] = map[string]interface{}{"pack": p.Wording.Pack, "sha256": p.Wording.SHA256}
	}
	if p.Contract != nil {
		payload["contract"] = map[string]interface{}{"text": p.Contract.Text, "sha256": p.Contract.SHA256}
	}
	pins := make([]interface{}, len(p.ModuleSHA256))
	for i, pin := range p.ModuleSHA256 {
		pins[i] = pin
	}
	payload["module_sha256"] = pins
	if _, err := checkPresentationFragment(payload); err != nil {
		return "", "", err
	}
	if token, err = bundle.EncodeFragment(payload); err != nil {
		return "", "", err
	}
	if len(token) > maxLength {
		return "", "", &FragmentTooLargeError{Length: len(token), MaxLength: maxLength, Subject: "fragment token"}
	}
	if viewerURL == "" {
		return token, "", nil
	}
	if strings.Contains(viewerURL, "#") {
		return "", "", fmt.Errorf("viewerUrl must not already carry a fragment")
	}
	url = viewerURL + "#" + token
	if length := len(utf16.Encode([]rune(url))); length > FragmentURLMaxLength {
		return "", "", &FragmentTooLargeError{Length: length, MaxLength: FragmentURLMaxLength, Subject: "permalink URL"}
	}
	return token, url, nil
}

// FragmentOptions are the fragment permalink's settings: the offline file's,
// which the fragment carries so the hand-back rebuilds that file, and the
// link's own.
type FragmentOptions struct {
	OfflineOptions
	// Presentation is the module id the caller resolved; "" is "auto".
	Presentation string
	// MaxLength is the token budget: FragmentTokenDefaultBudget when 0, at
	// most FragmentTokenMaxLength.
	MaxLength int
	// ViewerURL, when set, is the viewer address the token is appended to.
	ViewerURL string
}

// BuiltFragment is a fragment permalink: the token, the URL when a viewer
// address was given, and the payload the token carries.
type BuiltFragment struct {
	Fragment string
	URL      string
	Payload  PresentationFragment
}

// BuildPresentationFragment packages a (scoped) bundle as a fragment
// permalink, the Go twin of buildPresentation's "fragment" format: for the
// same bundle, runtime and settings the two write the same token. It
// checks the settings as BuildOfflineHTML does, and the runtime and each
// module against its pin, since the fragment carries the pins and not the
// code. A token over the budget is *FragmentTooLargeError: the packaging
// is unavailable, never truncated.
func BuildPresentationFragment(value interface{}, runtime []byte, o FragmentOptions) (*BuiltFragment, error) {
	if _, err := checkSettings(o.OfflineOptions); err != nil {
		return nil, err
	}
	// A fragment rebuilds its page from the token, which carries no notice:
	// a diagnostic page's warning must not vanish on the way back.
	if o.Notices != nil {
		return nil, fmt.Errorf("a fragment permalink carries no notices; build the html page to carry them")
	}
	if o.Pack {
		return nil, fmt.Errorf("a fragment permalink is not packed; build the html page to pack it")
	}
	// The token carries no such member: a rebuilt page must not lose the mark.
	if o.Demo {
		return nil, fmt.Errorf("a fragment permalink carries no sample-data mark; build the html page to carry it")
	}
	sum := sha256.Sum256(runtime)
	runtimePin := hex.EncodeToString(sum[:])
	if o.CoreRuntimeSHA256 != "" && o.CoreRuntimeSHA256 != runtimePin {
		return nil, fmt.Errorf("browser IIFE does not match its SHA-256 pin")
	}
	payload := PresentationFragment{
		Audience:          o.Audience,
		Presentation:      o.Presentation,
		Depth:             o.Depth,
		Title:             o.Title,
		ThemeCSS:          o.ThemeCSS,
		Wording:           o.Wording,
		Contract:          o.Contract,
		CoreRuntimeSHA256: runtimePin,
		ModuleSHA256:      []string{},
		Bundle:            value,
	}
	if payload.Presentation == "" {
		payload.Presentation = "auto"
	}
	for index, module := range o.Modules {
		if err := checkPin(fmt.Sprintf("module %d", index), module.SHA256, string(module.Code)); err != nil {
			return nil, err
		}
		payload.ModuleSHA256 = append(payload.ModuleSHA256, module.SHA256)
	}
	maxLength := o.MaxLength
	if maxLength == 0 {
		maxLength = FragmentTokenDefaultBudget
	}
	token, url, err := EncodePresentationFragment(payload, maxLength, o.ViewerURL)
	if err != nil {
		return nil, err
	}
	return &BuiltFragment{Fragment: token, URL: url, Payload: payload}, nil
}

// OfflineHTMLFromFragment is the hand-back: it rebuilds the exact offline
// file a fragment was made from. The fragment carries pins, not code; the
// runtime and modules given here must match them, or it refuses.
func OfflineHTMLFromFragment(token string, runtime []byte, modules []Module) (string, error) {
	payload, err := DecodePresentationFragment(token, 0)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(runtime)
	runtimePin := hex.EncodeToString(sum[:])
	if runtimePin != payload.CoreRuntimeSHA256 {
		return "", fmt.Errorf("this runtime is not the one the fragment was built with")
	}
	if len(modules) != len(payload.ModuleSHA256) {
		return "", fmt.Errorf("these modules are not the ones the fragment was built with")
	}
	for i, module := range modules {
		if module.SHA256 != payload.ModuleSHA256[i] {
			return "", fmt.Errorf("these modules are not the ones the fragment was built with")
		}
	}
	return BuildOfflineHTML(payload.Bundle, runtime, OfflineOptions{
		Audience:          payload.Audience,
		Depth:             payload.Depth,
		Title:             payload.Title,
		ThemeCSS:          payload.ThemeCSS,
		Wording:           payload.Wording,
		Contract:          payload.Contract,
		CoreRuntimeSHA256: runtimePin,
		Modules:           modules,
	})
}

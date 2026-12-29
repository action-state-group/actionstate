// SPDX-License-Identifier: Apache-2.0

// Package standardhistory implements the standard_history/1 to
// standard_history/7 derivations (the company copy of standard-history-v0.md, cited as SH;
// /3 is SH §11, /4 is SH §12, /5 is SH §14, /6 is SH §15 and /7 is SH §16): DeriveAs builds a
// card of any of them from the deal entries (SH §5.2, §11.2), the policy's
// window and digest (SH §5.1) and the anchor; CheckAs reports the six
// card properties of SH §6 for a card, under the token the request named,
// from whatever the caller holds beside it. Derive and Check are DeriveAs and
// CheckAs for standard_history/1.
//
// These derive a company card: agent-action-capsule's REGISTRY.md registers none of these tokens, and the
// company spec defines them. The code stays here because company consumers import it.
//
// It is at parity with the Python reference,
// deal/python/actionstate_deal/standard_history_card.py. The company-held
// standard-history-v0 vectors are the package's tests.
package standardhistory

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
)

// Derivation is the derivation token standard_history/1 (SH §3).
const Derivation = "standard_history/1"

// Derivation2 is the derivation token standard_history/2 (SH §3), whose card
// also counts the counted deals with no recorded amount, in `unpriced`
// (SH §4, §5.3).
const Derivation2 = "standard_history/2"

// Derivation3 is the derivation token standard_history/3 (SH §11), whose card
// counts each deal's outcome from its term rows, counts the deals that did not
// hold that the holder remedied or whose ruling it did not honour, and carries
// the shelf log's coverage start.
const Derivation3 = "standard_history/3"

// Derivation4 is the derivation token standard_history/4 (SH §12): /3 except
// that it leaves no deal out for want of a witness time, so its deal entry has
// no left_out and its card no not_counted tally.
const Derivation4 = "standard_history/4"

// Derivation5 is the derivation token standard_history/5 (SH §14): /4 except
// that it counts every deal in the window, shop purchases paid up front
// included, and tallies them in shop_preauth.
const Derivation5 = "standard_history/5"

// Derivation6 is the derivation token standard_history/6 (SH §15): /5 with
// the counts by kind added: returns by who recorded them, condition claims
// lost, deliveries by who confirmed them, and rows whose kind is not stated.
const Derivation6 = "standard_history/6"

// Derivation7 is the derivation token standard_history/7 (SH §16): /6 with each
// dispute's outcome counted as provisional or final.
const Derivation7 = "standard_history/7"

// Derivation8 is the derivation token standard_history/8 (SH §17): /7 with
// two seller tallies added: the disputes received on deals the holder
// provided that are still unanswered with the response window passed, or that
// still wait for an answer, and those deals by the forum classes their agreements
// name.
const Derivation8 = "standard_history/8"

// Derivation9 is the derivation token standard_history/9 (SH §18): /8 with
// the card's counts labelled self reported, a business holder's declaration,
// and, on such a card, its deals with a payment tallied by whether a record
// neither party made shows each payment settled.
const Derivation9 = "standard_history/9"

// sellerTallied reports whether the token has the seller tallies of /8 (SH
// §17, §18).
func sellerTallied(derivation string) bool {
	return derivation == Derivation8 || derivation == Derivation9
}

// countsLabel is the one value of a /9 card's counts_label (SH §18.1), and
// holderBusiness that of holder_business (SH §18.3).
const (
	countsLabel    = "self_reported"
	holderBusiness = "declared"
)

// outsidePaymentParts are a business holder's outside_payment parts (SH §18.3).
var outsidePaymentParts = []string{"settled_outside", "no_outside_record"}

// kinded reports whether the token has the counts by kind of /6 (SH §15, §16, §17).
func kinded(derivation string) bool {
	return derivation == Derivation6 || derivation == Derivation7 || sellerTallied(derivation)
}

// finalitied reports whether the token counts a ruled dispute as provisional
// or final (SH §16, §17).
func finalitied(derivation string) bool {
	return derivation == Derivation7 || sellerTallied(derivation)
}

// countsAll reports whether the token counts every deal in the window, shop
// purchases paid up front included (SH §14, §15).
func countsAll(derivation string) bool {
	return derivation == Derivation5 || kinded(derivation)
}

// shelf reports whether the token counts a shelf log's deals from their term
// rows (SH §11, §12, §14).
func shelf(derivation string) bool {
	return derivation == Derivation3 || derivation == Derivation4 || countsAll(derivation)
}

// Properties are the card properties of SH §6, in the order a verifier
// reports them.
var Properties = []string{
	"card_form", "counts_integral", "denominator", "window_from_policy", "as_of", "counts_recompute",
}

// The property statuses (IP §7.1).
const (
	Pass       = "PASS"
	Fail       = "FAIL"
	NotChecked = "NOT_CHECKED"
)

// CounterpartyClasses are the values of counterparty_class (SH §7).
var CounterpartyClasses = []string{"person_agent", "business_agent", "shop_preauth"}

const notCounted = "shop_preauth"

var (
	holderKinds     = []string{"person", "node"}
	roles           = []string{"provided", "bought"}
	outcomes        = []string{"held", "did_not_hold", "undecided"}
	happened        = []string{"stamped_by_both", "receipt_only", "no_record"}
	sides           = []string{"raised", "received"}
	disputeOutcomes = []string{"open", "for", "against", "split", "no_finding", "withdrawn"}
	// disputeOutcomes7 are a /7 card's by_outcome parts (SH §16.2): open and
	// withdrawn are not split; each other outcome is provisional or final.
	disputeOutcomes7 = []string{"open", "withdrawn", "for_provisional", "for_final", "against_provisional",
		"against_final", "split_provisional", "split_final", "no_finding_provisional", "no_finding_final"}
	finalities = []string{"provisional", "final", "none"}
	forums     = []string{"auto", "network", "rail", "external"}
	// notCounted3 are the parts of not_counted (SH §11.6).
	notCounted3 = []string{"shop_preauth", "no_witness_time"}
	rowStatuses = []string{"not_reached", "not_due", "no_statement", "waiting", "uncontested", "agreed_so_far",
		"agreed", "in_disagreement", "in_dispute", "ruled"}
	valued    = []string{"waiting", "uncontested", "agreed_so_far", "agreed", "ruled"}
	rowValues = []string{"met", "not_met"}
	remedies  = []string{"none", "due", "made", "not_honoured"}
	// unruledRemedies are the remedy states of an unmet row that is not
	// ruled (SH §11.2): none, or made by the holder's own remedy record.
	unruledRemedies = []string{"none", "made"}
	unmetStatuses   = []string{"agreed_so_far", "agreed", "uncontested"}
	owedBy          = []string{"holder", "counterparty"}
	leftOut         = []string{"no_witness_time"}
	// rowKinds are a /6 row result's kinds (SH §15.1): not_stated for a row
	// agreed without one.
	rowKinds = []string{"delivery", "condition", "warranty", "payment", "other", "not_stated"}
	statedBy = []string{"none", "holder", "counterparty", "both"}
	// returnSides are a /6 return result's recorded_by (SH §15.2).
	returnSides      = []string{"both", "buyer", "seller"}
	returnConditions = []string{"used", "unused", "differs"}
	// The /6 tallies' parts (SH §15.3).
	returnParts   = []string{"both", "buyer_only", "seller_only", "used_both", "condition_differs"}
	deliveryParts = []string{"confirmed_by_buyer", "seller_only", "other"}
	// agreedForumParts are a /8 card's agreed_forums parts (SH §17.3): the
	// deals naming no forum, then each forum class; a deal naming several
	// classes is in each, so they do not partition of.
	agreedForumParts = []string{"none", "auto", "network", "rail", "external"}
	// answers are a /8 dispute entry's answer values (SH §17.1): a valid
	// answer held as of the card's time, however late; none yet with the
	// response window open; none with the window passed; and a dispute
	// withdrawn within the window before any answer.
	answers = []string{"answered", "waiting", "unanswered", "withdrawn"}
)

type tallySpec struct {
	name  string
	parts []string
}

// talliesOf are the token's tallies of SH §4 (under /3 and /4, §11.6; under
// /5, §14).
func talliesOf(derivation string) []tallySpec {
	out := make([]tallySpec, len(tallies))
	for i, t := range tallies {
		out[i] = tallySpec(t)
	}
	if derivation == Derivation3 {
		out = append(out, tallySpec{"not_counted", notCounted3})
	}
	if shelf(derivation) {
		out = append(out, tallySpec{"remedied", []string{"count"}},
			tallySpec{"not_honoured", []string{"count"}},
			tallySpec{"local_times", []string{"count"}})
	}
	if countsAll(derivation) {
		out = append(out, tallySpec{"shop_preauth", []string{"count"}})
	}
	if kinded(derivation) {
		out = append(out, tallySpec{"returns", returnParts},
			tallySpec{"condition_claims", []string{"lost"}},
			tallySpec{"deliveries", deliveryParts},
			tallySpec{"kind_not_stated", []string{"count"}})
	}
	if sellerTallied(derivation) {
		out = append(out, tallySpec{"unanswered", []string{"count", "waiting"}},
			tallySpec{"agreed_forums", agreedForumParts})
	}
	return out
}

// controllerClasses are the one controller class /1 allows for each holder
// kind (SH §4).
var controllerClasses = map[string]string{"person": "person_declared", "node": "node_declared"}

// tallies are SH §4's tallies and their parts; `of` is every tally's
// denominator.
var tallies = []struct {
	name  string
	parts []string
}{
	{"in_window", []string{"counted", "not_counted"}},
	{"class_missing", []string{"count"}},
	{"outcomes", outcomes},
	{"roles", roles},
	{"happened", happened},
}

var cardMembers = []string{
	"derivation", "holder_kind", "controller_class", "anchor", "since", "window", "policy", "bands",
	"disputes", "in_window", "class_missing", "outcomes", "roles", "happened",
}

// members are the members of each token's card (SH §4).
var members = map[string][]string{
	Derivation:  cardMembers,
	Derivation2: append(slices.Clone(cardMembers), "unpriced"),
	Derivation3: append(slices.Clone(cardMembers), "unpriced", "coverage_start", "not_counted", "remedied", "not_honoured",
		"local_times"),
	Derivation4: append(slices.Clone(cardMembers), "unpriced", "coverage_start", "remedied", "not_honoured",
		"local_times"),
	Derivation5: append(slices.Clone(cardMembers), "unpriced", "coverage_start", "remedied", "not_honoured",
		"local_times", "shop_preauth"),
	Derivation6: append(slices.Clone(cardMembers), "unpriced", "coverage_start", "remedied", "not_honoured",
		"local_times", "shop_preauth", "returns", "condition_claims", "deliveries", "kind_not_stated"),
	Derivation7: append(slices.Clone(cardMembers), "unpriced", "coverage_start", "remedied", "not_honoured",
		"local_times", "shop_preauth", "returns", "condition_claims", "deliveries", "kind_not_stated"),
	Derivation8: append(slices.Clone(cardMembers), "unpriced", "coverage_start", "remedied", "not_honoured",
		"local_times", "shop_preauth", "returns", "condition_claims", "deliveries", "kind_not_stated",
		"unanswered", "agreed_forums"),
	Derivation9: append(slices.Clone(cardMembers), "unpriced", "coverage_start", "remedied", "not_honoured",
		"local_times", "shop_preauth", "returns", "condition_claims", "deliveries", "kind_not_stated",
		"unanswered", "agreed_forums", "counts_label"),
}

// businessMembers are what a /9 business holder's card adds (SH §18.3): both
// or neither.
var businessMembers = []string{"holder_business", "outside_payment"}

func checkToken(derivation string) error {
	if _, ok := members[derivation]; !ok {
		return fmt.Errorf("not a standard_history token: %q", derivation)
	}
	return nil
}

const maxCount = 1<<53 - 1

var (
	hex64     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	month     = regexp.MustCompile(`^\d{4}-(?:0[1-9]|1[0-2])$`)
	timeForm  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`) // IP §5.2
	valueForm = regexp.MustCompile(`^(?:0|[1-9][0-9]*)$`)                    // SR "Amounts"
	// A JSON integer literal: what Python's json reads as an int (-0 is 0).
	intLiteral = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)$`)
	// SR "Amounts" assetCode: an ISO 4217 alphabetic code (BTC included),
	// or a CAIP-19 asset type.
	currencyForm = regexp.MustCompile(`^(?:[A-Z]{3}|[-a-z0-9]{3,8}:[-_a-zA-Z0-9]{1,32}/[-a-z0-9]{3,8}:[-.%a-zA-Z0-9]{1,128})$`)
)

// Window is the policy's window (SH §5.1): Months calendar months, or All.
type Window struct {
	Months int
	All    bool
}

// MarshalJSON writes {"months": N} or {"all": true}.
func (w Window) MarshalJSON() ([]byte, error) {
	if w.All {
		return []byte(`{"all":true}`), nil
	}
	return json.Marshal(map[string]int{"months": w.Months})
}

// UnmarshalJSON reads a window, rejecting any other form.
func (w *Window) UnmarshalJSON(data []byte) error {
	v, err := decode(data)
	if err != nil {
		return err
	}
	got, ok := windowOf(v)
	if !ok {
		return fmt.Errorf("not a policy window: %s", data)
	}
	*w = got
	return nil
}

// Policy is the two members of the policy in force at the anchor that the
// card reads (SH §5.1).
type Policy struct {
	Digest string `json:"digest"`
	Window Window `json:"window"`
}

// AsOf is the anchor the card is as of, its time, and the time of the
// stream's first checkpoint; under standard_history/3 to /6 also the time of the
// shelf log's coverage start (SH §11.5).
type AsOf struct {
	Anchor              string `json:"anchor"`
	AnchorTime          string `json:"anchor_time"`
	FirstCheckpointTime string `json:"first_checkpoint_time"`
	CoverageStartTime   string `json:"coverage_start_time,omitempty"`
}

// Row is a row result of a standard_history/3 to /6 deal entry (SH §11.2): who
// owed the row and its status as of the anchor's time, with the value and
// the remedy where the row carries them (empty when absent), and Local when
// the result rests on a record with no witnessed time. Under /6 (SH §15.2) it
// also carries the row's Kind and whose statements its status rests on
// (StatedBy); /3 to /5 read neither.
type Row struct {
	OwedBy   string `json:"owed_by"`
	Status   string `json:"status"`
	Value    string `json:"value,omitempty"`
	Remedy   string `json:"remedy,omitempty"`
	Local    bool   `json:"local,omitempty"`
	Kind     string `json:"kind,omitempty"`
	StatedBy string `json:"stated_by,omitempty"`
	// unknownMember and has6 record, from JSON, a member no row result has
	// and a /6 member (kind, stated_by), which /3 to /6 refuse as the row
	// result's member sets say (SH §11.2, §15.2). Flags, not the names, so
	// that Row stays comparable.
	unknownMember, has6 bool
	// Settlement is a /9 row result's settlement (SH §18.2): the digest of
	// the settlement an outside record shows for a payment row, or null.
	Settlement Settlement `json:"settlement,omitzero"`
}

// Settlement is a row result's `settlement` member: Stated when the row has
// the member, ID "" for null.
type Settlement struct {
	Stated bool
	ID     string
	bad    bool
}

// IsZero reports a row without the member.
func (s Settlement) IsZero() bool { return !s.Stated }

// MarshalJSON writes the member's value: null or the digest.
func (s Settlement) MarshalJSON() ([]byte, error) {
	if s.ID == "" {
		return []byte("null"), nil
	}
	return json.Marshal(s.ID)
}

// UnmarshalJSON reads any value; only a /9 check refuses a malformed one.
func (s *Settlement) UnmarshalJSON(data []byte) error {
	*s = Settlement{Stated: true}
	if string(data) == "null" {
		return nil
	}
	if json.Unmarshal(data, &s.ID) != nil || !hex64.MatchString(s.ID) {
		s.bad = true
	}
	return nil
}

// UnmarshalJSON refuses a local member that is not true: SH §11.2 writes a
// row that is not local without the member.
func (r *Row) UnmarshalJSON(data []byte) error {
	// The member sets are judged on the names as written, the values read from the exact ones.
	members, err := memberNames(data)
	if err != nil {
		return err
	}
	if data, err = exactOnly(data, rowMembers6...); err != nil {
		return err
	}
	type plain Row
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	var raw struct {
		Local  json.RawMessage `json:"local"`
		Value  json.RawMessage `json:"value"`
		Remedy json.RawMessage `json:"remedy"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Local != nil && !bytes.Equal(raw.Local, []byte("true")) {
		return fmt.Errorf("row local is not true: %s", raw.Local)
	}
	// An empty value or remedy would read as an absent one (SH §11.2).
	for _, m := range []json.RawMessage{raw.Value, raw.Remedy} {
		if m != nil && (bytes.Equal(m, []byte(`""`)) || bytes.Equal(m, []byte("null"))) {
			return fmt.Errorf("row value or remedy is empty: %s", data)
		}
	}
	p.unknownMember = !subset(members, rowMembers6)
	p.has6 = slices.Contains(members, "kind") || slices.Contains(members, "stated_by")
	*r = Row(p)
	return nil
}

// UnmarshalJSON requires the at member, null or a time: SH §15.2 writes
// null for a return none of whose records has a time.
func (r *Return) UnmarshalJSON(data []byte) error {
	type plain Return
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	// SH §15.2: exactly at, recorded_by and condition.
	for _, m := range []string{"at", "recorded_by", "condition"} {
		if _, ok := raw[m]; !ok {
			return fmt.Errorf("return result without %s: %s", m, data)
		}
	}
	if len(raw) != 3 {
		return fmt.Errorf("return result with a member SH §15.2 does not name: %s", data)
	}
	*r = Return(p)
	return nil
}

// Amount is the settlement-records amount triple.
type Amount struct {
	Value      string `json:"value"`
	AssetCode  string `json:"assetCode"`
	AssetScale int    `json:"assetScale"`
}

// Dispute is one dispute about a record of a deal (SH §5.4). Under /6 (SH
// §15.2) it also carries the kind of the row it is about.
type Dispute struct {
	Side    string `json:"side"`
	Outcome string `json:"outcome"`
	Forum   string `json:"forum"`
	RowKind string `json:"row_kind,omitempty"`
	// Finality is a /7 dispute's finality as of the card's time (SH §16.1).
	Finality string `json:"finality,omitempty"`
	// Answer is a /8 dispute's answer as of the card's time (SH §17.1), one
	// of answers; "" when the entry has no answer member, which /8 refuses.
	Answer string `json:"answer,omitempty"`
	// finalityBad records a finality member that is not a string, and
	// answerBad an answer member that is not a string.
	finalityBad, answerBad bool
	// rowKindBad records a row_kind member that is not a string, which only
	// /6 reads, so that a /1 to /5 entry reads as it always has.
	rowKindBad bool
}

// UnmarshalJSON reads row_kind without failing on a value that is not a
// string: only a /6 check refuses it (checkEntry).
func (x *Dispute) UnmarshalJSON(data []byte) error {
	data, err := exactOnly(data, disputeMembers...)
	if err != nil {
		return err
	}
	type plain Dispute
	var p plain
	w := struct {
		*plain
		RowKind json.RawMessage `json:"row_kind"`
		// Finality shadows plain's, so that a value that is not a string does
		// not fail the decode; it is read below from the exact key.
		Finality json.RawMessage `json:"finality"`
		// Answer likewise (SH §17.1).
		Answer json.RawMessage `json:"answer"`
	}{plain: &p}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	if w.RowKind != nil && json.Unmarshal(w.RowKind, &p.RowKind) != nil {
		p.rowKindBad = true
	}
	// encoding/json matches member names without regard to case; SH §16.2
	// names the member `finality` exactly, so it is read from the exact key
	// alone and another case is a missing member.
	var names map[string]json.RawMessage
	if err := json.Unmarshal(data, &names); err != nil {
		return err
	}
	p.Finality, p.finalityBad = "", false
	if raw, ok := names["finality"]; ok && json.Unmarshal(raw, &p.Finality) != nil {
		p.finalityBad = true
	}
	// SH §17.1 names the member `answer` exactly, as finality.
	p.Answer, p.answerBad = "", false
	if raw, ok := names["answer"]; ok && json.Unmarshal(raw, &p.Answer) != nil {
		p.answerBad = true
	}
	*x = Dispute(p)
	return nil
}

// Return is a /6 return result (SH §15.2): the earliest time among its
// records (nil when none has one), who recorded it and the condition stated.
type Return struct {
	At         *string `json:"at"`
	RecordedBy string  `json:"recorded_by"`
	Condition  string  `json:"condition"`
}

// Deal is one deal entry (SH §5.2). A nil CounterpartyClass is a deal
// without the member. Unpriced is a deal without an amount, because the
// holder's records do not give it: every token but standard_history/1 counts
// one (SH §3), and Amount is then not read. A standard_history/3 entry
// (SH §11.2) has Rows in place of Outcome, and LeftOut when the deal is left
// out of the counted deals; a standard_history/4 or /5 entry (SH §12, §14)
// has Rows, never LeftOut, and NoWitnessTime when the deal holds no time from
// a witness its agreement names (or its agreement names none).
type Deal struct {
	Deal              string    `json:"deal"`
	AgreedAt          string    `json:"agreed_at"`
	CounterpartyClass *string   `json:"counterparty_class,omitempty"`
	LeftOut           *string   `json:"left_out,omitempty"`
	NoWitnessTime     bool      `json:"no_witness_time,omitempty"`
	Role              string    `json:"role"`
	Amount            Amount    `json:"amount"`
	Unpriced          bool      `json:"-"`
	Outcome           string    `json:"outcome,omitempty"`
	Rows              []Row     `json:"rows,omitempty"`
	Happened          string    `json:"happened"`
	Disputes          []Dispute `json:"disputes"`
	// Returns are a /6 entry's return results (SH §15.2); nil when the
	// entry has no returns member, which /6 refuses.
	Returns *[]Return `json:"returns,omitempty"`
	// Forums are a /8 entry's forum classes (SH §17.2): those the deal's
	// sealed agreement names, sorted and each once; nil when the entry has no
	// forums member, which /8 refuses.
	Forums *[]string `json:"forums,omitempty"`
	// forumsErr records a forums member that is not an array of strings.
	forumsErr error
	// returnsErr records a returns member that does not read as SH §15.2
	// says, which only /6 reports, so /1 to /5 read an entry as before;
	// members the member names read from JSON, which /3 to /6 hold to the
	// deal entry's (SH §11.2, §12, §15.2).
	returnsErr error
	members    []string
	// hasOutcome records an outcome member read from JSON, which a /3
	// entry may not carry even empty; v3Err a left_out or rows member that
	// does not read as SH §11.2 says. Both matter only under /3 to /6, so
	// that /1 and /2 read an entry as they always have.
	hasOutcome bool
	v3Err      error
}

// UnmarshalJSON refuses a counterparty_class of null, which would otherwise
// read as a deal without the member, and an amount of null or an assetScale
// that is not a JSON integer (SR "Amounts" rule 2). A deal without the amount
// member is Unpriced.
func (d *Deal) UnmarshalJSON(data []byte) error {
	members, err := memberNames(data)
	if err != nil {
		return err
	}
	if data, err = exactOnly(data, dealMembers...); err != nil {
		return err
	}
	if data, err = exactAmount(data); err != nil {
		return err
	}
	type plain Deal
	var p plain
	// left_out, no_witness_time and rows are read below, so that a value /3
	// to /5 refuses never stops a /1 or /2 entry from reading.
	w := struct {
		*plain
		LeftOut       json.RawMessage `json:"left_out"`
		NoWitnessTime json.RawMessage `json:"no_witness_time"`
		Rows          json.RawMessage `json:"rows"`
		Returns       json.RawMessage `json:"returns"`
		Forums        json.RawMessage `json:"forums"`
	}{plain: &p}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	var raw struct {
		Class   json.RawMessage `json:"counterparty_class"`
		Amount  json.RawMessage `json:"amount"`
		Outcome json.RawMessage `json:"outcome"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Class != nil && p.CounterpartyClass == nil {
		return fmt.Errorf("deal %s: counterparty_class is not a string", p.Deal)
	}
	p.hasOutcome = raw.Outcome != nil
	if w.LeftOut != nil {
		var s *string
		if json.Unmarshal(w.LeftOut, &s) != nil || s == nil {
			p.v3Err = fmt.Errorf("deal %s: left_out is not a string", p.Deal)
		}
		p.LeftOut = s
	}
	if w.NoWitnessTime != nil {
		// SH §12: present only as true.
		p.NoWitnessTime = true
		if !bytes.Equal(w.NoWitnessTime, []byte("true")) {
			p.v3Err = fmt.Errorf("deal %s: no_witness_time is not true", p.Deal)
		}
	}
	if w.Rows != nil {
		var rows []Row
		if err := json.Unmarshal(w.Rows, &rows); err != nil {
			p.v3Err = fmt.Errorf("deal %s: rows: %w", p.Deal, err)
		}
		if rows == nil {
			// null, or an empty array that a /3 entry may not carry either.
			rows = []Row{}
		}
		p.Rows = rows
	}
	if w.Returns != nil {
		var returns *[]Return
		if err := json.Unmarshal(w.Returns, &returns); err != nil {
			p.returnsErr = fmt.Errorf("deal %s: returns: %w", p.Deal, err)
		}
		p.Returns = returns
	}
	if w.Forums != nil {
		var f *[]string
		if err := json.Unmarshal(w.Forums, &f); err != nil || f == nil {
			p.forumsErr = fmt.Errorf("deal %s: forums is not an array of forum classes", p.Deal)
		}
		p.Forums = f
	}
	p.members = members
	if raw.Amount == nil {
		p.Unpriced = true
	} else {
		var amount struct {
			AssetScale json.RawMessage `json:"assetScale"`
		}
		if bytes.Equal(raw.Amount, []byte("null")) || json.Unmarshal(raw.Amount, &amount) != nil {
			return fmt.Errorf("deal %s: amount is not an object", p.Deal)
		}
		if !intLiteral.Match(amount.AssetScale) {
			return fmt.Errorf("deal %s: assetScale is not a JSON integer", p.Deal)
		}
	}
	*d = Deal(p)
	return nil
}

// MarshalJSON leaves out the amount of an Unpriced deal, so that the entry
// reads back as Unpriced.
func (d Deal) MarshalJSON() ([]byte, error) {
	type plain Deal
	if !d.Unpriced {
		return json.Marshal(plain(d))
	}
	return json.Marshal(struct {
		plain
		Amount *Amount `json:"amount,omitempty"`
	}{plain: plain(d)})
}

// parseTime reads an IP §5.2 time from year 1 on, as Python's datetime does.
func parseTime(s string) (time.Time, error) {
	if !timeForm.MatchString(s) {
		return time.Time{}, fmt.Errorf("not an IP §5.2 time: %q", s)
	}
	t, err := time.Parse("2006-01-02T15:04:05Z", s)
	if err == nil && t.Year() < 1 {
		err = fmt.Errorf("time before year 1: %q", s)
	}
	return t, err
}

// windowStart is SH §5.1: the same time of day and day of the month, months
// calendar months earlier, clamped to the last day of a shorter month. ok is
// false when that is before year 1, the first year a time can name: every
// deal is then after the start.
func windowStart(t time.Time, months int) (start time.Time, ok bool) {
	total := t.Year()*12 + int(t.Month()) - 1 - months
	year := total / 12
	if total%12 < 0 {
		year--
	}
	if year < 1 {
		return time.Time{}, false
	}
	m := time.Month(total-year*12) + 1
	last := time.Date(year, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := min(t.Day(), last)
	return time.Date(year, m, day, t.Hour(), t.Minute(), t.Second(), 0, time.UTC), true
}

func inWindow(agreed time.Time, w Window, anchor time.Time) bool {
	if agreed.After(anchor) {
		return false
	}
	if w.All {
		return true
	}
	start, ok := windowStart(anchor, w.Months)
	return !ok || !agreed.Before(start)
}

// decade is SH §5.3: floor(log10(value / 10^assetScale)), exactly
// digits(value) - assetScale - 1; nil for a zero amount.
func decade(a Amount) (*int, error) {
	if !valueForm.MatchString(a.Value) {
		return nil, fmt.Errorf("amount value is not an exact integer string: %q", a.Value)
	}
	if a.AssetScale < 0 || a.AssetScale > 255 {
		return nil, fmt.Errorf("amount assetScale out of range: %d", a.AssetScale)
	}
	if a.Value == "0" {
		return nil, nil
	}
	d := len(a.Value) - a.AssetScale - 1
	return &d, nil
}

// checkRow is SH §11.2: a row result, with a value and a remedy exactly
// where the status carries them.
func checkRow(ref string, r Row, derivation string) error {
	if !slices.Contains(owedBy, r.OwedBy) || !slices.Contains(rowStatuses, r.Status) {
		return fmt.Errorf("deal %s: malformed row result %+v", ref, r)
	}
	if r.unknownMember || (r.has6 && !kinded(derivation)) {
		return fmt.Errorf("deal %s: malformed row result %+v: a member a %s row result does not have", ref, r, derivation)
	}
	if kinded(derivation) {
		if err := checkRow6(ref, r); err != nil {
			return err
		}
	}
	// SH §18.2: every /9 row result states its settlement, null for a row
	// that is not a payment; no earlier row result has the member.
	if r.Settlement.Stated != (derivation == Derivation9) || r.Settlement.bad ||
		r.Settlement.ID != "" && r.Kind != "payment" {
		return fmt.Errorf("deal %s: row settlement %+v", ref, r)
	}
	if (r.Value != "") != slices.Contains(valued, r.Status) || (r.Value != "" && !slices.Contains(rowValues, r.Value)) {
		return fmt.Errorf("deal %s: row value %+v", ref, r)
	}
	var allowed []string
	switch {
	case r.Status == "ruled":
		allowed = remedies
	case slices.Contains(unmetStatuses, r.Status) && r.Value == "not_met":
		allowed = unruledRemedies
	}
	if (r.Remedy != "") != (allowed != nil) || (r.Remedy != "" && !slices.Contains(allowed, r.Remedy)) {
		return fmt.Errorf("deal %s: row remedy %+v", ref, r)
	}
	return nil
}

func checkEntry(d Deal, derivation string) error {
	if d.Deal == "" {
		return errors.New("deal entry without a deal reference")
	}
	if _, err := parseTime(d.AgreedAt); err != nil {
		return err
	}
	if d.CounterpartyClass != nil && !slices.Contains(CounterpartyClasses, *d.CounterpartyClass) {
		return fmt.Errorf("unknown counterparty_class: %q", *d.CounterpartyClass)
	}
	v3 := shelf(derivation)
	checks := []struct {
		member, value string
		values        []string
	}{{"role", d.Role, roles}, {"happened", d.Happened, happened}}
	if !v3 {
		checks = append(checks, struct {
			member, value string
			values        []string
		}{"outcome", d.Outcome, outcomes})
	}
	for _, c := range checks {
		if !slices.Contains(c.values, c.value) {
			return fmt.Errorf("deal %s: %s %q", d.Deal, c.member, c.value)
		}
	}
	if v3 {
		if d.v3Err != nil {
			return d.v3Err
		}
		if d.Outcome != "" || d.hasOutcome {
			return fmt.Errorf("deal %s: a %s entry carries no outcome", d.Deal, derivation)
		}
		if d.LeftOut != nil && derivation != Derivation3 {
			// SH §12, §14: /4 and /5 leave no deal out.
			return fmt.Errorf("deal %s: a %s entry carries no left_out", d.Deal, derivation)
		}
		if d.members != nil && !subset(d.members, entryMembers[derivation]) {
			return fmt.Errorf("deal %s: a member a %s entry does not have", d.Deal, derivation)
		}
		if d.NoWitnessTime && derivation == Derivation3 {
			return fmt.Errorf("deal %s: a %s entry carries no no_witness_time", d.Deal, derivation)
		}
		if d.LeftOut != nil && !slices.Contains(leftOut, *d.LeftOut) {
			return fmt.Errorf("deal %s: left_out %q", d.Deal, *d.LeftOut)
		}
		if len(d.Rows) == 0 {
			return fmt.Errorf("deal %s: rows is not a non-empty array", d.Deal)
		}
		for _, r := range d.Rows {
			if err := checkRow(d.Deal, r, derivation); err != nil {
				return err
			}
		}
	}
	switch {
	case d.Unpriced && derivation == Derivation:
		// SH §3: a /1 entry cannot be filled without the amount.
		return fmt.Errorf("deal %s: no amount, which %s does not count", d.Deal, Derivation)
	case d.Unpriced:
	case !currencyForm.MatchString(d.Amount.AssetCode):
		return fmt.Errorf("deal %s: amount without an SR assetCode", d.Deal)
	default:
		if _, err := decade(d.Amount); err != nil {
			return err
		}
	}
	if d.Disputes == nil {
		return fmt.Errorf("deal %s: disputes is not an array", d.Deal)
	}
	for _, x := range d.Disputes {
		if !slices.Contains(sides, x.Side) || !slices.Contains(disputeOutcomes, x.Outcome) ||
			!slices.Contains(forums, x.Forum) {
			return fmt.Errorf("deal %s: malformed dispute %+v", d.Deal, x)
		}
		if kinded(derivation) && (x.rowKindBad || !slices.Contains(rowKinds, x.RowKind)) {
			return fmt.Errorf("deal %s: dispute row_kind %q", d.Deal, x.RowKind)
		}
		if finalitied(derivation) {
			// SH §16.1: a ruling's finality, none for an open or withdrawn dispute.
			if x.finalityBad || !slices.Contains(finalities, x.Finality) ||
				(x.Finality == "none") != (x.Outcome == "open" || x.Outcome == "withdrawn") {
				return fmt.Errorf("deal %s: dispute finality %q for outcome %q", d.Deal, x.Finality, x.Outcome)
			}
		}
		// SH §17.1: every /8 dispute states its answer, withdrawn exactly for a
		// dispute withdrawn within its window, and a withdrawn dispute never
		// waits for one.
		if sellerTallied(derivation) && (x.answerBad || !slices.Contains(answers, x.Answer) ||
			x.Answer == "withdrawn" && x.Outcome != "withdrawn" ||
			x.Answer == "waiting" && x.Outcome == "withdrawn") {
			return fmt.Errorf("deal %s: dispute answer %q for outcome %q", d.Deal, x.Answer, x.Outcome)
		}
	}
	if sellerTallied(derivation) {
		// SH §17.2: the forum classes the agreement names, sorted, each once.
		if d.forumsErr != nil {
			return d.forumsErr
		}
		if d.Forums == nil {
			return fmt.Errorf("deal %s: forums is not an array", d.Deal)
		}
		for i, f := range *d.Forums {
			if !slices.Contains(forums, f) {
				return fmt.Errorf("deal %s: forums names %q, not a forum class", d.Deal, f)
			}
			if i > 0 && (*d.Forums)[i-1] >= f {
				return fmt.Errorf("deal %s: forums is not sorted with each class once", d.Deal)
			}
		}
	}
	if kinded(derivation) {
		if d.returnsErr != nil {
			return d.returnsErr
		}
		if d.Returns == nil {
			return fmt.Errorf("deal %s: returns is not an array", d.Deal)
		}
		for _, x := range *d.Returns {
			if !slices.Contains(returnSides, x.RecordedBy) || !slices.Contains(returnConditions, x.Condition) {
				return fmt.Errorf("deal %s: malformed return result %+v", d.Deal, x)
			}
			// SH §15.2: a return one side recorded alone states one condition.
			if x.Condition == "differs" && x.RecordedBy != "both" {
				return fmt.Errorf("deal %s: a return recorded by one side cannot differ", d.Deal)
			}
			if x.At != nil {
				if _, err := parseTime(*x.At); err != nil {
					return fmt.Errorf("deal %s: return at: %w", d.Deal, err)
				}
			}
		}
	}
	return nil
}

// entryMembers are the members a deal entry may carry under each shelf token
// (SH §11.2; /4 and /5 have no_witness_time in place of left_out, §12, §14;
// /6 adds returns, §15.2), as the Python reference's ENTRY_MEMBERS. /1 and /2
// entries are read as SH §5.2 says.
var entryMembers = func() map[string][]string {
	base := []string{"deal", "agreed_at", "counterparty_class", "role", "amount", "rows", "happened", "disputes"}
	return map[string][]string{
		Derivation3: append(slices.Clone(base), "left_out"),
		Derivation4: append(slices.Clone(base), "no_witness_time"),
		Derivation5: append(slices.Clone(base), "no_witness_time"),
		Derivation6: append(slices.Clone(base), "no_witness_time", "returns"),
		Derivation7: append(slices.Clone(base), "no_witness_time", "returns"),
		Derivation8: append(slices.Clone(base), "no_witness_time", "returns", "forums"),
		Derivation9: append(slices.Clone(base), "no_witness_time", "returns", "forums"),
	}
}()

// rowMembers6 are a /6 row result's members (SH §11.2, §15.2); before /6
// a row result has neither kind nor stated_by.
var rowMembers6 = []string{"owed_by", "status", "value", "remedy", "local", "kind", "stated_by", "settlement"}

// memberNames are the member names of a JSON object.
func memberNames(data []byte) ([]string, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(raw))
	for k := range raw {
		names = append(names, k)
	}
	slices.Sort(names) // a decoded Deal or Row compares equal whatever the map order
	return names, nil
}

// exactOnly is the object without any member whose name differs from one of
// known only in case: encoding/json would read it as that member, and the Rust
// and Python readers read it as a member they do not know.
func exactOnly(data []byte, known ...string) ([]byte, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	found := false
	for name := range raw {
		if !slices.Contains(known, name) && slices.ContainsFunc(known, func(k string) bool { return strings.EqualFold(k, name) }) {
			delete(raw, name)
			found = true
		}
	}
	if !found {
		return data, nil
	}
	return json.Marshal(raw)
}

// exactAmount is a deal entry with exactOnly applied to its amount; an amount
// that is not an object is left for the decoder to refuse.
func exactAmount(data []byte) ([]byte, error) {
	var deal map[string]json.RawMessage
	if err := json.Unmarshal(data, &deal); err != nil {
		return nil, err
	}
	amount, err := exactOnly(deal["amount"], amountMembers...)
	if err != nil || bytes.Equal(amount, deal["amount"]) {
		return data, nil
	}
	deal["amount"] = amount
	return json.Marshal(deal)
}

var (
	dealMembers = []string{"deal", "agreed_at", "counterparty_class", "left_out", "no_witness_time", "role", "amount",
		"outcome", "rows", "happened", "disputes", "returns", "forums"}
	disputeMembers = []string{"side", "outcome", "forum", "row_kind", "finality", "answer"}
	amountMembers  = []string{"value", "assetCode", "assetScale"}
)

func subset(names, allowed []string) bool {
	for _, n := range names {
		if !slices.Contains(allowed, n) {
			return false
		}
	}
	return true
}

// statedByStatus are the sides a /6 row result's stated_by may name for the
// statuses SH §15.2 fixes; the others rest on whichever statements EBL's rule
// read.
var statedByStatus = map[string][]string{
	"not_due": {"none"}, "no_statement": {"none"},
	"waiting": {"holder", "counterparty"}, "uncontested": {"holder", "counterparty"},
	"agreed_so_far": {"both"}, "agreed": {"both"},
}

// checkRow6 is SH §15.2: a /6 row result's kind and stated_by.
func checkRow6(ref string, r Row) error {
	if !slices.Contains(rowKinds, r.Kind) || !slices.Contains(statedBy, r.StatedBy) {
		return fmt.Errorf("deal %s: row kind or stated_by %+v", ref, r)
	}
	if want, ok := statedByStatus[r.Status]; ok && !slices.Contains(want, r.StatedBy) {
		return fmt.Errorf("deal %s: row stated_by %q with status %q", ref, r.StatedBy, r.Status)
	}
	return nil
}

// delivery is SH §15.3's class of a delivery row the holder owed as a seller.
func delivery(r Row) string {
	switch {
	case r.Value == "met" && (r.Status == "agreed" || r.Status == "agreed_so_far"):
		return "confirmed_by_buyer"
	case r.Value == "met" && (r.Status == "waiting" || r.Status == "uncontested") && r.StatedBy == "holder":
		return "seller_only"
	}
	return "other"
}

// countReturns is SH §15.3 "returns": the return results of a bought deal
// whose own time is in the window, whatever the deal's agreed_at; a return
// with no time is in the window (SH §11.1).
func countReturns(t map[string]int, returns []Return, w Window, anchor time.Time) {
	for _, x := range returns {
		if x.At != nil {
			at, _ := parseTime(*x.At)
			if !inWindow(at, w, anchor) {
				continue
			}
		}
		t["of"]++
		switch x.RecordedBy {
		case "both":
			t["both"]++
			switch x.Condition {
			case "used":
				t["used_both"]++
			case "differs":
				t["condition_differs"]++
			}
		case "buyer":
			t["buyer_only"]++
		case "seller":
			t["seller_only"]++
		}
	}
}

// Outcome is SH §11.3 and §11.4: a counted standard_history/3, /4 or /5 deal's
// outcome, the first rule that applies, and for a did_not_hold deal whether
// the holder did not honour a ruling ("not_honoured") or remedied its unmet
// rows ("remedied"); empty otherwise. The rows must be well-formed (SH §11.2).
// Only rows the holder owed can make a deal did_not_hold; the counterparty's
// unmet rows are read as met.
func Outcome(rows []Row) (outcome, detail string) {
	var own []Row
	for _, r := range rows {
		if r.OwedBy == "holder" {
			own = append(own, r)
		}
	}
	for _, r := range own {
		if r.Status == "ruled" && r.Remedy == "not_honoured" {
			return "did_not_hold", "not_honoured"
		}
	}
	unmet, final := false, false
	remedied := true
	for _, r := range own {
		if (r.Status == "ruled" || slices.Contains(unmetStatuses, r.Status)) && r.Value == "not_met" {
			unmet = true
			final = final || r.Status != "agreed_so_far"
			// Remedied when every unmet row has its remedy made, by a
			// ruling or without one.
			remedied = remedied && r.Remedy == "made"
		}
	}
	failed := ""
	if remedied {
		failed = "remedied"
	}
	// A final unmet row comes before the rows still open, so a dispute
	// cannot hide it.
	if final {
		return "did_not_hold", failed
	}
	for _, r := range rows {
		switch {
		case slices.Contains([]string{"in_disagreement", "in_dispute", "no_statement"}, r.Status),
			r.Status == "waiting" && r.Value == "not_met":
			return "undecided", ""
		}
	}
	if unmet {
		return "did_not_hold", failed
	}
	// A row not reached comes after did_not_hold, so it cannot hide an
	// unmet row.
	for _, r := range rows {
		if slices.Contains([]string{"not_reached", "not_due", "waiting", "agreed_so_far"}, r.Status) {
			return "undecided", ""
		}
	}
	return "held", ""
}

func zero(parts []string) map[string]int {
	t := map[string]int{"of": 0}
	for _, p := range parts {
		t[p] = 0
	}
	return t
}

type disputeTally struct {
	Of        int            `json:"of"`
	ByOutcome map[string]int `json:"by_outcome"`
	ByForum   map[string]int `json:"by_forum"`
}

// counts are the tallies SH §5 derives from the deal entries, keyed by card
// member, for the token's card.
func counts(deals []Deal, w Window, anchor time.Time, derivation string) (map[string]any, error) {
	t := map[string]map[string]int{}
	for _, x := range talliesOf(derivation) {
		t[x.name] = zero(x.parts)
	}
	if derivation != Derivation {
		t["unpriced"] = zero(outcomes)
	}
	// A zero amount's band has no decade (null), and sorts first.
	type key struct {
		currency  string
		hasDecade bool
		decade    int
	}
	bands := map[key]map[string]any{}
	disputes := map[string]*disputeTally{}
	for _, s := range sides {
		disputes[s] = &disputeTally{ByOutcome: zero(disputeOutcomesOf(derivation)), ByForum: zero(forums)}
	}
	for _, d := range deals {
		if err := checkEntry(d, derivation); err != nil {
			return nil, err
		}
		if kinded(derivation) && d.Role == "bought" {
			// SH §15.3: a return counts by its own time, so a deal agreed
			// before the window is read for its returns too.
			countReturns(t["returns"], *d.Returns, w, anchor)
		}
		agreed, _ := parseTime(d.AgreedAt)
		if !inWindow(agreed, w, anchor) {
			continue
		}
		t["in_window"]["of"]++
		// SH §11.2: under /3 a deal left out is not counted either; /4 leaves
		// none out (SH §12), and /5 counts shop purchases too (SH §14).
		shop := d.CounterpartyClass != nil && *d.CounterpartyClass == notCounted
		if shop && !countsAll(derivation) || derivation == Derivation3 && d.LeftOut != nil {
			t["in_window"]["not_counted"]++
			if derivation == Derivation3 {
				// SH §11.6: the first reason that applies.
				reason := "no_witness_time"
				if shop {
					reason = "shop_preauth"
				}
				t["not_counted"]["of"]++
				t["not_counted"][reason]++
			}
			continue
		}
		t["in_window"]["counted"]++
		t["class_missing"]["of"]++
		if d.CounterpartyClass == nil {
			t["class_missing"]["count"]++
		}
		if countsAll(derivation) {
			t["shop_preauth"]["of"]++
			t["shop_preauth"]["count"] += btoi(shop)
		}
		if kinded(derivation) {
			for _, r := range d.Rows {
				t["kind_not_stated"]["of"]++
				t["kind_not_stated"]["count"] += btoi(r.Kind == "not_stated")
				if d.Role == "provided" && r.OwedBy == "holder" && r.Kind == "delivery" {
					t["deliveries"]["of"]++
					t["deliveries"][delivery(r)]++
				}
			}
			for _, x := range d.Disputes {
				if x.Side == "raised" && x.RowKind == "condition" {
					t["condition_claims"]["of"]++
					// SH §16.3: a loss still provisional is not yet a loss.
					t["condition_claims"]["lost"] += btoi(x.Outcome == "against" && (!finalitied(derivation) || x.Finality == "final"))
				}
			}
		}
		if sellerTallied(derivation) && d.Role == "provided" {
			// SH §17.3: the seller tallies, over the deals the holder provided.
			t["agreed_forums"]["of"]++
			if len(*d.Forums) == 0 {
				t["agreed_forums"]["none"]++
			}
			for _, f := range *d.Forums {
				t["agreed_forums"][f]++
			}
			for _, x := range d.Disputes {
				if x.Side == "received" {
					t["unanswered"]["of"]++
					switch x.Answer {
					case "unanswered":
						t["unanswered"]["count"]++
					case "waiting":
						t["unanswered"]["waiting"]++
					}
				}
			}
		}
		outcome := d.Outcome
		if shelf(derivation) {
			var detail string
			outcome, detail = Outcome(d.Rows)
			if outcome == "did_not_hold" {
				for _, name := range []string{"remedied", "not_honoured"} {
					t[name]["of"]++
					if detail == name {
						t[name]["count"]++
					}
				}
			}
			t["local_times"]["of"]++
			// SH §12: under /4 and /5 a deal with no witnessed time is in local_times
			// whatever its rows say.
			if slices.ContainsFunc(d.Rows, func(r Row) bool { return r.Local }) || d.NoWitnessTime {
				t["local_times"]["count"]++
			}
		}
		for _, x := range []struct{ name, value string }{
			{"outcomes", outcome}, {"roles", d.Role}, {"happened", d.Happened},
		} {
			t[x.name]["of"]++
			t[x.name][x.value]++
		}
		countDisputes(disputes, d.Disputes, derivation)
		if d.Unpriced {
			// SH §5.3: an unpriced deal (/2 only) is in `unpriced` and in no band.
			t["unpriced"]["of"]++
			t["unpriced"][outcome]++
			continue
		}
		dec, _ := decade(d.Amount)
		k := key{currency: d.Amount.AssetCode}
		var decadeValue any
		if dec != nil {
			k.hasDecade, k.decade, decadeValue = true, *dec, *dec
		}
		b, ok := bands[k]
		if !ok {
			b = map[string]any{"currency": k.currency, "decade": decadeValue}
			for p, v := range zero(outcomes) {
				b[p] = v
			}
			bands[k] = b
		}
		b["of"] = b["of"].(int) + 1
		b[outcome] = b[outcome].(int) + 1
	}
	keys := make([]key, 0, len(bands))
	for k := range bands {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].currency != keys[j].currency {
			return keys[i].currency < keys[j].currency
		}
		if keys[i].hasDecade != keys[j].hasDecade {
			return !keys[i].hasDecade
		}
		return keys[i].decade < keys[j].decade
	})
	if derivation == Derivation9 {
		t["outside_payment"] = outsidePayment(deals, w, anchor)
	}
	out := map[string]any{}
	for name, v := range t {
		out[name] = v
	}
	list := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		list = append(list, bands[k])
	}
	out["bands"] = list
	out["disputes"] = map[string]*disputeTally{"raised": disputes["raised"], "received": disputes["received"]}
	return out, nil
}

// outsidePayment is SH §18.2 and §18.3: one settlement supports one payment
// row, that of the deal agreed earliest (then the lowest deal reference), over
// every entry held; the tally is over the counted deals with a payment row.
func outsidePayment(deals []Deal, w Window, anchor time.Time) map[string]int {
	// A row is its entry's position and its own, so an entry given twice never holds a settlement twice.
	type row struct{ entry, i int }
	order := make([]int, len(deals))
	for n := range order {
		order[n] = n
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Or(cmp.Compare(deals[a].AgreedAt, deals[b].AgreedAt), cmp.Compare(deals[a].Deal, deals[b].Deal))
	})
	holds := map[string]row{}
	for _, n := range order {
		for i, r := range deals[n].Rows {
			if _, taken := holds[r.Settlement.ID]; r.Kind == "payment" && r.Settlement.ID != "" && !taken {
				holds[r.Settlement.ID] = row{n, i}
			}
		}
	}
	t := zero(outsidePaymentParts)
	for n, d := range deals {
		if at, _ := parseTime(d.AgreedAt); !inWindow(at, w, anchor) {
			continue
		}
		paid, settled := false, true
		for i, r := range d.Rows {
			if r.Kind != "payment" {
				continue
			}
			paid = true
			settled = settled && r.Settlement.ID != "" && holds[r.Settlement.ID] == row{n, i}
		}
		if paid {
			t["of"]++
			if settled {
				t["settled_outside"]++
			} else {
				t["no_outside_record"]++
			}
		}
	}
	return t
}

// Challenge is a challenge made to a ruling (SH §16.1): its time and the time
// of its decision (nil for none; an empty text is not a time).
type Challenge struct {
	At        string  `json:"at"`
	DecidedAt *string `json:"decided_at"`
}

// Ruling is what SH §16.1 reads of a ruling to give its finality as of a card's
// time: whether it is marked final, its challenge_by (nil for none) and the
// challenges made to it. A challenge or decision made after the card's time
// does not yet exist.
type Ruling struct {
	Final       bool        `json:"final"`
	ChallengeBy *string     `json:"challenge_by"`
	Challenges  []Challenge `json:"challenges"`
}

// Finality is SH §16.1: "provisional" or "final" for a ruling as of t. Every
// time is read, so a malformed one is an error whatever the ruling's mark.
func Finality(r Ruling, t time.Time) (string, error) {
	var by time.Time
	if r.ChallengeBy != nil {
		v, err := parseTime(*r.ChallengeBy)
		if err != nil {
			return "", err
		}
		by = v
	}
	open := false
	for _, c := range r.Challenges {
		made, err := parseTime(c.At)
		if err != nil {
			return "", err
		}
		decided := false
		if c.DecidedAt != nil {
			d, err := parseTime(*c.DecidedAt)
			if err != nil {
				return "", err
			}
			decided = !d.After(t)
		}
		// A challenge made in time and not decided as of t keeps the ruling provisional.
		if r.ChallengeBy != nil && !made.After(by) && !made.After(t) && !decided {
			open = true
		}
	}
	switch {
	case !r.Final:
		return "provisional", nil
	case r.ChallengeBy == nil:
		return "final", nil
	case !t.After(by), open:
		return "provisional", nil
	}
	return "final", nil
}

// disputeOutcomesOf are the parts of by_outcome the token's card has.
func disputeOutcomesOf(derivation string) []string {
	if finalitied(derivation) {
		return disputeOutcomes7
	}
	return disputeOutcomes
}

func countDisputes(tallies map[string]*disputeTally, disputes []Dispute, derivation string) {
	for _, x := range disputes {
		dt := tallies[x.Side]
		dt.Of++
		dt.ByOutcome["of"]++
		if finalitied(derivation) && x.Finality != "none" {
			dt.ByOutcome[x.Outcome+"_"+x.Finality]++
		} else {
			dt.ByOutcome[x.Outcome]++
		}
		dt.ByForum["of"]++
		dt.ByForum[x.Forum]++
	}
}

// Derive is DeriveAs for standard_history/1.
func Derive(holderKind, controllerClass string, asOf AsOf, policy Policy, deals []Deal) ([]byte, error) {
	return DeriveAs(Derivation, holderKind, controllerClass, asOf, policy, deals)
}

// Option is what a card or a check takes besides the material every token
// takes.
type Option func(*options)

type options struct {
	business bool
	reports  []string
}

// DeclaredBusiness derives a standard_history/9 card as a business holder's
// (SH §18.3): the holder's own declaration, for a node holder.
func DeclaredBusiness() Option { return func(o *options) { o.business = true } }

// SettlementReports names the settlements whose check reports were handed
// over with the deal entries (SH §18.3); CheckAs recomputes a business
// holder's card only when every settlement an entry names is among them.
func SettlementReports(ids ...string) Option {
	return func(o *options) { o.reports = append(o.reports, ids...) }
}

func optionsOf(opts []Option) options {
	var o options
	for _, f := range opts {
		f(&o)
	}
	return o
}

// DeriveAs returns the card of the token derivation that SH §4 states for
// these inputs, as JCS-ready JSON octets (members in any order; callers
// canonicalize). An Unpriced deal is an error under standard_history/1.
func DeriveAs(derivation, holderKind, controllerClass string, asOf AsOf, policy Policy, deals []Deal, opts ...Option) ([]byte, error) {
	if err := checkToken(derivation); err != nil {
		return nil, err
	}
	if _, err := parseTime(asOf.FirstCheckpointTime); err != nil {
		return nil, err
	}
	anchor, err := parseTime(asOf.AnchorTime)
	if err != nil {
		return nil, err
	}
	if !policy.Window.All && (policy.Window.Months < 1 || policy.Window.Months > maxCount) {
		return nil, fmt.Errorf("not a policy window: %+v", policy.Window)
	}
	card, err := counts(deals, policy.Window, anchor, derivation)
	if err != nil {
		return nil, err
	}
	if shelf(derivation) {
		if _, err := parseTime(asOf.CoverageStartTime); err != nil {
			return nil, err
		}
		if asOf.CoverageStartTime < asOf.FirstCheckpointTime || asOf.CoverageStartTime > asOf.AnchorTime {
			return nil, errors.New("the coverage start is not between the first checkpoint and the anchor")
		}
		card["coverage_start"] = asOf.CoverageStartTime[:7]
	}
	if derivation == Derivation9 {
		card["counts_label"] = countsLabel
		if optionsOf(opts).business {
			if holderKind != "node" {
				return nil, errors.New("only a node holder declares itself a business (SH §18.3)")
			}
			card["holder_business"] = holderBusiness
		} else {
			delete(card, "outside_payment")
		}
	} else if optionsOf(opts).business {
		return nil, fmt.Errorf("a %s card declares no business", derivation)
	}
	card["derivation"] = derivation
	card["holder_kind"] = holderKind
	card["controller_class"] = controllerClass
	card["anchor"] = asOf.Anchor
	card["since"] = asOf.FirstCheckpointTime[:7]
	card["window"] = policy.Window
	card["policy"] = policy.Digest
	return json.Marshal(card)
}

// decode parses JSON keeping numbers as json.Number, so that counts_integral
// sees every number.
func decode(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("trailing data after the JSON value")
	}
	if canonical.TooDeep(v) {
		return nil, fmt.Errorf("JSON nested more than %d levels deep", canonical.MaxNestingDepth)
	}
	return v, nil
}

func isNumber(v any) bool {
	_, ok := v.(json.Number)
	return ok
}

// num is a number's value. A number out of float64's range is +Inf, which no
// check accepts.
func num(v any) float64 {
	f, err := strconv.ParseFloat(string(v.(json.Number)), 64)
	if err != nil {
		return math.Inf(1)
	}
	return f
}

func windowOf(v any) (Window, bool) {
	m, ok := v.(map[string]any)
	if !ok || len(m) != 1 {
		return Window{}, false
	}
	if all, ok := m["all"]; ok {
		return Window{All: true}, all == true
	}
	months, ok := m["months"]
	if !ok || !isNumber(months) || num(months) < 1 {
		return Window{}, false
	}
	f := num(months)
	if f != math.Trunc(f) || f > maxCount {
		// A window the card states is still compared by value (SH §6): a
		// non-integral month count is counts_integral's FAIL.
		return Window{Months: -1}, true
	}
	return Window{Months: int(f)}, true
}

func keysExactly(m map[string]any, want []string) bool {
	if len(m) != len(want) {
		return false
	}
	for _, k := range want {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}

// tallyForm is SH §6 card_form for one tally: exactly its parts, each a
// number, and optionally `of`.
func tallyForm(v any, parts []string) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	for _, p := range parts {
		if _, ok := m[p]; !ok {
			return false
		}
	}
	for k, x := range m {
		if k != "of" && !slices.Contains(parts, k) {
			return false
		}
		if !isNumber(x) {
			return false
		}
	}
	return true
}

func str(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func cardForm(v any, derivation string) bool {
	card, ok := v.(map[string]any)
	if !ok {
		return false
	}
	want := members[derivation]
	business := derivation == Derivation9 && (has(card, "holder_business") || has(card, "outside_payment"))
	if business {
		want = append(slices.Clone(want), businessMembers...)
	}
	if !keysExactly(card, want) {
		return false
	}
	if derivation == Derivation9 && card["counts_label"] != countsLabel {
		return false
	}
	if business && (card["holder_business"] != holderBusiness || card["holder_kind"] != "node" ||
		!tallyForm(card["outside_payment"], outsidePaymentParts)) {
		return false
	}
	if card["derivation"] != derivation {
		return false
	}
	kind, ok := str(card["holder_kind"])
	if !ok || !slices.Contains(holderKinds, kind) {
		return false
	}
	if card["controller_class"] != controllerClasses[kind] {
		return false
	}
	for _, member := range []string{"anchor", "policy"} {
		if s, ok := str(card[member]); !ok || !hex64.MatchString(s) {
			return false
		}
	}
	if s, ok := str(card["since"]); !ok || !month.MatchString(s) {
		return false
	}
	if _, ok := windowOf(card["window"]); !ok {
		return false
	}
	for _, t := range talliesOf(derivation) {
		if !tallyForm(card[t.name], t.parts) {
			return false
		}
	}
	if derivation != Derivation && !tallyForm(card["unpriced"], outcomes) {
		return false
	}
	if shelf(derivation) {
		start, ok := str(card["coverage_start"])
		if !ok || !month.MatchString(start) || start < card["since"].(string) {
			return false
		}
	}
	bands, ok := card["bands"].([]any)
	if !ok {
		return false
	}
	var prevCurrency string
	var prevHas bool
	var prevDecade float64
	for i, b := range bands {
		m, ok := b.(map[string]any)
		if !ok {
			return false
		}
		currency, ok := str(m["currency"])
		if !ok || !currencyForm.MatchString(currency) {
			return false
		}
		rawDecade, present := m["decade"]
		if !present || (rawDecade != nil && !isNumber(rawDecade)) {
			return false
		}
		rest := map[string]any{}
		for k, x := range m {
			if k != "currency" && k != "decade" {
				rest[k] = x
			}
		}
		if !tallyForm(rest, outcomes) {
			return false
		}
		has, d := rawDecade != nil, 0.0
		if has {
			d = num(rawDecade)
		}
		if i > 0 && (currency < prevCurrency || (currency == prevCurrency &&
			(prevHas && !has || prevHas == has && d <= prevDecade))) {
			return false
		}
		prevCurrency, prevHas, prevDecade = currency, has, d
	}
	disputes, ok := card["disputes"].(map[string]any)
	if !ok || !keysExactly(disputes, sides) {
		return false
	}
	for _, x := range disputes {
		d, ok := x.(map[string]any)
		if !ok {
			return false
		}
		_, hasOutcome := d["by_outcome"]
		_, hasForum := d["by_forum"]
		of, hasOf := d["of"]
		if !hasOutcome || !hasForum || len(d) != 2+btoi(hasOf) {
			return false
		}
		if hasOf && !isNumber(of) {
			return false
		}
		if !tallyForm(d["by_outcome"], disputeOutcomesOf(derivation)) || !tallyForm(d["by_forum"], forums) {
			return false
		}
	}
	return true
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func walkNumbers(v any, fn func(any) bool) bool {
	switch x := v.(type) {
	case map[string]any:
		for _, e := range x {
			if !walkNumbers(e, fn) {
				return false
			}
		}
	case []any:
		for _, e := range x {
			if !walkNumbers(e, fn) {
				return false
			}
		}
	case json.Number:
		return fn(x)
	}
	return true
}

func integral(low float64) func(any) bool {
	return func(n any) bool {
		f := num(n)
		return f == math.Trunc(f) && f >= low && f <= maxCount
	}
}

// countsIntegral is SH §6: every number an integer of at most 2^53 - 1 in
// magnitude, and 0 or more except a band's decade. A card travels as JCS,
// which writes 75.0 as 75, so the check is on the value, not on how it was
// written.
func countsIntegral(card any) bool {
	var decades []any
	rest := card
	if m, ok := card.(map[string]any); ok {
		if bands, ok := m["bands"].([]any); ok {
			stripped := make([]any, len(bands))
			for i, b := range bands {
				stripped[i] = b
				if bm, ok := b.(map[string]any); ok {
					if d, ok := bm["decade"]; ok {
						decades = append(decades, d)
						cp := make(map[string]any, len(bm))
						for k, v := range bm {
							if k != "decade" {
								cp[k] = v
							}
						}
						stripped[i] = cp
					}
				}
			}
			cp := make(map[string]any, len(m))
			for k, v := range m {
				cp[k] = v
			}
			cp["bands"] = stripped
			rest = cp
		}
	}
	return walkNumbers(rest, integral(0)) && walkNumbers(decades, integral(-maxCount))
}

func field(m any, k string) float64 {
	return num(m.(map[string]any)[k])
}

func has(m any, k string) bool {
	_, ok := m.(map[string]any)[k]
	return ok
}

func partitions(t any, parts []string) bool {
	if !has(t, "of") {
		return false
	}
	sum := 0.0
	for _, p := range parts {
		sum += field(t, p)
	}
	return sum == field(t, "of")
}

// denominator is SH §4 "Denominators" (under /3 and /4, §11.6; under /5, §14). Run only on a card
// whose form and counts are PASS.
func denominator(v any, derivation string) bool {
	card := v.(map[string]any)
	for _, t := range talliesOf(derivation) {
		x := card[t.name]
		if !has(x, "of") {
			return false
		}
		switch {
		case slices.Contains([]string{"class_missing", "remedied", "not_honoured", "local_times", "shop_preauth",
			"kind_not_stated"}, t.name):
			if field(x, "count") > field(x, "of") {
				return false
			}
		case t.name == "returns":
			// SH §15.3: three parts partition it; used_both and
			// condition_differs are among both.
			if !partitions(x, returnParts[:3]) ||
				field(x, "used_both")+field(x, "condition_differs") > field(x, "both") {
				return false
			}
		case t.name == "condition_claims":
			if field(x, "lost") > field(x, "of") {
				return false
			}
		case t.name == "unanswered":
			// SH §17.3: answered and withdrawn disputes are in neither part.
			if field(x, "count")+field(x, "waiting") > field(x, "of") {
				return false
			}
		case t.name == "agreed_forums":
			// SH §17.3: a deal names no forum or at least one class, and
			// may name several, so the classes do not partition of.
			named := field(x, "of") - field(x, "none")
			if named < 0 {
				return false
			}
			sum := 0.0
			for _, f := range forums {
				if field(x, f) > named {
					return false
				}
				sum += field(x, f)
			}
			if sum < named {
				return false
			}
		case !partitions(x, t.parts):
			return false
		}
	}
	counted := field(card["in_window"], "counted")
	for _, name := range []string{"class_missing", "outcomes", "roles", "happened"} {
		if field(card[name], "of") != counted {
			return false
		}
	}
	if shelf(derivation) && field(card["local_times"], "of") != counted {
		return false
	}
	if derivation == Derivation3 && field(card["not_counted"], "of") != field(card["in_window"], "not_counted") {
		return false
	}
	// SH §14: /5 counts every deal in the window, so none is not counted, and
	// a deal with the class shop_preauth carries a class, so it is never in
	// class_missing.
	if countsAll(derivation) && (field(card["in_window"], "not_counted") != 0 ||
		field(card["shop_preauth"], "of") != counted ||
		field(card["shop_preauth"], "count")+field(card["class_missing"], "count") > counted) {
		return false
	}
	// SH §15.3: a condition claim the holder raised is one of its raised
	// disputes.
	// A raised tally with no "of" fails here rather than in num(nil).
	if kinded(derivation) {
		raised := card["disputes"].(map[string]any)["raised"]
		if !has(raised, "of") || field(card["condition_claims"], "of") > field(raised, "of") {
			return false
		}
		// SH §16.3: a loss counted is a final one the raised disputes hold.
		if finalitied(derivation) && field(card["condition_claims"], "lost") >
			field(raised.(map[string]any)["by_outcome"], "against_final") {
			return false
		}
	}
	if sellerTallied(derivation) {
		// SH §17.3: agreed_forums counts the deals the holder provided, and
		// unanswered some of the disputes it received, none when it provided
		// no deal.
		received := card["disputes"].(map[string]any)["received"]
		provided := field(card["roles"], "provided")
		if !has(received, "of") || field(card["agreed_forums"], "of") != provided ||
			field(card["unanswered"], "of") > field(received, "of") ||
			provided == 0 && field(card["unanswered"], "of") != 0 {
			return false
		}
	}
	// SH §18.3: outside_payment's two parts partition it, among the counted
	// deals.
	if paid, ok := card["outside_payment"]; ok && (!partitions(paid, outsidePaymentParts) ||
		field(paid, "of") > field(card["outcomes"], "of")) {
		return false
	}
	bands := card["bands"].([]any)
	for _, b := range bands {
		if !partitions(b, outcomes) || field(b, "of") < 1 {
			return false
		}
	}
	// SH §4: on a /2 card the bands and `unpriced` together partition the
	// outcomes.
	priced := slices.Clone(bands)
	if u, ok := card["unpriced"]; ok {
		if !partitions(u, outcomes) {
			return false
		}
		priced = append(priced, u)
	}
	for _, o := range append([]string{"of"}, outcomes...) {
		sum := 0.0
		for _, b := range priced {
			sum += field(b, o)
		}
		if sum != field(card["outcomes"], o) {
			return false
		}
	}
	if shelf(derivation) {
		// SH §11.4: a did_not_hold deal is in at most one of the two counts.
		dnh := field(card["outcomes"], "did_not_hold")
		if field(card["remedied"], "of") != dnh || field(card["not_honoured"], "of") != dnh ||
			field(card["remedied"], "count")+field(card["not_honoured"], "count") > dnh {
			return false
		}
	}
	for _, x := range card["disputes"].(map[string]any) {
		if !has(x, "of") {
			return false
		}
		d := x.(map[string]any)
		if !partitions(d["by_outcome"], disputeOutcomesOf(derivation)) || !partitions(d["by_forum"], forums) {
			return false
		}
		if field(d["by_outcome"], "of") != field(d, "of") || field(d["by_forum"], "of") != field(d, "of") {
			return false
		}
	}
	return true
}

func status(ok bool) string {
	if ok {
		return Pass
	}
	return Fail
}

// numbers turns every json.Number in v into its float64 value, so that two
// cards compare by value.
func numbers(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = numbers(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = numbers(e)
		}
		return out
	case json.Number:
		return num(x)
	}
	return v
}

// Check is CheckAs for standard_history/1.
func Check(card []byte, policy *Policy, asOf *AsOf, deals []Deal) (map[string]string, error) {
	return CheckAs(Derivation, card, policy, asOf, deals)
}

// CheckAs reports the six card properties of SH §6 for the card's JSON
// octets, checked under the token derivation, the one the request named.
// policy, asOf and deals are each optional (nil); a property that needs a
// missing one is NOT_CHECKED. deals is every deal entry the stream holds at
// the anchor, passed only when the verifier has shown coverage and no
// payload member the mapping reads is withheld (SH §6 "Handing the
// material"); the counts are recomputed over the card's own
// window, so counts_recompute does not need the policy. It returns an error for a malformed input,
// never for a malformed card: a card that is not JSON at all fails every
// property that reads it.
func CheckAs(derivation string, card []byte, policy *Policy, asOf *AsOf, deals []Deal,
	opts ...Option) (map[string]string, error) {
	if err := checkToken(derivation); err != nil {
		return nil, err
	}
	p := map[string]string{}
	v, err := decode(card)
	parsed := err == nil
	if !parsed {
		v = nil
	}
	p["card_form"] = status(cardForm(v, derivation))
	p["counts_integral"] = status(parsed && countsIntegral(v))
	if p["card_form"] == Pass && p["counts_integral"] == Pass {
		p["denominator"] = status(denominator(v, derivation))
	} else {
		p["denominator"] = NotChecked
	}
	m, _ := v.(map[string]any)
	if policy == nil {
		p["window_from_policy"] = NotChecked
	} else {
		if !policy.Window.All && (policy.Window.Months < 1 || policy.Window.Months > maxCount) {
			return nil, fmt.Errorf("not a policy window: %+v", policy.Window)
		}
		w, ok := windowOf(m["window"])
		p["window_from_policy"] = status(m != nil && ok && w == policy.Window && m["policy"] == policy.Digest)
	}
	if asOf == nil {
		p["as_of"] = NotChecked
	} else {
		if _, err := parseTime(asOf.FirstCheckpointTime); err != nil {
			return nil, err
		}
		ok := m != nil && m["anchor"] == asOf.Anchor && m["since"] == asOf.FirstCheckpointTime[:7]
		if shelf(derivation) {
			if _, err := parseTime(asOf.CoverageStartTime); err != nil {
				return nil, err
			}
			if _, err := parseTime(asOf.AnchorTime); err != nil {
				return nil, err
			}
			// SH §11.1: the anchor is at or after the coverage start.
			ok = ok && m["coverage_start"] == asOf.CoverageStartTime[:7] && asOf.CoverageStartTime <= asOf.AnchorTime
		}
		p["as_of"] = status(ok)
	}
	ready := deals != nil && asOf != nil &&
		p["card_form"] == Pass && p["counts_integral"] == Pass && p["denominator"] == Pass
	if !ready {
		p["counts_recompute"] = NotChecked
		return p, nil
	}
	anchor, err := parseTime(asOf.AnchorTime)
	if err != nil {
		return nil, err
	}
	window, _ := windowOf(m["window"]) // card_form is Pass, so the window is well-formed
	derived, err := counts(deals, window, anchor, derivation)
	if err != nil {
		return nil, err
	}
	octets, err := json.Marshal(derived)
	if err != nil {
		return nil, err
	}
	want, err := decode(octets)
	if err != nil {
		return nil, err
	}
	tallies := want.(map[string]any)
	if _, business := m["holder_business"]; !business {
		delete(tallies, "outside_payment")
	} else if unreported(deals, optionsOf(opts).reports) {
		// SH §18.3: an entry's settlement is the host's reading of a check
		// report; without that report it is not recomputed.
		p["counts_recompute"] = NotChecked
		return p, nil
	}
	same := true
	for k, x := range tallies {
		if !reflect.DeepEqual(numbers(m[k]), numbers(x)) {
			same = false
		}
	}
	p["counts_recompute"] = status(same)
	return p, nil
}

// unreported is whether an entry names a settlement whose check report was not
// handed over.
func unreported(deals []Deal, reports []string) bool {
	return slices.ContainsFunc(deals, func(d Deal) bool {
		return slices.ContainsFunc(d.Rows, func(r Row) bool {
			return r.Settlement.ID != "" && !slices.Contains(reports, r.Settlement.ID)
		})
	})
}

// IsStandard is SH §6: a standard card reports every property as PASS or
// NOT_CHECKED, and its form, counts and denominators PASS.
func IsStandard(p map[string]string) bool {
	for _, k := range Properties {
		if p[k] != Pass && p[k] != NotChecked {
			return false
		}
	}
	return p["card_form"] == Pass && p["counts_integral"] == Pass && p["denominator"] == Pass
}

// SPDX-License-Identifier: Apache-2.0

// Package negotiation decides a seller's answer to a buyer's counter from the
// seller's own negotiation pack (scope.kind negotiation, actionstate#2167): the
// terms each kind of buyer record gets, the bounds the seller never passes, what
// it counters with past a bound, and how it agrees off its listing inside them.
//
// Nothing it returns states a bound: a counter past a bound carries the pack's
// counter_at value for that term, and an ask past a bound with no counter_at is
// declined. A pack carries a random salt, so its definition_digest, which a
// buyer is shown with an automatic agreement, cannot be searched for the bounds.
package negotiation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// CompiledFormat is a compiled negotiation pack's format member.
const CompiledFormat = "negotiation-pack/0"

// terms are the terms a counter may ask to change, each with whether the buyer
// wants it lower; their order is the order they are named in a reason.
var terms = []struct {
	name  string
	lower bool
}{{"price_msat", true}, {"delivery_days", true}, {"warranty_days", false}, {"battery_min_pct", false}, {"return_days", false}}

var (
	cardRows   = []string{"deals", "bought", "disputes_lost", "used_returns"}
	records    = []string{"no_record", "clean_record", "any_dispute_lost"}
	fixedTerms = []string{"adjudicator", "currency", "rail"} // sorted
	packID     = regexp.MustCompile(`^[a-z][a-z0-9_-]*(/[a-z0-9_.-]+)*$`)
	version    = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	saltHex    = regexp.MustCompile(`^[0-9a-f]{32,128}$`)
	name       = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	product    = regexp.MustCompile(`^[a-z0-9-]+$`)
)

// maxInt is the largest whole number every JSON reader keeps.
const maxInt = 1<<53 - 1

type perBuyer struct {
	ReturnDays       *int64 `json:"return_days"`
	RestockingFeePct *int64 `json:"restocking_fee_pct,omitempty"`
}

type autoAgree struct {
	BoughtMin       *int64 `json:"bought_min"`
	DisputesLostMax *int64 `json:"disputes_lost_max"`
}

type usedReturns struct {
	Min        *int64 `json:"min"`
	Months     *int64 `json:"months"`
	ReturnDays *int64 `json:"return_days"`
}

type file struct {
	Format           string                      `json:"format"`
	PackID           string                      `json:"pack_id"`
	PackVersion      string                      `json:"pack_version"`
	Source           string                      `json:"source,omitempty"`
	Salt             string                      `json:"salt"`
	Seller           string                      `json:"seller"`
	CardRows         []string                    `json:"reads_from_buyer_card"`
	PerBuyer         map[string]perBuyer         `json:"per_buyer"`
	Bounds           map[string]map[string]int64 `json:"bounds"`
	CounterAt        map[string]map[string]int64 `json:"counter_at,omitempty"`
	MaxRounds        int64                       `json:"max_rounds"`
	AutoAgree        *autoAgree                  `json:"auto_agree,omitempty"`
	ConfirmWithOwner string                      `json:"confirm_with_owner"`
	BeyondBounds     string                      `json:"beyond_bounds"`
	NeverChanges     []string                    `json:"never_changes"`
	UsedReturnsRule  *usedReturns                `json:"used_returns_rule,omitempty"`
}

// Pack is a loaded negotiation pack. Digest is the SHA-256 of its bytes.
type Pack struct {
	ID, Version, Digest string
	f                   file
}

// Load reads a compiled pack, refusing anything it could not hold to as
// written.
func Load(src []byte) (*Pack, error) {
	v, err := canon.FromJSON(src)
	if err != nil {
		return nil, fmt.Errorf("negotiation pack: %w", err)
	}
	if jcs, err := canon.JCS(v); err != nil || jcs != string(src) {
		return nil, errors.New("negotiation pack: the bytes are not the JCS encoding of their own parse")
	}
	var f file
	if err := strict(src, &f); err != nil {
		return nil, fmt.Errorf("negotiation pack: %w", err)
	}
	if err := errors.Join(f.check()...); err != nil {
		return nil, fmt.Errorf("negotiation pack: %w", err)
	}
	sum := sha256.Sum256(src)
	return &Pack{ID: f.PackID, Version: f.PackVersion, Digest: hex.EncodeToString(sum[:]), f: f}, nil
}

// strict decodes one JSON object into v: no null, no member v does not name,
// and each named one spelled exactly.
func strict(src []byte, v any) error {
	var doc any
	d := json.NewDecoder(bytes.NewReader(src))
	d.UseNumber()
	if err := d.Decode(&doc); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("more than one JSON value")
	}
	if hasNull(doc) {
		return errors.New("null is not a value here")
	}
	d = json.NewDecoder(bytes.NewReader(src))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	// encoding/json matches a member name by any case: writing v back and
	// comparing member names refuses a spelling it folded.
	back, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var again any
	if err := json.Unmarshal(back, &again); err != nil {
		return err
	}
	return sameNames(doc, again)
}

func hasNull(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case []any:
		return slices.ContainsFunc(x, hasNull)
	case map[string]any:
		for _, e := range x {
			if hasNull(e) {
				return true
			}
		}
	}
	return false
}

// sameNames refuses a member of doc that back, what was read from doc, does not
// hold under the same name. A member back omits because it is empty is one too:
// an empty value says nothing a missing member does not.
func sameNames(doc, back any) error {
	switch x := doc.(type) {
	case map[string]any:
		y, _ := back.(map[string]any)
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if _, ok := y[k]; !ok {
				return fmt.Errorf("%q is not a member here, or is empty", k)
			}
			if err := sameNames(x[k], y[k]); err != nil {
				return err
			}
		}
	case []any:
		y, _ := back.([]any)
		for i := range min(len(x), len(y)) {
			if err := sameNames(x[i], y[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

func wants(term string) (lower, ok bool) {
	for _, t := range terms {
		if t.name == term {
			return t.lower, true
		}
	}
	return false, false
}

// within says value does not pass bound.
func within(term string, value, bound int64) bool {
	if lower, _ := wants(term); lower {
		return value >= bound
	}
	return value <= bound
}

// better is the one of a and b that favours the buyer.
func better(term string, a, b int64) int64 {
	if lower, _ := wants(term); lower {
		return min(a, b)
	}
	return max(a, b)
}

func whole(v *int64, low int64) bool { return v != nil && *v >= low && *v <= maxInt }

func (f *file) check() []error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if f.Format != CompiledFormat {
		bad("format must be %s", CompiledFormat)
	}
	if !packID.MatchString(f.PackID) {
		bad("pack_id %q is not a pack id", f.PackID)
	}
	if !version.MatchString(f.PackVersion) {
		bad("pack_version must be three dotted numbers")
	}
	if !saltHex.MatchString(f.Salt) {
		bad("salt must be 32 to 128 lower-case hex characters, drawn at random for this pack")
	}
	if !name.MatchString(f.Seller) {
		bad("seller must be a name (a-z, 0-9, -)")
	}
	reads := map[string]bool{}
	for _, r := range f.CardRows {
		if !slices.Contains(cardRows, r) || reads[r] {
			bad("reads_from_buyer_card lists some of %s, each once", strings.Join(cardRows, ", "))
			break
		}
		reads[r] = true
	}
	if len(f.CardRows) == 0 {
		bad("reads_from_buyer_card is empty")
	}
	if len(f.PerBuyer) != len(records) {
		bad("per_buyer must be exactly %s", strings.Join(records, ", "))
	}
	for _, kind := range records {
		p, ok := f.PerBuyer[kind]
		if !ok || !whole(p.ReturnDays, 0) || (p.RestockingFeePct != nil && !whole(p.RestockingFeePct, 0)) {
			bad("per_buyer.%s needs return_days, and may name restocking_fee_pct, each a whole number", kind)
		}
	}
	if len(f.Bounds) == 0 {
		bad("bounds names at least one product")
	}
	for _, p := range slices.Sorted(maps.Keys(f.Bounds)) {
		if !product.MatchString(p) {
			bad("bounds: %q is not a product id", p)
		}
		if len(f.Bounds[p]) == 0 {
			bad("bounds.%s bounds no term", p)
		}
		for _, k := range slices.Sorted(maps.Keys(f.Bounds[p])) {
			if v := f.Bounds[p][k]; !known(k) || !whole(&v, 0) {
				bad("bounds.%s.%s must be a whole number for a term a counter may change", p, k)
			}
		}
	}
	for _, p := range slices.Sorted(maps.Keys(f.CounterAt)) {
		for _, k := range slices.Sorted(maps.Keys(f.CounterAt[p])) {
			v := f.CounterAt[p][k]
			bound, ok := f.Bounds[p][k]
			switch {
			case !ok:
				bad("counter_at.%s.%s: the pack sets no bound for it", p, k)
			case !whole(&v, 0) || v == bound || !within(k, v, bound):
				bad("counter_at.%s.%s must stop short of its bound, never at or past it", p, k)
			}
		}
	}
	if f.MaxRounds < 1 || f.MaxRounds > maxInt {
		bad("max_rounds must be a whole number of at least 1")
	}
	if a := f.AutoAgree; a != nil {
		if !whole(a.BoughtMin, 0) || !whole(a.DisputesLostMax, 0) {
			bad("auto_agree needs bought_min and disputes_lost_max")
		}
		if !reads["bought"] || !reads["disputes_lost"] {
			bad("auto_agree reads bought and disputes_lost, so reads_from_buyer_card lists both")
		}
	}
	if u := f.UsedReturnsRule; u != nil {
		if !whole(u.Min, 1) || !whole(u.Months, 1) || !whole(u.ReturnDays, 0) {
			bad("used_returns_rule needs min, months and return_days")
		}
		if !reads["used_returns"] {
			bad("used_returns_rule reads used_returns, so reads_from_buyer_card lists it")
		}
	}
	if f.ConfirmWithOwner != "always" && f.ConfirmWithOwner != "never" {
		bad("confirm_with_owner is always or never")
	}
	if f.BeyondBounds != "decline" && f.BeyondBounds != "counter" {
		bad("beyond_bounds is decline or counter")
	}
	if !slices.Equal(slices.Sorted(slices.Values(f.NeverChanges)), fixedTerms) {
		bad("never_changes lists %s", strings.Join(fixedTerms, ", "))
	}
	return errs
}

func known(term string) bool { _, ok := wants(term); return ok }

// Card is what the host read from the buyer's History card: State is verified
// (read and checked), unavailable or invalid. Counts are read only for a
// verified card.
type Card struct {
	State        string `json:"state"`
	Deals        int64  `json:"deals"`
	Bought       int64  `json:"bought"`
	DisputesLost int64  `json:"disputes_lost"`
	UsedReturns  int64  `json:"used_returns"`
	Months       int64  `json:"months"`
}

// kind is the per-buyer case: no card, an unchecked one and one with no counted
// deal are no_record, never clean.
func (c Card) kind() string {
	switch {
	case c.State != "verified" || c.Deals == 0:
		return "no_record"
	case c.DisputesLost > 0:
		return "any_dispute_lost"
	}
	return "clean_record"
}

// Input is one question to a pack. Kind counter asks for the answer to the
// buyer's counter Asked against the offer Standing, after Rounds answered
// counters; kind offer asks for the per-buyer terms of an opening offer.
type Input struct {
	Kind         string           `json:"kind"`
	Product      string           `json:"product"`
	Standing     map[string]int64 `json:"standing"`
	Asked        map[string]int64 `json:"asked"`
	Rounds       int64            `json:"rounds"`
	Card         Card             `json:"card"`
	MandateOK    bool             `json:"mandate_ok"`
	SealedDigest string           `json:"sealed_digest"`
}

// ParseInput reads an Input, refusing a member it does not name or names twice,
// a null, a number below zero and a verified card that lacks a count: a count
// left out is not read as none.
func (p *Pack) ParseInput(src []byte) (Input, error) {
	var in Input
	if _, err := canon.FromJSON(src); err != nil { // one value, no member twice
		return Input{}, fmt.Errorf("negotiation input: %w", err)
	}
	if err := strict(src, &in); err != nil {
		return Input{}, fmt.Errorf("negotiation input: %w", err)
	}
	if in.Card.State == "verified" {
		var raw struct {
			Card map[string]json.RawMessage `json:"card"`
		}
		if err := json.Unmarshal(src, &raw); err != nil {
			return Input{}, fmt.Errorf("negotiation input: %w", err)
		}
		counts := []string{"deals", "bought", "disputes_lost"}
		if p.f.UsedReturnsRule != nil { // the rule reads these two, so one left out is not read as none
			counts = append(counts, "used_returns", "months")
		}
		for _, k := range counts {
			if _, ok := raw.Card[k]; !ok {
				return Input{}, fmt.Errorf("negotiation input: a verified card states %s", k)
			}
		}
	}
	counts := []int64{in.Rounds, in.Card.Deals, in.Card.Bought, in.Card.DisputesLost, in.Card.UsedReturns, in.Card.Months}
	for _, m := range []map[string]int64{in.Standing, in.Asked} {
		counts = append(counts, slices.Collect(maps.Values(m))...)
	}
	for _, n := range counts {
		if n < 0 || n > maxInt {
			return Input{}, errors.New("negotiation input: a number is not a whole number a pack can hold to")
		}
	}
	if !slices.Contains([]string{"verified", "unavailable", "invalid"}, in.Card.State) {
		return Input{}, errors.New("negotiation input: card.state is verified, unavailable or invalid")
	}
	if in.Kind != "counter" && in.Kind != "offer" {
		return Input{}, errors.New("negotiation input: kind is counter or offer")
	}
	return in, nil
}

// Decision is what the seller does with a counter. Action is agree (the pack's
// standing approval: Cites is its digest), ask_owner (a yes agrees to Terms, or,
// when Counter is set, sends them as the seller's own counter) or decline (the
// standing offer stays).
type Decision struct {
	Action  string           `json:"action"`
	Terms   map[string]int64 `json:"terms"`
	Reason  string           `json:"reason"`
	Cites   string           `json:"cites,omitempty"`
	Counter bool             `json:"counter"`
}

// Counter answers the counter in. Hard bounds hold whatever the owner says: the
// owner is asked only about terms inside them.
func (p *Pack) Counter(in Input) Decision {
	f, standing := &p.f, in.Standing
	if standing == nil {
		standing = map[string]int64{}
	}
	decline := func(format string, args ...any) Decision {
		return Decision{Action: "decline", Terms: standing, Reason: fmt.Sprintf(format, args...)}
	}
	unknown := len(in.Asked) == 0
	for k := range in.Asked {
		unknown = unknown || !known(k)
	}
	switch {
	case unknown:
		return decline("the counter asks for a term this file does not bound")
	case !in.MandateOK:
		return decline("the buyer sent no yes that the order is within its person's mandate")
	case in.Rounds >= f.MaxRounds:
		return decline("%d rounds of counters have been answered", f.MaxRounds)
	}
	bounds, ok := f.Bounds[in.Product]
	if !ok {
		return decline("this product's terms are not negotiable")
	}
	var unbounded, beyond []string
	for _, t := range terms {
		v, asked := in.Asked[t.name]
		if !asked {
			continue
		}
		bound, bounded := bounds[t.name]
		was, stands := standing[t.name]
		switch {
		case !bounded && (!stands || was != v):
			unbounded = append(unbounded, t.name)
		case bounded && !within(t.name, v, bound):
			beyond = append(beyond, t.name)
		}
	}
	if len(unbounded) > 0 {
		return decline("%s is not negotiable", strings.Join(unbounded, ", "))
	}
	next := maps.Clone(standing)
	maps.Copy(next, in.Asked)
	counter := false
	if len(beyond) > 0 {
		refused := decline("%s is beyond what the terms file allows", strings.Join(beyond, ", "))
		if f.BeyondBounds == "decline" {
			return refused
		}
		for _, k := range beyond {
			at, ok := f.CounterAt[in.Product][k]
			if !ok {
				return refused
			}
			next[k] = at
		}
		// A counter is never worse for the buyer than the offer that stands.
		for k, v := range next {
			if was, ok := standing[k]; ok && known(k) {
				next[k] = better(k, v, was)
			}
		}
		if maps.Equal(next, standing) {
			return refused
		}
		counter = true
	}
	// Whatever is agreed or countered is held to every bound, the terms carried
	// from the standing offer too.
	for k, v := range next {
		if bound, ok := bounds[k]; ok && !within(k, v, bound) {
			return decline("the standing offer is beyond what the terms file allows")
		}
	}
	if f.AutoAgree != nil && !counter {
		if in.SealedDigest != p.Digest {
			return decline("the terms file is not the one the owner approved and sealed")
		}
		if p.covers(in.Card) {
			return Decision{Action: "agree", Terms: next, Reason: "inside the terms file's standing approval", Cites: p.Digest}
		}
		if f.ConfirmWithOwner != "always" {
			return decline("the buyer's record does not meet the terms file's standing approval")
		}
	}
	if f.ConfirmWithOwner == "always" {
		return Decision{Action: "ask_owner", Terms: next, Reason: "terms other than the listing need the owner's yes", Counter: counter}
	}
	return decline("terms other than the listing need a standing approval this file does not give")
}

func (p *Pack) covers(c Card) bool {
	a := p.f.AutoAgree
	return a != nil && c.State == "verified" && c.Bought >= *a.BoughtMin && c.DisputesLost <= *a.DisputesLostMax
}

// Offer is what an opening offer carries for this buyer.
type Offer struct {
	// PerBuyer is nil when the seller offers its listing only.
	PerBuyer map[string]int64 `json:"per_buyer"`
	// NeedsOwner says the offer needs the owner's yes to carry PerBuyer: a
	// pack with auto_agree is standing approval for every buyer record.
	NeedsOwner  bool   `json:"needs_owner"`
	UsedReturns bool   `json:"used_returns_rule"`
	Cites       string `json:"cites,omitempty"`
}

// PerBuyer is the per-buyer terms of an opening offer to this buyer: none
// without the buyer's mandate yes and the pack the owner sealed. A buyer with no
// verified card gets the no_record terms.
func (p *Pack) PerBuyer(in Input) Offer {
	f, c := &p.f, in.Card
	out := Offer{NeedsOwner: f.AutoAgree == nil}
	if !in.MandateOK || in.SealedDigest != p.Digest {
		return out
	}
	t := f.PerBuyer[c.kind()]
	out.PerBuyer, out.Cites = map[string]int64{"return_days": *t.ReturnDays}, p.Digest
	if t.RestockingFeePct != nil {
		out.PerBuyer["restocking_fee_pct"] = *t.RestockingFeePct
	}
	// The rule says "in the last N months", so a card of another window is
	// not read as that.
	if u := f.UsedReturnsRule; u != nil && c.State == "verified" && c.Months == *u.Months && c.UsedReturns >= *u.Min {
		out.PerBuyer["return_days"], out.UsedReturns = *u.ReturnDays, true
	}
	return out
}

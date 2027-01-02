// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emitartifact "github.com/action-state-group/capsule-evidence/go/artifact"
	"github.com/spf13/cobra"
)

// The retail rules pack a person approves once (evidencebook#1715;
// docs/design/retail-rules-pack.md sections 5 and 6). The person's approval,
// its withdrawal and their deny list are records of the profile's check log
// (checkLogID), the shelf host log the check-plugin/v0 contract already keeps
// its answers and action records in: a log apart from every deal's own log
// and from the journal, written through capsule-cli's cli.Checker, so the
// approval is the same signed answer from a pinned approver key that releases
// a held payment (`capsulectl record answer`). The agent's own key signs the
// action records; only the person's signed answer, checked again on every
// read, makes an approval stand.

// retailPacks and businessPacks are the admission packs whose rows read the
// deal (the `deal` row source), the retail and the business rules: their pack
// ids and the definition digests this plugin embeds, as packs/catalog.json
// lists them. A pack under one of these ids at another digest is refused, so
// an edited copy is never put to the person.
var retailPacks = map[string]string{
	"asg/admission_retail/1.0.0": "bc413914ce0b99d81486e59092b247d1d27978715da06b1c6033f98d8425092c",
}

var businessPacks = map[string]string{
	"asg/admission_business/1.0.0": "2e7c3e994fc307934d3ee35511dbb45e3486402d7f4a5a457c6095c60b2285e3",
}

// sellerPacks are the admission packs a seller weighs a buyer with
// (actionstate#3586), id to published digest, and sellerCardRows the card's
// words for their rows.
var sellerPacks = map[string]string{
	"asg/admission_seller/1.0.0": "773eb608dc2553c3f461bf567f0941cb389699c1b7029cbdeda4297ea6e15c16",
}

var sellerCardRows = map[string]string{
	"deny-list":            "The buyer is not on your deny list.",
	"adverse-adjudication": "No ruling in your own records went against the buyer in the last 180 days.",
	"no-conflicting-deal":  "You have no deal with the buyer where your records and the buyer's disagree.",
	"card-verified":        "If the buyer shows a History card, the card verifies.",
	"card-fresh":           "If the buyer shows a History card, a witness you trust time-stamped their records behind it at most 7 days before the order.",
	"disputes-against":     "If the buyer shows a History card, no dispute raised against them was decided against them.",
	"claims-open":          "If the buyer shows a History card, at most 2 disputes they raised are still open.",
	"claims-lost":          "If the buyer shows a History card, at most 2 disputes they raised were decided against them.",
	"card-history": "A card lifts the limit only when it shows history. A card that shows none counts as no card. " +
		"History here is at least 3 decided deals in one size class (such as 100 to 999 USD), the class just below the order's or a higher one, " +
		"with at most 1 in 10 of them not held.",
}

func isSellerPack(p *admission.Pack) bool { _, ok := sellerPacks[p.ID]; return ok }

func isSellerDigest(digest string) bool {
	return slices.Contains(slices.Collect(maps.Values(sellerPacks)), digest)
}

// retailPackPrefix and businessPackPrefix are the id families of those packs.
const (
	retailPackPrefix   = "asg/admission_retail/"
	businessPackPrefix = "asg/admission_business/"
)

// isBusinessPack is whether p is a business rules pack: an order paid by
// invoice with a stated term (actionstate#3836).
func isBusinessPack(p *admission.Pack) bool { return strings.HasPrefix(p.ID, businessPackPrefix) }

// isBusinessDigest is whether digest is a business pack's this plugin embeds.
func isBusinessDigest(digest string) bool {
	return slices.Contains(slices.Collect(maps.Values(businessPacks)), digest)
}

// isRetailDigest is whether digest is one of the admission packs', the
// retail or the business rules, that this plugin embeds.
func isRetailDigest(digest string) bool {
	return isBusinessDigest(digest) || isSellerDigest(digest) || slices.Contains(slices.Collect(maps.Values(retailPacks)), digest)
}

// Action names of the pack records in the check log.
const (
	packActionApprove = "deal.pack.approve"
	// decisionChatYes is the decision of an approval that rests on the person's
	// yes in chat, recorded by the agent. It is never decisionHuman: nothing
	// the person signed stands behind it, and no reader may take it for that.
	decisionChatYes    = "allow_by_chat_yes"
	packActionWithdraw = "deal.pack.withdraw"
	packActionDeny     = "deal.pack.deny"
	packActionUndeny   = "deal.pack.undeny"
)

// packPlugin names this plugin in the ask_human answers it seals.
var packPlugin = cli.CheckPluginID{Name: "capsulectl-deal", Version: "v1"}

// loadRetailPack reads a compiled retail pack: its id must be one this plugin
// embeds and its bytes must hash to the digest embedded for it.
func loadRetailPack(path string) (*admission.Pack, error) {
	p, _, err := loadRetailPackBytes(path)
	return p, err
}

// loadRetailPackBytes is loadRetailPack with the pack's bytes, which an
// admission keeps so the pay check evaluates the same pack again.
func loadRetailPackBytes(path string) (*admission.Pack, []byte, error) {
	if path == "" {
		return nil, nil, cli.InputError("--pack is required: the compiled retail rules pack (packs/admission-retail/compiled/pack-definition.json)")
	}
	raw, err := cli.ReadInput(path)
	if err != nil {
		return nil, nil, err
	}
	p, err := retailPackOf(raw)
	if err != nil {
		return nil, nil, err
	}
	return p, raw, nil
}

// retailPackOf loads a compiled retail pack from its bytes and checks it is
// one this plugin carries, at its published digest.
func retailPackOf(raw []byte) (*admission.Pack, error) {
	p, err := admission.Load(raw)
	if err != nil {
		return nil, cli.InputError("--pack is not an admission pack: " + err.Error())
	}
	want, ok := retailPacks[p.ID]
	if !ok {
		want, ok = businessPacks[p.ID]
	}
	if !ok {
		want, ok = sellerPacks[p.ID]
	}
	switch {
	case !ok && (strings.HasPrefix(p.ID, retailPackPrefix) || strings.HasPrefix(p.ID, businessPackPrefix)):
		return nil, cli.InputError("--pack names " + p.ID + ", a pack this plugin does not carry: update capsulectl-deal")
	case !ok:
		return nil, cli.InputError("--pack is " + p.ID + ", not a retail or business rules pack (" + retailPackPrefix + "* or " + businessPackPrefix + "*)")
	case p.Digest != want:
		return nil, cli.InputError("--pack is " + p.ID + " at digest " + p.Digest + ", which is not the published pack (" + want +
			"): an edited copy is never put to you for approval; use the pack as published")
	}
	words := retailCardRows
	if isBusinessPack(p) {
		words = businessCardRows
	}
	if isSellerPack(p) {
		words = sellerCardRows
	}
	for _, r := range p.Rows {
		if _, ok := words[r.ID]; !ok {
			return nil, cli.InputError("--pack has a row " + r.ID + " this capsulectl-deal has no words for: update capsulectl-deal")
		}
	}
	return p, nil
}

// retailCardRows are the card's words for each row of the retail pack,
// addressed to the person. The pack's own statements are written for a
// reader of the pack; the card is what the person signs, so its words are
// the plugin's and are fixed here.
var retailCardRows = map[string]string{
	"deny-list":            "The shop is not on your deny list.",
	"adverse-adjudication": "No ruling in your own records went against the shop in the last 180 days.",
	"no-conflicting-deal":  "You have no deal with the shop where your records and the shop's disagree.",
	"buyer-limit":          "The order is within the limit you stated for it, in the same currency. If you stated no limit, the order is not allowed.",
	"card-verified":        "If the shop shows a History card, the card verifies.",
	"card-fresh":           "If the shop shows a History card, a witness you trust time-stamped the shop's records behind it at most 7 days ago.",
	"disputes-against":     "If the shop shows a History card, it reports the shop's disputes, and none was decided against the shop.",
	"refundable-card":      "At $10 or more, the order is paid by a card payment recorded as refundable.",
}

// retailPackCard is the plain-words card the person is shown before they
// approve: written by the plugin for the published pack, never by the agent
// (Sherlock's words, d69f126f and dfa73808). The person's signature covers it: a change to
// its words changes the request every approval answered. This change needs no new pack version,
// because the card was never released: no tag up to capsulectl/v0.1.19 carries it, so no approval of
// it exists outside tests; from v0.1.20 a word changed means a new pack version. The pack's digest is
// not in the words (a person cannot read it); it stays in the request (approvalRequest), so the signed
// answer still binds this exact pack. loadRetailPack refuses a pack with a row it has no words for.
func retailPackCard(p *admission.Pack) string {
	if isBusinessPack(p) {
		return businessPackCard(p)
	}
	if isSellerPack(p) {
		return approvalRequest(p).Card
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Approve the shopping rules %s?\n", p.ID)
	b.WriteString("Once approved, your agent may place an order with a shop under these rules, until you withdraw them:\n")
	for _, r := range p.Rows {
		fmt.Fprintf(&b, "- %s\n", retailCardRows[r.ID])
	}
	b.WriteString("A shop that shows no History card can still be allowed. Its record is then not checked.\n")
	b.WriteString("An order priced in dollars and paid by a refundable card is allowed up to the limit you stated. Any other payment, or one not recorded as refundable, is allowed only under $10. An order priced in bitcoin is allowed only under 0.0001 BTC (10,000 sat), however it is paid. An order in any other currency always needs a refundable card.\n")
	b.WriteString("Before each payment, your agent is told to show you how it pays, whether that is refundable, and the limit it checked. If the order is within these rules and your other limits, it may then pay without asking you again.")
	return b.String()
}

// businessCardRows are the business pack's card words, where they differ
// from retailCardRows.
var businessCardRows = map[string]string{
	"deny-list":            "The seller is not on your deny list.",
	"adverse-adjudication": "No final ruling in your own records went against the seller in the last 180 days.",
	"no-conflicting-deal":  "You have no deal with the seller where your records and the seller's disagree.",
	"buyer-limit":          "The order is within the limit you stated for it, in the same currency. If you stated no limit, the order is not allowed.",
	"card-verified":        "If the seller shows a History card, the card verifies.",
	"card-fresh":           "If the seller shows a History card, a witness you trust time-stamped the seller's records behind it at most 7 days ago.",
	"disputes-against":     "If the seller shows a History card, it reports the seller's disputes, and none was decided against the seller.",
	"invoice-with-term":    "The order is to be paid by invoice, and the offer states a payment term.",
}

// businessPackCard is retailPackCard for the business rules.
func businessPackCard(p *admission.Pack) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Approve the business rules %s?\n", p.ID)
	b.WriteString("Once approved, your agent may place an order with a seller under these rules, until you withdraw them:\n")
	for _, r := range p.Rows {
		fmt.Fprintf(&b, "- %s\n", businessCardRows[r.ID])
	}
	b.WriteString("A seller that shows no History card can still be allowed. Its record is then not checked.\n")
	b.WriteString("A payment by invoice is not protected the way a refundable card payment is: whether money comes back depends on the seller. These rules set no amount limit of their own; the only limit is the one you state for each order.\n")
	b.WriteString("Before each payment, your agent is told to show you how it pays, whether that is refundable, and the limit it checked. If the order is within these rules and your other limits, it may then pay without asking you again.")
	return b.String()
}

// sellerAmounts are the three order sizes a shop sets when it approves a
// selling pack, each as the decade a tier holds: decade d admits an order
// under 10^(d+1) dollars. missed is for a buyer who misses a rule, noCard
// for one with no card, card for one whose card passes every card rule.
type sellerAmounts struct{ missed, noCard, card int }

// sellerStart are the values a shop starts from: under $10, $1,000, $10,000.
var sellerStart = sellerAmounts{missed: 0, noCard: 2, card: 3}

// sellerDecades bounds what a shop can set: under $10 to under $1,000,000,000.
const sellerDecades = 9

// dollars says the size a decade admits orders under.
func dollars(decade int) string {
	digits := "1" + strings.Repeat("0", decade+1)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return "$" + digits
}

// sellerAmountsOf reads the three flags, each a power of ten of dollars from
// 10 up, each larger than the one before.
func sellerAmountsOf(c *cobra.Command) (sellerAmounts, bool, error) {
	a, set := sellerStart, false
	for _, f := range []struct {
		name string
		to   *int
	}{{"under-missed", &a.missed}, {"under-no-card", &a.noCard}, {"under-card", &a.card}} {
		if !c.Flags().Changed(f.name) {
			continue
		}
		set = true
		v, _ := c.Flags().GetString(f.name)
		d := len(v) - 2
		if d < 0 || d >= sellerDecades || v != "1"+strings.Repeat("0", d+1) {
			return a, set, cli.InputError("--" + f.name + " is a number of dollars that is a power of ten: 10, 100, 1000 and so on")
		}
		*f.to = d
	}
	if a.missed >= a.noCard || a.noCard >= a.card {
		return a, set, cli.InputError("--under-missed, --under-no-card and --under-card must each be larger than the one before")
	}
	return a, set, nil
}

func addSellerAmountFlags(cmd *cobra.Command) {
	cmd.Flags().String("under-missed", "10", "Selling pack only: a buyer who misses a rule is allowed orders under this many `DOLLARS`")
	cmd.Flags().String("under-no-card", "1000", "Selling pack only: a buyer with no card is allowed orders under this many `DOLLARS`")
	cmd.Flags().String("under-card", "10000", "Selling pack only: a buyer whose card passes every card rule is allowed orders under this many `DOLLARS`")
}

// withAmounts is the published pack in packBytes holding the shop's sizes:
// the same pack id, digest and rows, with its two tiers and its one lift set.
func withAmounts(packBytes []byte, a sellerAmounts) (*admission.Pack, error) {
	p, err := retailPackOf(packBytes)
	if err != nil {
		return nil, err
	}
	p.Tiers[0].MaxDecade = map[string]int{"USD": a.missed}
	p.Tiers[1].MaxDecade = map[string]int{"USD": a.noCard}
	for i := range p.Rows {
		if l := p.Rows[i].Lift; l != nil {
			p.Rows[i].Lift = &admission.Lift{Tier: l.Tier, MaxDecade: map[string]int{"USD": a.card}}
		}
	}
	return p, nil
}

// amountFlags is what the command that seals a selling pack's signed answer
// must repeat: the answer covers the amounts, so they are given again.
func amountFlags(p *admission.Pack, a sellerAmounts) string {
	if !isSellerPack(p) || a == sellerStart {
		return ""
	}
	return ", adding" + a.flags()
}

// flags are the three amounts as the command takes them.
func (a sellerAmounts) flags() string {
	given := func(decade int) string { return strings.NewReplacer("$", "", ",", "").Replace(dollars(decade)) }
	return " --under-missed " + given(a.missed) + " --under-no-card " + given(a.noCard) + " --under-card " + given(a.card)
}

// chatYesNext is the command that records the person's yes in chat to the card
// just shown. A selling pack's names every amount on it, the defaults too.
func chatYesNext(p *admission.Pack, a sellerAmounts) string {
	next := `show the person the card exactly as printed and ask for their yes. Once they say yes to it, run deal pack approve --pack PACK --chat-yes "THEIR WORDS"`
	if isSellerPack(p) {
		next += a.flags()
	}
	return next
}

// builtInLine is the built-in wording of key, for text a person signs: it
// does not change with a wording pack pinned on the profile. It panics on a
// key the built-in pack does not hold: a person would otherwise sign a page
// with a blank line where the sentence stands.
func builtInLine(key string) string {
	var pack struct {
		Entries map[string]json.RawMessage `json:"entries"`
	}
	var line string
	if json.Unmarshal(dealWordingBytes, &pack) != nil || json.Unmarshal(pack.Entries[key], &line) != nil || line == "" {
		panic("capsulectl-deal: the built-in wording has no line " + key)
	}
	return line
}

// sellerTerms are what a shop's person approves of a selling pack beside the
// pack: the sizes they set and the witnesses whose time they take.
type sellerTerms struct {
	amounts   sellerAmounts
	witnesses [][2]string
}

// sellerWitnesses are the witnesses a card may be time-stamped by: the one
// this build ships and the ones the person's profile pins.
func sellerWitnesses(p cli.Profile) ([][2]string, error) {
	pins, err := pinnedWitnessPins(p)
	if err != nil {
		return nil, err
	}
	out := [][2]string{{DealDefaultWitness, DealDefaultWitnessKey}}
	for _, pin := range pins {
		if !slices.Contains(out, pin) {
			out = append(out, pin)
		}
	}
	return out, nil
}

// sellerPackCard is retailPackCard for a selling pack on the terms approved.
func sellerPackCard(p *admission.Pack, t sellerTerms) string {
	a := t.amounts
	var b strings.Builder
	fmt.Fprintf(&b, "Approve the selling rules %s?\n", p.ID)
	b.WriteString("Once approved, your agent may take an order from a buyer under these rules, until you withdraw them:\n")
	for _, r := range p.Rows {
		// What a card must be to count is said once, below.
		if r.ID != "card-verified" && r.ID != "card-fresh" && r.ID != "card-history" {
			fmt.Fprintf(&b, "- %s\n", sellerCardRows[r.ID])
		}
	}
	b.WriteString("A buyer's History card counts only if it can be read, verifies, is tied to them, says how their disputes ended and which claims they raised, and was time-stamped by a witness you trust at most 7 days before the order. Any other card counts as no card, and the reason is printed.\n")
	b.WriteString(builtInLine("disputes.taken_in_only") + "\n")
	b.WriteString(sellerCardRows["card-history"] + "\n")
	// The example holds only where a 5,000 USD order needs a card and a card
	// can allow it.
	if a.noCard < 3 && a.card >= 3 {
		b.WriteString("An order of 5,000 USD needs 3 deals that are all from 100 to 999 USD, or all in one higher class, such as 1,000 to 9,999 USD.\n")
	}
	fmt.Fprintf(&b, "A card never lifts an order of %s or more.\n", dollars(a.card))
	names := make([]string, len(t.witnesses))
	for i, w := range t.witnesses {
		names[i] = w[0]
	}
	fmt.Fprintf(&b, "Witnesses you trust: %s (the one shipped with this version always counts; another counts only if your profile pins it and you then approve these rules anew with your signed answer).\n", strings.Join(names, ", "))
	b.WriteString("A buyer on your deny list, or with a ruling against them in your own records, is not allowed.\n")
	fmt.Fprintf(&b, "Your amounts, which you set here: with no card, an order under %s is allowed; with a card that passes every rule above, under %s; if any other rule above is not met, or could not be checked, under %s.\n", dollars(a.noCard), dollars(a.card), dollars(a.missed))
	b.WriteString("Each amount is 10, 100, 1,000 or a further step of ten, and nothing between.\n")
	b.WriteString("These are starting values that you may change by withdrawing these rules and approving them again. Action State sets no reward and no score.\n")
	b.WriteString("A buyer may show no card. They then get the no-card amount, whatever their history elsewhere.\n")
	b.WriteString("An order priced in another currency than dollars is not allowed.")
	return b.String()
}

// approvalShape is what a person approves. Its JSON bytes are what the signed
// answer binds, so the fields stay in the order of their names.
type approvalShape struct {
	Card       string `json:"card"`
	PackDigest string `json:"pack_digest"`
	PackID     string `json:"pack_id"`
	Witnesses  []any  `json:"witnesses,omitzero"`
}

func approvalRequest(p *admission.Pack) approvalShape {
	return approvalRequestAt(p, sellerTerms{amounts: sellerStart, witnesses: [][2]string{{DealDefaultWitness, DealDefaultWitnessKey}}})
}

// approvalRequestAt is approvalRequest on the terms a shop approves, which
// only a selling pack's has: the card says them, and the request carries the
// witnesses' keys, so a later change of witnesses changes neither.
func approvalRequestAt(p *admission.Pack, t sellerTerms) approvalShape {
	if !isSellerPack(p) {
		return approvalShape{PackID: p.ID, PackDigest: p.Digest, Card: retailPackCard(p)}
	}
	witnesses := make([]any, len(t.witnesses))
	for i, w := range t.witnesses {
		witnesses[i] = []any{w[0], w[1]}
	}
	return approvalShape{PackID: p.ID, PackDigest: p.Digest, Card: sellerPackCard(p, t), Witnesses: witnesses}
}

// recordedWitnesses are the witnesses an approval record names.
func recordedWitnesses(e packEntry) [][2]string {
	rows, _ := e.payload["witnesses"].([]any)
	var out [][2]string
	for _, row := range rows {
		if pair, ok := row.([]any); ok && len(pair) == 2 {
			url, _ := pair[0].(string)
			key, _ := pair[1].(string)
			out = append(out, [2]string{url, key})
		}
	}
	return out
}

// packActionDigest is the action digest a person's answer binds: the request
// to approve (or to take a shop off the deny list), committing to the pack's
// id and digest and the card's text. It names no command line, working
// directory or program, so every later read computes it again from the pack.
func packActionDigest(name string, request any) (string, []byte, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return "", nil, err
	}
	return cli.CheckActionDigest(name, "sha256:"+gateSHA256Hex(body), []string{name}, "", "", body), body, nil
}

// packChecker is the session's cli.Checker over the check log. A profile with
// no check-plugin pin gets a checker with no pin, which seals and reads
// records but accepts no person's answer.
func (s *dealSession) packChecker(ctx context.Context) (cli.Checker, error) {
	// The person's approvals and deny list are the profile's, over every
	// seller: they are kept in, and read from, its own store (actionstate#3567).
	s = s.root()
	if s.contract == nil {
		s.contract = &checkContract{}
		defer func() { s.contract = nil }()
	}
	return s.checker(ctx)
}

// packEntry is one record of the check log, as signed by this profile, at
// its position pos in the log.
type packEntry struct {
	id      string
	pos     int
	payload map[string]any
}

func (e packEntry) str(k string) string { v, _ := e.payload[k].(string); return v }

// undenies is whether an undeny entry's action digest is the one its own
// removes and shop make, so a person's answer to one removal never lifts
// another.
func (e packEntry) undenies() bool {
	d, _, err := packActionDigest(packActionUndeny, map[string]any{"remove_from_deny_list": e.strs("removes"), "shop": e.strs("shop")})
	return err == nil && d == e.str("action_digest")
}

func (e packEntry) strs(k string) []string {
	raw, _ := e.payload[k].([]any)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// packEntries reads every record of the check log in log order, each
// verified as signed by this profile with its payload bound; the pack
// records are those whose action_name is a deal.pack one. The log holds only
// this profile's own records (the person's answers are kept inside the
// records that rest on them), so a record that does not verify, or whose
// payload is gone, is an error and not a record skipped: it may be a deny
// entry, and a caller that decides on "not listed" or "not approved" fails
// closed on a log it cannot read whole.
func (s *dealSession) packEntries(ctx context.Context, checker cli.Checker) ([]packEntry, error) {
	s = s.root()
	var out []packEntry
	var bad error
	read := checker.Log.Entries
	if l, ok := checker.Log.(shelfCheckLog); ok {
		// Every entry, an id whose original is gone included: it may have
		// been a deny entry.
		read = l.allEntries
	}
	err := read(ctx, func(id string, rec emitartifact.Record) bool {
		m, err := s.ownPayload(rec, checker)
		if err != nil {
			bad = fmt.Errorf("record %s does not verify as this profile's: %w", id, err)
			return true
		}
		out = append(out, packEntry{id: id, pos: len(out), payload: m})
		return false
	})
	if err == nil {
		err = bad
	}
	if err != nil {
		return nil, fmt.Errorf("the check log cannot be read, so your approvals of rules and your deny list are unknown: %w", err)
	}
	return out, nil
}

// ownPayload is the payload of a record this profile signed, only when it is
// the original the signature commits to.
func (s *dealSession) ownPayload(rec emitartifact.Record, checker cli.Checker) (map[string]any, error) {
	trusted := slices.Clone(s.keys)
	trusted = append(trusted, checker.Key.Public().(ed25519.PublicKey))
	return boundPayload(rec, trusted, s.verifyOptions()...)
}

// boundPayload verifies rec under trusted and returns its payload when the
// signed capsule commits to it (as capsule-cli reads a check log's payloads).
func boundPayload(rec emitartifact.Record, trusted []ed25519.PublicKey, opts ...emitartifact.Option) (map[string]any, error) {
	checks, err := emitartifact.Verify(rec, trusted, opts...)
	if err != nil {
		return nil, err
	}
	v, ok := checks["payload"]
	if !ok || !v.Bound || !v.Verified || v.State != emitartifact.Present {
		return nil, errors.New("the capsule's payload is not bound to its signed digest")
	}
	for _, a := range rec.Artifacts {
		if a.Name == "payload" {
			if a.Binding != emitartifact.PayloadDigest {
				return nil, errors.New("the attachment named payload is not bound to the capsule's payload_digest")
			}
			var m map[string]any
			if err := json.Unmarshal(a.Content, &m); err != nil {
				return nil, err
			}
			return m, nil
		}
	}
	return nil, errors.New("the capsule carries no payload original")
}

// personAnswered is whether the entry rests on the person's signed answer,
// kept inside it: signed under one of the pin's approver keys (never the
// agent's own), the answer to the ask_human answer the entry names, for
// actionDigest, with decision allow. It is checked on every read: the
// agent's key signs the entry, never the answer.
func personAnswered(checker cli.Checker, e packEntry, actionDigest string) error {
	if checker.Pin.Protocol != cli.CheckProtocol {
		return errors.New("this profile's check plugin pin names no approver, so no person's answer can be read")
	}
	keys, err := cli.ParseKeys(checker.Pin.ApproverKeys)
	if err != nil {
		return err
	}
	own := checker.Key.Public().(ed25519.PublicKey)
	keys = slices.DeleteFunc(keys, func(k ed25519.PublicKey) bool { return k.Equal(own) })
	if len(keys) == 0 {
		return errors.New("no approver key is pinned for this profile, so no person's answer can be read")
	}
	raw, err := json.Marshal(e.payload["human_answer"])
	if err != nil {
		return err
	}
	var rec emitartifact.Record
	if err := json.Unmarshal(raw, &rec); err != nil {
		return fmt.Errorf("record %s keeps no readable answer of the person: %w", e.id, err)
	}
	if rec.CapsuleID != e.str("human_answer_capsule_id") {
		return fmt.Errorf("record %s keeps another answer than the one it names", e.id)
	}
	m, err := boundPayload(rec, keys)
	if err != nil {
		return fmt.Errorf("the person's answer in record %s is not signed by a pinned approver key: %w", e.id, err)
	}
	if m["kind"] != "check-human-answer/v0" || m["action_digest"] != actionDigest || m["check_answer_capsule_id"] != e.str("answer_capsule_id") || m["decision"] != cli.DecisionAllow {
		return fmt.Errorf("the person's answer in record %s does not allow this request", e.id)
	}
	return nil
}

// standingApproval is the approval of the pack at digest that stands: its
// record id, "" when none. An approval stands while the person's answer it
// rests on verifies and no withdrawal names it.
func (s *dealSession) standingApproval(ctx context.Context, checker cli.Checker, entries []packEntry, p *admission.Pack) (string, error) {
	id, _, err := s.standingApprovalAt(ctx, checker, entries, p)
	return id, err
}

// standingApprovalAt is standingApproval with the terms the approval was
// signed on: the witnesses its record names, and whichever sizes make its
// signed request.
func (s *dealSession) standingApprovalAt(ctx context.Context, checker cli.Checker, entries []packEntry, p *admission.Pack) (string, sellerTerms, error) {
	none := sellerTerms{amounts: sellerStart}
	termsOf := func(e packEntry) (sellerTerms, bool, error) {
		asked := []sellerTerms{none}
		if isSellerPack(p) {
			asked = nil
			witnesses := recordedWitnesses(e)
			for missed := range sellerDecades {
				for noCard := missed + 1; noCard < sellerDecades; noCard++ {
					for card := noCard + 1; card < sellerDecades; card++ {
						asked = append(asked, sellerTerms{sellerAmounts{missed, noCard, card}, witnesses})
					}
				}
			}
		}
		for _, t := range asked {
			digest, _, err := packActionDigest(packActionApprove, approvalRequestAt(p, t))
			if err != nil || digest == e.str("action_digest") {
				return t, err == nil, err
			}
		}
		return none, false, nil
	}
	withdrawn := map[string]bool{}
	for _, e := range entries {
		if e.str("action_name") == packActionWithdraw && e.str("pack_digest") == p.Digest {
			withdrawn[e.str("approval")] = true
		}
	}
	for _, e := range entries {
		if e.str("action_name") != packActionApprove || e.str("pack_digest") != p.Digest || withdrawn[e.id] {
			continue
		}
		terms, ours, err := termsOf(e)
		if err != nil {
			return "", none, err
		}
		if !ours {
			continue
		}
		digest := e.str("action_digest")
		if e.str("decision") == decisionChatYes { // no signature to read: the agent's own record of the person's yes
			// It counts only while no approver key of the person is pinned, and never again once the
			// book holds a signed answer of the person after it (a signed approval or removal): a person
			// who used their key asked for more, so nothing falls back to the weaker yes in silence.
			// A key pinned and later removed with nothing signed in between leaves the book as it was:
			// the chat yes counts again then, and the doc says so.
			shipped := !isSellerPack(p) || slices.Equal(terms.witnesses, chatWitnesses())
			if _, ok := e.payload["chat_yes"].(map[string]any); ok && shipped && !personKeyPinned(checker) && !signedAfter(entries, e.pos) {
				return e.id, terms, nil
			}
			continue
		}
		if e.str("decision") != "allow_by_human" {
			continue
		}
		if askedBeforeWithdrawal(entries[:e.pos], e.str("answer_capsule_id"), p.Digest) {
			continue
		}
		if err := personAnswered(checker, e, digest); err != nil {
			continue
		}
		return e.id, terms, nil
	}
	return "", none, nil
}

// askedBeforeWithdrawal is whether the request answerID names is missing
// from entries, or was asked before a withdrawal of the pack at digest that
// entries hold. An answer to a request made before a withdrawal does not
// approve again after it: every request asked before the withdrawal is void,
// even one the person had signed and not yet used.
func askedBeforeWithdrawal(entries []packEntry, answerID, digest string) bool {
	asked := slices.IndexFunc(entries, func(e packEntry) bool { return e.id == answerID })
	if asked < 0 {
		return true
	}
	return slices.ContainsFunc(entries[asked:], func(e packEntry) bool {
		return e.str("action_name") == packActionWithdraw && e.str("pack_digest") == digest
	})
}

// denyList is the person's deny list: the identity keys of each shop on it.
// held says whether a list exists: it is created by the first approval of
// any retail pack, or by the first shop denied.
type denyList struct {
	held    bool
	entries map[string][]string // deny record id -> the shop's keys
}

func (s *dealSession) readDenyList(ctx context.Context, checker cli.Checker, entries []packEntry) denyList {
	l := denyList{entries: map[string][]string{}}
	for _, e := range entries {
		switch e.str("action_name") {
		case packActionApprove:
			// A chat yes also creates the list, but never takes a shop off it:
			// the undeny case below reads only a person's signed answer.
			if d := e.str("decision"); d == "allow_by_human" || d == decisionChatYes {
				l.held = true
			}
		case packActionDeny:
			l.held = true
			l.entries[e.id] = e.strs("shop")
		case packActionUndeny:
			if e.str("decision") != "allow_by_human" || !e.undenies() || personAnswered(checker, e, e.str("action_digest")) != nil {
				continue
			}
			for _, id := range e.strs("removes") {
				delete(l.entries, id)
			}
		}
	}
	return l
}

// denies is whether a shop with identity keys is on the list: any one
// identity they share is a match (shopMatches).
func (l denyList) denies(keys []string) bool {
	for _, k := range l.entries {
		if shopMatches(k, keys) {
			return true
		}
	}
	return false
}

// covers is whether every one of keys is on some entry of the list.
func (l denyList) covers(keys []string) bool {
	for _, k := range keys {
		listed := false
		for _, e := range l.entries {
			if slices.Contains(e, k) {
				listed = true
				break
			}
		}
		if !listed {
			return false
		}
	}
	return true
}

// matching are the ids of the entries a shop with identity keys matches.
func (l denyList) matching(keys []string) []string {
	var ids []string
	for id, k := range l.entries {
		if shopMatches(k, keys) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// ---- commands ------------------------------------------------------------

func dealPackCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pack",
		Short: "Approve, withdraw or refuse shops under the retail rules pack (approve, withdraw, deny)",
		Long: `The retail rules pack lets your agent place a first order with a shop that
shows no History card, once you have approved the pack with your own approver
key (` + "`deal pack approve`" + `). Withdraw it with ` + "`deal pack withdraw`" + `; put a shop
on your deny list with ` + "`deal pack deny`" + `.`,
		Args: cli.NoArgs,
	}
	cmd.AddCommand(dealPackApproveCommand(), dealPackWithdrawCommand(), dealPackDenyCommand(), dealPackGetCommand(), dealPackStatusCommand())
	return cmd
}

const packApproveNext = "have the person run `capsulectl record answer --check FILE --allow|--refuse --reason TEXT --out APPROVAL` on their own profile, " +
	"with the check_answer above saved as FILE, then run `deal pack approve --pack PACK --approval APPROVAL`"

// coreCheckPlugin is the core's own check plugin: installed under its name, or a release file.
var coreCheckPlugin = regexp.MustCompile(`^capsulectl-actionstate(-v[0-9]+\.[0-9]+\.[0-9]+-(darwin|linux|windows)-(amd64|arm64))?(\.exe)?$`)

// payablePinFault is why a check plugin pin can never pass a deal's payment, or "" when nothing says so.
// A deal sends the plugin its own payload. The core's `check-plugin` reads an external-check-input
// document instead and refuses a deal's payload (payload_required, pack_required or input_invalid),
// whatever send_payload says, and `check-adapter` reads the payload only when the pin has
// send_payload: true. Any other plugin (a person's own, even one whose subcommand is named
// check-plugin) is not judged here (#2682).
func payablePinFault(pin cli.ProfileRulesChecker) string {
	if len(pin.Command) < 2 {
		return ""
	}
	switch {
	case pin.Command[1] == "check-plugin" && coreCheckPlugin.MatchString(filepath.Base(pin.Command[0])):
		return "the pinned command is capsulectl-actionstate check-plugin, which does not read a deal's payload (only check-adapter does)"
	case pin.Command[1] == checkAdapterName && !pin.SendPayload:
		return "send_payload is not true"
	}
	return ""
}

// unpayablePinStop is what a profile with a pin that can never pay is told, before the person is asked
// (approved false) and at the admit of an order (approved true: the rules are approved already).
func unpayablePinStop(fault string, side rulesSide, approved bool) string {
	what := "The " + side.rules + " rules were not approved and no " + side.order + " can be " + side.done + ". "
	if approved {
		what = "The " + side.rules + " rules were approved earlier, but no " + side.order + " can be " + side.done + ". "
	}
	return "this profile's check plugin pin can never send a payment: " + fault + ". " + what +
		"Pin `capsulectl-deal check-adapter` with send_payload: true as the check plugin (references/setup.md, \"The retail rules: the person's approver key\", step 3: \"Pin the check that runs before each payment, with their key as its approver\"; a step the person runs on their own machine, never the agent), then run `deal pack approve` again"
}

// noApproverStop is what a profile is told whose older pin, one with no
// protocol, lists approver keys: such a pin can't take a signed answer, and a
// yes in chat doesn't stand in for the key the person meant.
func noApproverStop(side rulesSide) string {
	return "this profile's check plugin pin is in the older form, which cannot hold the approver key it lists, so the person cannot approve the " + side.rules + " rules and no " + side.rules + " order can be admitted: " +
		"stop and tell the person; to approve, they pin the check with their own approver key as references/setup.md shows and run `deal pack approve` again"
}

func dealPackApproveCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "approve",
		Short: "Ask the person to approve the retail rules pack, then seal their signed answer (--pack PACK [--approval FILE])",
		Long: `Where no approver key of the person is pinned, print the card for the pack,
as --show-card does, and the command that records their yes in chat
(--chat-yes). With such a key, and without --approval, print the card and seal a
request for the person's answer: they sign it on their own profile with
` + "`capsulectl record answer`" + `. With --approval, check the person's signed answer
(an approver key the profile's check plugin pin lists, this request, not used
before) and seal the approval. A signed refuse seals no approval. An approval
of a pack that already has one standing prints it and seals nothing.`,
		Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			path, _ := c.Flags().GetString("pack")
			p, err := loadRetailPack(path)
			if err != nil {
				return err
			}
			amounts, amountsSet, err := sellerAmountsOf(c)
			if err != nil {
				return err
			}
			if amountsSet && !isSellerPack(p) {
				return cli.InputError("--under-missed, --under-no-card and --under-card are a selling pack's")
			}
			approvalPath, _ := c.Flags().GetString("approval")
			chatYes, _ := c.Flags().GetString("chat-yes")
			// Nothing signed ties a yes in chat to the page shown, so the
			// amounts it was said to are stated, never assumed.
			if chatYes != "" && isSellerPack(p) && !(c.Flags().Changed("under-missed") && c.Flags().Changed("under-no-card") && c.Flags().Changed("under-card")) {
				return cli.InputError("a yes in chat to selling rules is missing amounts: --under-missed, --under-no-card and --under-card, as the person was shown them")
			}
			if chatYes != "" && approvalPath != "" {
				return cli.InputError("--chat-yes and --approval are two ways to approve: give one")
			}
			if showCard, _ := c.Flags().GetBool("show-card"); showCard {
				if chatYes != "" || approvalPath != "" {
					return cli.InputError("--show-card only shows the card: give it alone")
				}
				return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
					return s.packShowCard(ctx, c, p, amounts)
				})
			}
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				if chatYes != "" {
					return s.packApproveByChat(ctx, c, p, amounts, amountsSet, chatYes)
				}
				return s.packApprove(ctx, c, p, amounts, amountsSet, approvalPath)
			})
		},
	}
	cmd.Flags().String("pack", "", "The compiled retail rules `PACK` (pack-definition.json)")
	cmd.Flags().String("approval", "", "The person's signed `ANSWER` (written by capsulectl record answer --out)")
	cmd.Flags().Bool("show-card", false, "Only show the card the person approves, and whether a yes in chat can approve it here (chat_yes): approves nothing. That selling rules were shown is noted on this computer")
	cmd.Flags().String("chat-yes", "", "Only where no approver key is pinned: the person's own `WORDS` saying yes in chat to the card, recorded by the agent (not a signature)")
	addSellerAmountFlags(cmd)
	return cmd
}

// signedAfter is whether the person has signed an approval of the rules after position pos. Only that
// ends a chat yes for good (Sherlock): a signed removal from the deny list or a signed answer to a
// held payment says nothing about the rules, and a withdrawal needs no signature.
func signedAfter(entries []packEntry, pos int) bool {
	return slices.ContainsFunc(entries, func(e packEntry) bool {
		return e.pos > pos && e.str("action_name") == packActionApprove && e.str("decision") == "allow_by_human"
	})
}

// personKeyPinned is whether the check plugin's pin lists an approver key other
// than the agent's own: the person's key, whose signed answer is then the way
// to approve.
func personKeyPinned(checker cli.Checker) bool {
	if checker.Pin.Protocol != cli.CheckProtocol || len(checker.Pin.ApproverKeys) == 0 {
		return false
	}
	keys, err := cli.ParseKeys(checker.Pin.ApproverKeys)
	if err != nil {
		return true // an unreadable pin is not "no key": the chat yes does not stand
	}
	own := checker.Key.Public().(ed25519.PublicKey)
	return slices.ContainsFunc(keys, func(k ed25519.PublicKey) bool { return !k.Equal(own) })
}

// chatYesDay is the day a chat yes was recorded, as a copy says it: your own copy says your local
// day with its zone named, a copy for someone else, who may be anywhere, says the UTC day.
func chatYesDay(own bool, at time.Time) string {
	if own {
		return at.Local().Format("2006-01-02 MST")
	}
	return at.UTC().Format("2006-01-02") + " UTC"
}

// chatYesReceipt is the sentence a receipt shows for an approval that rests on a
// yes in chat (Sherlock 241d5cfe; the own copy's words cfdeacae): it says what the agent recorded, never that the
// person signed. own is the person's own copy; the other is for anyone else.
func chatYesReceipt(own bool, side rulesSide, date string) string {
	if own {
		return "You approved these rules in chat on " + date + ", and your agent recorded it. It isn't signed with a key of your own."
	}
	return "The " + side.holder + "'s agent recorded that the " + side.holder + " approved these rules in chat on " + date + ". The " + side.holder + " did not sign this approval."
}

// chatYesRefusal is what a profile with an approver key pinned is told: the
// signed way exists, so a yes in chat is not accepted.
func chatYesRefusal(side rulesSide) string {
	return "this profile has an approver key pinned, so the " + side.rules + " rules are approved with the person's signed answer, not a yes in chat: " +
		"run `deal pack approve --pack PACK`, have the person answer it, then run `deal pack approve --pack PACK --approval APPROVAL`"
}

// chatWitnesses are the witnesses a yes in chat approves: the one this build
// ships and no other. Nothing signed ties that yes to the page that was shown,
// so a witness pinned in the profile takes the person's signed answer.
func chatWitnesses() [][2]string {
	return [][2]string{{DealDefaultWitness, DealDefaultWitnessKey}}
}

// packShowCard prints the card the person approves and says whether a yes in chat can approve it on
// this profile (no approver key of the person pinned). It seals nothing; the agent shows the card,
// and only the person's own yes to that text goes to --chat-yes. Of a selling
// pack it notes once that it was shown: such rules, answered or not, end the
// sales that run none (admitWithoutRules).
func (s *dealSession) packShowCard(ctx context.Context, c *cobra.Command, p *admission.Pack, a sellerAmounts) error {
	checker, err := s.packChecker(ctx)
	if err != nil {
		return err
	}
	terms := sellerTerms{a, chatWitnesses()}
	if personKeyPinned(checker) {
		if terms.witnesses, err = sellerWitnesses(s.p); err != nil {
			return err
		}
	}
	out := map[string]any{"pack_id": p.ID, "pack_digest": p.Digest, "chat_yes": !personKeyPinned(checker)}
	if entries, err := s.packEntries(ctx, checker); err == nil {
		// Once approved, the page is the one in force, not one that could be asked now.
		if id, standing, err := s.standingApprovalAt(ctx, checker, entries, p); err == nil && id != "" {
			out["approval"], out["note"], terms = id, "this pack is already approved", standing
		}
	}
	if out["approval"] == nil {
		if err := s.approvalStop(p, checker); err != nil {
			return err
		}
		if !personKeyPinned(checker) {
			out["next"] = chatYesNext(p, a)
		}
		if err := s.noteShown(ctx, checker, p); err != nil {
			return err
		}
	}
	out["card"] = approvalRequestAt(p, terms).Card
	return cli.Output(c, out)
}

// packApproveByChat seals the approval of the retail rules on the person's
// yes in chat, which the agent records (decisionChatYes). It exists only where
// no approver key of the person is pinned; it approves this pack's request
// and nothing else: the deny list and held payments read only signed answers.
func (s *dealSession) packApproveByChat(ctx context.Context, c *cobra.Command, p *admission.Pack, a sellerAmounts, amountsSet bool, words string) error {
	checker, err := s.packChecker(ctx)
	if err != nil {
		return err
	}
	if personKeyPinned(checker) {
		return cli.Hint(cli.ErrRefused, chatYesRefusal(sideOf(isSellerPack(p))))
	}
	entries, err := s.packEntries(ctx, checker)
	if err != nil {
		return err
	}
	if id, standing, err := s.standingApprovalAt(ctx, checker, entries, p); err != nil {
		return err
	} else if id != "" {
		if amountsSet && standing.amounts != a {
			return cli.InputError("this pack is approved with other amounts: withdraw it with `deal pack withdraw --pack PACK`, then approve it with the new ones")
		}
		return cli.Output(c, map[string]any{"pack_id": p.ID, "pack_digest": p.Digest, "approval": id, "note": "this pack is already approved; nothing was sealed"})
	}
	if err := s.approvalStop(p, checker); err != nil {
		return err
	}
	request := approvalRequestAt(p, sellerTerms{a, chatWitnesses()})
	actionDigest, _, err := packActionDigest(packActionApprove, request)
	if err != nil {
		return err
	}
	at := cli.Clock().UTC().Truncate(time.Second)
	// The person's words stay in this record of the profile's own check log;
	// no other record or shared copy repeats them (the admission names only the
	// record's id).
	record := map[string]any{"action_name": packActionApprove, "action_digest": actionDigest, "pack_id": p.ID, "pack_digest": p.Digest,
		"card": request.Card, "decision": decisionChatYes, "ran": true, "check": "chat_yes",
		"chat_yes": map[string]any{"words": words, "at": at.Format(time.RFC3339), "recorded_by": "agent", "signed_by_person": false}}
	if w := request.Witnesses; w != nil {
		record["witnesses"] = w
	}
	pub, _, err := checker.SealActionRecord(ctx, actionDigest, record)
	if err != nil {
		return err
	}
	return cli.Output(c, map[string]any{"pack_id": p.ID, "pack_digest": p.Digest, "approval": pub.CapsuleID,
		"note": chatYesReceipt(true, sideOf(isSellerPack(p)), chatYesDay(true, at))})
}

// approvalStop refuses to ask for, or take, an approval of p that could never
// count: a key listed in an older pin, or a pin that can never pay.
func (s *dealSession) approvalStop(p *admission.Pack, checker cli.Checker) error {
	side := sideOf(isSellerPack(p))
	// The pin as the profile has it: packChecker puts an empty one in the place
	// of an older pin.
	if root := s.root(); root.contract == nil && len(root.p.RulesChecker.ApproverKeys) > 0 {
		return s.refusedByRules(packKey(p, "retail.refused.no_approver"), noApproverStop(side))
	}
	if fault := payablePinFault(checker.Pin); fault != "" {
		return s.refusedByRules(packKey(p, "retail.refused.unpayable_pin"), unpayablePinStop(fault, side, false))
	}
	return nil
}

func (s *dealSession) packApprove(ctx context.Context, c *cobra.Command, p *admission.Pack, a sellerAmounts, amountsSet bool, approvalPath string) error {
	side := sideOf(isSellerPack(p))
	checker, err := s.packChecker(ctx)
	if err != nil {
		return err
	}
	if err := s.approvalStop(p, checker); err != nil {
		return err
	}
	if approvalPath != "" && !personKeyPinned(checker) {
		return cli.InputError("no signed answer is taken on this profile, where a yes in chat approves the rules (--show-card, then --chat-yes)")
	}
	entries, err := s.packEntries(ctx, checker)
	if err != nil {
		return err
	}
	if id, standing, err := s.standingApprovalAt(ctx, checker, entries, p); err != nil {
		return err
	} else if id != "" {
		if amountsSet && standing.amounts != a {
			return cli.InputError("this pack is approved with other amounts: withdraw it with `deal pack withdraw --pack PACK`, then approve it with the new ones")
		}
		return cli.Output(c, map[string]any{"pack_id": p.ID, "pack_digest": p.Digest, "approval": id, "note": "this pack is already approved; nothing was sealed"})
	}
	if !personKeyPinned(checker) {
		return s.packShowCard(ctx, c, p, a)
	}
	witnesses, err := sellerWitnesses(s.p)
	if err != nil {
		return err
	}
	request := approvalRequestAt(p, sellerTerms{a, witnesses})
	actionDigest, _, err := packActionDigest(packActionApprove, request)
	if err != nil {
		return err
	}
	record := map[string]any{"action_name": packActionApprove, "action_digest": actionDigest, "pack_id": p.ID, "pack_digest": p.Digest,
		"card": request.Card}
	if w := request.Witnesses; w != nil {
		record["witnesses"] = w
	}
	if approvalPath == "" {
		answerID, err := s.sealAskHuman(ctx, checker, actionDigest, "approve_pack", request.Card)
		if err != nil {
			return err
		}
		out := map[string]any{"pack_id": p.ID, "pack_digest": p.Digest, "card": request.Card, "answer_capsule_id": answerID, "next": packApproveNext + amountFlags(p, a)}
		if rec, gerr := checker.Log.Get(ctx, answerID); gerr == nil {
			out["check_answer"] = rec
		}
		if err := cli.Output(c, out); err != nil {
			return err
		}
		return cli.ErrPaused
	}
	appr, kept, err := approveWith(ctx, checker, approvalPath, actionDigest)
	if err != nil {
		return err
	}
	record["check"], record["answer_capsule_id"], record["human_answer_capsule_id"], record["human_answer"] = "answered", appr.AnswerID, appr.HumanID, kept
	if appr.Decision != cli.DecisionAllow {
		record["decision"], record["ran"] = "refuse_by_human", false
		if _, _, err := checker.SealActionRecord(ctx, actionDigest, record); err != nil {
			return err
		}
		return s.refusedByRules(packKey(p, "retail.refused.answered_no"), "the person refused the "+side.rules+" rules: no approval was sealed, and no "+side.rules+" order can be admitted")
	}
	// Checked before anything is sealed as run, so a stale answer leaves no
	// record of an approval.
	if entries, err = s.packEntries(ctx, checker); err != nil {
		return err
	}
	if askedBeforeWithdrawal(entries, appr.AnswerID, p.Digest) {
		return s.refusedByRules(packKey(p, "retail.refused.old_answer"), "this answer was asked for before the approval was withdrawn, so it does not approve the "+side.rules+" rules again: run `deal pack approve --pack PACK` for a new request and have the person answer that")
	}
	record["decision"], record["ran"] = "allow_by_human", true
	pub, _, err := checker.SealActionRecord(ctx, actionDigest, record)
	if err != nil {
		return err
	}
	return cli.Output(c, map[string]any{"pack_id": p.ID, "pack_digest": p.Digest, "approval": pub.CapsuleID})
}

// sealAskHuman seals this plugin's ask_human answer for actionDigest on the
// check log, as the contract's own answer: the request the person answers.
func (s *dealSession) sealAskHuman(ctx context.Context, checker cli.Checker, actionDigest, code, text string) (string, error) {
	raw, err := json.Marshal(cli.CheckAnswer{Schema: cli.CheckResultSchema, Decision: cli.DecisionAskHuman,
		Reasons: []cli.CheckReason{{Code: code, Text: text}}, Plugin: packPlugin})
	if err != nil {
		return "", err
	}
	return checker.SealAnswer(ctx, actionDigest, cli.CheckOutcome{Decision: cli.DecisionAskHuman, Raw: raw})
}

// approveWith reads the person's answer file and spends it on actionDigest
// (cli.Checker.Approve: a pinned approver key, an answer to this request,
// not used before).
func approveWith(ctx context.Context, checker cli.Checker, path, actionDigest string) (cli.Approval, json.RawMessage, error) {
	raw, err := cli.ReadInput(path)
	if err != nil {
		return cli.Approval{}, nil, err
	}
	var approval emitartifact.Record
	if err := cli.DecodeJSONAs("--approval", raw, &approval); err != nil {
		return cli.Approval{}, nil, err
	}
	appr, err := checker.Approve(ctx, approval, actionDigest)
	if err != nil {
		return appr, nil, err
	}
	// The person's signed answer is kept inside the action record: the
	// check log holds only its claim, and every later read verifies the
	// answer itself again, never the agent's word that it was given.
	kept, err := json.Marshal(approval)
	return appr, kept, err
}

func dealPackWithdrawCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "withdraw",
		Short: "Withdraw the approval of the retail rules pack (--pack PACK)",
		Long: `Seal a withdrawal of the standing approval of the pack. It needs no
signature: it only takes authority away. From then on ` + "`deal admit --pack`" + `
refuses under that approval; deals already admitted keep their record.`,
		Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			path, _ := c.Flags().GetString("pack")
			p, err := loadRetailPack(path)
			if err != nil {
				return err
			}
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				checker, err := s.packChecker(ctx)
				if err != nil {
					return err
				}
				entries, err := s.packEntries(ctx, checker)
				if err != nil {
					return err
				}
				id, err := s.standingApproval(ctx, checker, entries, p)
				if err != nil {
					return err
				}
				if id == "" {
					return cli.InputError("no approval of " + p.ID + " stands: nothing to withdraw")
				}
				record := map[string]any{"action_name": packActionWithdraw, "approval": id, "pack_id": p.ID, "pack_digest": p.Digest}
				pub, _, err := checker.SealActionRecord(ctx, gateSHA256Hex([]byte(packActionWithdraw+"\x00"+id)), record)
				if err != nil {
					return err
				}
				out := map[string]any{"pack_id": p.ID, "withdrawn": id, "withdrawal": pub.CapsuleID}
				if isSellerPack(p) {
					out = cli.Speak(out, s.p, func(w cli.Wording) cli.Narration { return line(w.Line("selling.withdrawn", nil)) })
				}
				return cli.Output(c, out)
			})
		},
	}
	cmd.Flags().String("pack", "", "The compiled retail rules `PACK` (pack-definition.json)")
	return cmd
}

func dealPackDenyCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deny",
		Short: "Put a shop on your deny list, or take it off with the person's answer (--domain|--email|--phone|--profile-id|--relay-address [--remove [--approval FILE]])",
		Long: `Put a shop on your deny list: ` + "`deal admit --pack`" + ` then refuses it (NO) under
every retail pack, whatever its version, and the list survives a withdrawal
or a new approval. Anyone may add a shop, since that only refuses. With
--remove, every entry the shop matches is taken off only with the person's
signed answer, as an approval is: the first run prints the request and the
second, with --approval, seals the removal. Name the shop the way the deal's
opening names it: a per-party identifier (email, phone, profile id, relay
address) or a domain that is not a marketplace's.`,
		Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			who := dealWho{}
			who.Domain, _ = c.Flags().GetString("domain")
			who.Email, _ = c.Flags().GetString("email")
			who.Phone, _ = c.Flags().GetString("phone")
			who.ProfileID, _ = c.Flags().GetString("profile-id")
			who.RelayAddress, _ = c.Flags().GetString("relay-address")
			keys := counterpartyKeys(who, "")
			if len(keys) == 0 {
				return cli.InputError("name the shop with --domain (not a marketplace's), --email, --phone, --profile-id or --relay-address")
			}
			slices.Sort(keys)
			remove, _ := c.Flags().GetBool("remove")
			approvalPath, _ := c.Flags().GetString("approval")
			if approvalPath != "" && !remove {
				return cli.InputError("--approval goes with --remove: adding a shop needs no one's answer")
			}
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				checker, err := s.packChecker(ctx)
				if err != nil {
					return err
				}
				entries, err := s.packEntries(ctx, checker)
				if err != nil {
					return err
				}
				list := s.readDenyList(ctx, checker, entries)
				if !remove {
					// Skipped only when every identity given is listed already:
					// a new one (an email for a listed domain) is sealed, or a
					// later opening naming that one alone would not match.
					if ids := list.matching(keys); len(ids) > 0 && list.covers(keys) {
						return cli.Output(c, map[string]any{"shop": keys, "denied": ids[0], "note": "this shop is already on your deny list; nothing was sealed"})
					}
					record := map[string]any{"action_name": packActionDeny, "shop": keys}
					pub, _, err := checker.SealActionRecord(ctx, gateSHA256Hex([]byte(packActionDeny+"\x00"+strings.Join(keys, "\x00"))), record)
					if err != nil {
						return err
					}
					return cli.Output(c, map[string]any{"shop": keys, "denied": pub.CapsuleID})
				}
				return s.packUndeny(ctx, c, checker, list, keys, approvalPath)
			})
		},
	}
	cmd.Flags().String("domain", "", "The shop's website domain (a marketplace's domain names no one shop)")
	cmd.Flags().String("email", "", "The shop's email address")
	cmd.Flags().String("phone", "", "The shop's phone number")
	cmd.Flags().String("profile-id", "", "The shop's profile id on its platform")
	cmd.Flags().String("relay-address", "", "The shop's relay address")
	cmd.Flags().Bool("remove", false, "Take the shop off the list, with the person's answer")
	cmd.Flags().String("approval", "", "With --remove: the person's signed `ANSWER` (written by capsulectl record answer --out)")
	return cmd
}

func (s *dealSession) packUndeny(ctx context.Context, c *cobra.Command, checker cli.Checker, list denyList, keys []string, approvalPath string) error {
	ids := list.matching(keys)
	if len(ids) == 0 {
		return cli.InputError("this shop is not on your deny list: nothing to remove")
	}
	if checker.Pin.Protocol != cli.CheckProtocol || len(checker.Pin.ApproverKeys) == 0 {
		return s.refusedByRules("retail.refused.no_approver_undeny", "this profile has no approver key pinned for its check plugin, so the person cannot take a shop off the deny list")
	}
	request := map[string]any{"remove_from_deny_list": ids, "shop": keys}
	actionDigest, _, err := packActionDigest(packActionUndeny, request)
	if err != nil {
		return err
	}
	if approvalPath == "" {
		answerID, err := s.sealAskHuman(ctx, checker, actionDigest, "remove_denied_shop", "taking a shop off the deny list needs the person's own answer")
		if err != nil {
			return err
		}
		out := map[string]any{"shop": keys, "removes": ids, "answer_capsule_id": answerID,
			"next": "have the person run `capsulectl record answer --check FILE --allow|--refuse --reason TEXT --out APPROVAL` on their own profile, with the check_answer above saved as FILE, then run this command again with --approval APPROVAL"}
		if rec, gerr := checker.Log.Get(ctx, answerID); gerr == nil {
			out["check_answer"] = rec
		}
		if err := cli.Output(c, out); err != nil {
			return err
		}
		return cli.ErrPaused
	}
	appr, kept, err := approveWith(ctx, checker, approvalPath, actionDigest)
	if err != nil {
		return err
	}
	record := map[string]any{"action_name": packActionUndeny, "action_digest": actionDigest, "removes": ids, "shop": keys,
		"check": "answered", "answer_capsule_id": appr.AnswerID, "human_answer_capsule_id": appr.HumanID, "human_answer": kept}
	if appr.Decision != cli.DecisionAllow {
		record["decision"], record["ran"] = "refuse_by_human", false
		if _, _, err := checker.SealActionRecord(ctx, actionDigest, record); err != nil {
			return err
		}
		return s.refusedByRules("retail.refused.still_denied", "the person refused: the shop stays on the deny list")
	}
	record["decision"], record["ran"] = "allow_by_human", true
	pub, _, err := checker.SealActionRecord(ctx, actionDigest, record)
	if err != nil {
		return err
	}
	return cli.Output(c, map[string]any{"shop": keys, "removed": ids, "record": pub.CapsuleID})
}

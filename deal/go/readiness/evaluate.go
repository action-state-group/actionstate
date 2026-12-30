// SPDX-License-Identifier: Apache-2.0

package readiness

import (
	"slices"
	"strings"
	"time"
)

// State is what a deal file says about one fact.
type State int

const (
	// Absent: the file does not hold it. The zero value, so a fact nobody
	// read is never held.
	Absent State = iota
	// Held: the file holds it.
	Held
	// NotOpened: the file commits to the words and does not open them.
	NotOpened
	// Unseen: the pack cannot see this fact in this file.
	Unseen
)

// Facts is what was read from one deal file.
type Facts struct {
	// Rails are the `rail` values on the payer legs of the deal's original
	// payment, one per leg that states one; never a refund's or a remedy's.
	Rails []string
	// Held is each named fact's state.
	Held map[string]State
	// Files are the files the seller's records name, by the check each one is
	// for. Nothing here reads them, so a named file never meets a row. No
	// record states one yet (actionstate#3420).
	Files map[string]NamedFile
	// Notes is what a row says beside its verdict: whose statement a fact is,
	// what the file holds instead, or how a claim was answered.
	Notes map[string]string
	// Gets are what to get for a fact the file is short of in its own way,
	// by fact name; its note then says how.
	Gets map[string]string
	// Why says in its own words why an unseen fact cannot be held here.
	Why map[string]string
	// CancelReached is a cancel request that reached the seller or that the
	// seller answered.
	CancelReached bool
	// CancelRequested is that the holder's own cancel request is in the file.
	CancelRequested bool
	// CancelAnswer says how the seller answered the cancel request, "" when
	// the file holds no answer.
	CancelAnswer string
	// CancelAttempt is what the attempt row says when the cancel request
	// meets it.
	CancelAttempt string
	// ClaimUnanswered is that the attempt's note reads a claim with no answer.
	ClaimUnanswered bool
	// Contact is that a claim or cancel request the seller got says the
	// contact used.
	Contact bool
	// Named are the facts whose note names what the file holds, rather than
	// saying whose record states it.
	Named map[string]bool
	// ExpectedDate is a day the agreed offer states the delivery was due.
	ExpectedDate bool
	// PaidAt is when the disputed payment was made; zero when unknown.
	PaidAt time.Time
	// Authentication is the cardholder authentication result the flow gave
	// ("authenticated" or another word), "" when it gave none.
	Authentication string
	// Earlier are earlier purchases between the same two parties.
	Earlier []Purchase
}

// Purchase is one earlier purchase.
type Purchase struct {
	At       time.Time
	Disputed bool
	// Described is that the file says what was bought (or holds the order
	// number sent to the cardholder); SameCard that it was paid with the
	// disputed purchase's card or a credential of it.
	Described, SameCard bool
	Identifiers         []Identifier
}

// Identifier is one device or account identifier compared with the disputed
// purchase's.
type Identifier struct {
	Kind    string
	Matches bool
	// SeenBy and Field say who saw the value and by which protocol field.
	SeenBy, Field string
	// Owner is whose it is: only OwnerCardholder ever counts. An address seen
	// from the connection is the agent's host's.
	Owner string
}

// identifierKinds are the only kinds that count: a device id or fingerprint
// (one kind, "device"), the network address, the login and the full delivery
// address.
var identifierKinds = []string{kindDevice, kindDeviceFingerprint, kindIPAddress, "account", "address"}

// The identifier kinds one of which the earlier purchases must share.
const (
	kindDevice            = "device"
	kindDeviceFingerprint = "device_fingerprint"
	kindIPAddress         = "ip_address"
)

// Whose an identifier is.
const (
	OwnerCardholder = "cardholder"
	OwnerAgentHost  = "agent_host"
)

// NamedFile is a file the seller's record names by its commitment.
type NamedFile struct {
	// Kind is the record's word for the file.
	Kind string
	// SignedAt is when the naming record says it was signed, by the seller's
	// own clock; zero when it says no time.
	SignedAt time.Time
	// CommittedBy is the time of a witnessed checkpoint covering the record;
	// zero when nobody else confirms when it was sealed.
	CommittedBy time.Time
	// AfterDispute is that the record naming the file was sealed after the
	// dispute was opened.
	AfterDispute bool
}

// The answers for one reason and side, and the row verdicts.
const (
	Ready        = "ready"
	Missing      = "missing"
	NotEvaluable = "not_evaluable"
	DoesNotApply = "does_not_apply"
	// ReadyIfFiles is a side that is ready only if the files the seller's
	// record names show what the seller says.
	ReadyIfFiles = "ready_if_files"
	// FileNamed is a row resting on such a file. It is not met.
	FileNamed = "file_named"

	Met    = "met"
	NotMet = "not_met"
)

// The words an answer carries.
const (
	SayDoesNotApply = "does not apply to this payment"
	SayNoMethod     = "payment method not recorded; it is noted when the payment is recorded"
	SayNotOpened    = "your request is sealed in this file and cannot be read yet"
	SayNotHeld      = "not in this file"
	SayUnseen       = "this record has no field for it yet"
	SayNoAuth       = "authentication result: not available in this flow"
	SayNoRows       = "the pack checks nothing for this reason and side"
	SayFileNamed    = "File named by the seller, not read here"
	// SayReadyIfFiles leads the kinds of file a side rests on.
	SayReadyIfFiles = "Ready if these files show what the seller says: "
	// SayAnswer leads the name of the answer a ready side holds.
	SayAnswer = "answered by: "
)

// Answer is the pack's answer for one reason and side.
type Answer struct {
	Reason  string      `json:"reason"`
	Side    string      `json:"side"`
	State   string      `json:"state"`
	Say     string      `json:"say,omitempty"`
	Pack    string      `json:"pack"`
	Edition string      `json:"rulebook_edition"`
	Rows    []RowAnswer `json:"rows,omitempty"`
	// Files are the kinds of file a ready_if_files side rests on.
	Files []string `json:"files,omitempty"`
}

// RowAnswer is one row's verdict, with the rule it rests on.
type RowAnswer struct {
	ID        string `json:"id"`
	Statement string `json:"statement"`
	Verdict   string `json:"verdict"`
	Say       string `json:"say,omitempty"`
	// Named is that Say names what the file holds.
	Named bool   `json:"-"`
	Get   string `json:"get,omitempty"`
	Rule  string `json:"rule"`
	// Answer names the answer the row is part of: any one answer is enough.
	Answer string `json:"answer,omitempty"`
	// optional is a row that never counts against its answer.
	optional bool
}

// The cancellation counts as the attempt to resolve under these two reasons
// only; the others need a claim or a dispute.
var cancelIsAttempt = []string{"13.3", "13.7"}

const contactGet = "record your claim again with how you will send it (`capsulectl deal statement --statement ROW=not_met --reached-by CHANNEL --out FILE`) and send the seller the file it writes"

// The reasons whose attempt the bank asks with the contact used, from the day
// below (11.11.2.5 and 11.11.4.5).
var (
	contactReasons = []string{"13.1", "13.3"}
	contactFrom    = time.Date(2027, time.October, 23, 0, 0, 0, 0, time.UTC)
)

const answerGet = "receive the seller's answer to your cancel request (send them its file if you have not; then `capsulectl deal receive FILE`)"

const (
	sideMerchant            = "merchant"
	checkLimitedPolicy      = "limited_policy_shown"
	checkAttempt            = "attempt_to_resolve"
	checkReturnDetails      = "return_details"
	factReturnMade          = "return_made"
	factPurchaseDescription = "purchase_description"
	// SayExpectedDate is the 13.7 date row met by the day it was due.
	SayExpectedDate = "the agreed offer states the day it was expected"
)

// The card gate: `card` is a word the pack reads on a settle record's rail,
// not a profile value. Another rail named here is not a card payment; any
// other word, `simulated` among them, says nothing about the method.
const railCard = "card"

// otherRails is the closed list of rails known not to be a card: the families
// the pack's requirement names (actionstate#3420). A rail may carry a network
// after ":" (x402:base-sepolia). Only `lightning` has a writer in this
// repository (examples/ard/pay.py, through `deal settle --rail`); the others
// are what a writer would state. PayPal is not listed: it can be paid from a
// card.
var otherRails = append([]string{
	"lightning", "x402", // agent payment rails
	"usdc", "usdt", // stablecoins
}, BankTransferRails...)

// BankTransferRails are the rails that are bank transfers, read here and by
// the payment check that asks which account a transfer goes to.
var BankTransferRails = []string{"ach", "bank_transfer", "sepa", "wire", "zelle"}

// method is "card", "other" or "" when the file does not say, or says two
// things: two rails that are not one (a network after ":" aside).
func method(rails []string) string {
	found, first := "", ""
	for _, rail := range rails {
		name, _, _ := strings.Cut(rail, ":")
		var m string
		switch {
		case rail == railCard:
			m = "card"
		case slices.Contains(otherRails, name):
			m = "other"
		default:
			return ""
		}
		if first != "" && first != name {
			return ""
		}
		found, first = m, name
	}
	return found
}

// Evaluate answers for one reason and side.
func Evaluate(p Pack, f Facts, reason, side string) Answer {
	a := Answer{Reason: reason, Side: side, Pack: p.ContractID, Edition: p.Edition}
	switch method(f.Rails) {
	case "other":
		a.State, a.Say = DoesNotApply, SayDoesNotApply
		return a
	case "":
		a.State, a.Say = NotEvaluable, SayNoMethod
		return a
	}
	rows := p.cell(reason, side)
	if len(rows) == 0 {
		a.State, a.Say = NotEvaluable, SayNoRows
		return a
	}
	a.State = Ready
	// The kind of file each file_named row rests on.
	files := map[string]string{}
	// Each named answer's state, in the pack's order.
	var names []string
	answers := map[string]string{}
	for _, row := range rows {
		// The carrier and tracking are asked only of a return that was sent,
		// and their absence never makes the reason missing.
		optional := row.Check == checkReturnDetails
		if optional && f.Held[factReturnMade] != Held {
			continue
		}
		verdict, say := answerRow(row, f)
		if verdict != Met && row.Check == checkAttempt && f.CancelReached && slices.Contains(cancelIsAttempt, reason) {
			verdict, say = Met, f.CancelAttempt
		}
		// The answer is shown once it exists, whatever met the row. A claim's
		// "no answer" note would contradict it, so it gives way; the claim's
		// own answer follows as a second sentence.
		note, named := f.Notes[row.Check], f.Named[row.Check]
		if row.Check == checkAttempt && slices.Contains(cancelIsAttempt, reason) && (say == f.CancelAttempt && say != "" || f.CancelAnswer != "") {
			verdict, say, named = Met, join(f.CancelAttempt, f.CancelAnswer), true
			switch {
			case f.ClaimUnanswered:
				note = ""
			case note != "":
				say, note = say+". "+strings.ToUpper(note[:1])+note[1:], ""
			}
		}
		// 13.7 (11.11.8.5) asks the day it was expected or received.
		if verdict != Met && row.Check == checkDateReceived && reason == reasonCancelled && f.ExpectedDate {
			verdict, say = Met, SayExpectedDate
		}
		say = join(say, note)
		get := row.Get
		asSaid := ""
		noContact := false
		if row.Check == checkAttempt && verdict == Met && !f.Contact && slices.Contains(contactReasons, reason) {
			// A payment made from that day can only be disputed after it.
			if !f.PaidAt.Before(contactFrom) {
				verdict, say, noContact = NotMet, join(say, "no contact used is recorded, and the bank asks it for this payment"), true
				asSaid = say
			} else {
				say = join(say, "the bank will need the contact used for a dispute from 23 October 2027")
			}
		}
		// The request is sent: only the seller's answer is left to get.
		sent := verdict != Met && row.Check == checkAttempt && f.CancelRequested && slices.Contains(cancelIsAttempt, reason)
		if own, ok := f.Gets[row.Check]; ok && verdict != Met {
			// The file says why it is short, in place of the pack's words.
			say, get = f.Notes[row.Check], own
			if row.Check == checkDateReceived && reason == reasonCancelled {
				get += ", " + neverArrived
			}
		}
		if sent {
			say, get = "your cancel request is in your file", answerGet+". "+keepSentGet
		}
		if noContact {
			// What is short is the contact, whatever else the file holds.
			say, get = asSaid, contactGet
		}
		if file, ok := f.Files[row.Check]; ok && verdict != Met && side == sideMerchant {
			verdict, say, get = FileNamed, fileNamedSay(row.Check, file), ""
			files[row.ID] = file.Kind
		}
		r := RowAnswer{ID: row.ID, Statement: row.Statement, Verdict: verdict, Say: say, Rule: row.Rule, Answer: row.Answer,
			Named: verdict == Met && named, optional: optional}
		if verdict != Met {
			r.Get = get
		}
		a.Rows = append(a.Rows, r)
		switch {
		case optional:
		case row.Answer == "":
			a.State = worse(a.State, verdict)
		default:
			if _, seen := answers[row.Answer]; !seen {
				names, answers[row.Answer] = append(names, row.Answer), Ready
			}
			answers[row.Answer] = worse(answers[row.Answer], verdict)
		}
	}
	if len(names) > 0 {
		a.oneOf(names, answers)
	}
	if a.State == ReadyIfFiles {
		a.listFiles(files, answers)
	}
	return a
}

// listFiles names the kinds of file the side rests on: those of the rows every
// answer needs, and of the one answer that stands (the first such one).
func (a *Answer) listFiles(files, answers map[string]string) {
	chosen := ""
	for _, r := range a.Rows {
		if r.Answer != "" && answers[r.Answer] == Ready {
			chosen = r.Answer
			break
		}
		if r.Answer != "" && chosen == "" && answers[r.Answer] == ReadyIfFiles {
			chosen = r.Answer
		}
	}
	for _, r := range a.Rows {
		if kind, ok := files[r.ID]; ok && (r.Answer == "" || r.Answer == chosen) && !slices.Contains(a.Files, kind) {
			a.Files = append(a.Files, kind)
		}
	}
	a.Say = SayReadyIfFiles + strings.Join(a.Files, ", ")
}

// fileNamedSay is a file_named row's words: when the naming record was signed,
// whether a witness confirms it, and what naming it does not show.
func fileNamedSay(check string, file NamedFile) string {
	say := SayFileNamed
	if !file.SignedAt.IsZero() {
		say += "; signed " + file.SignedAt.UTC().Format(time.RFC3339Nano) + " by the seller's clock"
	}
	if file.CommittedBy.IsZero() {
		say += "; time not confirmed by anyone else"
	} else {
		say += "; a witness confirms it was committed before " + file.CommittedBy.UTC().Format(time.RFC3339Nano)
	}
	if file.AfterDispute {
		say += "; named after the dispute was opened"
	}
	if check == checkLimitedPolicy {
		say += "; it is the seller's own note and does not show the buyer saw the policy"
	}
	return say
}

// worse is a state after one more row's verdict: a row not met makes it
// missing, a row nothing can see makes it not evaluable unless it is missing, a
// row resting on an unread file makes a ready one ready only if the files show
// it.
func worse(state, verdict string) string {
	switch {
	case verdict == NotMet:
		return Missing
	case verdict == FileNamed && state == Ready:
		return ReadyIfFiles
	case verdict != Met && verdict != FileNamed && state != Missing:
		return NotEvaluable
	}
	return state
}

// oneOf joins the named answers to the rows every answer needs. One whole
// answer is enough, and then nothing is asked for the others. With none, an answer that lacks nothing the pack can see
// leaves the side not evaluable, not missing.
func (a *Answer) oneOf(names []string, answers map[string]string) {
	best := Missing
	for _, name := range names {
		switch answers[name] {
		case Ready:
			for i, r := range a.Rows {
				if r.Answer != "" && r.Answer != name {
					a.Rows[i].Get = ""
				}
			}
			if a.State == Ready {
				a.Say = SayAnswer + name
			}
			return
		case NotEvaluable:
			if best == Missing {
				best = NotEvaluable
			}
		case ReadyIfFiles:
			best = ReadyIfFiles
		}
	}
	if best == ReadyIfFiles {
		// The rows of the other answers ask for nothing more.
		chosen := ""
		for i, r := range a.Rows {
			if r.Answer != "" && chosen == "" && answers[r.Answer] == ReadyIfFiles {
				chosen = r.Answer
			}
			if r.Answer != "" && r.Answer != chosen {
				a.Rows[i].Get = ""
			}
		}
		if a.State == Ready {
			a.State = ReadyIfFiles
		}
		return
	}
	if a.State == Ready || a.State == ReadyIfFiles || best == Missing {
		a.State = best
	}
}

// SayNotCheckable is the required row's word for a side that neither holds a
// whole answer nor is seen to lack one.
const SayNotCheckable = "not checkable yet"

// OneAnswer is the pack contract's required row for a reason and side that has
// alternative answers (actionstate#3465): its requirement id and verdict. It is
// met when every row of one named answer is met, not met when each answer has a
// row the file does not meet, and otherwise not evaluable, never met. ok is
// false where the answer holds no alternative rows.
func (a Answer) OneAnswer() (r RowAnswer, ok bool) {
	states := map[string]string{}
	var names []string
	for _, row := range a.Rows {
		if row.Answer == "" || row.optional {
			continue
		}
		if _, seen := states[row.Answer]; !seen {
			names, states[row.Answer] = append(names, row.Answer), Ready
		}
		states[row.Answer] = worse(states[row.Answer], row.Verdict)
	}
	if len(names) == 0 {
		return RowAnswer{}, false
	}
	r = RowAnswer{
		ID:        "r" + strings.ReplaceAll(a.Reason, ".", "_") + "_" + a.Side + "_one_answer",
		Statement: "One whole answer is held: " + strings.Join(names, ", or "),
		Verdict:   NotMet,
	}
	for _, name := range names {
		switch states[name] {
		case Ready:
			r.Verdict, r.Say = Met, SayAnswer+name
			return r, true
		case ReadyIfFiles:
			r.Verdict, r.Say = NotEvaluable, SayFileNamed
		case NotEvaluable:
			if r.Say != SayFileNamed {
				r.Verdict, r.Say = NotEvaluable, SayNotCheckable
			}
		}
	}
	return r, true
}

// A cancelled order may never have arrived: its day is then the one expected.
const (
	checkDateReceived = "date_received"
	reasonCancelled   = "13.7"
	neverArrived      = "or, if it never did, the date you expected it"
)

func answerRow(row Row, f Facts) (verdict, say string) {
	if row.Check == checkAuthenticatedOrEarlier {
		return authenticatedOrEarlier(row, f)
	}
	switch f.Held[row.Check] {
	case Held:
		return Met, ""
	case NotOpened:
		// The words exist; nothing here can read them.
		return NotEvaluable, SayNotOpened
	case Unseen:
		if why := f.Why[row.Check]; why != "" {
			return NotEvaluable, why
		}
		return NotEvaluable, SayUnseen
	}
	return NotMet, SayNotHeld
}

// authenticatedOrEarlier is met by an authenticated payment, or by enough
// earlier undisputed purchases in the row's age window with enough matching
// identifiers of the cardholder's own. Every number is the row's: a row that
// states none cannot be answered that way.
func authenticatedOrEarlier(row Row, f Facts) (verdict, say string) {
	if f.Authentication == "authenticated" {
		return Met, ""
	}
	if f.Authentication == "" {
		say = SayNoAuth
	}
	if f.Held[row.Check] == Unseen {
		return NotEvaluable, join(say, SayUnseen)
	}
	purchases, identifiers := row.Limits["min_prior_purchases"], row.Limits["min_matching_identifiers"]
	youngest, oldest := row.Limits["min_age_days"], row.Limits["max_age_days"]
	if purchases < 1 || identifiers < 1 || youngest < 1 || oldest < youngest || f.PaidAt.IsZero() {
		return NotEvaluable, join(say, SayUnseen)
	}
	count := 0
	for _, p := range f.Earlier {
		age := f.PaidAt.Sub(p.At)
		if p.Disputed || !p.Described || !p.SameCard || p.At.IsZero() || age < days(youngest) || age > days(oldest) {
			continue
		}
		kinds := matched(p.Identifiers)
		// The rule's identifiers are the device or the network address and
		// one or more others, never two of the others.
		if len(kinds) >= identifiers && (kinds[kindDevice] || kinds[kindIPAddress]) {
			count++
		}
	}
	if count >= purchases {
		// The earlier purchases are there; this purchase's description
		// decides.
		switch f.Held[factPurchaseDescription] {
		case Held:
			return Met, ""
		case NotOpened:
			// It exists, and the file does not open it.
			return NotEvaluable, join(say, SayNotOpened)
		case Unseen:
			return NotEvaluable, join(say, SayUnseen)
		}
		return NotMet, join(say, "no description of what was bought in this purchase")
	}
	return NotMet, join(say, "not enough earlier purchases in this file that are undisputed, on the same card, described, in the date window and with matching identifiers")
}

// sourceFields are the only fields each kind is read from. A billing
// address, an update email, a handset model, part of an address and the
// address of a connection (the agent's host's, in an agent's purchase) are
// none of them.
var sourceFields = map[string][]string{
	kindDevice:            {"device", "device_id", "device.id", "checkout.device_id"},
	kindDeviceFingerprint: {"device_fingerprint", "device.fingerprint", "checkout.device_fingerprint"},
	kindIPAddress:         {"ip_address", "checkout.ip_address"},
	"account":             {"account", "account.id", "account.login_id", "login_id", "checkout.account_id"},
	"address":             {"address", "shipping_address", "delivery_address", "shipping.address", "delivery.address"},
}

// matched are the identifier kinds of one purchase that count. No field is
// listed under two kinds (a device and its fingerprint are one), so one
// source field is never two identifiers.
func matched(ids []Identifier) map[string]bool {
	kinds := map[string]bool{}
	for _, id := range ids {
		seenBy, field := strings.TrimSpace(id.SeenBy), strings.TrimSpace(id.Field)
		if !slices.Contains(identifierKinds, id.Kind) || !id.Matches || id.Owner != OwnerCardholder || seenBy == "" {
			continue
		}
		kind := id.Kind
		// A field listed under another kind of the device is still the device's.
		from := sourceFields[kind]
		if kind == kindDevice {
			from = slices.Concat(from, sourceFields[kindDeviceFingerprint])
		}
		if !slices.Contains(from, field) {
			continue
		}
		if kind == kindDeviceFingerprint {
			kind = kindDevice // one identifier, never two
		}
		kinds[kind] = true
	}
	return kinds
}

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

func join(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "; " + b
}

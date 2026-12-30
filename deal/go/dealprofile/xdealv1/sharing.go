// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/cosekey"
)

// The sharing term (actionstate#3416, PROFILE.md): who may ask for which of
// a deal's records, until when.

// RowKindSharing is the kind of a terms row that carries a sharing entry. A
// history card does not count it.
const RowKindSharing = "sharing"

// What a sharing entry may give. The set is closed: a side's private records
// are never in it.
const (
	ShareDealBook       = "deal_book"
	ShareSignedMessages = "signed_messages"
	ShareSignedInputs   = "signed_inputs"
)

// The roles a deal recognises; any other role is unchecked.
const (
	AskerAdjudicator  = "adjudicator"
	AskerCounterparty = "counterparty"
)

// AskToHolder is the `to` of an ask record of a request the holder received.
const AskToHolder = "holder"

// askSignatureDomain starts the bytes an asker signs.
const askSignatureDomain = "x-deal-v1/ask/v1"

// shareDerivations is the derivation a request names for each thing an entry
// gives.
var shareDerivations = map[string]string{
	"deal_shared_book/1":     ShareDealBook,
	"deal_shared_messages/1": ShareSignedMessages,
	"deal_shared_inputs/1":   ShareSignedInputs,
}

// Party names who may ask, or who asked: a role, or an Ed25519 key in
// lowercase hex.
type Party struct {
	Role  string `json:"role,omitzero"`
	KeyID string `json:"key_id,omitzero"`
}

// SharingEntry is one entry of an offer's sharing term. Row is the terms row
// (kind sharing) whose owed_by shares; agreement fixes the entry with the
// offer's digest, and "not met" is stated on the row.
type SharingEntry struct {
	Row   string   `json:"row"`
	Who   Party    `json:"who"`
	What  []string `json:"what"`
	Until Date     `json:"until"`
}

// AskTerm is the entry an ask cites. It is a pointer: what an ask is inside
// is read from the entries (MatchAsk).
type AskTerm struct {
	Row string `json:"row"`
}

// AskSigningBytes are what an asker's key signs: the domain, a zero byte and
// the request digest in lowercase hex.
func AskSigningBytes(requestDigest string) []byte {
	return append(append([]byte(askSignatureDomain), 0), requestDigest...)
}

// SharedAsk is what MatchAsk reads.
type SharedAsk struct {
	DealID string
	// Offer is the agreed offer's body.
	Offer ProposeBody
	// Holder is the holder's role in the deal. An entry is the holder's to
	// answer only when its row is owed by that role.
	Holder string
	// Counterparty and Adjudicator are the keys the agreement names, "" when
	// it names none.
	Counterparty, Adjudicator string
	Ask                       AskBody
	// At is the ask record's time.
	At string
	// Request is the request document's bytes, whose SHA-256 the ask names.
	Request []byte
	// Named are the times of the named records that have happened; one not
	// given reads as its latest date.
	Named map[string]string
}

// AskMatch is what an ask is inside. Result is inside, unchecked or outside.
// Rows are the sharing rows whose entry covers a checked asker, the thing
// asked and the time, in the term's order; only those can be stated not met
// on this ask. UncheckedRows cover it for a role nothing checks: the holder's
// agent does not answer on those without asking its person. Reason says why
// an outside ask is outside.
type AskMatch struct {
	Result        string
	Rows          []string
	UncheckedRows []string
	Reason        string
}

// The results of MatchAsk.
const (
	AskInside    = "inside"
	AskUnchecked = "unchecked"
	AskOutside   = "outside"
)

// Reasons an ask is inside no entry.
const (
	AskRequestMismatch    = "request_mismatch"
	AskNoSuchSubject      = "no_such_subject"
	AskUnsupported        = "derivation_unsupported"
	AskUnauthenticated    = "request_unauthenticated"
	AskNotCovered         = "not_covered"
	AskEntryNoLongerHolds = "expired"
)

// MatchAsk reads an ask against the deal's sharing term. A role with a key
// (the counterparty, or a key the entry names) is that asker only with its
// signature over the request digest; the adjudicator is recognised as
// before; any other role, and a counterparty with no key, is unchecked.
func MatchAsk(a SharedAsk) AskMatch {
	sum := sha256.Sum256(a.Request)
	digest := hex.EncodeToString(sum[:])
	// Members are read by their exact names, as the other readers read them.
	var req map[string]any
	d := json.NewDecoder(bytes.NewReader(a.Request))
	d.UseNumber()
	if digest != a.Ask.Request.Digest || checkText(a.Request) != nil || !json.Valid(a.Request) || d.Decode(&req) != nil || req == nil {
		return AskMatch{Result: AskOutside, Reason: AskRequestMismatch}
	}
	subject, _ := req["subject"].(map[string]any)
	if correlation, _ := subject["correlation"].(string); a.DealID == "" || correlation != a.DealID {
		return AskMatch{Result: AskOutside, Reason: AskNoSuchSubject}
	}
	derivation, _ := req["derivation"].(string)
	what, ok := shareDerivations[derivation]
	if !ok {
		return AskMatch{Result: AskOutside, Reason: AskUnsupported}
	}
	asker := Party{}
	if a.Ask.Asker != nil {
		asker = *a.Ask.Asker
	}
	signed := signedBy(asker.KeyID, a.Ask.Signature, digest)
	out := AskMatch{}
	var unauthenticated, expired bool
	for _, e := range a.Offer.Sharing {
		held := slices.ContainsFunc(a.Offer.TermsRows.Rows, func(r Row) bool { return r.ID == e.Row && r.OwedBy == a.Holder })
		if !held || !slices.Contains(e.What, what) {
			continue
		}
		key, unchecked := e.Who.KeyID, false
		if key == "" {
			if asker.Role != e.Who.Role {
				continue
			}
			// The signature does not cover the role: a key counts for a role
			// only when the agreement gives that role that key.
			switch e.Who.Role {
			case AskerAdjudicator:
				if asker.KeyID != "" && asker.KeyID != a.Adjudicator {
					unauthenticated = true
					continue
				}
				if a.Adjudicator == "" {
					continue
				}
			case AskerCounterparty, otherSide(a.Holder):
				key, unchecked = a.Counterparty, a.Counterparty == ""
			case a.Holder:
				// No asker holds the holder's own role.
				if asker.KeyID != "" {
					unauthenticated = true
					continue
				}
				unchecked = true
			default:
				unchecked = true
			}
		} else if asker.KeyID != key {
			continue
		}
		if key != "" && (asker.KeyID != key || !signed) {
			unauthenticated = true
			continue
		}
		if !until(e.Until, a.Offer.TermsRows.Named, a.Named, a.At) {
			expired = true
			continue
		}
		if unchecked {
			out.UncheckedRows = append(out.UncheckedRows, e.Row)
		} else {
			out.Rows = append(out.Rows, e.Row)
		}
	}
	switch out.Result = AskOutside; {
	case len(out.Rows) > 0:
		out.Result = AskInside
	case len(out.UncheckedRows) > 0:
		out.Result = AskUnchecked
	case unauthenticated:
		out.Reason = AskUnauthenticated
	case expired:
		out.Reason = AskEntryNoLongerHolds
	default:
		out.Reason = AskNotCovered
	}
	return out
}

// otherSide is the role across from holder.
func otherSide(holder string) string {
	if holder == RoleBuyer {
		return RoleSeller
	}
	return RoleBuyer
}

// signedBy reports that signature is key's Ed25519 signature of the ask.
func signedBy(key, signature, digest string) bool {
	k, err1 := hex.DecodeString(key)
	s, err2 := hex.DecodeString(signature)
	return err1 == nil && err2 == nil &&
		cosekey.Verify(cosekey.Key{Kty: cosekey.KtyOKP, Pub: k}, cosekey.AlgEdDSA, AskSigningBytes(digest), s)
}

// until reports that at is not after d. A date after a named record counts
// from that record's time; while it has not happened, and when it happened
// after its latest date, from the latest date the offer states for it, so an
// entry never stays open for want of an event.
func until(d Date, named map[string]Named, happened map[string]string, at string) bool {
	from, seconds := d.At, int64(0)
	if d.After != "" {
		var ok bool
		from, ok = happened[d.After]
		if latest := named[d.After].Latest; !ok || from > latest {
			from = latest
		}
		if d.Seconds != nil {
			seconds = *d.Seconds
		}
	}
	// The times are compared as times: an end past the year 9999 has no
	// spelling.
	t, err1 := time.Parse(time.RFC3339, at)
	end, err2 := time.Parse(time.RFC3339, from)
	return err1 == nil && err2 == nil && !t.After(end.Add(time.Duration(seconds)*time.Second))
}

// DistinctAsks is, for each ask, the index of the record that stands for it,
// in order: asks of the same asker (its key and role) with the same request
// digest are one ask. A record whose signature checks under its key stands
// before one whose signature does not; among those that count, the earliest
// by its time (at[i] is asks[i]'s record time). A record that names another
// role or key is another ask, so it hides none.
func DistinctAsks(asks []AskBody, at []string) []int {
	type standing struct {
		i      int
		signed bool
		at     time.Time
	}
	best := map[[3]string]standing{}
	for i, a := range asks {
		var p Party
		if a.Asker != nil {
			p = *a.Asker
		}
		k := [3]string{p.KeyID, p.Role, a.Request.Digest}
		t, _ := time.Parse(time.RFC3339, at[i])
		next := standing{i: i, signed: signedBy(p.KeyID, a.Signature, a.Request.Digest), at: t}
		old, ok := best[k]
		if !ok || next.signed && !old.signed || next.signed == old.signed && next.at.Before(old.at) {
			best[k] = next
		}
	}
	var out []int
	for _, v := range best {
		out = append(out, v.i)
	}
	slices.Sort(out)
	return out
}

// checkSharing refuses a term whose entries and sharing rows do not pair up.
func checkSharing(entries []SharingEntry, tr TermsRows) error {
	bad := func(format string, args ...any) error { return stageErr(StageRecord, format, args...) }
	rows := map[string]bool{}
	for _, r := range tr.Rows {
		if r.Kind == RowKindSharing {
			rows[r.ID] = true
		}
	}
	for _, e := range entries {
		if !rows[e.Row] {
			return bad("a sharing entry names a row of kind sharing that has no other entry: %s", e.Row)
		}
		delete(rows, e.Row)
		if (e.Who.Role == "") == (e.Who.KeyID == "") {
			return bad("a sharing entry names a role or a key, one of them")
		}
		if e.Until.After != "" {
			if _, ok := tr.Named[e.Until.After]; !ok {
				return bad("a sharing entry hangs on %s, which is not named", e.Until.After)
			}
		}
	}
	if len(rows) > 0 {
		return bad("every row of kind sharing has its entry")
	}
	return nil
}

// checkSharingLimits refuses a sharing limit that does not say to whom, what
// and until when.
func checkSharingLimits(limits []SharingLimit) error {
	for _, l := range limits {
		if (l.Who.Role == "") == (l.Who.KeyID == "") {
			return stageErr(StageRecord, "a sharing limit names a role or a key, one of them")
		}
		if len(l.What) == 0 {
			return stageErr(StageRecord, "a sharing limit says what may be shared")
		}
		if t, err := time.Parse(time.RFC3339, l.Latest); err != nil || t.UTC().Format(time.RFC3339) != l.Latest || t.Year() < 1 {
			return stageErr(StageRecord, "a sharing limit's latest is not an instant: %q", l.Latest)
		}
	}
	return nil
}

// statedSharing is a list as a person confirmed or first set it; one with
// nothing in it is nil.
func statedSharing(list []SharingLimit) []SharingLimit {
	if len(list) == 0 {
		return nil
	}
	return slices.Clone(list)
}

// sharingWithin is the part of asked that is inside limits: for each item of
// asked and each of limits with the same who, what both name and the earlier
// latest. A list with nothing in it is nil.
func sharingWithin(limits, asked []SharingLimit) []SharingLimit {
	var out []SharingLimit
	for _, a := range asked {
		for _, l := range limits {
			if a.Who != l.Who {
				continue
			}
			what := slices.DeleteFunc(slices.Clone(a.What), func(w string) bool { return !slices.Contains(l.What, w) })
			if len(what) == 0 {
				continue
			}
			latest := a.Latest
			if after(a.Latest, l.Latest) {
				latest = l.Latest
			}
			one := SharingLimit{Who: a.Who, What: what, Latest: latest}
			if !slices.ContainsFunc(out, func(o SharingLimit) bool { return sameJSON(o, one) }) {
				out = append(out, one)
			}
		}
	}
	return out
}

// after says the instant a is later than b; an unreadable one is.
func after(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)
	return errA != nil || errB != nil || ta.After(tb)
}

// insideSharing says one item of limits covers who, what and latest.
func insideSharing(who Party, what []string, latest string, limits []SharingLimit) bool {
	return slices.ContainsFunc(limits, func(l SharingLimit) bool {
		return l.Who == who && !after(latest, l.Latest) &&
			!slices.ContainsFunc(what, func(w string) bool { return !slices.Contains(l.What, w) })
	})
}

// SharingInForce is the sharing limit in force at the end of a deal's journal
// records (CheckJournal's walk); nil means the agent promises nothing.
func SharingInForce(journal []Record) ([]SharingLimit, error) {
	w, err := walkJournal(journal)
	if err != nil {
		return nil, err
	}
	return w.sharing, nil
}

// SharingOutside are the entries of an offer's sharing term that role would
// owe and that no item of limits covers: an entry is inside when one item has
// the same who, all of its what, and a latest not before the last instant the
// entry can still be open. An entry that runs from a record for which the
// terms state no latest date is not inside.
func SharingOutside(entries []SharingEntry, tr TermsRows, role string, limits []SharingLimit) []SharingEntry {
	var out []SharingEntry
	for _, e := range entries {
		if !slices.ContainsFunc(tr.Rows, func(r Row) bool { return r.ID == e.Row && r.OwedBy == role }) {
			continue
		}
		if last, ok := latestOpen(e.Until, tr); !ok || !insideSharing(e.Who, e.What, last, limits) {
			out = append(out, e)
		}
	}
	return out
}

// latestOpen is the last instant a row date can fall on, if the terms bound it.
func latestOpen(d Date, tr TermsRows) (string, bool) {
	if d.At != "" {
		return d.At, true
	}
	named, ok := tr.Named[d.After]
	if !ok || named.Latest == "" {
		return "", false
	}
	at, err := time.Parse(time.RFC3339, named.Latest)
	if err != nil {
		return "", false
	}
	var seconds int64
	if d.Seconds != nil {
		seconds = *d.Seconds
	}
	return at.Add(time.Duration(seconds) * time.Second).UTC().Format(time.RFC3339), true
}

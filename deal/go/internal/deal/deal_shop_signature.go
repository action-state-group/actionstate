// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/go/store/adapter"
	"github.com/action-state-group/capsule-evidence/go/store/adapter/ucp"
)

// Whether the shop itself signed its answer over UCP (actionstate#4577), worked
// out from the sealed bytes each time the buyer's own report is made. Nothing
// about it is sealed, and it says nothing of the order or the payment.

// The reasons a signature could not be checked. None repeats a value of the shop's.
const (
	sigNoList     = "no list of the shop's signing keys was kept"
	sigNoKey      = "the shop's kept list names no such key"
	sigNotKept    = "it covers something that was not kept"
	sigNotCovered = "it does not cover the whole answer"
	sigKind       = "it is of a kind this tool does not read"
	sigUnreadable = "its fields cannot be read"
)

// The reader tells these cases apart in its text alone. mismatched are the texts
// of a signature that is not the answer's; any text neither list has is
// sigUnreadable, never a mismatch.
var (
	sigMismatched = []string{"digest_mismatch: ", "signature_invalid: the signature does not verify "}
	sigReasons    = []struct{ text, reason string }{
		{"covered but not kept: ", sigNotKept},
		{"signature_invalid: ", sigNotCovered}, // the one other: a part is not covered
		{"key_not_found: ", sigNoKey},
		{"no key set was retained", sigNoList},
		{"the tag is not one ", sigKind},
		{"component ", sigKind},
		{"derived component ", sigKind},
		{"kid ", sigKind},
		{"the key's curve ", sigKind},
		{"the alg parameter ", sigKind},
	}
)

// shopKeptAnswer is whether the step is an answer deal shop kept itself: deal
// note refuses its words.
func shopKeptAnswer(se sealedEvent, how string) bool {
	e := se.Event.Evidence
	return e != nil && e.Source == wrappedSource && e.Wrapped != nil && shopAbout.MatchString(e.About) && strings.HasPrefix(e.Detail, how)
}

// shopKeptWhere is the address and the day in a kept answer's words.
func shopKeptWhere(e *dealEvidence) (address, day string) {
	rest, at, _ := strings.Cut(e.About, ", received ")
	if t, err := time.Parse(time.RFC3339, at); err == nil {
		day = t.Local().Format("2 January 2006")
	}
	_, rest, _ = strings.Cut(rest, ": GET ")
	address, _, _ = strings.Cut(rest, ", HTTP ")
	return address, day
}

// shopSignatureLines say whether the newest kept answer on the checkout or the
// order is signed. An answer kept without its status line, as released versions
// did, gets no line.
func shopSignatureLines(events []sealedEvent) []string {
	if e, before := shopReported(events); e != nil {
		return []string{shopSignatureLine(e, before)}
	}
	return nil
}

// shopReported is the answer that line is about, and the steps before it.
func shopReported(events []sealedEvent) (*dealEvidence, []sealedEvent) {
	for i, se := range slices.Backward(events) {
		if !shopKeptAnswer(se, shopKeptBy) {
			continue
		}
		e := se.Event.Evidence
		if w := e.Wrapped; w.Type != shopTypeCheckout && w.Type != shopTypeOrder || !strings.HasPrefix(string(w.Headers), "HTTP/") {
			continue
		}
		return e, events[:i]
	}
	return nil, nil
}

// shopSigned is whether an answer's kept headers hold a signature, whatever it
// is worth.
func shopSigned(head string) bool {
	return strings.Contains(head, "\r\nSignature: ") || strings.Contains(head, "\r\nSignature-Input: ")
}

func shopSignatureLine(e *dealEvidence, before []sealedEvent) string {
	_, day := shopKeptWhere(e)
	said := "The shop's answer, kept on " + day + ", "
	head := string(e.Wrapped.Headers)
	if !shopSigned(head) {
		// UCP 2026-04-08, "Response Signing" of the checkout over REST and MCP:
		// OPTIONAL, and RECOMMENDED for complete; no call requires one.
		return said + "was not signed. UCP does not require a signature on this kind of answer."
	}
	keys, address, listed := shopSigningKeys(before)
	policy := adapter.TrustPolicy{}
	if keys != nil {
		policy.KeySets = map[string]json.RawMessage{ucp.KeySetName: keys}
	}
	reason := sigUnreadable
	row, ok := adapter.FindCheck(ucp.Adapter{}.Check(append([]byte(head+"\r\n\r\n"), e.Wrapped.Object...), policy), ucp.PropResponseSignature)
	if ok {
		if row.Status == adapter.Pass {
			signed := said + "carries a signature made with a key listed at " + address + " on " + listed + ". The signature covers the answer only. It does not show when the answer was signed or which request it answers, and it says nothing about the order or the payment."
			if shopRanHere(e.About) || shopRanHere(address) {
				signed += " This shop ran on this computer; it isn't a shop on the internet."
			}
			return signed
		}
		why := row.Detail
		if rest, labelled := strings.CutPrefix(why, "signature "); labelled {
			_, why, _ = strings.Cut(rest, ": ")
		}
		is := func(text string) bool { return strings.HasPrefix(why, text) }
		if slices.ContainsFunc(sigMismatched, is) {
			return said + "has a signature that does not match it. The answer or the signature is not what the key signed."
		}
		for _, r := range sigReasons {
			if is(r.text) {
				reason = r.reason
				break
			}
		}
	}
	return said + "has a signature that this tool could not check: " + reason + "."
}

// shopRanHere is whether the first address in said is one of this computer.
func shopRanHere(said string) bool {
	_, rest, _ := strings.Cut(said, "://")
	return isTestShop("http://" + rest[:strings.IndexAny(rest+"/", "/#,")])
}

// shopSigningKeys are the signing_keys of the newest profile kept before the
// answer that names the interface, as a key set, with the address and the day
// it was read. The member keys is only a mirror of them, and is not read.
func shopSigningKeys(before []sealedEvent) (keys json.RawMessage, address, day string) {
	for _, se := range slices.Backward(before) {
		if !shopKeptAnswer(se, shopReadHow+shopFoundUCP+", ") || !shopAnswered(se.Event.Evidence) {
			continue
		}
		e := se.Event.Evidence
		address, day = shopKeptWhere(e)
		parts := strings.SplitN(address, "/", 4)
		if len(parts) < 4 {
			continue
		}
		if _, _, err := readUCPProfile(strings.Join(parts[:3], "/"), e.Wrapped.Object, true); err != nil {
			continue
		}
		var p struct {
			Keys json.RawMessage `json:"signing_keys"`
		}
		if json.Unmarshal(e.Wrapped.Object, &p) == nil && len(p.Keys) > 0 && string(p.Keys) != "null" {
			keys, _ = json.Marshal(map[string]json.RawMessage{"keys": p.Keys})
		}
		return keys, address, day
	}
	return nil, "", ""
}

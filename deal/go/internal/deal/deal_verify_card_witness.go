// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/actionstate/engine/go/admission"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
)

// cardAnchorVia names the receipts cardAnchorWitnessClaim reports.
const cardAnchorVia = "card_anchor"

// cardAnchorWitnessClaim checks a History card bundle's
// x-standard-history-anchor-witness/v0 block (shAnchorWitness): the one cll
// witness receipt it carries covers the checkpoint the card is as of, and
// that checkpoint is the one the card's signed payload names. present is
// false when the bundle carries no such block. In order:
//
//  0. the bundle is no deal copy: it carries no deal section and no cadence
//     chain under any name (u219: no witness evidence in a deal copy, and a
//     cadence chain would put two witness claims on one bundle);
//  1. the bundle's own checkpoint verified (statement non-nil);
//  2. the root record is the plugin's History card Capsule, signed, with its
//     disclosed payload matching its seal, and the payload is a card of a
//     derivation the plugin writes;
//  3. the payload's anchor is the block's as_of.anchor;
//  4. as_of.checkpoint hashes to that anchor, verifies, and is signed by the
//     key that signed the bundle's own checkpoint (the profile's checkpoint
//     key signs both the shelf and the card's log), so a card cannot borrow
//     another holder's witnessed checkpoint;
//  5. exactly one receipt, which AAC's verifier checks against that
//     checkpoint under the directory (its leaf is derived from the
//     checkpoint, not the anchor).
//
// No step passes on a failure: each is a named finding.
func cardAnchorWitnessClaim(value map[string]interface{}, result aacbundle.VerificationResult, signatures map[string]string, statement []byte, directory *witness.Directory) (aacbundle.ClaimResult, []map[string]any, bool) {
	exts, _ := value["extensions"].(map[string]interface{})
	block, present := exts[shAnchorWitnessExtension]
	if !present {
		return aacbundle.ClaimResult{}, nil, false
	}
	fail := func(finding string) (aacbundle.ClaimResult, []map[string]any, bool) {
		return aacbundle.ClaimResult{Status: "fail", Findings: []string{finding}}, []map[string]any{}, true
	}
	_, v0 := exts[DealProfile]
	_, v1 := exts[DealProfileV1]
	if v0 || v1 || CadenceChainOf(value) != nil {
		return fail("card_anchor_witness_in_deal_copy")
	}
	if statement == nil {
		return aacbundle.ClaimResult{Status: "withheld", Findings: []string{"checkpoint_unverified"}}, []map[string]any{}, true
	}
	own, err := checkpoint.ParseRecord(statement)
	if err != nil {
		return fail("card_checkpoint_malformed")
	}

	card, ok := bundleCard(value, result, signatures)
	if !ok {
		return fail("card_unverified")
	}
	if derivation, _ := card["derivation"].(string); !slices.Contains(shCardDerivations, derivation) {
		return fail("card_unverified")
	}

	sh, _ := exts[shExtension].(map[string]interface{})
	asOf, _ := sh["as_of"].(map[string]interface{})
	anchor, _ := card["anchor"].(string)
	if anchor == "" || asOf["anchor"] != anchor {
		return fail("card_anchor_mismatch")
	}
	text, _ := asOf["checkpoint"].(string)
	anchored, err := hex.DecodeString(text)
	sum := sha256.Sum256(anchored)
	if err != nil || hex.EncodeToString(sum[:]) != anchor {
		return fail("card_anchor_checkpoint_mismatch")
	}
	if _, err = cli.SignedCheckpoint(anchored); err != nil {
		return fail("card_anchor_checkpoint_signature_invalid")
	}
	record, err := checkpoint.ParseRecord(anchored)
	if err != nil {
		return fail("card_anchor_checkpoint_malformed")
	}
	if record.KeyID != own.KeyID {
		return fail("card_anchor_checkpoint_signer_differs")
	}

	b, _ := block.(map[string]interface{})
	entries, isList := b["witnesses"].([]interface{})
	if len(b) != 1 || !isList || len(entries) != 1 {
		return fail("card_anchor_witness_malformed")
	}
	claim, receipts := receiptsClaim(entries, anchored, directory, cardAnchorVia)
	return claim, receipts, true
}

// A shop's served History card (docs/design/retail-rules-pack.md section 5,
// evidencebook#1715 acceptance point 7). A shop answers with two files: its
// signed answer, whose artifact is the card, and beside it the checkpoint the
// card is as of with the witness receipt for it (cardAnchorFile). A buyer
// ties the answer to the shop by the key the shop's own website publishes
// (AAC docs/interop/ucp-extension.md section 14), and takes its time only
// from a receipt by a witness the buyer trusts (section 13.2), never from the
// shop's own statement.

// cardAnchorSuffix is added to the answer's file name for the file `deal
// respond` writes beside it.
const cardAnchorSuffix = ".anchor.json"

// cardAnchorFile is the checkpoint a served card is as of and its receipt, in
// the two blocks a card bundle carries them in: the as_of of
// x-standard-history/v0 and x-standard-history-anchor-witness/v0. The second
// result is what the shop is told of the file.
func cardAnchorFile(h standardHistoryCard, directory witness.Directory) ([]byte, string, error) {
	asOf := shAsOfBlock(h)
	_, receipt := asOf["receipts"]
	out := map[string]interface{}{shExtension: map[string]interface{}{"as_of": asOf}}
	block, leftOut := shAnchorWitness(h, directory)
	if block != nil {
		out[shAnchorWitnessExtension], receipt = block, true
	}
	note := "the checkpoint this card is as of and its witness receipt are in a second file beside the answer, its name plus " + cardAnchorSuffix + ": send both, since the one who asked cannot tell the card's age without it"
	if !receipt {
		why, next := "no witness receipt is held for the checkpoint this card is as of", "Once a witness has stamped it (`deal tick`), answer again"
		if leftOut {
			why, next = "the witness receipt held for the checkpoint this card is as of does not verify against the witness this profile pins, so it is left out", "Check the witness this profile pins; a later checkpoint needs a receipt that verifies"
		}
		note = why + ". The one who asked cannot tell the card's age and may not accept it: a retail buyer's rules do not. The second file beside the answer (its name plus " + cardAnchorSuffix + ") holds the checkpoint alone. " + next
	}
	raw, err := json.Marshal(out)
	return raw, note, err
}

// The states of a card a shop showed.
const (
	servedCardVerified = "verified"
	// servedCardFailed is an answer whose signature, digest or card does not
	// check, or one signed by a key the shop does not publish.
	servedCardFailed = "failed"
	// servedCardUntied is one that could not be checked: it limits this
	// order, and is never held against the shop (Sherlock2, #1715).
	servedCardUntied = "untied"
	// servedCardUnread is a buyer's card a seller cannot use, which counts
	// as no card (actionstate#3586).
	servedCardUnread = "not_read"
)

// servedCard is what a buyer read of a card a shop showed.
type servedCard struct {
	// anchor is the digest of the checkpoint the answer says the card is as of.
	anchor string
	// signed is whether the answer verifies under the key it names.
	signed bool
	State  string `json:"state"`
	// Unreached is an untied card whose only open question is the shop's
	// website, which gave no answer: it can be asked again.
	Unreached bool `json:"unreached,omitempty"`
	// Reason says why the card is not verified, or which card rows a verified
	// one did not pass; "" otherwise.
	Reason string `json:"reason,omitempty"`
	// Digest is the SHA-256 of the card's octets.
	Digest string `json:"digest,omitempty"`
	// Responder is the key that signed the answer.
	Responder string `json:"responder,omitempty"`
	// ClaimsRaised counts the claims a buyer's tied card says they raised.
	ClaimsRaised *admission.Raised `json:"claims_raised,omitempty"`
	// `deal admission check-card` seals nothing and reports here the time it
	// judged at (--at, which may be past), not when the file was read.
	// ReadAt orders the cards a shop showed across deals (failedCardHeld).
	ReadAt time.Time `json:"read_at"`

	bands         []admission.BandCount
	disputes      *admission.Disputes
	witness       string
	witnessedTime time.Time
}

// cardNotTied is what a person is told of a card that could not be checked.
const cardNotTied = "this card could not be tied to the shop"

// cardCounts reads a card's dispute tally by its derivation. A derivation
// with no reader here is not one this plugin can check.
var cardCounts = map[string]func([]byte) ([]admission.BandCount, *admission.Disputes, error){
	standardhistory.Derivation:  admission.StandardHistoryCounts,
	standardhistory.Derivation3: admission.StandardHistory3Counts,
	standardhistory.Derivation5: admission.StandardHistory5Counts,
	standardhistory.Derivation6: admission.StandardHistory6Counts,
	standardhistory.Derivation7: admission.StandardHistory7Counts,
	standardhistory.Derivation8: admission.StandardHistory8Counts,
}

// readServedCard checks the answer a shop served, offline first and then
// against the keys the shop's own website publishes. domain is the shop's own
// domain as the opening names it, "" when it names none or a marketplace's.
// It returns an error only for a file that is no card at all: a signed
// refusal.
func readServedCard(ctx context.Context, raw, anchor []byte, domain string, trusted [][2]string) (servedCard, error) {
	card, sound, err := checkServedCard(raw)
	if err != nil || !sound {
		return card, err
	}
	untied := func(why string) (servedCard, error) {
		return servedCard{State: servedCardUntied, Reason: cardNotTied + ": " + why}, nil
	}
	if domain == "" {
		return untied("the deal's opening names no website of the shop's own")
	}
	keys, err := shopRecordKeys(ctx, domain)
	if errors.As(err, &siteUnreached{}) {
		card.State, card.Unreached, card.Reason = servedCardUntied, true, cardNotTied+": "+err.Error()
		card.witness, card.witnessedTime, _ = cardWitnessedAt(card.anchor, anchor, trusted)
		return card, nil
	}
	if err != nil {
		return untied(err.Error())
	}
	if !slices.Contains(keys, card.Responder) {
		card.State, card.Reason = servedCardFailed, "the answer is signed by a key "+domain+" does not publish"
		return card, nil
	}
	card.State = servedCardVerified
	card.witness, card.witnessedTime, card.Reason = cardWitnessedAt(card.anchor, anchor, trusted)
	return card, nil
}

// isHistoryReply says whether a file is a History answer or refusal at all,
// signed by anyone or not checking out. One that is neither was never a card.
func isHistoryReply(raw []byte) bool {
	_, err := evidencerequest.ParseReply(evidencerequest.Message{Octets: raw, MediaType: evidencerequest.MediaTypeJSON})
	return err == nil
}

// cardNotReadLine says why a file given with --card was not read, and which
// file to ask the shop for.
const cardNotReadLine = "The file given with --card is not a History answer, so it was not read as a card. Ask the shop for the signed answer to your History request, " + cardFileToAskFor

// cardFileToAskFor names the file a rules check reads, in the words the card
// command uses too.
const cardFileToAskFor = "the file its `deal respond` writes, not the file of `deal standard-history card` or a History page."

// checkServedCard checks what a served answer and its card show on their own,
// whoever they are from. sound is whether nothing failed, so who the card is of
// is the next question; when it is false the card says why.
func checkServedCard(raw []byte) (servedCard, bool, error) {
	untied := func(why string) (servedCard, bool, error) {
		return servedCard{State: servedCardUntied, Reason: cardNotTied + ": " + why}, false, nil
	}
	reply, err := evidencerequest.ParseReply(evidencerequest.Message{Octets: raw, MediaType: evidencerequest.MediaTypeJSON})
	if err != nil {
		return untied("the file is not a History answer")
	}
	if reply.Refusal != nil {
		return servedCard{}, false, cli.InputError("--card is the shop's signed refusal (" + reply.Refusal.Reason + "), not a History card: a shop that shows no card is admitted without --card")
	}
	e := reply.Envelope
	if e.Profile != evidencerequest.ProfileID {
		return untied("the answer is of profile " + e.Profile + ", not " + evidencerequest.ProfileID)
	}
	card := servedCard{Digest: e.ArtifactDigest, Responder: e.Responder, anchor: e.Anchor.Digest}
	failed := func(why string) (servedCard, bool, error) {
		card.State, card.Reason = servedCardFailed, why
		return card, false, nil
	}
	if err := e.Verify(); err != nil {
		return failed("the answer does not verify under the key it names")
	}
	card.signed = true
	counts, ok := cardCounts[e.Derivation]
	if !ok || e.Subject.Kind != evidencerequest.SubjectFullHistory {
		card.State, card.Reason = servedCardUntied, cardNotTied+": the answer is not a full History card this capsulectl-deal reads ("+e.Derivation+")"
		return card, false, nil
	}
	// The policy, the deal entries and the stream's start do not travel with
	// an answer, so the properties that need them are not checked. Every one
	// that is must pass.
	properties, err := standardhistory.CheckAs(e.Derivation, e.Artifact, nil, nil, nil)
	if err != nil {
		return servedCard{}, false, err
	}
	for _, name := range []string{"card_form", "counts_integral", "denominator"} {
		if properties[name] != standardhistory.Pass {
			return failed("the card does not check (" + name + ")")
		}
	}
	for name, status := range properties {
		if status == standardhistory.Fail {
			return failed("the card does not check (" + name + ")")
		}
	}
	if card.bands, card.disputes, err = counts(e.Artifact); err != nil {
		return failed("the card's counts cannot be read")
	}
	var names struct {
		Anchor string `json:"anchor"`
	}
	if json.Unmarshal(e.Artifact, &names) != nil || names.Anchor != e.Anchor.Digest {
		return failed("the card is not as of the checkpoint its answer names")
	}
	return card, true, nil
}

// cardStatement is the signed checkpoint that came with a card, given in hex,
// once it is the one the card is as of and verifies; or why not.
func cardStatement(anchor, given string) ([]byte, string) {
	statement, err := hex.DecodeString(given)
	if err != nil || cli.BytesDigest(statement) != anchor {
		return nil, "the checkpoint given with the card is not the one the card is as of"
	}
	if _, err := cli.SignedCheckpoint(statement); err != nil {
		return nil, "the checkpoint given with the card does not verify"
	}
	return statement, ""
}

// cardHolder is who a card must be of: the other side's record key and the
// checkpoint key and shelf log its agreement names.
type cardHolder struct{ recordKey, checkpointKey, shelfLogID string }

const cardNotTiedToBuyer = "this card could not be tied to the buyer"

// readBuyerCard checks the answer a buyer served to a seller. The card is the
// buyer's only when the answer, which carries the card's content, is signed by
// the record key of their agreement and the card's checkpoint verifies under
// that agreement's checkpoint_key and shelf_log_id: the checkpoint alone does
// not bind the content, since any signer can put another card beside it. A
// card not tied this way says nothing about them, whatever else it shows.
func readBuyerCard(raw, anchor []byte, holder cardHolder, trusted [][2]string, now time.Time) (servedCard, error) {
	card, sound, err := checkServedCard(raw)
	if err != nil {
		return card, err
	}
	untied := func(why string) (servedCard, error) {
		return servedCard{State: servedCardUntied, Reason: cardNotTiedToBuyer + ": " + why, Digest: card.Digest, Responder: card.Responder}, nil
	}
	if !card.signed {
		return untied("the file is not a signed History answer that verifies")
	}
	if card.Responder != holder.recordKey {
		return untied("the answer is not signed by the record key of the buyer's agreement")
	}
	var file map[string]json.RawMessage
	var block struct {
		AsOf struct {
			Checkpoint string `json:"checkpoint"`
		} `json:"as_of"`
	}
	if json.Unmarshal(anchor, &file) != nil || json.Unmarshal(file[shExtension], &block) != nil {
		return untied("no checkpoint came with the card (--card-anchor)")
	}
	statement, why := cardStatement(card.anchor, block.AsOf.Checkpoint)
	if why != "" {
		return untied(why)
	}
	signed, err := witness.ParseSignedCheckpoint(statement)
	if err != nil || signed.KeyID != holder.checkpointKey || signed.LogID != holder.shelfLogID {
		return untied("the card's checkpoint is not of the log and key the buyer's agreement names")
	}
	if card.disputes != nil {
		card.ClaimsRaised = card.disputes.Raised
	}
	// A card must never cost a buyer more than showing none, so one the
	// rules cannot use counts as none, with the reason; one that reads and
	// states something bad is for the pack's rows.
	unread := func(why string) (servedCard, error) {
		card.State, card.Reason = servedCardUnread, "this card was not read: "+why
		return card, nil
	}
	switch {
	case !sound:
		return unread(card.Reason)
	case card.disputes == nil || card.disputes.Decided == nil:
		return unread("it does not say how the disputes about the buyer were decided")
	case card.ClaimsRaised == nil:
		return unread("it does not say which claims the buyer raised")
	}
	witness, witnessed, why := cardWitnessedAt(card.anchor, anchor, trusted)
	switch {
	case witnessed.IsZero():
		return unread(why)
	case witnessed.After(now):
		return unread("it was witnessed at " + witnessed.Format(time.RFC3339) + ", after the time of this order")
	case now.Sub(witnessed) > sellerCardMaxAge:
		return unread("it was last witnessed at " + witnessed.Format(time.RFC3339) + ", not within the 7 days before this order")
	}
	card.State, card.witness, card.witnessedTime = servedCardVerified, witness, witnessed
	return card, nil
}

// sellerCardMaxAge is how old a buyer's card may be and still count, the
// selling pack's card-fresh.
const sellerCardMaxAge = 7 * 24 * time.Hour

// cardWitnessedAt is the earliest time a trusted witness (an endpoint and its key) registered the
// checkpoint a card is as of, read from the file served beside the card, and
// that witness; or why there is none. The file is unsigned: the checkpoint is
// tied to the card by the anchor the shop signed, and the receipt to the
// checkpoint.
func cardWitnessedAt(anchor string, raw []byte, trusted [][2]string) (string, time.Time, string) {
	none := func(why string) (string, time.Time, string) {
		return "", time.Time{}, why + ", so its age is not known"
	}
	if raw == nil {
		return none("no checkpoint and witness receipt came with the card (--card-anchor)")
	}
	var file map[string]json.RawMessage
	var block struct {
		AsOf struct {
			Checkpoint string   `json:"checkpoint"`
			Receipts   []string `json:"receipts"`
		} `json:"as_of"`
	}
	if json.Unmarshal(raw, &file) != nil || json.Unmarshal(file[shExtension], &block) != nil {
		return none("the file given with the card holds no checkpoint")
	}
	statement, why := cardStatement(anchor, block.AsOf.Checkpoint)
	if why != "" {
		return none(why)
	}
	name, at, registered := "", time.Time{}, false
	take := func(who string, seconds *int64) {
		if seconds == nil {
			return
		}
		if t := time.Unix(*seconds, 0).UTC(); name == "" || t.Before(at) {
			name, at = who, t
		}
	}
	// A cll witness's receipt, in the entry form a bundle's checkpoint
	// carries (shAnchorWitness).
	var carried struct {
		Witnesses []interface{} `json:"witnesses"`
	}
	directory, err := directoryOf(trusted)
	if err != nil {
		return none("the witnesses you trust cannot be read")
	}
	signed, err := evidencebook.ParseSignedCheckpoint(statement)
	if err != nil {
		return none("the checkpoint given with the card does not verify")
	}
	decoder := json.NewDecoder(bytes.NewReader(file[shAnchorWitnessExtension]))
	decoder.UseNumber()
	if decoder.Decode(&carried) == nil {
		_, _, results := witness.VerifyReceipts(carried.Witnesses, &signed, statement, directory)
		for _, r := range results {
			switch {
			case r.Status != witness.StatusPass:
			case r.Continuity == witness.ContinuityNotAsserted:
				registered = true
			default:
				take(r.TSURL, r.RegistrationTime)
			}
		}
	}
	// A scrapi+https:// witness's Receipt is over the anchor itself (shAsOfBlock).
	policy := witness.AnchorWitnessPolicy{}
	for _, pin := range trusted {
		policy.Witnesses = append(policy.Witnesses, witness.AnchorWitness{Name: witness.EndpointOf(pin[0]), Keys: []string{ed25519SPKIPrefix + strings.ToLower(pin[1])}})
	}
	var receipts [][]byte
	for _, text := range block.AsOf.Receipts {
		if b, err := hex.DecodeString(text); err == nil {
			receipts = append(receipts, b)
		}
	}
	if report := witness.CheckAnchorWitnessed(anchor, receipts, policy); report.Status == witness.AnchorPass && report.Witness != nil {
		// A Receipt over the anchor itself has no continuity claim.
		registered = true
	}
	if name == "" && registered {
		return none("the card's checkpoint is " + registeredOnlyText)
	}
	if name == "" {
		return none("no receipt by a witness you trust gives the card's checkpoint a time")
	}
	return name, at, ""
}

// ed25519SPKIPrefix is the DER SubjectPublicKeyInfo header of an Ed25519 key,
// the form an anchor witness policy lists keys in.
const ed25519SPKIPrefix = "302a300506032b6570032100"

// shopProfilePath is where a shop publishes its UCP business profile.
const shopProfilePath = "/.well-known/ucp"

// evidenceLinkCapability is the UCP extension whose config names the keys
// that sign a shop's records (AAC docs/interop/ucp-extension.md section 3).
const evidenceLinkCapability = "org.agentactioncapsule.shopping.evidence_link"

// shopProfileLimit bounds the profile read.
const shopProfileLimit = 1 << 20

// shopProfileHTTP reads shop profiles under UCP's fetch rules: HTTPS only, no
// redirect, a timeout, no special-use address with the address resolved
// checked at the dial (so no proxy, which would hide it). A seam for tests.
var shopProfileHTTP = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second, Control: publicAddressOnly}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
		DisableKeepAlives:   true,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// sharedAddressSpace is RFC 6598's carrier range, which net.IP does not name.
var sharedAddressSpace = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

var errNotPublicAddress = errors.New("not a public address")

func publicAddressOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || isPlaceholder(ip) || sharedAddressSpace.Contains(ip) {
		return errNotPublicAddress
	}
	return nil
}

// siteUnreached is a shop's website that gave no answer this time: no
// connection, no time left, an answer that broke off, or one that says it is
// busy or out of order. Asking again can go another way.
type siteUnreached struct{ error }

// passingFault is whether a request failed for a reason that can be gone the
// next time: no name found, no connection, one that broke off, or no time left.
// An address this tool doesn't ask, a certificate that isn't the site's and an
// answer that can't be read are the same the next time.
func passingFault(err error) bool {
	if errors.Is(err, errNotPublicAddress) {
		return false
	}
	var connection *net.OpError
	if errors.As(err, &connection) {
		return connection.Op == "dial" || connection.Op == "read" || connection.Op == "write"
	}
	var timed net.Error
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &timed) && timed.Timeout()
}

// shopProfileBytes is the business profile the shop at domain publishes, as
// read. An error says why none could be read.
func shopProfileBytes(ctx context.Context, domain string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+domain+shopProfilePath, nil)
	if err != nil {
		return nil, errors.New("the shop's website " + domain + " cannot be asked for its keys")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := shopProfileHTTP.Do(req)
	if err != nil {
		unreached := errors.New("the shop's website " + domain + " could not be reached for its keys")
		if passingFault(err) {
			return nil, siteUnreached{unreached}
		}
		return nil, unreached
	}
	defer func() { _ = resp.Body.Close() }()
	if code := resp.StatusCode; code == http.StatusTooManyRequests || code/100 == 5 {
		return nil, siteUnreached{fmt.Errorf("the shop's website %s could not be read for its keys now (HTTP %d)", domain, code)}
	} else if code != http.StatusOK {
		return nil, fmt.Errorf("%s publishes no keys at %s (HTTP %d)", domain, shopProfilePath, code)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, shopProfileLimit+1))
	if err != nil && passingFault(err) {
		return nil, siteUnreached{errors.New("the profile at " + domain + shopProfilePath + " broke off")}
	}
	if err != nil || len(raw) > shopProfileLimit {
		return nil, errors.New("the profile at " + domain + shopProfilePath + " could not be read")
	}
	return raw, nil
}

// shopRecordKeys are the Ed25519 record keys the shop at domain publishes, as
// lowercase hex: the keys[] entries its evidence_link config's record_kids
// name. An error says why none could be read.
func shopRecordKeys(ctx context.Context, domain string) ([]string, error) {
	raw, err := shopProfileBytes(ctx, domain)
	if err != nil {
		return nil, err
	}
	var profile struct {
		UCP struct {
			Capabilities map[string]json.RawMessage `json:"capabilities"`
		} `json:"ucp"`
		Keys []struct {
			Kid    string   `json:"kid"`
			Kty    string   `json:"kty"`
			Crv    string   `json:"crv"`
			X      string   `json:"x"`
			Use    string   `json:"use"`
			KeyOps []string `json:"key_ops"`
		} `json:"keys"`
	}
	if json.Unmarshal(raw, &profile) != nil {
		return nil, errors.New("the profile at " + domain + shopProfilePath + " could not be read")
	}
	var entries []struct {
		Config struct {
			RecordKids []string `json:"record_kids"`
		} `json:"config"`
	}
	if link, ok := profile.UCP.Capabilities[evidenceLinkCapability]; ok && json.Unmarshal(link, &entries) != nil {
		return nil, errors.New("the profile at " + domain + shopProfilePath + " could not be read")
	}
	var keys []string
	for _, k := range profile.Keys {
		named := false
		for _, e := range entries {
			named = named || slices.Contains(e.Config.RecordKids, k.Kid)
		}
		if !named || k.Kty != "OKP" || k.Crv != "Ed25519" || (k.Use != "" && k.Use != "sig") || (k.KeyOps != nil && !slices.Contains(k.KeyOps, "verify")) {
			continue
		}
		if x, err := base64.RawURLEncoding.DecodeString(k.X); err == nil && len(x) == ed25519.PublicKeySize {
			keys = append(keys, hex.EncodeToString(x))
		}
	}
	if len(keys) == 0 {
		return nil, errors.New(domain + " publishes no record key at " + shopProfilePath)
	}
	return keys, nil
}

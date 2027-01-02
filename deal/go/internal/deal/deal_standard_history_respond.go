package deal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// respondStandardHistory answers a standard_history/1 request (SH §3) over
// x-deal-v0 deals, or a standard_history/5 one (SH §14) over x-deal-v1 deals,
// over the full_history subject. The answer is evidence-interop's own signed
// Envelope, the one `capsulectl book respond` writes (IP §6.2), whose artifact
// is the card's JCS octets, or its signed Refusal: not the deal-local envelope
// a deal copy travels in (Sherlock2 confirmed the choice on
// evidencebook-deal#85). The steps follow the request draft's order
// (evidencerequest.Decide): the deadline, derivation support, who is
// answered, the subject, then coverage.
//
// The holder's declaration decides the first two. An undeclared holder does
// not serve the derivation (derivation_unsupported). One that does not
// answer (a person by default, or a node that opted out) declines
// (policy_declined): SH §3 makes who is answered the holder's policy, so
// that token reads as a choice. A deal with no amount is a gap in the data,
// not a choice, so the card that cannot be built at the anchor is
// coverage_unsatisfiable. The coverage is a cadence anchor: a tick's
// checkpoint. None is issued here, since `deal tick` cuts them.
//
// A holder that answers card requests by itself also answers history_card/2
// here (answersHistoryCard2), over the checkpoints and the full_history
// subjects (ER §8.1), with the card its staple carries.
func (s *dealSession) respondStandardHistory(c *cobra.Command, check evidencerequest.RequestCheck, raw []byte, requester, path string, signer evidencebook.Signer) error {
	octets, answered, anchor, err := s.answerStandardHistory(c.Context(), check, raw, requester, signer)
	if err != nil {
		return err
	}
	if anchor == nil {
		return s.writeAnswerBytes(c, "", answered, octets, path)
	}
	// Both files or neither: the second is never left beside another answer,
	// and a file that cannot be written leaves nothing answered.
	if _, err := os.Lstat(path); err == nil {
		return cli.InputError("nothing was answered: --output " + path + " exists already; name a new file")
	}
	if err := cli.AtomicFile(path+cardAnchorSuffix, anchor, false); err != nil {
		return fmt.Errorf("nothing was answered: the file that goes beside the answer (%s) cannot be written: %w", path+cardAnchorSuffix, err)
	}
	err = s.writeAnswerBytes(c, "", answered, octets, path)
	if err == nil {
		return nil
	}
	// The path was free, so an answer there now is this one, whose report
	// alone failed: it keeps its second file.
	if _, missing := os.Lstat(path); missing != nil {
		err = errors.Join(err, os.Remove(path+cardAnchorSuffix))
	}
	return err
}

// olderCadenceDetail is why a deal profile on an older store refuses a
// History card request, and what its owner does about it.
const olderCadenceDetail = "this deal profile cannot answer " + evidencerequest.ProfileID + ": its log uses the older log format. " +
	"Its owner can start a new store under the same keys: `capsulectl profile retire NAME`, then `capsulectl deal init --profile NAME " +
	"--dir NEW_DIR --signing-key-file OLD_DIR/signing.seed --checkpoint-key-file OLD_DIR/checkpoint.seed` and `capsulectl deal standard-history declare --profile NAME " +
	"--holder-kind person|node`, with the same holder kind, witness and answers as before. It answers after its first checkpoint. The old one stays readable. " +
	"Its open deals stay there: finish them under the name `profile retire` prints as \"now\" (for example --profile NAME-retired-YYYYMMDD). If anything runs under NAME, move only when no deal is open or " +
	"inside its dispute time: after the move, files about those deals sent to NAME are refused."

// unsupportedProfile is why a request in evidence-interop's shape asks for a
// profile this node does not speak, or none, and "" when it asks for one it
// speaks. The request reader weighs the coverage first, so its own detail is
// missing when both are wrong.
func unsupportedProfile(check evidencerequest.RequestCheck) string {
	if check.Detail != "" {
		return check.Detail
	}
	if check.Reason == evidencebook.ReasonCoverageUnsatisfiable && !slices.Contains(evidencerequest.Profiles, check.Request.Profile) {
		return "profiles supported: " + strings.Join(evidencerequest.Profiles, ", ")
	}
	return ""
}

// answerStandardHistory is the reply's octets, the holder's answered record
// and, when the reply is a card, the file that goes beside it
// (cardAnchorFile), none yet sealed or written: `respond` writes them.
func (s *dealSession) answerStandardHistory(ctx context.Context, check evidencerequest.RequestCheck, raw []byte, requester string, signer evidencebook.Signer) ([]byte, map[string]interface{}, []byte, error) {
	req := check.Request
	digest := evidencerequest.Digest(raw)
	now := cli.Clock().UTC()
	answered := map[string]interface{}{"request_digest": digest, "requester": requester, "subject_kind": string(req.Subject.Kind)}
	refuseWith := func(reason, detail string) ([]byte, map[string]interface{}, []byte, error) {
		refusal := evidencebook.Refusal{RequestDigest: digest, Reason: reason, IssuedAt: evidencerequest.ProfileTime(now), KeyID: evidencebook.KeyID(signer), Detail: detail}
		refusal, err := refusal.Sign(ctx, signer)
		if err != nil {
			return nil, nil, nil, err
		}
		reply, err := evidencerequest.EncodeReply(evidencerequest.MediaTypeJSON, nil, &refusal)
		if err != nil {
			return nil, nil, nil, err
		}
		answered["outcome"], answered["reason"] = evidencebook.OutcomeRefusal, reason
		return reply.Octets, answered, nil, nil
	}
	refuse := func(reason string) ([]byte, map[string]interface{}, []byte, error) { return refuseWith(reason, "") }
	if check.Reason != "" {
		// The request reader's own refusal (profile §6.1), in the interop
		// reply every other answer here is.
		return refuseWith(check.Reason, check.Detail)
	}
	if req.Deadline != "" {
		deadline, ok := evidencerequest.ParseRequestTime(req.Deadline)
		if !ok {
			return refuse(evidencebook.ReasonRequestMalformed)
		}
		if !now.Before(deadline) {
			return refuse(evidencebook.ReasonDeadlineUnmet)
		}
	}
	settings, declared, err := readSHSettings(s.p)
	if err != nil {
		return nil, nil, nil, err
	}
	if !declared {
		return refuse(evidencebook.ReasonDerivationUnsupported)
	}
	if !settings.answers() {
		return refuse(evidencebook.ReasonPolicyDeclined)
	}
	// A deal that couldn't be counted: no card that counts deals, refused as a
	// holder that answers no such request refuses, and as early, so that it
	// reads the same. Only the person here hears why.
	var unmatched []string
	if req.Derivation != evidencebook.DerivationHistoryCard2 && req.Derivation != standardhistory.Derivation {
		if unmatched, err = s.dealsUnmatched(ctx); err != nil {
			return nil, nil, nil, err
		}
	}
	if len(unmatched) > 0 {
		answered["note"] = cardUnmatchedSays(len(unmatched)) + " I sent no History card, and didn't say why. " + s.unmatchedEach(ctx, unmatched)
		return refuse(evidencebook.ReasonPolicyDeclined)
	}
	sampled := req.Derivation == evidencebook.DerivationHistoryCard2
	if req.Subject.Kind != evidencerequest.SubjectFullHistory && (!sampled || req.Subject.Kind != evidencerequest.SubjectCheckpoints) {
		// Another subject form is no form this derivation is registered for
		// (ER §3.3). It is said after who is answered, so a holder that
		// declines does not say which forms it serves.
		return refuse(evidencebook.ReasonNoSuchSubject)
	}
	cadence, _, err := s.cadenceOf(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	// The anchor is a checkpoint of the cadence log, and the profile takes
	// none of a log in the older format.
	if older, err := cadence.OnOlderLog(ctx); err != nil {
		return nil, nil, nil, err
	} else if older {
		answered["note"] = olderCadenceDetail
		return refuseWith(evidencebook.ReasonRequestMalformed, olderCadenceDetail)
	}
	last, ok, err := cadence.Last(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	if !ok {
		return refuse(evidencebook.ReasonCoverageUnsatisfiable)
	}
	// The anchors are the finished ticks' cadence checkpoints, oldest first.
	var floorTime time.Time
	if f := req.Coverage.MinFreshness; f != nil && f.Size == nil {
		var ok bool
		if floorTime, ok = evidencerequest.ParseRequestTime(f.Time); !ok {
			return refuse(evidencebook.ReasonRequestMalformed)
		}
	}
	var tick evidencebook.CadenceTick
	found := false
	// A /5 or /6 card is as of the newest finished checkpoint only, so no
	// older one is read once that one is.
	newestOnly := keptCard(req.Derivation)
	for n, done := last.N, false; n >= 1 && !found && !done; n-- {
		t, err := cadence.Get(ctx, n)
		if err != nil {
			if errors.Is(err, evidencebook.ErrNotFound) {
				continue
			}
			return nil, nil, nil, err
		}
		if t.CheckpointSize == 0 {
			continue
		}
		done = newestOnly
		view := evidencerequest.AnchorView{Digest: evidencerequest.Digest(t.Checkpoint), Entries: mmrLeafCount(t.CheckpointSize), IssuedAt: t.At}
		switch {
		case req.Coverage.ExpectedPin != "":
			if found = view.Digest == req.Coverage.ExpectedPin; found {
				tick = t
			}
		case req.Coverage.MinFreshness != nil:
			if found = evidencerequest.AnchorMeets(view, req.Coverage.MinFreshness, floorTime); found {
				tick = t
			}
		}
	}
	if !found {
		return refuse(evidencebook.ReasonCoverageUnsatisfiable)
	}
	var h standardHistoryCard
	if sampled {
		h, err = historyCard2At(ctx, cadence, tick, req.Subject)
	} else if keptCard(req.Derivation) {
		// SH §14 or §15 over x-deal-v1 deals. The card is as of the newest
		// checkpoint only (standardHistoryV1 says so): a pin on an older one,
		// a tick that supersedes the anchor while the card is built, a store
		// in the older layout and a stale declaration are each a coverage the
		// holder cannot satisfy, not a fault.
		// A store in the older layout has no card to wait for, and no
		// handover to read: it is a coverage the holder cannot satisfy.
		if _, err = s.requireMigrated(ctx); errors.Is(err, errNotMigratedSentinel) {
			return refuse(evidencebook.ReasonCoverageUnsatisfiable)
		} else if err != nil {
			return nil, nil, nil, err
		}
		// A declaration changed after the anchor is no card to serve for it.
		if settings.changedAfter(cutOf(s.p, tick.N, tick.At)) {
			return refuse(evidencebook.ReasonCoverageUnsatisfiable)
		}
		// Two signed replies to one pin carry one card (SH §3,
		// evidencebook#1594): the first reply's card and the handover it was
		// counted from are kept, and every later reply to that anchor is made
		// from them, so a receipt that lands in between, a same-witness time
		// that changes or a host joined later cannot change what an answered
		// pin carries.
		var stored bool
		if h, stored, err = s.storedV1Card(ctx, tick, req.Derivation); errors.Is(err, errStaleAnchor) {
			return refuse(evidencebook.ReasonCoverageUnsatisfiable)
		} else if err != nil {
			return nil, nil, nil, err
		}
		if !stored {
			// The first reply waits until the receipts the card reads are
			// held, so the card kept is the whole one.
			var settled bool
			if settled, err = s.receiptsSettled(ctx, cadence, tick.N); err != nil {
				return nil, nil, nil, err
			}
			if !settled {
				answered["note"] = "a witness receipt is still to come for this checkpoint or an earlier one: ask again after the next `deal tick`"
				return refuse(evidencebook.ReasonCoverageUnsatisfiable)
			}
			h, err = s.standardHistoryV1(ctx, tick.N, req.Derivation)
			if reason, ok := v1CardRefusal(err); ok {
				return refuse(reason)
			}
			if err == nil {
				h, err = s.keepV1Card(ctx, tick, h)
			}
		}
	} else {
		h, err = s.standardHistory(ctx, tick.N)
	}
	if errors.Is(err, dealprofile.ErrUnpriced) || errors.Is(err, errNoTick) || errors.Is(err, errStaleAnchor) || errors.Is(err, errLegacyDeal) {
		return refuse(evidencebook.ReasonCoverageUnsatisfiable)
	}
	if err != nil {
		return nil, nil, nil, err
	}
	envelope := evidencebook.Envelope{
		Profile: req.Profile, RequestDigest: digest, Subject: req.Subject, Derivation: req.Derivation,
		Anchor: evidencebook.Anchor{Digest: h.AsOf.Anchor}, ArtifactDigest: evidencerequest.Digest(h.Card),
		Responder: evidencebook.KeyID(signer), IssuedAt: evidencerequest.ProfileTime(now), Artifact: h.Card,
	}
	if f := req.Coverage.MinFreshness; f != nil {
		if f.Size != nil {
			size := tick.CheckpointSize
			envelope.Anchor.FreshnessSize = &size
		} else {
			envelope.Anchor.FreshnessTime = h.AsOf.AnchorTime
		}
	}
	if envelope, err = envelope.Sign(ctx, signer); err != nil {
		return nil, nil, nil, err
	}
	reply, err := evidencerequest.EncodeReply(evidencerequest.MediaTypeJSON, &envelope, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	answered["outcome"], answered["anchor"], answered["artifact_digest"] = evidencebook.OutcomeArtifact, envelope.Anchor.Digest, envelope.ArtifactDigest
	if sampled {
		// The card lists its anchor's checkpoint and receipts itself.
		return reply.Octets, answered, nil, nil
	}
	witnesses, err := pinnedWitnessDirectory(s.p)
	if err != nil {
		return nil, nil, nil, err
	}
	anchor, note, err := cardAnchorFile(h, witnesses)
	if err != nil {
		return nil, nil, nil, err
	}
	answered["note"] = note
	return reply.Octets, answered, anchor, nil
}

// answersHistoryCard2 is whether a history_card/2 request is answered now: by
// a holder that answers card requests by itself, since the card says less than
// the standard one (checkpoints, receipts and proofs, no counts). Any other
// holder is asked, as for every derivation above the standard card. A request
// held before stays the holder's to decide, and one answered before is
// answered or refused again, never held: `deal decline` could not end that
// hold, since the earlier answer reads as its decision (decidedHold).
func (s *dealSession) answersHistoryCard2(ctx context.Context, requester, digest string) (bool, error) {
	for _, before := range []struct {
		kind  string
		route bool
	}{{dealExchangeHeld, false}, {dealExchangeAnswered, true}} {
		rows, err := s.exchangeRows(ctx, `kind=? AND deal_id=?`, before.kind, "")
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(rows, func(r dealExchangeRow) bool {
			return keyOf(r) == holdKey{requester: requester, digest: digest}
		}) {
			return before.route, nil
		}
	}
	settings, declared, err := readSHSettings(s.p)
	return declared && settings.answers(), err
}

// historyCard2At is the history_card/2 a staple carries, as of tick, for the
// subject asked over.
func historyCard2At(ctx context.Context, cadence *evidencebook.Cadence, tick evidencebook.CadenceTick, subject evidencerequest.Subject) (standardHistoryCard, error) {
	st, err := cadence.HistoryCard2(ctx, tick.N, 0)
	if err != nil {
		return standardHistoryCard{}, err
	}
	decoded, err := evidencerequest.DecodeJSON(st.Reply.Envelope.Artifact)
	if err != nil {
		return standardHistoryCard{}, err
	}
	card, ok := decoded.(map[string]any)
	if !ok {
		return standardHistoryCard{}, fmt.Errorf("%w: the history_card/2 is not an object", evidencebook.ErrCorrupt)
	}
	card["subject"] = subject.Value()
	octets, err := evidencerequest.EncodeJCS(card)
	if err != nil {
		return standardHistoryCard{}, err
	}
	signed, err := cli.SignedCheckpoint(tick.Checkpoint)
	if err != nil {
		return standardHistoryCard{}, err
	}
	at, err := time.Parse(time.RFC3339Nano, fmt.Sprint(signed["timestamp"]))
	if err != nil {
		return standardHistoryCard{}, err
	}
	asOf := standardhistory.AsOf{Anchor: st.Reply.Envelope.Anchor.Digest, AnchorTime: evidencerequest.ProfileTime(at)}
	return standardHistoryCard{Card: octets, AsOf: asOf, Tick: tick, Derivation: evidencebook.DerivationHistoryCard2}, nil
}

// v1CardRefusal is the signed refusal a /5 card that cannot be built is
// answered with, when the holder's data is the reason and not a fault. A
// deal whose agreed_at is later than its first witnessed time cannot fill its
// entry (SH §11.2), so the holder cannot answer: no_such_subject, never a
// deal left out. An anchor that is not the newest, or a store in the older
// layout, is a coverage the holder cannot satisfy.
func v1CardRefusal(err error) (string, bool) {
	switch {
	case errors.Is(err, xdealv1.ErrAgreedAfterWitnessed):
		return evidencebook.ReasonNoSuchSubject, true
	case errors.Is(err, errAnchorNotNewest), errors.Is(err, errNotMigratedForCard), errors.Is(err, errStatusVersion), errors.Is(err, errStatusVersionAnswers):
		return evidencebook.ReasonCoverageUnsatisfiable, true
	}
	return "", false
}

// receiptsSettled is whether no witness receipt can still arrive for anything
// a /5 card as of tick n reads: the anchor and every earlier checkpoint the
// handover carries each have a receipt from every witness of one acceptable
// set (configuredWitnessSets: the profile's own witness, or a joined host's). The card resolves times from these
// receipts when it is built (invariant C, capsule-emit
// store/shelf_handover.go), so one that lands after an answer would change the
// card for the same anchor and the signed replies would differ. With no
// witness configured none can arrive. A witness takes checkpoints oldest
// first, so once it has registered the anchor it has registered every
// checkpoint sent to it before.
func (s *dealSession) receiptsSettled(ctx context.Context, c *evidencebook.Cadence, n uint64) (bool, error) {
	sets, err := configuredWitnessSets(s.p)
	if err != nil || len(sets) == 0 {
		return true, err
	}
	h, err := c.Handover(ctx, n)
	if err != nil {
		return false, err
	}
	return handoverReceiptsHeld(h, sets), nil
}

// handoverReceiptsHeld is whether the handover's anchor and each earlier
// checkpoint it carries have a receipt from every witness of one of the sets
// (a checkpoint registered before the profile joined a host holds its own
// witness's receipt, which a host never adds).
func handoverReceiptsHeld(h evidencebook.Handover, sets [][]string) bool {
	held := func(receipts []evidencebook.WitnessReceipt) bool {
		have := map[string]bool{}
		for _, r := range receipts {
			have[r.TSURL] = true
		}
		for _, set := range sets {
			all := true
			for _, u := range set {
				all = all && have[u]
			}
			if all {
				return true
			}
		}
		return false
	}
	if !held(h.Receipts) {
		return false
	}
	for _, w := range h.Witnessed {
		if !held(w.Receipts) {
			return false
		}
	}
	return true
}

// configuredWitnessSets are the witness sets whose receipts settle a
// checkpoint, as the receipts name them (trimEndpoint). A member's checkpoints
// are stamped through its host alone (deal_shelf.go, evidencebook#1085), so a
// joined profile's current set is the host's endpoint, and its own endpoint's
// set stays acceptable for checkpoints registered before it joined; any other
// profile's set is its own endpoint. No set means no witness is configured.
func configuredWitnessSets(p cli.Profile) ([][]string, error) {
	var own []string
	if p.Checkpoint.Endpoint != "" {
		own = []string{trimEndpoint(p.Checkpoint.Endpoint)}
	}
	dir, err := joinedHost(p)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		if own == nil {
			return nil, nil
		}
		return [][]string{own}, nil
	}
	hs, _, err := readHost(dir)
	if err != nil {
		return nil, err
	}
	var sets [][]string
	if hs.Endpoint != "" {
		sets = append(sets, []string{trimEndpoint(hs.Endpoint)})
	}
	if own != nil {
		sets = append(sets, own)
	}
	return sets, nil
}

// dealV1CardsSchema keeps, for the newest anchor a /5, /6, /7 or /8 request was
// answered at, the card's octets and the handover it was counted from. One
// row per anchor and token; a newer anchor's first answer replaces the older
// rows of its token, since a /5, /6, /7 or /8 card is as of the newest checkpoint
// only.
const dealV1CardsSchema = `CREATE TABLE IF NOT EXISTS deal_v1_cards (
	anchor TEXT NOT NULL,
	derivation TEXT NOT NULL,
	as_of TEXT NOT NULL,
	deals TEXT NOT NULL,
	policy TEXT NOT NULL,
	card BLOB NOT NULL,
	handover BLOB NOT NULL,
	PRIMARY KEY (anchor, derivation)
);
CREATE TABLE IF NOT EXISTS deal_v1_card_later (
	anchor TEXT NOT NULL,
	derivation TEXT NOT NULL,
	deals TEXT NOT NULL,
	PRIMARY KEY (anchor, derivation)
)`

// keptCard says whether a derivation's card is kept at its anchor once a
// request is answered with it (deal_v1_cards): /5, /6, /7 and /8, the tokens a
// request may name over x-deal-v1 deals.
func keptCard(derivation string) bool {
	return derivation == standardhistory.Derivation5 || derivation == standardhistory.Derivation6 || derivation == standardhistory.Derivation7 || derivation == standardhistory.Derivation8
}

// storedV1Card is the derivation's card kept for the tick's anchor, if the
// holder has answered at it before.
func (s *dealSession) storedV1Card(ctx context.Context, tick evidencebook.CadenceTick, derivation string) (standardHistoryCard, bool, error) {
	if _, err := s.db.ExecContext(ctx, dealV1CardsSchema); err != nil {
		return standardHistoryCard{}, false, err
	}
	anchor := evidencerequest.Digest(tick.Checkpoint)
	var card, handover []byte
	var asOfJSON, dealsJSON, policyDigest string
	err := s.db.QueryRowContext(ctx, `SELECT as_of, deals, policy, card, handover FROM deal_v1_cards WHERE anchor = ? AND derivation = ?`, anchor, derivation).Scan(&asOfJSON, &dealsJSON, &policyDigest, &card, &handover)
	if errors.Is(err, sql.ErrNoRows) {
		return standardHistoryCard{}, false, nil
	}
	if err != nil {
		return standardHistoryCard{}, false, err
	}
	// A card kept under another window than the holder's policy now names is
	// no card to serve: the policy was written after it was kept.
	policy, err := readSHPolicy(s.p)
	if err != nil {
		return standardHistoryCard{}, false, err
	}
	if policy.Digest != policyDigest {
		return standardHistoryCard{}, false, fmt.Errorf("%w: the History policy changed after this card was kept", errStaleAnchor)
	}
	var asOf standardhistory.AsOf
	if err := json.Unmarshal([]byte(asOfJSON), &asOf); err != nil {
		return standardHistoryCard{}, false, fmt.Errorf("%w: the kept card's anchor: %v", evidencebook.ErrCorrupt, err)
	}
	var h evidencebook.Handover
	if err := json.Unmarshal(handover, &h); err != nil {
		return standardHistoryCard{}, false, fmt.Errorf("%w: the kept handover: %v", evidencebook.ErrCorrupt, err)
	}
	// The holder's own copy of the card carries the deal entries it was
	// counted from, as they were derived at the first reply.
	var deals []standardhistory.Deal
	if err := json.Unmarshal([]byte(dealsJSON), &deals); err != nil {
		return standardHistoryCard{}, false, fmt.Errorf("%w: the kept card's deal entries: %v", evidencebook.ErrCorrupt, err)
	}
	return standardHistoryCard{Card: card, Policy: policy, AsOf: asOf, Deals: deals, Tick: tick, Derivation: derivation, Handover: h}, true, nil
}

// keepV1Card keeps a freshly built card for its anchor and returns the card
// held there: an answer another process kept first wins, so every reply to
// one pin is made from one card.
func (s *dealSession) keepV1Card(ctx context.Context, tick evidencebook.CadenceTick, h standardHistoryCard) (standardHistoryCard, error) {
	handover, err := json.Marshal(h.Handover)
	if err != nil {
		return standardHistoryCard{}, err
	}
	asOf, err := json.Marshal(h.AsOf)
	if err != nil {
		return standardHistoryCard{}, err
	}
	deals, err := json.Marshal(h.Deals)
	if err != nil {
		return standardHistoryCard{}, err
	}
	anchor := evidencerequest.Digest(tick.Checkpoint)
	if _, err := s.db.ExecContext(ctx, dealV1CardsSchema); err != nil {
		return standardHistoryCard{}, err
	}
	for _, q := range []string{`DELETE FROM deal_v1_cards WHERE anchor <> ? AND derivation = ?`, `DELETE FROM deal_v1_card_later WHERE anchor <> ? AND derivation = ?`} {
		if _, err := s.db.ExecContext(ctx, q, anchor, h.Derivation); err != nil {
			return standardHistoryCard{}, err
		}
	}
	// What the card left out is fixed with it (a receipt read later could give
	// a record another time, actionstate#3555), in one transaction, so the list
	// is the kept card's own and not another process's.
	later, err := json.Marshal(h.LaterRecords)
	if err != nil {
		return standardHistoryCard{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return standardHistoryCard{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO deal_v1_cards (anchor, derivation, as_of, deals, policy, card, handover) VALUES (?, ?, ?, ?, ?, ?, ?)`, anchor, h.Derivation, string(asOf), string(deals), h.Policy.Digest, h.Card, handover)
	if err != nil {
		return standardHistoryCard{}, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return standardHistoryCard{}, err
	} else if n == 1 {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO deal_v1_card_later (anchor, derivation, deals) VALUES (?, ?, ?)`, anchor, h.Derivation, string(later)); err != nil {
			return standardHistoryCard{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return standardHistoryCard{}, err
	}
	kept, _, err := s.storedV1Card(ctx, tick, h.Derivation)
	return kept, err
}

// keptLaterRecords is the deals the kept card left a record out of, as they
// were when it was kept; false when none was stored with it.
func (s *dealSession) keptLaterRecords(ctx context.Context, tick evidencebook.CadenceTick, derivation string) ([]string, bool, error) {
	var stored string
	err := s.db.QueryRowContext(ctx, `SELECT deals FROM deal_v1_card_later WHERE anchor = ? AND derivation = ?`, evidencerequest.Digest(tick.Checkpoint), derivation).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var ids []string
	if err := json.Unmarshal([]byte(stored), &ids); err != nil {
		return nil, false, fmt.Errorf("%w: the kept card's left-out records: %v", evidencebook.ErrCorrupt, err)
	}
	return ids, true, nil
}

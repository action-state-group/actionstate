package deal

// What a party learns beside its deal's records (actionstate#3640): an
// adjudicator's signed refusal of a dispute, and the other side's challenges
// of a ruling. Neither is sealed in the holder's deal book. A refusal is kept
// in the deal store; a challenge is among the received records. A report
// carries both in the x-deal-notices/v0 bundle extension.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/agent-action-capsule/go/ed25519strict"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// v1NoticesExtension is the bundle extension carrying the notices.
const v1NoticesExtension = "x-deal-notices/v0"

// The refusal notice an adjudicator signs (REFUSAL-NOTICE.md): its signing
// domain, its fixed note and its closed reason codes.
const (
	refusalDomain = "x-deal-v1/adjudicator-refusal/v1\n"
	refusalRuling = "refused"
)

// refusalNotes is the fixed note of each reason code. A new dispute can cure a
// dispute that is not a case, and not rules that are no longer published.
var refusalNotes = map[string]string{
	"not_a_case":        "refused; no ruling will be made on this dispute; a new dispute may be filed",
	"rules_unavailable": "refused; no ruling will be made on this dispute; the rules the agreement names are not published",
}

// refusalSigned is what the signature covers: the notice without "signature",
// in its JCS form (RFC 8785).
type refusalKeys struct {
	Buyer  string `json:"buyer"`
	Seller string `json:"seller"`
}

type refusalSigned struct {
	Ruling      string      `json:"ruling"`
	Adjudicator string      `json:"adjudicator"`
	CaseLog     string      `json:"case_log"`
	Dispute     string      `json:"dispute"`
	Row         string      `json:"row"`
	Keys        refusalKeys `json:"keys"`
	Reason      string      `json:"reason"`
	RefusedAt   string      `json:"refused_at"`
	Note        string      `json:"note"`
}

type refusalNotice struct {
	refusalSigned
	Signature string `json:"signature"`
}

const refusalSchema = `CREATE TABLE IF NOT EXISTS deal_v1_refusals (deal_id TEXT NOT NULL, dispute TEXT NOT NULL, notice BLOB NOT NULL, PRIMARY KEY (deal_id, dispute))`

// isRefusalNotice says whether a received file is a refusal notice.
func isRefusalNotice(members map[string]json.RawMessage) bool {
	var ruling string
	return members["signature"] != nil && members["dispute"] != nil &&
		json.Unmarshal(members["ruling"], &ruling) == nil && ruling == refusalRuling
}

// refusalFlagRefusal refuses the receive flags that go with other files.
func refusalFlagRefusal(c *cobra.Command) error {
	for _, name := range []string{"item-ref", "out", "binding", "revocation"} {
		if c.Flags().Changed(name) {
			return cli.InputError("--" + name + " does not go with a refusal")
		}
	}
	return nil
}

var refusalDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// exactMembers is the members of the JSON object raw, ok only when it holds
// each of names exactly once and nothing else.
func exactMembers(raw []byte, names ...string) (map[string]json.RawMessage, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, false
	}
	out := map[string]json.RawMessage{}
	for dec.More() {
		t, err := dec.Token()
		name, isName := t.(string)
		if err != nil || !isName || !slices.Contains(names, name) || out[name] != nil {
			return nil, false
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, false
		}
		out[name] = value
	}
	return out, len(out) == len(names)
}

// parseRefusalNotice reads a notice and checks everything it says on its own,
// its signature under the adjudicator key it names included.
func parseRefusalNotice(raw []byte) (refusalNotice, error) {
	var n refusalNotice
	// Text a decoder reads other than as written (invalid UTF-8, a lone
	// surrogate) would verify as something the file does not say: refused as
	// for a record.
	if _, err := xdealv1.Digest(json.RawMessage(raw)); err != nil {
		return n, cli.InputError("the refusal is not a refusal notice: " + err.Error())
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&n); err != nil {
		return n, cli.InputError("the refusal is not a refusal notice: " + err.Error())
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return n, cli.InputError("the refusal is not a refusal notice: it has data after it")
	}
	// The file is kept and passed on as received, so it must say nothing the
	// signature does not: each member once, under its own name, in any order.
	members, ok := exactMembers(raw, "ruling", "adjudicator", "case_log", "dispute", "row", "keys", "reason", "refused_at", "note", "signature")
	if ok {
		_, ok = exactMembers(members["keys"], "buyer", "seller")
	}
	if !ok {
		return n, cli.InputError("the refusal is not a refusal notice: it must hold each of its members once, under its own name, and no other")
	}
	if n.Ruling != refusalRuling || refusalNotes[n.Reason] == "" || n.Note != refusalNotes[n.Reason] {
		return n, cli.InputError("the refusal does not carry one of the reason codes and its fixed note")
	}
	if at, err := time.Parse(time.RFC3339, n.RefusedAt); err != nil || at.UTC().Format("2006-01-02T15:04:05Z") != n.RefusedAt {
		return n, cli.InputError("the refusal's refused_at is not a UTC time to the second")
	}
	if !refusalDigest.MatchString(n.Dispute) || n.Row == "" {
		return n, cli.InputError("the refusal names no dispute digest and row")
	}
	key, err := hex.DecodeString(n.Adjudicator)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return n, cli.InputError("the refusal's adjudicator is not an Ed25519 key id")
	}
	sig, err := hex.DecodeString(n.Signature)
	if err != nil {
		return n, cli.InputError("the refusal's signature is not hex")
	}
	signed, err := JCSOf(n.refusalSigned)
	if err != nil {
		return n, err
	}
	if !ed25519strict.Verify(key, append([]byte(refusalDomain), signed...), sig) {
		return n, cli.InputError("the refusal's signature does not verify")
	}
	return n, nil
}

// refusedDeal is the holder's deal whose case book the notice names, with the
// holder's own book and the key that signs it.
func (s *dealSession) refusedDeal(ctx context.Context, n refusalNotice) (d *v1Deal, book []xdealv1.Record, ownKey string, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id, offer_digest FROM deal_v1`)
	if err != nil {
		return nil, nil, "", err
	}
	var ids []string
	for rows.Next() {
		var id, offer string
		if err := rows.Scan(&id, &offer); err != nil {
			return nil, nil, "", errors.Join(err, rows.Close())
		}
		if xdealv1.CaseLogID(offer, n.Adjudicator) == n.CaseLog {
			ids = append(ids, id)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, nil, "", err
	}
	for _, id := range ids {
		d, err := s.v1DealOf(ctx, id)
		if err != nil {
			return nil, nil, "", err
		}
		if d == nil || d.OwnAgreementID == "" {
			continue
		}
		book, err := s.ownBookV1(ctx, d)
		if err != nil {
			return nil, nil, "", err
		}
		if len(book) == 0 {
			continue
		}
		pair, err := s.bookPairAt(ctx, d, 1)
		if err != nil {
			return nil, nil, "", err
		}
		first, err := xdealv1.VerifyBook(pair)
		if err != nil {
			return nil, nil, "", err
		}
		return d, book, first.KeyID, nil
	}
	return nil, nil, "", cli.InputError("the refusal is for no deal of yours: no agreement of yours has the case it names")
}

// disputeRow is the row of the dispute with that record digest, from the
// holder's own book or from the other side's as received; held false when
// this side has neither.
func (s *dealSession) disputeRow(ctx context.Context, dealID, digest string, book []xdealv1.Record) (row string, held bool, err error) {
	for _, r := range book {
		b, ok := disputeOf(r)
		if !ok || b.Kind != xdealv1.KindDispute {
			continue
		}
		got, err := xdealv1.Digest(r)
		if err != nil {
			return "", false, err
		}
		if got == digest {
			return b.Row, true, nil
		}
	}
	b, found, err := xdealv1.HeldDispute(ctx, s.shelf, dealID, digest)
	return b.Row, found, err
}

// receiveRefusal checks a refusal notice against the deal it is for and keeps
// it beside the deal. The first notice of a dispute stands.
func (s *dealSession) receiveRefusal(ctx context.Context, c *cobra.Command, raw []byte) error {
	n, err := parseRefusalNotice(raw)
	if err != nil {
		return err
	}
	// The store that holds the deal the notice refuses takes it.
	if s, err = s.storeWhere(ctx, func(st *dealSession) (bool, error) {
		if err := st.ensureV1Tables(ctx); err != nil {
			return false, err
		}
		_, _, _, err := st.refusedDeal(ctx, n)
		return err == nil, nil
	}); err != nil {
		return err
	}
	d, book, ownKey, err := s.refusedDeal(ctx, n)
	if err != nil {
		return err
	}
	if err := s.keptWithNamed(c, d.DealID); err != nil {
		return err
	}
	ag, ok := agreeOf(book[0])
	if !ok || ag.Adjudicator.V == nil || ag.Adjudicator.V.KeyID != n.Adjudicator {
		return cli.InputError("the refusal is not signed by the adjudicator your agreement names")
	}
	mine, theirs := n.Keys.Buyer, n.Keys.Seller
	if d.Role == xdealv1.RoleSeller {
		mine, theirs = theirs, mine
	}
	if mine != ownKey || theirs != d.CounterpartyKey {
		return cli.InputError("the refusal names other parties than deal " + d.DealID + "'s")
	}
	row, held, err := s.disputeRow(ctx, d.DealID, n.Dispute, book)
	if err != nil {
		return err
	}
	if held && row != n.Row {
		return cli.InputError("the refusal names row " + n.Row + ", the dispute it names is on row " + row)
	}
	if _, err := s.db.ExecContext(ctx, refusalSchema); err != nil {
		return err
	}
	var kept []byte
	err = s.db.QueryRowContext(ctx, `SELECT notice FROM deal_v1_refusals WHERE deal_id=? AND dispute=?`, d.DealID, n.Dispute).Scan(&kept)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := s.db.ExecContext(ctx, `INSERT INTO deal_v1_refusals (deal_id, dispute, notice) VALUES (?, ?, ?)`, d.DealID, n.Dispute, raw); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		first, err := parseRefusalNotice(kept)
		if err != nil {
			return err
		}
		switch {
		case first == n:
		case held && first.Row != row:
			// Kept before the dispute arrived, and the dispute shows it wrong.
			if _, err := s.db.ExecContext(ctx, `UPDATE deal_v1_refusals SET notice=? WHERE deal_id=? AND dispute=?`, raw, d.DealID, n.Dispute); err != nil {
				return err
			}
		default:
			return cli.InputError("another refusal of this dispute is already kept, and the first stands")
		}
	}
	return cli.Output(c, map[string]any{"record_type": "refusal", "deal_id": d.DealID, "dispute": n.Dispute, "dispute_held": held,
		"row": n.Row, "reason": n.Reason, "note": n.Note, "refused_at": n.RefusedAt, "record": "kept beside the deal, not sealed in your book"})
}

// keptRefusals are the notices kept beside the deal. It writes nothing: a
// store that never took one has no table.
func (s *dealSession) keptRefusals(ctx context.Context, dealID string) (kept [][]byte, err error) {
	var table string
	err = s.db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name='deal_v1_refusals'`).Scan(&table)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT notice FROM deal_v1_refusals WHERE deal_id=? ORDER BY dispute`, dealID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		kept = append(kept, raw)
	}
	return kept, errors.Join(rows.Err(), rows.Close())
}

// v1Notices is the x-deal-notices/v0 extension of the deal's report: the
// other side's challenges and the refusals kept, each as received. nil when
// there is neither.
func (s *dealSession) v1Notices(ctx context.Context, d *v1Deal) (json.RawMessage, error) {
	var out struct {
		Challenges []json.RawMessage `json:"challenges,omitempty"`
		Refusals   []json.RawMessage `json:"refusals,omitempty"`
	}
	var book []xdealv1.Record
	if d.OwnAgreementID != "" {
		var err error
		if book, err = s.ownBookV1(ctx, d); err != nil {
			return nil, err
		}
	}
	if len(book) > 0 && d.CounterpartyKey != "" {
		if ag, ok := agreeOf(book[0]); ok && ag.Adjudicator.V != nil {
			var seen []string
			for _, r := range book {
				if r.Block.Seen.V != nil {
					seen = append(seen, *r.Block.Seen.V)
				}
			}
			held, err := xdealv1.HeldChallenges(ctx, s.shelf, d.DealID, d.CounterpartyKey, ag.Adjudicator.V.KeyID, seen)
			if err != nil {
				return nil, err
			}
			for _, h := range held {
				out.Challenges = append(out.Challenges, h.Pair)
			}
		}
	}
	refusals, err := s.standingRefusals(ctx, d, book)
	if err != nil {
		return nil, err
	}
	out.Refusals = refusals
	if len(out.Challenges) == 0 && len(out.Refusals) == 0 {
		return nil, nil
	}
	return json.Marshal(out)
}

// standingRefusals are the refusals kept beside the deal that its records do
// not contradict: a notice kept before its dispute arrived is checked against
// it now.
func (s *dealSession) standingRefusals(ctx context.Context, d *v1Deal, book []xdealv1.Record) ([]json.RawMessage, error) {
	kept, err := s.keptRefusals(ctx, d.DealID)
	if err != nil {
		return nil, err
	}
	var out []json.RawMessage
	for _, raw := range kept {
		n, err := parseRefusalNotice(raw)
		if err != nil {
			return nil, err
		}
		row, held, err := s.disputeRow(ctx, d.DealID, n.Dispute, book)
		if err != nil {
			return nil, err
		}
		if !held || row == n.Row {
			out = append(out, raw)
		}
	}
	return out, nil
}

// v1RefusalNotices is the x-deal-notices/v0 extension of a copy made for
// someone else (actionstate#3643): the refusals alone, each as received, so
// that no copy shows a refused dispute as open. The other side's challenges
// are its own records and stay on the holder's page. nil when none stands.
func (s *dealSession) v1RefusalNotices(ctx context.Context, d *v1Deal) (json.RawMessage, error) {
	var book []xdealv1.Record
	if d.OwnAgreementID != "" {
		var err error
		if book, err = s.ownBookV1(ctx, d); err != nil {
			return nil, err
		}
	}
	refusals, err := s.standingRefusals(ctx, d, book)
	if err != nil || len(refusals) == 0 {
		return nil, err
	}
	return json.Marshal(map[string]any{"refusals": refusals})
}

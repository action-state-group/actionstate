package deal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// What our own outputs say beside a dispute's outcome when the adjudicator
// refused it (actionstate#3643). The outcome is computed from sealed records
// and stays `open`; the refusal is read from the signed notice kept beside the
// deal, and no sealed type carries it.

// adjudicatorRefusal is the field beside an outcome.
type adjudicatorRefusal struct {
	// NoticeDigest is the SHA-256 of the notice's signed bytes' object (JCS
	// without the signature), so it does not depend on how a copy spells it.
	NoticeDigest string `json:"notice_digest"`
}

// refusedDispute is one refused dispute record: the row and side its entry is
// listed under, and its notice.
type refusedDispute struct {
	row, claimant, notice string
}

// refusedEntries is, for each refusal that names one entry of disputes and no
// other, that entry's index. An entry carries no record digest, so two
// disputes by one side on one row cannot be told apart, and neither is marked:
// the notice is then shown alone.
func refusedEntries(disputes []xdealv1.StatusDispute, refused []refusedDispute) map[int]adjudicatorRefusal {
	out := map[int]adjudicatorRefusal{}
	for _, r := range refused {
		at, n := -1, 0
		for i, d := range disputes {
			if d.Row == r.row && d.Claimant == r.claimant {
				at, n = i, n+1
			}
		}
		if n == 1 {
			out[at] = adjudicatorRefusal{NoticeDigest: r.notice}
		}
	}
	return out
}

// refusedRows are the rows whose every open dispute is a marked entry, with
// those entries' refusals: a row with one dispute still open is not refused.
func refusedRows(disputes []xdealv1.StatusDispute, refused []refusedDispute) map[string][]adjudicatorRefusal {
	marked := refusedEntries(disputes, refused)
	out, standing := map[string][]adjudicatorRefusal{}, map[string]bool{}
	for i, d := range disputes {
		if d.Outcome != xdealv1.OutcomeOpen {
			continue
		}
		if r, ok := marked[i]; ok {
			out[d.Row] = append(out[d.Row], r)
		} else {
			standing[d.Row] = true
		}
	}
	for row := range standing {
		delete(out, row)
	}
	return out
}

// markRefusedRows puts on each listed row the refusals that cover it.
func (s *dealSession) markRefusedRows(ctx context.Context, d *v1Deal, disputes []xdealv1.StatusDispute, rows []v1OpenRow) error {
	if len(disputes) == 0 {
		return nil
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return err
	}
	refused, err := s.refusedDisputes(ctx, d, book)
	if err != nil {
		return err
	}
	byRow := refusedRows(disputes, refused)
	for i := range rows {
		rows[i].AdjudicatorRefusals = byRow[rows[i].ID]
	}
	return nil
}

// refusedDisputes are the deal's refused dispute records, matched by the
// record each notice names: the holder's own in book, else one received from
// the other side.
func (s *dealSession) refusedDisputes(ctx context.Context, d *v1Deal, book []xdealv1.Record) ([]refusedDispute, error) {
	own, other := xdealv1.RoleBuyer, xdealv1.RoleSeller
	if d.Role == dealRoleSeller {
		own, other = other, own
	}
	notices, err := s.standingRefusals(ctx, d, book)
	if err != nil {
		return nil, err
	}
	var out []refusedDispute
	for _, raw := range notices {
		n, err := parseRefusalNotice(raw)
		if err != nil {
			return nil, err
		}
		signed, err := JCSOf(n.refusalSigned)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(signed)
		claimant := ""
		for _, r := range book {
			if b, ok := disputeOf(r); ok && b.Kind == xdealv1.KindDispute {
				digest, err := xdealv1.Digest(r)
				if err != nil {
					return nil, err
				}
				if digest == n.Dispute {
					claimant = own
				}
			}
		}
		if claimant == "" {
			_, held, err := xdealv1.HeldDispute(ctx, s.shelf, d.DealID, n.Dispute)
			if err != nil {
				return nil, err
			}
			if !held {
				continue
			}
			claimant = other
		}
		out = append(out, refusedDispute{row: n.Row, claimant: claimant, notice: hex.EncodeToString(sum[:])})
	}
	return out, nil
}

// SPDX-License-Identifier: Apache-2.0

// The sealed hash of an order file, for a deal that names an adjudicator
// (actionstate#3185): the deal book holds only a commitment, so no copy lets
// a reader test a guess of the file's contents against it.

package deal

import (
	"context"
	"regexp"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

var orderSHA256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// OrderCommitment is the sha256-jcs-nonce256 commitment of an order file's
// SHA-256 (lower-case hex), written as "sha256:<hex>".
func OrderCommitment(nonceHex, sha256Hex string) (string, error) {
	if !orderSHA256Pattern.MatchString(sha256Hex) {
		return "", inputError("an order's SHA-256 is 64 lower-case hex characters")
	}
	return dealprofile.CommitText(nonceHex, "sha256:"+sha256Hex)
}

// OrderStatement seals, in the buyer's deal book, a statement committing to an
// order file it received, when the deal names an adjudicator; on a deal that
// names none it seals nothing and returns false, so that deal stays readable
// by earlier versions. A second commitment is a second record; the same one
// again seals nothing new.
func (s *Store) OrderStatement(ctx context.Context, dealID, protocol, commitment string) (Acted, bool, error) {
	if names, err := s.NamesAdjudicator(ctx, dealID); err != nil || !names {
		return Acted{}, false, err
	}
	a, err := s.loadActDeal(ctx, dealID)
	if err != nil {
		return Acted{}, false, err
	}
	if a.d.Role != xdealv1.RoleBuyer {
		return Acted{}, false, inputError("deal " + dealID + " is not one you buy in: the order is the buyer's to commit to")
	}
	body := xdealv1.StatementBody{Statements: []xdealv1.StatementItem{}, Order: &xdealv1.StatementOrder{Protocol: protocol, Commitment: commitment}}
	seq, err := sealedLike(a.book, xdealv1.TypeStatement, body, nil, nil)
	if err != nil {
		return Acted{}, false, err
	}
	if seq > 0 {
		out, err := s.again(ctx, a.d, seq, a.book[seq-1])
		return out, err == nil, err
	}
	out, err := s.sealRecord(ctx, dealID, a.book, BookRecord{Body: body}, nil)
	return out, err == nil, err
}

// NamesAdjudicator is whether the offer of dealID names an adjudicator, read
// without the deal being agreed.
func (s *Store) NamesAdjudicator(ctx context.Context, dealID string) (bool, error) {
	d, err := s.Deal(ctx, dealID)
	if err != nil || d == nil {
		return false, err
	}
	held, err := s.HeldOffer(ctx, d.OfferDigest)
	if err != nil || held == nil {
		return false, err
	}
	prop, ok := proposeOf(held.Record)
	return ok && prop.Adjudicator.Present && !prop.Adjudicator.IsNull(), nil
}

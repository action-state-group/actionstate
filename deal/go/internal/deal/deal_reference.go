package deal

import (
	"context"
	"regexp"
	"strings"
	"unicode"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// A payment reference is recorded as written and both legs are joined on it,
// so one that writes an account is refused, never rewritten.

// refuseAccountReferences is false only in tests of records sealed before this.
var refuseAccountReferences = true

var errAccountReference = cli.InputError("payment_ref: give the payment's own reference, not an account number; the account goes in terms.conditions.bank_account")

var ibanShape = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)

// referenceForm is a reference as an account would be read in it: folded as
// the digest scan folds text, without what normalizedAccount takes out of a
// number or a dash of any kind, in upper case.
func referenceForm(v string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.Pd, r) || r == '\u2212' || r == '.' || r == '/' {
			return -1
		}
		return unicode.ToUpper(r)
	}, foldDecoded(v))
}

// isIBAN reports an IBAN's shape with its check digits right (ISO 13616).
func isIBAN(v string) bool {
	v = referenceForm(v)
	if !ibanShape.MatchString(v) {
		return false
	}
	rem := 0
	for _, r := range v[4:] + v[:4] {
		if r >= 'A' {
			rem = (rem*100 + int(r-'A') + 10) % 97
		} else {
			rem = (rem*10 + int(r-'0')) % 97
		}
	}
	return rem == 1
}

// writesAccount reports that ref writes the account as given, one an offer
// wrote as no check would take it included.
func writesAccount(ref, account string) bool {
	n, ok := normalizedAccount(account)
	if !ok {
		if numbersIn(account) < accountMinDigits || accountFingerprint.MatchString(account) || accountEnding.MatchString(account) {
			return false
		}
		n = referenceForm(account)
	}
	return strings.Contains(referenceForm(ref), n)
}

// checkReference reads a payment reference as written and as referenceForm
// reads it.
func (g *accountGate) checkReference(ref string) error {
	g = g.ofReference()
	if err := g.check([]byte(ref)); err != nil {
		return err
	}
	return g.check([]byte(referenceForm(ref)))
}

// offeredAccounts are the accounts stated by every offer held under the deal:
// a deal id can hold two, and the deal's row does not say which was agreed.
func (s *dealSession) offeredAccounts(ctx context.Context, dealID string) ([]string, error) {
	// The row's own, which may be one this side made.
	deal, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT offer_digest FROM deal_v1_offers WHERE deal_id=?
		UNION SELECT record_digest FROM deal_sent WHERE deal_id=? AND kind=?`, dealID, dealID, xdealv1.TypePropose)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var digests []string
	if deal != nil && deal.OfferDigest != "" {
		digests = append(digests, deal.OfferDigest)
	}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		digests = append(digests, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var out []string
	for _, d := range digests {
		held, err := s.offerByDigest(ctx, d)
		if err != nil {
			return nil, err
		}
		if held == nil {
			continue
		}
		if p, ok := proposeOf(held.Record); ok {
			out = append(out, p.Terms.Conditions[bankAccountCondition])
		}
	}
	return out, nil
}

// recordedAccounts are the accounts the deal holds as written: what an offer
// states, and what a step sealed before accounts were recorded as digests holds.
func (s *dealSession) recordedAccounts(ctx context.Context, dealID string) ([]string, error) {
	// An offer signed before this may state the number itself, which the
	// gate, reading digests, does not find.
	given, err := s.offeredAccounts(ctx, dealID)
	if err != nil {
		return nil, err
	}
	events, err := s.accountSteps(ctx, dealID)
	if err != nil {
		return nil, err
	}
	for _, se := range events {
		for _, t := range eventTerms(se.Event) {
			given = append(given, t.Conditions[bankAccountCondition])
		}
	}
	return given, nil
}

// shownReference is the reference as a refusal repeats it: not at all, type
// included, when either is read as an account or card number, or cannot be read
// for one.
func (s *dealSession) shownReference(ctx context.Context, dealID, refType, ref string) string {
	for _, v := range []string{refType, ref} {
		if refuseCardData("--payment-ref", v) != nil || s.refuseAccountReference(ctx, dealID, v, nil) != nil {
			return "not shown, it looks like an account number"
		}
	}
	return ref
}

// refuseAccountReference refuses a payment reference that is an IBAN, or that
// writes an account the deal recorded or stated gives. No value is echoed.
func (s *dealSession) refuseAccountReference(ctx context.Context, dealID, ref string, stated *dealTerms) error {
	if !refuseAccountReferences || ref == "" {
		return nil
	}
	if isIBAN(ref) {
		return errAccountReference
	}
	given, err := s.recordedAccounts(ctx, dealID)
	if err != nil {
		return err
	}
	if stated != nil {
		given = append(given, stated.Conditions[bankAccountCondition])
	}
	for _, v := range given {
		if writesAccount(ref, v) {
			return errAccountReference
		}
	}
	gate, err := s.accountGateOf(ctx, dealID)
	if err != nil {
		return err
	}
	// A store that lost the deal's account key cannot say what the reference
	// is: the gate's own words are kept.
	if err := gate.checkReference(ref); err != nil {
		if gate.keyLost() {
			return err
		}
		return errAccountReference
	}
	return nil
}

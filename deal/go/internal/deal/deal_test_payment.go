package deal

import (
	"context"
	"slices"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealcheck"
)

const fieldTestPayment = "conditions.test_payment"

// shopSaysTest is whether the shop signed an offer that says the payment of
// this deal is a test (dealapi.ShopSaysTest).
func (s *dealSession) shopSaysTest(ctx context.Context, dealID string) bool {
	d, offer := s.agreedOfferOf(ctx, dealID)
	return dealapi.ShopSaysTest(d, offer)
}

// withoutTestPick is picks without the test mark the shop signed: the card
// gives it as the shop's word, never as "I picked ...". Any other test mark
// stays a pick.
func withoutTestPick(state dealState, picks []dealcheck.MaterialityAttribute) []dealcheck.MaterialityAttribute {
	if !state.shopSaysTest {
		return picks
	}
	return slices.DeleteFunc(slices.Clone(picks), func(a dealcheck.MaterialityAttribute) bool { return a.Field == fieldTestPayment })
}

// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// This release reads the referee members and committed files and writes none
// (actionstate#668, #3420).
func TestNoRefereeMemberOrFileIsWritten(t *testing.T) {
	statement := &xdealv1.RefereeStatement{Operator: "o", Ties: "none", FeePayer: "buyer", RecordURL: "u"}
	files := []xdealv1.File{{Kind: "return_policy", Commitment: strings.Repeat("a", 64)}}
	for name, body := range map[string]xdealv1.Body{
		"an offer's backup":       xdealv1.ProposeBody{BackupAdjudicator: xdealv1.Null[xdealv1.Adjudicator]{Present: true}},
		"an offer's statement":    xdealv1.ProposeBody{AdjudicatorStatement: statement},
		"an offer's files":        &xdealv1.ProposeBody{Files: files},
		"an agreement's own ties": xdealv1.AgreeBody{OwnTies: &xdealv1.OwnTies{Adjudicator: "none"}},
		"a perform's files":       xdealv1.PerformBody{Files: files},
		"a settle's files":        &xdealv1.SettleBody{Files: files},
		"a ruling's stepped in":   xdealv1.RulingBody{SteppedIn: "refusal"},
	} {
		assert.Error(t, notWrittenYet(body), name)
	}
}

// An offer another writer made with a referee statement is read, and agreeing
// to it is refused before anything changes.
func TestAgreeRefusesAnOfferWithRefereeMembersAndChangesNothing(t *testing.T) {
	ctx := t.Context()
	buyer, seller := newSide(t, "buyer"), newSide(t, "seller")
	key := seller.keyID()
	body := offerTo(t, &key)
	body.Adjudicator = xdealv1.Some(xdealv1.Adjudicator{KeyID: "referee", RulesDigest: strings.Repeat("c", 64), RulesURL: "u"})
	body.Forums = []string{"auto:twin"}
	body.AdjudicatorStatement = &xdealv1.RefereeStatement{Operator: "o", Ties: "none", FeePayer: "buyer", RecordURL: "u"}
	dealID, err := buyer.store.newDealID()
	require.NoError(t, err)
	now := buyer.store.nowText()
	body.StatedAt = now
	payload, digest, err := xdealv1.Encode(xdealv1.Record{
		Block: xdealv1.Block{Profile: xdealv1.Profile, Canonicalization: xdealv1.Canonicalization, DealID: dealID, RecordType: xdealv1.TypePropose, At: now},
		Body:  body,
	})
	require.NoError(t, err)
	pair, err := buyer.store.send(ctx, "offer-1", dealID, xdealv1.TypePropose, payload, digest)
	require.NoError(t, err)
	seller.receiveSent(pair, nil)
	seller.admit(dealID)

	state := func() (out [3]string) {
		require.NoError(t, seller.store.cfg.DB.QueryRowContext(ctx,
			`SELECT v.state, v.own_log_id, d.side FROM deal_versions v JOIN deal_v1 d USING (deal_id) WHERE deal_id=?`, dealID).Scan(&out[0], &out[1], &out[2]))
		return out
	}
	before := state()
	_, err = seller.store.Agree(ctx, seller.cadence, digest, AgreeOptions{})
	assert.Contains(t, inputReason(t, err), "you cannot agree to it")
	assert.Equal(t, before, state())
}

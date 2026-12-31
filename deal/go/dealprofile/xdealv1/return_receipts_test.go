// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

// Which records a buyer's own copy may carry as the seller's receipt of a
// return (actionstate#4017).
func TestReturnReceiptsACopyMayCarry(t *testing.T) {
	h := newHandshake(t, nil)
	_, _, holder := gateBook(t, h, true)
	seq := int64(1)
	seal := func(body Body) (string, []byte) {
		seq++
		r := gateAct(seq, body)
		d, err := Digest(h.agreement)
		require.NoError(t, err)
		prev := RefTo(d)
		r.Block.Prev, r.Block.AgreementRef, r.Block.Seen = &prev, &prev, NullOf[string]()
		require.NoError(t, Check(r))
		return h.seller.seal(h.sellerLog, r)
	}
	id, receipt := seal(&PerformBody{Act: ActReturnReceivedUnused, Observed: "carrier_scan", Statements: []StatementItem{}})
	read, err := VerifyBook(receipt)
	require.NoError(t, err)
	report := Report{
		DealID: read.Record.Block.DealID, Audience: dealprofile.AudienceKeep,
		RestsOn: ReportRestsOn{Counterparty: &ReportCounterpartLog{LogID: h.sellerLog, Counted: 2, Last: id}},
	}
	c, ok, err := receiptsOf(report, holder)
	require.NoError(t, err)
	require.True(t, ok)
	none := map[string]json.RawMessage{}
	assert.NoError(t, c.check(id, receipt, none))
	assert.ErrorContains(t, c.check(id, receipt, map[string]json.RawMessage{id: receipt}), "already in relied_on")

	for name, change := range map[string]struct {
		edit func(r *Report)
		want string
	}{
		"another record at the last counted position": {func(r *Report) {
			r.RestsOn.Counterparty = &ReportCounterpartLog{LogID: h.sellerLog, Counted: 2, Last: "0000"}
		}, "prefix"},
		"past the counted prefix": {func(r *Report) { r.RestsOn.Counterparty = &ReportCounterpartLog{LogID: h.sellerLog, Counted: 1} }, "prefix"},
		"at a fork": {func(r *Report) {
			r.RestsOn.Counterparty = &ReportCounterpartLog{LogID: h.sellerLog, Counted: 2, Last: id, ForkAt: 2}
		}, "prefix"},
		"another log":  {func(r *Report) { r.RestsOn.Counterparty = &ReportCounterpartLog{LogID: "deal/other", Counted: 2} }, "prefix"},
		"not counted":  {func(r *Report) { r.NotCounted = []ReportNotCounted{{RecordID: id}} }, "not_counted"},
		"another deal": {func(r *Report) { r.DealID = "deal-0000000000000000" }, "is of deal"},
	} {
		changed := report
		change.edit(&changed)
		other, ok, err := receiptsOf(changed, holder)
		require.NoError(t, err)
		require.True(t, ok)
		assert.ErrorContains(t, other.check(id, receipt, none), change.want, name)
	}

	// A book forked at its first record is counted on a named branch.
	branch := c
	branch.r.RestsOn.Counterparty = &ReportCounterpartLog{LogID: h.sellerLog, Counted: 2, Last: id, ForkAt: 1}
	assert.NoError(t, branch.check(id, receipt, none))

	// Two carried receipts must be able to sit in one chain.
	assert.NoError(t, oneChain(map[string]json.RawMessage{id: receipt}))
	assert.ErrorContains(t, oneChain(map[string]json.RawMessage{id: receipt, "0000": receipt}), "both at position")
	next, nextPair := seal(&PerformBody{Act: ActReturnReceivedUsed, Observed: "carrier_scan", Statements: []StatementItem{}})
	assert.ErrorContains(t, oneChain(map[string]json.RawMessage{id: receipt, next: nextPair}), "does not follow")

	other := gateAct(seq+1, &PerformBody{Act: ActReturnReceivedUsed, Observed: "carrier_scan", Statements: []StatementItem{}})
	elsewhere := RefTo(strings.Repeat("0", 64))
	other.Block.Prev, other.Block.AgreementRef, other.Block.Seen = &elsewhere, &elsewhere, NullOf[string]()
	seq++
	_, gap := h.seller.seal(h.sellerLog, other)
	assert.ErrorContains(t, oneChain(map[string]json.RawMessage{id: receipt, "0001": gap}), "another agreement")

	// A record's own references must agree with where the carried records sit.
	seq++
	far := gateAct(seq, &PerformBody{Act: ActReturnReceivedUsed, Observed: "carrier_scan", Statements: []StatementItem{}})
	cited, agreed := RefTo(read.Digest), RefTo(read.Record.Block.AgreementRef.Digest)
	far.Block.Prev, far.Block.AgreementRef, far.Block.Seen = &cited, &agreed, NullOf[string]()
	_, farPair := h.seller.seal(h.sellerLog, far)
	assert.ErrorContains(t, oneChain(map[string]json.RawMessage{id: receipt, "0002": farPair}), "does not follow the record at position")

	seq++
	early := gateAct(seq, &PerformBody{Act: ActReturnReceivedUsed, Observed: "carrier_scan", Statements: []StatementItem{}})
	early.Block.Prev, early.Block.AgreementRef, early.Block.Seen = &agreed, &agreed, NullOf[string]()
	_, earlyPair := h.seller.seal(h.sellerLog, early)
	assert.ErrorContains(t, oneChain(map[string]json.RawMessage{"0003": earlyPair}), "does not follow its agreement")

	// The two below sit later in their book.
	c.r.RestsOn.Counterparty = &ReportCounterpartLog{LogID: h.sellerLog, Counted: 9}
	statement, pair := seal(&StatementBody{Statements: statements(item("delivered", ValueMet))})
	assert.ErrorContains(t, c.check(statement, pair, none), "not a seller's receipt")
	returned, pair := seal(&PerformBody{Act: ActReturnUnused, Observed: "carrier_scan", Statements: []StatementItem{}})
	assert.ErrorContains(t, c.check(returned, pair, none), "not a seller's receipt")

	// No copy but the buyer's own, counting the seller's book, carries any.
	for name, edit := range map[string]func(r *Report){
		"a copy made to send": func(r *Report) { r.Audience = dealprofile.AudienceCounterparty },
		"nothing of theirs":   func(r *Report) { r.RestsOn.Counterparty = nil },
	} {
		changed := report
		edit(&changed)
		_, ok, err := receiptsOf(changed, holder)
		require.NoError(t, err)
		assert.False(t, ok, name)
	}
}

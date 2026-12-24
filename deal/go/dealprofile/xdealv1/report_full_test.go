// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A record's seq is its sender's word. One past the records held chains to
// nothing, and is dropped before anything is sized from it (#3218); the
// chain beside it still reads.
func TestBranchToRefusesASeqPastWhatIsHeld(t *testing.T) {
	held := map[string]BookRead{
		"a":    {RecordID: "a", Seq: 1},
		"b":    {RecordID: "b", Seq: 2, Prev: "a"},
		"huge": {RecordID: "huge", Seq: 1<<53 - 1, Prev: "missing"},
		"over": {RecordID: "over", Seq: 5, Prev: "b"},
	}
	assert.Nil(t, branchTo(held, "huge"))
	assert.Nil(t, branchTo(held, "over"))
	assert.Len(t, branchTo(held, "b"), 2)

	branch, forked, _, err := branchNamed(map[string]BookRead{"a": held["a"], "b": held["b"]}, []string{"huge", "b"}, "buyer")
	require.NoError(t, err)
	assert.Len(t, branch, 2)
	assert.Empty(t, forked)
}

// A full copy refuses, by name, a received record that cites none before it.
func TestVerifyFullCopyRefusesAnUnchainedReceivedRecord(t *testing.T) {
	f := newFourBooks(t)
	buyer := f.answer(t, f.h.buyer, "buyer", f.buyerLog)
	var x ReportBundle
	require.NoError(t, json.Unmarshal(buyer.Copy.Extension, &x))
	delete(x.Book.Received.Records, f.h.agreementID)
	_, _, err := VerifyFullCopy(buyer.Copy.Report, extJSON(t, x))
	require.ErrorContains(t, err, "does not cite a received record before it")
}

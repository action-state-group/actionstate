// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// words seals a message of the person's on dealID: their words, as committed.
func (p *side) words(dealID, label string) string { return p.message(dealID, "user", label) }

func (p *side) message(dealID, from, label string) string {
	p.t.Helper()
	d := p.journal(dealID, true, &dealprofile.MessageBody{From: from, ContentCommitment: nonceOf(label)})
	p.bind(dealID, int(p.now.Unix()), "message", d) // a place no other step has
	return d
}

// A buyer's return may rest on the person's own words instead of a check
// (x-deal-v1 PROFILE "A return"): a message of theirs about this deal, after the
// agreement, once.
func TestAReturnRestsOnThePersonsWords(t *testing.T) {
	ctx := t.Context()
	buyer, _, dealID := agreedFull(t)
	returned := func(note string) (Acted, error) {
		return buyer.store.Perform(ctx, dealID, PerformIn{Act: xdealv1.ActReturnUsed, Observed: "self", Note: note})
	}

	_, err := returned("")
	assert.Contains(t, inputReason(t, err), "rests on the person's own words")

	_, err = returned(buyer.message(dealID, "counterparty", "they say send it back"))
	assert.Contains(t, inputReason(t, err), "not a message of the person's")

	_, other, otherID := agreedFull(t)
	_, err = returned(other.words(otherID, "return the other"))
	assert.Contains(t, inputReason(t, err), "not about deal")

	note := buyer.words(dealID, "return it, used")
	got, err := returned(note)
	require.NoError(t, err)
	assert.Nil(t, got.Authorization)
	read, err := xdealv1.VerifyBook(got.Pair)
	require.NoError(t, err)
	body, ok := read.Record.Body.(*xdealv1.PerformBody)
	require.True(t, ok)
	assert.Nil(t, body.Check)
	assert.Equal(t, nonceOf("return it, used"), body.DetailCommitment, "the record points to the words it rests on")

	again, err := returned(note)
	require.NoError(t, err)
	assert.True(t, again.Again)
	assert.Equal(t, got.Digest, again.Digest)

	_, err = buyer.store.Perform(ctx, dealID, PerformIn{Act: xdealv1.ActReturnUnused, Observed: "self", Note: note})
	assert.Contains(t, inputReason(t, err), "already used by an earlier return")
}

// Times are whole seconds: words sealed in the agreement's own second are not
// taken as said after it.
func TestWordsOfTheAgreementsSecondAreRefused(t *testing.T) {
	buyer, _, dealID := agreedFull(t)
	var agreedAt string
	d, err := buyer.store.Deal(t.Context(), dealID)
	require.NoError(t, err)
	book, err := buyer.store.OwnBook(t.Context(), d)
	require.NoError(t, err)
	for _, r := range book {
		if r.Block.RecordType == xdealv1.TypeAgree {
			agreedAt = r.Block.At
		}
	}
	at, err := time.Parse(time.RFC3339, agreedAt)
	require.NoError(t, err)
	buyer.now = at.Add(-time.Minute) // the journal writer ticks one minute on
	note := buyer.words(dealID, "return it, used")
	_, err = buyer.store.Perform(t.Context(), dealID, PerformIn{Act: xdealv1.ActReturnUsed, Observed: "self", Note: note})
	assert.Contains(t, inputReason(t, err), "not said after the deal was agreed")
}

// A receipt states what the shop found: no check and no words. Every other act
// still rests on a check, and words stand in for none.
func TestOnlyAReturnActCitesNoCheck(t *testing.T) {
	ctx := t.Context()
	buyer, seller, dealID := agreedFull(t)

	got, err := seller.store.Perform(ctx, dealID, PerformIn{Act: xdealv1.ActReturnReceivedUsed, Observed: "inspected"})
	require.NoError(t, err)
	read, err := xdealv1.VerifyBook(got.Pair)
	require.NoError(t, err)
	body, ok := read.Record.Body.(*xdealv1.PerformBody)
	require.True(t, ok)
	assert.Nil(t, body.Check)

	seller.tick()
	_, err = seller.store.Perform(ctx, dealID, PerformIn{Act: "deliver", Observed: "carrier_scan"})
	require.Error(t, err)

	note := seller.words(dealID, "ship it")
	_, err = seller.store.Perform(ctx, dealID, PerformIn{Act: "deliver", Observed: "carrier_scan", Note: note})
	assert.Equal(t, "only a buyer's return with no check rests on the person's words", inputReason(t, err))
	buyer.tick()
}

// The words are a plain answer or they are asked again: nothing is read into
// free text (Sherlock on actionstate#3227).
func TestNamesConditionTakesOnlyAPlainAnswer(t *testing.T) {
	for words, want := range map[string]string{
		"used": "used", "Unused.": "unused", "I used it, return it": "used", "Please return it, I used it.": "used",
		"It\u2019s unused": "unused", "I have used it": "used", "Used. Return it.": "used", "I used it, I return it.": "used",
	} {
		assert.True(t, NamesCondition(words, want), words)
	}
	for _, words := range []string{
		"I haven\u2019t used it", "I haven't really used it", "I never actually used it", "I have not used it, send it back.",
		"Return the Used business laptop, I never opened it", "It is not unused, I opened it", "Please send it back.",
		"used or unused, I don't know", "",
	} {
		assert.False(t, NamesCondition(words, "used"), words)
		assert.False(t, NamesCondition(words, "unused"), words)
	}
}

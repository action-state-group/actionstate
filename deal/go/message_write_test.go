// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// This release reads sent_message and writes none (#3410): the journal
// writer refuses it, and a received one leaves the offer's state alone.
func TestNoMessageIsWrittenAndAReceivedOneEndsNothing(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	hex := strings.Repeat("a", 64)

	_, err := seller.store.SealJournal(ctx, dealID, JournalStep{Kind: xdealv1.TypeSentMessage, Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeSentMessage,
			Body: map[string]any{"conversation": hex, "previous": nil, "seen": nil, "to": nil, "content_commitment": hex}}}, nil
	}})
	assert.Contains(t, inputReason(t, err), "not written by this release")

	var before, after string
	_, err = seller.store.cfg.DB.ExecContext(ctx, `UPDATE deal_versions SET state='offered' WHERE deal_id=?`, dealID)
	require.NoError(t, err)
	state := `SELECT state FROM deal_versions WHERE deal_id=?`
	require.NoError(t, seller.store.cfg.DB.QueryRowContext(ctx, state, dealID).Scan(&before))
	require.NoError(t, seller.store.NoteReceived(ctx, Received{Sent: &xdealv1.Sent{Record: xdealv1.Record{
		Block: xdealv1.Block{RecordType: xdealv1.TypeSentMessage, DealID: dealID}, Body: xdealv1.SentMessageBody{Conversation: hex},
	}}}))
	require.NoError(t, seller.store.cfg.DB.QueryRowContext(ctx, state, dealID).Scan(&after))
	assert.Equal(t, before, after)
}

func TestNotWrittenYet(t *testing.T) {
	for name, body := range map[string]xdealv1.Body{
		"an offer's conversation": xdealv1.ProposeBody{Conversation: "c"},
		"an offer's messages":     &xdealv1.ProposeBody{Messages: &xdealv1.Messages{}},
		"an offer's replaces":     xdealv1.ProposeBody{Replaces: &xdealv1.Ref{}},
		"an agreement's messages": xdealv1.AgreeBody{Messages: &xdealv1.Messages{}},
		"an agreement's pin":      &xdealv1.AgreeBody{JournalPin: &xdealv1.JournalPin{}},
		"a message":               &xdealv1.SentMessageBody{},
		"a type embedding an ask": struct{ xdealv1.AskBody }{xdealv1.AskBody{To: xdealv1.AskToHolder}},
		"a sharing term":          xdealv1.ProposeBody{Sharing: []xdealv1.SharingEntry{{}}},
		"a sharing row":           xdealv1.ProposeBody{TermsRows: xdealv1.TermsRows{Rows: []xdealv1.Row{{Kind: xdealv1.RowKindSharing}}}},
		"an ask received":         &xdealv1.AskBody{To: xdealv1.AskToHolder},
		"an asker":                xdealv1.AskBody{Asker: &xdealv1.Party{Role: "carrier"}},
	} {
		assert.Error(t, notWrittenYet(body), name)
	}
	assert.NoError(t, notWrittenYet(xdealv1.ProposeBody{}))
	assert.NoError(t, notWrittenYet(&xdealv1.AgreeBody{}))
	assert.NoError(t, notWrittenYet(&xdealv1.AskBody{To: "counterparty"}))
}

// The deal-book writer refuses an agreement's new members.
func TestSealInBookRefusesTheNewAgreementMembers(t *testing.T) {
	_, seller, dealID := agreedFull(t)
	_, err := seller.store.SealInBook(t.Context(), dealID, BookRecord{Body: xdealv1.AgreeBody{JournalPin: &xdealv1.JournalPin{Root: strings.Repeat("a", 64)}}})
	assert.Contains(t, inputReason(t, err), "not written by this release")
}

// Validate holds the record, so a body given by pointer is checked again
// after it.
func TestSealInBookChecksTheBodyAfterValidate(t *testing.T) {
	_, seller, dealID := agreedFull(t)
	agree := &xdealv1.AgreeBody{Kind: xdealv1.KindAgreement}
	_, err := seller.store.SealInBook(t.Context(), dealID, BookRecord{Body: agree, Validate: func(xdealv1.Record) error {
		agree.JournalPin = &xdealv1.JournalPin{Root: strings.Repeat("a", 64)}
		return nil
	}})
	assert.Contains(t, inputReason(t, err), "not written by this release")
}

// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
)

// A store created before deal_v1_sends carried a binding reopens, gains the
// column (CREATE TABLE IF NOT EXISTS does not upgrade an existing table),
// reads an older send with no binding, and commits a new send's binding
// (evidencebook#1365). Opening again changes nothing.
func TestOpenUpgradesAStoreOfThePreviousSchema(t *testing.T) {
	ctx := t.Context()
	buyer, _, dealID := agreedBuyerFirst(t)
	_, err := buyer.db.ExecContext(ctx, `DROP TABLE deal_v1_sends`)
	require.NoError(t, err)
	_, err = buyer.db.ExecContext(ctx, `CREATE TABLE deal_v1_sends (
	deal_id TEXT NOT NULL,
	check_digest TEXT NOT NULL,
	event_n INTEGER NOT NULL,
	amount_minor INTEGER NOT NULL,
	currency TEXT NOT NULL,
	ref_type TEXT NOT NULL,
	ref_value TEXT NOT NULL,
	ref_json TEXT NOT NULL,
	reverses TEXT NOT NULL DEFAULT '',
	leg_digest TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (deal_id, check_digest)
)`)
	require.NoError(t, err)
	_, err = buyer.db.ExecContext(ctx, `INSERT INTO deal_v1_sends (deal_id, check_digest, event_n, amount_minor, currency, ref_type, ref_value, ref_json) VALUES ('old-deal', 'old-check', 1, 100, 'USD', 'ln.payment_hash', 'v', '{}')`)
	require.NoError(t, err)

	for range 2 {
		buyer.store, err = Open(ctx, buyer.store.cfg)
		require.NoError(t, err)
	}
	old, err := buyer.store.SendOf(ctx, "old-deal", "old-check")
	require.NoError(t, err)
	require.NotNil(t, old, "a send of the previous schema reads")
	assert.Empty(t, old.Binding, "and carries no binding")

	check := paidCheck(t, buyer, dealID, "upgraded")
	bound := json.RawMessage(`{"attempt":"after the upgrade"}`)
	_, err = buyer.store.SendPayment(ctx, dealID, SendIn{Check: check, PaymentRef: lnRef,
		Binding: func() (json.RawMessage, error) { return bound, nil }})
	require.NoError(t, err)
	send, err := buyer.store.SendOf(ctx, dealID, check)
	require.NoError(t, err)
	assert.JSONEq(t, string(bound), string(send.Binding))
}

// A store whose deal_v1_events predates record_type reopens and gains the
// column, reads an old row (no record type known: a lost record of it is
// taken to change an authorization), and stores the type of what it seals
// next.
func TestOpenUpgradesTheStepListWithItsRecordType(t *testing.T) {
	ctx := t.Context()
	buyer, _, dealID := agreedBuyerFirst(t)
	_, err := buyer.db.ExecContext(ctx, `DROP TABLE deal_v1_events`)
	require.NoError(t, err)
	_, err = buyer.db.ExecContext(ctx, `CREATE TABLE deal_v1_events (
	deal_id TEXT NOT NULL,
	n INTEGER NOT NULL,
	kind TEXT NOT NULL,
	local TEXT NOT NULL,
	record_digest TEXT NOT NULL,
	payload BLOB,
	PRIMARY KEY (deal_id, n)
)`)
	require.NoError(t, err)
	_, err = buyer.db.ExecContext(ctx, `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest) VALUES (?, 1, 'open', 'null', 'old')`, dealID)
	require.NoError(t, err)
	for range 2 {
		buyer.store, err = Open(ctx, buyer.store.cfg)
		require.NoError(t, err)
	}
	old, err := buyer.store.StoredSteps(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, old, 1)
	_, err = buyer.store.SealJournal(ctx, dealID, changeStep())
	require.NoError(t, err)
	var oldType, newType string
	require.NoError(t, buyer.db.QueryRowContext(ctx, `SELECT record_type FROM deal_v1_events WHERE deal_id=? AND n=1`, dealID).Scan(&oldType))
	require.NoError(t, buyer.db.QueryRowContext(ctx, `SELECT record_type FROM deal_v1_events WHERE deal_id=? AND n=2`, dealID).Scan(&newType))
	assert.Empty(t, oldType)
	assert.Equal(t, xdealv1.TypeDetailChange, newType)
}

// A payment-sent evidence step stores the type of its record.
func TestPaymentSentStepStoresItsRecordType(t *testing.T) {
	ctx := t.Context()
	buyer, _, dealID := agreedBuyerFirst(t)
	check := paidCheck(t, buyer, dealID, "typed")
	_, err := buyer.store.SendPayment(ctx, dealID, SendIn{Check: check, PaymentRef: lnRef})
	require.NoError(t, err)
	var sent string
	require.NoError(t, buyer.db.QueryRowContext(ctx, `SELECT record_type FROM deal_v1_events WHERE deal_id=? AND kind='act'`, dealID).Scan(&sent))
	assert.Equal(t, xdealv1.TypeEvidence, sent)
}

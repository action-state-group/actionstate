package readiness

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func filePack(rows ...Row) Pack { return Pack{Rows: rows} }

func merchantRow(id, check, answer string) Row {
	return Row{ID: id, Check: check, Answer: answer, Reason: "13.1", Side: sideMerchant, Rule: "1", Get: "get " + id}
}

func TestAFileTheSellerNamesNeverMeetsARow(t *testing.T) {
	p := filePack(merchantRow("proof", "delivery_proof", ""))
	f := Facts{Rails: []string{railCard}, Held: map[string]State{"delivery_proof": Unseen},
		Files: map[string]NamedFile{"delivery_proof": {Kind: "receipt_proof"}}}
	a := Evaluate(p, f, "13.1", sideMerchant)
	assert.Equal(t, ReadyIfFiles, a.State)
	assert.Equal(t, []string{"receipt_proof"}, a.Files)
	assert.Equal(t, SayReadyIfFiles+"receipt_proof", a.Say)
	require.Len(t, a.Rows, 1)
	assert.Equal(t, FileNamed, a.Rows[0].Verdict)
	assert.Equal(t, SayFileNamed+"; time not confirmed by anyone else", a.Rows[0].Say)

	f.Files["delivery_proof"] = NamedFile{Kind: "receipt_proof", CommittedBy: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	a = Evaluate(p, f, "13.1", sideMerchant)
	assert.Equal(t, SayFileNamed+"; a witness confirms it was committed before 2026-12-01T10:00:00Z", a.Rows[0].Say)

	f.Files["delivery_proof"] = NamedFile{Kind: "receipt_proof", SignedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), AfterDispute: true}
	a = Evaluate(p, f, "13.1", sideMerchant)
	assert.Equal(t, SayFileNamed+"; signed 2026-12-01T09:00:00Z by the seller's clock; time not confirmed by anyone else; named after the dispute was opened", a.Rows[0].Say)
	assert.Equal(t, ReadyIfFiles, a.State, "said, and still never met")

	// The time is not cut short: "before" stays true under a second.
	f.Files["delivery_proof"] = NamedFile{Kind: "receipt_proof", CommittedBy: time.Date(2026, 12, 1, 10, 0, 0, 900_000_000, time.UTC)}
	a = Evaluate(p, f, "13.1", sideMerchant)
	assert.Equal(t, SayFileNamed+"; a witness confirms it was committed before 2026-12-01T10:00:00.9Z", a.Rows[0].Say)

	// A row the file holds stays met; the named file adds nothing.
	f.Held["delivery_proof"] = Held
	a = Evaluate(p, f, "13.1", sideMerchant)
	assert.Equal(t, Ready, a.State)
	assert.Empty(t, a.Files)
}

func TestANamedFileBesideOtherRows(t *testing.T) {
	named := map[string]NamedFile{"delivery_proof": {Kind: "receipt_proof"}, checkLimitedPolicy: {Kind: "return_policy"}}
	rows := filePack(merchantRow("proof", "delivery_proof", ""), merchantRow("answered", "claim_answered", ""))
	held := func(claim State) Facts {
		return Facts{Rails: []string{railCard}, Files: named, Held: map[string]State{"claim_answered": claim}}
	}
	assert.Equal(t, ReadyIfFiles, Evaluate(rows, held(Held), "13.1", sideMerchant).State)
	missing := Evaluate(rows, held(Absent), "13.1", sideMerchant)
	assert.Equal(t, Missing, missing.State)
	assert.Empty(t, missing.Files)
	assert.Equal(t, NotEvaluable, Evaluate(rows, held(Unseen), "13.1", sideMerchant).State)

	policy := Evaluate(filePack(merchantRow("policy", checkLimitedPolicy, "")), held(Absent), "13.1", sideMerchant)
	assert.Contains(t, policy.Rows[0].Say, "the seller's own note and does not show the buyer saw the policy")
}

func TestOneAnswerWithNamedFiles(t *testing.T) {
	p := filePack(merchantRow("refund", "credit_issued", "refunded"), merchantRow("proof", "delivery_proof", "received"))
	f := Facts{Rails: []string{railCard}, Files: map[string]NamedFile{"delivery_proof": {Kind: "receipt_proof"}}}
	a := Evaluate(p, f, "13.1", sideMerchant)
	assert.Equal(t, ReadyIfFiles, a.State)
	assert.Equal(t, []string{"receipt_proof"}, a.Files)
	assert.Empty(t, a.Rows[0].Get, "the other answer asks for nothing")
	required, ok := a.OneAnswer()
	require.True(t, ok)
	assert.Equal(t, NotEvaluable, required.Verdict)
	assert.Equal(t, SayFileNamed, required.Say)

	// A whole answer held outranks one resting on a file.
	f.Held = map[string]State{"credit_issued": Held}
	a = Evaluate(p, f, "13.1", sideMerchant)
	assert.Equal(t, Ready, a.State)
	assert.Empty(t, a.Files)
	required, _ = a.OneAnswer()
	assert.Equal(t, Met, required.Verdict)
}

func TestTheOtherSideRestsOnNoSellerFile(t *testing.T) {
	row := merchantRow("received", "date_received", "")
	row.Side = "cardholder"
	a := Evaluate(filePack(row), Facts{Rails: []string{railCard}, Files: map[string]NamedFile{"date_received": {Kind: "x"}}}, "13.1", "cardholder")
	assert.Equal(t, Missing, a.State)
}

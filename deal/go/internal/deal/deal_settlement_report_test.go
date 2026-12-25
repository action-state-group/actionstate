// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The x402 adapter's positive vector: a constructed Base Sepolia payment of
// 10000 atomic units of its token, settled in a recorded transaction.
const (
	vectorTx    = "0x768ca5c170716362b0e854d1cad0135a3f881a9612f9d405f9ccfe23da91aba8"
	vectorAsset = "0x036CbD53842c5426634e7929541eC2318f3dCF7e"
	vectorPayee = "0x70997970c51812dc3a010c7d01b50e0d17dc79c8"
	vectorNonce = "0x3f6a2671a3eb2be72a05ef3eb8e7659278ffc1957eaaea70fe531037d8a02797"
)

type settlementCheckObject struct {
	PaymentPayload string          `json:"payment_payload"`
	SettleResponse string          `json:"settle_response"`
	Lookup         json.RawMessage `json:"lookup"`
	Report         json.RawMessage `json:"report"`
}

func vectorHeld(t *testing.T, edit func(*settlementCheckObject)) []byte {
	t.Helper()
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "adapters-x402", "cases", "positive", name))
		require.NoError(t, err)
		return b
	}
	object := settlementCheckObject{
		PaymentPayload: base64.StdEncoding.EncodeToString(read("payment-payload.octets")),
		SettleResponse: base64.StdEncoding.EncodeToString(read("settle-response.octets")),
		Lookup:         read("lookup.json"),
		Report:         json.RawMessage(`[{"property":"native_check","status":"PASS","method":"recorded"}]`),
	}
	if edit != nil {
		edit(&object)
	}
	out, err := json.Marshal(object)
	require.NoError(t, err)
	return out
}

// vectorWant is a row of 1 cent in a currency whose accepted token has 10000
// atomic units to the cent.
func vectorWant() settlementWant {
	return settlementWant{
		Transaction: vectorTx, Network: "eip155:84532", Nonce: vectorNonce, AmountMinor: 1, Currency: "USD",
		Payee:    func(a string) bool { return a == vectorPayee },
		Accepted: []acceptedAsset{{Network: "eip155:84532", Asset: vectorAsset, Currency: "USD", AtomicPerMinor: 10000}},
	}
}

func TestASettlementCountsOnlyAsTheDealRecordsIt(t *testing.T) {
	id, err := settlementFromCheck(vectorHeld(t, nil), vectorWant())
	require.NoError(t, err)
	assert.Regexp(t, "^[0-9a-f]{64}$", id)

	// A seller has no pay check: the one fitting transfer names the settlement.
	seller := vectorWant()
	seller.Nonce = ""
	got, err := settlementFromCheck(vectorHeld(t, nil), seller)
	require.NoError(t, err)
	assert.Equal(t, id, got)

	for name, change := range map[string]func(*settlementWant){
		"no payment reference":       func(w *settlementWant) { w.Transaction = "" },
		"another transaction":        func(w *settlementWant) { w.Transaction = "0x" + strings.Repeat("1", 64) },
		"another network":            func(w *settlementWant) { w.Network = "eip155:8453" },
		"another nonce":              func(w *settlementWant) { w.Nonce = "0x" + strings.Repeat("2", 64) },
		"another payee":              func(w *settlementWant) { w.Payee = func(string) bool { return false } },
		"no recorded payee":          func(w *settlementWant) { w.Payee = nil },
		"another amount":             func(w *settlementWant) { w.AmountMinor = 2 },
		"another currency":           func(w *settlementWant) { w.Currency = "EUR" },
		"no accepted token":          func(w *settlementWant) { w.Accepted = nil },
		"a token the host refuses":   func(w *settlementWant) { w.Accepted[0].Asset = "0x" + strings.Repeat("3", 40) },
		"a network the host refuses": func(w *settlementWant) { w.Accepted[0].Network = "eip155:8453" },
	} {
		want := vectorWant()
		change(&want)
		_, err := settlementFromCheck(vectorHeld(t, nil), want)
		assert.Error(t, err, name)
	}
}

// The result comes from the sealed objects, never from the report: a changed
// or missing object gets nothing whatever the report says.
func TestAChangedHeldObjectCountsNothing(t *testing.T) {
	passing := json.RawMessage(`[{"property":"native_check","status":"PASS","method":"recorded"}]`)
	for name, edit := range map[string]func(*settlementCheckObject){
		"no payload":  func(o *settlementCheckObject) { o.PaymentPayload = "" },
		"no response": func(o *settlementCheckObject) { o.SettleResponse = "" },
		"no lookup":   func(o *settlementCheckObject) { o.Lookup = nil },
		"another value in the payload": func(o *settlementCheckObject) {
			b, err := base64.StdEncoding.DecodeString(o.PaymentPayload)
			require.NoError(t, err)
			o.PaymentPayload = base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(string(b), `"value":"10000"`, `"value":"10001"`)))
		},
		"a failed transaction": func(o *settlementCheckObject) {
			o.Lookup = json.RawMessage(strings.Replace(string(o.Lookup), `"status": "0x1"`, `"status": "0x0"`, 1))
		},
	} {
		held := vectorHeld(t, func(o *settlementCheckObject) { edit(o); o.Report = passing })
		_, err := settlementFromCheck(held, vectorWant())
		assert.Error(t, err, name)
	}
}

func editPayload(t *testing.T, o *settlementCheckObject, old, new string) {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(o.PaymentPayload)
	require.NoError(t, err)
	require.Contains(t, string(b), old)
	o.PaymentPayload = base64.StdEncoding.EncodeToString([]byte(strings.Replace(string(b), old, new, 1)))
}

// One settlement has one identifier, and a seller with two fitting transfers
// gets nothing, whichever accepted token the second is in.
func TestOneSettlementOneIdentifier(t *testing.T) {
	id, err := settlementFromCheck(vectorHeld(t, nil), vectorWant())
	require.NoError(t, err)

	other := "0x" + strings.Repeat("1", 40)
	held := vectorHeld(t, func(o *settlementCheckObject) {
		editPayload(t, o, `"nonce":`, `"From":"`+other+`","nonce":`)
	})
	if got, err := settlementFromCheck(held, vectorWant()); err == nil {
		assert.Equal(t, id, got, "a member differing in letter case changes nothing")
	}

	second := vectorHeld(t, func(o *settlementCheckObject) {
		var lookup map[string]any
		require.NoError(t, json.Unmarshal(o.Lookup, &lookup))
		receipt := lookup["transaction_receipt"].(map[string]any)
		logs := receipt["logs"].([]any)
		for _, l := range logs {
			log := l.(map[string]any)
			if log["topics"].([]any)[0] == transferTopic {
				clone := map[string]any{}
				for k, v := range log {
					clone[k] = v
				}
				clone["address"] = other
				receipt["logs"] = append(logs, clone)
				break
			}
		}
		require.Len(t, receipt["logs"], len(logs)+1)
		o.Lookup, err = json.Marshal(lookup)
		require.NoError(t, err)
	})
	want := vectorWant()
	want.Nonce = ""
	_, err = settlementFromCheck(second, want)
	require.NoError(t, err, "the second token is not accepted")
	want.Accepted = append(want.Accepted, acceptedAsset{Network: want.Network, Asset: other, Currency: "USD", AtomicPerMinor: 10000})
	_, err = settlementFromCheck(second, want)
	assert.ErrorContains(t, err, "more than one authorization")

	_, err = settlementFromCheck(vectorHeld(t, func(o *settlementCheckObject) { o.Report = nil }), vectorWant())
	assert.ErrorContains(t, err, "no check report")
}

// A seller cannot tell two of the payer's authorizations apart, and a report
// that is no report does not count.
func TestASellerNeedsOneAuthorization(t *testing.T) {
	two := vectorHeld(t, func(o *settlementCheckObject) {
		var lookup map[string]any
		require.NoError(t, json.Unmarshal(o.Lookup, &lookup))
		receipt := lookup["transaction_receipt"].(map[string]any)
		logs := receipt["logs"].([]any)
		for _, l := range logs {
			log := l.(map[string]any)
			if topics := log["topics"].([]any); topics[0] == authorizationUsedTopic {
				clone := map[string]any{"address": log["address"], "data": log["data"], "topics": []any{topics[0], topics[1], "0x" + strings.Repeat("4", 64)}}
				receipt["logs"] = append(logs, clone)
				break
			}
		}
		require.Len(t, receipt["logs"], len(logs)+1)
		var err error
		o.Lookup, err = json.Marshal(lookup)
		require.NoError(t, err)
	})
	_, err := settlementFromCheck(two, vectorWant())
	require.NoError(t, err, "a buyer's nonce tells them apart")
	seller := vectorWant()
	seller.Nonce = ""
	_, err = settlementFromCheck(two, seller)
	assert.ErrorContains(t, err, "more than one authorization")

	for _, report := range []string{"false", "1", `"PASS"`, "null", "{}", "[]", "[false]", "[null]", `[{"property":"native_check"}]`, `[{"property":"native_check","status":"PASS","method":false}]`} {
		_, err := settlementFromCheck(vectorHeld(t, func(o *settlementCheckObject) { o.Report = json.RawMessage(report) }), vectorWant())
		assert.ErrorContains(t, err, "no check report", report)
	}
}

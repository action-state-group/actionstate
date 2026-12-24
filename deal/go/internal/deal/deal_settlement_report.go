// SPDX-License-Identifier: Apache-2.0

package deal

// The settlement check report a standard_history/9 card reads (SH §18.2,
// x-deal-v1 PROFILE §4): one held object with the x402 payment payload and
// settlement response, the holder's host's recorded transaction lookup and
// the check report. The result is read from the first three by running the
// x402 adapter's checks again, never from the report's words.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/go/store/adapter"
	"github.com/action-state-group/capsule-evidence/go/store/adapter/x402"
)

// settlementCheckType is the wrapped object type of a held settlement check.
const settlementCheckType = "x402-settlement-check"

// acceptedAsset is one token the host's settings accept for a currency:
// AtomicPerMinor atomic units make one minor unit of the currency.
type acceptedAsset struct {
	Network        string
	Asset          string
	Currency       string
	AtomicPerMinor int64
}

// settlementWant is what the deal's own records say the settlement must be.
type settlementWant struct {
	// Transaction and Network are the settle record's payment reference.
	Transaction, Network string
	// Nonce is the pay check's authorization nonce; empty when the holder
	// has no pay check or the check records none.
	Nonce       string
	AmountMinor int64
	Currency    string
	// Payee reports whether the deal's records name address as the payee.
	Payee    func(address string) bool
	Accepted []acceptedAsset
}

// settlementFromCheck is the identifier of the settlement the held object shows for
// want (the SHA-256 of the JCS form of {asset, network, nonce, payer}), or an
// error saying why the row gets none.
func settlementFromCheck(held []byte, want settlementWant) (string, error) {
	if want.Transaction == "" || want.Network == "" {
		return "", errors.New("the settle record has no payment reference")
	}
	// Members are read by their exact names, as the adapter reads them:
	// encoding/json matches a struct field in any letter case.
	object, err := exactObject(held)
	if err != nil {
		return "", fmt.Errorf("the held object: %w", err)
	}
	payload, err := base64.StdEncoding.DecodeString(textMember(object, "payment_payload"))
	if err != nil || len(payload) == 0 {
		return "", errors.New("the held object has no payment payload")
	}
	response, err := base64.StdEncoding.DecodeString(textMember(object, "settle_response"))
	if err != nil || len(response) == 0 {
		return "", errors.New("the held object has no settlement response")
	}
	if !readableReport(object["report"]) {
		return "", errors.New("the held object has no check report")
	}
	policy := adapter.TrustPolicy{Recorded: map[string]json.RawMessage{x402.RecordedLookup: object["lookup"]}}
	passed := false
	for _, r := range x402.CheckObjects(payload, response, nil, policy) {
		if adapter.CheckName(r) == x402.RowSettlementOnchain {
			passed = r.Status == adapter.Pass
		}
	}
	if !passed {
		return "", errors.New("settlement_onchain does not pass")
	}
	// settlement_onchain passed, so these parse and the lookup is of the
	// response's transaction on its network.
	res, err := exactObject(response)
	if err != nil {
		return "", fmt.Errorf("the settlement response: %w", err)
	}
	pay, err := exactObject(payload)
	if err != nil {
		return "", fmt.Errorf("the payment payload: %w", err)
	}
	accepted, errA := exactObject(pay["accepted"])
	inner, errP := exactObject(pay["payload"])
	auth, errB := exactObject(inner["authorization"])
	var lookup x402.Lookup
	if err := errors.Join(errA, errP, errB, json.Unmarshal(object["lookup"], &lookup)); err != nil {
		return "", fmt.Errorf("the held object: %w", err)
	}
	asset, from, to, nonce := textMember(accepted, "asset"), textMember(auth, "from"), textMember(auth, "to"), textMember(auth, "nonce")
	if !strings.EqualFold(textMember(res, "transaction"), want.Transaction) || textMember(res, "network") != want.Network || textMember(accepted, "network") != want.Network {
		return "", errors.New("another transaction or network than the settle record's")
	}
	if want.Nonce != "" && !strings.EqualFold(nonce, want.Nonce) {
		return "", errors.New("another nonce than the pay check's")
	}
	value, ok := new(big.Int).SetString(textMember(auth, "value"), 10)
	if !ok {
		return "", errors.New("the authorization value is not a number")
	}
	if !acceptedAmount(want, asset, value) {
		return "", errors.New("not an accepted token and amount for the row")
	}
	if want.Payee == nil || !want.Payee(strings.ToLower(to)) {
		return "", errors.New("the deal's records do not name this payee")
	}
	// With no nonce to tell them apart, the chain's events do not say which
	// of the payer's authorizations paid the payee: there must be one.
	if want.Nonce == "" && (fittingTransfers(lookup, want, to) != 1 || authorizationsBy(lookup, asset, from) != 1) {
		return "", errors.New("more than one authorization in the transaction may fit the payee and amount")
	}
	return canonical.JSONDigest(map[string]any{
		"asset": strings.ToLower(asset), "network": want.Network,
		"nonce": strings.ToLower(nonce), "payer": strings.ToLower(from),
	})
}

// acceptedAmount reports whether value of asset is the row's amount in a token
// the host accepts for its currency.
func acceptedAmount(want settlementWant, asset string, value *big.Int) bool {
	for _, a := range want.Accepted {
		if a.Network != want.Network || !strings.EqualFold(a.Asset, asset) || a.Currency != want.Currency || a.AtomicPerMinor <= 0 {
			continue
		}
		if value.Cmp(new(big.Int).Mul(big.NewInt(want.AmountMinor), big.NewInt(a.AtomicPerMinor))) == 0 {
			return true
		}
	}
	return false
}

// transferTopic is keccak256("Transfer(address,address,uint256)").
const transferTopic = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

// fittingTransfers counts the recorded transaction's transfers to the payee
// that fit the row in any accepted token.
func fittingTransfers(lookup x402.Lookup, want settlementWant, payee string) int {
	if lookup.TransactionReceipt == nil {
		return 0
	}
	n := 0
	for _, log := range lookup.TransactionReceipt.Logs {
		if len(log.Topics) != 3 || !strings.EqualFold(log.Topics[0], transferTopic) {
			continue
		}
		to := log.Topics[2]
		amount, ok := new(big.Int).SetString(strings.TrimPrefix(log.Data, "0x"), 16)
		if ok && len(to) == 66 && strings.EqualFold("0x"+to[26:], payee) && acceptedAmount(want, log.Address, amount) {
			n++
		}
	}
	return n
}

// authorizationUsedTopic is keccak256("AuthorizationUsed(address,bytes32)").
const authorizationUsedTopic = "0x98de503528ee59b575ef0c0a2576a82497bfc029a5685b209e9ec333479b10a5"

// authorizationsBy counts the asset's authorizations of payer used in the
// recorded transaction.
func authorizationsBy(lookup x402.Lookup, asset, payer string) int {
	if lookup.TransactionReceipt == nil {
		return 0
	}
	n := 0
	for _, log := range lookup.TransactionReceipt.Logs {
		if strings.EqualFold(log.Address, asset) && len(log.Topics) == 3 && strings.EqualFold(log.Topics[0], authorizationUsedTopic) &&
			len(log.Topics[1]) == 66 && strings.EqualFold("0x"+log.Topics[1][26:], payer) {
			n++
		}
	}
	return n
}

// readableReport reports whether data is a check report: a non-empty list of
// property results, each naming its property and status.
func readableReport(data []byte) bool {
	var results []map[string]json.RawMessage
	if json.Unmarshal(data, &results) != nil || len(results) == 0 {
		return false
	}
	for _, r := range results {
		if textMember(r, "property") == "" || textMember(r, "status") == "" {
			return false
		}
	}
	return true
}

// exactObject is a JSON object's members under their exact names.
func exactObject(data []byte) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// textMember is a string member, empty when absent or not a string.
func textMember(m map[string]json.RawMessage, name string) string {
	var s string
	if json.Unmarshal(m[name], &s) != nil {
		return ""
	}
	return s
}

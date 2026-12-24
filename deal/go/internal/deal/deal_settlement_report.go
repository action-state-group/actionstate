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

type settlementCheckObject struct {
	PaymentPayload string          `json:"payment_payload"`
	SettleResponse string          `json:"settle_response"`
	Lookup         json.RawMessage `json:"lookup"`
	Report         json.RawMessage `json:"report"`
}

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
	var object settlementCheckObject
	if err := json.Unmarshal(held, &object); err != nil {
		return "", fmt.Errorf("the held object: %w", err)
	}
	payload, err := base64.StdEncoding.DecodeString(object.PaymentPayload)
	if err != nil || len(payload) == 0 {
		return "", errors.New("the held object has no payment payload")
	}
	response, err := base64.StdEncoding.DecodeString(object.SettleResponse)
	if err != nil || len(response) == 0 {
		return "", errors.New("the held object has no settlement response")
	}
	policy := adapter.TrustPolicy{Recorded: map[string]json.RawMessage{x402.RecordedLookup: object.Lookup}}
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
	var res struct {
		Transaction string `json:"transaction"`
		Network     string `json:"network"`
	}
	var pay struct {
		Accepted struct {
			Asset   string `json:"asset"`
			Network string `json:"network"`
		} `json:"accepted"`
		Payload struct {
			Authorization struct {
				From  string `json:"from"`
				To    string `json:"to"`
				Value string `json:"value"`
				Nonce string `json:"nonce"`
			} `json:"authorization"`
		} `json:"payload"`
	}
	var lookup x402.Lookup
	if err := errors.Join(json.Unmarshal(response, &res), json.Unmarshal(payload, &pay), json.Unmarshal(object.Lookup, &lookup)); err != nil {
		return "", fmt.Errorf("the held object: %w", err)
	}
	auth := pay.Payload.Authorization
	if !strings.EqualFold(res.Transaction, want.Transaction) || res.Network != want.Network || pay.Accepted.Network != want.Network {
		return "", errors.New("another transaction or network than the settle record's")
	}
	if want.Nonce != "" && !strings.EqualFold(auth.Nonce, want.Nonce) {
		return "", errors.New("another nonce than the pay check's")
	}
	value, ok := new(big.Int).SetString(auth.Value, 10)
	if !ok {
		return "", errors.New("the authorization value is not a number")
	}
	if !acceptedAmount(want, pay.Accepted.Asset, value) {
		return "", errors.New("not an accepted token and amount for the row")
	}
	if want.Payee == nil || !want.Payee(strings.ToLower(auth.To)) {
		return "", errors.New("the deal's records do not name this payee")
	}
	if want.Nonce == "" && transfersTo(lookup, pay.Accepted.Asset, auth.To, value) != 1 {
		return "", errors.New("more than one transfer in the transaction fits the payee and amount")
	}
	return canonical.JSONDigest(map[string]any{
		"asset": strings.ToLower(pay.Accepted.Asset), "network": want.Network,
		"nonce": strings.ToLower(auth.Nonce), "payer": strings.ToLower(auth.From),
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

// transfersTo counts the asset's transfers of value to the payee in the
// recorded transaction.
func transfersTo(lookup x402.Lookup, asset, payee string, value *big.Int) int {
	if lookup.TransactionReceipt == nil {
		return 0
	}
	n := 0
	for _, log := range lookup.TransactionReceipt.Logs {
		if !strings.EqualFold(log.Address, asset) || len(log.Topics) != 3 || !strings.EqualFold(log.Topics[0], transferTopic) {
			continue
		}
		to := log.Topics[2]
		amount, ok := new(big.Int).SetString(strings.TrimPrefix(log.Data, "0x"), 16)
		if ok && len(to) == 66 && strings.EqualFold("0x"+to[26:], payee) && amount.Cmp(value) == 0 {
			n++
		}
	}
	return n
}

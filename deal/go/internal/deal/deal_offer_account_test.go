package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	offeredAccount = "GB29NWBK60161331926819"
	otherAccount   = "DE89370400440532013000"
)

var offeredAccountSpaced = `{"bank_account": "GB29 NWBK 6016 1331 9268 19"}`

func offerFileAccount(t *testing.T, path string) offerAccount {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var f map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &f))
	var a offerAccount
	require.NoError(t, json.Unmarshal(f[offerAccountMember], &a))
	return a
}

// An offer signs a digest of its account; the number is beside it, for the
// buyer, and in no record, copy or output (actionstate#3842).
func TestAnOfferSignsNoAccountNumber(t *testing.T) {
	bundles := map[string]string{}
	h := placeDealOffering(t, offerWithConditions(offeredAccountSpaced))
	a := offerFileAccount(t, h.offerFile)
	assert.Equal(t, offeredAccount, a.Number)
	require.Len(t, a.Nonce, 64)
	raw, err := os.ReadFile(h.offerFile)
	require.NoError(t, err)
	pair, _, err := takeOfferAccount(raw)
	require.NoError(t, err)
	bundles["the signed offer"] = string(pair)
	for _, audience := range []string{"counterparty", "audit"} {
		path := filepath.Join(t.TempDir(), "copy.json")
		dealRun(t, "report", "--deal", h.dealID, "--share", audience, "--to", "the reader", "--bundle", path)
		b, err := os.ReadFile(path)
		require.NoError(t, err)
		bundles[audience] = string(b)
	}
	page := filepath.Join(t.TempDir(), "own.html")
	dealRun(t, "report", "--deal", h.dealID, "--html", page)
	own, err := os.ReadFile(page)
	require.NoError(t, err)
	bundles["your own page"] = withoutViewerRuntime(own)
	for _, path := range []string{h.sellerAgree, h.buyerAgr} {
		b, err := os.ReadFile(path)
		require.NoError(t, err)
		bundles[path] = string(b)
	}
	for name, b := range bundles {
		assert.NotContains(t, b, offeredAccount, name)
		assert.NotContains(t, b, "6016 1331", name)
		assert.NotContains(t, b, a.Nonce, name)
	}

	same := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"`+offeredAccount+`"}}}`))
	changed := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"`+otherAccount+`"}}}`))
	for name, out := range map[string]map[string]any{"the same account": same, "another account": changed} {
		b, err := json.Marshal(out)
		require.NoError(t, err)
		assert.NotContains(t, string(b), a.Nonce, name)
		assert.NotContains(t, string(b), offeredAccount, name)
		assert.NotContains(t, string(b), otherAccount, name)
		if name == "another account" {
			assert.Contains(t, string(b), "does not match the number in the signed offer")
			assert.Contains(t, string(b), "3000")
			assert.Contains(t, string(b), "6819")
		} else {
			assert.NotContains(t, string(b), "terms_changed", name)
			assert.NotContains(t, string(b), "does not match", name)
		}
	}
}

// A changed file is refused, and one whose number did not arrive is kept and
// never reads as a match.
func TestANumberBesideAnOfferIsHeldToItsDigest(t *testing.T) {
	for name, withNumber := range map[string]bool{"with the number": true, "without it": false} {
		t.Run(name, func(t *testing.T) {
			usePluginVerify(t)
			buyer, seller := newV1Side(t), newV1Side(t)
			dir := t.TempDir()
			file := filepath.Join(dir, "offer.json")
			sells := strings.Replace(offerWithConditions(offeredAccountSpaced)(buyer.party.signer), `"role": "buyer"`, `"role": "seller"`, 1)
			input := writeJSON(t, sells)
			res := dealRun(t, "offer", "--input", input, "--out", file)
			again := filepath.Join(dir, "again.json")
			dealRun(t, "offer", "--input", input, "--out", again)
			assert.NotEqual(t, offerFileAccount(t, file).Nonce, offerFileAccount(t, again).Nonce, "each offer has its own value")
			raw, err := os.ReadFile(file)
			require.NoError(t, err)
			assert.Equal(t, offeredAccount, offerFileAccount(t, file).Number)
			assert.NotEmpty(t, seller.party.signer)

			checked, err := invoke(t, "", "--profile", "deal", "verify", "--capsule", file)
			require.NoError(t, err, checked)
			assert.NotContains(t, checked, offeredAccount)
			elsewhere := strings.Replace(sells, `"role": "seller"`, `"role": "seller", "pack_url": "https://kettle.example/`+offeredAccount+`"`, 1)
			signed := offerAccountForm(mustPropose(t, file))
			copied := strings.Replace(sells, "GB29 NWBK 6016 1331 9268 19", signed, 1)
			assert.Contains(t, v1Err(t, "offer", "--input", writeJSON(t, copied), "--out", filepath.Join(dir, "copied.json")), "not a fingerprint")
			assert.Contains(t, v1Err(t, "offer", "--input", writeJSON(t, elsewhere), "--out", filepath.Join(dir, "else.json")), "outside terms.conditions.bank_account")

			buyer.act(t)
			altered := filepath.Join(dir, "altered.json")
			require.NoError(t, os.WriteFile(altered, []byte(strings.Replace(string(raw), offeredAccount, otherAccount, 1)), 0o600))
			msg := v1Err(t, "receive", altered)
			assert.Contains(t, msg, "is not the one the offer signed")
			assert.NotContains(t, msg, otherAccount)
			if !withNumber {
				pair, _, err := takeOfferAccount(raw)
				require.NoError(t, err)
				file = filepath.Join(dir, "bare.json")
				require.NoError(t, os.WriteFile(file, pair, 0o600))
			}
			got := dealRun(t, "receive", file)
			assert.NotContains(t, got["bank_account"], offeredAccount)
			dealID := res["deal_id"].(string)
			dealRun(t, "agree", res["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(dir, "a.json"))
			// The account is asked for too, and recorded before any check.
			intent := strings.TrimSuffix(v1BuyerIntent, "}") + `,"asked":{"conditions":{"bank_account":"` + offeredAccount + `"}}}`
			require.NotEqual(t, v1BuyerIntent, intent)
			dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, intent), "--opening", writeJSON(t, v1Opening))
			if withNumber {
				secret := offerFileAccount(t, file)
				for _, ref := range []string{secret.Number, "order-" + secret.Number, secret.Nonce, "order-" + secret.Nonce} {
					in := fmt.Sprintf(payInput, `,"payment_ref":"`+ref+`"`)
					msg := v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
					assert.Contains(t, msg, "payment_ref")
					assert.NotContains(t, msg, ref)
				}
			}
			if withNumber {
				signed := offerAccountForm(mustPropose(t, file))
				withSession(t, func(s *dealSession) {
					events, err := s.v1StoredEvents(t.Context(), dealID)
					require.NoError(t, err)
					asked := ""
					for _, se := range events {
						for _, terms := range eventTerms(se.Event) {
							asked += terms.Conditions[bankAccountCondition]
						}
					}
					assert.Contains(t, asked, signed, "the first intent records it as the offer did")
				})
			}
			out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"`+offeredAccount+`"}}}`))
			b, err := json.Marshal(out)
			require.NoError(t, err)
			assert.NotContains(t, string(b), offeredAccount)
			if withNumber {
				assert.NotContains(t, string(b), "did not arrive")
				assert.NotContains(t, string(b), "does not match")
				assert.NotContains(t, string(b), "terms_changed")
			} else {
				assert.Contains(t, string(b), "did not arrive")
				assert.Contains(t, got["bank_account"], "did not arrive")
				// The account asked for is not called another one, with the
				// number given again or not.
				for _, in := range []string{`{"action":"commit"}`, `{"action":"commit","terms":{"conditions":{"bank_account":"` + offeredAccount + `"}}}`} {
					again, err := json.Marshal(dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in)))
					require.NoError(t, err)
					assert.NotContains(t, string(again), "another account", in)
					assert.NotContains(t, string(again), "not the same account", in)
				}
				omitted := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"commit"}`))
				assert.Contains(t, omitted["card"], "I cannot compare the bank account you asked for (ending 6819)")
				assert.NotContains(t, omitted["card"], "not what you asked for")
				// Paying the account typed again is not called paying
				// another one: the offer's number cannot be compared.
				pay := func(conditions string) map[string]any {
					in := fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"bank_transfer","refundable":false}`)
					return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, strings.Replace(in, `"terms":{`, `"terms":{`+conditions, 1)))
				}
				named := pay(`"conditions":{"bank_account":"` + offeredAccount + `"},`)
				assert.Contains(t, named["card"], "could not check")
				assert.NotContains(t, named["card"], "not the same account")
				assert.Contains(t, named["card"], "I cannot tell whether this is the bank account agreed")
				assert.Contains(t, named["card"], "call Kettle Shop on a number you already had")
				silent := pay(`"conditions":{"bank_account":""},`)
				id := silent["check_id"].(string)
				dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", id, "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, silent["card"].(string)))
				// The send gets past the account: what stops it here is the
				// other side's proof, which this test gives none of.
				assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", "iso20022.end_to_end_id", "--payment-ref-debtor-agent", "NWBKGB2L", "--paid-account", offeredAccount), "no_counterparty_proof")
			}
		})
	}
}

func mustPropose(t *testing.T, path string) xdealv1.Record {
	t.Helper()
	pair, _, err := takeOfferAccount(mustRead(t, path))
	require.NoError(t, err)
	sent, err := xdealv1.VerifySent(pair, nil)
	require.NoError(t, err)
	return sent.Record
}

// A seller settles with no step of their own: the offer they hold still keeps
// its number and value out of the settlement.
func TestASettlementWithNoStepCarriesNeitherNumberNorValue(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, func(key string) string {
		return strings.Replace(paymentOffer(key), `"terms": {`, `"terms": {"conditions": `+offeredAccountSpaced+`,`, 1)
	})
	secret := offerFileAccount(t, h.offerFile)
	h.seller.act(t)
	for _, ref := range []string{secret.Number, secret.Nonce} {
		msg := v1Err(t, "settle", "--deal", h.dealID, "--payment-ref-type", merchantOrderType, "--payment-ref", ref, "--payment-ref-origin", "https://kettle.example",
			"--received", "6000", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "payee.json"))
		assert.NotContains(t, msg, ref)
		// The number is refused as an account before the settlement is read.
		assert.Regexp(t, "refusing|give the payment's own reference", msg)
	}
}

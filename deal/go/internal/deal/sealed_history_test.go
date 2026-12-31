// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	totalStop = "This payment was not made: your running total includes that deal, and its amount can't be read. " +
		"Nothing can repair this record yet, so your agent can't make payments that count toward this total"
	totalTail = ". Keep the deal folder as it is. You can still pay yourself, but this check won't cover it."
)

// paidOnce is a buyer's store under a passing rules checker holding one sent
// $30 card payment, and a second agreed deal with the same shop.
func paidOnce(t *testing.T) (h *handshakeV1, second, checker string) {
	t.Helper()
	h = agreedBoth(t, lampAt(3000))
	h.buyer.act(t)
	checker = pinStubChecker(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	first := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay))
	require.Equal(t, "pass", first["verdict"], "%v", first)
	dealRun(t, "settle", "--deal", h.dealID, "--check", first["check_id"].(string), "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	second = secondDeal(t, h, 6000)
	return h, second, checker
}

// paymentsGiven are the history entries the checker was last given that hold
// an amount.
func paymentsGiven(t *testing.T, checker string) (out []map[string]any) {
	t.Helper()
	for _, h := range checkerInput(t, checker)["history"].([]any) {
		out = append(out, h.(map[string]any))
	}
	return out
}

func shopFirstTime(t *testing.T, dealID string, who dealWho) bool {
	t.Helper()
	s, err := openDealSession(t.Context(), dealProfile(t))
	require.NoError(t, err)
	defer func() { require.NoError(t, s.close()) }()
	m, err := s.counterpartyMemory(t.Context(), dealID)
	require.NoError(t, err)
	return m.firstTime(counterpartyKeys(who, "web"))
}

var kettleShop = dealWho{Name: "Kettle Shop", Domain: "kettle.example"}

func TestAnUneditedPaymentIsAnEarlierDealing(t *testing.T) {
	_, second, checker := paidOnce(t)
	dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))
	paid := paymentsGiven(t, checker)
	require.Len(t, paid, 1)
	assert.Contains(t, mustJSONString(t, paid[0]), `"amount_minor":3000`)
	assert.Contains(t, paid[0], "counterparty_profile")
	assert.False(t, shopFirstTime(t, second, kettleShop))
}

// A lowered amount is counted as sealed, and the deal is no earlier dealing.
func TestALoweredEarlierAmountIsCountedAsSealed(t *testing.T) {
	for name, tables := range map[string]int{"the act": 1, "the act and the send": 2} {
		t.Run(name, func(t *testing.T) {
			h, second, checker := paidOnce(t)
			replaceLocal(t, h.dealID, "act", `"amount_minor":3000`, `"amount_minor":100`)
			if tables == 2 {
				execStore(t, `UPDATE deal_v1_sends SET amount_minor=100 WHERE deal_id=?`, h.dealID)
			}
			dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))
			paid := paymentsGiven(t, checker)
			require.Len(t, paid, 1)
			assert.Contains(t, mustJSONString(t, paid[0]), `"amount_minor":3000`)
			assert.NotContains(t, paid[0], "counterparty_profile")
			assert.NotContains(t, paid[0], "counterparty")
			assert.True(t, shopFirstTime(t, second, kettleShop))
		})
	}
}

// A payment a total covers that cannot be shown stops this deal and a new
// one, and stops no longer once it leaves the total's period.
func TestAHoleInACoveredPaymentStops(t *testing.T) {
	for name, edit := range map[string]func(t *testing.T, id string){
		"its step deleted": func(t *testing.T, id string) {
			execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND kind='act'`, id)
		},
		"its step and send deleted": func(t *testing.T, id string) {
			execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND kind='act'`, id)
			execStore(t, `DELETE FROM deal_v1_sends WHERE deal_id=?`, id)
		},
		"its opening of the commitment lost": func(t *testing.T, id string) {
			execStore(t, `UPDATE deal_v1_events SET local=json_remove(local,'$.nonces') WHERE deal_id=? AND kind='act'`, id)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, second, _ := paidOnce(t)
			edit(t, h.dealID)
			third := secondDeal(t, h, 6000)
			var msg string
			for _, deal := range []string{second, third} {
				out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", deal, "--input", writeJSON(t, cardPay))
				require.Error(t, err, out)
				msg = cli.SafeError(err)
				assert.Contains(t, msg, totalStop)
				assert.Contains(t, msg, "in deal "+h.dealID)
				assert.NotContains(t, msg, "new deal")
				assert.NotContains(t, msg, "backup")
				assert.True(t, strings.HasSuffix(msg, totalTail), msg)
			}
			_, after, ok := strings.Cut(msg, "count toward this total until ")
			require.True(t, ok, msg)
			date, _, ok := strings.Cut(after, ". Keep")
			require.True(t, ok, msg)
			until, err := time.ParseInLocation("Jan 2, 2006", date, time.Local)
			require.NoError(t, err)
			setClock(t, frozenAt(until.Add(24*time.Hour)))
			out := dealRun(t, "check", "--deal", third, "--input", writeJSON(t, cardPay))
			assert.NotEmpty(t, out["check_id"])
		})
	}
}

// With nothing totalled, the same hole stops no other deal.
func TestAHoleStopsNothingWhereNothingIsTotalled(t *testing.T) {
	h, second, _ := paidOnce(t)
	unpinChecker(t)
	execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND kind='act'`, h.dealID)
	out := dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))
	assert.NotEmpty(t, out["check_id"])
}

// A payment a running total needs, removed with the store's own removal,
// which leaves its trace, stops the next payment of another deal and of a new
// one, settled or still in flight: the total is never taken without it.
func TestARemovedPaymentRecordStops(t *testing.T) {
	for _, state := range []evidencebook.RetentionState{evidencebook.Withheld, evidencebook.Deleted} {
		for _, settled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, settled %v", state, settled), func(t *testing.T) {
				h, second, _, check := sentOnce(t)
				if settled {
					dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref-type", "x-deal-v1.merchant_order",
						"--payment-ref", "A-1", "--payment-ref-origin", "https://kettle.example", "--out", filepath.Join(t.TempDir(), "s.json"))
				}
				var record string
				require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts WHERE name='payload-1' AND instr(CAST(content_bytes AS TEXT),'"payment_sent"')>0`).Scan(&record))
				removeRecord(t, record, state)
				for _, deal := range []string{second, secondDeal(t, h, 6000)} {
					out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", deal, "--input", writeJSON(t, cardPay))
					require.Error(t, err, out)
					assert.Contains(t, cli.SafeError(err), "Record "+record+" (payment) in deal "+h.dealID+" is missing on this computer. "+totalStop)
					assert.NotContains(t, out, `"check_id"`)
				}
			})
		}
	}
}

// A payment written into the store that was never sealed is no payment, and
// its shop is still new.
func TestAForgedEarlierPaymentIsNone(t *testing.T) {
	h := agreedBoth(t, lampAt(3000))
	h.buyer.act(t)
	checker := pinStubChecker(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	// A whole deal copied from a real one under another name, with a payment.
	for _, query := range []string{
		`INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload, record_type)
			SELECT 'forged', n, kind, replace(replace(local, deal_id, 'forged'), 'kettle', 'teapot'), 'f' || substr(record_digest, 2), NULL, record_type FROM deal_v1_events WHERE deal_id=? AND n<3`,
		`INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload, record_type)
			SELECT 'forged', 3, 'act', json_object('deal_id','forged','n',3,'kind','act','at',strftime('%Y-%m-%dT%H:%M:%SZ','now'),
				'act',json_object('action','pay','amount_minor',3000,'currency','USD','direction','out','authorized_by','x')), 'aa', NULL, '' FROM deal_v1_events WHERE deal_id=? AND n=1`,
		// And a payment added to the real, never paid, deal.
		`INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload, record_type)
			SELECT deal_id, 90, 'act', json_object('deal_id',deal_id,'n',90,'kind','act','at',strftime('%Y-%m-%dT%H:%M:%SZ','now'),
				'act',json_object('action','pay','amount_minor',3000,'currency','USD','direction','out','authorized_by','x')), 'bb', NULL, '' FROM deal_v1_events WHERE deal_id=? AND n=1`,
	} {
		execStore(t, query, h.dealID)
	}
	second := secondDeal(t, h, 6000)
	assert.True(t, shopFirstTime(t, second, dealWho{Name: "Teapot Shop", Domain: "teapot.example"}))
	dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))
	assert.Empty(t, paymentsGiven(t, checker))
}

// A store restored whole from before a payment holds nothing that says the
// payment was made: a known limit.
func TestAnOlderRestoredStoreIsNotSeen(t *testing.T) {
	h := agreedBoth(t, lampAt(3000))
	h.buyer.act(t)
	checker := pinStubChecker(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	first := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay))
	dir := filepath.Dir(dealProfile(t).Connection.Database)
	backup := t.TempDir()
	require.NoError(t, os.CopyFS(backup, os.DirFS(dir)))
	dealRun(t, "settle", "--deal", h.dealID, "--check", first["check_id"].(string), "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	require.NoError(t, filepath.WalkDir(backup, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(backup, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, rel), raw, 0o600)
	}))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay))
	assert.Empty(t, paymentsGiven(t, checker))
}

const (
	cardNotRefundable = `{"action":"pay","amount_minor":3000,"authorized_max_minor":3000,"terms":{"item":"lamp","price_minor":3000,"currency":"USD"},"payment_ref_after_payment":true,"recourse":{"rail":"card","refundable":false}}`
	cardRefundable    = `{"action":"pay","amount_minor":3000,"authorized_max_minor":3000,"terms":{"item":"lamp","price_minor":3000,"currency":"USD"},"payment_ref_after_payment":true,"recourse":{"rail":"card","refundable":true}}`
	byZelle           = `{"action":"pay","amount_minor":3000,"authorized_max_minor":3000,"terms":{"item":"lamp","price_minor":3000,"currency":"USD"},"payment_ref_after_payment":true,"recourse":{"rail":"zelle","refundable":true}}`
)

// A payment recorded both ways is asked about, and the rules read it as not
// refundable.
func TestAPaymentRecordedBothWaysIsNotRefundable(t *testing.T) {
	h := agreedBoth(t, lampAt(3000))
	h.buyer.act(t)
	checker := pinStubChecker(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardNotRefundable))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardRefundable))
	assert.Equal(t, false, out["proceed"], "%v", out)
	assert.Contains(t, differenceTexts(out), refundableBothLine)
	assert.Contains(t, out["card"], refundableBothLine)
	record := mustJSONString(t, checkerInput(t, checker)["record"])
	assert.Contains(t, record, `"refundable":false`)
	assert.NotContains(t, record, `"refundable":true`)
}

func TestAWayToPayThatChangedIsAsked(t *testing.T) {
	h := agreedBoth(t, lampAt(3000))
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardRefundable))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, byZelle))
	assert.Equal(t, false, out["proceed"], "%v", out)
	assert.Contains(t, differenceTexts(out), "Payment changed since it was agreed")
}

// Where the stored agreement already matches the check, an earlier check's way
// to pay that differs is said.
func TestAnEarlierChecksWayToPayIsSaid(t *testing.T) {
	stored := dealRecourse{Rail: "zelle"}
	s := dealState{said: []dealRecourse{{Rail: "card"}}, agreedRecourse: stored}
	got := wayToPayAsks(s, dealSnapshot{Action: "pay"}, stored, nil)
	require.Len(t, got, 1)
	assert.Equal(t, "The way to pay changed: earlier this deal said "+railName("card")+", now it says "+railName("zelle")+".", got[0].Text)
}

// The stored way to pay changed to match a later checkout: what an earlier
// check sealed still says the first one, so the check stops.
func TestAnOpeningRewrittenToMatchTheCheckoutStops(t *testing.T) {
	h := agreedBoth(t, lampAt(3000))
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardRefundable))
	replaceLocal(t, h.dealID, "open", `"rail":"card"`, `"rail":"zelle"`)
	redigestOpening(t, h.dealID)
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", h.dealID, "--input", writeJSON(t, byZelle))
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "no longer match what was sealed")
}

func TestEveryEarlierWayToPayIsNamed(t *testing.T) {
	said := []dealRecourse{{Rail: "card"}, {Rail: "zelle"}, {Rail: "card"}, {Rail: "wire"}}
	assert.Equal(t, railName("card")+" and "+railName("zelle"), saidRails(said, dealRecourse{Rail: "wire"}))
	assert.Equal(t, railName("card")+", "+railName("zelle")+" and "+railName("wire"), saidRails(said, dealRecourse{Rail: "paypal"}))
}

func TestStricterWay(t *testing.T) {
	yes, no := true, false
	card, zelle := dealRecourse{Rail: "card", Refundable: &yes}, dealRecourse{Rail: "zelle", Refundable: &no}
	use, rail, both := stricterWay([]dealRecourse{zelle}, card)
	assert.Equal(t, "zelle", use.Rail)
	assert.Equal(t, "zelle", rail)
	assert.False(t, both)
	use, rail, _ = stricterWay([]dealRecourse{card}, zelle)
	assert.Equal(t, "zelle", use.Rail)
	assert.Equal(t, "card", rail)
	use, rail, both = stricterWay([]dealRecourse{{Rail: "card", Refundable: &no}}, card)
	assert.Empty(t, rail)
	assert.True(t, both)
	assert.False(t, *use.Refundable)
	_, rail, both = stricterWay([]dealRecourse{card}, card)
	assert.Empty(t, rail)
	assert.False(t, both)
}

// The deal's own payment relabelled, or moved to another approval, stops it.
func TestAnEditedOwnPaymentStops(t *testing.T) {
	for name, edit := range map[string][2]string{
		"made a cancel":            {`"action":"pay"`, `"action":"cancel"`},
		"turned to money received": {`"direction":"out"`, `"direction":"in"`},
		"its approval taken out":   {`"authorized_by":"`, `"authorized_by":"x`},
	} {
		t.Run(name, func(t *testing.T) {
			h, _, _ := paidOnce(t)
			h.buyer.act(t)
			replaceLocal(t, h.dealID, "act", edit[0], edit[1])
			msg := v1Err(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay))
			assert.Contains(t, msg, "in deal "+h.dealID)
		})
	}
}

// A changed record that a running total needs stops a payment in the total's
// words; with nothing totalled, or for a payment already made, in none of them.
func TestAChangedPaymentRecordStopsInTheTotalsWords(t *testing.T) {
	h, second, _ := paidOnce(t)
	check := dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))["check_id"].(string)
	execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),'"payment_sent"','"payment_sent" ') AS BLOB)
		WHERE name LIKE 'payload%' AND instr(CAST(content_bytes AS TEXT),'"payment_sent"')>0`)
	ref := []string{"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example"}
	run := func(args ...string) string {
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
		require.Error(t, err, "%v: %s", args, out)
		return cli.SafeError(err)
	}
	pay := []string{"check", "--deal", second, "--input", writeJSON(t, cardPay)}
	send := append([]string{"settle", "--deal", second, "--check", check, "--sent"}, ref...)
	for _, args := range [][]string{pay, send} {
		msg := run(args...)
		assert.Contains(t, msg, "in deal "+h.dealID+" no longer match what was sealed.", "%v", args)
		assert.Contains(t, msg, "your running total includes that deal", "%v", args)
		// A changed sealed record does not age out, so no date is given.
		assert.True(t, strings.HasSuffix(msg, "Your agent can't make payments while that is so."+restoreTail+" You can still pay yourself, but this check won't cover it."), msg)
	}
	assert.NotContains(t, run(append([]string{"settle", "--deal", second, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "s.json")}, ref...)...), "was not made")
	unpinChecker(t)
	assert.NotContains(t, run(pay...), "running total")
}

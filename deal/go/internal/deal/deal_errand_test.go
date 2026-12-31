// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"github.com/emersion/go-msgauth/dkim"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnErrandBegunFromThePersonsWordsIsListedAndReadBack(t *testing.T) {
	newV1Side(t)
	first := dealRun(t, "note", "--from", "person", "--words", "find me a used road bike under 600")
	id := first["deal_id"].(string)
	require.Regexp(t, errandIDPattern, id)
	assert.Equal(t, "errand", first["kind"])
	assert.Equal(t, errandState, first["state"])
	dealRun(t, "note", "--from", "person", "--words", "size 56", "--deal", id)

	// A new session reads both back, with who said them.
	deals, _ := v1List(t)
	noted := deals[id]["noted"].([]any)
	require.Len(t, noted, 2)
	assert.Equal(t, "find me a used road bike under 600", noted[0].(map[string]any)["words"])
	assert.Equal(t, "size 56", noted[1].(map[string]any)["words"])
	assert.Equal(t, "person", noted[1].(map[string]any)["from"])
	assert.Contains(t, dealRunText(t, "list"), id+"\terrand\t"+errandState)

	ranged, _ := v1List(t, "--since", "2026-09-27")
	assert.Contains(t, ranged, id)
	later, _ := v1List(t, "--since", "2026-09-28")
	assert.NotContains(t, later, id)

	// Sealed as messages from the user, under no deal id, and without the words.
	withSession(t, func(s *dealSession) {
		st, err := s.dealStore(t.Context())
		require.NoError(t, err)
		records, err := st.DealJournal(t.Context(), id)
		require.NoError(t, err)
		require.Len(t, records, 2)
		for _, r := range records {
			assert.Equal(t, xdealv1.TypeMessage, r.Block.RecordType)
			assert.Empty(t, r.Block.DealID)
			payload, _, err := xdealv1.Encode(r)
			require.NoError(t, err)
			require.NoError(t, xdealv1.Check(payload))
			assert.NotContains(t, string(payload), "road bike")
		}
	})

	// Nothing said at or after --until is in a range that ends there.
	old := cli.Clock
	cli.Clock = func() time.Time { return time.Date(2026, 9, 29, 9, 0, 0, 0, time.UTC) }
	dealRun(t, "note", "--from", "person", "--words", "red if there is one", "--deal", id)
	cli.Clock = old
	bounded, _ := v1List(t, "--until", "2026-09-28")
	assert.Len(t, bounded[id]["noted"].([]any), 2)
	assert.Equal(t, "2026-09-27T18:00:00Z", bounded[id]["last_record_at"])

	// A deal begun afterwards in the same store runs as before, its file
	// carries nothing said for the errand, and no line calls it an old one.
	out := filepath.Join(t.TempDir(), "o.json")
	offer := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", out)
	assert.NotContains(t, string(mustRead(t, out)), "road bike")
	assert.NotContains(t, dealRunText(t, "list", "--since", "2026-09-27"), v1RangeOlder)
	deals, _ = v1List(t)
	assert.Contains(t, deals, offer["deal_id"].(string))
	assert.Contains(t, deals, id)
}

func TestNoteFromRefusesWhatIsNotAnErrand(t *testing.T) {
	newV1Side(t)
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"another speaker": {[]string{"--from", "observed", "--words", "x"}, "--from must be person or shop"},
		"mail from them":  {[]string{"--from", "person", "--email", "x.eml"}, "--email goes with --from shop"},
		"both":            {[]string{"--from", "shop", "--words", "x", "--email", "x.eml"}, "a call records one"},
		"no words":        {[]string{"--from", "person"}, "needs what was said"},
		"another option":  {[]string{"--from", "person", "--words", "x", "--kind", "message"}, "not --kind"},
		"a deal id":       {[]string{"--from", "person", "--words", "x", "--deal", "deal-0123456789abcdef"}, "errand- id"},
		"unknown errand":  {[]string{"--from", "person", "--words", "x", "--deal", "errand-0123456789abcdef"}, "unknown errand"},
	} {
		t.Run(name, func(t *testing.T) {
			err := dealRunErr(t, append([]string{"note"}, c.args...)...)
			require.ErrorContains(t, err, c.want)
		})
	}
	id := dealRun(t, "note", "--from", "person", "--words", "x")["deal_id"].(string)
	require.ErrorContains(t, dealRunErr(t, "report", "--deal", id), "--deal must be")
}

func TestAShopsPaperGoesWhereItIsNamedAndNowhereElse(t *testing.T) {
	newV1Side(t)
	one := dealRun(t, "note", "--from", "person", "--words", "a road bike")["deal_id"].(string)
	filed := func(args ...string) map[string]any {
		return dealRun(t, append([]string{"note", "--from", "shop"}, args...)...)["filed"].(map[string]any)
	}
	assert.Equal(t, one, filed("--words", "here is your quote", "--deal", one)["in"])
	// Neither likeness nor an errand's id in the paper files it.
	assert.Equal(t, unattachedID, filed("--words", "your road bike is ready")["in"])
	assert.Equal(t, unattachedID, filed("--words", "about your request "+one)["in"])

	deals, _ := v1List(t)
	assert.Equal(t, unattachedState, deals[unattachedID]["state"])
	assert.Len(t, deals[unattachedID]["noted"].([]any), 2)
	require.ErrorContains(t, dealRunErr(t, "note", "--from", "person", "--words", "x", "--deal", unattachedID), "errand- id")
}

func TestAShopsEmailIsFiledWithItsSenderCheckedAndTheSenderIsOnlyAHint(t *testing.T) {
	newV1Side(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	email := filepath.Join(merchantFixture, "confirmation.eml")
	id := dealRun(t, "note", "--from", "person", "--words", "a bike")["deal_id"].(string)
	first := dealRun(t, "note", "--from", "shop", "--email", email, "--deal", id)
	noted := first["noted"].([]any)[1].(map[string]any)
	assert.Equal(t, "shop", noted["from"])
	assert.Equal(t, map[string]any{"from_domain": "shop.example", "sender_checked": true}, noted["email"])

	second := dealRun(t, "note", "--from", "shop", "--email", email)["filed"].(map[string]any)
	assert.Equal(t, unattachedID, second["in"])
	assert.Contains(t, second["hint"], "same checked sender as "+id)

	// A sender that could not be checked is kept and said, and is no hint.
	blockDNS(t)
	third := dealRun(t, "note", "--from", "shop", "--email", email)
	assert.NotContains(t, third["filed"], "hint")
	last := third["noted"].([]any)[1].(map[string]any)
	assert.Equal(t, map[string]any{"sender_checked": false}, last["email"])
}

// A mail that is not UTF-8 is committed to as it came; a sender checked under
// a key that was handed in is not a checked sender.
func TestAShopsEmailIsBoundByItsBytesAndASuppliedKeyChecksNoSender(t *testing.T) {
	newV1Side(t)
	raw := []byte("From: a@shop.example\r\nSubject: caf\xe9\r\n\r\nbody \xff\r\n")
	path := filepath.Join(t.TempDir(), "latin1.eml")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	blockDNS(t)
	id := dealRun(t, "note", "--from", "person", "--words", "a bike")["deal_id"].(string)
	dealRun(t, "note", "--from", "shop", "--email", path, "--deal", id)
	withSession(t, func(s *dealSession) {
		st, err := s.dealStore(t.Context())
		require.NoError(t, err)
		steps, err := st.Steps(t.Context(), id)
		require.NoError(t, err)
		var ev dealEvent
		require.NoError(t, json.Unmarshal(steps[1].Local, &ev))
		require.Equal(t, raw, ev.Evidence.Email.Raw)
		want, err := dealprofile.CommitText(ev.Nonces["content"], base64.RawURLEncoding.EncodeToString(raw))
		require.NoError(t, err)
		records, err := st.DealJournal(t.Context(), id)
		require.NoError(t, err)
		payload, _, err := xdealv1.Encode(records[1])
		require.NoError(t, err)
		assert.Contains(t, string(payload), want)
	})

	supplied := dealRun(t, "note", "--from", "shop", "--email", filepath.Join(merchantFixture, "confirmation.eml"),
		"--key-record", filepath.Join(merchantFixture, "key-record.txt"), "--deal", id)
	noted := supplied["noted"].([]any)
	assert.Equal(t, false, noted[len(noted)-1].(map[string]any)["email"].(map[string]any)["sender_checked"])
}

// A mail another domain signed passes DKIM and checks no sender of its own, so
// it files nothing and hints nothing; and no file for the other side carries a
// mail or its key.
func TestAMailSignedByAnotherDomainChecksNoSenderAndStaysAtHome(t *testing.T) {
	newV1Side(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	var signed bytes.Buffer
	msg := simpleMessage("orders@other.example", "Sat, 03 Oct 2026 21:20:00 +0000", "<a@other.example>", "your order", "cerulean frame\r\n")
	require.NoError(t, dkim.Sign(&signed, strings.NewReader(msg), &dkim.SignOptions{
		Domain: "shop.example", Selector: merchantSelector, Signer: key, Hash: crypto.SHA256,
		HeaderKeys: []string{"From", "To", "Subject", "Date", "Message-ID"},
	}))
	path := filepath.Join(t.TempDir(), "third.eml")
	require.NoError(t, os.WriteFile(path, signed.Bytes(), 0o600))
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(der)})

	id := dealRun(t, "note", "--from", "person", "--words", "a bike")["deal_id"].(string)
	named := dealRun(t, "note", "--from", "shop", "--email", path, "--deal", id)["noted"].([]any)
	assert.Equal(t, false, named[1].(map[string]any)["email"].(map[string]any)["sender_checked"])
	assert.NotContains(t, dealRun(t, "note", "--from", "shop", "--email", path)["filed"], "hint")

	out := filepath.Join(t.TempDir(), "o.json")
	dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", out)
	file := string(mustRead(t, out))
	assert.NotContains(t, file, "cerulean")
	assert.NotContains(t, file, base64.StdEncoding.EncodeToString(der))
}

func TestAShopsStatedOfferBecomesAnOfferUnderTheApprovedRulesAndNothingMore(t *testing.T) {
	approvedRetail(t)
	id := dealRun(t, "note", "--from", "person", "--words", "a desk lamp")["deal_id"].(string)
	stated := writeJSON(t, `{"item": "desk lamp", "price_minor": 6000, "currency": "USD", "paid_by": "card"}`)
	got := dealRun(t, "note", "--from", "shop", "--input", stated, "--deal", id)
	dealID := got["offer_deal_id"].(string)
	require.Regexp(t, dealIDPattern, dealID)
	assert.Equal(t, errandOffered, got["state"])
	assert.Equal(t, dealID, got["offer"])
	assert.NotContains(t, got, "held")
	deals, _ := v1List(t)
	assert.Equal(t, "offered", deals[dealID]["state"], "no paper makes an agreement, a payment or a delivery")

	again := dealRun(t, "note", "--from", "shop", "--input", stated, "--deal", id)
	assert.Equal(t, dealID, again["offer_deal_id"])
	assert.Contains(t, again["held"], "already has an offer")

	// A run that stopped before it kept the errand's deal makes the same offer
	// again, later and from another statement too.
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_errand_deals SET deal_id='', made_at='2000-01-01T00:00:00Z'`)
		require.NoError(t, err)
	})
	deals, _ = v1List(t)
	assert.Equal(t, errandState, deals[id]["state"])
	other := writeJSON(t, `{"item": "desk lamp", "price_minor": 6000, "currency": "USD", "quantity": 10, "paid_by": "card"}`)
	var offeredAt string
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		rec, err := s.offerByDigest(t.Context(), d.OfferDigest)
		require.NoError(t, err)
		offeredAt = rec.Record.Block.At
		// A failure while the library holds the offer keeps the reserved row.
		_, err = s.db.ExecContext(t.Context(), `CREATE TRIGGER stop BEFORE INSERT ON deal_versions BEGIN SELECT RAISE(ABORT, 'stopped'); END`)
		require.NoError(t, err)
	})
	require.ErrorContains(t, dealRunErr(t, "note", "--from", "shop", "--input", other, "--deal", id), "stopped")
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `DROP TRIGGER stop`)
		require.NoError(t, err)
	})
	clock := cli.Clock
	cli.Clock = func() time.Time { return clock().Add(time.Hour) }
	t.Cleanup(func() { cli.Clock = clock })
	resumed := dealRun(t, "note", "--from", "shop", "--input", other, "--deal", id)
	assert.Equal(t, dealID, resumed["offer_deal_id"])
	assert.Contains(t, resumed["held"], "earlier statement")
	withSession(t, func(s *dealSession) {
		var madeAt string
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT made_at FROM deal_errand_deals`).Scan(&madeAt))
		assert.Equal(t, offeredAt, madeAt, "the offer's own time")
	})
	at, err := time.Parse(time.RFC3339, offeredAt)
	require.NoError(t, err)
	past, _ := v1List(t, "--until", at.Format(time.RFC3339))
	for _, d := range past {
		assert.NotEqual(t, errandOffered, d["state"], "a past list names no offer made later")
	}
}

func TestAStatedOfferIsHeldWithoutApprovedRules(t *testing.T) {
	newV1Side(t)
	id := dealRun(t, "note", "--from", "person", "--words", "a desk lamp")["deal_id"].(string)
	got := dealRun(t, "note", "--from", "shop", "--input", writeJSON(t, `{"item": "desk lamp", "price_minor": 6000, "currency": "USD"}`), "--deal", id)
	assert.NotContains(t, got, "offer_deal_id")
	assert.Contains(t, got["held"], "approved no rules")
	require.ErrorContains(t, dealRunErr(t, "note", "--from", "shop", "--input", writeJSON(t, `{"item": "desk lamp"}`), "--deal", id), "item, price_minor and currency")
	require.ErrorContains(t, dealRunErr(t, "note", "--from", "shop", "--input", writeJSON(t, `{}`)), "no errand is named")
}

func TestAStatedOffersDatesAndAmount(t *testing.T) {
	approvedRetail(t)
	offered := func(stated string) (map[string]any, xdealv1.ProposeBody) {
		id := dealRun(t, "note", "--from", "person", "--words", "a lamp")["deal_id"].(string)
		got := dealRun(t, "note", "--from", "shop", "--input", writeJSON(t, stated), "--deal", id)
		var body xdealv1.ProposeBody
		if dealID, ok := got["offer_deal_id"].(string); ok {
			deals, _ := v1List(t)
			assert.Equal(t, errandOffered, deals[id]["state"])
			assert.Equal(t, dealID, deals[id]["offer"])
			withSession(t, func(s *dealSession) {
				d, err := s.v1DealOf(t.Context(), dealID)
				require.NoError(t, err)
				held, err := s.offerByDigest(t.Context(), d.OfferDigest)
				require.NoError(t, err)
				var ok bool
				var p *xdealv1.ProposeBody
				p, ok = held.Record.Body.(*xdealv1.ProposeBody)
				require.True(t, ok, "%T", held.Record.Body)
				body = *p
			})
		}
		return got, body
	}
	// Nothing stated: all three are ours. A stated date is never listed.
	_, body := offered(`{"item": "lamp", "price_minor": 3000, "currency": "USD", "quantity": 2}`)
	assert.Equal(t, "agree_by, due, window_end", body.Terms.Conditions[datesNotStated])
	assert.JSONEq(t, `{"amount_minor": 6000, "currency": "USD"}`, string(body.TermsRows.Rows[0].Owed))
	assert.NotContains(t, dealTermsOf(body.Terms).Conditions, datesNotStated, "no check holds it as a term")
	_, body = offered(`{"item": "lamp", "price_minor": 3000, "currency": "USD", "pay_by": "2099-01-01T02:00:00+02:00"}`)
	assert.Equal(t, "agree_by, window_end", body.Terms.Conditions[datesNotStated])
	assert.Equal(t, "2099-01-01T00:00:00Z", body.TermsRows.Rows[0].Due.At)
	_, body = offered(`{"item": "lamp", "price_minor": 3000, "currency": "USD", "pay_by": "2026-09-27T20:00:00Z"}`)
	assert.Equal(t, "agree_by, window_end", body.Terms.Conditions[datesNotStated])
	assert.Equal(t, "2026-09-27T20:00:00Z", body.AgreeBy)

	got, _ := offered(`{"item": "lamp", "price_minor": 3000, "currency": "USD", "pay_by": "2020-01-01T00:00:00Z"}`)
	assert.Contains(t, got["held"], "has passed")
	id := dealRun(t, "note", "--from", "person", "--words", "a lamp")["deal_id"].(string)
	over := writeJSON(t, `{"item": "lamp", "price_minor": 4294967297, "currency": "USD", "quantity": 4294967297}`)
	require.ErrorContains(t, dealRunErr(t, "note", "--from", "shop", "--input", over, "--deal", id), "no amount")
}

// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// linkedDeal is an agreed deal with the Kettle Shop whose offer states link in
// the condition member.
func linkedDeal(t *testing.T, member, link string) string {
	t.Helper()
	usePluginVerify(t)
	return noLayerAgreedWith(t, func(o string) string {
		return strings.Replace(o, `"currency": "USD"}`, fmt.Sprintf(`"currency": "USD", "conditions": {%q: %q}}`, member, link), 1)
	})
}

func linkCheck(action, member, link string) string {
	pay := ""
	if action == "pay" {
		pay = `"amount_minor":4500,"authorized_max_minor":4500,"payment_ref":"` + v1LnHash + `",`
	}
	return fmt.Sprintf(`{"action":%q,%s"terms":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{%q:%q}}}`, action, pay, member, link)
}

// A check that repeats a link the offer states to the shop's own page is taken
// as it stands, whatever condition states it (actionstate#4560).
func TestACheckRepeatsALinkToTheShopsOwnPage(t *testing.T) {
	const page = "https://kettle.example/help/returns"
	for _, member := range []string{"returns_page", "delivery_note", refundPolicyCondition} {
		for _, action := range []string{"commit", "pay"} {
			t.Run(member+" "+action, func(t *testing.T) {
				id := linkedDeal(t, member, page)
				out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, linkCheck(action, member, page)))
				assert.NotEmpty(t, out["check_id"])
				assert.NotContains(t, fmt.Sprint(out["differences"]), "changed since")
			})
		}
	}
}

// A link that isn't the opening's, isn't on that exact site, or holds a
// private value is refused, and leaving it out clears that refusal.
func TestAnotherLinkInACheckIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		offered, checked string
		own              bool
	}{
		"another page":               {"https://kettle.example/help/returns", "https://kettle.example/help/other", true},
		"a sub-domain":               {"https://shop.kettle.example/returns", "https://shop.kettle.example/returns", false},
		"a lookalike":                {"https://kettle.example.evil.test/returns", "https://kettle.example.evil.test/returns", false},
		"userinfo":                   {"https://me@kettle.example/returns", "https://me@kettle.example/returns", false},
		"another port":               {"https://kettle.example:8443/returns", "https://kettle.example:8443/returns", false},
		"plain http":                 {"http://kettle.example/returns", "http://kettle.example/returns", false},
		"more than one link":         {"https://kettle.example/returns or call", "https://kettle.example/returns or call", true},
		"the shop named in the path": {"https://kettle.example/r?at=kettle.example", "https://kettle.example/r?at=kettle.example", true},
	} {
		t.Run(name, func(t *testing.T) {
			id := linkedDeal(t, "returns_page", c.offered)
			msg := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, linkCheck("pay", "returns_page", c.checked)))
			assert.Contains(t, msg, "refusing to seal")
			assert.Equal(t, c.own, strings.Contains(msg, "Leave that condition out of this check"), msg)
			assert.Equal(t, c.offered != c.checked, strings.Contains(msg, "is not the one in the offer"), msg)
			assert.Equal(t, c.own && c.offered == c.checked, strings.Contains(msg, "holds something kept only on this device. Leave"), msg)
			without := strings.Replace(linkCheck("pay", "returns_page", c.checked), fmt.Sprintf(`,"conditions":{"returns_page":%q}`, c.checked), "", 1)
			assert.NotEmpty(t, dealRun(t, "check", "--deal", id, "--input", writeJSON(t, without))["check_id"])
		})
	}
}

// What the person gave away is refused in the link too, one that reaches from
// the site's name into the path included.
func TestALinkWithAPrivateValueIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		link, told string
		refused    bool
	}{
		"in the query":              {"https://kettle.example/returns?for=Rosa.Vale", "rosa.vale", true},
		"from the site to the path": {"https://kettle.example/u/rosavale", "kettle.example/u/rosavale", true},
		"not in the link":           {"https://kettle.example/returns", "Rosa Vale", false},
	} {
		t.Run(name, func(t *testing.T) {
			terms := dealTerms{Conditions: map[string]string{"returns_page": c.link}}
			events := []sealedEvent{
				{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Domain: "kettle.example"}, Terms: terms}}},
				{Event: dealEvent{Kind: "disclosure", Disclosure: &dealDisclosure{Fields: []dealDisclosureField{{Class: "name", Value: c.told}}}}},
			}
			cut, _, err := withoutOwnLinkOrigins([]byte(fmt.Sprintf(`{"body":{"action":"pay","terms":{"conditions":{"returns_page":%q}}}}`, c.link)), events, dealEvent{})
			require.NoError(t, err)
			held := slices.ContainsFunc(dealLocalValues(events, dealEvent{}), func(v string) bool {
				return strings.Contains(strings.ToLower(string(cut)), strings.ToLower(v))
			})
			assert.Equal(t, c.refused, held, "%s", cut)
		})
	}
	const withEmail = "https://kettle.example/returns?for=rosa@vale.example"
	id := linkedDeal(t, "returns_page", withEmail)
	assert.Contains(t, v1Err(t, "check", "--deal", id, "--input", writeJSON(t, linkCheck("pay", "returns_page", withEmail))), "raw email address")
}

// The gate that every step passes takes the repeated link, and refuses it once
// a value the person gave away reaches from the site's name into the path.
func TestTheGateRefusesALinkThatSpellsAPrivateValue(t *testing.T) {
	const page = "https://kettle.example/u/rosavale"
	id := linkedDeal(t, "returns_page", page)
	dealRun(t, "check", "--deal", id, "--input", writeJSON(t, linkCheck("pay", "returns_page", page)))
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), id)
		require.NoError(t, err)
		at := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Event.Check != nil || se.Event.Snapshot != nil })
		require.Positive(t, at)
		gate := func(told string) error {
			before := append(slices.Clone(events[:at]), sealedEvent{Event: dealEvent{DealID: id, Kind: "disclosure", At: events[at].Event.At,
				Disclosure: &dealDisclosure{Fields: []dealDisclosureField{{Class: "name", Value: told}}}}})
			payload, _, err := encodeDealRecord(events[at].Event, events[:at], s.dkey)
			require.NoError(t, err)
			return checkSealable(payload, before, events[at].Event)
		}
		require.NoError(t, gate("Someone Else"))
		require.ErrorContains(t, gate("kettle.example/u/rosavale"), "holds something kept only on this device. Leave that condition out of this check")
	})
}

// The shop's refund sentences keep their own rule beside a repeated link, and a
// business check that leaves the link out says so.
func TestARepeatedLinkBesideTheRefundSentences(t *testing.T) {
	_, check := kettleDeal(t, "Sold by kettle.example. No returns after 30 days.", kettlePolicy, `"returns_page":"https://kettle.example/help/returns"`)
	require.NoError(t, check())
	_, check = kettleDeal(t, "Ask at https://kettle.example.evil.test/returns.", kettlePolicy, `"returns_page":"https://kettle.example/help/returns"`)
	assert.ErrorContains(t, check(), "refund_terms")

	state := dealState{business: true, agreed: dealTerms{Item: "lamp", Conditions: map[string]string{"returns_page": "https://kettle.example/help/returns"}}}
	r := evaluateDeal(state, dealSnapshot{Action: "pay", Terms: &dealTerms{Item: "lamp"}})
	assert.True(t, slices.ContainsFunc(r.Differences, func(d dealDifference) bool {
		return d.Rule == ruleTermsNotCompared && d.Field == "conditions.returns_page"
	}), "%+v", r.Differences)
}

// A second order at the same shop takes the calls the first took: how the
// first went is counted without a checkpoint of it, and nothing is written to
// it (actionstate#4560).
func TestASecondOrderNeedsNoCheckpointOfTheFirst(t *testing.T) {
	approvedRetail(t)
	order := func() (id string) {
		id = packDeal(t, 4000, 5000, v1Opening)
		assert.Equal(t, "GO", dealRun(t, "admit", "--deal", id, "--pack", retailPackPath(t))["verdict"])
		dealRun(t, "agree", offerOf(t, id), "--out", filepath.Join(t.TempDir(), "agreement.json"))
		dealRun(t, "statement", "--deal", id, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
		return id
	}
	size := func(id string) (entries, checkpoints int) {
		withSession(t, func(s *dealSession) {
			d, err := s.v1DealOf(t.Context(), id)
			require.NoError(t, err)
			book, err := s.shelf.Open(t.Context(), d.OwnLogID)
			require.NoError(t, err)
			cps, err := book.Checkpoints(t.Context())
			require.NoError(t, err)
			entries, checkpoints = int(book.Size()), len(cps)
		})
		return entries, checkpoints
	}
	order()
	second := order()
	third := packDeal(t, 4000, 5000, v1Opening)
	entries, cps := size(second)
	dealRun(t, "admit", "--deal", third, "--pack", retailPackPath(t))
	e, c := size(second)
	assert.Equal(t, []int{entries, cps}, []int{e, c}, "the earlier order's book is as it was")
	evs := admissionEvents(t, third)
	require.Len(t, evs, 1)
	assert.Contains(t, string(evs[0].Inputs), `"exchanges":2`)
}

// The count reads the same rows, rulings and settled as a report over the
// checkpointed book does.
func TestTheLocalCountReadsWhatAReportReads(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy, sellerCopy := adjudicatorCopy(t, h.buyer, h.dealID), adjudicatorCopy(t, h.seller, h.dealID)
	adj.act(t)
	ruling := filepath.Join(t.TempDir(), "ruling.json")
	dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--copy", sellerCopy, "--out", ruling)
	h.buyer.act(t)
	dealRun(t, "receive", ruling)
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	count := func() (own retailOwn) {
		withSession(t, func(s *dealSession) {
			d, err := s.v1DealOf(t.Context(), h.dealID)
			require.NoError(t, err)
			require.NoError(t, s.countDeal(t.Context(), d, &own))
		})
		return own
	}
	before := count()
	require.Len(t, before.Verdicts, 1)
	dealRun(t, "tick", "--now")
	assert.Equal(t, before, count())
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), h.dealID)
		require.NoError(t, err)
		asOf := evidencecli.Clock().UTC().Format("2006-01-02T15:04:05Z")
		prov := &xdealv1.StatusProvider{Shelf: s.shelf, OfferPair: s.sentOfferPair}
		read, err := prov.ReadLocal(t.Context(), d.OwnLogID, asOf)
		require.NoError(t, err)
		snap, err := prov.ReportSnapshot(t.Context(), d.OwnLogID, xdealv1.ReportCopy{Audience: "keep", Nonce: strings.Repeat("a", 64), AsOf: asOf})
		require.NoError(t, err)
		assert.Equal(t, snap.Report.Rows, read.Rows)
		assert.Equal(t, snap.Report.Settled, read.Settled)
		assert.Equal(t, snap.Book.ReliedOn, read.ReliedOn)
	})
}

// With nobody to send a checkpoint to, a report past its last one makes it on
// this computer and goes on; with a witness it asks as before.
func TestAReportMakesItsOwnCheckpointWhereNobodyIsSentIt(t *testing.T) {
	id, _ := paidRefundDeal(t, true)
	past := func() {
		dealRun(t, "statement", "--deal", id, "--statement", "paid_as_agreed=cannot_tell", "--out", filepath.Join(t.TempDir(), "s.json"))
	}
	past()
	_, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", id, "--read-only")
	require.ErrorContains(t, err, "report", "--read-only writes nothing")
	assert.NotEmpty(t, dealRun(t, "report", "--deal", id)["report"])
	past()
	assert.NotEmpty(t, dealRun(t, "settlement", "--deal", id)["rows"])
	past()
	page := filepath.Join(t.TempDir(), "page.html")
	dealRun(t, "report", "--deal", id, "--html", page)
	assert.FileExists(t, page)

	past()
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	require.NoError(t, os.Chmod(p.Connection.Database, 0o400))
	t.Cleanup(func() { _ = os.Chmod(p.Connection.Database, 0o600) })
	out, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", id)
	require.Error(t, err)
	assert.NotContains(t, out+err.Error(), (&ownCheckpoint{}).Error())
}

// settledOrder is an agreed deal whose payment of 4500 was sent for row and
// recorded as status, with more given to that record.
func settledOrder(t *testing.T, edit func(string) string, status string, row []string, more ...string) (id string) {
	t.Helper()
	usePluginVerify(t)
	id = noLayerAgreedWith(t, func(o string) string {
		return edit(strings.Replace(o, `"amount_minor": 6000`, `"amount_minor": 4500`, 1))
	})
	out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"},"payment_ref":"`+v1LnHash+`"}`))
	check := out["check_id"].(string)
	dealRun(t, append([]string{"settle", "--deal", id, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"}, row...)...)
	if status != "" {
		dealRun(t, append([]string{"settle", "--deal", id, "--check", check, "--status", status, "--out", filepath.Join(t.TempDir(), "leg.json")}, more...)...)
	}
	return id
}

func paidRow(t *testing.T, id string) (status, notes string) {
	t.Helper()
	out := dealRun(t, "report", "--deal", id)
	if rows := out["report"].(map[string]any)["rows"].([]any); len(rows) > 0 {
		status = rows[len(rows)-1].(map[string]any)["status"].(string)
	}
	return status, fmt.Sprint(out["row_notes"])
}

// A payment recorded as settled is said to be done beside a row that still
// reads not_due, and the page says it is settled (actionstate#4560).
func TestAPaidRowThatIsNotDueSaysThePaymentIsDone(t *testing.T) {
	same := func(o string) string { return o }
	const done = "this payment is recorded as settled: $45, the whole amount owed on this line. Nothing is left to pay on it. not_due only means that how the payment went is still open"
	id := settledOrder(t, same, "settled", nil)
	status, notes := paidRow(t, id)
	assert.Equal(t, "not_due", status)
	assert.Contains(t, notes, done)
	assert.NotContains(t, notes, "either side", "the shop signs nothing")
	page := filepath.Join(t.TempDir(), "page.html")
	dealRun(t, "report", "--deal", id, "--html", page)
	assert.Contains(t, string(mustRead(t, page)), "ecorded as settled")

	// A statement that says nothing leaves the row open, and the note claims
	// no more than that.
	dealRun(t, "statement", "--deal", id, "--statement", "paid_as_agreed=cannot_tell", "--out", filepath.Join(t.TempDir(), "s.json"))
	status, notes = paidRow(t, id)
	assert.Equal(t, "not_due", status)
	assert.Contains(t, notes, done)
	dealRun(t, "statement", "--deal", id, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s2.json"))
	status, notes = paidRow(t, id)
	assert.NotEqual(t, "not_due", status)
	assert.NotContains(t, notes, "is recorded as settled")

	for name, c := range map[string]struct {
		edit   func(string) string
		status string
		row    []string
		more   []string
		want   string
	}{
		"in flight": {same, "", nil, nil, ""},
		"failed":    {same, "failed", nil, nil, ""},
		"part paid": {func(o string) string { return strings.Replace(o, `"amount_minor": 4500`, `"amount_minor": 4600`, 1) }, "settled", nil, nil, ""},
		"two payment rows": {func(o string) string {
			return strings.Replace(o, `"rows": [`, `"rows": [{"id":"deposit","owed_by":"buyer","recomputed":true,"owed":{"amount_minor":4500,"currency":"USD"},"due":{"at":"2026-11-01T23:59:59Z"},"window_end":{"at":"2026-11-04T23:59:59Z"}},`, 1)
		}, "settled", []string{"--row", "paid_as_agreed"}, []string{"--row", "paid_as_agreed"}, ""},
		"a test payment": {same, "settled", nil, []string{"--rail", "simulated"}, "this test payment is recorded as settled: $45, the whole amount owed on this line, and no money moved. Nothing is left to pay on it."},
		// The report can't recompute the row that was paid, and names the other.
		"a row the report can't recompute": {func(o string) string {
			return strings.Replace(o, `"rows": [`, `"rows": [{"id":"deposit","owed_by":"buyer","owed":{"amount_minor":4500,"currency":"USD","for":"deposit"},"due":{"at":"2026-11-01T23:59:59Z"},"window_end":{"at":"2026-11-04T23:59:59Z"}},`, 1)
		}, "settled", []string{"--row", "deposit"}, []string{"--row", "deposit"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			id := settledOrder(t, c.edit, c.status, c.row, c.more...)
			_, notes := paidRow(t, id)
			if c.want == "" {
				assert.NotContains(t, notes, "is recorded as settled")
			} else {
				assert.Contains(t, notes, c.want)
			}
		})
	}
}

// Where the other side keeps records too, the note says until when either side
// can still say how the payment went.
func TestAPaidRowOfTwoSidesNamesTheWindow(t *testing.T) {
	h, check := buyerCheckedOn(t, func(key string) string {
		return strings.Replace(strings.Replace(offerTo(key), `"amount_minor": 6000`, `"amount_minor": 4500`, 1), `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	}, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
	status, notes := paidRow(t, h.dealID)
	assert.Equal(t, "not_due", status)
	assert.Contains(t, notes, "Nothing is left to pay on it. not_due only means that either side can still report a problem with the payment until Nov 4, 2026, 23:59 UTC")
}

// The report's own checkpoint is all it makes: an email that waits for its
// signing key stays where it is and nobody's domain is looked up, no tick is
// cut, and a check of whether a dispute is ready still writes nothing.
func TestTheReportsOwnCheckpointIsAllItMakes(t *testing.T) {
	id, _ := paidRefundDeal(t, true)
	_, err := openWritableDB(t).Exec(`INSERT INTO deal_deferred_emails (deal_id, queued_at, evidence, raw) VALUES (?,?,?,?)`,
		id, "2026-09-27T18:00:00Z", `{"about":"merchant confirmation email","source":"merchant_email"}`, mustRead(t, filepath.Join(merchantFixture, "confirmation.eml")))
	require.NoError(t, err)
	dealRun(t, "statement", "--deal", id, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	stubDNS(t, nil)() // from here a lookup fails the test
	ticks := func() (n uint64) {
		withSession(t, func(s *dealSession) {
			last, _, err := s.newestTick(t.Context())
			require.NoError(t, err)
			n = last.N
		})
		return n
	}
	before := ticks()

	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	bytesOf := func() []string {
		wal, _ := os.ReadFile(p.Connection.Database + "-wal")
		return []string{string(mustRead(t, p.Connection.Database)), string(wal)}
	}
	stored := bytesOf()
	out, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", id, "--dispute-readiness", "13.6")
	require.Error(t, err)
	assert.Contains(t, out, "has records after its last checkpoint")
	assert.NotContains(t, out, "domain", "nothing is looked up for a report")
	assert.True(t, slices.Equal(stored, bytesOf()), "readiness writes nothing")

	assert.NotEmpty(t, dealRun(t, "report", "--deal", id)["report"])
	assert.Equal(t, before, ticks(), "no tick is cut")
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	assert.NotContains(t, dealRun(t, "tick", "--unless-scheduled"), "merchant_emails", "the yes was to a checkpoint alone")
	assert.Contains(t, dealRun(t, "tick"), "merchant_emails", "the email still waited, for a tick to look at")
}

// With a store for each seller, the count and the report's own checkpoint are
// of the store that holds the deal, and the others stay as they are.
func TestEachSellersStoreIsCountedAndCheckpointedByItself(t *testing.T) {
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	first := buyFrom(t, buyer, alder, "Alder")
	buyFrom(t, buyer, kestrel, "Kestrel")
	var other string
	withSession(t, func(s *dealSession) {
		stores, err := s.profileStores(t.Context())
		require.NoError(t, err)
		require.Len(t, stores, 3)
		// The sellers' stores come in the order of their random folder names.
		i := slices.IndexFunc(stores, func(st *dealSession) bool { return st.label == "Kestrel" })
		require.Positive(t, i)
		other = stores[i].p.Connection.Database
		own, err := s.ownHistory(t.Context(), "", counterpartyKeys(dealWho{Domain: "kettle.example"}, ""))
		require.NoError(t, err)
		assert.EqualValues(t, 2, own.Exchanges)
	})
	dealRun(t, "statement", "--deal", first, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	stored, made := mustRead(t, other), filepath.Join(filepath.Dir(other), sellerStoreMade)
	require.NoError(t, os.Remove(made)) // any writing session of that store puts it back
	assert.NotEmpty(t, dealRun(t, "report", "--deal", first)["report"])
	assert.True(t, slices.Equal(stored, mustRead(t, other)))
	assert.NoFileExists(t, made, "the other seller's store wasn't opened to write")
}

// Only a profile with no witness and no host has nobody to send to.
func TestWhoACheckpointCouldGoTo(t *testing.T) {
	dealFixture(t)
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	assert.True(t, (&dealSession{p: p}).sendsToNoOne())
	seen := p
	seen.Checkpoint.Endpoint = "https://witness.example"
	assert.False(t, (&dealSession{p: seen}).sendsToNoOne())
	assert.False(t, (&dealSession{p: p, home: &dealSession{p: seen}}).sendsToNoOne(), "the profile's witness counts for a seller's store")
	assert.True(t, (&dealSession{p: p, home: &dealSession{p: p}}).sendsToNoOne())
	dir, err := profileDir(p)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, hostMemberFile), []byte("not json"), 0o600))
	assert.False(t, (&dealSession{p: p}).sendsToNoOne(), "a membership that can't be read is not none")
}

// Between the refused report and the checkpoint another session may set up a
// witness, join a host or make the checkpoint: then nothing is written.
func TestTheOwnCheckpointLooksAgainBeforeItWrites(t *testing.T) {
	count := func(id string) (n int) {
		withSession(t, func(s *dealSession) {
			d, err := s.v1DealOf(t.Context(), id)
			require.NoError(t, err)
			book, err := s.shelf.Open(t.Context(), d.OwnLogID)
			require.NoError(t, err)
			cps, err := book.Checkpoints(t.Context())
			require.NoError(t, err)
			n = len(cps)
		})
		return n
	}
	for name, c := range map[string]struct {
		between func(t *testing.T, p evidencecli.Profile, need *ownCheckpoint)
		made    int
	}{
		"nothing changed": {func(*testing.T, evidencecli.Profile, *ownCheckpoint) {}, 1},
		"a witness": {func(t *testing.T, p evidencecli.Profile, _ *ownCheckpoint) {
			p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = "https://witness.example", strings.Repeat("ab", 32)
			require.NoError(t, evidencecli.SaveProfile(p, true))
		}, 0},
		"a host": {func(t *testing.T, p evidencecli.Profile, _ *ownCheckpoint) {
			dir, err := profileDir(p)
			require.NoError(t, err)
			raw, err := json.Marshal(hostMember{HostDir: t.TempDir()})
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(dir, hostMemberFile), raw, 0o600))
			host, err := joinedHost(p)
			require.NoError(t, err)
			require.NotEmpty(t, host)
		}, 0},
		"made meanwhile": {func(t *testing.T, _ evidencecli.Profile, need *ownCheckpoint) {
			c := &cobra.Command{}
			c.SetContext(t.Context())
			c.Flags().String("profile", "deal", "")
			require.NoError(t, need.make(c))
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			id, _ := paidRefundDeal(t, true)
			dealRun(t, "statement", "--deal", id, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
			p, err := evidencecli.LoadProfile("deal")
			require.NoError(t, err)
			before, runs := count(id), []bool{}
			cmd := &cobra.Command{}
			cmd.SetContext(t.Context())
			cmd.Flags().String("profile", "deal", "")
			require.NoError(t, overOwnCheckpoint(cmd, func(_ *cobra.Command, may bool) error {
				if runs = append(runs, may); !may {
					return nil
				}
				var need *ownCheckpoint
				withSession(t, func(s *dealSession) {
					d, err := s.v1DealOf(t.Context(), id)
					require.NoError(t, err)
					need = s.ownCheckpointFor(d.OwnLogID)
				})
				c.between(t, p, need)
				return need
			}))
			assert.Equal(t, []bool{true, false}, runs)
			assert.Equal(t, before+c.made, count(id))
		})
	}
}

// Only one payment in force, for the whole amount in the row's own money, is
// said to be settled: not one the other side gave back, a remedy, a leg another
// record replaced, or other money.
func TestOnlyOnePaymentInForceIsSettled(t *testing.T) {
	h, check := buyerCheckedOn(t, func(key string) string {
		return strings.Replace(strings.Replace(offerTo(key), `"amount_minor": 6000`, `"amount_minor": 4500`, 1), `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	}, v1LnHash)
	settled := func(minor int64, currency string) (ok bool) {
		withSession(t, func(s *dealSession) {
			d, err := s.v1DealOf(t.Context(), h.dealID)
			require.NoError(t, err)
			_, ok, err = s.oneSettledPayment(t.Context(), d, minor, currency)
			require.NoError(t, err)
		})
		return ok
	}
	assert.False(t, settled(4500, "USD"), "nothing is paid")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.False(t, settled(4500, "USD"), "sent is not settled")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	assert.True(t, settled(4500, "USD"))
	assert.False(t, settled(4500, "EUR"))
	assert.False(t, settled(4500, "JPY"), "another scale")
	assert.False(t, settled(4600, "USD"))

	h.seller.act(t)
	receive := func(status string, more ...string) string {
		return dealRun(t, append([]string{"settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
			"--received", "4500", "--receive-fee", "0", "--status", status, "--out", filepath.Join(t.TempDir(), "leg.json")}, more...)...)["digest"].(string)
	}
	receive("settled", "--supersedes", receive("pending"))
	assert.False(t, settled(4500, "USD"), "money received is not a payment made, and a replaced leg counts for nothing")
}

// A row with no date set gets the same note, and no day in it.
func TestAPaidRowWithNoDateSaysNoDay(t *testing.T) {
	id := settledOrder(t, func(o string) string {
		o = strings.Replace(o, `"named": {}`, `"named": {"delivered": {"side": "seller", "latest": "2099-12-01T00:00:00Z"}}`, 1)
		o = strings.Replace(o, `"due": {"at": "2026-11-01T23:59:59Z"}`, `"due": {"after": "delivered", "seconds": 86400}`, 1)
		return strings.Replace(o, `"window_end": {"at": "2026-11-04T23:59:59Z"}`, `"window_end": {"after": "delivered", "seconds": 345600}`, 1)
	}, "settled", nil)
	_, notes := paidRow(t, id)
	assert.NotContains(t, notes, "until")
	assert.Contains(t, notes, "is recorded as settled")
}

// What the retail rules decide on the next order is the same with the earlier
// ones' last records in a checkpoint and without: here one shop order that
// went well, one the two sides disagree on, and one ruled against the shop.
func TestTheNextOrderIsDecidedTheSameWithoutACheckpoint(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out, err := approveRetail(t, pinApprover(t), "allow")
	require.NoError(t, err, out)
	said := func(value string) string {
		file := filepath.Join(t.TempDir(), "s.json")
		dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed="+value, "--out", file)
		return file
	}
	decide := func() (verdict string, own retailOwn) {
		id := packDeal(t, 4000, 5000, v1Opening)
		out, _ := invoke(t, "", admitPackArgs(id, t)...)
		evs := admissionEvents(t, id)
		require.Len(t, evs, 1, out)
		var in struct {
			Own retailOwn `json:"own"`
		}
		require.NoError(t, json.Unmarshal(evs[0].Inputs, &in))
		var dec struct {
			Verdict string `json:"verdict"`
		}
		require.NoError(t, json.Unmarshal(evs[0].Output, &dec))
		return dec.Verdict, in.Own
	}
	same := func(want string) {
		t.Helper()
		verdict, own := decide()
		assert.Equal(t, want, verdict)
		dealRun(t, "tick", "--now")
		again, ownAgain := decide()
		assert.Equal(t, verdict, again)
		assert.Equal(t, own, ownAgain)
	}
	well := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", well, "--input", engineOutput(t, "GO", true, nil))
	dealRun(t, "agree", offerOf(t, well), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	same("GO")

	mine := said("met")
	h.seller.act(t)
	dealRun(t, "receive", mine)
	theirs := said("not_met")
	h.buyer.act(t)
	dealRun(t, "receive", theirs)
	same("LIMIT")

	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy, sellerCopy := adjudicatorCopy(t, h.buyer, h.dealID), adjudicatorCopy(t, h.seller, h.dealID)
	adj.act(t)
	ruling := filepath.Join(t.TempDir(), "ruling.json")
	dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--copy", sellerCopy, "--out", ruling)
	h.buyer.act(t)
	dealRun(t, "receive", ruling)
	same("NO")
}

// The count reads the signed records themselves, checkpoint or none: a record,
// own or received, whose signature does not check stops the count and the next
// order. Left out, a received one would loosen the rules that read the count: a
// shop's differing statement holds an order, a ruling against it refuses one.
func TestTheCountChecksEverySignatureWithoutACheckpoint(t *testing.T) {
	countOf := func(t *testing.T, dealID string) (own retailOwn, err error) {
		withSession(t, func(s *dealSession) {
			d, derr := s.v1DealOf(t.Context(), dealID)
			require.NoError(t, derr)
			err = s.countDeal(t.Context(), d, &own)
		})
		return own, err
	}
	t.Run("an own record", func(t *testing.T) {
		approvedRetail(t)
		earlier := packDeal(t, 4000, 5000, v1Opening)
		dealRun(t, "admit", "--deal", earlier, "--input", engineOutput(t, "GO", true, nil))
		dealRun(t, "agree", offerOf(t, earlier), "--out", filepath.Join(t.TempDir(), "agreement.json"))
		_, err := countOf(t, earlier)
		require.NoError(t, err)

		var log string
		withSession(t, func(s *dealSession) {
			d, err := s.v1DealOf(t.Context(), earlier)
			require.NoError(t, err)
			log = d.OwnLogID
		})
		db := openWritableDB(t)
		var envelope []byte
		require.NoError(t, db.QueryRow(`SELECT envelope FROM book_records WHERE book_id = ? AND seq = 1`, log).Scan(&envelope))
		envelope[len(envelope)-1] ^= 1 // an envelope ends in its signature
		_, err = db.Exec(`UPDATE book_records SET envelope = ? WHERE book_id = ? AND seq = 1`, envelope, log)
		require.NoError(t, err)

		_, err = countOf(t, earlier)
		require.ErrorContains(t, err, "signature")
		dealID := packDeal(t, 4000, 5000, v1Opening)
		assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--pack", retailPackPath(t)),
			"Your records of an earlier deal ("+earlier+") cannot be read, so I stopped this order and paid nothing")
		assert.Empty(t, admissionEvents(t, dealID))
	})
	t.Run("a received offer", func(t *testing.T) { // the reading looks it up before anything else
		h, _ := adjudicatedDeal(t)
		h.seller.act(t)
		_, err := countOf(t, h.dealID)
		require.NoError(t, err)
		db := openWritableDB(t)
		var digest string
		var raw []byte
		require.NoError(t, db.QueryRow(`SELECT digest, record FROM shelf_received WHERE deal_id = ? AND log_id LIKE 'x-deal-v1/sent/%'`, h.dealID).Scan(&digest, &raw))
		changed := strings.Replace(string(raw), h.dealID, h.dealID[:len(h.dealID)-1]+"x", 1)
		require.NotEqual(t, string(raw), changed)
		_, err = db.Exec(`UPDATE shelf_received SET record = ? WHERE digest = ?`, []byte(changed), digest)
		require.NoError(t, err)
		_, err = countOf(t, h.dealID)
		require.ErrorIs(t, err, xdealv1.ErrReceivedChanged)
	})
	t.Run("a received record", func(t *testing.T) {
		h, adj := adjudicatedDeal(t)
		h.buyer.act(t)
		dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
		out, err := approveRetail(t, pinApprover(t), "allow")
		require.NoError(t, err, out)
		said := func(value string) string {
			file := filepath.Join(t.TempDir(), "s.json")
			dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed="+value, "--out", file)
			return file
		}
		// admit is what the next order at the shop gets.
		admit := func() (dealID, out string) {
			dealID = packDeal(t, 4000, 5000, v1Opening)
			out, err := invoke(t, "", admitPackArgs(dealID, t)...)
			if err != nil {
				out += evidencecli.SafeError(err)
			}
			return dealID, out
		}
		// holds is that the newest record held from signer gives verdict, and
		// that the next order stops, whatever of that record was changed.
		holds := func(signer, verdict string) {
			t.Helper()
			db := openWritableDB(t)
			var digest string
			var position int
			var raw, other []byte
			require.NoError(t, db.QueryRow(`SELECT digest, position, record FROM shelf_received WHERE sender_key = ? ORDER BY position DESC LIMIT 1`, signer).Scan(&digest, &position, &raw))
			require.NoError(t, db.QueryRow(`SELECT record FROM shelf_received WHERE digest <> ? AND deal_id = ? LIMIT 1`, digest, h.dealID).Scan(&other))
			var pair map[string]map[string]any
			require.NoError(t, json.Unmarshal(raw, &pair))
			signature := pair["record"]["signature"].(string)
			last := "0"
			if strings.HasSuffix(signature, last) {
				last = "1"
			}
			held := digest
			write := func(record []byte, position int, as string) {
				_, err := db.Exec(`UPDATE shelf_received SET record = ?, position = ?, digest = ? WHERE digest = ?`, record, position, as, held)
				require.NoError(t, err)
				held = as
			}
			_, out := admit()
			require.Contains(t, out, `"verdict":"`+verdict+`"`)
			for name, change := range map[string]func(){
				"its signature": func() {
					write([]byte(strings.Replace(string(raw), signature, signature[:len(signature)-1]+last, 1)), position, digest)
				},
				"another signed record": func() { write(other, position, digest) },
				"its place in the book": func() { write(raw, position+7, digest) },
				"its id":                func() { write(raw, position, strings.Repeat("0", 64)) },
			} {
				change()
				dealID, out := admit()
				assert.Contains(t, out, "A stored record of an earlier deal ("+h.dealID+") was changed after it was stored, so I stopped this order and paid nothing. Try once more.", name)
				assert.Empty(t, admissionEvents(t, dealID), "%s: nothing is admitted, not even as LIMIT", name)
				write(raw, position, digest)
			}
			_, out = admit()
			assert.Contains(t, out, `"verdict":"`+verdict+`"`)
		}

		mine := said("met")
		h.seller.act(t)
		dealRun(t, "receive", mine)
		theirs := said("not_met")
		h.buyer.act(t)
		dealRun(t, "receive", theirs)
		holds(h.seller.party.signer, "LIMIT")

		dispute := filepath.Join(t.TempDir(), "dispute.json")
		dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
		buyerCopy, sellerCopy := adjudicatorCopy(t, h.buyer, h.dealID), adjudicatorCopy(t, h.seller, h.dealID)
		adj.act(t)
		ruling := filepath.Join(t.TempDir(), "ruling.json")
		dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
			"--dispute", dispute, "--copy", buyerCopy, "--copy", sellerCopy, "--out", ruling)
		h.buyer.act(t)
		dealRun(t, "receive", ruling)
		holds(adj.party.signer, "NO")
	})
}

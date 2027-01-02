// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// receivedRow is a row of the received records as it was received.
type receivedRow struct {
	digest, sender, log, prev, deal string
	position, offer                 int
	record                          []byte
	at                              string
	row                             int64
}

func receivedRows(t *testing.T, dealID string) []receivedRow {
	t.Helper()
	rows, err := openWritableDB(t).Query(`SELECT digest, sender_key, log_id, prev, deal_id, position, offer, record, received_at, rowid FROM shelf_received WHERE deal_id = ? ORDER BY received_at, position`, dealID)
	require.NoError(t, err)
	defer rows.Close()
	var out []receivedRow
	for rows.Next() {
		var r receivedRow
		require.NoError(t, rows.Scan(&r.digest, &r.sender, &r.log, &r.prev, &r.deal, &r.position, &r.offer, &r.record, &r.at, &r.row))
		out = append(out, r)
	}
	require.NoError(t, rows.Err())
	return out
}

// restore puts the row back as it was received.
func (r receivedRow) restore(t *testing.T) {
	t.Helper()
	execStore(t, `UPDATE shelf_received SET digest = ?, sender_key = ?, log_id = ?, prev = ?, deal_id = ?, position = ?, offer = ?, record = ?, received_at = ? WHERE rowid = ?`,
		r.digest, r.sender, r.log, r.prev, r.deal, r.position, r.offer, r.record, r.at, r.row)
}

// ruledDeal is a deal whose seller holds every kind of received record: the
// offer, the buyer's agreement, statement and dispute, and the ruling, which
// the seller's own book names. The seller is acting.
func ruledDeal(t *testing.T) (h *handshakeV1, request string, adj v1Side) {
	t.Helper()
	h, adj = adjudicatedDeal(t)
	h.buyer.act(t)
	said, dispute := filepath.Join(t.TempDir(), "s.json"), filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", said)
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	h.seller.act(t)
	dealRun(t, "receive", said)
	dealRun(t, "receive", dispute)
	buyerCopy, sellerCopy := adjudicatorCopy(t, h.buyer, h.dealID), adjudicatorCopy(t, h.seller, h.dealID)
	adj.act(t)
	ruling := filepath.Join(t.TempDir(), "ruling.json")
	dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--copy", sellerCopy, "--out", ruling)
	h.seller.act(t)
	dealRun(t, "receive", ruling)
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	adj.act(t)
	request = adjudicatorRequest(t, h.dealID)
	h.seller.act(t)
	return h, request, adj
}

const nothingMade = "could be wrong, so I made none. Nothing was paid or changed by this."

// A deal with a received record that is no longer as it was received gets no
// report (actionstate#4582), whichever record it is. Put back, the report is as
// before.
func TestAReportStopsOnAReceivedRecordThatNoLongerMatches(t *testing.T) {
	h, _, _ := ruledDeal(t)
	before := dealRun(t, "report", "--deal", h.dealID)
	rows := receivedRows(t, h.dealID)
	require.GreaterOrEqual(t, len(rows), 5)
	for _, r := range rows {
		other := rows[0].record
		if r.digest == rows[0].digest {
			other = rows[1].record
		}
		for name, change := range map[string]string{
			"record": "", "prev": "sha256:" + strings.Repeat("0", 64), "digest": "sha256:" + strings.Repeat("0", 64),
		} {
			if name == "record" {
				execStore(t, `UPDATE shelf_received SET record = ? WHERE digest = ?`, other, r.digest)
			} else {
				execStore(t, `UPDATE shelf_received SET `+name+` = ? WHERE digest = ?`, change, r.digest)
			}
			err := dealRunErr(t, "report", "--deal", h.dealID)
			require.Error(t, err, "%s of %s", name, r.digest)
			require.ErrorIs(t, err, xdealv1.ErrReceivedChanged, "%s of %s", name, r.digest)
			said := cli.SafeError(err)
			assert.Contains(t, said, "no longer match", "%s of %s", name, r.digest)
			assert.Contains(t, said, nothingMade)
			r.restore(t)
		}
		execStore(t, `UPDATE shelf_received SET position = position + 7 WHERE digest = ?`, r.digest)
		require.ErrorIs(t, dealRunErr(t, "report", "--deal", h.dealID), xdealv1.ErrReceivedChanged, r.digest)
		r.restore(t)
	}
	// Two at once are both named.
	for _, r := range rows[:2] {
		execStore(t, `UPDATE shelf_received SET position = position + 7 WHERE digest = ?`, r.digest)
	}
	said := cli.SafeError(dealRunErr(t, "report", "--deal", h.dealID))
	assert.Contains(t, said, "2 records I received for this deal")
	assert.Contains(t, said, rows[0].digest)
	assert.Contains(t, said, rows[1].digest)
	for _, r := range rows[:2] {
		r.restore(t)
	}
	assert.Equal(t, before["rows"], dealRun(t, "report", "--deal", h.dealID)["rows"])
}

// Every output that states a conclusion for the deal stops, and writes nothing;
// the list and the History card leave the deal out and say so.
func TestEveryConclusionStopsOnAReceivedRecordThatNoLongerMatches(t *testing.T) {
	h, request, adj := ruledDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	var statement receivedRow
	for _, r := range receivedRows(t, h.dealID) {
		if r.sender == h.buyer.party.signer && r.position == 2 {
			statement = r
		}
	}
	require.NotEmpty(t, statement.digest)
	dir := t.TempDir()
	stops := func() {
		t.Helper()
		for name, args := range map[string][]string{
			"report":      {"report"},
			"page":        {"report", "--html", filepath.Join(dir, "page.html")},
			"counterpart": {"report", "--share", "counterparty", "--to", "the buyer", "--bundle", filepath.Join(dir, "theirs.json")},
			"referee":     {"report", "--share", "adjudicator", "--to", "Lamp Court", "--bundle", filepath.Join(dir, "court.json")},
			"settlement":  {"settlement"},
			"readiness":   {"report", "--dispute-readiness", "13.6"},
		} {
			err := dealRunErr(t, append(args, "--deal", h.dealID)...)
			require.ErrorIs(t, err, xdealv1.ErrReceivedChanged, name)
			said := cli.SafeError(err)
			assert.Contains(t, said, " for this deal (sha256:"+statement.digest+") no longer matches what I recorded when it arrived. A report without it "+nothingMade, name)
		}
		require.ErrorIs(t, dealRunErr(t, "respond", "--request", request, "--requester", adj.party.signer, "--output", filepath.Join(dir, "answer.json")), xdealv1.ErrReceivedChanged)
		left, err := os.ReadDir(dir)
		require.NoError(t, err)
		assert.Empty(t, left, "nothing is written")
		out, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
		require.NoError(t, err)
		assert.Contains(t, out, `"state":"record_unmatched"`)
		assert.Contains(t, out, "no longer matches what I recorded when it arrived. So I can't say where this deal stands.")
	}
	execStore(t, `UPDATE shelf_received SET prev = ? WHERE digest = ?`, "sha256:"+strings.Repeat("0", 64), statement.digest)
	stops()
	// In a period's totals it is neither open nor settled.
	var ranged dealListRange
	require.NoError(t, json.Unmarshal([]byte(dealListOf(t, "--json", "--since", "2026-01-01")), &ranged))
	assert.Equal(t, 1, ranged.Totals.Deals)
	assert.Zero(t, ranged.Totals.Outcomes.Open+ranged.Totals.Outcomes.Sold+ranged.Totals.Outcomes.Bought)
	require.NotNil(t, ranged.V1Uncounted)
	assert.Equal(t, 1, ranged.V1Uncounted.RecordUnmatched)
	// Who asks for a History card gets none, with no reason; the person hears why.
	card6 := requestFor(t, standardhistory.Derivation6, fullHistory, "")
	reply := respondCard(t, card6)
	assert.Equal(t, evidencebook.ReasonPolicyDeclined, refusedWith(t, reply))
	// Who asked hears that it was declined, and no deal, record or reason.
	sent, err := json.Marshal(reply)
	require.NoError(t, err)
	for _, private := range []string{h.dealID, "sha256:", "couldn't", "no longer matches", "record_unmatched"} {
		assert.NotContains(t, string(sent), private)
	}
	assert.Empty(t, reply.Refusal.Detail)
	told := dealRun(t, "respond", "--request", card6, "--requester", "another party", "--output", filepath.Join(t.TempDir(), "r.json"))
	note, _ := told["note"].(string)
	assert.Contains(t, note, "1 deal couldn't be counted: a record of it no longer matches. I sent no History card, and didn't say why.")
	assert.Contains(t, note, "sha256:"+statement.digest)
	// The card still counts the deal from the checkpoint before, and says so.
	card := cardVerb(t)
	assert.Equal(t, []any{h.dealID}, card["deals_record_unmatched"])
	note, _ = card["record_note"].(string)
	assert.True(t, strings.HasPrefix(note, cardStaleSays(1)), note)
	assert.Contains(t, note, "sha256:"+statement.digest)
	// A later checkpoint isn't held up.
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	stops()
	card = cardVerb(t)
	assert.Equal(t, []any{h.dealID}, card["deals_record_unmatched"])
	shared := filepath.Join(dir, "card.json")
	err = dealRunErr(t, "standard-history", "card", "--shared", "--derivation", standardhistory.Derivation6, "--out", shared)
	require.ErrorIs(t, err, cli.ErrConflict)
	assert.Contains(t, cli.SafeError(err), "1 deal couldn't be counted: a record of it no longer matches. A card to share could be wrong, so I made none.")
	assert.NoFileExists(t, shared)
	// Whole again, all of it is made.
	statement.restore(t)
	assert.NotContains(t, cardVerb(t), "record_note")
	assert.NotNil(t, respondCard(t, card6).Envelope)
	dealRun(t, "report", "--deal", h.dealID)
	dealRun(t, "settlement", "--deal", h.dealID)
}

// The separate copy of a received offer is held to the offer agreed on.
func TestAReportStopsOnAnotherCopyOfTheOffer(t *testing.T) {
	h, _, _ := ruledDeal(t)
	db := openWritableDB(t)
	var payload, pair []byte
	require.NoError(t, db.QueryRow(`SELECT payload, pair FROM deal_v1_offers WHERE offer_digest = ?`, h.offer).Scan(&payload, &pair))
	for _, column := range []string{"payload", "pair"} {
		execStore(t, `UPDATE deal_v1_offers SET `+column+` = ? WHERE offer_digest = ?`, []byte(`{}`), h.offer)
		err := dealRunErr(t, "report", "--deal", h.dealID)
		require.ErrorIs(t, err, xdealv1.ErrReceivedChanged, column)
		out, lerr := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
		require.NoError(t, lerr)
		assert.Contains(t, out, `"state":"record_unmatched"`, column)
		withSession(t, func(s *dealSession) {
			st, err := s.dealStore(t.Context())
			require.NoError(t, err)
			_, err = st.Status(t.Context(), h.dealID)
			require.ErrorIs(t, err, xdealv1.ErrReceivedChanged, column)
		})
		execStore(t, `UPDATE deal_v1_offers SET payload = ?, pair = ? WHERE offer_digest = ?`, payload, pair, h.offer)
	}
	dealRun(t, "report", "--deal", h.dealID)
}

// Another deal of the same person is reported, listed and counted as before.
func TestAReceivedRecordThatNoLongerMatchesStopsItsDealAlone(t *testing.T) {
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
	offer := filepath.Join(t.TempDir(), "second.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, disputeOffer(h.seller.party.signer, "auto:twin")), "--out", offer)
	second, digest := res["deal_id"].(string), res["offer"].(string)
	h.seller.act(t)
	dealRun(t, "receive", offer)
	agreed := filepath.Join(t.TempDir(), "b.json")
	dealRun(t, "agree", digest, "--admit", sealAdmit(t, "GO"), "--out", agreed)
	h.buyer.act(t)
	dealRun(t, "receive", agreed)
	dealRun(t, "agree", digest, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "c.json"))
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	states := func() map[string]string {
		raw, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
		require.NoError(t, err)
		var list []dealListing
		require.NoError(t, json.Unmarshal([]byte(raw), &list))
		out := map[string]string{}
		for _, l := range list {
			out[l.DealID] = l.State
		}
		return out
	}
	before, listed := dealRun(t, "report", "--deal", second), states()
	execStore(t, `UPDATE shelf_received SET position = position + 7 WHERE deal_id = ?`, h.dealID)
	require.ErrorIs(t, dealRunErr(t, "report", "--deal", h.dealID), xdealv1.ErrReceivedChanged)
	assert.Equal(t, before["rows"], dealRun(t, "report", "--deal", second)["rows"])
	after := states()
	assert.Equal(t, listed[second], after[second])
	assert.Equal(t, v1ListUnmatched, after[h.dealID])
	execStore(t, `UPDATE shelf_received SET position = position - 7 WHERE deal_id = ?`, h.dealID)
	// The same where the text of the person's own offer is the damaged one, also
	// while the deal still waits for its checkpoint.
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	listed = states()
	execStore(t, `UPDATE capsule_store_artifacts SET content_bytes = x'7b7d' WHERE name = 'payload-1' AND capsule_id = (SELECT record_id FROM book_records WHERE book_id = 'journal' AND instr(CAST(header AS TEXT), ?) > 0)`, h.offer)
	for _, args := range [][]string{{"report"}, {"settlement"}, {"report", "--dispute-readiness", "13.6"}} {
		err := dealRunErr(t, append(args, "--deal", h.dealID)...)
		require.Error(t, err, args)
		assert.Contains(t, cli.SafeError(err), "no longer matches what was sealed. A report with it could be wrong, so I made none.", args)
	}
	assert.Equal(t, before["rows"], dealRun(t, "report", "--deal", second)["rows"])
	withSession(t, func(s *dealSession) {
		unmatched, err := s.dealsUnmatched(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []string{h.dealID}, unmatched)
	})
	after = states()
	assert.Equal(t, listed[second], after[second])
	assert.Equal(t, v1ListUnmatched, after[h.dealID])
}

// A sealed record of the person's own that is no longer as it was sealed stops
// the report too, its signature alone included, and is named.
func TestAReportStopsOnAnOwnRecordThatNoLongerMatches(t *testing.T) {
	h, _, _ := ruledDeal(t)
	h.buyer.act(t) // who made the offer
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	db := openWritableDB(t)
	var agreement, offer string
	require.NoError(t, db.QueryRow(`SELECT record_id FROM book_records WHERE book_id LIKE 'deal/%' AND seq = 1`).Scan(&agreement))
	require.NoError(t, db.QueryRow(`SELECT record_id FROM book_records WHERE book_id = 'journal' AND seq = 1`).Scan(&offer))
	for id, columns := range map[string][]string{agreement: {"capsule", "envelope", "header"}, offer: {"envelope"}} {
		for _, column := range columns {
			var kept []byte
			require.NoError(t, db.QueryRow(`SELECT `+column+` FROM book_records WHERE record_id = ?`, id).Scan(&kept))
			changed := bytes.Clone(kept)
			changed[len(changed)-3] ^= 1
			execStore(t, `UPDATE book_records SET `+column+` = ? WHERE record_id = ?`, changed, id)
			for _, verb := range []string{"report", "settlement"} {
				err := dealRunErr(t, verb, "--deal", h.dealID)
				require.Error(t, err, "%s %s", verb, column)
				assert.Contains(t, cli.SafeError(err), "A sealed record of this deal (record "+id+") no longer matches what was sealed. A report with it could be wrong, so I made none. Nothing was paid or changed by this.", "%s %s", verb, column)
			}
			if column != "header" { // no book with a header that is no JSON opens, for any command
				out, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
				require.NoError(t, err, column)
				assert.Contains(t, out, `"state":"record_unmatched"`, column)
				assert.Contains(t, out, "(record "+id+") no longer matches what was sealed. So I can't say where this deal stands.", column)
				assert.Equal(t, evidencebook.ReasonPolicyDeclined, refusedWith(t, respondCard(t, requestFor(t, standardhistory.Derivation6, fullHistory, ""))), column)
				// A card is counted over the agreement itself, and not over the offer.
				out, err = invoke(t, "", "--profile", "deal", "deal", "standard-history", "card", "--derivation", standardhistory.Derivation6, "--out", filepath.Join(t.TempDir(), "card.json"))
				said := out
				if id == agreement {
					require.ErrorIs(t, err, cli.ErrConflict, column)
					said = cli.SafeError(err)
					assert.Contains(t, said, noCardSays(1)+" ", column)
				} else {
					require.NoError(t, err, column)
				}
				assert.Contains(t, said, h.dealID+": A sealed record of this deal (record "+id+") no longer matches", column)
			}
			execStore(t, `UPDATE book_records SET `+column+` = ? WHERE record_id = ?`, kept, id)
		}
	}
	dealRun(t, "report", "--deal", h.dealID)
	// The agreement's own text.
	execStore(t, `UPDATE capsule_store_artifacts SET content_bytes = x'7b7d' WHERE name = 'payload-1' AND capsule_id = ?`, agreement)
	for _, args := range [][]string{{"report"}, {"settlement"}, {"report", "--dispute-readiness", "13.6"}} {
		assert.Contains(t, cli.SafeError(dealRunErr(t, append(args, "--deal", h.dealID)...)), "A sealed record of this deal (record "+agreement+") no longer matches what was sealed.", args)
	}
}

// Only damage shown to be in the deal's own records is said to be that: not a read
// that failed, nor other damage, whatever id its error names.
func TestAnotherErrorIsNoRecordThatNoLongerMatches(t *testing.T) {
	h := bothAgreed(t)
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), h.dealID)
		require.NoError(t, err)
		for _, other := range []error{errors.New("disk I/O error"), evidencebook.ErrBusy, evidencebook.ErrCorrupt, checkStatusVersion(d.OwnAgreementID, 99, standardhistory.Derivation6)} {
			assert.Empty(t, s.ownSays(t.Context(), d, other))
			assert.Equal(t, other, s.ownRecordStop(t.Context(), h.dealID, other))
		}
		damaged, err := s.agreementsDamaged(t.Context(), []string{h.dealID})
		require.NoError(t, err)
		assert.Empty(t, damaged)
		// A read that failed doesn't pass for a whole agreement.
		// Nor does damage that can't be tied to a record.
		for _, failed := range []error{errors.New("disk I/O error"), fmt.Errorf("%w: no record named", evidencebook.ErrCorrupt)} {
			_, err = s.agreementDamaged(t.Context(), d, failed)
			require.ErrorIs(t, err, failed)
		}
	})
	// A received record whose time can't be read.
	execStore(t, `UPDATE shelf_received SET received_at = 'x' WHERE deal_id = ?`, h.dealID)
	err := dealRunErr(t, "report", "--deal", h.dealID)
	require.Error(t, err)
	assert.NotContains(t, cli.SafeError(err), "sealed record")
}

// A card the person answered with before isn't handed out again once the
// agreement it was counted over is damaged.
func TestAKeptCardIsNotGivenOnADamagedAgreement(t *testing.T) {
	h, _, _ := ruledDeal(t)
	h.buyer.act(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	require.NotNil(t, respondCard(t, requestFor(t, standardhistory.Derivation6, fullHistory, "")).Envelope)
	cardVerb(t)
	execStore(t, `UPDATE book_records SET envelope = x'00' WHERE book_id LIKE 'deal/%' AND seq = 1`)
	err := dealRunErr(t, "standard-history", "card", "--derivation", standardhistory.Derivation6, "--out", filepath.Join(t.TempDir(), "card.json"))
	require.ErrorIs(t, err, cli.ErrConflict)
	assert.Contains(t, cli.SafeError(err), "1 deal couldn't be counted: a record of it no longer matches what was sealed. So no History card can be made now. Nothing was paid or changed by this. "+h.dealID+": A sealed record of this deal (record ")
}

// inList is the deal as `deal list` gives it.
func inList(t *testing.T, dealID string) dealListing {
	t.Helper()
	raw, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.NoError(t, err)
	var list []dealListing
	require.NoError(t, json.Unmarshal([]byte(raw), &list))
	i := slices.IndexFunc(list, func(l dealListing) bool { return l.DealID == dealID })
	require.GreaterOrEqual(t, i, 0, "%s is listed", dealID)
	return list[i]
}

// A note of another deal that no longer matches what was sealed leaves this
// deal's page and file as they were, the request and the shop's name included.
func TestAnotherDealsNoteStopsNoReport(t *testing.T) {
	h := namedStarted(t)
	other := dealRun(t, "offer", "--input", writeJSON(t, disputeOffer(h.seller.party.signer, "auto:twin")), "--out", filepath.Join(t.TempDir(), "second.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", other, "--kind", "intent", "--input", writeJSON(t, v1CoveringIntent), "--opening", writeJSON(t, v1Opening))
	note(t, other, "message", `{"from":"counterparty","channel":"web","text":"It ships Monday."}`)
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	before := inList(t, h.dealID).State
	execStore(t, `UPDATE capsule_store_artifacts SET content_bytes = x'7b7d' WHERE name = 'payload-1' AND instr(CAST(content_bytes AS TEXT), '"message"') > 0`)
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), other)
		require.NoError(t, err)
		require.True(t, isDamage(s.recordsAsSealed(t.Context(), d)), "the other deal's note is damaged")
	})
	file := filepath.Join(t.TempDir(), "keep.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", file)
	assert.NotNil(t, openingOf(t, file), "the request and the shop's name are in it")
	dealRun(t, "report", "--deal", h.dealID, "--html", filepath.Join(t.TempDir(), "keep.html"))
	dealRun(t, "settlement", "--deal", h.dealID)
	assert.Equal(t, before, inList(t, h.dealID).State)
}

// A changed signing key is no damage where the profile still trusts the earlier one,
// whether it was changed before or after the agreement. Where it doesn't, nothing is
// reported.
func TestAChangedSigningKeyIsNoDamage(t *testing.T) {
	message := func(t *testing.T, id string) {
		note(t, id, "message", `{"from":"counterparty","channel":"web","text":"It ships Monday."}`)
	}
	for name, before := range map[string]bool{"before the agreement": true, "after it": false} {
		t.Run(name, func(t *testing.T) {
			key, id := "", ""
			if before {
				newV1Side(t)
				offered := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", filepath.Join(t.TempDir(), "o.json"))
				id = offered["deal_id"].(string)
				intent := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, v1Opening))
				key = rotateSigningKey(t)
				dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
			} else {
				id = noLayerAgreed(t)
				key = rotateSigningKey(t)
			}
			message(t, id)
			clockAt(t, cli.Clock().Add(72*time.Hour))
			require.Equal(t, "ticked", dealRun(t, "tick")["state"])
			withSession(t, func(s *dealSession) {
				signers := map[string]bool{}
				journals, err := s.journalBooks(t.Context())
				require.NoError(t, err)
				for _, j := range journals {
					records, err := j.Query(t.Context(), evidencebook.Filter{})
					require.NoError(t, err)
					for _, r := range records {
						sealed, err := j.Sealed(t.Context(), r.RecordID)
						require.NoError(t, err)
						by, err := s.signedBy(sealed, nil)
						require.NoError(t, err)
						signers[by] = true
					}
				}
				require.Len(t, signers, 2, "the journal has records under both keys")
			})
			outputs := func() [][]string {
				return [][]string{{"report", "--deal", id}, {"settlement", "--deal", id}}
			}
			files := func() []string {
				return []string{"--html", filepath.Join(t.TempDir(), "r.html"), "--bundle", filepath.Join(t.TempDir(), "r.json")}
			}
			for _, args := range outputs() {
				dealRun(t, args...)
			}
			assert.NotEqual(t, v1ListUnmatched, inList(t, id).State)
			for i, f := 0, files(); i < len(f); i += 2 {
				err := dealRunErr(t, "report", "--deal", id, f[i], f[i+1])
				require.Error(t, err)
				if before {
					assert.ErrorContains(t, err, "the offer is not signed by the deal's offerer")
				} else {
					assert.ErrorContains(t, err, "the key that signed the agreement must sign the report")
				}
				assert.NotContains(t, cli.SafeError(err), "no longer matches")
				assert.NoFileExists(t, f[i+1])
			}

			p, err := cli.LoadProfile("deal")
			require.NoError(t, err)
			p.TrustedKeys = []string{key}
			require.NoError(t, cli.SaveProfile(p, true))
			for _, args := range outputs() {
				assert.Error(t, dealRunErr(t, args...), "%v", args)
			}
			for i, f := 0, files(); i < len(f); i += 2 {
				assert.Error(t, dealRunErr(t, "report", "--deal", id, f[i], f[i+1]))
				assert.NoFileExists(t, f[i+1])
			}
		})
	}
}

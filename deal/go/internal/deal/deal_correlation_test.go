// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The Basic History profile's correlation rule (evidencebook#1513): a deal's
// steps carry its bare id in a correlation member of the sealed header
// (subject_ref or correlation.exchange_id), a record about the deal carries
// it in none, and a deal with a step sealed without it is refused whole.

// carries is whether a sealed header holds id as the whole value of a
// correlation member. It reads the header, not a responder's answer: the
// pinned responder ignores subject_ref beside an exchange_id.
func carries(h evidencebook.Header, id string) bool {
	if h.SubjectRef == id {
		return true
	}
	c := h.Correlation
	return c != nil && (c.ExchangeID == id || c.RequestDigest == id || c.TwinBracketID == id)
}

// shelfRecords are every committed record of every book on the selected
// party's shelf.
func shelfRecords(t *testing.T) []evidencebook.ShelfRecord {
	t.Helper()
	var all []evidencebook.ShelfRecord
	withSession(t, func(s *dealSession) {
		read, err := s.shelf.Records(t.Context())
		require.NoError(t, err)
		require.Empty(t, read.Pending)
		all = read.Records
	})
	return all
}

// onBook are the records of all on one book.
func onBook(all []evidencebook.ShelfRecord, bookID string) []evidencebook.ShelfRecord {
	var out []evidencebook.ShelfRecord
	for _, r := range all {
		if r.Header.BookID == bookID {
			out = append(out, r)
		}
	}
	return out
}

// assertNoHeaders asserts logID is a log with entries whose writer seals no
// shelf record, so no entry of it has a header to carry an id in.
func assertNoHeaders(t *testing.T, logID string) {
	t.Helper()
	p := dealProfile(t)
	log, err := cli.OpenLog(t.Context(), p, p.Connection.Database, logID)
	require.NoError(t, err)
	defer log.Close()
	entries, err := log.ScanEntries(t.Context(), 0, 100)
	require.NoError(t, err)
	assert.NotEmpty(t, entries, logID)
	assert.Empty(t, onBook(shelfRecords(t), logID), logID)
}

// askCorrelation asks the book for {"correlation": id} through
// Book.Respond, pinned to a checkpoint that covers all of it, with a
// projection registered for the test, and returns the
// digests of the records the answer holds, or the reason the gate decided to
// refuse. Respond can seal a record on the book it answers from, so nothing
// else reads the deal after it.
func askCorrelation(t *testing.T, bookID, id string) (digests []string, refused string) {
	t.Helper()
	const asker = "the asking party"
	withSession(t, func(s *dealSession) {
		book, err := s.shelf.Open(t.Context(), bookID)
		require.NoError(t, err)
		doc, err := evidencerequest.EncodeJCS(map[string]any{
			"completeness": "not_asserted", "kind": "projection", "name": "deal_correlation_test/1",
			"reads": []any{"record_type"}, "recipient": asker, "subject_form": "correlation",
		})
		require.NoError(t, err)
		derivation, err := book.RegisterDerivation(evidencebook.DerivationDefinition{
			Document: doc, Recipient: asker, Forms: []evidencebook.SubjectKind{evidencebook.SubjectCorrelation}, Fields: []string{"record_type"},
		})
		require.NoError(t, err)
		cp, err := book.Checkpoint(t.Context())
		require.NoError(t, err)
		pin := sha256.Sum256(cp.Statement)
		request, err := evidencerequest.EncodeJCS(map[string]any{
			"coverage":   map[string]any{"expected_pin": hex.EncodeToString(pin[:])},
			"derivation": derivation, "nonce": "correlation-test", "profile": "evidence-interop/3",
			"subject": map[string]any{"correlation": id},
		})
		require.NoError(t, err)
		reply, _, err := book.Respond(t.Context(), evidencebook.Message{Octets: request, MediaType: evidencebook.MediaTypeJSON}, evidencebook.RespondOptions{
			AuthenticatedRequester: asker, Policy: evidencebook.DefaultSharePolicy(),
			OnRefusal: func(_, decided, _ string) { refused = decided },
		})
		require.NoError(t, err)
		if refused != "" {
			return
		}
		var envelope struct {
			Artifact string `json:"artifact"`
		}
		require.NoError(t, json.Unmarshal(reply.Octets, &envelope), string(reply.Octets))
		var artifact struct {
			Records []struct {
				Digest string `json:"digest"`
			} `json:"records"`
		}
		raw, err := base64.RawURLEncoding.DecodeString(envelope.Artifact)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &artifact), string(raw))
		for _, r := range artifact.Records {
			digests = append(digests, r.Digest)
		}
	})
	return digests, refused
}

// carriersIn are the record types of the headers in a written JSON value
// that hold id as the whole value of a correlation member, wherever it
// nests them: a file can hold Capsules and records no shelf lists.
func carriersIn(written any, id string) (types []string) {
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, e := range v {
				walk(e)
			}
		case map[string]any:
			c, _ := v["correlation"].(map[string]any)
			for _, held := range []any{v["subject_ref"], c["exchange_id"], c["request_digest"], c["twin_bracket_id"]} {
				if held == id {
					types = append(types, fmt.Sprint(v["record_type"]))
				}
			}
			for _, e := range v {
				walk(e)
			}
		}
	}
	walk(written)
	return types
}

// ownBookID is the id of the selected party's book of an x-deal-v1 deal.
func ownBookID(t *testing.T, dealID string) (id string) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		id = d.OwnLogID
	})
	require.NotEmpty(t, id)
	return id
}

// An x-deal-v1 deal's {"correlation": D} answer is exactly the records of the
// deal's book, the statement that names a ruling included, and no other
// record on either party's shelf carries D after the deal is shared. The
// ruling itself is a deal record on the adjudicator's case book.
func TestAV1DealAnswersACorrelationWithExactlyItsRecords(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)
	sellerCopy := adjudicatorCopy(t, h.seller, h.dealID)
	for _, shared := range []string{buyerCopy, sellerCopy} {
		bundle := exactBundle(t, string(mustRead(t, shared)))
		assert.NotEmpty(t, carriersIn(bundle["disclosures"], h.dealID), "the copy's step headers are read")
		report := standaloneOf(t, bundle)
		require.NotEmpty(t, report["record"])
		assert.Empty(t, carriersIn(report, h.dealID), "the copy's report Capsule")
	}
	adj.act(t)
	ruling := filepath.Join(t.TempDir(), "ruling.json")
	ruled := dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--copy", sellerCopy, "--out", ruling)
	caseRecords := 0
	for _, r := range shelfRecords(t) {
		if carries(r.Header, h.dealID) {
			assert.Equal(t, ruled["case_log"], r.Header.BookID, "only the ruling, on its case book")
			caseRecords++
		}
	}
	assert.Equal(t, 1, caseRecords)

	for name, side := range map[string]v1Side{"buyer": h.buyer, "seller": h.seller} {
		t.Run(name, func(t *testing.T) {
			side.act(t)
			dealRun(t, "receive", ruling)
			withSession(t, func(s *dealSession) {
				d, err := s.v1DealOf(t.Context(), h.dealID)
				require.NoError(t, err)
				book, err := s.ownBookV1(t.Context(), d)
				require.NoError(t, err)
				last, ok := book[len(book)-1].Body.(*xdealv1.StatementBody)
				require.True(t, ok)
				require.NotNil(t, last.Names, "the book's last record names the ruling")
			})
			assertNoHeaders(t, dealDisclosureLogID(h.dealID))

			bookID := ownBookID(t, h.dealID)
			var want []string
			for _, r := range shelfRecords(t) {
				onDeal := r.Header.BookID == bookID
				assert.Equal(t, onDeal, carries(r.Header, h.dealID), "%s record %d of %s", r.Header.RecordType, r.Header.Seq, r.Header.BookID)
				if onDeal {
					want = append(want, r.RecordID)
				}
			}
			require.NotEmpty(t, want)
			got, refused := askCorrelation(t, bookID, h.dealID)
			require.Empty(t, refused)
			assert.Equal(t, want, got)
		})
	}
}

// What a check seals on the deal's rules book is about the deal, and carries
// its id in no correlation member: the rules input and Result of an x-deal-v1
// deal. An x-deal-v0 deal's check keeps no input, so it has no such record.
func TestADealsRulesRecordsCarryNoDealID(t *testing.T) {
	t.Run("x-deal-v1", func(t *testing.T) {
		h, check, _ := heldPay(t)
		result := rulesResultOf(t, h.dealID, check)
		require.Equal(t, rulesResultSealed, result["status"], "%v", result)
		all := shelfRecords(t)
		var sealed []string
		for _, r := range onBook(all, dealRulesLogID(h.dealID)) {
			sealed = append(sealed, r.RecordID)
		}
		assert.Contains(t, sealed, sealedRulesInput(t, h.dealID, check))
		assert.Contains(t, sealed, result["record_id"])
		bookID := ownBookID(t, h.dealID)
		for _, r := range all {
			assert.Equal(t, r.Header.BookID == bookID, carries(r.Header, h.dealID), "%s record %d of %s", r.Header.RecordType, r.Header.Seq, r.Header.BookID)
		}
	})
	t.Run("x-deal-v0", func(t *testing.T) {
		dealFixture(t)
		id := stickerDeal(t, "card", false)
		pinEverydayLimits(t, 5000, 100000)
		check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, stickerPay))
		require.Equal(t, "evaluated", check["rules"].(map[string]any)["status"], "%v", check)
		assert.Empty(t, onBook(shelfRecords(t), dealRulesLogID(id)))
		for _, r := range shelfRecords(t) {
			assert.False(t, carries(r.Header, id), "%s record %d of %s", r.Header.RecordType, r.Header.Seq, r.Header.BookID)
		}
	})
}

// No record about an x-deal-v0 deal, and no step of it, carries the bare
// deal id: not its reports, on the deal's log or off it, its Results, its
// shares or its compositions.
func TestNoRecordAboutAV0DealCarriesItsID(t *testing.T) {
	inBothReportModes(t, func(t *testing.T, inLog bool) {
		pair := closedPair(t, received, received)
		_, _, out, err := runTermsResult(t, pair.id, pair.response, "--openings", pair.sellerFile)
		require.NoError(t, err, out)
		kept := filepath.Join(t.TempDir(), "keep.json")
		dealRun(t, "report", "--deal", pair.id, "--bundle", kept)
		shared := discloseTo(t, pair.id, "the seller")
		own, _ := pinnedCopy(t, pair.buyer, pair.buyer, pair.id)
		theirs, _ := pinnedCopy(t, pair.buyer, pair.seller, pair.id)
		composed, err := composeMembers(t, pair.id, own, theirs)
		require.NoError(t, err, composed)
		// A copy's own report and a composition's root are Capsules the files
		// carry and no book lists.
		for _, written := range []string{kept, shared, composed} {
			bundle := exactBundle(t, string(mustRead(t, written)))
			assert.Empty(t, carriersIn(bundle, pair.id), written)
			require.NotEmpty(t, carriersIn(bundle, pair.id+"/1"), "the file's step headers are read")
		}

		assertNoHeaders(t, dealDisclosureLogID(pair.id))
		assertNoHeaders(t, dealCompositionsLogID(pair.id))
		for name, side := range map[string]dealParty{"buyer": pair.buyer, "seller": pair.seller} {
			party(t, side.config)
			all := shelfRecords(t)
			require.NotEmpty(t, onBook(all, dealLogID(pair.id)), name)
			reports := 0
			for _, r := range onBook(all, dealLogID(pair.id)) {
				if r.Header.RecordType == dealprofile.ReportRecordType {
					reports++
				}
			}
			assert.Equal(t, inLog, reports > 0, "%s: a report is a record of the deal's log only in that mode", name)
			if name == "buyer" {
				require.NotEmpty(t, onBook(all, dealResultsLogID(pair.id)))
			}
			for _, r := range all {
				assert.False(t, carries(r.Header, pair.id), "%s: %s record %d of %s", name, r.Header.RecordType, r.Header.Seq, r.Header.BookID)
			}
		}
	})
}

// An older x-deal-v0 deal, and a buyer's thread of an older sale, is refused
// whole for a correlation request: no step carries the deal id, and a step a
// shipped command adds later carries none either, so the answer never holds
// the later steps alone. The deal still reads as before.
func TestAnOlderV0DealIsRefusedWhole(t *testing.T) {
	for name, older := range map[string]struct {
		open    func(t *testing.T) string
		add     func(t *testing.T, id string)
		refused string
	}{
		"a deal": {
			func(t *testing.T) string { dealFixture(t); return retailDeal(t) },
			func(t *testing.T, id string) {
				dealRun(t, "note", "--deal", id, "--kind", "evidence", "--input", writeJSON(t, `{"about": "the parcel arrived", "source": "agent"}`))
			},
			evidencebook.ReasonNoSuchSubject,
		},
		"a buyer's thread of a sale": {
			func(t *testing.T) string { return v0SaleStore(t).ThreadA },
			func(t *testing.T, id string) {
				dealRun(t, "check", "--deal", id, "--input", writeJSON(t, offerInput))
			},
			// The stored thread is on an older log, which answers no request
			// of evidence-interop/3.
			evidencebook.ReasonRequestMalformed,
		},
	} {
		for when, later := range map[string]bool{"as it was": false, "after a later step": true} {
			t.Run(name+" "+when, func(t *testing.T) {
				id := older.open(t)
				before := len(bookRecords(t, id))
				require.NotZero(t, before)
				if later {
					older.add(t, id)
					require.Greater(t, len(bookRecords(t, id)), before)
				}
				for _, r := range bookRecords(t, id) {
					assert.False(t, carries(r.Header, id), "record %d", r.Header.Seq)
					assert.Nil(t, r.Header.Correlation, "record %d", r.Header.Seq)
				}
				dealRun(t, "report", "--deal", id, "--bundle", filepath.Join(t.TempDir(), "keep.json"))

				got, refused := askCorrelation(t, dealLogID(id), id)
				assert.Empty(t, got)
				assert.Equal(t, older.refused, refused)
			})
		}
	}
}

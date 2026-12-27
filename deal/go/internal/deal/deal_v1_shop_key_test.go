package deal

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// shopKeyReads are the key file reads of a deal, each with the record its
// journal holds and the file kept (nil when none was read).
func shopKeyReads(t *testing.T, dealID string) ([]shopKeyRead, [][]byte) {
	t.Helper()
	var reads []shopKeyRead
	var files [][]byte
	withSession(t, func(s *dealSession) {
		st, err := s.dealStore(t.Context())
		require.NoError(t, err)
		journal, err := st.DealJournal(t.Context(), dealID)
		require.NoError(t, err)
		var records []*dealprofile.EvidenceBody
		for _, r := range journal {
			if b, ok := r.Body.(*dealprofile.EvidenceBody); ok && (b.Source == shopKeyNotReadSource || b.Source == wrappedSource) {
				records = append(records, b)
			}
		}
		rows, err := s.db.QueryContext(t.Context(), `SELECT detail, nonce, file FROM deal_v1_shop_key WHERE deal_id=? ORDER BY seq`, dealID)
		require.NoError(t, err)
		defer func() { require.NoError(t, rows.Close()) }()
		for rows.Next() {
			var detail, nonce string
			var file []byte
			require.NoError(t, rows.Scan(&detail, &nonce, &file))
			var read shopKeyRead
			require.NoError(t, json.Unmarshal([]byte(detail), &read))
			// The row opens the record: its commitment, and the file's digest.
			commitment, err := dealprofile.CommitText(nonce, detail)
			require.NoError(t, err)
			i := slices.IndexFunc(records, func(b *dealprofile.EvidenceBody) bool {
				return b.DetailCommitment == commitment
			})
			require.GreaterOrEqual(t, i, 0, "a record commits to the detail")
			if read.NotRead == "" {
				digest, err := wrappedDigest(file, wrappedAsTransmitted)
				require.NoError(t, err)
				require.Len(t, records[i].Wrapped, 1)
				require.Equal(t, digest, records[i].Wrapped[0].Digest)
			} else {
				require.Empty(t, records[i].Wrapped)
			}
			reads, files = append(reads, read), append(files, file)
		}
		require.NoError(t, rows.Err())
		require.Len(t, records, len(reads), "each read is a record in the journal")
	})
	return reads, files
}

func agreeOffer(t *testing.T, dealID string) (string, error) {
	t.Helper()
	if len(admissionEvents(t, dealID)) == 0 {
		dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	}
	return invoke(t, "", "--profile", "deal", "deal", "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
}

func TestAgreeSealsTheShopsKeyFileAsRead(t *testing.T) {
	approvedRetail(t)
	body := `{"keys":[]} and not JSON`
	asked := shopWebsite(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	dealID := packDeal(t, 4000, 5000, v1Opening)
	out, err := agreeOffer(t, dealID)
	require.NoError(t, err, out)
	reads, files := shopKeyReads(t, dealID)
	require.Len(t, reads, 1)
	assert.Equal(t, "kettle.example", reads[0].Domain)
	assert.Equal(t, "https://kettle.example/.well-known/ucp", reads[0].URL)
	assert.Equal(t, offerOf(t, dealID), reads[0].Offer)
	assert.NotEmpty(t, reads[0].ReadAt)
	assert.Empty(t, reads[0].NotRead)
	assert.Equal(t, body, string(files[0]), "the file as served, whatever it says")

	// A second agree writes the same agreement and reads nothing more.
	out, err = agreeOffer(t, dealID)
	require.NoError(t, err, out)
	reads, _ = shopKeyReads(t, dealID)
	assert.Len(t, reads, 1)
	assert.Len(t, *asked, 1)
}

func TestAKeyFileThatCannotBeReadIsSealedAsNotReadAndTheOrderGoesOn(t *testing.T) {
	for name, c := range map[string]struct {
		serve http.HandlerFunc
		why   string
	}{
		"not found": {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }, "(HTTP 404)"},
		"redirect":  {func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/elsewhere", http.StatusFound) }, "(HTTP 302)"},
		"empty":     {func(http.ResponseWriter, *http.Request) {}, "is empty"},
		"too large": {func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(make([]byte, shopProfileLimit+1)) }, "could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			approvedRetail(t)
			shopWebsite(t, c.serve)
			dealID := packDeal(t, 4000, 5000, v1Opening)
			out, err := agreeOffer(t, dealID)
			require.NoError(t, err, out)
			reads, files := shopKeyReads(t, dealID)
			require.Len(t, reads, 1)
			assert.Contains(t, reads[0].NotRead, c.why)
			assert.Nil(t, files[0])
		})
	}
}

func TestADealWithNoWebsiteOfTheShopsAsksNothing(t *testing.T) {
	approvedRetail(t)
	asked := shopWebsite(t, func(http.ResponseWriter, *http.Request) {})
	dealID := packDeal(t, 4000, 5000, `{"type": "purchase", "who": {"name": "Kettle Shop", "email": "orders@kettle.example"}, "recourse": {"rail": "card", "refundable": true}}`)
	out, err := agreeOffer(t, dealID)
	require.NoError(t, err, out)
	reads, _ := shopKeyReads(t, dealID)
	require.Len(t, reads, 1)
	assert.Contains(t, reads[0].NotRead, "names no website")
	assert.Empty(t, *asked)
}

func TestARetryAfterAFailedAttemptReadsTheKeyFileAgain(t *testing.T) {
	approvedRetail(t)
	body := "first key"
	shopWebsite(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	dealID := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	_, err := invoke(t, "", "--profile", "deal", "deal", "agree", offerOf(t, dealID), "--admit", strings.Repeat("0", 64))
	require.Error(t, err)

	body = "rotated key"
	out, err := agreeOffer(t, dealID)
	require.NoError(t, err, out)
	_, files := shopKeyReads(t, dealID)
	require.Len(t, files, 2)
	assert.Equal(t, "first key", string(files[0]))
	assert.Equal(t, "rotated key", string(files[1]))
}

func TestASellersAgreementReadsNoKeyFile(t *testing.T) {
	asked := shopWebsite(t, func(http.ResponseWriter, *http.Request) {})
	h := receivedOffer(t)
	// The seller is the current side: it received the buyer's offer.
	dealRun(t, "admit", "--deal", h.dealID, "--input", engineOutput(t, "GO", true, nil))
	dealRun(t, "agree", h.offer, "--out", filepath.Join(t.TempDir(), "agreement.json"))
	assert.Empty(t, *asked)
}

func TestAMarketplacesFileIsNotReadAsTheShops(t *testing.T) {
	approvedRetail(t)
	asked := shopWebsite(t, func(http.ResponseWriter, *http.Request) {})
	dealID := packDeal(t, 4000, 5000, `{"type": "purchase", "who": {"name": "Kettle", "domain": "etsy.com", "profile_id": "etsy:kettle"}, "recourse": {"rail": "card", "refundable": true}}`)
	out, err := agreeOffer(t, dealID)
	require.NoError(t, err, out)
	reads, _ := shopKeyReads(t, dealID)
	require.Len(t, reads, 1)
	assert.Contains(t, reads[0].NotRead, "names no website")
	assert.Empty(t, *asked)
}

func TestAReadThatCannotBeSealedIsSaidAndTheOrderGoesOn(t *testing.T) {
	approvedRetail(t)
	shopWebsite(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })
	dealID := packDeal(t, 4000, 5000, v1Opening)
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `CREATE TABLE deal_v1_shop_key (other TEXT)`)
		require.NoError(t, err)
	})
	out, err := agreeOffer(t, dealID)
	require.NoError(t, err, out)
	assert.Contains(t, out, "may not be in your journal")
}

// An agreement the price limit refuses is not made, so the shop is not asked
// for its key file (actionstate#3499).
func TestARefusedAgreementReadsNoKeyFile(t *testing.T) {
	approvedRetail(t)
	asked := shopWebsite(t, func(http.ResponseWriter, *http.Request) {})
	dealID := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at most 30","max_total_minor":3000}`))
	out, err := agreeOffer(t, dealID)
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "30")
	assert.Empty(t, *asked)
}

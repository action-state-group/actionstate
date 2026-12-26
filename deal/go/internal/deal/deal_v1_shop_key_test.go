package deal

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// shopKeyReads are the key file reads a deal's journal holds, with the files.
func shopKeyReads(t *testing.T, dealID string) ([]shopKeyRead, []*dealWrapped) {
	t.Helper()
	var reads []shopKeyRead
	var files []*dealWrapped
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		for _, e := range events {
			ev := e.Event.Evidence
			if ev == nil || (ev.Source != shopKeyNotReadSource && ev.Source != wrappedSource) {
				continue
			}
			var read shopKeyRead
			require.NoError(t, json.Unmarshal([]byte(ev.Detail), &read))
			require.NotEmpty(t, e.Digest, "the record is in the journal")
			reads, files = append(reads, read), append(files, ev.Wrapped)
		}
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
	require.NotNil(t, files[0])
	assert.Equal(t, body, string(files[0].Object), "the file as served, whatever it says")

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

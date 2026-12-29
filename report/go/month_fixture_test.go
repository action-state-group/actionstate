// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/views/month.bundle.json is a month of 68 case records and their
// Evidence Result in one evidence book, made from the record headers it
// discloses: this test appends them again, in seq order and at their own
// times, to a new book under the fixed keys below; where a later statement
// names an earlier record (its id, its header's digest, or the dataset's
// digest) it names the new one; then it checkpoints at the Result's commit
// time and bundles the Result with every record disclosed. To change the
// month, edit
// the headers' statements in the file and write it again (in report/go):
//
//	EVIDENCEBOOK_WRITE_MONTH_BUNDLE=1 go test -run TestTheMonthBundle .
const monthBundle = viewsDir + "/month.bundle.json"

// jsonDigestOf is the SHA-256 of v's canonical JSON.
func jsonDigestOf(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var doc any
	require.NoError(t, decoder.Decode(&doc))
	digest, err := canonical.JSONDigest(doc)
	require.NoError(t, err)
	return digest
}

func makeMonthBundle(t *testing.T, committed []byte) []byte {
	t.Helper()
	var old struct {
		Records []struct {
			CapsuleID string `json:"capsule_id"`
			Model     struct {
				Compute struct {
					AgentInputDigest string `json:"agent_input_digest"`
				} `json:"compute_attestation"`
			} `json:"model_attestation"`
		} `json:"records"`
		Disclosures map[string]struct {
			AgentInput struct {
				BookID         string                     `json:"book_id"`
				Seq            int                        `json:"seq"`
				RecordType     string                     `json:"record_type"`
				EpistemicType  evidencebook.EpistemicType `json:"epistemic_type"`
				CommittedAt    time.Time                  `json:"committed_at"`
				EventTimeClaim time.Time                  `json:"event_time_claim"`
				Statement      json.RawMessage            `json:"statement"`
			} `json:"agent_input"`
		} `json:"disclosures"`
	}
	require.NoError(t, json.Unmarshal(committed, &old))
	require.NotEmpty(t, old.Records)

	dir := t.TempDir()
	key := func(seed byte) ed25519.PrivateKey {
		return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize))
	}
	bookID := old.Disclosures[old.Records[0].CapsuleID].AgentInput.BookID
	store, err := evidencebook.OpenFileStore(filepath.Join(dir, "records"))
	require.NoError(t, err)
	substrate, err := evidencebook.OpenCLL(filepath.Join(dir, "cll.jsonl"), bookID, key(2))
	require.NoError(t, err)
	signer, err := evidencebook.NewEd25519Signer(key(1))
	require.NoError(t, err)
	originals, err := evidencebook.OpenOriginalsFile(t.Context(), filepath.Join(dir, "originals.jsonl"), "month-fixture", signer.PublicKey())
	require.NoError(t, err)
	var now time.Time
	book, err := evidencebook.Open(t.Context(), evidencebook.Config{
		BookID: bookID, Operator: "sealed-fixture", Store: store, Substrate: substrate, Originals: originals, Signer: signer,
		Now: func() time.Time { return now },
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = book.Release() })

	var renamed []string // old, new: what later statements name
	var ids []string
	for _, r := range old.Records {
		// The book's own records (its index roots) disclose nothing.
		disclosed, ok := old.Disclosures[r.CapsuleID]
		if !ok {
			continue
		}
		h := disclosed.AgentInput
		require.Equal(t, len(ids)+1, h.Seq, "the records are listed in seq order")
		statement := []byte(strings.NewReplacer(renamed...).Replace(string(h.Statement)))
		now = h.CommittedAt
		record, err := book.Append(t.Context(), evidencebook.Entry{
			RecordType: h.RecordType, EpistemicType: h.EpistemicType, EventTimeClaim: h.EventTimeClaim, Statement: statement,
		})
		require.NoError(t, err)
		renamed = append(renamed, r.CapsuleID, record.RecordID,
			r.Model.Compute.AgentInputDigest, jsonDigestOf(t, record.Header))
		if h.RecordType == "evidence_dataset" {
			renamed = append(renamed, jsonDigestOf(t, h.Statement), jsonDigestOf(t, json.RawMessage(statement)))
		}
		ids = append(ids, record.RecordID)
	}
	at, err := book.CheckpointAt(t.Context(), now)
	require.NoError(t, err)
	bundle, err := book.Bundle(t.Context(), evidencebook.BundleRequest{
		Root: ids[len(ids)-1], Include: ids[:len(ids)-1], Payloads: evidencebook.PayloadsAll, At: &at,
	})
	require.NoError(t, err)
	var out bytes.Buffer
	out.Write(bytes.TrimSpace(bundle.JSON))
	out.WriteByte('\n')
	return out.Bytes()
}

func TestTheMonthBundleIsMadeFromItsOwnHeaders(t *testing.T) {
	committed := mustRead(t, monthBundle)
	made := makeMonthBundle(t, committed)
	if os.Getenv("EVIDENCEBOOK_WRITE_MONTH_BUNDLE") == "1" {
		require.NoError(t, os.WriteFile(monthBundle, made, 0o644))
		return
	}
	assert.True(t, bytes.Equal(committed, made), "the committed bundle is not what the generator writes")
}

// The month bundle builds, and the page carries the calendar and by-period
// views over it (actionstate#3580).
func TestTheMonthBundleBuildsItsViews(t *testing.T) {
	_, views := viewFixtures(t)
	// The builder fills each view's window and statement itself.
	for i := range views {
		views[i] = described(t, unfilled(t, views[i]))
	}
	page, err := Build(mustRead(t, monthBundle), View{Card: "outcome", Charts: views})
	require.NoError(t, err)
	assert.Equal(t, "VALID", page.Verdict)
	assert.Empty(t, page.UnmetClaims)
	html := string(page.HTML)
	for _, view := range []string{`"view":"calendar"`, `"view":"by-period"`} {
		assert.Contains(t, html, view)
	}
}

// described gives every chart of a view entry the description a page's chart
// needs, its text alternative.
func described(t *testing.T, entry json.RawMessage) json.RawMessage {
	t.Helper()
	var view map[string]interface{}
	require.NoError(t, json.Unmarshal(entry, &view))
	for _, spec := range chartSpecsOf(view) {
		spec["description"] = "records counted over the month"
	}
	out, err := json.Marshal(view)
	require.NoError(t, err)
	return out
}

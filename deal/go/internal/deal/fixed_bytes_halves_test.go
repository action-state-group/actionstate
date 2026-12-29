// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The halves of actionstate#4054: two real deals closed as received at
// actionstate/v0.51.0, kept as one party's copy of the other's deal and the
// openings file they sent. The half octets and digest made of their close are
// fixed: both parties must go on computing the same ones.
// DEAL_WRITE_FIXED_HALVES=1 makes new deals (new keys and times), only for an
// intended change.

const (
	fixedCopyPath = "testdata/fixed-bytes/halves-copy.json"
	fixedOpenPath = "testdata/fixed-bytes/halves-openings.json"
)

type fixedCopy struct {
	DealID string          `json:"deal_id"`
	Pinned string          `json:"pinned_key"`
	Bundle json.RawMessage `json:"bundle"`
}

func writeFixedHalves(t *testing.T) {
	pair := closedPair(t, received, received)
	var c fixedCopy
	withSession(t, func(s *dealSession) {
		peer, err := s.peerCopy(t.Context(), pair.id, pair.response)
		require.NoError(t, err)
		raw, err := json.Marshal(peer.bundle)
		require.NoError(t, err)
		c = fixedCopy{DealID: pair.id, Pinned: peer.pinned, Bundle: raw}
	})
	raw, err := json.Marshal(c)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(fixedCopyPath, append(raw, '\n'), 0o644))
	// Only the openings are read from a sent copy, so only they are kept.
	all, err := dealOpeningsFile(mustRead(t, pair.sellerFile))
	require.NoError(t, err)
	raw, err = json.Marshal(map[string]any{"field_openings": all})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(fixedOpenPath, append(raw, '\n'), 0o644))
}

// loadFixedHalves decodes the kept copy afresh, so a case may change it.
func loadFixedHalves(t *testing.T) (string, dealPeerCopy, string, map[string]evidencebook.Opening) {
	t.Helper()
	var c fixedCopy
	require.NoError(t, json.Unmarshal(mustRead(t, fixedCopyPath), &c))
	bundle, err := cli.DecodeBundleJSON(c.Bundle)
	require.NoError(t, err)
	all, err := dealOpeningsFile(mustRead(t, fixedOpenPath))
	require.NoError(t, err)
	digest, err := soleDigest(all)
	require.NoError(t, err)
	return c.DealID, dealPeerCopy{bundle: bundle, pinned: c.Pinned}, digest, all[digest]
}

func TestFixedBytesOfTheHalves(t *testing.T) {
	if os.Getenv("DEAL_WRITE_FIXED_HALVES") == "1" {
		writeFixedHalves(t)
	}
	dealID, peer, digest, openings := loadFixedHalves(t)
	half, err := admitPeerHalf(dealID, peer, digest, openings)
	require.NoError(t, err)
	require.Equal(t, digest, half.digest, "the digest the sender's openings name")

	header, err := inlineHeader(copyRecord(peer.bundle, half.recordID))
	require.NoError(t, err)
	got := map[string]string{
		"record id": half.recordID, "book": half.book, "octets": string(half.octets), "digest": half.digest,
		"recorded at": half.recordedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
		"header":      fixedJCS(t, header), "half header": fixedJCS(t, half.header),
		"mapping": fixedJCS(t, dealHalfMapping),
	}
	for d, h := range copyHalves(peer.bundle) {
		got["half of record "+h.recordID] = d
	}
	for id, p := range disclosedPayloads(peer.bundle) {
		got["disclosed "+id] = fixedJCS(t, p)
	}
	assertFixedBytes(t, "halves.json", got)
}

// Each of the peer checks refuses the kept copy once what it reads is changed.
func TestTheKeptHalfIsRefusedWhenItsCopyIsChanged(t *testing.T) {
	dealID, _, digest, _ := loadFixedHalves(t)
	for name, c := range map[string]struct {
		change func(p *dealPeerCopy, deal, digest *string)
		want   string
	}{
		"a digest of no record":     {func(_ *dealPeerCopy, _, d *string) { *d = fixedHex("0") }, "no record of the copy"},
		"another pinned key":        {func(p *dealPeerCopy, _, _ *string) { p.pinned = fixedHex("1") }, "not signed under the responder key pinned"},
		"another deal":              {func(_ *dealPeerCopy, id, _ *string) { *id = "other" }, "is not a step of deal"},
		"no checkpoint":             {func(p *dealPeerCopy, _, _ *string) { delete(p.bundle, "checkpoint") }, "not under the copy's checkpoint"},
		"no membership certificate": {func(p *dealPeerCopy, _, _ *string) { delete(p.bundle, "completeness_certificate") }, "not under the copy's checkpoint"},
		"the step before the close": {func(p *dealPeerCopy, _, d *string) {
			halves := copyHalves(p.bundle)
			for digest, h := range halves {
				if h.header.Seq == halves[*d].header.Seq-1 {
					*d = digest
					return
				}
			}
			require.Fail(t, "the copy holds no step before the close")
		}, "final close"},
		"the close's payload saying open": {func(p *dealPeerCopy, _, d *string) {
			id := copyHalves(p.bundle)[*d].recordID
			p.bundle["disclosures"] = map[string]any{id: map[string]any{"agent_input": map[string]any{
				"x-deal-v0": map[string]any{"record_type": "close"}, "body": map[string]any{"outcome": "open"}}}}
		}, "is not a final close"},
	} {
		t.Run(name, func(t *testing.T) {
			id, peer, d, openings := loadFixedHalves(t)
			c.change(&peer, &id, &d)
			_, err := admitPeerHalf(id, peer, d, openings)
			require.ErrorIs(t, err, cli.ErrInput)
			assert.Contains(t, cli.SafeError(err), c.want)
		})
	}
	// The openings open the kept half's own commitments, and are read for
	// no other member.
	_, peer, _, openings := loadFixedHalves(t)
	half := copyHalves(peer.bundle)[digest]
	require.Equal(t, []string{"amount", "currency"}, dealHalfFields, "the fields two halves are compared on")
	for _, f := range dealHalfFields {
		assert.True(t, evidencebook.VerifyOpening(half.header.FieldCommitments[f], openings[f]), "%s of %s", f, dealID)
	}
	assert.NotEmpty(t, openings[dealprofile.AmountField].Text)
}

// A disclosed close and its outcome record are compared with the amount and
// the currency the kept half's openings show.
func TestADisclosedCloseIsHeldToTheOpenedTerms(t *testing.T) {
	_, _, _, openings := loadFixedHalves(t)
	amount, currency := openings["amount"].Text, openings["currency"].Text
	require.NotEmpty(t, amount)
	require.NotEmpty(t, currency)
	for name, c := range map[string]struct {
		closeOutcome, status, price, currency string
		holds                                 bool
	}{
		"the same terms":     {"completed", "received", amount, currency, true},
		"another price":      {"completed", "received", amount + "1", currency, false},
		"another currency":   {"completed", "received", amount, "XTS", false},
		"a status not taken": {"completed", "not_received", amount, currency, false},
		"another outcome":    {"cancelled", "received", amount, currency, false},
	} {
		t.Run(name, func(t *testing.T) {
			dealID, peer, digest, openings := loadFixedHalves(t)
			half, err := admitPeerHalf(dealID, peer, digest, openings)
			require.NoError(t, err)
			outcome := map[string]any{"x-deal-v0": map[string]any{"record_type": "outcome"},
				"body": map[string]any{"status": c.status, "delivered": map[string]any{"price_minor": json.Number(c.price), "currency": c.currency}}}
			ref, err := canonical.JSONDigest(outcome)
			require.NoError(t, err)
			closeRecord := map[string]any{"x-deal-v0": map[string]any{"record_type": "close", "refs": []any{map[string]any{"rel": "outcome", "digest": ref}}},
				"body": map[string]any{"outcome": c.closeOutcome}}
			peer.bundle["disclosures"] = map[string]any{half.recordID: map[string]any{"agent_input": closeRecord},
				"outcome": map[string]any{"agent_input": outcome}}
			err = disclosedCloseHolds(peer.bundle, half, openings)
			if c.holds {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, cli.ErrInput)
			assert.Contains(t, cli.SafeError(err), "contradict the close")
		})
	}
}

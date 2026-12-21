// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The profile's own key id, in the form a refusal carries.
func dealKeyID(t *testing.T) string {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	key, err := cli.PrivateKey(p.Signing)
	require.NoError(t, err)
	signer, err := evidencebook.NewEd25519Signer(key)
	require.NoError(t, err)
	return evidencebook.KeyID(signer)
}

func refused(t *testing.T, args ...string) []byte {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "refuse"}, args...)...)
	require.NoError(t, err, out)
	return []byte(strings.TrimSpace(out))
}

func memberNames(t *testing.T, raw []byte) []string {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m), string(raw))
	var names []string
	for k := range m {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}

// Each reason `deal refuse` signs verifies as the hosted client verifies it:
// for this request, under the profile's key, under evidence-interop/1, with
// whole-second issued_at from a clock that has fractions.
func TestRefuseSignsEveryReasonForTheRequest(t *testing.T) {
	dealFixture(t)
	clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 123456789, time.UTC))
	request := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(request, []byte(`{"not":"run"}`), 0o600))
	digest := evidencerequest.Digest([]byte(`{"not":"run"}`))
	key := dealKeyID(t)
	for _, reason := range []string{"request_unauthenticated", "capacity_exceeded", "request_malformed", "derivation_unsupported", "policy_declined"} {
		t.Run(reason, func(t *testing.T) {
			out := refused(t, "--request", request, "--reason", reason)
			reply, err := evidencerequest.ParseReply(evidencerequest.Message{Octets: out, MediaType: evidencerequest.MediaTypeJSON})
			require.NoError(t, err, string(out))
			require.NotNil(t, reply.Refusal)
			assert.Equal(t, reason, reply.Refusal.Reason)
			assert.Equal(t, "2026-11-01T09:00:00Z", reply.Refusal.IssuedAt)
			require.NoError(t, reply.Refusal.VerifyForProfile(evidencerequest.ProfileIDv1, key, digest))
		})
	}
}

// The digest given alone signs the same refusal as the request's bytes, and
// --output writes it and says where.
func TestRefuseByDigestToAFile(t *testing.T) {
	dealFixture(t)
	clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	request := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(request, []byte("any bytes"), 0o600))
	digest := evidencerequest.Digest([]byte("any bytes"))
	want := refused(t, "--request", request, "--reason", "policy_declined")

	out := filepath.Join(t.TempDir(), "refusal.json")
	res := dealRun(t, "refuse", "--request-digest", digest, "--reason", "policy_declined", "--output", out)
	assert.Equal(t, evidencebook.OutcomeRefusal, res["outcome"])
	assert.Equal(t, digest, res["request_digest"])
	assert.Equal(t, dealKeyID(t), res["key_id"])
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.JSONEq(t, string(want), string(raw))
}

// The reply has the members of the refusal `deal respond` writes for an
// interop request.
func TestRefuseHasTheShapeOfRespondsRefusal(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	request := request5(t, fullHistory, "")
	out := filepath.Join(t.TempDir(), "reply.json")
	dealRun(t, "respond", "--request", request, "--requester", "the asking party", "--output", out)
	responded, err := os.ReadFile(out)
	require.NoError(t, err)

	got := refused(t, "--request", request, "--reason", "derivation_unsupported")
	assert.Equal(t, memberNames(t, responded), memberNames(t, got))
	var a, b map[string]any
	require.NoError(t, json.Unmarshal(responded, &a))
	require.NoError(t, json.Unmarshal(got, &b))
	assert.Equal(t, a["reason"], b["reason"], "the same request, refused for the same reason")
	assert.Equal(t, a["request_digest"], b["request_digest"])
	assert.Equal(t, a["key_id"], b["key_id"], "the key the requester already trusts")
	assert.Equal(t, a["sig"], b["sig"], "Ed25519 over the same signing body")
}

// Nothing of the deal store is read or written: a missing database is no
// bar, and the log of a present one does not grow.
func TestRefuseNeedsNoStoreAndRecordsNothing(t *testing.T) {
	dealFixture(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	digest := strings.Repeat("ab", 32)
	before := exchangeCount(t)
	refused(t, "--request-digest", digest, "--reason", "capacity_exceeded")
	assert.Equal(t, before, exchangeCount(t), "nothing was recorded")

	require.NoError(t, os.Remove(p.Connection.Database))
	refused(t, "--request-digest", digest, "--reason", "capacity_exceeded")
	_, err = os.Stat(p.Connection.Database)
	assert.True(t, os.IsNotExist(err), "no store was made")
}

func exchangeCount(t *testing.T) (n int) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM deal_requests`).Scan(&n))
	})
	return n
}

func TestRefuseRefusesBadInput(t *testing.T) {
	dealFixture(t)
	digest := strings.Repeat("ab", 32)
	request := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(request, []byte("x"), 0o600))
	for name, args := range map[string][]string{
		"an unknown reason":        {"--request", request, "--reason", "policy_stale"},
		"no reason":                {"--request", request},
		"neither request":          {"--reason", "policy_declined"},
		"both":                     {"--request", request, "--request-digest", digest, "--reason", "policy_declined"},
		"a short digest":           {"--request-digest", digest[:10], "--reason", "policy_declined"},
		"an upper-case digest":     {"--request-digest", hex.EncodeToString([]byte("x"))[:2] + strings.ToUpper(digest[2:]), "--reason", "policy_declined"},
		"a request that is absent": {"--request", request + ".nope", "--reason", "policy_declined"},
	} {
		t.Run(name, func(t *testing.T) {
			err := dealRunErr(t, append([]string{"refuse"}, args...)...)
			assert.ErrorIs(t, err, cli.ErrInput)
		})
	}
}

// A book profile's key is not the seller's: `deal refuse` signs for a deal
// profile only, as `deal request` and `deal respond` do.
func TestRefuseIsForADealProfile(t *testing.T) {
	dealFixture(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Name, p.Type, p.Log, p.Namespace = "other", "jsonl", "book", "book"
	require.NoError(t, cli.SaveProfile(p, false))
	out, err := invoke(t, "", "--profile", "other", "deal", "refuse", "--request-digest", strings.Repeat("ab", 32), "--reason", "policy_declined")
	require.ErrorIs(t, err, cli.ErrInput, out)
	assert.Contains(t, err.Error(), "not a deal profile")
}

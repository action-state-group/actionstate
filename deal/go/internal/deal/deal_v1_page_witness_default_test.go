package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// witnessedStatusOf is the witnessed member of the page's x-deal-v1 entry, nil
// when the entry has none.
func witnessedStatusOf(t *testing.T, page []byte) map[string]any {
	t.Helper()
	w, _ := v1EntryOf(t, pageVerifyReport(t, page))["witnessed"].(map[string]any)
	return w
}

// `deal report --html` with no --witness-directory checks the book's witness
// time against the profile's own pinned witness (evidencebook#1622): a book
// the pinned witness stamped reads verified; an explicit directory still wins
// (another witness's reads failed); a profile with no pin, or a book no
// witness stamped, has no witnessed answer as before; and a shared copy of the
// same stamped book carries no witness evidence of the holder's.
func TestV1ReportPageDefaultsToThePinnedWitness(t *testing.T) {
	usePluginVerify(t)
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keyID := hex.EncodeToString(public)
	endpoint, connections := countingWitness(t)
	dealFixture(t)
	h := agreedBoth(t, func(k string) string {
		return strings.Replace(disputeOffer(k, "auto:twin"), `"witnesses": []`, `"witnesses": [{"key_id": "`+keyID+`"}]`, 1)
	})
	h.buyer.act(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, keyID
	require.NoError(t, cli.SaveProfile(p, true))
	page := func(args ...string) []byte {
		file := filepath.Join(t.TempDir(), "page.html")
		dealRun(t, append([]string{"report", "--deal", h.dealID, "--html", file}, args...)...)
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		return raw
	}

	// No witness has registered the book's stamp yet: the answer is withheld,
	// never verified.
	assert.Equal(t, "withheld", witnessedStatusOf(t, page())["status"], "no receipt is held yet")

	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	witnessLastStamp(t, endpoint, key, cli.Clock().UTC().Truncate(time.Second))

	before := connections.Load()
	got := witnessedStatusOf(t, page())
	assert.Equal(t, before, connections.Load(), "the check is offline: the witness is not contacted")
	require.NotNil(t, got, "the default page carries the witness answer")
	assert.Equal(t, "verified", got["status"], "%v", got)
	assert.NotEmpty(t, got["at"])
	assert.Equal(t, strings.TrimPrefix(endpoint, "https://"), got["witness"], "the witness is named by the endpoint host the profile pins")

	// An explicit directory wins over the pin: another witness's reads failed.
	other := writeJSON(t, `{"witnesses":[{"name":"Someone else","endpoint":"`+endpoint+`","key_ids":["`+strings.Repeat("ab", 32)+`"]}]}`)
	assert.Equal(t, "failed", witnessedStatusOf(t, page("--witness-directory", other))["status"])

	// A shared copy of the stamped book carries no witness evidence of the
	// holder's, and no witnessed answer (u219).
	shared := filepath.Join(t.TempDir(), "counterpart.json")
	dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", shared)
	raw, err := os.ReadFile(shared)
	require.NoError(t, err)
	assert.Empty(t, holderWitnessEvidence(t, raw))

	// A profile with no pin trusts no witness: no answer.
	p, err = cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = "", ""
	require.NoError(t, cli.SaveProfile(p, true))
	assert.Nil(t, witnessedStatusOf(t, page()), "no pin, no directory")

}

// The pinned witness is an addition to the page, not a condition of it: when
// the pins cannot be read (here a profile whose host directory is gone, the
// same lookup that needs a joined host's seed), the report still writes its
// page as before and says on stderr that the witness check was skipped, with an
// explicit --witness-directory too (actionstate#4585): that file reads, and only
// what this store holds does not.
func TestV1ReportPageKeepsItsAnswerWhenThePinnedWitnessCannotBeRead(t *testing.T) {
	usePluginVerify(t)
	dealFixture(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	dir, err := shDir(p)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, hostMemberFile), []byte(`{"host_dir":"`+filepath.Join(t.TempDir(), "gone")+`"}`), 0o600))

	file := filepath.Join(t.TempDir(), "page.html")
	out, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", h.dealID, "--html", file)
	require.NoError(t, err, out)
	assert.Contains(t, out, "the page's witness check was skipped")
	raw, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Nil(t, witnessedStatusOf(t, raw), "the page keeps its answer from before the default")

	w := filepath.Join(witnessedVectors, "witnesses.json")
	file = filepath.Join(t.TempDir(), "p2.html")
	out, err = invoke(t, "", "--profile", "deal", "deal", "report", "--deal", h.dealID, "--html", file, "--witness-directory", w)
	require.NoError(t, err, out)
	assert.Contains(t, out, "the page's witness check was skipped")
	assert.FileExists(t, file)
}

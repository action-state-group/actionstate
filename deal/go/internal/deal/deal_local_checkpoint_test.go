package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A per-deal log's name holds the deal's id, so no checkpoint of one is left
// for a witness: a share and an evidence request cut theirs locally, as the
// other per-deal checkpoints are (actionstate#4058).
func TestAShareAndARequestLeaveNoWitnessRowForADealsLog(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
	id := retailDeal(t)
	dir := t.TempDir()
	dealRun(t, "report", "--deal", id, "--share", dealprofile.AudienceCounterparty, "--to", "x", "--html", filepath.Join(dir, "copy.html"))
	ask := writeJSON(t, `{"subject":{"kind":"correlation","value":"`+id+`"},"coverage":{"min_freshness":{"size":1}}}`)
	dealRun(t, "request", "--request", ask, "--responder", "the other party", "--output", filepath.Join(dir, "request.json"))

	p, err = cli.LoadProfile("deal")
	require.NoError(t, err)
	db, err := sql.Open("sqlite", "file:"+p.Connection.Database+"?mode=ro")
	require.NoError(t, err)
	defer db.Close()
	var cut, rows int
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT (SELECT COUNT(*) FROM deal_requests WHERE deal_id=?), (SELECT COUNT(*) FROM cll_witnesses WHERE log_id LIKE '%' || ? || '%')`, id, id).Scan(&cut, &rows))
	assert.Positive(t, cut, "the request was recorded")
	assert.Zero(t, rows)
	// Each record still has its own checkpoint, over the one entry of its log.
	for _, log := range []string{dealDisclosureLogID(id), dealRequestsLogID(id)} {
		var state []byte
		require.NoError(t, db.QueryRowContext(t.Context(), `SELECT state FROM cll_meta WHERE log_id=?`, log).Scan(&state), log)
		var st struct{ Size, Checkpoint string }
		require.NoError(t, json.Unmarshal(state, &st), log)
		assert.Equal(t, "1", st.Size, log)
		assert.NotEmpty(t, st.Checkpoint, log)
	}
}

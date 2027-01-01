// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every command that names a deal reads it from the store that holds it, on a
// profile with two sellers, and writes no other store (actionstate#3567).
func TestACommandOnADealUsesItsSellersStore(t *testing.T) {
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	buyFrom(t, buyer, alder, "Alder")
	dealID := buyFrom(t, buyer, kestrel, "Kestrel")
	var others []string
	withSession(t, func(s *dealSession) {
		stores, err := s.profileStores(t.Context())
		require.NoError(t, err)
		for _, st := range stores {
			if st.label != "Kestrel" {
				others = append(others, st.p.Connection.Database)
			}
		}
	})
	records := func() (n []string) {
		for _, database := range others {
			n = append(n, countRecords(t, database))
		}
		return n
	}
	before := records()
	for _, args := range [][]string{
		{"report", "--deal", dealID},
		{"report", "--deal", dealID, "--read-only"},
		{"report", "--deal", dealID, "--out", filepath.Join(t.TempDir(), "report.json")},
		{"report", "--deal", dealID, "--bundle", filepath.Join(t.TempDir(), "bundle.json")},
		{"disclosures", "--deal", dealID},
		{"settlement", "--deal", dealID},
		{"checkpoint", "status", "--deal", dealID},
		{"note", "--deal", dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"counterparty","text":"On its way."}`)},
	} {
		_, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
		assert.NoError(t, err, "%v", args)
	}
	assert.Equal(t, before, records(), "no other store is written")
}

// countRecords is what the database's record tables hold, row by row.
func countRecords(t *testing.T, database string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+database+"?mode=ro")
	require.NoError(t, err)
	defer db.Close()
	sum := sha256.New()
	for _, table := range []string{"capsule_store_capsules", "deal_v1_events"} {
		rows, err := db.Query("SELECT * FROM " + table + " ORDER BY rowid")
		require.NoError(t, err)
		columns, err := rows.Columns()
		require.NoError(t, err)
		for rows.Next() {
			values := make([]any, len(columns))
			for i := range values {
				values[i] = new(sql.RawBytes)
			}
			require.NoError(t, rows.Scan(values...))
			for _, v := range values {
				fmt.Fprintf(sum, "%q,", *v.(*sql.RawBytes))
			}
		}
		require.NoError(t, errors.Join(rows.Err(), rows.Close()))
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// storeClasses says where each command of `capsulectl deal` reads and writes on
// a profile with a store per seller (actionstate#3567). A command not listed
// fails TestEveryDealCommandHasAStoreClass until it is classed.
var storeClasses = map[string]string{
	"offer":                    classNamesSeller,
	"receive":                  classNamesSeller,
	"seller add":               classNamesSeller,
	"admit":                    classHoldsDeal,
	"agree":                    classHoldsDeal,
	"check":                    classHoldsDeal,
	"check-adapter":            classHoldsDeal,
	"checkpoint proof":         classHoldsDeal,
	"checkpoint status":        classHoldsDeal,
	"close":                    classHoldsDeal,
	"compose":                  classHoldsDeal,
	"countersign":              classHoldsDeal,
	"disclosures":              classHoldsDeal,
	"dispute":                  classHoldsDeal,
	"export":                   classHoldsDeal,
	"note":                     classHoldsDeal,
	"offer cancel":             classHoldsDeal,
	"offer decline":            classHoldsDeal,
	"order-checks":             classHoldsDeal,
	"perform":                  classHoldsDeal,
	"rules-result":             classHoldsDeal,
	"rules-verdict":            classHoldsDeal,
	"rules-verdict seal":       classHoldsDeal,
	"ruling":                   classHoldsDeal,
	"ruling check":             classHoldsDeal,
	"ruling entries":           classHoldsDeal,
	"settle":                   classHoldsDeal,
	"settlement":               classHoldsDeal,
	"shop cart":                classHoldsDeal,
	"shop checkout":            classHoldsDeal,
	"shop fetch":               classHoldsDeal,
	"shop link":                classHoldsDeal,
	"shop order":               classHoldsDeal,
	"shop page":                classHoldsDeal,
	"shop seal":                classHoldsDeal,
	"shop search":              classHoldsDeal,
	"shop submit":              classHoldsDeal,
	"report":                   classHoldsDeal,
	"statement":                classHoldsDeal,
	"terms-leg":                classHoldsDeal,
	"terms-result":             classHoldsDeal,
	"reconcile":                classHoldsDeal,
	"audit-host":               classAllSellers,
	"deadlines":                classAllSellers,
	"found-later add":          classAllSellers,
	"found-later list":         classAllSellers,
	"found-later show":         classAllSellers,
	"history":                  classAllSellers,
	"list":                     classAllSellers,
	"standard-history":         classAllSellers,
	"standard-history card":    classAllSellers,
	"standard-history show":    classAllSellers,
	"standard-history staple":  classAllSellers,
	"tick":                     classAllSellers,
	"window chain":             classAllSellers,
	"window list":              classAllSellers,
	"window respond":           classAllSellers,
	"window roll":              classAllSellers,
	"doctor":                   classAllSellers,
	"email-lookup":             classSettings,
	"host init":                classSettings,
	"host join":                classSettings,
	"init":                     classSettings,
	"pack approve":             classSettings,
	"pack deny":                classSettings,
	"pack get":                 classProfile,
	"pack status":              classProfile,
	"pack withdraw":            classSettings,
	"pin":                      classSettings,
	"seller on":                classSettings,
	"set-version":              classSettings,
	"standard-history declare": classSettings,
	"standard-history policy":  classSettings,
	"rules-verdict policy":     classSettings,
	"witness":                  classSettings,
	"admission evaluate":       classProfile,
	"admission check-card":     classProfile,
	"canary run":               classProfile,
	"canary watch":             classProfile,
	"decline":                  classProfile,
	"held":                     classProfile,
	"node append":              classProfile,
	"node bundle":              classProfile,
	"node checkpoint":          classProfile,
	"node records":             classProfile,
	"node reply-check":         classProfile,
	"node request":             classProfile,
	"node respond":             classProfile,
	"node seal-model-call":     classProfile,
	"refuse":                   classProfile,
	"request":                  classProfile,
	"respond":                  classProfile,
	"shop browser":             classProfile,
	"shop open":                classProfile,
	"sample never-arrived":     classProfile,
	"sample over-limit":        classProfile,
	"sample pay":               classProfile,
	"sample rules":             classProfile,
	"verifier-statement":       classProfile,
	"verify-email":             classProfile,
	"verify-object":            classProfile,
	"verify-statement":         classProfile,
}

const (
	classNamesSeller = "names a seller: --with"
	classHoldsDeal   = "the store that holds the deal or offer it names"
	classAllSellers  = "every seller's store; one that cannot be read is named"
	classSettings    = "the profile's settings, applied to every store"
	classProfile     = "the profile's own store: not a deal's"
)

func TestEveryDealCommandHasAStoreClass(t *testing.T) {
	seen := map[string]bool{}
	var walk func(c *cobra.Command, path string)
	walk = func(c *cobra.Command, path string) {
		if len(c.Commands()) == 0 || c.RunE != nil {
			name := path + c.Name()
			seen[name] = true
			assert.NotEmpty(t, storeClasses[name], "class %q in storeClasses (actionstate#3567)", name)
		}
		for _, sub := range c.Commands() {
			walk(sub, path+c.Name()+" ")
		}
	}
	for _, c := range DealCommands() {
		walk(c, "")
	}
	for name := range storeClasses {
		assert.True(t, seen[name], "%q is classed and is no command", name)
	}
}

// A seller's store that cannot be read is named by `deal list`, which still
// lists the others and never passes for complete.
func TestListNamesASellerItCannotRead(t *testing.T) {
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	readable := buyFrom(t, buyer, alder, "Alder")
	buyFrom(t, buyer, kestrel, "Kestrel")
	var database string
	withSession(t, func(s *dealSession) {
		st, err := s.namedSeller(t.Context(), "Kestrel")
		require.NoError(t, err)
		database = st.p.Connection.Database
	})
	require.NoError(t, os.WriteFile(database, []byte("not a database"), 0o600))
	out, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	assert.ErrorContains(t, err, "Kestrel")
	assert.Contains(t, out, readable)
}

// The person's retail approval is the profile's: given once, it admits an
// order kept in a seller's store.
func TestARetailApprovalCoversASellersStore(t *testing.T) {
	newV1Side(t)
	keys := pinApprover(t)
	dealRun(t, "seller", "on")
	out, err := approveRetail(t, keys, "allow")
	require.NoError(t, err, out)
	dealRun(t, "seller", "add", "Kettle")
	res := dealRun(t, "offer", "--with", "Kettle", "--input", writeJSON(t, retailOffer(4000)), "--out", filepath.Join(t.TempDir(), "offer.json"))
	dealID := res["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 5000 cents","max_total_minor":5000}`), "--opening", writeJSON(t, v1Opening))
	got := dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	assert.Equal(t, "GO", got["verdict"], "%v", got)
}

// The host a profile joined is every seller store's too, whether the seller
// was added before or after.
func TestASellersStoreIsOfTheProfilesHost(t *testing.T) {
	newV1Side(t)
	dealRun(t, "seller", "on")
	dealRun(t, "seller", "add", "Alder")
	var root string
	withSession(t, func(s *dealSession) {
		root = s.storeDir()
		host := filepath.Join(t.TempDir(), "host")
		st, err := s.namedSeller(t.Context(), "Alder")
		require.NoError(t, err)
		require.NoError(t, putSetting(filepath.Join(root, hostMemberFile), []byte(`{"host_dir":"`+host+`"}`)))
		got, err := joinedHost(st.p)
		require.NoError(t, err)
		assert.Equal(t, host, got)
		// There is no such host: leave the profile before the session closes.
		require.NoError(t, os.Remove(filepath.Join(root, hostMemberFile)))
	})
}

// An earlier payment to another seller is still named to the person: its line
// is read in that seller's store.
func TestAnEarlierDealWithAnotherSellerIsNamed(t *testing.T) {
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	earlier := buyFrom(t, buyer, alder, "Alder")
	buyFrom(t, buyer, kestrel, "Kestrel")
	var id string
	withSession(t, func(s *dealSession) {
		st, err := s.storeOfDeal(t.Context(), earlier)
		require.NoError(t, err)
		events, err := st.v1Events(t.Context(), earlier)
		require.NoError(t, err)
		for _, e := range events {
			if e.Event.Act != nil {
				id = e.CapsuleID
			}
		}
		require.NotEmpty(t, id)
		other, err := s.namedSeller(t.Context(), "Kestrel")
		require.NoError(t, err)
		history := &dealRulesHistory{sent: map[string]sentAct{"m": {deal: earlier, id: id, at: cli.Clock(), v1: true}}}
		assert.NotEmpty(t, other.matchedDealLine(t.Context(), history, "", "m"))
	})
}

// A deal command opens its store through the resolver (deal_resolve.go). The
// files listed open the profile's own store, for what is not one deal's or
// picks the store itself; a new caller elsewhere fails here (actionstate#3567).
func TestOnlyTheListedFilesOpenAStoreThemselves(t *testing.T) {
	listed := map[string]bool{
		"deal.go": true, "deal_ask.go": true, "deal_checkpoint_status.go": true, "deal_evidence.go": true, "deal_held.go": true,
		"deal_history.go": true, "deal_list.go": true, "deal_node.go": true, "deal_node_bundle.go": true,
		"deal_node_model.go": true, "deal_node_request.go": true, "deal_obligation.go": true,
		"deal_paper.go":   true,
		"deal_resolve.go": true, "deal_sellers.go": true, "deal_standard_history.go": true,
		"deal_standard_history_staple.go": true, "deal_v1.go": true, "deal_window.go": true, "pin.go": true,
	}
	opens := regexp.MustCompile(`(?m)^[^/\n]*\bopenDeal(Session|StoreRead)\b`)
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		require.NoError(t, err)
		if opens.Match(src) {
			assert.True(t, listed[f], "%s opens a store itself: use openDealFor or openDealReadFor (deal_resolve.go)", f)
		}
	}
}

// The files written for deals with two sellers hold no key, name or signature
// in common.
func TestTwoSellersFilesShareNoKeyNameOrSignature(t *testing.T) {
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	deals := []string{buyFrom(t, buyer, alder, "Alder"), buyFrom(t, buyer, kestrel, "Kestrel")}
	long := regexp.MustCompile(`[0-9a-f]{64,}|[A-Za-z0-9+/_-]{43,}`)
	var files []string
	for _, id := range deals {
		path := filepath.Join(t.TempDir(), "copy.json")
		dealRun(t, "report", "--deal", id, "--share", "counterparty", "--to", "the other side", "--bundle", path)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		sealed := filepath.Join(t.TempDir(), "report.json")
		dealRun(t, "report", "--deal", id, "--out", sealed)
		own, err := os.ReadFile(sealed)
		require.NoError(t, err)
		files = append(files, string(raw)+string(own))
	}
	// Neither carries the profile's own key.
	var general string
	withSession(t, func(s *dealSession) { general = s.recordKeyHex() })
	for _, f := range files {
		assert.NotContains(t, f, general)
	}
	assert.NotContains(t, files[0], "Kestrel")
	assert.NotContains(t, files[1], "Alder")
	// What both may hold names no one: a rules pack's public digest, the
	// digest of the report's rows (the two purchases read alike), and the
	// fixtures' placeholder digest.
	public := map[string]bool{strings.Repeat("a", 64): true}
	for _, m := range regexp.MustCompile(`"(?:pack_digest|rows_digest)":"([0-9a-f]{64})"`).FindAllStringSubmatch(files[0], -1) {
		public[m[1]] = true
	}
	var common []string
	for _, v := range long.FindAllString(files[0], -1) {
		if !public[v] && strings.Contains(files[1], v) {
			common = append(common, v)
		}
	}
	assert.Empty(t, common)
}

// A History takes one seller's deals; a pick across sellers, a Standard History
// and windows are refused, saying why (actionstate#3567).
func TestAHistoryIsOfOneSellersDeals(t *testing.T) {
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	a, k := buyFrom(t, buyer, alder, "Alder"), buyFrom(t, buyer, kestrel, "Kestrel")
	out := filepath.Join(t.TempDir(), "history.json")
	assert.Contains(t, v1Err(t, "history", "--deal", a, "--deal", k, "--to", "a reader", "--with-payments", "--out", out), "different sellers")
	assert.NoFileExists(t, out)
	dealRun(t, "history", "--deal", a, "--to", "a reader", "--with-payments", "--out", out)
	assert.FileExists(t, out)
	assert.Contains(t, v1Err(t, "standard-history"), "not made yet on a profile that keeps a store for each seller")
	assert.Contains(t, v1Err(t, "window", "list"), "not made yet on a profile that keeps a store for each seller")
}

// Another process's send to a seller cannot go through while the profile's own
// store is held, so two sends never read the limit beside each other: every
// command on the profile takes that lock before it opens a seller's store
// (actionstate#3567).
func TestASellerCommandWaitsForTheProfilesLock(t *testing.T) {
	if testing.Short() {
		t.Skip("builds capsulectl and its plugins")
	}
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	deal := buyFrom(t, buyer, alder, "Alder")
	bin := filepath.Join(installedCapsulectl(t), "capsulectl")
	note := func() *exec.Cmd {
		return exec.Command(bin, "--profile", "deal", "deal", "note", "--deal", deal, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at most 40 dollars","max_total_minor":4000}`))
	}
	done := make(chan error, 1)
	withSession(t, func(*dealSession) {
		cmd := note()
		go func() {
			out, err := cmd.CombinedOutput()
			t.Log(err, string(out))
			done <- err
		}()
		select {
		case err := <-done:
			// Ended while the store was held: only a refusal to wait will do.
			assert.Error(t, err, "it went through while the profile's store was held")
			t.Log("it did not wait")
			done <- err
		case <-time.After(5 * time.Second):
		}
	})
	// It was waiting: released, it goes through.
	require.NoError(t, <-done)
}

// A seller's whole directory gone is a loss to restore, never nothing spent
// and never a new store under the same name.
func TestASellersLostDirectoryIsNamed(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	buyFrom(t, buyer, alder, "Alder")
	var dir string
	withSession(t, func(s *dealSession) {
		st, err := s.namedSeller(t.Context(), "Alder")
		require.NoError(t, err)
		dir = st.storeDir()
	})
	require.NoError(t, os.RemoveAll(dir))
	out, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	assert.ErrorContains(t, err, `"Alder" are missing`, out)
	_, err = invoke(t, "", "--profile", "deal", "deal", "seller", "add", "Alder")
	assert.ErrorContains(t, err, `"Alder" are missing`)
	out, err = invoke(t, "", "--profile", "deal", "deal", "doctor")
	assert.Error(t, err)
	assert.Contains(t, out, "Alder")
}

// On a turned-on profile only an offer needs --with: every other file goes to
// the store that holds its deal.
func TestOnlyAnOfferNeedsWith(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	offer := filepath.Join(t.TempDir(), "offer.json")
	sent := dealRun(t, "offer", "--with", "Alder", "--input", writeJSON(t, offerTo(alder.party.signer)), "--out", offer)
	alder.act(t)
	dealRun(t, "receive", offer)
	agreement := filepath.Join(t.TempDir(), "agreement.json")
	dealRun(t, "agree", sent["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", agreement)
	buyer.act(t)
	assert.Contains(t, v1Err(t, "receive", agreement, "--with", "Birch"), "is kept with Alder, not with Birch")
	dealRun(t, "receive", agreement)
}

// A seller's key list that is gone is a loss to restore, never a seller who
// may sign with any key; and a window has no seller stores yet.
func TestALostKeyListAndAWindowedStoreAreRefused(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	buyFrom(t, buyer, alder, "Alder")
	var list string
	withSession(t, func(s *dealSession) {
		st, err := s.namedSeller(t.Context(), "Alder")
		require.NoError(t, err)
		list = filepath.Join(st.storeDir(), sellerKeysFile)
	})
	require.NoError(t, os.Remove(list))
	renewed := newV1Side(t)
	var key string
	buyer.act(t)
	key = dealRun(t, "seller", "add", "Alder")["public_key"].(string)
	offer, _ := offerFromSeller(t, renewed, key)
	buyer.act(t)
	assert.Contains(t, v1Err(t, "receive", offer, "--with", "Alder"), `the keys of "Alder" are missing`)

	out, err := invoke(t, "", "--profile", "windowed", "deal", "init", "--dir", filepath.Join(t.TempDir(), "w"), "--no-witness", "--window", "month", "--store-per-seller")
	assert.ErrorContains(t, err, "cannot keep a store for each seller", out)
}

// A counter-offer goes to the seller whose offer it answers; an emptied key
// list is a loss; and a send by any store shows the schedule runs.
func TestSellerStoresShareNoOfferAndOneSchedule(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	key := dealRun(t, "seller", "add", "Alder")["public_key"].(string)
	offer, _ := offerFromSeller(t, alder, key)
	buyer.act(t)
	dealRun(t, "receive", offer, "--with", "Alder")
	raw, err := os.ReadFile(offer)
	require.NoError(t, err)
	theirs, err := xdealv1.VerifySent(raw, nil)
	require.NoError(t, err)
	birch := newV1Side(t)
	buyer.act(t)
	assert.Contains(t, v1Err(t, "offer", "--with", "Birch", "--counter-to", theirs.Digest,
		"--input", writeJSON(t, offerTo(birch.party.signer)), "--out", filepath.Join(t.TempDir(), "counter.json")), "goes to the seller who made it")

	// The same through the input's own counter_to.
	in := strings.Replace(offerTo(birch.party.signer), "{", `{"counter_to":{"type":"deal-record","digest_alg":"SHA-256","digest":"`+theirs.Digest+`"},`, 1)
	assert.Contains(t, v1Err(t, "offer", "--with", "Birch", "--input", writeJSON(t, in), "--out", filepath.Join(t.TempDir(), "counter2.json")), "goes to the seller who made it")

	withSession(t, func(s *dealSession) {
		st, err := s.namedSeller(t.Context(), "Alder")
		require.NoError(t, err)
		assert.False(t, s.scheduleRunning(t.Context(), cli.Clock()))
		_, err = st.db.ExecContext(t.Context(), `CREATE TABLE IF NOT EXISTS deal_scheduled_send (witness TEXT PRIMARY KEY, at TEXT NOT NULL)`)
		require.NoError(t, err)
		_, err = st.db.ExecContext(t.Context(), `INSERT INTO deal_scheduled_send (witness, at) VALUES (?, ?)`, s.p.Checkpoint.Endpoint+"\n"+s.p.Checkpoint.PublicKey, cli.Clock().UTC().Format(time.RFC3339))
		require.NoError(t, err)
		assert.True(t, s.scheduleRunning(t.Context(), cli.Clock()))
		require.NoError(t, os.WriteFile(filepath.Join(st.storeDir(), sellerKeysFile), nil, 0o600))
		_, err = st.sellerKeys()
		assert.ErrorContains(t, err, "are missing")
	})
}

// A restore that brings back a seller's directory without its database or
// marker is still a loss: no empty store is made.
func TestAHalfRestoredSellerIsNotMadeAgain(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	buyFrom(t, buyer, alder, "Alder")
	var database, dir string
	withSession(t, func(s *dealSession) {
		st, err := s.namedSeller(t.Context(), "Alder")
		require.NoError(t, err)
		database, dir = st.p.Connection.Database, st.storeDir()
	})
	require.NoError(t, os.Remove(database))
	require.NoError(t, os.Remove(filepath.Join(dir, sellerStoreMade)))
	_, err := invoke(t, "", "--profile", "deal", "deal", "seller", "add", "Alder")
	assert.ErrorContains(t, err, `"Alder" are missing`)
	assert.NoFileExists(t, database)
}

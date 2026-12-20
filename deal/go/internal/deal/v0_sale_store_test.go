package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What an x-deal-v0 sale made before `deal sale` and `deal open` were removed
// (evidencebook#1279) can still do, on a store capsulectl-deal v0.1.4 wrote
// (testdata/deal/v0-sale-store/make.sh): `deal list` lists it, its sale
// bundle verifies, each buyer's thread goes on as a deal, and its own log
// takes no more steps.

const v0SaleStoreDir = "testdata/deal/v0-sale-store"

// v0SaleIDs are the fixture store's sales and threads (make.sh).
type v0SaleIDs struct {
	Live, ThreadA, ThreadB, Closed, Checked, ThreadC string
}

// v0SaleStore copies the fixture store into a fresh profile named deal, with
// the deal clock after the store's last step, and returns its ids.
func v0SaleStore(t *testing.T) v0SaleIDs {
	t.Helper()
	home := t.TempDir()
	dealTestEnv(t, home)
	setDealClock(t, "2027-01-04T18:00:00Z")
	store := filepath.Join(t.TempDir(), "store")
	require.NoError(t, os.MkdirAll(store, 0o700))
	for _, name := range []string{"deal.db", "signing.seed", "checkpoint.seed", "deal_version"} {
		b, err := os.ReadFile(filepath.Join(v0SaleStoreDir, "store", name))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(store, name), b, 0o600))
	}
	neutral, err := filepath.Abs(neutralMateriality)
	require.NoError(t, err)
	yaml, err := os.ReadFile(filepath.Join(v0SaleStoreDir, "deal.yaml"))
	require.NoError(t, err)
	profiles := filepath.Join(home, "capsule", "profiles")
	require.NoError(t, os.MkdirAll(profiles, 0o700))
	written := strings.NewReplacer("@STORE@", store, "@NEUTRAL@", neutral).Replace(string(yaml))
	require.NoError(t, os.WriteFile(filepath.Join(profiles, "deal.yaml"), []byte(written), 0o600))
	var ids map[string]string
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(v0SaleStoreDir, "sales.json")), &ids))
	return v0SaleIDs{Live: ids["live"], ThreadA: ids["thread_a"], ThreadB: ids["thread_b"], Closed: ids["closed"], Checked: ids["checked"], ThreadC: ids["thread_c"]}
}

// fixtureRecords reads one of the fixture's exports.
func fixtureRecords(t *testing.T, name string) ([]map[string]any, string) {
	t.Helper()
	path := filepath.Join(v0SaleStoreDir, name)
	var recs []map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, path), &recs))
	return recs, path
}

// `deal list` lists both sales by kind, the closed one closed and the one
// whose listing is still up open, beside their threads.
func TestAnExistingV0SaleIsListed(t *testing.T) {
	ids := v0SaleStore(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.NoError(t, err, out)
	var listed []dealListing
	require.NoError(t, json.Unmarshal([]byte(out), &listed), out)
	byID := map[string]dealListing{}
	for _, l := range listed {
		byID[l.DealID] = l
	}
	require.Contains(t, byID, ids.Live)
	assert.Equal(t, "sale", byID[ids.Live].Kind)
	assert.Equal(t, "open", byID[ids.Live].State, "a sale whose listing is up stays open: closing a sale is retired")
	require.Contains(t, byID, ids.Closed)
	assert.Equal(t, "sale", byID[ids.Closed].Kind)
	assert.Equal(t, "closed", byID[ids.Closed].State)
	assert.Regexp(t, `^[^:]+: listing ended, [A-Z][a-z]{2} \d{1,2}(, \d{4})?\.$`, listings(t, "--json")[ids.Closed], "a sale closed before says so, dated when it ended")
	for _, thread := range []string{ids.ThreadA, ids.ThreadB} {
		require.Contains(t, byID, thread)
		assert.Equal(t, "deal", byID[thread].Kind)
	}
}

// A sale bundle written before the removal still verifies, posts and the
// taken-down listing included.
func TestAnExistingSaleBundleStillVerifies(t *testing.T) {
	v0SaleStore(t)
	bundle := decodeExact(t, mustRead(t, filepath.Join(v0SaleStoreDir, "sale-bundle.json")))
	verdict, findings := verifySale(t, bundle)
	assert.Equal(t, "VALID", verdict, findings)
	assert.Empty(t, findings)
	entries, threads := saleSection(bundle)
	assert.Len(t, entries, 2)
	assert.Len(t, threads, 2)
	for _, kind := range []string{"sale_unpost", "thread", "thread_opened", "sale_cut"} {
		assert.NotEmpty(t, saleBodies(t, bundle, kind), kind)
	}
}

// A sale's own log takes no more steps: a check or note naming it is refused
// with what still works, and so is a posting on a thread.
func TestAnExistingSalesLogTakesNoMoreSteps(t *testing.T) {
	ids := v0SaleStore(t)
	posting := `{"action":"post","posting":{"text":"Example bicycle.","classes":["price"],"platform":"marketplace.example"}}`
	for _, args := range [][]string{
		{"check", "--deal", ids.Live, "--input", writeJSON(t, posting)},
		{"note", "--deal", ids.Live, "--kind", "act", "--input", writeJSON(t, posting)},
		{"note", "--deal", ids.Live, "--kind", "message", "--input", writeJSON(t, `{"from":"agent","text":"hi"}`)},
		{"check", "--deal", ids.ThreadA, "--input", writeJSON(t, `{"action":"offer","amount_minor":190000,"posting":{"text":"x","classes":[],"platform":"marketplace.example"}}`)},
	} {
		_, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
		require.ErrorIs(t, err, cli.ErrInput, args)
		assert.Contains(t, err.Error(), saleStepsRetired, args)
		assert.NotContains(t, err.Error(), "deal sale", args)
	}
}

// A thread's offer carries the classes of the listings recorded live when it
// is checked: the one still up on marketplace.example, not the one taken
// down on other.example before the removal. A listing taken down since can
// no longer be recorded, so it stays in force (evidencebook#1279).
func TestAThreadOfAnExistingSaleCarriesItsLiveListing(t *testing.T) {
	ids := v0SaleStore(t)
	sealed, given, _ := ruleInputs(t, ids.ThreadA, offerInput)
	assert.Equal(t, []any{"condition", "price"}, sealed["listing_classes"])
	assert.Equal(t, sealed["listing_classes"], given["listing_classes"], "the checker is given what is sealed")
}

// Closing a thread closes that deal only: the sale is left as it was, and
// nothing printed names a removed command.
func TestClosingAThreadOfAnExistingSaleLeavesTheSale(t *testing.T) {
	ids := v0SaleStore(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "close", "--deal", ids.ThreadA, "--input", writeJSON(t, `{"status":"not_selected"}`))
	require.NoError(t, err, out)
	for _, word := range []string{"sale_open_listings", "sale_closed", "deal sale", "unpost"} {
		assert.NotContains(t, out, word)
	}
	list, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.NoError(t, err, list)
	var listed []dealListing
	require.NoError(t, json.Unmarshal([]byte(list), &listed), list)
	for _, l := range listed {
		switch l.DealID {
		case ids.Live:
			assert.Equal(t, "open", l.State)
		case ids.ThreadA:
			assert.Equal(t, "closed", l.State)
		}
	}
	_, err = invoke(t, "", "--profile", "deal", "deal", "close", "--deal", ids.ThreadA, "--input", writeJSON(t, `{"status":"not_selected"}`))
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), closedDealRefusal)
}

// The profile checker holds a sale's post to its rules: each hand edit of
// the sealed post is rejected.
func TestTheProfileCheckerHoldsAPost(t *testing.T) {
	recs, path := fixtureRecords(t, "sale-export.json")
	out, err := runProfileChecker(t, path)
	require.NoError(t, err, out)
	at := map[string]int{}
	for i, r := range recs {
		if ty, ok := r["type"].(string); ok {
			if _, seen := at[ty]; !seen {
				at[ty] = i
			}
		}
	}
	for name, c := range map[string]struct {
		edit map[int]func(map[string]any)
		want string
	}{
		"a card answer": {map[int]func(map[string]any){at["action-approval/v0"]: func(r map[string]any) {
			b := r["body"].(map[string]any)
			b["authority"] = "card_answer"
			delete(b, "said_commitment")
		}}, "an answer without the user's words does not"},
		"a post that did not ask": {map[int]func(map[string]any){at["action-evaluation/v0"]: func(r map[string]any) {
			b := r["body"].(map[string]any)
			b["disposition"] = "DO"
			// The schema stage (run when jsonschema is installed) requires a
			// DO to carry no findings or options; clear them so the rule
			// under test, not the schema, is what refuses the record.
			b["findings"] = []any{}
			b["options"] = []any{}
		}}, "every post check asks"},
		"another check on the sale": {map[int]func(map[string]any){at["proposed-action/v0"]: func(r map[string]any) {
			b := r["body"].(map[string]any)
			b["action"] = "offer"
			delete(b, "posting")
		}}, "checks only a listing post"},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := runProfileChecker(t, writeRecords(t, relinked(t, recs, nil, c.edit)))
			require.Error(t, err, out)
			assert.Contains(t, out, c.want)
		})
	}
}

// In the user's own copy the profile checker recomputes each sealed
// listing_classes from the sale's log, and flags one that does not match.
// Given alone, or beside another sale's log, a thread's value is a producer
// input.
func TestTheProfileCheckerRecomputesTheListingClasses(t *testing.T) {
	_, salePath := fixtureRecords(t, "checked-sale-export.json")
	recs, threadPath := fixtureRecords(t, "checked-thread-export.json")
	var sealed []any
	for _, r := range recs {
		if typeOf(r) == dealprofile.TypeProposedAction {
			sealed = append(sealed, r["body"].(map[string]any)["listing_classes"])
		}
	}
	assert.Equal(t, []any{nil, []any{"condition", "price"}, []any{}, []any{}}, sealed, "the commit: marketplace states none, so nothing in common")
	out, err := runProfileChecker(t, salePath, threadPath)
	require.NoError(t, err, out)
	assert.Equal(t, 4, strings.Count(out, "matches the sale's listings in force then"), out)

	alone, err := runProfileChecker(t, threadPath)
	require.NoError(t, err, alone)
	assert.Equal(t, 3, strings.Count(alone, "is a producer input"), alone)

	_, otherPath := fixtureRecords(t, "sale-export.json")
	beside, err := runProfileChecker(t, otherPath, threadPath)
	require.NoError(t, err, beside)
	assert.Equal(t, 3, strings.Count(beside, "is a producer input"), beside)
	assert.NotContains(t, beside, "matches the sale's listings")

	var last int
	for i, r := range recs {
		if typeOf(r) == dealprofile.TypeProposedAction {
			last = i
		}
	}
	edited := relinked(t, recs, nil, map[int]func(map[string]any){last: func(r map[string]any) {
		r["body"].(map[string]any)["listing_classes"] = []any{"condition"}
	}})
	out, err = runProfileChecker(t, salePath, writeRecords(t, edited))
	require.Error(t, err, out)
	assert.Contains(t, out, "is ['condition'], but the sale's listings in force then state []")
}

// A post check sealed before the removal still counts in its period's
// checks, its rules answer not_applicable.
func TestDealListCountsAnExistingPostCheck(t *testing.T) {
	v0SaleStore(t)
	recs, _ := fixtureRecords(t, "sale-export.json")
	at, err := time.Parse(time.RFC3339, recs[0]["x-deal-v0"].(map[string]any)["at"].(string))
	require.NoError(t, err)
	day := at.UTC().Format("2006-01-02")
	next := at.UTC().AddDate(0, 0, 1).Format("2006-01-02")
	out, err := invoke(t, "", "--profile", "deal", "deal", "list", "--since", day, "--until", next, "--json")
	require.NoError(t, err, out)
	assert.Contains(t, out, `"not_applicable":`)
}

// foldLive is the one definition of a live listing: the latest checked post
// act per platform, unless a takedown followed it; a later post on a
// taken-down platform makes it live again.
func TestFoldLiveKeepsTheLatestPostUnlessTakenDown(t *testing.T) {
	postOn := func(platform string, classes ...string) dealEvent {
		return dealEvent{Kind: "act", Act: &dealAct{Action: postAction, Posting: &dealPosting{Platform: platform, Classes: classes}}}
	}
	steps := []liveStep{
		{postOn("a.example", "price", "condition"), "p1"},
		{postOn("b.example", "price"), "p2"},
		{postOn("a.example", "price"), "p3"},
		{dealEvent{Kind: "sale_unpost", SaleUnpost: &dealSaleUnpost{Platform: "b.example", Post: "p2"}}, "u1"},
		{dealEvent{Kind: "act", Act: &dealAct{Action: postAction, Unchecked: true, Posting: &dealPosting{Platform: "c.example"}}}, "p4"},
	}
	live := foldLive(steps)
	assert.Equal(t, map[string]liveListing{"a.example": {Digest: "p3", Classes: []string{"price"}}}, live, "a re-post replaces, a takedown removes, an unchecked post is not live")
	live = foldLive(append(steps, liveStep{postOn("b.example", "condition"), "p5"}))
	assert.Equal(t, "p5", live["b.example"].Digest, "a post after the takedown makes it live again")
}

// A sale closed before the removal reads closed in its lifecycle, with
// nothing open, rather than failing.
func TestAnExistingClosedSalesLifecycleIsClosed(t *testing.T) {
	ids := v0SaleStore(t)
	l := buildDealLifecycle(chainSteps(t, ids.Closed), time.Now())
	assert.Equal(t, "closed", l.State)
	assert.Nil(t, l.Open)
}

// A sale closed before the removal has finally ended, so a witnessed tick
// holding its last checkpoint takes it out of the tick (settleEnded, tested
// end to end in TestAClosedSaleLeavesTheTick); a sale still open, its listing
// up, has not, and stays in it, as no command can close it any more.
func TestAnExistingClosedSaleHasFinallyEnded(t *testing.T) {
	ids := v0SaleStore(t)
	assert.True(t, dealFinallyClosed(chainSteps(t, ids.Closed)))
	assert.True(t, dealFinallyClosed(chainSteps(t, ids.Checked)))
	assert.False(t, dealFinallyClosed(chainSteps(t, ids.Live)))
}

// The profile checker takes a sale's latest post proposal: proposal A, then
// proposal B with B's evaluation, approval and post, is valid. Built from the
// fixture's two posts, with the first one's answer and act dropped.
func TestTheProfileCheckerTakesTheLatestProposal(t *testing.T) {
	recs, _ := fixtureRecords(t, "sale-export.json")
	var proposals []int
	for i, r := range recs {
		if typeOf(r) == dealprofile.TypeProposedAction {
			proposals = append(proposals, i)
		}
	}
	require.Len(t, proposals, 2)
	drop := map[int]bool{}
	for i := proposals[0] + 1; i < proposals[1]; i++ {
		drop[i] = true
	}
	out, err := runProfileChecker(t, writeRecords(t, relinked(t, recs, drop, nil)))
	require.NoError(t, err, out)
	assert.Contains(t, out, "ALL OK")
}

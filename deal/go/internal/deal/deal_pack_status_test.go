// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// statusHome is a profile whose set-up folder is empty.
func statusHome(t *testing.T) (folder string) {
	t.Helper()
	newV1Side(t)
	t.Setenv("HOME", t.TempDir())
	return filepath.Join(os.Getenv("HOME"), ".local", "share", "capsule-deal")
}

// packStatusOf runs the command and holds that it records nothing.
func packStatusOf(t *testing.T, args ...string) map[string]any {
	t.Helper()
	before := len(checkLogCapsules(t))
	if len(args) == 0 {
		args = []string{"--rail", "card"}
	}
	out := dealRun(t, append([]string{"pack", "status"}, args...)...)
	assert.Len(t, checkLogCapsules(t), before, "status seals nothing")
	return out
}

func approveNamed(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "p.json")
	require.NoError(t, os.WriteFile(path, embeddedPacks[name], 0o600))
	return dealRun(t, "pack", "approve", "--pack", path, "--chat-yes", chatWords)["approval"].(string)
}

// An approved pack is found without being named, by its digest and never by
// what lies in the folder.
func TestPackStatusFindsTheApprovedPack(t *testing.T) {
	folder := statusHome(t)
	none := packStatusOf(t)
	assert.Equal(t, packNone, none["state"])
	assert.NotContains(t, none, "pack_id")
	assert.NotContains(t, none, "pack_digest")
	id := approveNamed(t, "retail")

	gone := packStatusOf(t)
	assert.Equal(t, packApproved, gone["state"])
	assert.NotContains(t, gone, "path")
	assert.Contains(t, gone["restore"], "pack get retail --out")

	place := dealRun(t, "pack", "get", "retail")["path"].(string)
	got := packStatusOf(t)
	assert.Equal(t, []any{packApproved, id, place}, []any{got["state"], got["approval"], got["path"]})
	assert.NotContains(t, got, "restore")
	assert.NotContains(t, got, "say", "nothing is asked or told")

	// Another file in its place is not used and not written over.
	require.NoError(t, os.WriteFile(place, []byte(`{"id":"mine"}`), 0o600))
	changed := packStatusOf(t)
	assert.Equal(t, packApproved, changed["state"])
	assert.NotContains(t, changed, "path")
	second := filepath.Join(folder, "admission-retail-published.json")
	assert.Contains(t, changed["restore"], shellWord(second))
	dealRun(t, "pack", "get", "retail", "--out", second)
	assert.Equal(t, second, packStatusOf(t)["path"])
	require.NoError(t, os.WriteFile(second, []byte(`{}`), 0o600))
	assert.NotContains(t, packStatusOf(t), "restore")
	assert.Contains(t, packStatusOf(t)["next"], "ask the person for a place")
}

// An installed pack without an approval leads to the card, and no other file
// of the folder counts.
func TestPackStatusOfAnInstalledPack(t *testing.T) {
	folder := statusHome(t)
	require.NoError(t, os.MkdirAll(folder, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "another.json"), retailPackBytes, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "admission-retail.json"), append([]byte(" x"), retailPackBytes...), 0o600))
	assert.Equal(t, packNone, packStatusOf(t)["state"])
	require.NoError(t, os.WriteFile(filepath.Join(folder, "admission-retail.json"), retailPackBytes, 0o600))
	got := packStatusOf(t)
	assert.Equal(t, packInstalled, got["state"])
	assert.Contains(t, got["next"], "before their yes")
	assert.NotContains(t, got, "approval")
	assert.Equal(t, got["pack_id"], packStatusOf(t, "--rail", "invoice")["pack_id"], "with no business pack the retail rules decide")

	// On a machine with no profile yet the answer is the same.
	var none map[string]any
	out, err := invoke(t, "", "--profile", "not-made-yet", "deal", "pack", "status", "--rail", "card")
	require.NoError(t, err, out)
	require.NoError(t, cli.DecodeJSONAs("out", []byte(out), &none))
	assert.Equal(t, packInstalled, none["state"])
}

// Business for an order paid by invoice, retail otherwise, and neither in the
// other's place.
func TestPackStatusPicksByTheRail(t *testing.T) {
	statusHome(t)
	dealRun(t, "pack", "get", "business")
	approveNamed(t, "retail")
	assert.Equal(t, packInstalled, packStatusOf(t, "--rail", "invoice")["state"], "asked about, not replaced")
	business := approveNamed(t, "business")
	assert.Equal(t, business, packStatusOf(t, "--rail", "Invoice")["approval"])
	for _, rail := range []string{"card", "bank_transfer", "unknown"} {
		assert.Equal(t, "asg/admission_retail/1.0.0", packStatusOf(t, "--rail", rail)["pack_id"], rail)
	}

	statusHome(t)
	approveNamed(t, "business")
	got := packStatusOf(t, "--rail", "card")
	assert.Equal(t, packNone, got["state"])
	assert.Contains(t, got["say"], "The rules you approved are for orders paid by invoice")
	unknown := packStatusOf(t, "--rail", "unknown")
	assert.Contains(t, unknown["say"], "I don't know how this order is paid")
	assert.Contains(t, unknown["say"], "Nothing was ordered or paid")

	// With only the retail rules approved they decide an invoice too: under
	// $10 they allow it, at $10 or more they say why not.
	statusHome(t)
	retail := approveNamed(t, "retail")
	assert.Equal(t, retail, packStatusOf(t, "--rail", "invoice")["approval"])
	invoice := withRecourse(t, `{"rail":"invoice","refundable":false}`)
	assert.Equal(t, "GO", dealRun(t, "admit", "--deal", packDeal(t, 800, 5000, invoice), "--pack", retailPackPath(t))["verdict"])
	out, err := invoke(t, "", admitPackArgs(packDeal(t, 4000, 5000, invoice), t)...)
	require.ErrorIs(t, err, cli.ErrRefused, out)
	assert.Contains(t, out, "Your rules only let me spend $10 or more with a card payment I know is refundable, and this isn't one.")
}

// A withdrawal and a signed no are said and end it, though the file is there;
// a later approval stands again.
func TestPackStatusAfterAWithdrawalOrANo(t *testing.T) {
	statusHome(t)
	dealRun(t, "pack", "get", "retail")
	approveNamed(t, "retail")
	dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t))
	got := packStatusOf(t)
	assert.Equal(t, packWithdrawn, got["state"])
	assert.Equal(t, retailPacks["asg/admission_retail/1.0.0"], got["pack_digest"], "the withdrawal is told of this digest")
	assert.Contains(t, got["say"], "no longer in force")
	assert.Contains(t, got["next"], "Do not ask for the approval again")
	approveNamed(t, "retail")
	assert.Equal(t, packApproved, packStatusOf(t)["state"])

	// A key pinned since ends the chat yes, which is no withdrawal: asked anew.
	keys := pinApprover(t)
	dealRun(t, "pack", "get", "retail") // pinning made another home
	assert.Equal(t, packInstalled, packStatusOf(t)["state"])
	_, err := approveRetail(t, keys, cli.DecisionRefuse)
	require.ErrorIs(t, err, cli.ErrRefused)
	no := packStatusOf(t)
	assert.Equal(t, packRefused, no["state"])
	assert.Contains(t, no["say"], "You said no")

	// With the key gone the chat yes counts again, here as at the admission.
	unpinChecker(t)
	assert.Equal(t, packApproved, packStatusOf(t)["state"])
	assert.Contains(t, chatApprove(t)["note"], "already approved")

	keys = pinApprover(t)
	out, err := approveRetail(t, keys, cli.DecisionAllow)
	require.NoError(t, err, out)
	assert.Equal(t, packApproved, packStatusOf(t)["state"], "a signed yes")
}

// A pin that can never pay is told before a yes is asked for and before an
// approved pack is used.
func TestPackStatusStopsAtAPinThatCanNeverPay(t *testing.T) {
	statusHome(t)
	stub := homeStub(t, "capsulectl-actionstate", "echo '{}'")
	trustRoots(t, filepath.Dir(stub))
	faulty := map[string]any{"command": []string{stub, "check-plugin"}, "protocol": cli.CheckProtocol}
	pinChecker(t, faulty)
	assert.NotContains(t, packStatusOf(t), "stop", "no pack, nothing to stop")
	dealRun(t, "pack", "get", "retail")
	got := packStatusOf(t)
	assert.Equal(t, packInstalled, got["state"])
	assert.Contains(t, got["stop"], "were not approved")
	assert.Contains(t, got["next"], "ask for no approval")
	unpinChecker(t)
	id := approveNamed(t, "retail")
	pinChecker(t, faulty)
	got = packStatusOf(t)
	assert.Equal(t, []any{packApproved, id}, []any{got["state"], got["approval"]})
	assert.Contains(t, got["stop"], "approved earlier")
}

// A payment check that pauses for another reason names the rules the order was
// admitted under; one they do not cover does not say they admitted it.
func TestAPausedPayCheckNamesTheRules(t *testing.T) {
	const line = "Your retail rules allowed this order, within the $50 limit you set."
	dealID := retailAgreed(t, 4000, 5000)
	in := strings.Replace(retailPay(4100, "USD", "card", true, kettleWho), `"item":"lamp"`, `"item":"lamp","conditions":{"delivery":"Friday"}`, 1)
	got := dealCheckOf(t, dealID, in)
	require.Equal(t, "pause", got["verdict"], "%v", got)
	assert.Equal(t, 1, strings.Count(got["card"].(string), line), got["card"])
	over := dealCheckOf(t, dealID, retailPay(5100, "USD", "card", true, kettleWho))
	require.NotEqual(t, "pass", over["verdict"])
	assert.NotContains(t, over["card"], "rules allowed this order", "over the limit the rules do not cover it")
}

// How the order is paid is asked only where it decides the pack: where the
// person has the business pack. No pack is named before.
func TestPackStatusAsksHowTheOrderIsPaidWhereItMatters(t *testing.T) {
	statusHome(t)
	bare := func() any { return dealRun(t, "pack", "status")["state"] }
	assert.Equal(t, packNone, bare())
	business := func() { dealRun(t, "pack", "get", "business") }
	retail := func() { approveNamed(t, "retail") }
	withdraw := func() { dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t)) }
	noMore := func() {
		approveNamed(t, "business")
		dealRun(t, "pack", "withdraw", "--pack", businessPackPath(t))
	}
	for name, c := range map[string]struct {
		set  []func()
		want string
	}{
		"business installed":                   {[]func(){business}, packNeedsRail},
		"business installed, retail approved":  {[]func(){business, retail}, packNeedsRail},
		"business installed, retail withdrawn": {[]func(){business, retail, withdraw}, packNeedsRail},
		"retail approved":                      {[]func(){retail}, packApproved},
		"retail withdrawn":                     {[]func(){retail, withdraw}, packWithdrawn},
		"business withdrawn":                   {[]func(){noMore}, packWithdrawn},
		"business withdrawn, retail approved":  {[]func(){noMore, retail}, packApproved},
	} {
		t.Run(name, func(t *testing.T) {
			statusHome(t)
			for _, set := range c.set {
				set()
			}
			assert.Equal(t, c.want, bare())
		})
	}
}

// One yes in chat, given at one shop's checkout, is the approval of a later
// order at another shop: approvals are the profile's, not a shop's.
func TestAnApprovalAtOneShopCountsAtAnother(t *testing.T) {
	statusHome(t)
	id := approveNamed(t, "retail")
	for _, shop := range []string{"kettle.example", "lamp.example"} {
		dealID := packDeal(t, 4000, 5000, strings.ReplaceAll(v1Opening, "kettle.example", shop))
		assert.Equal(t, id, packStatusOf(t)["approval"], shop)
		assert.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"], shop)
	}
}

// An answer about one pack never says what became of the other.
func TestPackStatusSaysOnlyWhatItsPackIs(t *testing.T) {
	end := func(name, path string) {
		approveNamed(t, name)
		dealRun(t, "pack", "withdraw", "--pack", path)
	}
	statusHome(t)
	end("retail", retailPackPath(t))
	approveNamed(t, "business")
	got := packStatusOf(t, "--rail", "invoice")
	assert.Equal(t, packApproved, got["state"])
	assert.NotContains(t, got, "say")
	assert.Equal(t, packWithdrawn, packStatusOf(t, "--rail", "card")["state"])

	statusHome(t)
	end("business", businessPackPath(t))
	for _, rail := range []string{"invoice", "card"} {
		got = packStatusOf(t, "--rail", rail)
		assert.Equal(t, packWithdrawn, got["state"], rail)
		assert.Contains(t, got["say"], "Your approval of the business rules is no longer in force", rail)
	}
}

// The rules line says a limit in bitcoin as the card does, with no marker of
// this program's left in it.
func TestTheRulesLineInBitcoin(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	cov := &retailCoverage{ev: &dealAdmission{}, limit: &retailLimit{Amount: "0.00020000000", Currency: "BTC"}}
	said := cov.rulesLine(w)
	assert.Contains(t, said, "Your retail rules allowed this order, within the 20,000 sat limit you set.")
	assert.Equal(t, resolveBitcoin(said), said)
	assert.NotContains(t, said, moneyMarkOpen)
}

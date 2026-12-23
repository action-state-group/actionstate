package deal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// youChoseOption is the page bootstrap's own use of the array; the viewer's
// runtime names youChose itself, so only this page's bootstrap is checked.
const youChoseOption = "youChose: capsulectlDealPage.you_chose"

// `deal report --html` gives the holder's own page the array of what the
// person chose, one full phrase for each answer, as the page input
// (evidencebook#1682, capsule-viewer#1438).
func TestV1ReportPageCarriesWhatYouChose(t *testing.T) {
	// The label holds an emitter placeholder: free text must not break the page.
	const label = "Buy __TITLE_SLOT__ anyway"
	usePluginVerify(t)
	pay := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"` + strings.Repeat("ab", 32) + `"}`
	dealID := noLayerAgreed(t)
	check, card := pausedV1Check(t, dealID, pay)
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", check,
		"--choice", "proceed", "--said", "yes", "--shown-card", card, "--shown-options", `{"hold":"Don't buy","proceed":"`+label+`"}`)
	require.NoError(t, err, out)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])

	file := filepath.Join(t.TempDir(), "own.html")
	dealRun(t, "report", "--deal", dealID, "--html", file)
	page, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(page), youChoseOption)
	assert.JSONEq(t, `["you chose `+label+`"]`, string(pageBootstrapField(t, page, "you_chose")))
}

// An own copy with no human choice to show still carries the array, empty:
// a standing intent seals an act with no choice, so the empty array never
// says that no act is sealed; the page reads that from the bundle.
func TestV1ReportPageCarriesAnEmptyYouChoseForAnActWithNoChoice(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, paymentOffer)
	h.buyer.act(t)

	file := filepath.Join(t.TempDir(), "own.html")
	dealRun(t, "report", "--deal", h.dealID, "--html", file)
	page, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(page), youChoseOption)
	assert.JSONEq(t, `[]`, string(pageBootstrapField(t, page, "you_chose")))
}

// A shared copy gets neither the data nor the option, and none of the
// person's words, even when the list it is given is not empty; the shared
// bundle `--share --bundle` writes carries no line either.
func TestV1ReportPageForASharedCopyCarriesNoYouChose(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, paymentOffer)
	h.buyer.act(t)
	const words = "you chose Buy anyway"

	bundleFile := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", bundleFile)
	bundle, err := os.ReadFile(bundleFile)
	require.NoError(t, err)
	page, err := v1ReportPage(t.Context(), bundle, "capsulectl deal verify --bundle copy.json", nil, "", nil, false, false, []string{words}, false, nil)
	require.NoError(t, err)
	read := withoutViewerRuntime(page)
	assert.NotContains(t, read, youChoseOption)
	assert.NotContains(t, read, "you_chose")
	assert.NotContains(t, read, words)

	shared := filepath.Join(t.TempDir(), "shared.json")
	dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the other side", "--bundle", shared)
	written, err := os.ReadFile(shared)
	require.NoError(t, err)
	assert.NotContains(t, string(written), "you_chose")
	assert.NotContains(t, string(written), words)
}

// The shared bundle of a deal where the person did choose carries neither the
// line nor the host's label, while the holder's own page does.
func TestASharedBundleOfADealWithAChoiceCarriesNoLabel(t *testing.T) {
	usePluginVerify(t)
	const label = "Buy it right now"
	pay := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"` + strings.Repeat("ab", 32) + `"}`
	dealID := noLayerAgreed(t)
	check, card := pausedV1Check(t, dealID, pay)
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", check,
		"--choice", "proceed", "--said", "yes", "--shown-card", card, "--shown-options", `{"hold":"Don't buy","proceed":"`+label+`"}`)
	require.NoError(t, err, out)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])

	own := filepath.Join(t.TempDir(), "own.html")
	dealRun(t, "report", "--deal", dealID, "--html", own)
	ownPage, err := os.ReadFile(own)
	require.NoError(t, err)
	assert.Contains(t, string(ownPage), label, "the holder's own page has the label")

	shared := filepath.Join(t.TempDir(), "shared.json")
	dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "the other side", "--bundle", shared)
	written, err := os.ReadFile(shared)
	require.NoError(t, err)
	assert.NotContains(t, string(written), label)
	assert.NotContains(t, string(written), "you_chose")
}

// The page carries the approval notes this side worded, as the option the viewer draws: on an own copy
// and on a copy for someone else alike (each is given its own words), and nothing when there are none.
func TestV1ReportPageCarriesTheApprovalNotesItIsGiven(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, paymentOffer)
	h.buyer.act(t)
	bundleFile := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", bundleFile)
	bundle, err := os.ReadFile(bundleFile)
	require.NoError(t, err)
	const own = "You approved these rules in chat on 2026-12-22, and your agent recorded it. It isn't signed with a key of your own."
	const other = "The buyer's agent recorded that the buyer approved these rules in chat on 2026-12-22. The buyer did not sign this approval."
	for name, c := range map[string]struct {
		own   bool
		notes []string
		want  string
	}{"own copy": {true, []string{"Admitted.", own}, own}, "shared copy": {false, []string{other}, other}} {
		t.Run(name, func(t *testing.T) {
			page, err := v1ReportPage(t.Context(), bundle, "capsulectl deal verify --bundle copy.json", nil, "", nil, false, c.own, nil, false, c.notes)
			require.NoError(t, err)
			read := withoutViewerRuntime(page)
			assert.Contains(t, read, "approvalNotes: capsulectlDealPage.approval_notes")
			assert.Contains(t, read, strings.ReplaceAll(c.want, "'", `'`)+"", "the sentence is in the page data")
		})
	}
	page, err := v1ReportPage(t.Context(), bundle, "capsulectl deal verify --bundle copy.json", nil, "", nil, false, true, nil, false, nil)
	require.NoError(t, err)
	assert.NotContains(t, withoutViewerRuntime(page), "approvalNotes")
}

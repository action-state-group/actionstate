package deal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func embedded(t *testing.T, id string) pack.Pack {
	t.Helper()
	for _, e := range pack.Embedded() {
		p, err := e.Load()
		require.NoError(t, err)
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("%s is not embedded", id)
	return pack.Pack{}
}

// buyerPin pins the buyer's side at the digests of the embedded packs.
func buyerPin(t *testing.T, ids ...string) cli.ProfileRulesChecker {
	t.Helper()
	var digests []string
	for _, id := range ids {
		digests = append(digests, embedded(t, id).DefinitionDigest)
	}
	if len(digests) == 1 {
		return cli.ProfileRulesChecker{DefinitionDigest: digests[0]}
	}
	return cli.ProfileRulesChecker{DefinitionDigests: digests}
}

func TestANewerRuleVersionIsOfferedOnceAndNeverTaken(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	newest := embedded(t, "asg/everyday/0.4.0")
	dir, pin := t.TempDir(), buyerPin(t, "asg/everyday/0.3.13")
	before := pin

	offer, err := pendingRulesOffer(w, dir, pin, dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, offer)
	assert.Equal(t, "0.3.13", offer.From)
	assert.Equal(t, "0.4.0", offer.To)
	assert.Contains(t, offer.Say, "A newer version of your shopping rules is out: 0.4.0. You approved 0.3.13.")
	assert.Contains(t, offer.Say, "- Flags a money transfer or a purchase sent over a watched rail")
	assert.NotContains(t, offer.Say, "{")
	assert.Equal(t, newest.ID, offer.RePin.Pack)
	assert.Equal(t, newest.DefinitionDigest, offer.RePin.DefinitionDigest)
	assert.Equal(t, "the person's yes", offer.RePin.Needs)
	assert.Equal(t, before, pin, "an offer moves no pin")

	// Keeping: no step, and the same version is not offered again, to either side.
	for _, role := range []string{dealRoleBuyer, dealRoleSeller} {
		again, err := pendingRulesOffer(w, dir, pin, role)
		require.NoError(t, err)
		assert.Nil(t, again, role)
	}

	// Taking: the person's re-pin, after which there is nothing to offer.
	taken, err := pendingRulesOffer(w, t.TempDir(), buyerPin(t, newest.ID), dealRoleBuyer)
	require.NoError(t, err)
	assert.Nil(t, taken)
}

// Each side is offered its own rules; a role with its own pin is read there,
// and a pin of several digests by the newest of them.
func TestARuleOfferFollowsTheSidesPin(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	pin := buyerPin(t, "asg/everyday/0.3.12", "asg/everyday/0.3.13")
	pin.Roles = map[string]cli.ProfileRulesRole{dealRoleSeller: {Pack: "asg/seller/0.1.3", DefinitionDigest: embedded(t, "asg/seller/0.1.3").DefinitionDigest}}
	dir := t.TempDir()
	buyer, err := pendingRulesOffer(w, dir, pin, dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, buyer)
	assert.Equal(t, "0.3.13", buyer.From)
	seller, err := pendingRulesOffer(w, dir, pin, dealRoleSeller)
	require.NoError(t, err)
	require.NotNil(t, seller)
	assert.Equal(t, "0.1.3", seller.From)
	assert.Contains(t, seller.Say, "your selling rules")
}

func TestAStillNewerRuleVersionIsOfferedAgain(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	dir := t.TempDir()
	require.NoError(t, writeRulesOffers(dir, map[string]rulesOffered{"asg/everyday": {Offered: "asg/everyday/0.3.13"}}))
	offer, err := pendingRulesOffer(w, dir, buyerPin(t, "asg/everyday/0.3.13"), dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, offer)
}

func TestNoRuleOfferForRulesThatAreNotOurs(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	for name, pin := range map[string]cli.ProfileRulesChecker{
		"the person's own digest": {DefinitionDigest: strings.Repeat("b", 64)},
		"no digest":               {},
	} {
		offer, err := pendingRulesOffer(w, t.TempDir(), pin, dealRoleBuyer)
		require.NoError(t, err, name)
		assert.Nil(t, offer, name)
	}
}

func TestTheOffersLocalStateNeverStopsACheck(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	dir := t.TempDir()
	p := cli.Profile{RulesChecker: buyerPin(t, "asg/everyday/0.3.13")}
	p.Connection.Database = filepath.Join(dir, "deal.db")

	require.NoError(t, os.WriteFile(filepath.Join(dir, rulesOfferFile), []byte("null"), 0o600))
	offer := offeredRules(w, p, dealRoleBuyer)
	require.NotNil(t, offer)
	assert.NotEmpty(t, offer.Say)

	require.NoError(t, os.WriteFile(filepath.Join(dir, rulesOfferFile), []byte("{"), 0o600))
	offer = offeredRules(w, p, dealRoleBuyer)
	require.NotNil(t, offer)
	assert.NotEmpty(t, offer.Unavailable)
	assert.Empty(t, offer.Say)
}

func TestARenamedRuleDecidesTheSame(t *testing.T) {
	removed := func(s string) string { return "gone: " + s }
	old, next := embedded(t, "asg/everyday/0.3.12"), embedded(t, "asg/everyday/0.4.0")
	got := rulesThatDiffer(old, next, removed)
	require.NotEmpty(t, got)
	for _, line := range got {
		assert.NotContains(t, line, "gone: ")
	}
	renamed := old
	renamed.Rules = append([]pack.Rule(nil), old.Rules...)
	renamed.Rules[0].ID += "-renamed"
	// One rule gone is said as gone.
	fewer := old
	fewer.Rules = old.Rules[1:]
	assert.Equal(t, []string{"gone: " + offerSentence(old.Rules[0])}, rulesThatDiffer(old, fewer, removed))
	assert.Empty(t, rulesThatDiffer(old, renamed, removed))
}

// The setup page's older pin names its pack in the command, with no digest.
func TestAnOlderPinThatNamesItsPackIsOfferedToo(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	pin := cli.ProfileRulesChecker{Command: []string{"/x/plugin", "check", "--pack", "asg/everyday/0.3.8"}}
	offer, err := pendingRulesOffer(w, t.TempDir(), pin, dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, offer)
	assert.Equal(t, "0.3.8", offer.From)
}

func TestAVersionThatOnlyRewordsItsRulesIsNotOffered(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	pin := cli.ProfileRulesChecker{DefinitionDigest: embedded(t, "asg/seller/0.1.5").DefinitionDigest}
	offer, err := pendingRulesOffer(w, t.TempDir(), pin, dealRoleSeller)
	require.NoError(t, err)
	assert.Nil(t, offer)
}

func TestEveryFormOfThePackFlagIsRead(t *testing.T) {
	for _, command := range [][]string{
		{"c", "--pack", "asg/everyday/0.3.8"}, {"c", "-pack", "asg/everyday/0.3.8"},
		{"c", "--pack=asg/everyday/0.3.8"}, {"c", "-pack=asg/everyday/0.3.8"},
	} {
		assert.Equal(t, "asg/everyday/0.3.8", packFlag(command), "%v", command)
	}
	assert.Empty(t, packFlag([]string{"c", "pack", "x", "--packs", "y", "--pack"}))
}

// A check added by a seller.* wicket is one of the rules that decide differently.
func TestARuleCheckedByASellerWicketIsListed(t *testing.T) {
	old, next := embedded(t, "asg/seller/0.1.4"), embedded(t, "asg/seller/0.1.6")
	got := strings.Join(rulesThatDiffer(old, next, func(s string) string { return "gone: " + s }), "\n")
	for _, r := range next.Rules {
		if ruleNumber(r.ID) == "s07" {
			assert.Contains(t, got, offerSentence(r))
		}
	}
}

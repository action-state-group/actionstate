package deal

import (
	"os"
	"path/filepath"
	"slices"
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
	newest := embedded(t, "asg/everyday/0.4.1")
	dir, pin := t.TempDir(), buyerPin(t, "asg/everyday/0.3.13")
	before := pin

	offer, err := pendingRulesOffer(w, dir, pin, dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, offer)
	assert.Equal(t, "0.3.13", offer.From)
	assert.Equal(t, "0.4.1", offer.To)
	assert.Equal(t, "A newer version of your shopping rules is out: 0.4.1. You're using 0.3.13.\n"+
		"9 rules would change. With 0.4.1:\n"+
		"- My spending limits would be higher: I'd ask above $200 for one purchase (today: $25) and above $500 over seven days (today: $100). Other rules can still make me ask below that. Limits you set yourself stay.\n"+
		"- I no longer ask about a possible double payment when the last one like it was recorded as repeating weekly or monthly, and the next comes no more than 3 days early.\n"+
		"- I always ask when an offer lists the same payment amount more than once.\n"+
		"Ask me for the full list.\n"+
		"Do you want to use 0.4.1? Until you say yes, I keep using 0.3.13. I won't ask about 0.4.1 again.", offer.Say)
	assert.Len(t, offer.FullList, 9)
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
// and a pin of several digests as the checker reads it: its own default,
// else the first embedded pack they allow.
func TestARuleOfferFollowsTheSidesPin(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	pin := buyerPin(t, "asg/everyday/0.3.12", "asg/everyday/0.3.13")
	pin.Roles = map[string]cli.ProfileRulesRole{dealRoleSeller: {Pack: "asg/seller/0.1.3", DefinitionDigest: embedded(t, "asg/seller/0.1.3").DefinitionDigest}}
	dir := t.TempDir()
	buyer, err := pendingRulesOffer(w, dir, pin, dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, buyer)
	assert.Equal(t, "0.3.12", buyer.From)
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

// Someone who skips a version gets the lines of each since theirs: what asks
// less first and never dropped, then others up to three.
func TestTheMainLinesOfASkippedVersion(t *testing.T) {
	assert.Equal(t, []string{
		"say.rules_offer.everyday_041.limits", "say.rules_offer.everyday_040.repeating_bill",
		"say.rules_offer.everyday_041.listed_twice",
	}, mainLines(offerLines, "asg/everyday", "0.3.13", "0.4.1"))
	four := map[string][]offerLine{"asg/x/2": {{"a", true}, {"b", true}, {"c", true}, {"d", true}, {"e", false}}}
	assert.Equal(t, []string{"a", "b", "c", "d"}, mainLines(four, "asg/x", "1", "2"))
	assert.Len(t, mainLines(offerLines, "asg/seller", "0.1.3", "0.1.6"), 5)
	assert.Empty(t, mainLines(offerLines, "asg/seller", "0.1.5", "0.1.6"))
}

// loosened names what next asks about less than old, as far as the packs say
// it: a higher amount limit, a rule gone, a rule that no longer asks.
func loosened(t *testing.T, old, next pack.Pack) (out []string) {
	t.Helper()
	limits := func(p pack.Pack) map[string]int64 {
		got := map[string]int64{}
		w, ok := p.Wicket("caps")
		if !ok {
			return got
		}
		var c struct {
			Window    map[string]int64 `yaml:"caps_minor"`
			PerAction map[string]int64 `yaml:"per_action_minor"`
		}
		require.NoError(t, w.Config.Decode(&c))
		for k, v := range c.Window {
			got["window "+k] = v
		}
		for k, v := range c.PerAction {
			got["per action "+k] = v
		}
		return got
	}
	was := limits(old)
	for k, v := range limits(next) {
		if before, ok := was[k]; ok && v > before {
			out = append(out, "limit "+k)
		}
	}
	now := map[string]pack.Rule{}
	for _, r := range next.Rules {
		now[ruleNumber(r.ID)] = r
	}
	for _, r := range old.Rules {
		n, ok := now[ruleNumber(r.ID)]
		if !ok {
			out = append(out, "rule gone "+r.ID)
		} else if r.DefaultDisposition == "ASK" && n.DefaultDisposition == "DO" {
			out = append(out, "no longer asks "+r.ID)
		}
	}
	return out
}

// Every version after the ones checked by hand that decides differently has
// its lines, and one whose pack asks less has a line that says so.
func TestAVersionThatAsksLessSaysSo(t *testing.T) {
	for family, since := range checkedSince {
		var all []pack.Pack
		for _, e := range pack.Embedded() {
			p, err := e.Load()
			require.NoError(t, err)
			if f, _ := packName(p.ID); f == family {
				all = append(all, p)
			}
		}
		slices.SortFunc(all, func(a, b pack.Pack) int {
			_, av := packName(a.ID)
			_, bv := packName(b.ID)
			if newerVersion(bv, av) {
				return -1
			}
			return 1
		})
		for i, p := range all {
			if _, v := packName(p.ID); !newerVersion(v, since) {
				continue
			}
			less := loosened(t, all[i-1], p)
			if len(less) == 0 && len(rulesThatDiffer(all[i-1], p, func(s string) string { return s })) == 0 {
				continue
			}
			assert.NotEmpty(t, offerLines[p.ID], "%s has no lines for the offer", p.ID)
			if len(less) > 0 {
				assert.True(t, slices.ContainsFunc(offerLines[p.ID], func(l offerLine) bool { return l.AsksLess }),
					"%s asks less (%v) and no line says so", p.ID, less)
			}
		}
	}
	// The check sees a raised limit and a removed rule.
	old := embedded(t, "asg/everyday/0.4.0")
	fewer := old
	fewer.Rules = old.Rules[1:]
	assert.NotEmpty(t, loosened(t, old, fewer))
}

// A pin older than the steps read by hand is told so; a seller sees all five
// lines of 0.1.5.
func TestAnOlderPinIsToldOtherRulesMayAskLess(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	older := w.Line("say.rules_offer.older", nil)
	for id, want := range map[string]bool{
		"asg/seller/0.1.3": true, "asg/seller/0.1.4": false,
		"asg/everyday/0.3.12": true, "asg/everyday/0.3.13": false,
	} {
		role := dealRoleBuyer
		if strings.HasPrefix(id, "asg/seller/") {
			role = dealRoleSeller
		}
		pin := cli.ProfileRulesChecker{DefinitionDigest: embedded(t, id).DefinitionDigest}
		offer, err := pendingRulesOffer(w, t.TempDir(), pin, role)
		require.NoError(t, err)
		require.NotNil(t, offer, id)
		assert.Equal(t, want, strings.Contains(offer.Say, older), id)
		if role == dealRoleSeller {
			for _, l := range offerLines["asg/seller/0.1.5"] {
				assert.Contains(t, offer.Say, "- "+w.Line(l.Key, nil), id)
			}
		}
	}
}

// The rules let a seller's agent give the accepted buyer an address; it still
// asks before it tells someone something new about the user (#4293).
func TestAHomeAddressIsStillAskedAboutBeforeItIsFirstTold(t *testing.T) {
	dealFixture(t)
	id := openTyped(t, sellerTyped)
	_, err := acceptOffer(t, id, makeOffer(t, id, "190000"))
	require.NoError(t, err)
	// Accepted, and no yes of the user's names the address yet: it is held.
	held := heldNote(t, id, `{"channel":"app_chat","fields":[{"class":"home_address","value":"Example Street 1"}]}`)
	assert.Equal(t, []any{"home_address"}, held["held"])
}

// Where the person has an approver key, the agent only shows the commands;
// elsewhere their yes is enough (actionstate#4234).
func TestWhoSetsTheNewPin(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	for _, c := range []struct {
		keys  []string
		needs string
	}{
		{nil, "the person's yes"},
		{[]string{"PERSON_PUBLIC_KEY"}, "the person runs it on their own machine"},
	} {
		pin := buyerPin(t, "asg/everyday/0.3.13")
		pin.ApproverKeys = c.keys
		offer, err := pendingRulesOffer(w, t.TempDir(), pin, dealRoleBuyer)
		require.NoError(t, err)
		require.NotNil(t, offer)
		assert.Equal(t, c.needs, offer.RePin.Needs)
	}
}

// A session checks with the adapter's inner pin, which holds no key: the
// approver keys are the profile's own pin's.
func TestASessionsOfferKnowsThePinsApproverKey(t *testing.T) {
	p := cli.Profile{RulesChecker: cli.ProfileRulesChecker{
		Protocol:     cli.CheckProtocol,
		Command:      []string{"/opt/capsulectl-deal", checkAdapterName, "--inner-pin", "/nonexistent", "--inner-pin-sha256", strings.Repeat("0", 64)},
		ApproverKeys: []string{"PERSON_PUBLIC_KEY"},
	}}
	s := &dealSession{p: p}
	s.contract = adoptContractPin(&s.p)
	require.NotNil(t, s.contract)
	require.Empty(t, s.p.RulesChecker.ApproverKeys)
	assert.Equal(t, rePinByThePerson, rePinNeeds(s.offerProfile().RulesChecker))
}

// After the person takes a version, the next check says so, once
// (actionstate#4361).
func TestTheChangedRulesVersionIsSaidOnce(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	dir := t.TempDir()
	say := func(id string) *rulesNow {
		now, err := changedRules(w, dir, rolePin(t, dealRoleBuyer, id), dealRoleBuyer)
		require.NoError(t, err)
		return now
	}
	assert.Nil(t, say("asg/everyday/0.3.13"), "the first check only notes the version")
	// The offer keeps what the check noted.
	offer, err := pendingRulesOffer(w, dir, buyerPin(t, "asg/everyday/0.3.13"), dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, offer)
	assert.Nil(t, say("asg/everyday/0.3.13"))
	now := say("asg/everyday/0.4.0")
	require.NotNil(t, now)
	assert.Equal(t, "Your shopping rules are now 0.4.0 (before: 0.3.13).", now.Say)
	assert.Nil(t, say("asg/everyday/0.4.0"))
}

// Each side notes its own version, and a pack the role names is the one
// pinned, whatever other digests it allows.
func TestEachSideNotesItsOwnPinnedVersion(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	dir := t.TempDir()
	for range 2 {
		for role, id := range map[string]string{dealRoleBuyer: "asg/everyday/0.3.13", dealRoleSeller: "asg/everyday/0.4.0"} {
			now, err := changedRules(w, dir, rolePin(t, role, id), role)
			require.NoError(t, err)
			assert.Nil(t, now, role)
		}
	}
	named := buyerPin(t, "asg/everyday/0.3.13", "asg/everyday/0.4.0")
	named.Roles = map[string]cli.ProfileRulesRole{dealRoleBuyer: {
		Pack: "asg/everyday/0.4.0", DefinitionDigests: named.DefinitionDigests,
	}}
	now, err := changedRules(w, dir, named, dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, now)
	assert.Equal(t, "0.4.0", now.To)
}

// A pin whose named pack its digests do not allow is refused by the check, so
// nothing is said of it; corrected, the change is said then.
func TestARefusedPinSaysNothing(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	dir := t.TempDir()
	_, err := changedRules(w, dir, rolePin(t, dealRoleBuyer, "asg/everyday/0.3.13"), dealRoleBuyer)
	require.NoError(t, err)
	wrong := buyerPin(t, "asg/everyday/0.3.13")
	wrong.Roles = map[string]cli.ProfileRulesRole{dealRoleBuyer: {
		Pack: "asg/everyday/0.4.0", DefinitionDigest: wrong.DefinitionDigest,
	}}
	now, err := changedRules(w, dir, wrong, dealRoleBuyer)
	require.NoError(t, err)
	assert.Nil(t, now)
	now, err = changedRules(w, dir, rolePin(t, dealRoleBuyer, "asg/everyday/0.4.0"), dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, now)
	assert.Equal(t, "0.3.13", now.From)
}

// rolePin pins one version for a side the way setup.md does, under roles.
func rolePin(t *testing.T, role, id string) cli.ProfileRulesChecker {
	t.Helper()
	p := buyerPin(t, id)
	p.Roles = map[string]cli.ProfileRulesRole{role: {Pack: id, DefinitionDigest: p.DefinitionDigest}}
	return p
}

// With no roles and no --pack the checker is sent no pin: a digest of another
// version is a refused check, not a change to say.
func TestAPinTheCheckerNeverHearsSaysNothing(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	dir := t.TempDir()
	for _, id := range []string{"asg/everyday/0.4.0", "asg/everyday/0.3.13"} {
		now, err := changedRules(w, dir, buyerPin(t, id), dealRoleBuyer)
		require.NoError(t, err)
		assert.Nil(t, now, id)
	}
}

package deal

// A newer version of the rules a person pinned is offered once and never taken
// without their answer (actionstate#4234). The pin is the rules checker the
// session checks with (a check plugin's inner pin, or the profile's own); the
// newer version is the newest this program embeds.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// rulesOfferFile holds, beside the profile's store, what was offered of each
// rules family: local state, never a record.
const rulesOfferFile = "rules-offer.json"

type rulesOffered struct {
	Offered string `json:"offered,omitempty"`
	SaidAt  string `json:"said_at,omitempty"`
	// Pinned is the version each side's last check saw pinned (actionstate#4361).
	Pinned map[string]string `json:"pinned,omitempty"`
}

// rulesOffer is the offer as `deal check` prints it, for the agent to say.
// Taking it is the existing re-pin step and needs the person's yes; keeping the
// old rules needs no step, since a version is offered once.
type rulesOffer struct {
	Role string `json:"role,omitempty"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	Say  string `json:"say,omitempty"`
	// FullList is every rule that decides differently, to say if asked.
	FullList []string `json:"full_list,omitempty"`
	RePin    *struct {
		Pack             string `json:"pack"`
		DefinitionDigest string `json:"definition_digest"`
		Needs            string `json:"needs"`
	} `json:"re_pin,omitempty"`
	// Unavailable says why no offer could be worked out.
	Unavailable string `json:"unavailable,omitempty"`
}

// packName splits "asg/everyday/0.4.0" into "asg/everyday" and "0.4.0".
func packName(id string) (family, version string) {
	i := strings.LastIndex(id, "/")
	if i < 0 {
		return id, ""
	}
	return id[:i], id[i+1:]
}

// familyOfRole is the rules family each side's own pack belongs to.
var familyOfRole = map[string]string{dealRoleBuyer: "asg/everyday", dealRoleSeller: "asg/seller"}

// pinnedAndNewest returns the embedded pack this side is checked against and
// the newest of its family. found is false when the pin selects no embedded
// pack: the person's own rules are never offered another.
func pinnedAndNewest(rules cli.ProfileRulesChecker, role string) (pinned, newest pack.Pack, found bool, err error) {
	var all []pack.Pack
	for _, e := range pack.Embedded() {
		p, err := e.Load()
		if err != nil {
			return pinned, newest, false, err
		}
		all = append(all, p)
	}
	pinned, found, err = checkedPack(all, rules, role)
	if err != nil || !found {
		return pinned, newest, false, err
	}
	family, _ := packName(pinned.ID)
	newest = pinned
	for _, p := range all {
		f, v := packName(p.ID)
		if _, have := packName(newest.ID); f == family && newerVersion(v, have) {
			newest = p
		}
	}
	return pinned, newest, true, nil
}

// checkedPack is the pack the checker selects for this side, as it selects it
// (engine/go/guard/external packFor): the command's --pack, else the role's
// named pack, else the side's own default among the pinned digests, else the
// first embedded pack the digests allow. A pack whose digest is not pinned is
// refused by the check, so it is not found.
func checkedPack(all []pack.Pack, rules cli.ProfileRulesChecker, role string) (pack.Pack, bool, error) {
	digests := rules.ForRole(role).PinnedDigests()
	allowed := func(p pack.Pack) bool {
		return len(digests) == 0 || slices.Contains(digests, p.DefinitionDigest)
	}
	named := packFlag(rules.Command)
	if named == "" {
		named = rules.Roles[role].Pack
	}
	if named == "" {
		if len(digests) == 0 {
			return pack.Pack{}, false, nil
		}
		own, err := defaultPack(role)
		if err != nil {
			return pack.Pack{}, false, err
		}
		if allowed(own) {
			return own, true, nil
		}
	}
	for _, p := range all {
		if (named == "" || p.ID == named) && allowed(p) {
			return p, true, nil
		}
	}
	return pack.Pack{}, false, nil
}

// ruleDecision is what decides a rule's answer: two rules with the same value
// decide alike. Its wording is no part of it.
func ruleDecision(p pack.Pack, r pack.Rule) string {
	var cited string
	if w, ok := p.Wicket(r.Check); ok {
		cited = w.ID + " " + w.Digest
	}
	raw, _ := json.Marshal([]any{r.Check, r.Selector, r.DefaultDisposition, r.MissingFact, r.ForwardVerdict, cited})
	return string(raw)
}

// offerSentence is a rule's line in the full list, the one place that text
// comes from: the pack's own statement, whole, since what changed may be past
// its first sentence.
func offerSentence(r pack.Rule) string {
	return strings.Join(strings.Fields(r.Statement), " ")
}

// ruleNumber is the part of a rule id that stays when the rule is renamed:
// "r27" of "r27-no-repeated-payment".
func ruleNumber(id string) string {
	n, _, _ := strings.Cut(id, "-")
	return n
}

// rulesThatDiffer is one sentence for each rule that decides differently
// under next than under old: the newer pack's own words, and the older ones
// for a rule that is gone. A rule that only changed its name decides the same.
func rulesThatDiffer(old, next pack.Pack, removed func(string) string) []string {
	was, is := map[string]string{}, map[string]bool{}
	for _, r := range old.Rules {
		was[ruleNumber(r.ID)] = ruleDecision(old, r)
	}
	var out []string
	for _, r := range next.Rules {
		n := ruleNumber(r.ID)
		is[n] = true
		if d, had := was[n]; !had || d != ruleDecision(next, r) {
			out = append(out, offerSentence(r))
		}
	}
	for _, r := range old.Rules {
		if !is[ruleNumber(r.ID)] {
			out = append(out, removed(offerSentence(r)))
		}
	}
	return out
}

func readRulesOffers(dir string) (map[string]rulesOffered, error) {
	offers := map[string]rulesOffered{}
	raw, err := os.ReadFile(filepath.Join(dir, rulesOfferFile))
	if errors.Is(err, fs.ErrNotExist) {
		return offers, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &offers); err != nil {
		return nil, err
	}
	// A file holding null leaves no map to write into.
	if offers == nil {
		offers = map[string]rulesOffered{}
	}
	return offers, nil
}

func writeRulesOffers(dir string, offers map[string]rulesOffered) error {
	raw, err := json.MarshalIndent(offers, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(dir, rulesOfferFile), append(raw, '\n'))
}

// replaceFile writes a file whole: a reader sees the old bytes or the new.
func replaceFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func rulesKindWords(w cli.Wording, role string) string {
	if role == dealRoleSeller {
		return w.Line("say.rules_offer.selling", nil)
	}
	return w.Line("say.rules_offer.shopping", nil)
}

// packFlag is the pack a checker command names, in any form the Go flag
// parser reads: -pack or --pack, then the id or "=id". The last one counts.
func packFlag(command []string) (id string) {
	for i, arg := range command {
		flag, value, inline := strings.Cut(strings.TrimPrefix(arg, "-"), "=")
		if !strings.HasPrefix(arg, "-") || flag != "-pack" && flag != "pack" {
			continue
		}
		if inline {
			id = value
		} else if i+1 < len(command) {
			id = command[i+1]
		}
	}
	return id
}

// offerLine is one plain sentence about what a version changes. AsksLess is a
// change after which the person is asked about less: it is always said.
type offerLine struct {
	Key      string
	AsksLess bool
}

// offerLines holds, for each version that has them, its sentences in the
// wording pack. A version that asks less must have one (rules_offer_test.go).
var offerLines = map[string][]offerLine{
	"asg/everyday/0.4.0": {
		{"say.rules_offer.everyday_040.repeating_bill", true},
		{"say.rules_offer.everyday_040.gift_card", false},
		{"say.rules_offer.everyday_040.subscription", false},
	},
	// All five are always said, in this order; the fourth also lets cash handed
	// over in person through.
	"asg/seller/0.1.5": {
		{"say.rules_offer.seller_015.contact", true},
		{"say.rules_offer.seller_015.pickup_area", true},
		{"say.rules_offer.seller_015.own_claim", true},
		{"say.rules_offer.seller_015.payment", true},
		{"say.rules_offer.seller_015.no_longer_asks", true},
	},
	// The pack reaches this program with the deal side of actionstate#4005.
	"asg/everyday/0.4.1": {
		{"say.rules_offer.everyday_041.limits", true},
		{"say.rules_offer.everyday_041.listed_twice", false},
	},
}

// checkedSince is the version from which every step's changes were read for
// what asks less. An offer to an older pin says so.
var checkedSince = map[string]string{"asg/everyday": "0.3.13", "asg/seller": "0.1.4"}

// mainLineCount is how many sentences an offer says; one that asks less is said
// past it.
const mainLineCount = 3

// mainLines picks the sentences of every version after from up to to: all
// that ask less, then others, newest version first.
func mainLines(lines map[string][]offerLine, family, from, to string) []string {
	var versions []string
	for id := range lines {
		f, v := packName(id)
		if f == family && newerVersion(v, from) && !newerVersion(v, to) {
			versions = append(versions, v)
		}
	}
	slices.SortFunc(versions, func(a, b string) int {
		if newerVersion(a, b) {
			return -1
		}
		return 1
	})
	var less, more []string
	for _, v := range versions {
		for _, l := range lines[family+"/"+v] {
			if l.AsksLess {
				less = append(less, l.Key)
			} else {
				more = append(more, l.Key)
			}
		}
	}
	return append(less, more[:min(len(more), max(0, mainLineCount-len(less)))]...)
}

// pendingRulesOffer is the offer to say now for this side, or nil: the pinned
// pack is the newest or not one of ours, or this version was already offered.
// It marks the offer as said.
func pendingRulesOffer(w cli.Wording, dir string, rules cli.ProfileRulesChecker, role string) (*rulesOffer, error) {
	old, next, found, err := pinnedAndNewest(rules, role)
	if err != nil || !found || next.ID == old.ID {
		return nil, err
	}
	offers, err := readRulesOffers(dir)
	if err != nil {
		return nil, err
	}
	family, to := packName(next.ID)
	if prior, ok := offers[family]; ok && prior.Offered != "" {
		if _, offered := packName(prior.Offered); !newerVersion(to, offered) {
			return nil, nil
		}
	}
	changed := rulesThatDiffer(old, next, func(s string) string { return w.Line("say.rules_offer.removed", cli.V{"sentence": s}) })
	// A version that only rewords its rules decides nothing differently.
	if len(changed) == 0 {
		return nil, nil
	}
	_, from := packName(old.ID)
	vals := cli.V{"new": to, "old": from, "kind": familyWords(w, family, role)}
	lines := []string{w.Line("say.rules_offer.intro", vals)}
	count := "say.rules_offer.count"
	if len(changed) == 1 {
		count = "say.rules_offer.count_one"
	}
	lines = append(lines, w.Line(count, cli.V{"n": strconv.Itoa(len(changed))}))
	if main := mainLines(offerLines, family, from, to); len(main) > 0 {
		lines[len(lines)-1] += " " + w.Line("say.rules_offer.main", vals)
		for _, key := range main {
			lines = append(lines, "- "+w.Line(key, nil))
		}
	}
	last := "say.rules_offer.full"
	if newerVersion(checkedSince[family], from) {
		last = "say.rules_offer.older"
	}
	lines = append(lines, w.Line(last, nil))
	lines = append(lines, w.Line("say.rules_offer.ask", vals))
	offers[family] = rulesOffered{Pinned: offers[family].Pinned, Offered: next.ID, SaidAt: cli.Clock().UTC().Format(time.RFC3339)}
	if err = writeRulesOffers(dir, offers); err != nil {
		return nil, err
	}
	offer := &rulesOffer{Role: role, From: from, To: to, Say: strings.Join(lines, "\n"), FullList: changed}
	offer.RePin = &struct {
		Pack             string `json:"pack"`
		DefinitionDigest string `json:"definition_digest"`
		Needs            string `json:"needs"`
	}{next.ID, next.DefinitionDigest, rePinNeeds(rules)}
	return offer, nil
}

// rulesNow is what `deal check` prints once after the pinned version of a
// rules family changed, for the agent to say (actionstate#4361).
type rulesNow struct {
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	Say  string `json:"say,omitempty"`
	// Unavailable says why it cannot be told whether the version changed.
	Unavailable string `json:"unavailable,omitempty"`
}

// changedRules notes the version pinned for this side and, when it is not the
// one the last check saw, says so. The first check of a family only notes it.
func changedRules(w cli.Wording, dir string, rules cli.ProfileRulesChecker, role string) (*rulesNow, error) {
	pinned, _, found, err := pinnedAndNewest(rules, role)
	if err != nil || !found || !checkerHears(rules, pinned, role) {
		return nil, err
	}
	offers, err := readRulesOffers(dir)
	if err != nil {
		return nil, err
	}
	family, to := packName(pinned.ID)
	prior := offers[family]
	was := prior.Pinned[role]
	if was == pinned.ID {
		return nil, nil
	}
	_, from := packName(was)
	seen := was != ""
	if prior.Pinned == nil {
		prior.Pinned = map[string]string{}
	}
	prior.Pinned[role] = pinned.ID
	offers[family] = prior
	if err = writeRulesOffers(dir, offers); err != nil || !seen {
		return nil, err
	}
	say := w.Line("say.rules_offer.now", cli.V{"new": to, "old": from, "kind": familyWords(w, family, role)})
	return &rulesNow{From: from, To: to, Say: say}, nil
}

// checkerHears reports whether the check really runs pinned. With no roles and
// no --pack the checker is sent no pin and runs the side's default, so another
// pinned digest is a check it refuses, not a version in use.
func checkerHears(rules cli.ProfileRulesChecker, pinned pack.Pack, role string) bool {
	if len(rules.Roles) > 0 || packFlag(rules.Command) != "" {
		return true
	}
	own, err := defaultPack(role)
	return err == nil && own.ID == pinned.ID
}

// defaultPack is the pack the checker runs for a side it is sent no pin for.
func defaultPack(role string) (pack.Pack, error) {
	if role == dealRoleSeller {
		return pack.LoadSeller015()
	}
	return pack.LoadEveryday040()
}

// familyWords names the rules of a family, by the side they belong to.
func familyWords(w cli.Wording, family, role string) string {
	for side, f := range familyOfRole {
		if f == family {
			return rulesKindWords(w, side)
		}
	}
	return rulesKindWords(w, role)
}

// rePinNeeds says what taking an offer takes. Where the person has an approver
// key, the pin that holds it is theirs to set on their own machine, never the
// agent's (noApproverStop, unpayablePinStop).
func rePinNeeds(rules cli.ProfileRulesChecker) string {
	if len(rules.ApproverKeys) > 0 {
		return rePinByThePerson
	}
	return "the person's yes"
}

const rePinByThePerson = "the person runs it on their own machine"

// offerProfile is the session's profile with the approver keys of its pin:
// adoptContractPin leaves the inner checker, which holds none, in s.p.
func (s *dealSession) offerProfile() cli.Profile {
	p := s.p
	if s.contract != nil {
		p.RulesChecker.ApproverKeys = s.contract.pin.ApproverKeys
	}
	return p
}

// saidRulesChange is changedRules for a session: it never stops the check,
// and state that cannot be read or written is said.
func saidRulesChange(w cli.Wording, p cli.Profile, role string) *rulesNow {
	now, err := changedRules(w, filepath.Dir(p.Connection.Database), p.RulesChecker, role)
	if err != nil {
		return &rulesNow{Unavailable: cli.SafeError(err)}
	}
	return now
}

// offeredRules is pendingRulesOffer for a session: an offer that cannot be
// worked out says so and never stops the check.
func offeredRules(w cli.Wording, p cli.Profile, role string) *rulesOffer {
	offer, err := pendingRulesOffer(w, filepath.Dir(p.Connection.Database), p.RulesChecker, role)
	if err != nil {
		return &rulesOffer{Unavailable: cli.SafeError(err)}
	}
	return offer
}

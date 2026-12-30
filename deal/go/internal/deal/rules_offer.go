package deal

// A newer version of the rules a person pinned is offered once and never taken
// without their answer (actionstate#4234). The pin is the adapter's inner pin
// file (check_plugin.go); the newer version is the newest this program embeds.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// rulesOfferFile holds, beside the inner pin, what was offered and answered
// for each role: local state, never a record.
const rulesOfferFile = "rules-offer.json"

type rulesOffered struct {
	Offered string `json:"offered"`
	SaidAt  string `json:"said_at"`
}

// rulesOffer is the offer as `deal check` prints it, for the agent to say.
// Taking it is the existing re-pin step and needs the person's yes; keeping the
// old rules needs no step, since a version is offered once.
type rulesOffer struct {
	Role  string `json:"role,omitempty"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Say   string `json:"say,omitempty"`
	RePin *struct {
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

// embeddedRules returns the embedded pack of this id and the newest of its
// family. found is false for a pack this program does not embed.
func embeddedRules(id string) (pinned, newest pack.Pack, found bool, err error) {
	family, _ := packName(id)
	newestVersion := ""
	for _, e := range pack.Embedded() {
		p, err := e.Load()
		if err != nil {
			return pinned, newest, false, err
		}
		f, v := packName(p.ID)
		if f != family {
			continue
		}
		if p.ID == id {
			pinned, found = p, true
		}
		if newestVersion == "" || newerVersion(v, newestVersion) {
			newest, newestVersion = p, v
		}
	}
	return pinned, newest, found, nil
}

// ruleDecision is what decides a rule's answer: two rules with the same value
// decide alike.
func ruleDecision(p pack.Pack, r pack.Rule) string {
	var cited []string
	for _, w := range p.Wickets {
		if id, _, _ := strings.Cut(w.ID, "/"); id == r.Check {
			cited = append(cited, w.ID, w.Digest)
		}
	}
	raw, _ := json.Marshal([]any{r.Statement, r.Check, r.Selector, r.DefaultDisposition, r.MissingFact, r.ForwardVerdict, cited})
	return string(raw)
}

// offerSentence is a rule's line in the offer's list, the one place that text
// comes from: the first sentence of the pack's own statement.
func offerSentence(r pack.Rule) string {
	s := strings.Join(strings.Fields(r.Statement), " ")
	if i := strings.Index(s, ". "); i >= 0 {
		return s[:i+1]
	}
	return s
}

// rulesThatDiffer is one sentence for each rule that decides differently
// under next than under old: the newer pack's own words, and the older ones
// for a rule that is gone.
func rulesThatDiffer(old, next pack.Pack, removed func(string) string) []string {
	was := map[string]string{}
	for _, r := range old.Rules {
		was[r.ID] = ruleDecision(old, r)
	}
	var out []string
	kept := map[string]bool{}
	for _, r := range next.Rules {
		kept[r.ID] = true
		if d, ok := was[r.ID]; !ok || d != ruleDecision(next, r) {
			out = append(out, offerSentence(r))
		}
	}
	for _, r := range old.Rules {
		if !kept[r.ID] {
			out = append(out, removed(offerSentence(r)))
		}
	}
	return out
}

// pinnedRole is the pack and digest the adapter's inner pin names for a role.
// ok is false for a pin with no such file, or a role that names no pack with
// one digest.
func pinnedRole(command []string, role string) (file, packID, digest string, ok bool, err error) {
	if len(command) < 2 || command[1] != checkAdapterName {
		return "", "", "", false, nil
	}
	if file, _, err = adapterArgs(command); err != nil {
		return "", "", "", false, err
	}
	inner, err := adapterInnerPin(command)
	if err != nil {
		return "", "", "", false, err
	}
	r := inner.Roles[role]
	return file, r.Pack, r.DefinitionDigest, r.Pack != "" && r.DefinitionDigest != "", nil
}

func readRulesOffers(pinFile string) (map[string]rulesOffered, error) {
	offers := map[string]rulesOffered{}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(pinFile), rulesOfferFile))
	if errors.Is(err, fs.ErrNotExist) {
		return offers, nil
	}
	if err != nil {
		return nil, err
	}
	return offers, json.Unmarshal(raw, &offers)
}

func writeRulesOffers(pinFile string, offers map[string]rulesOffered) error {
	raw, err := json.MarshalIndent(offers, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(filepath.Dir(pinFile), rulesOfferFile), append(raw, '\n'))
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

// pendingRulesOffer is the offer to say now for this side, or nil: the pinned
// pack is the newest, or this version was already offered. It marks the offer
// as said.
func pendingRulesOffer(w cli.Wording, command []string, role string) (*rulesOffer, error) {
	file, packID, digest, ok, err := pinnedRole(command, role)
	if err != nil || !ok {
		return nil, err
	}
	old, next, found, err := embeddedRules(packID)
	if err != nil || !found || old.DefinitionDigest != digest || next.ID == old.ID {
		return nil, err
	}
	offers, err := readRulesOffers(file)
	if err != nil {
		return nil, err
	}
	_, to := packName(next.ID)
	if prior, ok := offers[role]; ok {
		if _, offered := packName(prior.Offered); !newerVersion(to, offered) {
			return nil, nil
		}
	}
	_, from := packName(old.ID)
	vals := cli.V{"new": to, "old": from, "kind": rulesKindWords(w, role)}
	lines := []string{w.Line("say.rules_offer.intro", vals)}
	for _, s := range rulesThatDiffer(old, next, func(s string) string { return w.Line("say.rules_offer.removed", cli.V{"sentence": s}) }) {
		lines = append(lines, "- "+s)
	}
	lines = append(lines, w.Line("say.rules_offer.ask", vals))
	offers[role] = rulesOffered{Offered: next.ID, SaidAt: cli.Clock().UTC().Format(time.RFC3339)}
	if err = writeRulesOffers(file, offers); err != nil {
		return nil, err
	}
	offer := &rulesOffer{Role: role, From: from, To: to, Say: strings.Join(lines, "\n")}
	offer.RePin = &struct {
		Pack             string `json:"pack"`
		DefinitionDigest string `json:"definition_digest"`
		Needs            string `json:"needs"`
	}{next.ID, next.DefinitionDigest, "the person's yes"}
	return offer, nil
}

// offeredRules is pendingRulesOffer for a session: an offer that cannot be
// worked out says so and never stops the check.
func offeredRules(w cli.Wording, contract *checkContract, role string) *rulesOffer {
	if contract == nil || contract.innerErr != nil {
		return nil
	}
	offer, err := pendingRulesOffer(w, contract.pin.Command, role)
	if err != nil {
		return &rulesOffer{Unavailable: cli.SafeError(err)}
	}
	return offer
}

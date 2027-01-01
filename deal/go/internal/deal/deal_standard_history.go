package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/action-state-group/actionstate/internal/plugin/standardhistoryhost"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// The History card (standard_history/1, agent-action-capsule's
// spec/standard-history-v0.md, cited as SH) over this profile's shelf
// (evidencebook-deal#85). The library derives the card and maps a deal's sealed
// records to an SH §5.2 entry (standardhistoryhost.DeriveStandardHistory,
// dealprofile.StandardHistoryDeal, x-deal-v0 PROFILE.md §11); this file reads
// the shelf under a cadence tick, keeps the holder's declaration and policy,
// and writes the card's bundle.

// Settings sit beside the deal database: the holder's declaration, and the
// standard-history policy, which is never part of the share policy.
const (
	shSettingsFile = "standard-history.json"
	shPolicyFile   = "standard-history-policy.json"
	// shCutFile holds the full-precision time of the newest tick this profile
	// cut. A tick's stored time is coarsened to the minute, so a declaration
	// made earlier in that minute would read as later than the tick.
	shCutFile = "standard-history-cut.json"
	// shDefaultPolicy is the policy a holder who sets none has: the last 3
	// months (9b frame 4, F4.8: "default 3").
	shDefaultPolicy = `{"months":3}`
	// shLogPrefix names the log a card's Capsule is sealed on: one log per
	// card, as a History's.
	shLogPrefix = "standard-history/"
	shActionID  = "capsulectl-deal-standard-history"
	shExtension = "x-standard-history/v0"
	// shAnchorWitnessExtension carries a cll witness's receipt for the
	// card's anchor checkpoint (shAnchorWitness).
	shAnchorWitnessExtension = "x-standard-history-anchor-witness/v0"
	shSetupNotes             = "This node answers History card requests from any requester you name to `deal respond`, for both cards: one counts your deals, the other is a sample of signed checkpoints with no counts, and neither carries a deal's content. Turn that off with `deal standard-history declare --holder-kind node --no-answer`."
)

// shSettings is the holder's declaration. HolderKind is explicit and set
// once: a profile that never declared one has no card, never a default.
// Answer is the holder's own choice of whether `deal respond` answers the
// card; unset, a node answers (Steven u56) and a person does not.
//
// ChangedAt and PolicyChangedAt are when the declaration and the policy last
// changed (the deal clock). SH §3 reads both at the anchor, so a card is only
// built as of a tick cut after the latest change: an older anchor would carry
// today's policy, not the one then in force.
type shSettings struct {
	HolderKind string `json:"holder_kind"`
	Answer     *bool  `json:"answer,omitempty"`
	// ShareRulesVerdict is the holder's own choice of whether a counterparty
	// copy carries its rules_verdict record (evidencebook-deal#191); unset, a
	// node shares it and a person does not, as the History card is answered.
	ShareRulesVerdict *bool  `json:"share_rules_verdict,omitempty"`
	ChangedAt         string `json:"changed_at,omitempty"`
	PolicyChangedAt   string `json:"policy_changed_at,omitempty"`
}

// changedAfter is whether a declaration or policy change is not before t.
func (s shSettings) changedAfter(t time.Time) bool {
	for _, at := range []string{s.ChangedAt, s.PolicyChangedAt} {
		if c, err := time.Parse(time.RFC3339Nano, at); err == nil && !c.Before(t) {
			return true
		}
	}
	return false
}

// shCut is when a tick was actually cut, on the deal clock.
type shCut struct {
	Tick uint64 `json:"tick"`
	At   string `json:"at"`
	// Unstated are the logs (ids only, never why) of the books this tick kept without a fact because their status could
	// not be built (evidencebook#2597): what the card verb says the card does not state. Local state, never in a card.
	Unstated []string `json:"unstated,omitempty"`
}

// recordSHCutUnstated is recordSHCut with the logs the tick kept without a fact.
func recordSHCutUnstated(p cli.Profile, n uint64, at time.Time, unstated map[string]string) error {
	dir, err := shOwnerDir(p, true)
	if err != nil {
		return err
	}
	logs := make([]string, 0, len(unstated))
	for id := range unstated {
		logs = append(logs, id)
	}
	slices.Sort(logs)
	raw, err := json.Marshal(shCut{Tick: n, At: at.UTC().Format(time.RFC3339Nano), Unstated: logs})
	if err != nil {
		return err
	}
	return putSetting(filepath.Join(dir, shCutFile), raw)
}

// unstatedOf is the logs tick n kept without a fact, when n is the newest tick whose cut was recorded; none otherwise.
func unstatedOf(p cli.Profile, n uint64) []string {
	dir, err := shOwnerDir(p, false)
	if err != nil {
		return nil
	}
	raw, err := readSetting(filepath.Join(dir, shCutFile))
	if err != nil || checkSHOwner(p) != nil {
		return nil
	}
	var c shCut
	if cli.DecodeJSON(raw, &c) != nil || c.Tick != n {
		return nil
	}
	return c.Unstated
}

// cutOf is when tick n was cut: the recorded full-precision time when it is
// n's and lies in the minute the tick's time was coarsened to, otherwise the
// tick's own (minute-coarsened) time, which can only make a
// change look later than the cut, never earlier.
func cutOf(p cli.Profile, n uint64, coarse time.Time) time.Time {
	dir, err := shOwnerDir(p, false)
	if err != nil {
		return coarse
	}
	raw, err := readSetting(filepath.Join(dir, shCutFile))
	if err != nil || checkSHOwner(p) != nil {
		return coarse
	}
	var c shCut
	if cli.DecodeJSON(raw, &c) != nil || c.Tick != n {
		return coarse
	}
	if at, err := time.Parse(time.RFC3339Nano, c.At); err == nil && !at.Before(coarse) && at.Before(coarse.Add(time.Minute)) {
		return at
	}
	return coarse
}

// answers is whether `deal respond` answers a card request.
func (s shSettings) answers() bool {
	if s.Answer != nil {
		return *s.Answer
	}
	return s.HolderKind == "node"
}

// sharesRulesVerdict is whether a counterparty copy carries the holder's
// rules verdict. A profile that never declared a holder kind shares nothing.
func (s shSettings) sharesRulesVerdict() bool {
	if s.ShareRulesVerdict != nil {
		return *s.ShareRulesVerdict
	}
	return s.HolderKind == "node"
}

// errNoHolderKind is the refusal of a card with no declaration.
func errNoHolderKind() error {
	return cli.InputError("no holder kind is declared, so there is no History card. The person says which they are: `deal standard-history declare --holder-kind person|node`.")
}

func shDir(p cli.Profile) (string, error) {
	db, err := filepath.Abs(p.Connection.Database)
	if err != nil {
		return "", err
	}
	return filepath.Dir(db), nil
}

// readSHSettings reads the declaration; ok is false before the first
// `declare`.
func readSHSettings(p cli.Profile) (s shSettings, ok bool, err error) {
	dir, err := shOwnerDir(p, false)
	if err != nil {
		return s, false, err
	}
	raw, err := readSetting(filepath.Join(dir, shSettingsFile))
	// A claim by another database between the check and the read would show
	// that database's settings: check again now the file is read.
	if e := checkSHOwner(p); e != nil {
		return s, false, e
	}
	if errors.Is(err, os.ErrNotExist) {
		return s, false, nil
	}
	if err != nil {
		return s, false, err
	}
	if err = cli.DecodeJSON(raw, &s); err != nil || (s.HolderKind != "person" && s.HolderKind != "node") {
		return shSettings{}, false, cli.InputError("the " + shSettingsFile + " beside the deal store is not a declaration (holder_kind person or node): declare again")
	}
	return s, true, nil
}

// lockSHSettings takes the deal store's writer lock, the one a session
// (`tick`, `respond`, `card`) holds while it reads these settings, for a
// command that reads, changes and writes them: without it a tick or card
// build can land between the writes, or a second writer can put back settings
// it read before another one's change (evidencebook#1602). The caller must
// not hold a session: the lock is not reentrant.
func lockSHSettings(c *cobra.Command, p cli.Profile) (func() error, error) {
	// A database that does not own the settings directory is refused before
	// its lock file is made (evidencebook#1608).
	if err := checkSHOwner(p); err != nil {
		return nil, err
	}
	dbPath, err := filepath.Abs(p.Connection.Database)
	if err != nil {
		return nil, err
	}
	return lockDealStoreCtx(c.Context(), dbPath)
}

// shBetweenPolicyWrites is a test hook, called under the lock between the
// change-time write and the policy write.
var shBetweenPolicyWrites func()

func writeSHSettings(p cli.Profile, s shSettings) error {
	dir, err := shOwnerDir(p, true)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return putSetting(filepath.Join(dir, shSettingsFile), raw)
}

// readSHPolicy reads the policy file's octets as held, and its window. The
// card's policy digest is the SHA-256 of these octets (SH §5.1), so a
// holder who never set one has the default octets, not a missing policy.
func readSHPolicy(p cli.Profile) (standardhistory.Policy, error) {
	dir, err := shOwnerDir(p, false)
	if err != nil {
		return standardhistory.Policy{}, err
	}
	raw, err := readSetting(filepath.Join(dir, shPolicyFile))
	if e := checkSHOwner(p); e != nil {
		return standardhistory.Policy{}, e
	}
	if errors.Is(err, os.ErrNotExist) {
		raw = []byte(shDefaultPolicy)
	} else if err != nil {
		return standardhistory.Policy{}, err
	}
	var doc struct {
		Months *int  `json:"months"`
		All    *bool `json:"all"`
	}
	if err = cli.DecodeJSON(raw, &doc); err != nil {
		return standardhistory.Policy{}, cli.InputError("the " + shPolicyFile + " beside the deal store is not JSON: " + err.Error())
	}
	var window standardhistory.Window
	switch {
	case doc.Months != nil && doc.All == nil && *doc.Months > 0:
		window.Months = *doc.Months
	case doc.All != nil && *doc.All && doc.Months == nil:
		window.All = true
	default:
		return standardhistory.Policy{}, cli.InputError(`the ` + shPolicyFile + ` beside the deal store must be {"months": N} with N a positive whole number, or {"all": true}`)
	}
	sum := sha256.Sum256(raw)
	return standardhistory.Policy{Digest: hex.EncodeToString(sum[:]), Window: window}, nil
}

// shPolicyOctets is the policy file's octets for a window.
func shPolicyOctets(months int, all bool) ([]byte, error) {
	doc := map[string]any{"months": months}
	if all {
		doc = map[string]any{"all": true}
	}
	return json.Marshal(doc)
}

// currentSHPolicyOctets are the octets in force: the file's, or the default's.
func currentSHPolicyOctets(p cli.Profile) ([]byte, error) {
	dir, err := shOwnerDir(p, false)
	if err != nil {
		return nil, err
	}
	raw, err := readSetting(filepath.Join(dir, shPolicyFile))
	if e := checkSHOwner(p); e != nil {
		return nil, e
	}
	if errors.Is(err, os.ErrNotExist) {
		return []byte(shDefaultPolicy), nil
	}
	return raw, err
}

func writeSHPolicy(p cli.Profile, months int, all bool) error {
	dir, err := shOwnerDir(p, true)
	if err != nil {
		return err
	}
	raw, err := shPolicyOctets(months, all)
	if err != nil {
		return err
	}
	return putSetting(filepath.Join(dir, shPolicyFile), raw)
}

func dealStandardHistoryCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "standard-history", Short: "The History card: a count of your deals as of a checkpoint, that carries no deal's content, given on a signed ask (declare who holds it, set its window, write its bundle); `staple` builds the history_card/2 staple, a checkpoint chain with no counts", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error { return c.Help() }}
	cmd.AddCommand(shDeclareCommand(), shShowCommand(), shPolicyCommand(), shCardCommand(), shStapleCommand())
	return cmd
}

func shDeclareCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "declare", Short: "Declare once whether this profile is a person's or a node's, and whether `deal respond` answers a request for your History cards: the one with the counts of your deals, and the one with a sample of signed checkpoints and no counts", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (runErr error) {
		kind, _ := c.Flags().GetString("holder-kind")
		answer, _ := c.Flags().GetBool("answer")
		noAnswer, _ := c.Flags().GetBool("no-answer")
		if kind != "person" && kind != "node" {
			return cli.InputError("--holder-kind must be person or node: it is declared, never defaulted")
		}
		if answer && noAnswer {
			return cli.InputError("--answer and --no-answer are opposites")
		}
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		unlock, err := lockSHSettings(c, p)
		if err != nil {
			return err
		}
		defer func() { runErr = errors.Join(runErr, unlock()) }()
		s := shSettings{HolderKind: kind}
		if old, declared, err := readSHSettings(p); err != nil {
			return err
		} else if declared {
			if old.HolderKind != kind {
				return cli.InputError("this profile declared itself a " + old.HolderKind + ": the holder kind is set once, and a card's holder_kind does not change between anchors")
			}
			// Declaring again confirms; it never turns answering back on.
			s = old
		}
		// Only the first declaration changes what a card says (its holder kind);
		// whether `deal respond` answers is not in the card.
		if s.ChangedAt == "" {
			s.ChangedAt = cli.Clock().UTC().Format(time.RFC3339Nano)
		}
		switch {
		case answer:
			s.Answer = new(bool)
			*s.Answer = true
		case noAnswer:
			s.Answer = new(bool)
		}
		if err = writeSHSettings(p, s); err != nil {
			return err
		}
		result := map[string]any{"holder_kind": kind, "answers": s.answers()}
		if kind == "node" && s.answers() {
			result["notice"] = shSetupNotes
		}
		return cli.Output(c, result)
	}}
	cmd.Flags().String("holder-kind", "", "person or node (required)")
	cmd.Flags().Bool("answer", false, "Answer requests for both History cards, the one with the counts of your deals and the one with a sample of signed checkpoints and no counts (a person's default is not to)")
	cmd.Flags().Bool("no-answer", false, "Answer requests for neither History card, the one with the counts of your deals or the one with a sample of signed checkpoints and no counts (a node's default is to answer both)")
	return cmd
}

func shPolicyCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "policy", Short: "Set the History card's window: the last N months (default 3) or all deals; with no flag, show it", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (runErr error) {
		months, _ := c.Flags().GetInt("months")
		all, _ := c.Flags().GetBool("all")
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		switch {
		case months != 0 && all:
			return cli.InputError("--months and --all are opposites")
		case months < 0:
			return cli.InputError("--months is a positive whole number")
		case months > 0 || all:
			raw, err := shPolicyOctets(months, all)
			if err != nil {
				return err
			}
			unlock, err := lockSHSettings(c, p)
			if err != nil {
				return err
			}
			defer func() { runErr = errors.Join(runErr, unlock()) }()
			// The same policy again changes nothing, so it makes no anchor stale.
			if current, err := currentSHPolicyOctets(p); err != nil {
				return err
			} else if string(current) == string(raw) {
				break
			}
			// The change time is written before the policy: a failure between
			// the two leaves an anchor refused as stale, never a card that
			// carries a policy newer than its anchor. A policy set before
			// declaring is stamped by the declaration.
			if old, declared, err := readSHSettings(p); err != nil {
				return err
			} else if declared {
				old.PolicyChangedAt = cli.Clock().UTC().Format(time.RFC3339Nano)
				if err = writeSHSettings(p, old); err != nil {
					return err
				}
			}
			if shBetweenPolicyWrites != nil {
				shBetweenPolicyWrites()
			}
			if err = writeSHPolicy(p, months, all); err != nil {
				return err
			}
		}
		policy, err := readSHPolicy(p)
		if err != nil {
			return err
		}
		return cli.Output(c, map[string]any{"window": policy.Window, "policy_digest": policy.Digest})
	}}
	cmd.Flags().Int("months", 0, "Count deals from the last N months")
	cmd.Flags().Bool("all", false, "Count every deal (only when you choose it)")
	return cmd
}

// cardFileFor says what the card bundle is for: a rules check does not read it.
const cardFileFor = "This file is for a person to read, or to check with `verify --bundle`. A buyer's or seller's rules check does not read it: it reads the signed answer `deal respond` writes. If the other side sends you a request file for your History, answer it with `deal respond --request FILE --requester ID --output FILE`."

func shCardCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "card", Short: "Write the History card as a bundle for a person to read or `verify --bundle` to check, as of the newest checkpoint of the profile's cadence; a rules check reads the signed answer of `deal respond` instead", Long: shCardLong, Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		out, _ := c.Flags().GetString("out")
		shared, _ := c.Flags().GetBool("shared")
		derivation, _ := c.Flags().GetString("derivation")
		dealID, _ := c.Flags().GetString("deal")
		to, _ := c.Flags().GetString("to")
		to = strings.TrimSpace(to)
		if out == "" {
			return cli.InputError("--out is required")
		}
		if given := c.Flags().Changed("deal") || c.Flags().Changed("to"); given && (!shared || dealID == "" || to == "") {
			return cli.InputError("--deal and --to go together, with --shared: they put the card on that deal's record, as made for that recipient")
		}
		if !slices.Contains(shBuiltDerivations, derivation) {
			return cli.InputError("--derivation is " + standardhistory.Derivation6 + " (the default; as /5, plus counts by row kind, returns and deliveries), " + standardhistory.Derivation5 + " (counts x-deal-v1 deals, shop purchases paid up front included), " + standardhistory.Derivation8 + " (as /7, with the disputes received and still unanswered and the deals by the forum classes their agreements name) or " + standardhistory.Derivation7 + " (as /6, with each dispute's ruling counted as provisional or final) for x-deal-v1 deals, or " + standardhistory.Derivation + " for x-deal-v0 deals. No new " + standardhistory.Derivation3 + " or " + standardhistory.Derivation4 + " card is built; the ones already made still verify")
		}
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		s, err := openDealSession(c.Context(), p)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, s.close()) }()
		if dealID != "" {
			if err := s.cardRecipient(c.Context(), dealID, to); err != nil {
				return err
			}
		}
		b, err := s.standardHistoryBundle(c.Context(), shared, derivation)
		if err != nil {
			if !c.Flags().Changed("derivation") && errors.Is(err, errNotMigratedForCard) {
				// The default card counts x-deal-v1 deals, which this store's
				// older layout cannot hold: say both ways on.
				return cli.InputError("the History card counts x-deal-v1 deals by default (" + standardhistory.Derivation6 + "), and this deal store is in an older layout that holds none: give --derivation " + standardhistory.Derivation + " for a card of your x-deal-v0 deals. The person can move the store once, one-way: `deal set-version x-deal-v1 --migrate`.")
			}
			return err
		}
		if s.cardReceiptLeftOut {
			fmt.Fprintln(c.ErrOrStderr(), "witness receipt left out: the receipt held for the card's checkpoint did not verify under the profile's pinned witness, so the card carries no witness time-stamp")
		}
		note, err := s.v0CardNote(c.Context(), derivation)
		if err != nil {
			return err
		}
		result := map[string]any{"out": out, "shared": shared, "derivation": derivation}
		if dealID == "" {
			err = s.writeCardBundle(b, out)
			if shared {
				result["record"] = "this card is on no deal's record, so no deal's report shows it. Made for a deal, run it with --deal ID --to WHO"
			}
		} else {
			encoded, e := json.Marshal(b)
			if e != nil {
				return e
			}
			result["deal_id"] = dealID
			result["disclosure_record"], err = s.writeCardFor(c.Context(), p, encoded, out, dealID, to)
		}
		if err != nil {
			return err
		}
		result["for"] = cardFileFor
		// Never in the card: a page says a deal is missing, or may be out of date, rather than "all met" (#2597).
		if len(s.cardNotStated) > 0 {
			result["deals_not_stated"] = s.cardNotStated
		}
		if len(s.cardMaybeStale) > 0 {
			result["deals_maybe_stale"] = s.cardMaybeStale
		}
		// A record made in the card's own minute is after its time, so left out (#3555).
		if len(s.cardLaterRecords) > 0 {
			result["deals_with_later_records"] = s.cardLaterRecords
		}
		if note != "" {
			result["note"] = note
		}
		return cli.Output(c, result)
	}}
	cmd.Flags().String("out", "", "New file for the bundle")
	cmd.Flags().String("derivation", standardhistory.Derivation6, "standard_history/6 (the default), /8, /7 and /5 count x-deal-v1 deals from the shelf's book facts (/5 counts x-deal-v1 deals, shop purchases paid up front included, and says how many it can tell were shop purchases; /6 counts what /5 counts plus its rows by kind, its returns, its condition claims and its deliveries as a seller; /7 counts what /6 counts, with each dispute's ruling as provisional or final as of the card's time, and needs deals sealed under status value version 2 or later; /8 counts what /7 counts, with the disputes received on sales that are still unanswered and the sales by the forum classes their agreements name, and needs status value version 3); standard_history/1 counts x-deal-v0 deals")
	cmd.Flags().String("deal", "", "With --shared and --to: the deal the card is made for; the card then goes on that deal's record, and its report shows it")
	cmd.Flags().String("to", "", "With --deal: who the card is for")
	cmd.Flags().Bool("shared", false, "The copy to send: the card, its policy and its anchor, without the deal entries it counts (your own copy has them)")
	return cmd
}

// writeCardBundle writes the card bundle b to the new file out.
func (s *dealSession) writeCardBundle(b map[string]interface{}, out string) error {
	encoded, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if err := s.verifyCardFile(encoded); err != nil {
		return err
	}
	return cli.AtomicFile(out, encoded, false)
}

// verifyCardFile decodes the card's file as the verifier does, and checks it,
// before it is written.
func (s *dealSession) verifyCardFile(encoded []byte) error {
	value, err := cli.DecodeBundleJSON(encoded)
	if err != nil {
		return err
	}
	return s.verifyProducedBundle(value, true)
}

// cardRecipient is whether a card may go on the record of the deal as made for
// this recipient.
func (s *dealSession) cardRecipient(ctx context.Context, dealID, to string) error {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return err
	}
	if d == nil {
		return cli.InputError("--deal " + dealID + " is no x-deal-v1 deal of this profile")
	}
	return s.refuseAccountInName(ctx, []string{dealID}, to)
}

// writeCardFor writes the card made for a deal, with its record on the deal's
// disclosure log before the file is put in place, as a shared report has one.
func (s *dealSession) writeCardFor(ctx context.Context, p cli.Profile, encoded []byte, out, dealID, to string) (digest string, err error) {
	if err := s.verifyCardFile(encoded); err != nil {
		return "", err
	}
	if err := s.refuseAccounts(ctx, []string{dealID}, encoded); err != nil {
		return "", err
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	record := map[string]interface{}{
		"kind": shareKindCard, "deal_id": dealID, "audience": DealAudienceHistory, "recipient": to,
		"receipt_sha256": hex.EncodeToString(sum[:]),
		"at":             cli.Clock().UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z"),
		"nonce":          hex.EncodeToString(nonce),
	}
	err = writeNewFileAfter(out, encoded, func() error {
		s.dp = p
		s.dp.LogID = dealLogID(dealID)
		rec, err := s.persistShare(ctx, dealID, record, DealAudienceHistory, to)
		digest, _ = rec["disclosure_record"].(string)
		return err
	})
	return digest, err
}

// standardHistoryCard is the card as of the newest finished tick of the
// profile's cadence, in its JCS octets, with the block a receiver holds
// beside it.
type standardHistoryCard struct {
	Card   []byte
	Policy standardhistory.Policy
	AsOf   standardhistory.AsOf
	Deals  []standardhistory.Deal
	// Tick is the cadence tick the card is as of: its checkpoint statement
	// is the anchor's octets, and its receipt the witness's.
	Tick evidencebook.CadenceTick
	// Derivation is the card's token: standard_history/3 to /8 for a card counted
	// from v1 deal books, empty for /1.
	Derivation string
	// Handover is the whole-shelf handover the /3 to /8 card was counted
	// from (a verifier's counts_recompute input, SH §11.7).
	Handover evidencebook.Handover
	// NotStated lists the holder's x-deal-v1 deals (ids) that have no book fact at the card's tick: a deal whose status could
	// not be built at that stamp (its book was changing) or one agreed after it. The card does not count them; the card
	// verb prints them beside it (evidencebook#2597).
	NotStated []string
	// MaybeStale lists the deals the card counts but whose status may be out of date: the newest stamp kept their older fact.
	MaybeStale []string
	// LaterRecords lists the counted deals with a record the card's time left out.
	LaterRecords []string
}

// errNoTick is a card with no checkpoint to be as of.
var errNoTick = errors.New("no finished cadence tick")

// errStaleAnchor is a card as of a tick cut before the declaration or the
// policy last changed.
var errStaleAnchor = errors.New("the declaration or policy changed after that checkpoint")

// errLegacyDeal is a deal still on the old SQLite index, whose records the
// card does not read: it is refused, never counted as no deal.
var errLegacyDeal = fmt.Errorf("%w: a deal kept on the old index cannot be counted by the card", cli.ErrConflict)

// shRefusal is a cause the card cannot be built for, said to the operator.
// msg is written to be shown (SafeError prints it where it masks every other
// error), so it holds no value from the records: at most a deal id. The cause
// stays in the chain, so `errors.Is` on it still decides `deal respond`.
func shRefusal(msg string, cause error) error {
	return fmt.Errorf("%w: %w", cli.Hint(errCardNotBuilt, msg), cause)
}

// errCardNotBuilt is the class SafeError prints before a refusal's message.
// It is no host class, so the exit code stays the cause's own (1, or 5 for a
// legacy deal's ErrConflict).
var errCardNotBuilt = errors.New("the History card was not built")

// errCardNotYet is errCardNotBuilt for a card that can be built once the next
// checkpoint is cut: it is the pending class (exit 4, said as "still waiting
// on something"), not a fault of the device, and prints as errCardNotBuilt.
type errCardNotYet struct{}

func (errCardNotYet) Error() string        { return errCardNotBuilt.Error() }
func (errCardNotYet) Is(target error) bool { return target == cli.ErrPending }

// askAgainUnscheduled is what a refusal that waits for a checkpoint says when
// no time for one is known (Sherlock, actionstate#2980).
const askAgainUnscheduled = "Ask again in a few minutes. If checkpoints are not scheduled on this computer, running `deal tick` first is the user's step, never the agent's."

// shNoTick is errNoTick said to the operator, wherever it is found.
func shNoTick(cause error) error {
	return shRefusal("no finished checkpoint yet. "+askAgainUnscheduled, cause)
}

// standardHistory derives the card as of tick n, or the newest finished tick when n is 0. The anchor is the profile's cadence
// checkpoint, never one deal book's: it commits every book's checkpoint
// and is the one a witness sees. A deal's records, and the Results on its
// results book, are read only up to the extent that anchor commits for
// their book, so the card is as of the anchor and the same whenever it is
// derived (x-deal-v0 PROFILE.md §11).
func (s *dealSession) standardHistory(ctx context.Context, tick uint64) (standardHistoryCard, error) {
	settings, ok, err := readSHSettings(s.p)
	if err != nil {
		return standardHistoryCard{}, err
	}
	if !ok {
		return standardHistoryCard{}, errNoHolderKind()
	}
	policy, err := readSHPolicy(s.p)
	if err != nil {
		return standardHistoryCard{}, err
	}
	cadence, _, err := s.cadenceOf(ctx)
	if err != nil {
		return standardHistoryCard{}, err
	}
	anchor, err := cadence.StandardHistoryAnchor(ctx, tick)
	if errors.Is(err, evidencebook.ErrNotFound) {
		return standardHistoryCard{}, shNoTick(fmt.Errorf("%w (run `deal tick` first)", errNoTick))
	}
	if err != nil {
		return standardHistoryCard{}, err
	}
	if settings.changedAfter(cutOf(s.p, anchor.Tick.N, anchor.Tick.At)) {
		return standardHistoryCard{}, fmt.Errorf("%w: %w", cli.Hint(errCardNotYet{}, staleAnchorMessage(ctx, cadence)), errStaleAnchor)
	}
	x := s.books()
	var deals []standardhistory.Deal
	for logID, extent := range anchor.Extents {
		dealID, ok := dealOfBook(logID)
		if !ok || !dealIDPattern.MatchString(dealID) {
			continue
		}
		in, err := x.historyInput(ctx, s.keys, dealID, extent, anchor.Extents[dealResultsLogID(dealID)])
		if err != nil {
			return standardHistoryCard{}, err
		}
		deal, isDeal, err := dealprofile.StandardHistoryDeal(in)
		if errors.Is(err, dealprofile.ErrUnpriced) {
			// No currency or amount: the cause says which, the operator needs only the deal.
			return standardHistoryCard{}, shRefusal("deal "+dealID+" can't be counted yet: its agreed amount isn't recorded, or its currency is one the card can't count", err)
		}
		if err != nil {
			return standardHistoryCard{}, err
		}
		if isDeal {
			deal.Disputes = disputesOf(in.Records, deal.Role)
			deals = append(deals, deal)
		}
	}
	// The extents are a map: the deals are in deal id order, so the own copy
	// is the same bytes whenever it is made.
	slices.SortFunc(deals, func(a, b standardhistory.Deal) int { return strings.Compare(a.Deal, b.Deal) })
	asOf := standardhistory.AsOf{Anchor: anchor.Anchor, AnchorTime: anchor.AnchorTime, FirstCheckpointTime: anchor.FirstCheckpointTime}
	card, err := standardhistoryhost.DeriveStandardHistory(settings.HolderKind, asOf, policy, deals)
	if err != nil {
		return standardHistoryCard{}, err
	}
	return standardHistoryCard{Card: card, Policy: policy, AsOf: asOf, Deals: deals, Tick: anchor.Tick}, nil
}

// historyInput is one deal's sealed records through the extent its book's
// checkpoint under the anchor commits, and its Results through the
// extent of its results book.
func (x shelfDealIndex) historyInput(ctx context.Context, keys []ed25519.PublicKey, dealID string, extent, resultsExtent uint64) (dealprofile.HistoryInput, error) {
	var in dealprofile.HistoryInput
	if legacy, err := x.isLegacy(ctx, dealID); err != nil {
		return in, err
	} else if legacy {
		return in, shRefusal("deal "+dealID+" was recorded in an older format and can't be counted", fmt.Errorf("deal %s: %w", dealID, errLegacyDeal))
	}
	records, err := x.records(ctx, dealID)
	if err != nil {
		return in, err
	}
	for _, r := range records {
		if r.Seq > extent {
			continue
		}
		payload, verified, err := x.sealedPayload(ctx, keys, r)
		if err != nil {
			return in, err
		}
		if !verified {
			return in, fmt.Errorf("%w: record %s of %s does not verify under the profile's keys", cli.ErrConflict, r.RecordID, dealID)
		}
		at, err := time.Parse(time.RFC3339Nano, r.Header.CommittedAt)
		if err != nil {
			return in, fmt.Errorf("%w: record %s has no commit time", cli.ErrConflict, r.RecordID)
		}
		in.Records = append(in.Records, dealprofile.HistoryRecord{Payload: payload, CommittedAt: at})
	}
	if resultsExtent == 0 {
		return in, nil
	}
	read, err := x.shelf.Records(ctx, dealResultsLogID(dealID))
	if err != nil {
		return in, err
	}
	for _, r := range read.Records {
		if r.Seq > resultsExtent || r.Header.RecordType != evidencebook.RecordTypeEvidenceResult {
			continue
		}
		payload, verified, err := x.sealedPayload(ctx, keys, r)
		if err != nil {
			return in, err
		}
		doc, err := termsPayloadResult(payload)
		if err != nil {
			// A Result the card cannot read counts as none.
			in.Results = append(in.Results, dealprofile.HistoryResult{})
			continue
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			return in, err
		}
		in.Results = append(in.Results, dealprofile.HistoryResult{Result: raw, Verified: verified})
		if verified && citesTwoHalves(raw) {
			in.CounterpartyHalfVerified = true
		}
	}
	return in, nil
}

// sealedPayload is a record's payload from its held Capsule, and whether
// the Capsule verifies under the profile's keys with its payload bound.
func (x shelfDealIndex) sealedPayload(ctx context.Context, keys []ed25519.PublicKey, r evidencebook.ShelfRecord) (payload []byte, verified bool, err error) {
	held, err := x.held(ctx, r)
	if err != nil {
		return nil, false, err
	}
	return payloadOf(held, keys, x.verify...)
}

// standardHistoryBundle seals the card as a Capsule on a log of its own,
// cuts that log's checkpoint, and assembles the Evidence Bundle around it,
// disclosed, with the x-standard-history/v0 block a receiver holds beside
// the card. The deal entries are in the holder's own copy only.
func (s *dealSession) standardHistoryBundle(ctx context.Context, shared bool, derivation string) (_ map[string]interface{}, err error) {
	if !s.hasCheckpointKey() {
		return nil, cli.InputError("a History card needs the profile's checkpoint key (see `deal init`)")
	}
	var h standardHistoryCard
	if derivation == standardhistory.Derivation3 || derivation == standardhistory.Derivation4 || keptCard(derivation) {
		h, err = s.standardHistoryV1(ctx, 0, derivation)
	} else {
		h, err = s.standardHistory(ctx, 0)
	}
	if err != nil {
		return nil, err
	}
	// The pinned witness the cadence checks its receipts under, read before
	// the card's own log replaces s.dp.
	witnesses, err := pinnedWitnessDirectory(s.p)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, 32)
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	request := cli.Request{
		Version: "capsule-seal-request/v1",
		Capsule: emit.Input{
			ActionID: shActionID, ActionType: emit.ActionTypeFYI, Operator: s.operator(), Developer: "capsulectl-deal",
			Timestamp: cli.Clock().UTC().Truncate(time.Second),
		},
		Payload: h.Card,
	}
	s.dp = s.p
	s.dp.LogID = shLogPrefix + hex.EncodeToString(nonce)
	if s.t, err = openOwnedTarget(ctx, s.dp, cli.UseInitialization, s); err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, s.t.Close())
		s.t = nil
	}()
	pub, err := s.publishRecord(ctx, s.t, request)
	if err != nil {
		return nil, err
	}
	if _, err = cutCheckpoint(ctx, localOnly(s.dp), s.t.Log); err != nil {
		return nil, err
	}
	b, err := cli.AssembleBundle(ctx, s.t.Artifacts, s.t.Log, s.dp.LogID, cli.BundleOptions{CandidateKeys: s.coseKeys,
		Root: pub.CapsuleID, Payloads: "all", WithDisclosure: true,
	})
	if err != nil {
		return nil, err
	}
	block := map[string]interface{}{"policy": h.Policy, "as_of": shAsOfBlock(h)}
	if !shared {
		// No deal entry is an empty array, never null: the History card
		// module's block reader refuses a deals member that is not an array
		// (evidencebook#1074).
		deals := h.Deals
		if deals == nil {
			deals = []standardhistory.Deal{}
		}
		block["deals"] = deals
	}
	extensions, _ := b["extensions"].(map[string]interface{})
	if extensions == nil {
		extensions = map[string]interface{}{}
	}
	extensions[shExtension] = block
	anchorWitness, leftOut := shAnchorWitness(h, witnesses)
	if anchorWitness != nil {
		extensions[shAnchorWitnessExtension] = anchorWitness
	}
	s.cardReceiptLeftOut = leftOut
	s.cardNotStated, s.cardMaybeStale, s.cardLaterRecords = h.NotStated, h.MaybeStale, h.LaterRecords
	b["extensions"] = extensions
	return b, nil
}

// shBuiltDerivations are the card derivations `deal standard-history card`
// writes.
var shBuiltDerivations = []string{standardhistory.Derivation, standardhistory.Derivation5, standardhistory.Derivation6, standardhistory.Derivation7, standardhistory.Derivation8}

// shCardDerivations are the card derivations verify's anchor witness check
// takes (cardAnchorWitnessClaim): the ones built, so a derivation added above
// is added here too, and /3 and /4, which are no longer built but whose cards
// still verify.
var shCardDerivations = append([]string{standardhistory.Derivation3, standardhistory.Derivation4}, shBuiltDerivations...)

// shCardLong is the card verb's help.
const shCardLong = `Write the History card as a bundle ` + "`verify --bundle`" + ` checks and the History page draws, as of the newest checkpoint of the profile's cadence.

The file is for a person to read or check. A buyer's or seller's rules check does not read it: it reads the signed answer ` + "`deal respond`" + ` writes.

No new standard_history/3 or standard_history/4 card is built; the ones already made still verify.

The card's time is stated to the minute, so it leaves out a record made later in that minute. deals_with_later_records
lists the counted deals that have one; make the card again after the next tick to count it.

Both copies carry the checkpoint the card is as of. When a witness recorded that checkpoint, they also carry that witness's one receipt for it, and nothing about any other checkpoint: a scrapi+https:// witness's receipt in the card's as_of.receipts, or a cll witness's (such as the default hosted witness) in the x-standard-history-anchor-witness/v0 extension. ` + "`capsulectl deal verify --bundle FILE --witness-directory DIR`" + ` checks the second against the card's signed anchor and reports it as reader_witnesses (pass, withheld when the directory does not name the witness, or fail). The witnesses row beside it stays about the card's own log, which no witness sees.`

// shAnchorWitness is the x-standard-history-anchor-witness/v0 block: the one
// receipt a cll witness (one with no scrapi+ binding, such as the hosted
// witness) gave for the card's anchor checkpoint, in the checkpoint.witnesses
// entry form, or nil. A cll receipt's leaf is SHA-256 of the checkpoint
// payload's digest, not the anchor, so AAC's anchor_witnessed (and with it
// as_of.receipts, which capsule-viewer checks that way) cannot take it; this
// block carries it beside the card, and capsulectl's verify ties it to the
// card's signed anchor (cardAnchorWitnessClaim). It is exactly one receipt
// over the anchor and nothing else (Sherlock2's ruling u220, ops
// evidence-network/inbox.md:632, 2026-11-25): no other checkpoint, nothing that shows the shelf's cadence.
// The tick's receipt is checked again here under the profile's pinned
// witness, since a tick may hold one the host checked before evidencebook
// verified receipts: one that does not pass is left out, and the card is
// still made. Interim: a witness that answers SCRAPI gives a receipt for the
// anchor itself, which as_of.receipts carries.
func shAnchorWitness(h standardHistoryCard, directory witness.Directory) (block map[string]interface{}, leftOut bool) {
	r := h.Tick.Receipt
	if !h.Tick.Witnessed || r == nil || witness.BindingOf(r.TSURL) != witness.BindingCLL {
		return nil, false
	}
	entry := map[string]interface{}{
		"ts_url": r.TSURL, "entry_hash": r.EntryHash,
		"receipt_b64": base64.StdEncoding.EncodeToString(r.Receipt),
		"leaf_index":  cli.Integer(r.LeafIndex), "tree_size": cli.Integer(r.TreeSize),
	}
	// Checked in the form a reader gets it, the octets this block is written as.
	raw, err := json.Marshal([]interface{}{entry})
	if err != nil {
		return nil, true
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var read []interface{}
	if decoder.Decode(&read) != nil {
		return nil, true
	}
	if claim, _ := receiptsClaim(read, h.Tick.Checkpoint, &directory, ""); claim.Status != witness.StatusPass {
		return nil, true
	}
	return map[string]interface{}{"witnesses": []interface{}{entry}}, false
}

// shAsOfBlock is the block's as_of: the card's three members, the anchor's
// cll-checkpoint octets (lowercase hex; their SHA-256 is the anchor), and
// the anchor's witness Receipts when the tick holds one (capsule-viewer
// spec/presentation-contract-v0.md §3). A Receipt goes in only when its leaf
// is the anchor digest (IP1 §6.2.2): that is a scrapi+https:// witness's,
// which the cadence verified before it marked the tick witnessed. A cll
// witness's leaf is SHA-256 of the checkpoint payload's digest, so its
// receipt does not cover the anchor and never goes in as_of.receipts: it
// travels in its own extension (shAnchorWitness). Both copies carry them:
// they name no deal.
func shAsOfBlock(h standardHistoryCard) map[string]interface{} {
	asOf := map[string]interface{}{
		"anchor": h.AsOf.Anchor, "anchor_time": h.AsOf.AnchorTime, "first_checkpoint_time": h.AsOf.FirstCheckpointTime,
		"checkpoint": hex.EncodeToString(h.Tick.Checkpoint),
	}
	if h.AsOf.CoverageStartTime != "" {
		asOf["coverage_start_time"] = h.AsOf.CoverageStartTime
	}
	if r := h.Tick.Receipt; h.Tick.Witnessed && r != nil && witness.BindingOf(r.TSURL) == witness.BindingSCRAPI && r.EntryHash == h.AsOf.Anchor {
		asOf["receipts"] = []string{hex.EncodeToString(r.Receipt)}
	}
	return asOf
}

// payloadOf is a held Capsule's payload, and whether the Capsule verifies
// under keys with that payload bound.
func payloadOf(held artifact.Record, keys []ed25519.PublicKey, opts ...artifact.Option) ([]byte, bool, error) {
	checks, err := artifact.Verify(held, keys, opts...)
	if err != nil {
		return nil, false, fmt.Errorf("%w: a held Capsule: %v", cli.ErrConflict, err)
	}
	for _, a := range held.Artifacts {
		if a.Binding == artifact.PayloadDigest && a.State == artifact.Present {
			return a.Content, checks["payload"].Verified, nil
		}
	}
	return nil, false, fmt.Errorf("%w: a record's payload is not held", cli.ErrConflict)
}

// putSetting writes a settings file, creating it or replacing the one there
// (AtomicFile admits either, never both).
func putSetting(path string, raw []byte) error {
	_, err := os.Lstat(path)
	if err == nil {
		if err = checkSettingFile(path); err != nil {
			return err
		}
	}
	return cli.AtomicFile(path, raw, err == nil)
}

// checkSettingFile refuses a settings file that is not an owner-protected
// regular file, as a profile file is: these files decide what `deal respond`
// discloses, so one another user can write, or a link, is not trusted.
func checkSettingFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return cli.InputError(path + " must be a regular file that only its owner can read or write. If it is a link, the person can replace it with the file itself; otherwise they can run `chmod 600 " + path + "`.")
	}
	return nil
}

// readSetting reads a settings file after checkSettingFile.
func readSetting(path string) ([]byte, error) {
	if err := checkSettingFile(path); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// citesTwoHalves is whether a Result names two distinct halves as evidence.
// `deal terms-result` seals a Result only over the halves it admitted: the
// holder's own final close and, once admitPeerHalf has checked it (signed
// under the key the response pinned, a step of this deal, under the copy's
// verified checkpoint, its final close), the counterparty's. Each claim's
// evidence is the digest of every admitted half in the Result's period (DR
// section 7.3; a period narrowed to one half cites one digest, and the card
// then reads receipt_only, the safe side), so two distinct digests mean the counterparty's half was received and verified,
// and the sealed Result on the results book is under the anchor.
func citesTwoHalves(result []byte) bool {
	var doc struct {
		Claims []struct {
			Evidence []evidencebook.EvidenceRef `json:"evidence"`
		} `json:"claims"`
	}
	if json.Unmarshal(result, &doc) != nil {
		return false
	}
	digests := map[string]bool{}
	for _, c := range doc.Claims {
		for _, e := range c.Evidence {
			digests[e.Digest] = true
		}
	}
	return len(digests) >= 2
}

// v0CardNote is the line beside a card that counts x-deal-v1 deals when the
// store holds any x-deal-v0 deal (Steven u536): those are counted only on
// standard_history/1, asked for by name.
func (s *dealSession) v0CardNote(ctx context.Context, derivation string) (string, error) {
	if derivation == standardhistory.Derivation {
		return "", nil
	}
	logs, err := s.dealLogs(ctx)
	if err != nil {
		return "", err
	}
	for _, l := range logs {
		if len(l.events) > 0 && l.events[0].Event.Kind == "open" {
			return "this card counts your x-deal-v1 deals; your x-deal-v0 deals are counted on --derivation " + standardhistory.Derivation, nil
		}
	}
	return "", nil
}

// staleAnchorMessage says a card's anchor predates the declaration or policy,
// and when to ask again: once the next checkpoint is due (a store's first
// tick, deal init or a move, sets the next one an interval on). Only with no
// checkpoint still to come does it name `deal tick` (actionstate#2980).
func staleAnchorMessage(ctx context.Context, cadence *evidencebook.Cadence) string {
	if last, ok, err := cadence.Last(ctx); err == nil && ok && last.DueNext.After(cli.Clock()) {
		// Whole minutes, rounded up: asking then is never too early.
		wait := (last.DueNext.Sub(cli.Clock()) + time.Minute - 1).Truncate(time.Minute)
		return "the declaration or policy changed after the last checkpoint. The next checkpoint is due in about " + spokenInterval(wait) + ": ask again then."
	}
	return "the declaration or policy changed after the last checkpoint. " + askAgainUnscheduled
}

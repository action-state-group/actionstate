package deal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/evidencebook/deal/go/dealcheck"
	"github.com/spf13/cobra"
)

// testV0OpenCommand is `deal open` as capsulectl-deal shipped it until
// evidencebook#1279, registered on the test tree only (testDealGroup): the
// x-deal-v0 suite sets up its deals and sales' threads with it, to test what
// a deal opened before the removal can still do. The shipped tree has no
// `deal open` (TestTheRemovedCommandsAreUnknown).
func testV0OpenCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "open", Short: "Seal the baseline of an x-deal-v0 deal (the legacy version): the user's verbatim words, who, terms, claims and recourse; x-deal-v1 deals start with `deal offer`", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		// A buyer's thread of an x-deal-v0 sale already open follows the
		// sale's version, as a deal follows its offer's: only a new deal
		// needs the legacy setting.
		if saleID, _ := c.Flags().GetString("sale"); saleID == "" {
			if err := requireLegacyV0(c, "`deal open` starts a legacy x-deal-v0 deal"); err != nil {
				return err
			}
		}
		path, _ := c.Flags().GetString("input")
		raw, err := cli.ReadInput(path)
		if err != nil {
			return err
		}
		var o dealOpen
		if err = cli.DecodeJSONAs("--input", raw, &o); err != nil {
			return err
		}
		// The deal id the other party opened this deal under, when this side
		// joins it: the same opaque id on both copies, never a description.
		carried, _ := c.Flags().GetString("deal-id")
		if carried != "" && !dealIDPattern.MatchString(carried) {
			return cli.InputError("--deal-id must be a deal id as `deal open` prints it: deal- followed by 16 lowercase hex characters")
		}
		// Set from the sale (deal open --sale), never from the input file.
		o.ItemRef, o.Sale, o.SaleAuthority = "", "", ""
		if saleID, _ := c.Flags().GetString("sale"); saleID != "" {
			if err = runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				sale, authority, err := s.saleOf(ctx, saleID)
				if err != nil {
					return err
				}
				return underSale(&o, sale, saleID, authority)
			}); err != nil {
				return err
			}
		}
		if err = o.validate(); err != nil {
			return err
		}
		if err = normalizeOpen(&o); err != nil {
			return err
		}
		if o.Intent.OrderedRepresentations != nil {
			for _, cl := range o.Claims {
				if cl.SourceKind == "agent" {
					return cli.InputError("the agent's claims to the buyer are noted after the deal opens, each against a represent check (deal check, then deal note --kind claim --check): leave them out of the open input")
				}
			}
		}
		o.Skill = nil
		// The record set is fixed for the deal here, never taken from the
		// input file.
		o.Records = ""
		switch v, _ := c.Flags().GetString("records"); v {
		case "", "x-deal-v0":
			if o.Sale != "" {
				o.Records = recordsTyped // a sale's thread is typed
			}
		case "typed":
			o.Records = recordsTyped
		default:
			return cli.InputError("--records must be typed or x-deal-v0")
		}
		// The typed task authority carries no delegation yet: a choice the
		// user hands the agent is recorded on an x-deal-v0 deal.
		if o.Records == recordsTyped && len(o.Intent.Delegated) > 0 {
			return cli.InputError("delegated goes on a deal in the x-deal-v0 records: open it without --records typed")
		}
		// A deal where the user sells has no untyped path: its offers, the
		// buyer's acceptance and the commit that rests on it are typed records.
		if o.Intent.PartyRole == dealRoleSeller && o.Records != recordsTyped {
			return cli.InputError("a deal where the user sells is recorded in the typed records: open it with deal open --records typed")
		}
		skillPath, _ := c.Flags().GetString("skill")
		if skillPath == "" {
			skillPath = os.Getenv(dealSkillEnv)
		}
		if skillPath != "" {
			if o.Skill, err = readDealSkill(skillPath); err != nil {
				return err
			}
		}
		switch {
		case o.ExpectCloseBy == "":
			o.ExpectCloseBy = defaultExpectClose(o.Type, cli.Clock())
		case !validDate(o.ExpectCloseBy):
			return cli.InputError("expect_close_by must be a date, YYYY-MM-DD")
		}
		// Show the user what will be recorded, before anything is sealed.
		if show, _ := c.Flags().GetBool("authority-line"); show {
			if !o.needsAuthorityLine() {
				return cli.InputError("--authority-line is for a buyer's typed deal that allows pay (--records typed, intent.allowed with pay)")
			}
			return runDeal(c, false, func(_ context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				return cli.Output(c, map[string]any{"authority_line": renderAuthorityLine(s.p, o)})
			})
		}
		if err = o.requireConfirmed(); err != nil {
			return err
		}
		return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
			if err := o.requireShown(s.p); err != nil {
				return err
			}
			// The pinned materiality predicate, sealed into the baseline from
			// the profile (never the input): a check under another one later
			// is flagged. One that cannot be read refuses the open.
			predicate, err := dealcheck.PinnedMateriality(s.p)
			if err != nil {
				return err
			}
			o.Materiality = predicate.Ref()
			dealID := carried
			// A sale's thread is registered on the sale's log first: the
			// registration names the thread's id, and the thread's task
			// authority names the registration.
			registration := ""
			if o.Sale != "" && dealRegistersThreads {
				if dealID, registration, err = s.registerThread(ctx, o.Sale, carried); err != nil {
					return err
				}
				if err = s.t.Close(); err != nil {
					return err
				}
				s.t = nil
			}
			if dealID == "" {
				id := make([]byte, 8)
				if _, err := rand.Read(id); err != nil {
					return err
				}
				dealID = "deal-" + hex.EncodeToString(id)
			} else if carried != "" {
				var held int
				if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_keys WHERE deal_id=?`, dealID).Scan(&held); err != nil {
					return err
				}
				if held > 0 {
					return cli.InputError("this profile already holds deal " + dealID + ": --deal-id opens this side of a deal the other party opened, once")
				}
			}
			// The first deal this profile holds gets one line about the
			// receipt; later ones say nothing.
			var heldDeals int
			if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_keys`).Scan(&heldDeals); err != nil {
				return err
			}
			if err := s.useDeal(ctx, dealID, true); err != nil {
				return err
			}
			if err := dealOpenStopsAt("keyed"); err != nil {
				return err
			}
			se, err := s.seal(ctx, dealID, nil, dealEvent{Kind: "open", Open: &o})
			if err != nil {
				return err
			}
			if err := dealOpenStopsAt("baseline"); err != nil {
				return err
			}
			// Typed records: the user's task authority is its own step,
			// right after the baseline it was asked in.
			var authority sealedEvent
			if o.Records == recordsTyped {
				intent := o.Intent
				if authority, err = s.seal(ctx, dealID, []sealedEvent{se}, dealEvent{Kind: "task_authority", TaskAuthority: &intent, SaleAuthority: o.SaleAuthority, SaleRegistration: registration}); err != nil {
					return err
				}
			}
			cp, err := s.milestone(ctx)
			if err != nil {
				return err
			}
			// The sale's log records that the thread opened, by its task
			// authority (as a commitment); a sale bundle seals it if a crash
			// came first.
			if registration != "" && dealSealsSaleEvidence {
				if err := dealOpenStopsAt("authority"); err != nil {
					return err
				}
				if err := s.sealThreadOpened(ctx, o.Sale, registration, authority.Digest); err != nil {
					return err
				}
			}
			out := stepOutput(dealID, se)
			out["demo"] = o.Demo
			out["points_of_no_return"] = dealPointsOfNoReturn[o.Type]
			out["checkpoint"] = cp
			out["remote_warm"] = dealRemoteWarm(ctx)
			if o.Skill != nil {
				out["skill"] = map[string]any{"skill_md_digest": o.Skill.Digest, "other_copies": o.Skill.OtherCopies, "others": o.Skill.Others}
			}
			return cli.Output(c, cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
				var lines []string
				if o.needsAuthorityLine() {
					lines = append(lines, w.Line("say.open.confirmed", nil))
				}
				if heldDeals == 0 {
					lines = append(lines, w.Line("say.open.first", nil))
				}
				if len(lines) == 0 {
					return silent(w)
				}
				return line(lines...)
			}))
		})
	}}
	cmd.Flags().String("input", "", "Baseline JSON: type, intent, who, terms, claims, recourse")
	cmd.Flags().String("deal-id", "", "Open your side of a deal the other party opened, under the deal id it gave you (deal- and 16 hex): both copies then carry one deal id, so they can be composed. Default: a new random id")
	cmd.Flags().String("skill", "", "The SKILL.md the agent is following (or $"+dealSkillEnv+"): its digest is sealed in the baseline")
	cmd.Flags().String("records", "", "The record set: x-deal-v0 (the default) or typed (the typed action records, which carry the check contract)")
	cmd.Flags().Bool("authority-line", false, "Print the line to show the user before a buyer's typed deal that allows pay opens (what will be recorded as authorized); seals nothing. Their own words answering it go in intent.confirmed")
	cmd.Flags().String("sale", "", "A sale id from `deal sale new`: open this buyer's thread under the sale's request and task authority (typed records)")
	return cmd
}

// expectCloseDays is how long after opening a deal is expected to close,
// when the opening did not say: a parcel arrives, a ticket is issued, a
// rental is returned, a job is done.
var expectCloseDays = map[string]int{"purchase": 14, "booking": 1, "rental": 7, "service": 30}

// dealOpenStopsAt is a test hook: the open stops with its error at a stage
// ("keyed": the deal's key row is written; "baseline": the baseline is
// sealed), standing in for a crash there.
var dealOpenStopsAt = func(stage string) error { return nil }

// dealSkillEnv names the SKILL.md when --skill is not given.
const dealSkillEnv = "CAPSULE_DEAL_SKILL"

// needsAuthorityLine reports whether o is a buyer's typed deal that allows
// pay: the one that must open on the user's yes. A sale's thread is under
// the sale's one task authority and a seller's deal pays nothing.
func (o dealOpen) needsAuthorityLine() bool {
	return o.Records == recordsTyped && o.Sale == "" && o.Intent.PartyRole != dealRoleSeller &&
		slices.Contains(o.Intent.Allowed, "pay")
}

// sellerName is the seller the user picked, as the user knows them.
func (o dealOpen) sellerName() string {
	for _, v := range []string{o.Who.Name, o.Who.Domain, o.Who.Payee, o.Who.Email, o.Who.Phone, o.Who.ProfileID, o.Who.RelayAddress} {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// renderAuthorityLine renders the line for the user, in the profile's wording.
func renderAuthorityLine(p cli.Profile, o dealOpen) string {
	var text string
	cli.Speak(map[string]any{}, p, func(w cli.Wording) cli.Narration {
		vals := cli.V{"item": o.authorityItem()}
		if vals["item"] == "" {
			vals["item"] = w.Line("say.authority_line.item_unnamed", nil)
		}
		head := "say.authority_line.head_nomax"
		if m := o.Intent.MaxTotalMinor; m != nil {
			head, vals["max"] = "say.authority_line.head", spokenMoney(*m, o.Terms.Currency)
		}
		parts := []string{w.Line(head, vals)}
		if name := o.sellerName(); name != "" {
			parts = append(parts, w.Line("say.authority_line.seller", cli.V{"seller": name}))
		} else {
			parts = append(parts, w.Line("say.authority_line.no_seller", nil))
		}
		text = strings.Join(append(parts, w.Line("say.authority_line.ask", nil)), " ")
		return silent(w)
	})
	return text
}

// requireConfirmed refuses a buyer's typed pay deal opened without the
// user's yes, so nothing is sealed on the agent's reading of a request.
func (o dealOpen) requireConfirmed() error {
	if !o.needsAuthorityLine() {
		if o.Intent.Confirmed != "" || o.Intent.Rendered != "" {
			return cli.InputError("intent.confirmed and intent.rendered go with a buyer's typed deal that allows pay (--records typed, intent.allowed with pay)")
		}
		return nil
	}
	if strings.TrimSpace(o.Intent.Confirmed) == "" || strings.TrimSpace(o.Intent.Rendered) == "" {
		return cli.InputError("a deal that allows pay opens on the user's yes to what you recorded: run `deal open --authority-line` with this input, show the user its line, and put the line in intent.rendered and their own words answering it in intent.confirmed")
	}
	return nil
}

// requireShown refuses an open whose intent.rendered is not the line this
// input renders: what the user answered is what is recorded, so the line
// they were shown cannot differ from the terms sealed beside it.
func (o dealOpen) requireShown(p cli.Profile) error {
	if o.needsAuthorityLine() && o.Intent.Rendered != renderAuthorityLine(p, o) {
		return cli.InputError("intent.rendered is not the line `deal open --authority-line` shows for this input: show the user that line and open on their answer to it")
	}
	return nil
}

func defaultExpectClose(dealType string, opened time.Time) string {
	return opened.UTC().AddDate(0, 0, expectCloseDays[dealType]).Format("2006-01-02")
}

// dealRemoteWarm asks a configured checker to get ready while the deal is
// still being negotiated. Its result never affects the deal.
func dealRemoteWarm(ctx context.Context) string {
	base, e := dealRemoteBase()
	if e != nil || base == "" {
		return "not_configured"
	}
	if _, e = dealRemotePost(ctx, base, "/v1/warm", []byte(`{}`)); e != nil {
		return "unavailable"
	}
	return "sent"
}

func readSkillFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > 1<<20 {
		return nil, errors.New("too large for a SKILL.md")
	}
	return raw, nil
}

// readDealSkill digests the SKILL.md at path and finds the other copies of
// the same skill in the folders beside its own.
func readDealSkill(path string) (*dealSkill, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	raw, err := readSkillFile(abs)
	if err != nil {
		return nil, cli.Hint(cli.ErrInput, "--skill: cannot read the SKILL.md ("+err.Error()+")")
	}
	name := cli.SkillName(abs)
	if name == "" {
		return nil, cli.Hint(cli.ErrInput, "--skill: the file has no frontmatter name: line; pass the SKILL.md the agent is following")
	}
	sum := sha256.Sum256(raw)
	s := &dealSkill{Digest: hex.EncodeToString(sum[:]), Path: abs}
	own := filepath.Dir(abs)
	entries, _ := os.ReadDir(filepath.Dir(own))
	for _, e := range entries {
		dir := filepath.Join(filepath.Dir(own), e.Name())
		if dir == own || !e.IsDir() {
			continue
		}
		if cli.SkillName(filepath.Join(dir, "SKILL.md")) == name {
			s.Others = append(s.Others, filepath.Join(dir, "SKILL.md"))
		}
	}
	sort.Strings(s.Others)
	s.OtherCopies = len(s.Others)
	return s, nil
}

// requireLegacyV0 refuses a verb that starts an x-deal-v0 deal or sale unless
// the profile set the legacy version: x-deal-v1 is the default (#626).
func requireLegacyV0(c *cobra.Command, what string) error {
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	v, err := dealVersionSetting(p)
	if err != nil {
		return err
	}
	if v == dealVersionV0 {
		return nil
	}
	return cli.InputError(what + ", and this profile writes x-deal-v1 deals: start one with `deal offer`. For a counterparty that runs only x-deal-v0, set the legacy version first: `deal set-version x-deal-v0`.")
}

// dealSealsSaleEvidence is whether a sale's log records each thread's
// opening and a sale bundle's cut; tests turn it off to stand in for a copy
// made before they were.
var dealSealsSaleEvidence = true

// dealSaleCutHeads is a test hook: the heads a sale bundle's cut seals,
// from the ones it would.
var dealSaleCutHeads = func(heads []dealThreadHead) []dealThreadHead { return heads }

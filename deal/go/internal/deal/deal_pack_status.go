// SPDX-License-Identifier: Apache-2.0

package deal

// `deal pack status` (actionstate#4500): the program says which rules pack an
// order is under, so the agent asks neither the person nor the disk. An
// approval holds a pack's digest and no path; the pack's file is looked for
// only where the install block and `deal pack get` put it.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// The states of the pack an order is under.
const (
	packApproved  = "approved"
	packInstalled = "installed" // its file is there, and no approval stands
	packWithdrawn = "withdrawn"
	packRefused   = "refused" // answered with a signed no
	packNone      = "none"
	packNeedsRail = "needs_rail"
)

// packPlace is where the install block and `deal pack get` save a pack.
func packPlace(name string) (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "capsule-deal", "admission-"+name+".json"), err
}

// packFile is the set-up file that holds p as published, or "" and, in free,
// the first of the two places a copy can be saved to: a pack is never written
// over another file.
func packFile(name string, p *admission.Pack) (held, free string, err error) {
	place, err := packPlace(name)
	if err != nil {
		return "", "", err
	}
	for _, path := range []string{place, strings.TrimSuffix(place, ".json") + "-published.json"} {
		if got, err := loadRetailPack(path); err == nil && got.ID == p.ID {
			return path, "", nil
		}
		if _, err := os.Lstat(path); free == "" && errors.Is(err, fs.ErrNotExist) {
			free = path
		}
	}
	return "", free, nil
}

func dealPackStatusCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status [--rail RAIL]",
		Short: "Say which rules pack an order is under, and whether the person approved it (records nothing)",
		Long: `Say which rules pack an order is under: the business rules for an order paid
by invoice where the person has them, the retail rules otherwise. state is approved, installed (its file
is there and no approval stands), withdrawn, refused or none, and next says
what to do. Nothing is recorded, and only the place a pack is installed to is
read.`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			rail, _ := c.Flags().GetString("rail")
			// Before the first set-up there is no profile, and so no approval.
			profile, _ := c.Flags().GetString("profile")
			if path, err := cli.ProfilePath(profile); profile != "" && err == nil {
				if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
					return packStatus(c, cli.Profile{}, rail, func(*admission.Pack) (packStanding, error) { return packStanding{}, nil })
				}
			}
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				checker, err := s.packChecker(ctx)
				if err != nil {
					return err
				}
				entries, err := s.packEntries(ctx, checker)
				if err != nil {
					return err
				}
				return packStatus(c, s.p, rail, func(p *admission.Pack) (packStanding, error) { return s.packStanding(ctx, checker, entries, p) })
			})
		},
	}
	cmd.Flags().String("rail", "", "How the order is paid (`RAIL`), as the shop's page or the person says it, unknown when they can't say; needed only where state is needs_rail")
	return cmd
}

// packStanding is what the person's own records and the set-up place say of a pack.
type packStanding struct {
	approval string
	ended    string // packWithdrawn or packRefused, when that came last
	fault    string // why no order can be paid whatever is approved
}

func (s *dealSession) packStanding(ctx context.Context, checker cli.Checker, entries []packEntry, p *admission.Pack) (packStanding, error) {
	out := packStanding{fault: payablePinFault(checker.Pin)}
	// As `deal admit --pack` reads it, so the two never disagree.
	id, err := s.standingApproval(ctx, checker, entries, p)
	if out.approval = id; err != nil || id != "" {
		return out, err
	}
	for _, e := range entries {
		// Of these very rules: other rules are asked about anew.
		if e.str("pack_digest") != p.Digest {
			continue
		}
		switch {
		case e.str("action_name") == packActionWithdraw:
			out.ended = packWithdrawn
		case e.str("action_name") == packActionApprove && e.str("decision") == "refuse_by_human":
			out.ended = packRefused
		case e.str("action_name") == packActionApprove:
			out.ended = ""
		}
	}
	return out, nil
}

// packAnswer is what the command says of one pack.
type packAnswer struct {
	state, id, digest string
	approval          string
	path, restore     string // the pack's file, or the command that saves it again
	stop              string // why no order can be paid whatever is approved
	next              string
	say               string // the wording key of the line the person is told
}

// usable is whether the person has the pack: approved, or there to approve.
func (a packAnswer) usable() bool { return a.state == packApproved || a.state == packInstalled }

// packStatus prints the state of the pack an order paid by rail is under, and
// what the agent does next. The business pack is for an order paid by invoice.
// Where the person has none, the retail pack decides that order too.
func packStatus(c *cobra.Command, profile cli.Profile, rail string, standing func(*admission.Pack) (packStanding, error)) error {
	retail, err := packState("retail", standing)
	if err != nil {
		return err
	}
	business, err := packState("business", standing)
	if err != nil {
		return err
	}
	if business.say != "" {
		business.say = businessKeyPrefix + business.say
	}
	a := choosePack(retail, business, rail)
	out := map[string]any{"state": a.state, "next": a.next}
	for k, v := range map[string]string{"pack_id": a.id, "pack_digest": a.digest, "approval": a.approval, "path": a.path, "restore": a.restore, "stop": a.stop} {
		if v != "" {
			out[k] = v
		}
	}
	if a.say != "" {
		cli.Speak(out, profile, func(w cli.Wording) cli.Narration {
			text := w.Line(a.say, nil)
			if a.say == "retail.refused.no_rail_term" {
				text += " " + w.Line("retail.refused.nothing", nil)
			}
			return line(text)
		})
	}
	return cli.Output(c, out)
}

// choosePack is the pack an order paid by rail is under, of the two packs'
// answers: the business pack is for an order paid by invoice.
func choosePack(retail, business packAnswer, rail string) packAnswer {
	a := retail
	switch r := normRail(rail); {
	case !business.usable() && retail.state == packNone && business.state != packNone:
		a = business // ended, and there is no other
	case !business.usable():
		// The retail pack, however the order is paid.
	case r == "":
		// The rail decides which pack counts: no pack is named, and no order
		// stopped, before it is known.
		a = packAnswer{state: packNeedsRail, next: "how the order is paid decides which rules it is under: find that out, " + railSource + ". Then run deal pack status --rail RAIL, unknown when the person can't say"}
	case r == "invoice":
		a = business
	case retail.state == packNone && business.state == packApproved && r == "unknown":
		a.say = "retail.refused.no_rail_term"
	case retail.state == packNone && business.state == packApproved:
		a.say = "retail.refused.other_rules"
	}
	return a
}

// packState is the answer for one pack by itself.
func packState(name string, standing func(*admission.Pack) (packStanding, error)) (packAnswer, error) {
	p, err := retailPackOf(embeddedPacks[name])
	if err != nil {
		return packAnswer{}, err
	}
	st, err := standing(p)
	if err != nil {
		return packAnswer{}, err
	}
	held, free, err := packFile(name, p)
	if err != nil {
		return packAnswer{}, err
	}
	a := packAnswer{id: p.ID, digest: p.Digest, approval: st.approval}
	switch {
	case st.approval != "":
		a.state = packApproved
		switch {
		case held != "":
			a.path, a.next = held, "use this pack: its digest in the offer, its path for deal admit --pack. Ask nothing about it"
		case free != "":
			a.restore = "capsulectl deal pack get " + name + " --out " + shellWord(free)
			a.next = "the approval stands, but the pack's file is gone or changed: run restore. It saves the very pack that was approved, at the path it prints; use that, and ask for no new approval"
		default:
			a.next = "the approval stands, but other files are where the pack is saved: ask the person for a place, and save it there with deal pack get " + name + " --out FILE. Ask for no new approval"
		}
	case st.ended != "":
		a.state, a.next = st.ended, "stop: write no offer. Do not ask for the approval again unless the person brings it up"
		if a.say = "retail.refused.approval_ended"; st.ended == packRefused {
			a.say = "retail.refused.answered_no"
		}
	case held != "":
		a.state, a.path = packInstalled, held
		a.next = "the person has not approved this pack, or an earlier approval no longer counts: ask with deal pack approve --pack PATH --show-card, and write no offer before their yes"
	default:
		a.state, a.next = packNone, "stop: write no offer, and name, fetch or pick no pack"
	}
	if st.fault != "" && a.usable() {
		a.stop, a.restore = unpayablePinStop(st.fault, st.approval != ""), ""
		a.next = "stop: tell the person what stop says. Write no offer and ask for no approval until it is fixed"
	}
	return a, nil
}

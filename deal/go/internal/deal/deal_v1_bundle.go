package deal

import (
	"errors"
	"fmt"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// v1DealBundle serves `bundle --deal` for an x-deal-v1 deal: your own copy,
// the whole deal book up to its latest checkpoint with every payload, as an
// Evidence Bundle. Nothing is written to the store. `disclose --deal` is
// refused: what another reader sees of a v1 deal is `deal report --share`.
// served is false for any other deal, which the x-deal-v0 path takes.
func v1DealBundle(c *cobra.Command, use string) (served bool, err error) {
	// The probe writes nothing: an x-deal-v0 deal, and a store the probe cannot
	// read, go to the x-deal-v0 path untouched.
	if v1, err := v1DealOfFlag(c); err != nil || !v1 {
		return false, err
	}
	dealID, _ := c.Flags().GetString("deal")
	p, err := cli.Selected(c)
	if err != nil {
		return true, err
	}
	ctx := c.Context()
	s, err := openDealReadFor(ctx, p, dealID)
	if err != nil {
		return true, err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return true, errors.Join(err, s.useDeal(ctx, dealID, false))
	}
	shared := "`deal report --deal " + dealID + " --share counterparty|adjudicator --to WHO --bundle FILE`"
	if use != "bundle" {
		return true, cli.InputError("deal " + dealID + " is an x-deal-v1 deal: `" + use + " --deal` is not served for it. To hand someone a copy, use " + shared + "; your own copy is `bundle --deal " + dealID + "`.")
	}
	share, _ := c.Flags().GetString("share")
	to, _ := c.Flags().GetString("to")
	if share != dealprofile.AudienceKeep || strings.TrimSpace(to) != "" || includeAgentClaimsChanged(c) {
		return true, cli.InputError("bundle --deal writes your own copy, with nothing withheld; to hand someone a copy, use " + shared)
	}
	if c.Flags().Changed("producer-key") {
		return true, cli.InputError("--producer-key is not served for x-deal-v1 deals: a copy that declares your key is `deal report --deal " + dealID + " --bundle FILE --withheld`")
	}
	if d.OwnAgreementID == "" {
		return true, cli.InputError("deal " + dealID + " has no deal book of yours yet: it opens at your agreement (`deal agree`)")
	}
	book, err := s.shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return true, err
	}
	records, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1})
	if err != nil {
		return true, err
	}
	cps, err := book.Checkpoints(ctx)
	if err != nil {
		return true, err
	}
	var latest *evidencebook.Checkpoint
	for i := range cps {
		if cps[i].LogID == d.OwnLogID && (latest == nil || cps[i].Entries > latest.Entries) {
			latest = &cps[i]
		}
	}
	if latest == nil {
		return true, cli.InputError("deal " + dealID + " has no checkpoint yet, so no copy can prove its records; the next cadence tick covers it (`deal tick`)")
	}
	encoded, err := s.v1BookBundle(ctx, d.OwnLogID, dealprofile.Checkpoint{LogID: d.OwnLogID, Root: latest.Root}, nil, nil)
	if err != nil {
		return true, err
	}
	if out, _ := c.Flags().GetString("out"); out != "" {
		err = cli.AtomicFile(out, encoded, false)
	} else {
		_, err = c.OutOrStdout().Write(append(encoded, '\n'))
	}
	if err != nil {
		return true, err
	}
	sayOlderReaders(c, encoded)
	if left := len(records) - int(latest.Entries); left > 0 {
		fmt.Fprintf(c.ErrOrStderr(), "Not in this copy: the last %d record(s), which no checkpoint covers yet (`deal tick`).\n", left)
	}
	return true, nil
}
